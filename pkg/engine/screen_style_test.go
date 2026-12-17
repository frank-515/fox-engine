package engine

import (
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// The engine is not a pixel-art engine with a smoothing switch bolted on: the
// scale and the sampling are two independent choices, and each half is a pure
// function so it can be checked without a window.

// A painted or vector canvas is drawn at the resolution it wants, so the present
// scale is whatever fits — 1280x720 into 1600x1000 is 1.25x, a number no integer
// scheme can express without bars or cropping.
func TestFitCanvasFloatScalesFractionally(t *testing.T) {
	scale, ox, oy := FitCanvasFloat(1280, 720, 1600, 1000)
	if math.Abs(scale-1.25) > 1e-9 {
		t.Fatalf("scale = %v, want 1.25", scale)
	}
	// 1600 - 1280*1.25 = 0, and 1000 - 720*1.25 = 100, so 50 above and below.
	if ox != 0 || oy != 50 {
		t.Fatalf("offset = (%v,%v), want (0,50)", ox, oy)
	}
}

// The other direction: the scale follows the tighter axis, and the offset is a
// fraction too, because the leftover rarely halves evenly.
func TestFitCanvasFloatCentresOnTheTighterAxis(t *testing.T) {
	scale, ox, oy := FitCanvasFloat(480, 270, 1280, 810)
	if math.Abs(scale-1280.0/480.0) > 1e-9 {
		t.Fatalf("scale = %v, want %v", scale, 1280.0/480.0)
	}
	if ox != 0 {
		t.Fatalf("ox = %v, want 0", ox)
	}
	// 810 - 270*2.6667 = 90, halved is 45 exactly; the vertical fit is the
	// looser axis here, so all the slack is in the bars.
	if math.Abs(oy-45) > 1e-9 {
		t.Fatalf("oy = %v, want 45", oy)
	}
}

// A window smaller than the canvas crops instead of shrinking the picture to a
// speck. The crop is centred, so the offsets go negative — the same arithmetic
// the integer path does, and the reason a caller cannot assume an offset is a
// bar width.
func TestFitCanvasFloatNeverGoesBelowOne(t *testing.T) {
	scale, ox, oy := FitCanvasFloat(1280, 720, 640, 360)
	if scale != 1 {
		t.Fatalf("scale = %v, want 1", scale)
	}
	if ox != -320 || oy != -180 {
		t.Fatalf("offset = (%v,%v), want (-320,-180)", ox, oy)
	}
}

// Sampling follows the style unless a game overrides it: smooth art at an
// integer scale still wants linear, and pixel art through a fractional window
// sometimes wants to stay blocky.
func TestSampleFilterFollowsStyleThenOverride(t *testing.T) {
	cases := []struct {
		style  Style
		filter TextureFilter
		want   ebiten.Filter
	}{
		{StylePixel, FilterAuto, ebiten.FilterNearest},
		{StyleSmooth, FilterAuto, ebiten.FilterLinear},
		{StyleSmooth, FilterNearest, ebiten.FilterNearest},
		{StylePixel, FilterLinear, ebiten.FilterLinear},
	}
	for _, c := range cases {
		s := NewScreen(480, 270)
		s.Style, s.Filter = c.style, c.filter
		if got := s.SampleFilter(); got != c.want {
			t.Errorf("%v/%v: filter = %v, want %v", c.style, c.filter, got, c.want)
		}
	}
}

// Under the smooth style the interface layer still refuses the camera's
// sub-pixel remainder — text that slides half a pixel reads as a shiver even
// when it is sampled linearly — but nothing is rounded: the world's slide is
// applied to a fractional scale, so it is a smooth translation and not a
// one-device-pixel hop.
func TestSmoothStyleKeepsTheLayerContract(t *testing.T) {
	s := NewScreen(480, 270)
	s.Style = StyleSmooth
	s.ScaleF, s.Scale = 2.5, 3 // the rounded copy exists only for pixel thinkers
	s.originX, s.originY = 20, 7.5
	s.presented = true
	s.OffX, s.OffY = 0.4, 0

	wx, wy := s.LayerOffset(true)
	if math.Abs(wx-(20+0.4*2.5)) > 1e-9 || wy != 7.5 {
		t.Fatalf("world = (%v,%v), want (21,7.5)", wx, wy)
	}
	ux, uy := s.LayerOffset(false)
	if ux != 20 || uy != 7.5 {
		t.Fatalf("interface = (%v,%v), want (20,7.5)", ux, uy)
	}
}

// Before the first present there is no layout, so the fields a caller set by
// hand are the answer — and a fresh screen must not divide by zero.
func TestLayerOffsetBeforePresentFallsBackToFields(t *testing.T) {
	s := NewScreen(480, 270)
	s.Scale, s.OffsetX, s.OffsetY = 2, 8, 4
	if x, y := s.LayerOffset(false); x != 8 || y != 4 {
		t.Fatalf("offset = (%v,%v), want (8,4)", x, y)
	}
	if x, y := NewScreen(480, 270).LayerOffset(true); x != 0 || y != 0 {
		t.Fatalf("fresh screen offset = (%v,%v), want (0,0)", x, y)
	}
}

// A window point maps back to the canvas by the fractional scale, and rounds
// towards negative infinity: a click left of the canvas is column -1, never 0.
func TestToLogicalFloorsUnderAFractionalScale(t *testing.T) {
	s := NewScreen(480, 270)
	s.Style = StyleSmooth
	s.ScaleF = 2.5
	s.OffsetX, s.OffsetY = 3, 5
	s.presented = true
	s.originX, s.originY = 3, 5

	if x, y := s.ToLogical(3+25, 5+25); x != 10 || y != 10 {
		t.Fatalf("ToLogical = (%d,%d), want (10,10)", x, y)
	}
	// Two device pixels to the left of the canvas is -0.8 canvas pixels, which is
	// column -1: it must not read as the first column.
	if x, _ := s.ToLogical(1, 5); x != -1 {
		t.Fatalf("left of canvas: x = %d, want -1", x)
	}
}
