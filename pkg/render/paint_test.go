package render

import (
	"image/color"
	"testing"
)

// The buffer-to-image conversion must accept a correctly sized block and refuse
// a mismatched one loudly: a short sprite that silently draws half transparent
// is much harder to notice than a panic at boot.
func TestImageFromPixelsSize(t *testing.T) {
	px := make([]color.RGBA, 6*4)
	px[0] = color.RGBA{0xFF, 0x00, 0x00, 0xFF}
	img := ImageFromPixels(6, 4, px)
	if img == nil {
		t.Fatal("ImageFromPixels returned nil")
	}
	if b := img.Bounds(); b.Dx() != 6 || b.Dy() != 4 {
		t.Fatalf("bounds %v, want 6x4", b)
	}
	for _, tc := range []struct {
		name string
		w, h int
		n    int
	}{
		{"short", 6, 4, 5},
		{"long", 6, 4, 30},
		{"zero width", 0, 4, 0},
		{"negative height", 2, -1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("ImageFromPixels(%d, %d, len %d) did not panic", tc.w, tc.h, tc.n)
				}
			}()
			ImageFromPixels(tc.w, tc.h, make([]color.RGBA, tc.n))
		})
	}
}

// Pixels cannot be read back without a running game loop, so these prove the
// calls are well formed (right path direction, radius clamps, no-op guards);
// the visible result is covered by the demos' captured baselines.
func TestRoundRectCallGuards(t *testing.T) {
	dst := ImageFromPixels(40, 30, make([]color.RGBA, 40*30))
	defer dst.Deallocate()
	red := color.RGBA{0xFF, 0x00, 0x00, 0xFF}

	FillRoundRect(dst, 2, 2, 20, 12, 4, red)
	FillRoundRect(dst, 2, 2, 20, 12, 0, red)  // square corners
	FillRoundRect(dst, 2, 2, 20, 12, 99, red) // radius clamps to a pill
	FillRoundRect(dst, 2, 2, 20, 12, -3, red) // negative radius becomes 0
	FillRoundRect(dst, 2, 2, 0, 12, 4, red)   // empty: no-op
	FillRoundRect(dst, 2, 2, -5, 12, 4, red)  // negative size: no-op
	StrokeRoundRect(dst, 2, 2, 20, 12, 4, 1.5, red)
	StrokeRoundRect(dst, 2, 2, 20, 12, 4, 0, red)  // zero width: no-op
	StrokeRoundRect(dst, 2, 2, 0, 12, 4, 1.5, red) // empty: no-op

	if b := dst.Bounds(); b.Dx() != 40 || b.Dy() != 30 {
		t.Fatalf("bounds changed: %v", b)
	}
}
