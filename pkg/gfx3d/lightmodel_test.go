package gfx3d

// The light model and the two scene-shape guarantees it gained, pinned.
//
// Both of these came out of an art pass: a room lit by floor lamps had black
// walls and black pillars, and two props that "did not draw" were a scale sign
// and a winding, neither of which had said anything. The tests are cheap and the
// bugs were not.

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// shade is the pixel-stage light for one normal, with no shadow map and no
// point lights unless the caller made a shader with them.
func shadeOf(sh *shader, n Vec3) float64 {
	r, _, _ := sh.light(n, V3(0, 0, 0))
	return r
}

// A vertical face level with a lamp is exactly perpendicular to it, so plain
// Lambert gives it nothing and it falls back to ambient: that is why every wall
// in the Ring was the same flat slab. Wrap hands it a share of the lamp instead.
func TestWrapLightsAFaceThatIsLevelWithTheLamp(t *testing.T) {
	lamps := []PointLight{{Pos: V3(0, 0, 3), Radius: 8, Intensity: 1}}
	// The key light is switched off (pointing away from every normal below) so
	// the numbers are the lamp's alone.
	key := V3(0, 1, 0)
	flat := &shader{ambient: 0.2, dir: key, lights: lamps}
	wrapped := &shader{ambient: 0.2, dir: key, lights: lamps, wrap: DefaultWrap}
	dark := &shader{ambient: 0.2, dir: key, wrap: DefaultWrap}

	side := V3(1, 0, 0) // level with the lamp at (0,0,3): n·L is exactly zero
	if got := shadeOf(flat, side); got > 0.201 {
		t.Fatalf("plain Lambert should leave a level face at ambient, got %.3f", got)
	}
	if got := shadeOf(wrapped, side); got <= 0.25 {
		t.Fatalf("wrap should lift a level face well above ambient, got %.3f", got)
	}

	// A face aimed away from the lamp must get nothing from it: wrap is softness,
	// not a second lamp.
	away := V3(0, 0, -1)
	if a, b := shadeOf(wrapped, away), shadeOf(dark, away); a > b+1e-9 {
		t.Fatalf("a face aimed away must not gain light: %.3f vs %.3f", a, b)
	}
	// And a face aimed straight at the lamp must keep its full value, or wrap
	// would be dimming the room instead of filling in the sides.
	toward := V3(0, 0, 1)
	if got, plain := shadeOf(wrapped, toward), shadeOf(flat, toward); got < plain-1e-9 {
		t.Fatalf("wrap must not dim a face aimed at the lamp: %.3f < %.3f", got, plain)
	}
}

// The ambient term should know which way a surface points: the floor of a room
// is lit, the ceiling under it is not, and a wall sits between.
func TestHemisphereSeparatesFloorFromWall(t *testing.T) {
	flat := &shader{ambient: 0.4}
	hemi := &shader{ambient: 0.4, hemi: 1}

	up, side, down := V3(0, -1, 0), V3(1, 0, 0), V3(0, 1, 0)
	if a, b := shadeOf(flat, up), shadeOf(flat, down); a != b {
		t.Fatalf("a flat ambient term must not depend on the normal: %v vs %v", a, b)
	}
	if shadeOf(hemi, up) <= shadeOf(hemi, side) || shadeOf(hemi, side) <= shadeOf(hemi, down) {
		t.Fatalf("hemisphere must order floor > wall > underside, got %v %v %v",
			shadeOf(hemi, up), shadeOf(hemi, side), shadeOf(hemi, down))
	}
	if got := shadeOf(hemi, up); got < 0.4-1e-9 {
		t.Fatalf("the up-facing surface should keep the full ambient, got %v", got)
	}
}

// Quad and Plane are sheets with one winding. A floor decal laid flat points its
// back at the camera, and without this flag it was culled with no error at all.
func TestFlatPrimitivesAreTwoSided(t *testing.T) {
	if !Quad(1, 1).TwoSided {
		t.Fatal("Quad must be two-sided: a card seen from behind is still a card")
	}
	if !Plane(4, 4, 1, 1).TwoSided {
		t.Fatal("Plane must be two-sided: seen from below a floor is still a floor")
	}
	if Cube(1).TwoSided || Box(1, 1, 1).TwoSided {
		t.Fatal("a solid must keep culling its back faces")
	}

	// The pixel-level proof: a ground plane under the camera draws nothing when
	// the camera is below it unless the mesh is two-sided.
	dst := ebiten.NewImage(64, 64)
	w := New()
	w.Add(&Object{Name: "floor", Mesh: Plane(20, 20, 2, 2)})
	under := Orbit(V3(0, 3, 0), 0.4, -0.5, 6) // eye below y=0 (down is +Y)
	st := w.Draw(dst, image.Rect(0, 0, 64, 64), under)
	if st.Drawn == 0 {
		t.Fatal("a plane seen from below drew nothing: it is still being culled")
	}
}

// The audit is the question a picture cannot answer. A prop whose whole box sits
// under the floor draws nothing; before this it looked exactly like a prop that
// had never been added.
//
// The mistake this catches is the anchor one: solids are centred, so standing a
// 3-tall pillar on the floor means y = -1.5, and writing y = +2 instead — the
// sign flip that every +Y-is-down codebase eventually gets — buries it whole.
func TestAuditNamesThePropUnderTheFloor(t *testing.T) {
	w := New()
	w.Add(&Object{Name: "pillar.sunk", Mesh: Taper(1, 1, 0.8, 0.8, 3), Pos: V3(0, 2, 0)})
	w.Add(&Object{Name: "rubble.fine", Mesh: Box(0.5, 0.5, 0.5), Pos: V3(1, -0.1, 1)})
	w.Add(&Object{Name: "actor.hidden", Mesh: Cube(1), Pos: V3(0, -40, 0), Hidden: true})

	// The room ends at the floor plane (y = 0, +Y is down), so anything whose box
	// starts below that line cannot be seen from inside it.
	room := func() (Vec3, Vec3) { return V3(-9, -6, -9), V3(9, 0, 9) }
	lo, hi := room()
	got := w.Audit(lo, hi)
	if len(got) != 1 || got[0] != "pillar.sunk" {
		t.Fatalf("audit should name exactly the sunk pillar, got %v", got)
	}

	// And it must not cry wolf on a billboard or on a prop that is fine.
	mn, mx := w.Objects[1].AABB()
	if mn.Y > mx.Y || mn.Y > 0 {
		t.Fatalf("a box standing on the floor should start above it, got %v..%v", mn.Y, mx.Y)
	}
}
