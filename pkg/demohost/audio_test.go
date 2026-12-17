package demohost

import (
	"math"
	"testing"

	"github.com/frank-515/fox-engine/pkg/audio"
	"github.com/frank-515/fox-engine/pkg/settings"
)

// TestApplyAudioDrivesTheSystem is the "fake loop" that R1 existed to close: the
// settings struct must actually reach the audio system, through the squared curve,
// and muting must survive a volume change.
func TestApplyAudioDrivesTheSystem(t *testing.T) {
	au := audio.New(nil) // no device: the mixer state is plain fields
	BindAudio(au)
	defer UnbindAudio(au)

	// The adapter squares the slider: 0.5 is perceived as half loudness, which is
	// 0.25 of the amplitude. The test asserts the curve, not just the wiring.
	ApplyAudio(settings.Settings{MasterVolume: 0.5})
	if got := au.Volume(); got != 0.25 {
		t.Fatalf("Volume() = %v, want 0.5² = 0.25", got)
	}
	if au.Muted() {
		t.Fatal("volume 0.5 muted the system")
	}

	ApplyAudio(settings.Settings{MasterVolume: 0.5, Muted: true})
	if !au.Muted() {
		t.Fatal("Muted did not reach the system")
	}
	// Changing the volume while muted must not unmute, and unmuting must come back
	// to the new value, not to 1.
	ApplyAudio(settings.Settings{MasterVolume: 0.8, Muted: true})
	if !au.Muted() {
		t.Fatal("a volume change unmuted")
	}
	if got := au.Volume(); math.Abs(got-0.64) > 1e-9 {
		t.Fatalf("volume while muted = %v, want 0.8² = 0.64", got)
	}
	ApplyAudio(settings.Settings{MasterVolume: 0.8})
	if au.Muted() {
		t.Fatal("unmute did not reach the system")
	}
	if got := au.Volume(); math.Abs(got-0.64) > 1e-9 {
		t.Fatalf("volume after unmute = %v, want 0.8² = 0.64", got)
	}
}

// TestApplyAudioReachesEveryBoundSystem: two demos alive at once (a tool hosts
// both) must both follow the slider.
func TestApplyAudioReachesEveryBoundSystem(t *testing.T) {
	a, b := audio.New(nil), audio.New(nil)
	BindAudio(a)
	BindAudio(b)
	ApplyAudio(settings.Settings{MasterVolume: 0.5})
	if a.Volume() != 0.25 || b.Volume() != 0.25 {
		t.Fatalf("a=%v b=%v", a.Volume(), b.Volume())
	}
	UnbindAudio(a)
	UnbindAudio(b)
	ApplyAudio(settings.Settings{MasterVolume: 0.9})
	if a.Volume() != 0.25 || b.Volume() != 0.25 {
		t.Fatal("an unbound system still follows the slider")
	}
}
