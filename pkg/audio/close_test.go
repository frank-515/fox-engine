package audio

import (
	"errors"
	"testing"
)

// closeableVoice is a fakeVoice that also hands its resource back, the way
// Ebiten's audio.Player does.
type closeableVoice struct {
	fakeVoice
	closed int
	err    error
}

func (v *closeableVoice) Close() error {
	v.closed++
	v.playing = false
	return v.err
}

// closeableBackend hands out closeable voices.
type closeableBackend struct {
	voices []*closeableVoice
	err    error
}

func (b *closeableBackend) NewVoice(*PCM) (Voice, error) {
	if b.err != nil {
		return nil, b.err
	}
	v := &closeableVoice{}
	b.voices = append(b.voices, v)
	return v, nil
}

func (b *closeableBackend) last() *closeableVoice { return b.voices[len(b.voices)-1] }

// newCloseable builds a mixer with one loaded clip.
func newCloseable(t *testing.T) (*System, *closeableBackend) {
	t.Helper()
	be := &closeableBackend{}
	s := New(be)
	s.Load("shot", tone())
	return s, be
}

// TestFinishedVoiceIsClosed: a one-shot keeps an audio player alive until it is
// dropped, and a fight fires thousands of them.
func TestFinishedVoiceIsClosed(t *testing.T) {
	s, be := newCloseable(t)
	if err := s.Play("shot"); err != nil {
		t.Fatalf("play: %v", err)
	}
	v := be.last()
	if v.closed != 0 {
		t.Fatal("a voice must not be closed while it is still playing")
	}
	v.playing = false // the clip finished
	s.Update(1.0 / 60)
	if v.closed != 1 {
		t.Fatalf("finished voice closed %d times, want 1", v.closed)
	}
	if s.Stats().SfxLive != 0 {
		t.Fatalf("a closed voice must not stay in the live list")
	}
}

// TestPruneOnPlayClosesAsWell covers the other pruning site: Play trims the list
// before appending, so a burst of shots must not leak the finished ones.
func TestPruneOnPlayClosesAsWell(t *testing.T) {
	s, be := newCloseable(t)
	if err := s.Play("shot"); err != nil {
		t.Fatalf("play: %v", err)
	}
	first := be.last()
	first.playing = false
	if err := s.Play("shot"); err != nil {
		t.Fatalf("second play: %v", err)
	}
	if first.closed != 1 {
		t.Fatalf("Play must close the finished voice it prunes, closed=%d", first.closed)
	}
}

// TestSystemCloseClosesEverything: shutdown has to release the music voice too,
// and leave the system usable (a closed system that panics on Load is worse than
// a leak).
func TestSystemCloseClosesEverything(t *testing.T) {
	s, be := newCloseable(t)
	s.Load("theme", tone())
	if err := s.PlayMusic("theme", 0); err != nil {
		t.Fatalf("music: %v", err)
	}
	if err := s.Play("shot"); err != nil {
		t.Fatalf("play: %v", err)
	}
	if len(be.voices) != 2 {
		t.Fatalf("expected 2 voices, got %d", len(be.voices))
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	for i, v := range be.voices {
		if v.closed != 1 {
			t.Fatalf("voice %d closed %d times, want 1", i, v.closed)
		}
	}
	if s.Stats().SfxLive != 0 || s.MusicName() != "" {
		t.Fatalf("a closed system must report no live sources")
	}
	// Loading after Close must work: the maps are emptied, not nil.
	s.Load("shot", tone())
	if !s.Has("shot") {
		t.Fatal("a closed system must still be loadable")
	}
}

// TestVoiceWithoutCloserIsFine keeps the optional interface optional: a backend
// that cannot close anything must not break the mixer.
func TestVoiceWithoutCloserIsFine(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("shot", tone())
	if err := s.Play("shot"); err != nil {
		t.Fatalf("play: %v", err)
	}
	be.last().playing = false
	s.Update(1.0 / 60) // drops a voice with no Close
	if s.Stats().SfxLive != 0 {
		t.Fatal("the finished voice should be gone")
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

// TestNoBackendCloseIsQuiet: a silent build (a capture, a CI run) still has a
// mixer, and closing it must not complain.
func TestNoBackendCloseIsQuiet(t *testing.T) {
	s := New(nil) // no backend at all
	if err := s.Close(); err != nil {
		t.Fatalf("close without a backend: %v", err)
	}
	s.Load("shot", tone())
	if err := s.Play("shot"); !errors.Is(err, ErrNoBackend) {
		t.Fatalf("play without a backend = %v, want ErrNoBackend", err)
	}
}
