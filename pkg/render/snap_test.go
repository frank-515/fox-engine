package render

// Pixel snapping. A camera that follows smoothly produces a fractional
// translation, and a fractional translation of a pixel-art scene is the flicker
// known as shimmer: every tile edge lands between two pixels, so seams open and
// close by one pixel as the camera moves. Rounding the translation to whole
// pixels removes it. These tests pin the geometry, not the picture, so they run
// without a GPU.

import (
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestSnapRoundsPureTranslation(t *testing.T) {
	// A camera at rest position 3.6 is what the follow curve produces while the
	// player walks; the sprite must still land on a whole pixel.
	var m ebiten.GeoM
	m.Translate(-373.571, -135.4)
	snapTranslation(&m)

	x, y := m.Apply(0, 0)
	if x != -374 || y != -135 {
		t.Fatalf("origin = (%.3f, %.3f), want (-374, -135)", x, y)
	}
}

func TestSnapKeepsIntegersAlone(t *testing.T) {
	var m ebiten.GeoM
	m.Translate(12, -40)
	before := m
	snapTranslation(&m)
	if m != before {
		t.Fatalf("an already integral translation was changed: %v -> %v", before, m)
	}
}

func TestSnapLeavesRotationAndScaleAlone(t *testing.T) {
	cases := map[string]func(m *ebiten.GeoM){
		"rotation": func(m *ebiten.GeoM) { m.Rotate(0.3); m.Translate(3.4, 5.6) },
		"scale":    func(m *ebiten.GeoM) { m.Scale(1.7, 1.7); m.Translate(3.4, 5.6) },
		"iso": func(m *ebiten.GeoM) {
			// The isometric projection is a shear plus a scale: rounding its
			// translation would move the grid off the drawing, so it is skipped.
			m.Scale(1, 0.5)
			m.Skew(1, 0)
			m.Translate(3.4, 5.6)
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			var m ebiten.GeoM
			build(&m)
			before := m
			snapTranslation(&m)
			if m != before {
				t.Fatalf("transform was snapped: %v -> %v", before, m)
			}
		})
	}
}

// A sprite drawn through a snapped camera must land on whole pixels, which is
// the property the shader-free pixel look depends on.
func TestSnappedCameraPutsSpritesOnWholePixels(t *testing.T) {
	var m ebiten.GeoM
	m.Translate(-99.25, -7.75) // camera
	m.Translate(120.5, 16.125) // sprite position, itself fractional
	snapTranslation(&m)

	x, y := m.Apply(0, 0)
	if math.Abs(x-math.Round(x)) > 1e-9 || math.Abs(y-math.Round(y)) > 1e-9 {
		t.Fatalf("sprite origin = (%.4f, %.4f), want whole pixels", x, y)
	}
}
