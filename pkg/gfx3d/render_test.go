package gfx3d

import (
	"image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// A cube seen from a 3/4 view: three faces towards the camera, three away. The
// test asserts the counts the renderer reports, which is what the HUD and the
// headless state line read.
func TestDrawCullsBackFaces(t *testing.T) {
	dst := ebiten.NewImage(160, 120)
	w := New()
	w.Add(&Object{Name: "crate", Mesh: Cube(2)})
	cam := Orbit(V3(0, 0, 0), 0.6, 0.35, 8)

	st := w.Draw(dst, image.Rect(0, 0, 160, 120), cam)
	if st.Objects != 1 || st.Tris != 12 {
		t.Fatalf("expected 1 object of 12 triangles, got %d objects %d triangles", st.Objects, st.Tris)
	}
	if st.Culled != 6 {
		t.Fatalf("a cube shows three of six faces, so 6 triangles should be culled, got %d", st.Culled)
	}
	if st.Drawn != 6 {
		t.Fatalf("6 triangles should be drawn, got %d", st.Drawn)
	}
	if st.Batches != 1 {
		t.Fatalf("one solid-colour mesh is one batch, got %d", st.Batches)
	}
}

func TestDrawRespectsDoubleSided(t *testing.T) {
	dst := ebiten.NewImage(64, 64)
	w := New()
	w.Add(&Object{Name: "leaf", Mesh: Cube(1), Mat: Material{DoubleSided: true}})
	cam := Orbit(V3(0, 0, 0), 0.6, 0.35, 6)
	st := w.Draw(dst, image.Rect(0, 0, 64, 64), cam)
	if st.Culled != 0 || st.Drawn != 12 {
		t.Fatalf("a two-sided cube draws all 12 triangles, got %d culled %d drawn", st.Culled, st.Drawn)
	}
}

func TestDrawSubdividesTexturedTriangles(t *testing.T) {
	dst := ebiten.NewImage(240, 240)
	tex := ebiten.NewImage(8, 8)
	tex.Fill(color.White)

	// One big textured quad facing the camera: its single pair of triangles is
	// far larger than the split threshold, so it must be cut up.
	w := New()
	w.Add(&Object{Name: "card", Mesh: Quad(20, 20), Mat: Material{Texture: tex}})
	cam := Orbit(V3(0, 0, 0), 0, 0, 10)
	st := w.Draw(dst, image.Rect(0, 0, 240, 240), cam)
	if st.Subdivided == 0 {
		t.Fatal("a screen-filling textured quad must be subdivided")
	}
	if st.Drawn <= 2 {
		t.Fatalf("expected more than the original two triangles, got %d", st.Drawn)
	}

	// The same quad without a texture is flat colour: no subdivision, no waste.
	flat := New()
	flat.Add(&Object{Name: "flat", Mesh: Quad(20, 20)})
	if got := flat.Draw(dst, image.Rect(0, 0, 240, 240), cam); got.Subdivided != 0 {
		t.Fatalf("a solid triangle needs no splitting, got %d", got.Subdivided)
	}
}

func TestDrawClipsAndSurvivesInsideTheProp(t *testing.T) {
	dst := ebiten.NewImage(64, 64)
	w := New()
	w.Add(&Object{Name: "crate", Mesh: Cube(4)})
	// The eye sits inside the cube: every face is behind or straddles the near
	// plane, which must produce clipped triangles instead of a panic.
	cam := Camera{Pos: V3(0, 0, 0), Target: V3(0, 0, 1)}
	st := w.Draw(dst, image.Rect(0, 0, 64, 64), cam)
	if st.Objects != 1 {
		t.Fatalf("the object should still be counted, got %d", st.Objects)
	}
	if st.Drawn == 0 && st.Culled == 0 {
		t.Fatal("triangles either draw or cull; neither happened")
	}
}

func TestDrawRejectsAnEmptyRect(t *testing.T) {
	dst := ebiten.NewImage(32, 32)
	w := New()
	w.Add(&Object{Name: "crate", Mesh: Cube(1)})
	if st := w.Draw(dst, image.Rect(0, 0, 0, 0), Camera{}); st.Objects != 0 || st.Drawn != 0 {
		t.Fatalf("an empty rect draws nothing, got %+v", st)
	}
}

func TestWorldLookupAndSpin(t *testing.T) {
	w := New()
	o := w.Add(&Object{Name: "idol", Mesh: Cube(1), Spin: 2})
	if w.Count() != 1 || w.Get("idol") != o {
		t.Fatal("Add and Get should agree")
	}
	w.Tick(0.5)
	if o.Rot.X != 1 {
		t.Fatalf("half a second of spin at 2 rad/s is 1 rad, got %v", o.Rot.X)
	}
	w.SetSpin("idol", 0)
	w.Tick(1)
	if o.Rot.X != 1 {
		t.Fatalf("a stopped prop must not move, got %v", o.Rot.X)
	}
	if !w.Remove("idol") || w.Count() != 0 {
		t.Fatal("Remove should drop the object")
	}
	if w.Remove("idol") {
		t.Fatal("removing twice must report false")
	}
}

// The projection is where texture coordinates used to be dropped: every
// textured triangle then sampled one texel, which read as "the texture is not
// showing" (or, when that texel happened to be transparent, as "the object is
// missing"). Reading pixels back is not an option in a test — Ebiten refuses
// sampling an image outside the game loop — so the check is on the vertices the
// pass would emit, which is the same failure one step earlier.
func TestProjectCarriesUV(t *testing.T) {
	cam := Orbit(V3(0, 0, 0), 0, 0, 4)
	p := &pass{
		proj:   cam.Proj(1),
		width:  64,
		height: 64,
		st:     &Stats{},
	}

	for _, uv := range []Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0.25, Y: 0.75}, {X: 1, Y: 1}} {
		// A point in front of the camera, expressed in view space already: the
		// camera looks down -Z, so -1 is in front.
		v := viewVert{p: Vec3{X: uv.X - 0.5, Y: uv.Y - 0.5, Z: -1}, uv: uv}
		got, ok := p.project(v)
		if !ok {
			t.Fatalf("uv %v: point in front of the camera was rejected", uv)
		}
		if got.u != uv.X || got.v != uv.Y {
			t.Fatalf("uv %v came out as (%v,%v): the projection dropped the texture coordinates",
				uv, got.u, got.v)
		}
		// And the vertex it turns into has to keep them too.
		if sv := got.vert(color.RGBA{A: 255}); sv.u != uv.X || sv.v != uv.Y {
			t.Fatalf("uv %v lost in the screen vertex: (%v,%v)", uv, sv.u, sv.v)
		}
	}

	// Clipping against the near plane interpolates the attributes it keeps, which
	// is the other place a UV can quietly disappear.
	a := viewVert{p: Vec3{Z: -0.05}, uv: Vec2{X: 0, Y: 0}}
	b := viewVert{p: Vec3{Z: -1}, uv: Vec2{X: 1, Y: 1}}
	c := viewVert{p: Vec3{X: 1, Y: 1, Z: -1}, uv: Vec2{X: 0, Y: 1}}
	poly := clipNear(&[3]viewVert{a, b, c}, 0.1)
	if len(poly) == 0 {
		t.Fatal("a triangle straddling the near plane should keep a piece")
	}
	for _, v := range poly {
		if v.uv == (Vec2{}) && v.p != (Vec3{}) {
			t.Fatalf("clipping dropped the uv of %v", v.p)
		}
	}
}
