package audio

import "math"

// Bus is where a sound belongs in the mix. Six is the number a game actually
// uses: a master fader, the looping bed, the things the player does, the things
// the interface does, speech, and the room tone nobody notices until it stops.
//
// A bus is a gain, not a channel: every voice still goes to the same device, and
// the bus multiplies what the voice was going to be played at. That is enough to
// make "music quieter when someone talks" possible without a DSP graph.
type Bus int

const (
	// BusMaster is the fader every other bus passes through. It exists so a
	// promoter's "everything 20% down" does not have to touch five numbers.
	BusMaster Bus = iota
	BusMusic
	BusSFX
	BusUI
	BusVoice
	BusAmbient

	busCount
)

// Buses lists every bus in mix order, master first.
func Buses() []Bus {
	out := make([]Bus, 0, busCount)
	for b := BusMaster; b < busCount; b++ {
		out = append(out, b)
	}
	return out
}

// String is the name a debug panel and a settings row print.
func (b Bus) String() string {
	switch b {
	case BusMaster:
		return "master"
	case BusMusic:
		return "music"
	case BusSFX:
		return "sfx"
	case BusUI:
		return "ui"
	case BusVoice:
		return "voice"
	case BusAmbient:
		return "ambient"
	}
	return "unknown"
}

// Valid reports whether b is a real bus. A settings file that was edited by hand
// can carry anything, and an out-of-range bus must be a no-op instead of a panic.
func (b Bus) Valid() bool { return b >= 0 && b < busCount }

// ducker is one bus's ducking state: the multiplier actually applied, the one it
// is heading for, and how fast it gets there. A multiplier and not a gain,
// because ducking must compose with the fader: "music at 70%" ducked by a voice
// is 70% × 0.4, and turning the fader up must not undo the duck.
type ducker struct {
	cur    float64 // applied now, 0..1
	target float64 // 1 = unducked
	rate   float64 // units per second towards target
	// manual is set by a caller's own Duck or Unduck: the bus is theirs until they
	// say otherwise, and the automatic voice-over-music rule must not undo a level
	// somebody set on purpose. It is the difference between "the music is in the way"
	// and "the music is at 30% because the scene asked for it".
	manual bool
}

func newDucker() ducker { return ducker{cur: 1, target: 1, rate: 1e9} }

// busVolume is what a voice on bus b is played at this frame: the fader, the
// master, and the duck, in that order. Every voice volume in this package comes
// from this one function, which is the whole reason a bus is worth having.
func (s *System) busVolume(b Bus) float64 {
	if !b.Valid() {
		return s.master
	}
	return s.gain[b] * s.master * s.duck[b].cur
}

// SetBusGain sets a bus fader, 0..1. It takes effect on the next Update, which
// means live voices move with it instead of only new ones.
func (s *System) SetBusGain(b Bus, v float64) {
	if !b.Valid() {
		return
	}
	s.gain[b] = clamp01(v)
}

// BusGain reports a bus fader.
func (s *System) BusGain(b Bus) float64 {
	if !b.Valid() {
		return 1
	}
	return s.gain[b]
}

// Duck pulls a bus down to gain (a multiplier, 0..1) over attack seconds, and
// lets it back up over release seconds when the reason is gone. A bus that is
// already down ducks further without restarting from 1.
//
// This is what makes a voice line audible over music without the player having
// to touch a fader: the music is right, the music is just in the way.
func (s *System) Duck(b Bus, gain, attack, release float64) {
	if !b.Valid() {
		return
	}
	s.duck[b].manual = true
	s.duckTo(b, gain, attack, release)
}

// duckTo is Duck without taking the bus away from the automatic rule; the
// voice-over-music rule uses it so it can keep managing the music bus.
func (s *System) duckTo(b Bus, gain, attack, release float64) {
	if !b.Valid() {
		return
	}
	gain = clamp01(gain)
	d := &s.duck[b]
	d.target = gain
	// Heading down uses attack, coming back uses release: a duck that snaps back
	// is a hole in the music, and a duck that fades in slowly is a voice line
	// under a wall of strings.
	if gain < d.cur {
		d.rate = rateFor(d.cur, gain, attack)
	} else {
		d.rate = rateFor(d.cur, gain, release)
	}
}

// Unduck brings a bus back to unity. It is Duck(bus, 1, _, release) with the
// release the caller wants, written out because "unduck" is a word a caller
// looks for.
func (s *System) Unduck(b Bus, release float64) {
	if !b.Valid() {
		return
	}
	s.duck[b].manual = true
	s.unduckTo(b, release)
}

// unduckTo is Unduck without taking the bus away from the automatic rule.
func (s *System) unduckTo(b Bus, release float64) {
	if !b.Valid() {
		return
	}
	d := &s.duck[b]
	d.target = 1
	d.rate = rateFor(d.cur, 1, release)
}

// Release hands a bus back to the automatic rule: the fader stays, the manual
// duck flag goes, and the next Update decides whether music should be down.
func (s *System) Release(b Bus) {
	if !b.Valid() {
		return
	}
	s.duck[b].manual = false
}

// DuckLevel reports the multiplier a bus is being played at (1 = unducked).
func (s *System) DuckLevel(b Bus) float64 {
	if !b.Valid() {
		return 1
	}
	return s.duck[b].cur
}

// SetAutoDuck turns the voice-over-music rule on or off. On by default: a game
// with speech and music that does not duck is a game whose dialogue nobody
// hears. A caller that mixes its own (a radio station, a rhythm game) turns it
// off and calls Duck itself.
func (s *System) SetAutoDuck(on bool) { s.autoDuck = on }

// AutoDuck reports the rule.
func (s *System) AutoDuck() bool { return s.autoDuck }

// autoDuckLevel is where music goes while someone is talking, and how fast.
const (
	autoDuckGain    = 0.4
	autoDuckAttack  = 0.1
	autoDuckRelease = 0.5
)

// stepDuck advances one bus's duck by dt.
func (d *ducker) step(dt float64) {
	if d.cur == d.target {
		return
	}
	d.cur = approach(d.cur, d.target, d.rate*dt)
}

// BusLevel is one row of the F3 meter: how loud a bus is right now and how many
// voices are behind it.
//
// Peak is not a sample-level measurement: the backend hands this package a
// player, not a tap into the samples, so the honest number is the applied gain
// of the loudest live voice on the bus (fader × master × duck × its own level).
// It answers "is this bus doing anything and roughly how loud", which is what a
// level meter in a debug panel is for. Voices is exact.
type BusLevel struct {
	Bus    Bus
	Name   string
	Peak   float64 // 0..1
	DB     float64 // 20·log10(Peak), floored at -60
	Voices int     // live voices on this bus, music included
}

// meterFloor is the quietest level the meter prints. Silence is not -Inf dB on a
// panel that has 40 characters of width.
const meterFloor = -60.0

// MeterFloor is meterFloor for the caller that prints the meter: a level at or
// below it means "nothing audible", which a panel shows as a dash rather than as
// a number it would be lying about.
const MeterFloor = meterFloor

// Levels snapshots every bus, master first. It is cheap enough to call once per
// frame from a debug overlay: six buses, one loop over the live voices.
func (s *System) Levels() []BusLevel {
	out := make([]BusLevel, 0, busCount)
	for b := BusMaster; b < busCount; b++ {
		out = append(out, BusLevel{Bus: b, Name: b.String()})
	}
	set := func(b Bus, v float64) {
		if !b.Valid() {
			return
		}
		l := &out[int(b)]
		l.Voices++
		if v > l.Peak {
			l.Peak = v
		}
	}
	if s.music != nil && s.music.IsPlaying() {
		set(BusMusic, s.mv*s.busVolume(BusMusic))
	}
	for _, slot := range s.sfx {
		if slot.v.IsPlaying() {
			set(slot.bus, s.busVolume(slot.bus))
		}
	}
	// The master row is the loudest thing on any bus: it is the sum the player
	// hears, and a master meter that reads 0 while music plays would be a lie.
	for i := range out {
		if out[i].Bus == BusMaster {
			continue
		}
		out[int(BusMaster)].Voices += out[i].Voices
		if out[i].Peak > out[int(BusMaster)].Peak {
			out[int(BusMaster)].Peak = out[i].Peak
		}
	}
	for i := range out {
		out[i].DB = dbOf(out[i].Peak)
	}
	return out
}

// dbOf turns a 0..1 level into decibels, floored so a silent bus prints -60 and
// not -Inf.
func dbOf(v float64) float64 {
	if v <= 0 {
		return meterFloor
	}
	db := 20 * math.Log10(v)
	if db < meterFloor {
		return meterFloor
	}
	return db
}

// liveOn counts the live one-shots on a bus. The music is not in it: it has its
// own lifecycle and is not a one-shot, and counting it would make "is anyone
// talking" true forever.
func (s *System) liveOn(b Bus) int {
	n := 0
	for _, slot := range s.sfx {
		if slot.bus == b && slot.v.IsPlaying() {
			n++
		}
	}
	return n
}
