package engine

import "testing"

func TestFitCanvasPicksLargestIntegerFactor(t *testing.T) {
	cases := []struct {
		name       string
		outW, outH int
		wantScale  int
	}{
		{"exact 3x", 1440, 810, 3},
		{"exact 4x", 1920, 1080, 4},
		{"taller window is limited by width", 1440, 900, 3},
		{"wider window is limited by height", 1600, 810, 3},
		{"tiny window clamps to 1", 100, 100, 1},
		{"one pixel short of 4x", 1919, 1079, 3},
	}
	for _, tc := range cases {
		got, _, _ := FitCanvas(480, 270, tc.outW, tc.outH)
		if got != tc.wantScale {
			t.Errorf("%s: FitCanvas(480,270,%d,%d) scale = %d, want %d", tc.name, tc.outW, tc.outH, got, tc.wantScale)
		}
	}
}

func TestFitCanvasCentresTheCanvas(t *testing.T) {
	scale, offX, offY := FitCanvas(480, 270, 1440, 900)
	if scale != 3 {
		t.Fatalf("expected scale 3, got %d", scale)
	}
	if offX != 0 || offY != 45 {
		t.Fatalf("expected offset (0,45), got (%d,%d)", offX, offY)
	}
}

func TestToLogicalInvertsPresent(t *testing.T) {
	s := NewScreen(480, 270)
	s.Scale, s.OffsetX, s.OffsetY = FitCanvas(480, 270, 1440, 900)

	x, y := s.ToLogical(s.OffsetX+30, s.OffsetY+300)
	if x != 10 || y != 100 {
		t.Fatalf("expected logical (10,100), got (%d,%d)", x, y)
	}
}

func TestFitCanvasGuardsAgainstZeroSizes(t *testing.T) {
	scale, offX, offY := FitCanvas(0, 0, 100, 100)
	if scale != 1 || offX != 0 || offY != 0 {
		t.Fatalf("expected fallback (1,0,0), got (%d,%d,%d)", scale, offX, offY)
	}
}
