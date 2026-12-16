package audio

import (
	"errors"
	"fmt"
)

// Voice is one playable instance of a clip. The backend owns the real object;
// this package only ever calls these five methods.
type Voice interface {
	Play()
	Stop()
	SetVolume(v float64) // 0..1, already multiplied by the master volume
	SetLooping(loop bool)
	IsPlaying() bool
}

// Closer is the optional half of a Voice: a backend that can hand its resource
// back. Ebiten's audio.Player is one — it holds a decoded buffer — so a game that
// fires ten shots a second leaks ten players a second if nobody closes them.
//
// A Voice without Close still works; it is simply reclaimed by the garbage
// collector once the mixer drops it.
type Closer interface {
	Close() error
}

// closeVoice closes a voice if it can be closed. Errors are dropped on purpose:
// a failing Close on an already-finished one-shot has nothing to tell anyone.
func closeVoice(v Voice) {
	if c, ok := v.(Closer); ok {
		_ = c.Close()
	}
}

// Backend creates voices. One method is enough: decoding, fading and mixing
// decisions all happen in this package.
type Backend interface {
	NewVoice(pcm *PCM) (Voice, error)
}

// ErrNoClip is returned when a name was never loaded. It is an error and not a
// silent no-op: a missing "shot.wav" should show up the first time a bullet is
// fired, not as a mysteriously quiet game.
type ErrNoClip string

func (e ErrNoClip) Error() string { return "audio: no clip named " + string(e) }

// ErrNoBackend means the system was created without a device. Everything else
// keeps working; Play returns this so a headless test or a capture run can tell
// the difference between "muted" and "no sound card".
var ErrNoBackend = errors.New("audio: no backend")

// Priority is how a one-shot competes for the limited voice budget.
//
// Order matters and is the whole point: a player firing into a crowd must hear
// the weapon, not the twenty impact sounds the same frame asked for. UI sounds
// are the first to be cut because a click that is half a second late is not a
// click any more.
type Priority int

const (
	// PriorityUI is a click, a toast, a menu blip: nice, never urgent.
	PriorityUI Priority = iota
	// PriorityEffect is a hit, a footstep, an explosion.
	PriorityEffect
	// PriorityWeapon is the shot the player just fired.
	PriorityWeapon
)

func (p Priority) String() string {
	switch p {
	case PriorityWeapon:
		return "weapon"
	case PriorityEffect:
		return "effect"
	default:
		return "ui"
	}
}

// Defaults. A quarter-second ramp is long enough to avoid a click and short
// enough that a mute key feels instant.
const (
	defaultRamp = 0.25
	defaultSfx  = 0.8
	// defaultLimit is how many one-shots may sound at once. Sixteen is above
	// "one weapon and a few hits" and far below the point where a mixer starts
	// clipping or a laptop fan starts.
	defaultLimit      = 16
	defaultMusic      = 0.5
	masterRampSeconds = 0.18
)

// System is the mixer: clips, volumes, the music track and the ramps.
//
// The zero value is not usable; call New. A System with a nil backend is legal
// and silent, which is what makes a headless run (capture, CI) share the same
// code path as a player's run.
type System struct {
	be    Backend
	clips map[string]*PCM

	master       float64 // smoothed, applied to every voice
	masterTarget float64
	masterRate   float64 // units per second while ramping
	// volume is the player's own master setting, kept separate from master so a
	// mute does not destroy it: unmuting must come back to the slider's value and
	// not to 1.
	volume float64
	muted  bool

	sfxVol   float64
	musicVol float64

	// music is the one looping track. mv is its own volume, ramped towards mt.
	music     Voice
	musicName string
	mv, mt    float64
	mrate     float64

	// live one-shots, so a master change reaches them too. Each carries the
	// priority it was claimed with and a sequence number: with a limit, "which
	// voice goes" is a decision this slice has to be able to make.
	sfx     []sfxSlot
	limit   int
	seq     int
	stolen  int // voices cut short to make room
	dropped int // plays refused because nothing worth cutting was playing

	plays   int // how many Play calls produced a voice
	mutedBy int // how many times Mute was called with true
}

// New returns a system. A nil backend makes it silent but fully functional.
func New(be Backend) *System {
	return &System{
		be:           be,
		clips:        make(map[string]*PCM),
		master:       1,
		masterTarget: 1,
		volume:       1,
		sfxVol:       defaultSfx,
		limit:        defaultLimit,
		musicVol:     defaultMusic,
	}
}

// Load registers a clip under a name. Loading the same name twice replaces it,
// which is what a hot reload of a wav should do.
func (s *System) Load(name string, pcm *PCM) {
	if name == "" || pcm == nil || len(pcm.Data) == 0 {
		return
	}
	s.clips[name] = pcm
}

// LoadWAV decodes and registers in one call.
func (s *System) LoadWAV(name string, data []byte) error {
	pcm, err := DecodeWAV(data)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	s.Load(name, pcm)
	return nil
}

// Has reports whether a clip is loaded.
func (s *System) Has(name string) bool {
	_, ok := s.clips[name]
	return ok
}

// Names lists the loaded clips in no particular order (a debug overlay sorts).
func (s *System) Names() []string {
	out := make([]string, 0, len(s.clips))
	for n := range s.clips {
		out = append(out, n)
	}
	return out
}

// sfxSlot is one live one-shot plus the two facts a steal decision needs.
type sfxSlot struct {
	v   Voice
	pri Priority
	seq int
}

// Play fires a one-shot at PriorityEffect. Errors are returned rather than logged
// so the caller decides whether a missing sound is fatal (it usually is not).
//
// The default priority is Effect, not Weapon, because most Play calls are hits
// and footsteps and a shotgun should not be outranked by its own shell casings.
func (s *System) Play(name string) error { return s.PlayWith(name, PriorityEffect) }

// PlayWith fires a one-shot at a stated priority.
//
// When the voice budget is full, the newest sound takes the slot of the least
// important live one — lowest priority first, oldest first within a priority —
// and only if it is strictly more important than that one. Equal priority never
// steals: a burst of ten hits should end as "the first ten", not as ten voices
// each cut off after one frame.
func (s *System) PlayWith(name string, pri Priority) error {
	pcm, ok := s.clips[name]
	if !ok {
		return ErrNoClip(name)
	}
	if s.be == nil {
		return ErrNoBackend
	}
	s.pruneSfx()
	if s.limit > 0 && len(s.sfx) >= s.limit {
		victim := s.lowest(pri)
		if victim < 0 {
			s.dropped++
			return nil
		}
		old := s.sfx[victim]
		old.v.Stop()
		closeVoice(old.v)
		s.sfx = append(s.sfx[:victim], s.sfx[victim+1:]...)
		s.stolen++
	}
	v, err := s.be.NewVoice(pcm)
	if err != nil {
		return err
	}
	v.SetLooping(false)
	v.SetVolume(s.sfxVol * s.master)
	v.Play()
	s.plays++
	s.seq++
	s.sfx = append(s.sfx, sfxSlot{v: v, pri: pri, seq: s.seq})
	return nil
}

// lowest returns the index of the voice a new sound at pri may take, or -1 when
// everything live is at least as important.
func (s *System) lowest(pri Priority) int {
	best := -1
	for i, slot := range s.sfx {
		if slot.pri >= pri {
			continue
		}
		if best < 0 || slot.pri < s.sfx[best].pri || (slot.pri == s.sfx[best].pri && slot.seq < s.sfx[best].seq) {
			best = i
		}
	}
	return best
}

// SetLimit caps how many one-shots may sound at once. Zero means no cap (use it
// for a bench, not for a game). Lowering the limit does not cut existing voices;
// it takes effect on the next Play.
func (s *System) SetLimit(n int) {
	if n < 0 {
		n = 0
	}
	s.limit = n
}

// Limit reports the cap.
func (s *System) Limit() int { return s.limit }

// PlayMusic starts (or switches) the loop, fading from silence over fadeSeconds.
// A fade of 0 means instant.
func (s *System) PlayMusic(name string, fadeSeconds float64) error {
	pcm, ok := s.clips[name]
	if !ok {
		return ErrNoClip(name)
	}
	if s.be == nil {
		return ErrNoBackend
	}
	if s.musicName == name && s.music != nil {
		// Same track: just make sure it is audible and playing.
		s.mt = s.musicVol
		s.mrate = rateFor(s.mv, s.mt, fadeSeconds)
		if !s.music.IsPlaying() {
			s.music.Play()
		}
		return nil
	}
	if s.music != nil {
		s.music.Stop()
		closeVoice(s.music)
		s.music = nil
	}
	v, err := s.be.NewVoice(pcm)
	if err != nil {
		return err
	}
	v.SetLooping(true)
	s.music, s.musicName = v, name
	s.mv = 0
	s.mt = s.musicVol
	s.mrate = rateFor(s.mv, s.mt, fadeSeconds)
	v.SetVolume(0)
	v.Play()
	return nil
}

// StopMusic fades the loop out and stops it when it reaches silence.
func (s *System) StopMusic(fadeSeconds float64) {
	if s.music == nil {
		return
	}
	s.mt = 0
	s.mrate = rateFor(s.mv, s.mt, fadeSeconds)
}

// MusicName is the current (or fading-out) track, empty when silent.
func (s *System) MusicName() string { return s.musicName }

// SetSfxVolume and SetMusicVolume take effect immediately on new sounds and on
// the ramps of running ones.
func (s *System) SetSfxVolume(v float64) { s.sfxVol = clamp01(v) }
func (s *System) SetMusicVolume(v float64) {
	s.musicVol = clamp01(v)
	if s.music != nil && !s.muted {
		s.mt = s.musicVol
	}
}

// SfxVolume and MusicVolume report the levels.
func (s *System) SfxVolume() float64   { return s.sfxVol }
func (s *System) MusicVolume() float64 { return s.musicVol }

// Mute silences everything by ramping the master volume, so the change is not a
// click. Unmuting ramps back to the player's own volume, not to 1: a player who
// muted at 30% expects to come back at 30%.
func (s *System) Mute(on bool) {
	s.muted = on
	if on {
		s.masterTarget = 0
		s.mutedBy++
	} else {
		s.masterTarget = s.volume
	}
	s.masterRate = 1 / masterRampSeconds
}

// SetMaster sets the player's master volume, 0..1, and ramps to it. It is the
// player's slider, not the value in effect: while muted the system stays silent
// and keeps the number, so the settings screen and the mixer cannot disagree.
func (s *System) SetMaster(v float64) {
	s.volume = clamp01(v)
	if !s.muted {
		s.masterTarget = s.volume
	}
	s.masterRate = 1 / masterRampSeconds
}

// Volume is the player's master volume, the value a settings slider shows. The
// value actually applied this frame is Master.
func (s *System) Volume() float64 { return s.volume }

// ToggleMute flips the state and returns the new one.
func (s *System) ToggleMute() bool {
	s.Mute(!s.muted)
	return s.muted
}

// Muted reports the state.
func (s *System) Muted() bool { return s.muted }

// Master is the smoothed master volume actually applied to voices.
func (s *System) Master() float64 { return s.master }

// Update advances the ramps and applies volumes. Call it once per frame with the
// real (unscaled) delta: a paused game should still finish its fade.
func (s *System) Update(dt float64) {
	if dt <= 0 {
		return
	}
	if s.master != s.masterTarget {
		s.master = approach(s.master, s.masterTarget, s.masterRate*dt)
	}

	if s.music != nil {
		if s.mv != s.mt {
			s.mv = approach(s.mv, s.mt, s.mrate*dt)
		}
		s.music.SetVolume(s.mv * s.master)
		if s.mv <= 0 && s.mt == 0 {
			s.music.Stop()
			closeVoice(s.music)
			s.music = nil
			s.musicName = ""
		}
	}

	// One-shots follow the master volume; finished ones are dropped.
	kept := s.sfx[:0]
	for _, slot := range s.sfx {
		if !slot.v.IsPlaying() {
			closeVoice(slot.v)
			continue
		}
		slot.v.SetVolume(s.sfxVol * s.master)
		kept = append(kept, slot)
	}
	// Clear the tail so the dropped voices are not kept alive by the slice.
	for i := len(kept); i < len(s.sfx); i++ {
		s.sfx[i] = sfxSlot{}
	}
	s.sfx = kept
}

// StopAll silences everything at once, for a scene change or shutdown.
func (s *System) StopAll() {
	if s.music != nil {
		s.music.Stop()
		closeVoice(s.music)
		s.music, s.musicName = nil, ""
		s.mv, s.mt = 0, 0
	}
	for _, slot := range s.sfx {
		slot.v.Stop()
		closeVoice(slot.v)
	}
	s.sfx = nil
}

// Close stops and releases every voice this system owns, and forgets the loaded
// clips. It is what a scene teardown or a shutdown calls; the System is usable
// afterwards (loading a clip works, it just starts from empty).
func (s *System) Close() error {
	s.StopAll()
	s.clips = make(map[string]*PCM)
	return nil
}

// Stats is what a debug overlay prints: it answers "is the mixer alive?" without
// needing to hear anything.
type Stats struct {
	Clips     int
	SfxLive   int
	Limit     int
	Stolen    int // voices cut short to make room for a more important one
	Dropped   int // plays refused because the budget was full of equals
	Music     string
	MusicVol  float64
	Master    float64
	Muted     bool
	Plays     int
	NoBackend bool
}

// Stats snapshots the mixer.
func (s *System) Stats() Stats {
	return Stats{
		Clips:     len(s.clips),
		SfxLive:   len(s.sfx),
		Limit:     s.limit,
		Stolen:    s.stolen,
		Dropped:   s.dropped,
		Music:     s.musicName,
		MusicVol:  s.mv,
		Master:    s.master,
		Muted:     s.muted,
		Plays:     s.plays,
		NoBackend: s.be == nil,
	}
}

// pruneSfx drops finished voices before deciding who gets the next slot, so the
// budget counts sounds a player can still hear rather than sounds that ever
// existed.
func (s *System) pruneSfx() {
	kept := s.sfx[:0]
	for _, slot := range s.sfx {
		if slot.v.IsPlaying() {
			kept = append(kept, slot)
			continue
		}
		closeVoice(slot.v)
	}
	for i := len(kept); i < len(s.sfx); i++ {
		s.sfx[i] = sfxSlot{}
	}
	s.sfx = kept
}

// approach moves v towards target by at most step.
func approach(v, target, step float64) float64 {
	if step <= 0 {
		return target
	}
	if v < target {
		if v+step > target {
			return target
		}
		return v + step
	}
	if v-step < target {
		return target
	}
	return v - step
}

// rateFor turns "cover this distance in N seconds" into units per second.
//
// It must be distance-aware: a fade from full to silence and a fade from silence
// to full cover different distances, and using "1 per second" for both would
// make a quiet track fade in faster than a loud one. A zero duration means
// instant, which is expressed as an absurd rate rather than a branch in Update.
func rateFor(from, to, seconds float64) float64 {
	if seconds <= 0 {
		return 1e9
	}
	d := to - from
	if d < 0 {
		d = -d
	}
	if d == 0 {
		return 1e9
	}
	return d / seconds
}
