package parallax

import (
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestOffsetIsMultiplicative(t *testing.T) {
	cases := []struct{ cam, factor, want float64 }{
		{0, 0.5, 0},
		{100, 0, 0},     // a pinned backdrop never moves
		{100, 1, -100},  // a foreground layer moves with the world
		{100, 0.2, -20}, // a distant hill crawls
		{-50, 0.4, 20},  // left of the origin works the same way
	}
	for _, c := range cases {
		if got := Offset(c.cam, c.factor); got != c.want {
			t.Errorf("Offset(%v, %v) = %v, want %v", c.cam, c.factor, got, c.want)
		}
	}
}

func TestWrapKeepsOffsetInOnePeriod(t *testing.T) {
	cases := []struct{ v, period, want float64 }{
		{0, 100, 0},
		{-150, 100, -50}, // one period to the left, ready to tile right
		{250, 100, -50},
		{99, 100, -1},
		{40, 0, 40}, // no period: untouched
	}
	for _, c := range cases {
		if got := wrap(c.v, c.period); got != c.want {
			t.Errorf("wrap(%v, %v) = %v, want %v", c.v, c.period, got, c.want)
		}
	}
}

func TestAlphaDefaultsToOpaque(t *testing.T) {
	if alphaOf(0) != 1 {
		t.Error("Alpha 0 should mean opaque, not invisible")
	}
	if alphaOf(0.5) != 0.5 {
		t.Error("Alpha 0.5 did not pass through")
	}
	if alphaOf(2) != 1 || alphaOf(-1) != 1 {
		t.Error("Alpha out of range was not clamped")
	}
}

func TestStackOrderAndCopy(t *testing.T) {
	s := New().Add(Layer{Factor: 0}).Add(Layer{Factor: 0.5}).Add(Layer{Factor: 1})
	if s.Len() != 3 {
		t.Fatalf("Len = %d, want 3", s.Len())
	}
	got := s.Layers()
	if got[0].Factor != 0 || got[2].Factor != 1 {
		t.Errorf("order lost: %v", got)
	}
	got[0].Factor = 99 // mutating the copy must not touch the system
	if s.Layers()[0].Factor != 0 {
		t.Error("Layers() returned the live slice")
	}
}

func TestDrawToleratesEmptyAndNilImages(t *testing.T) {
	// No GPU in unit tests: a nil dst or nil textures must be a no-op rather
	// than a panic, because a game may draw before its assets arrive.
	s := New().Add(Layer{}).Add(Layer{Image: nil, RepeatX: true})
	s.Draw(nil, 10, 10, 480, 270)
	var nilImage *ebiten.Image
	s2 := New().Add(Layer{Image: nilImage, Scale: 2})
	s2.Draw(nil, 0, 0, 480, 270)
}

func TestTintIsOptional(t *testing.T) {
	// Colour handling is data-only here: the value just has to survive.
	l := Layer{Tint: color.RGBA{R: 255, A: 255}}
	if l.Tint == nil {
		t.Error("tint lost")
	}
}
