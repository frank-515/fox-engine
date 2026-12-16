package audio

import (
	"errors"
	"testing"
)

// fakeVoice records what the mixer asked it to do.
type fakeVoice struct {
	pcm     *PCM
	playing bool
	loop    bool
	volume  float64
	plays   int
	stops   int
}

func (v *fakeVoice) Play()               { v.playing, v.plays = true, v.plays+1 }
func (v *fakeVoice) Stop()               { v.playing, v.stops = false, v.stops+1 }
func (v *fakeVoice) SetVolume(x float64) { v.volume = x }
func (v *fakeVoice) SetLooping(on bool)  { v.loop = on }
func (v *fakeVoice) IsPlaying() bool     { return v.playing }

type fakeBackend struct {
	voices []*fakeVoice
	err    error
}

func (b *fakeBackend) NewVoice(pcm *PCM) (Voice, error) {
	if b.err != nil {
		return nil, b.err
	}
	v := &fakeVoice{pcm: pcm}
	b.voices = append(b.voices, v)
	return v, nil
}

func (b *fakeBackend) last() *fakeVoice { return b.voices[len(b.voices)-1] }

// tone builds a 0.1s mono clip.
func tone() *PCM {
	return &PCM{Data: make([]byte, 4410*2), Rate: 44100, Channels: 1}
}

func TestPlayCreatesAVoiceAtTheSfxVolume(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("shot", tone())
	if err := s.Play("shot"); err != nil {
		t.Fatalf("Play: %v", err)
	}
	v := be.last()
	if !v.playing {
		t.Fatal("voice was not played")
	}
	if v.loop {
		t.Fatal("a one-shot must not loop")
	}
	if want := defaultSfx; v.volume != want {
		t.Fatalf("volume = %v, want %v", v.volume, want)
	}
	if got := s.Stats().Plays; got != 1 {
		t.Fatalf("play counter = %d, want 1", got)
	}
}

func TestPlayUnknownClipIsAnError(t *testing.T) {
	s := New(&fakeBackend{})
	err := s.Play("nope")
	var missing ErrNoClip
	if !errors.As(err, &missing) {
		t.Fatalf("err = %v, want ErrNoClip", err)
	}
}

func TestPlayWithoutBackend(t *testing.T) {
	s := New(nil)
	s.Load("shot", tone())
	if err := s.Play("shot"); !errors.Is(err, ErrNoBackend) {
		t.Fatalf("err = %v, want ErrNoBackend", err)
	}
	if !s.Stats().NoBackend {
		t.Fatal("Stats should report the missing backend")
	}
}

func TestPlayMusicFadesIn(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("bgm", tone())
	if err := s.PlayMusic("bgm", 1.0); err != nil {
		t.Fatalf("PlayMusic: %v", err)
	}
	v := be.last()
	if !v.loop {
		t.Fatal("music must loop")
	}
	if v.volume != 0 {
		t.Fatalf("music should start silent, got %v", v.volume)
	}
	s.Update(0.5)
	half := v.volume
	if half <= 0 || half >= defaultMusic {
		t.Fatalf("halfway through a 1s fade volume = %v, want between 0 and %v", half, defaultMusic)
	}
	s.Update(0.6)
	if v.volume != defaultMusic {
		t.Fatalf("after the fade volume = %v, want %v", v.volume, defaultMusic)
	}
	if name := s.MusicName(); name != "bgm" {
		t.Fatalf("MusicName = %q", name)
	}
}

func TestStopMusicFadesOutThenStops(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("bgm", tone())
	_ = s.PlayMusic("bgm", 0)
	s.Update(0.01) // snap to full volume
	v := be.last()

	s.StopMusic(0.5)
	s.Update(0.25)
	if !v.playing {
		t.Fatal("music stopped before its fade finished")
	}
	if v.volume >= defaultMusic || v.volume <= 0 {
		t.Fatalf("volume during fade-out = %v", v.volume)
	}
	s.Update(0.3)
	if v.playing {
		t.Fatal("music still playing after the fade")
	}
	if v.stops == 0 {
		t.Fatal("Stop was never called")
	}
	if s.MusicName() != "" {
		t.Fatalf("MusicName = %q, want empty", s.MusicName())
	}
}

func TestPlayMusicSameTrackKeepsTheVoice(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("bgm", tone())
	_ = s.PlayMusic("bgm", 0)
	s.Update(0.01)
	if err := s.PlayMusic("bgm", 0); err != nil {
		t.Fatalf("restart: %v", err)
	}
	if len(be.voices) != 1 {
		t.Fatalf("restarting the same track created %d voices, want 1", len(be.voices))
	}
}

func TestMuteRampsTheMasterAndReachesEveryVoice(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("shot", tone())
	s.Load("bgm", tone())
	_ = s.PlayMusic("bgm", 0)
	_ = s.Play("shot")
	s.Update(0.01)

	s.Mute(true)
	if !s.Muted() {
		t.Fatal("Muted() should follow Mute(true)")
	}
	// One full ramp step is enough to reach 0 with the default rate.
	for i := 0; i < 30; i++ {
		s.Update(0.02)
	}
	if s.Master() != 0 {
		t.Fatalf("master after muting = %v, want 0", s.Master())
	}
	for i, v := range be.voices {
		if v.volume != 0 {
			t.Fatalf("voice %d volume = %v, want 0", i, v.volume)
		}
	}

	s.Mute(false)
	for i := 0; i < 30; i++ {
		s.Update(0.02)
	}
	if s.Master() != 1 {
		t.Fatalf("master after unmuting = %v, want 1", s.Master())
	}
}

func TestToggleMute(t *testing.T) {
	s := New(&fakeBackend{})
	if !s.ToggleMute() {
		t.Fatal("first toggle should mute")
	}
	if s.ToggleMute() {
		t.Fatal("second toggle should unmute")
	}
}

func TestUpdateDropsFinishedOneShots(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("shot", tone())
	_ = s.Play("shot")
	if got := s.Stats().SfxLive; got != 1 {
		t.Fatalf("live sfx = %d, want 1", got)
	}
	be.last().Stop() // the backend finished the clip
	s.Update(0.01)
	if got := s.Stats().SfxLive; got != 0 {
		t.Fatalf("live sfx after the clip ended = %d, want 0", got)
	}
}

func TestLoadReplacesAndValidates(t *testing.T) {
	s := New(&fakeBackend{})
	s.Load("", tone())
	s.Load("shot", nil)
	s.Load("shot", &PCM{})
	if s.Has("shot") {
		t.Fatal("an empty clip must not be registered")
	}
	s.Load("shot", tone())
	if !s.Has("shot") {
		t.Fatal("clip was not registered")
	}
	if got := len(s.Names()); got != 1 {
		t.Fatalf("Names = %d, want 1", got)
	}
}

func TestVolumesAreClamped(t *testing.T) {
	s := New(&fakeBackend{})
	s.SetSfxVolume(2)
	if got := s.SfxVolume(); got != 1 {
		t.Fatalf("sfx volume = %v, want 1", got)
	}
	s.SetMusicVolume(-1)
	if got := s.MusicVolume(); got != 0 {
		t.Fatalf("music volume = %v, want 0", got)
	}
}

func TestStopAllSilences(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("shot", tone())
	s.Load("bgm", tone())
	_ = s.Play("shot")
	_ = s.PlayMusic("bgm", 0)
	s.StopAll()
	st := s.Stats()
	if st.SfxLive != 0 || st.Music != "" {
		t.Fatalf("StopAll left state: %+v", st)
	}
	for i, v := range be.voices {
		if v.playing {
			t.Fatalf("voice %d still playing after StopAll", i)
		}
	}
}

func TestApproachHelper(t *testing.T) {
	if got := approach(0, 1, 0.25); got != 0.25 {
		t.Fatalf("approach = %v", got)
	}
	if got := approach(0.9, 1, 0.5); got != 1 {
		t.Fatalf("approach should clamp to the target, got %v", got)
	}
	if got := approach(0, 1, 0); got != 1 {
		t.Fatalf("a zero step should snap, got %v", got)
	}
}
