package render

// Screen-space geometry, the part of the renderer an agent actually reads.
// Frame snapshots report where a sprite landed on the canvas, and a hit test
// clicks there; both depend on these two projections, not on the blit. Pure
// matrices, so no GPU is needed to pin them.

import (
	"image"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
)

func TestScreenRectOfTextureTranslates(t *testing.T) {
	var m ebiten.GeoM
	m.Translate(-10, 20)
	got := screenRectOfTexture(m, image.Rect(0, 0, 16, 8))
	want := [4]float64{-10, 20, 16, 8}
	if got != want {
		t.Errorf("rect = %v, want %v", got, want)
	}
}

func TestScreenRectOfTextureScalesTheSize(t *testing.T) {
	var m ebiten.GeoM
	m.Scale(3, 2)
	got := screenRectOfTexture(m, image.Rect(0, 0, 10, 10))
	if got[2] != 30 || got[3] != 20 {
		t.Errorf("scaled size = (%v, %v), want (30, 20)", got[2], got[3])
	}
}

// A rotated sprite reports its bounding box, not its outline: a picker clicking
// "the middle of the fox" must hit a solid rectangle, gaps between limbs
// notwithstanding.
func TestScreenRectOfTextureRotatedIsTheBoundingBox(t *testing.T) {
	var m ebiten.GeoM
	m.Translate(-8, -8)
	m.Rotate(math.Pi / 4) // 45°: the box grows by sqrt(2) on both axes
	got := screenRectOfTexture(m, image.Rect(0, 0, 16, 16))
	const side = 16 * math.Sqrt2
	if math.Abs(got[2]-side) > 1e-9 || math.Abs(got[3]-side) > 1e-9 {
		t.Errorf("rotated box = (%v, %v), want (%v, %v)", got[2], got[3], side, side)
	}
}

// A sub-rectangle source must be projected at its own size, not the atlas size.
func TestScreenRectOfTextureUsesSubRect(t *testing.T) {
	var m ebiten.GeoM
	got := screenRectOfTexture(m, image.Rect(32, 16, 48, 24))
	if got != [4]float64{32, 16, 16, 8} {
		t.Errorf("sub-rect = %v, want {32 16 16 8}", got)
	}
}

// A culled sprite was never drawn, so its screen rect comes from the camera
// alone. That is how a tool tells "off screen to the left" from "nowhere".
func TestScreenRectOfWorldProjectsThroughCamera(t *testing.T) {
	var cam ebiten.GeoM
	cam.Translate(-100, -50) // camera scrolled right and down
	got := screenRectOfWorld(cam, core.R(120, 60, 16, 16))
	if got != [4]float64{20, 10, 16, 16} {
		t.Errorf("screen rect = %v, want {20 10 16 16}", got)
	}
}

// The bounding box of a non-translating camera is the box of the four projected
// corners, which is what makes an isometric squash read correctly.
func TestScreenRectOfWorldHandlesSquash(t *testing.T) {
	var cam ebiten.GeoM
	cam.Scale(1, 0.5) // isometric-style vertical squash
	got := screenRectOfWorld(cam, core.R(0, 0, 20, 20))
	if got != [4]float64{0, 0, 20, 10} {
		t.Errorf("squashed rect = %v, want {0 0 20 10}", got)
	}
}

// CullPadding is the slack that keeps a sprite straddling the right edge alive.
// Pinning the number, not just its existence, keeps screen shake from popping.
func TestCullPaddingIsSmallButNonZero(t *testing.T) {
	if CullPadding <= 0 || CullPadding > 16 {
		t.Fatalf("CullPadding = %v, want (0, 16]", CullPadding)
	}
	view := core.R(0, 0, 480, 270).Expand(CullPadding)
	// A sprite whose bounds start just past the right edge but inside the pad
	// must survive.
	edge := core.R(480+1, 100, 16, 16)
	if !edge.Intersects(view) {
		t.Error("a sprite inside the pad was culled")
	}
	// Well outside, it goes.
	if core.R(600, 100, 16, 16).Intersects(view) {
		t.Error("a sprite far outside the view survived")
	}
}
