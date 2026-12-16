package audio

import "testing"

// The player's slider and the value in effect are two numbers, and the bug this
// test exists for is the one P28 shipped: a settings file with a volume in it and
// no mixer reading it. SetMaster has to move the master, and a mute must not
// overwrite the slider on the way back.
func TestSetMasterMovesTheMixerAndSurvivesMute(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("shot", tone())

	s.SetMaster(0.3)
	s.Update(2) // longer than the ramp, so the value has settled
	if got := s.Master(); !near(got, 0.3) {
		t.Fatalf("master = %v after SetMaster(0.3), want 0.3", got)
	}

	if err := s.Play("shot"); err != nil {
		t.Fatalf("Play: %v", err)
	}
	s.Update(0.016)
	if got, want := be.last().volume, s.SfxVolume()*0.3; !near(got, want) {
		t.Fatalf("voice volume = %v, want %v (sfx x master)", got, want)
	}

	// Mute silences without forgetting the slider.
	s.Mute(true)
	s.Update(2)
	if got := s.Master(); got != 0 {
		t.Fatalf("master = %v while muted, want 0", got)
	}
	if got := s.Volume(); !near(got, 0.3) {
		t.Fatalf("volume = %v while muted, want the slider's 0.3", got)
	}
	if !s.Muted() {
		t.Fatal("Muted() is false after Mute(true)")
	}

	// Unmute comes back to 0.3, not to 1: a player who muted at 30% expects 30%.
	s.Mute(false)
	s.Update(2)
	if got := s.Master(); !near(got, 0.3) {
		t.Fatalf("master = %v after unmute, want the slider's 0.3", got)
	}
}

// A slider dragged while muted must take effect on unmute, not be swallowed.
func TestSetMasterWhileMutedAppliesOnUnmute(t *testing.T) {
	s := New(nil)
	s.SetMaster(0.2)
	s.Mute(true)
	s.Update(2)
	s.SetMaster(0.7)
	s.Update(2)
	if got := s.Master(); got != 0 {
		t.Fatalf("master = %v while muted, want 0", got)
	}
	s.Mute(false)
	s.Update(2)
	if got := s.Master(); !near(got, 0.7) {
		t.Fatalf("master = %v after unmute, want 0.7", got)
	}
}

// Out-of-range values are clamped rather than trusted: a hand-edited settings file
// is the normal case, not the exotic one.
func TestSetMasterClamps(t *testing.T) {
	s := New(nil)
	s.SetMaster(4)
	if got := s.Volume(); got != 1 {
		t.Fatalf("volume = %v for input 4, want 1", got)
	}
	s.SetMaster(-1)
	if got := s.Volume(); got != 0 {
		t.Fatalf("volume = %v for input -1, want 0", got)
	}
}

func near(a, b float64) bool {
	d := a - b
	return d < 1e-9 && d > -1e-9
}
