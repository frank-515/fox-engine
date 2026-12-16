package gfx3d

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// A billboard cut-out is painted facing one way and an actor walks both ways.
// The card's texture coordinates are what decides which way it reads, so they
// are built by one function and pinned here: a flip has to swap u and leave v
// alone, or the sprite is mirrored *and* upside down.
func TestBillboardUVsFlipOnlyHorizontal(t *testing.T) {
	up := billboardUVs(false)
	flipped := billboardUVs(true)
	if up[0] != V2(0, 0) || up[1] != V2(1, 0) || up[2] != V2(1, 1) || up[3] != V2(0, 1) {
		t.Fatalf("unflipped corners are %v; the texture must be read the way it was drawn", up)
	}
	for i := range up {
		if up[i].Y != flipped[i].Y {
			t.Fatalf("corner %d: v changed from %v to %v; a horizontal flip must not move v", i, up[i], flipped[i])
		}
		if up[i].X == flipped[i].X {
			t.Fatalf("corner %d: u did not change, so nothing flipped", i)
		}
	}
}

// FlipX is a billboard property; a mesh must ignore it rather than silently
// mirror (which would flip the winding and turn its front faces into back faces).
func TestMeshIgnoresFlipX(t *testing.T) {
	cam := Orbit(V3(0, 0, 0), 0.6, 0.9, 6)
	dst := ebiten.NewImage(64, 64)
	w := New()
	w.Add(&Object{Name: "crate", Mesh: Cube(1), Mat: Material{FlipX: true}})
	st := w.Draw(dst, image.Rect(0, 0, 64, 64), cam)
	if st.Drawn != 6 {
		t.Fatalf("a cube still shows three of six faces, got %d drawn", st.Drawn)
	}
}
