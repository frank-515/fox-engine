package engine

import (
	"math"
	"testing"
)

// The two layers round differently, and that is the entire reason there are two.
//
// Pixel proof needs a window, so the policy is a function and this is its test:
// the world takes the camera's sub-pixel remainder scaled up, the interface
// layer takes the integer centring offset and nothing else. Same frame, same
// Scale, same OffX — one moves, one cannot.
func TestWorldSlidesButInterfaceDoesNot(t *testing.T) {
	s := NewScreen(480, 270)
	s.Scale, s.OffsetX, s.OffsetY = 3, 40, 12
	s.OffX, s.OffY = 0.5, 0.25

	wx, wy := s.LayerOffset(true)
	if want := 40 + 0.5*3; wx != want {
		t.Fatalf("world x = %v, want %v: the fraction is a canvas distance and has to be scaled", wx, want)
	}
	if want := 12 + 0.25*3; wy != want {
		t.Fatalf("world y = %v, want %v", wy, want)
	}

	ux, uy := s.LayerOffset(false)
	if ux != 40 || uy != 12 {
		t.Fatalf("interface offset = %v,%v, want the integer centring 40,12", ux, uy)
	}

	// The property that removes the shiver: whatever the camera does, the
	// interface lands on the same whole numbers.
	for _, off := range []float64{0, 0.01, 0.33, 0.5, 0.99} {
		s.OffX, s.OffY = off, off
		x, y := s.LayerOffset(false)
		if math.Abs(x-40) > 1e-12 || math.Abs(y-12) > 1e-12 {
			t.Fatalf("interface moved with the camera at offset %v: %v,%v", off, x, y)
		}
	}
	// And the fraction survives: with SS=3 the world can sit on a third of a
	// canvas pixel, which is one device pixel — the difference between gliding
	// and stepping.
	s.OffX = 1.0 / 3.0
	if wx, _ := s.LayerOffset(true); math.Abs(wx-(40+1)) > 1e-12 {
		t.Fatalf("a third of a canvas pixel at 3x should be one device pixel, got %v", wx)
	}
}

// With no fraction — a camera that happens to have landed on a whole pixel —
// the layers agree, which is what keeps a still frame byte-identical to what it
// was before the split.
func TestLayersAgreeAtRest(t *testing.T) {
	s := NewScreen(480, 270)
	s.Scale, s.OffsetX, s.OffsetY = 2, 8, 4
	wx, wy := s.LayerOffset(true)
	ux, uy := s.LayerOffset(false)
	if wx != ux || wy != uy {
		t.Fatalf("at rest the layers should coincide: world %v,%v interface %v,%v", wx, wy, ux, uy)
	}
}
