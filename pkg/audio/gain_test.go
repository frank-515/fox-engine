package audio

import "testing"

// A one-shot may carry its own gain on top of the bus. The gain has to survive
// a later master move too: the live voice is re-volumed every Update, and that
// pass must not forget the caller's number.
func TestPlayGainScalesTheVoiceAndKeepsTheScale(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("tick", tone())

	if err := s.PlayGain("tick", 0.5); err != nil {
		t.Fatalf("PlayGain: %v", err)
	}
	s.Update(0.016)
	if got, want := be.last().volume, s.SfxVolume()*0.5; !near(got, want) {
		t.Fatalf("voice volume = %v, want %v (sfx x gain)", got, want)
	}

	// A master change after the shot must keep the 0.5.
	s.SetMaster(0.4)
	s.Update(2)
	if got, want := be.last().volume, s.SfxVolume()*0.4*0.5; !near(got, want) {
		t.Fatalf("voice volume after master move = %v, want %v", got, want)
	}

	// Plain Play is the gain-1 case; gains are clamped to 0..1.
	if err := s.Play("tick"); err != nil {
		t.Fatalf("Play: %v", err)
	}
	if err := s.PlayGain("tick", 3); err != nil {
		t.Fatalf("PlayGain clamp: %v", err)
	}
	s.Update(0.016)
	if got, want := be.last().volume, s.SfxVolume()*0.4; !near(got, want) {
		t.Fatalf("clamped gain volume = %v, want %v", got, want)
	}
	if err := s.PlayGain("missing", 0.5); err == nil {
		t.Fatal("PlayGain on an unknown clip must still report ErrNoClip")
	}
}
