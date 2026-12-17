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

// The reason the renderer rasterises: two triangles at different depths, one
// covering the other. With the painter's sort this was decided per triangle by
// average depth; here the nearer one wins per pixel, and the pixel the further
// triangle lost is counted as occluded.
func TestDepthBufferKeepsTheNearTriangle(t *testing.T) {
	f := &frame{}
	f.resize(32, 32)
	f.begin()

	near := rVert{x: 0, y: 0, invW: 1.0 / 2.0, visible: true}
	nearB := rVert{x: 31, y: 0, invW: 1.0 / 2.0, visible: true}
	nearC := rVert{x: 0, y: 31, invW: 1.0 / 2.0, visible: true}
	far := rVert{x: 0, y: 0, invW: 1.0 / 8.0, visible: true}
	farB := rVert{x: 31, y: 0, invW: 1.0 / 8.0, visible: true}
	farC := rVert{x: 0, y: 31, invW: 1.0 / 8.0, visible: true}

	sh := &shader{ambient: 1}
	red := color.RGBA{R: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}

	if wrote, _ := f.raster(far, farB, farC, surf{tex: nil, tint: blue, unlit: true, blend: BlendOpaque}, sh, 0); wrote == 0 {
		t.Fatal("the far triangle should cover something first")
	}
	wrote, occ := f.raster(near, nearB, nearC, surf{tex: nil, tint: red, unlit: true, blend: BlendOpaque}, sh, 0)
	if wrote == 0 {
		t.Fatal("the near triangle must draw over the far one")
	}
	if occ != 0 {
		t.Fatalf("the near triangle is in front of everything, so nothing can occlude it; got %d", occ)
	}
	// Top-left pixel belongs to both; the near one is red.
	i := 0
	if f.pix[i] != 255 || f.pix[i+2] != 0 {
		t.Fatalf("pixel 0 is (%d,%d,%d), want the near red triangle", f.pix[i], f.pix[i+1], f.pix[i+2])
	}
	// A pixel inside neither triangle stays untouched, which is what lets the 3D
	// layer share a canvas with the UI.
	if a := f.pix[(31*32+31)*4+3]; a != 0 {
		t.Fatalf("an uncovered pixel must stay transparent, got alpha %d", a)
	}

	// And drawing the far one again changes nothing: the depth buffer holds, and
	// the pixels it loses are counted instead of silently disappearing.
	wrote, occ = f.raster(far, farB, farC, surf{tex: nil, tint: blue, unlit: true, blend: BlendOpaque}, sh, 0)
	if wrote != 0 || occ == 0 {
		t.Fatalf("a triangle behind the depth buffer must be occluded, got %d written %d occluded", wrote, occ)
	}
}

// Perspective-correct interpolation: on a triangle whose vertices sit at very
// different depths, a texture with a hard edge on it must land where the
// projection puts it, not where a linear screen-space blend would.
func TestRasterInterpolatesTexturePerspectiveCorrect(t *testing.T) {
	f := &frame{}
	f.resize(64, 64)
	f.begin()

	// Two texels: left black, right white, so sampling tells us u.
	tx := &Texture{W: 2, H: 1, Pix: []byte{
		0, 0, 0, 255,
		255, 255, 255, 255,
	}}
	sh := &shader{ambient: 1}

	// A tall quad: left edge at depth 1, right edge at depth 8. Affine
	// interpolation would put u=0.5 at the screen middle; perspective puts it
	// much closer to the near edge.
	a := rVert{x: 0, y: 0, invW: 1, u: 0, v: 0, visible: true}
	b := rVert{x: 63, y: 0, invW: 1.0 / 8, u: 1, v: 0, visible: true}
	c := rVert{x: 0, y: 63, invW: 1, u: 0, v: 0, visible: true}
	d := rVert{x: 63, y: 63, invW: 1.0 / 8, u: 1, v: 0, visible: true}
	f.raster(a, b, c, surf{tex: tx, tint: color.RGBA{R: 255, G: 255, B: 255, A: 255}, unlit: true, blend: BlendOpaque}, sh, 0)
	f.raster(b, d, c, surf{tex: tx, tint: color.RGBA{R: 255, G: 255, B: 255, A: 255}, unlit: true, blend: BlendOpaque}, sh, 0)

	// The near end is the left one, so the left half is the black texel.
	left := f.pix[(30*64+4)*4]
	mid := f.pix[(30*64+32)*4]
	if left != 0 {
		t.Fatalf("the near edge should sample the left texel, got %d", left)
	}
	if mid != 0 {
		t.Fatalf("with a 1:8 depth ratio the middle of the screen is still on the near side of u=0.5, "+
			"so it must sample black; got %d (affine interpolation would be grey-ish)", mid)
	}
	right := f.pix[(30*64+61)*4]
	if right != 255 {
		t.Fatalf("the far edge should sample the right texel, got %d", right)
	}
}

// A point light lights what it reaches and nothing else. The falloff is the
// thing a scene is tuned against, so it is pinned here rather than eyeballed in
// a screenshot.
func TestPointLightHasReachAndFalloff(t *testing.T) {
	sh := &shader{ambient: 0.2, dir: V3(0, -1, 0), lights: []PointLight{
		{Pos: V3(0, 0, 0), Color: color.RGBA{R: 255, G: 0, B: 0, A: 255}, Radius: 4},
	}}
	n := V3(0, 0, -1) // facing the light from +Z
	nearR, _, _ := sh.light(n, V3(0, 0, 0.5))
	midR, _, _ := sh.light(n, V3(0, 0, 2))
	farR, _, _ := sh.light(n, V3(0, 0, 5))
	if !(nearR > midR && midR > farR) {
		t.Fatalf("brightness must fall with distance: %v %v %v", nearR, midR, farR)
	}
	if farR != 0.2 {
		t.Fatalf("past the reach only ambient stays, got %v", farR)
	}
	// A surface turned away from the lamp gets no light from it.
	awayR, _, _ := sh.light(V3(0, 0, 1), V3(0, 0, 1))
	if awayR != 0.2 {
		t.Fatalf("a back-facing surface must not be lit by the lamp, got %v", awayR)
	}
	_ = nearR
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
// showing". The rasteriser needs them per vertex, so this is the same failure
// one step earlier.
func TestProjectCarriesUV(t *testing.T) {
	cam := Orbit(V3(0, 0, 0), 0, 0, 4)
	proj := cam.Proj(1)

	for _, uv := range []Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0.25, Y: 0.75}, {X: 1, Y: 1}} {
		// A point in front of the camera: the camera looks down -Z, so -1 is in
		// front, in view space already.
		v := viewVert{p: Vec3{X: uv.X - 0.5, Y: uv.Y - 0.5, Z: -1}, uv: uv}
		got := project(v, proj, 64, 64)
		if !got.visible {
			t.Fatalf("uv %v: point in front of the camera was rejected", uv)
		}
		if got.u != uv.X || got.v != uv.Y {
			t.Fatalf("uv %v came out as (%v,%v): the projection dropped the texture coordinates",
				uv, got.u, got.v)
		}
		if got.invW <= 0 {
			t.Fatalf("a visible vertex needs a positive 1/w, got %v", got.invW)
		}
	}

	// Clipping against the near plane interpolates the attributes it keeps, which
	// is the other place a UV can quietly disappear.
	a := viewVert{p: Vec3{Z: -0.05}, uv: Vec2{X: 0, Y: 0}, n: V3(0, 0, -1)}
	b := viewVert{p: Vec3{Z: -1}, uv: Vec2{X: 1, Y: 1}, n: V3(0, 0, -1)}
	c := viewVert{p: Vec3{X: 1, Y: 1, Z: -1}, uv: Vec2{X: 0, Y: 1}, n: V3(0, 0, -1)}
	poly := clipNear(&[3]viewVert{a, b, c}, 0.1)
	if len(poly) == 0 {
		t.Fatal("a triangle straddling the near plane should keep a piece")
	}
	for _, v := range poly {
		if v.uv == (Vec2{}) && v.p != (Vec3{}) {
			t.Fatalf("clipping dropped the uv of %v", v.p)
		}
		if v.n.IsZero() {
			t.Fatalf("clipping dropped the normal of %v", v.p)
		}
	}
}

// A glow is light: it adds to what is behind it instead of painting over it, and
// it does not own the depth buffer, so whatever is further along still draws.
func TestBlendAddAddsAndDoesNotOwnDepth(t *testing.T) {
	f := &frame{}
	f.resize(32, 32)
	f.begin()
	sh := &shader{ambient: 1, dir: V3(0, -1, 0)}

	tri := func(depth float64, tint color.RGBA, blend Blend) (int, int) {
		// A full-screen triangle pair in a 32x32 frame at the requested depth.
		inv := 1 / depth
		a := rVert{x: 0, y: 0, invW: inv, visible: true}
		b := rVert{x: 32, y: 0, invW: inv, visible: true}
		c := rVert{x: 0, y: 32, invW: inv, visible: true}
		return f.raster(a, b, c, surf{tint: tint, unlit: true, blend: blend}, sh, 0)
	}

	// A green glow in front of a red surface: the pixel has to keep the red and
	// gain green, not become green.
	tri(4, color.RGBA{R: 255, A: 255}, BlendOpaque)
	if _, occ := tri(1, color.RGBA{G: 255, A: 255}, BlendAdd); occ != 0 {
		t.Fatalf("the glow is nearer, so nothing occludes it, got %d", occ)
	}
	i := 5*f.w*4 + 5*4
	if f.pix[i] != 255 || f.pix[i+1] == 0 {
		t.Fatalf("an additive glow over red must keep the red and add green, got %v", f.pix[i:i+4])
	}

	// Depth was not written by the glow: a surface at depth 2 would have lost to
	// the glow at depth 1 if it had.
	if wrote, occ := tri(2, color.RGBA{B: 255, A: 255}, BlendOpaque); wrote == 0 {
		t.Fatalf("a blended surface must not occlude the geometry behind it, got %d occluded", occ)
	}
}

// Source-over: a half-alpha card tints the scene, and the scene stays visible.
func TestBlendAlphaFadesToTheScene(t *testing.T) {
	f := &frame{}
	f.resize(16, 16)
	f.begin()
	sh := &shader{ambient: 1, dir: V3(0, -1, 0)}
	tri := func(depth float64, tint color.RGBA, blend Blend) {
		inv := 1 / depth
		a := rVert{x: 0, y: 0, invW: inv, visible: true}
		b := rVert{x: 16, y: 0, invW: inv, visible: true}
		c := rVert{x: 0, y: 16, invW: inv, visible: true}
		f.raster(a, b, c, surf{tint: tint, unlit: true, blend: blend}, sh, 0)
	}
	tri(4, color.RGBA{R: 255, G: 255, B: 255, A: 255}, BlendOpaque) // white floor
	tri(1, color.RGBA{G: 255, A: 128}, BlendAlpha)                  // half-green glass

	i := 3*f.w*4 + 3*4
	if f.pix[i] < 100 {
		t.Fatalf("source-over over white must keep the white, got R=%d", f.pix[i])
	}
	if f.pix[i+1] <= f.pix[i] {
		t.Fatalf("the green card must tint towards green, got %v", f.pix[i:i+4])
	}
}

// BenchmarkDraw480x270 is the number that decides the 3D backend question: the
// diorama is 480x270 and about 500 triangles, so a frame has to cost well under
// 16.6 ms for a CPU rasteriser to be acceptable.
func BenchmarkDraw480x270(b *testing.B) {
	dst := ebiten.NewImage(480, 270)
	w := New()
	w.Add(gfx3dSceneFloor())
	w.Lights = []PointLight{{Pos: V3(-2, -1, 1.5), Color: color.RGBA{R: 255, G: 186, B: 120, A: 255}, Radius: 4.6, Intensity: 1.7}}
	r := image.Rect(0, 0, 480, 270)
	cam := Orbit(V3(0, -1, 0), 0.5, 0.3, 7)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Draw(dst, r, cam)
	}
}

// BenchmarkDraw960x540 answers the question 480x270 cannot: how the cost scales
// when the same room is drawn four times as large. The rasteriser is per-pixel,
// so this is the number that says whether a 1080p window is a redesign or just
// arithmetic.
func BenchmarkDraw960x540(b *testing.B) {
	dst := ebiten.NewImage(960, 540)
	w := New()
	w.Add(gfx3dSceneFloor())
	w.Lights = []PointLight{{Pos: V3(-2, -1, 1.5), Color: color.RGBA{R: 255, G: 186, B: 120, A: 255}, Radius: 4.6, Intensity: 1.7}}
	r := image.Rect(0, 0, 960, 540)
	cam := Orbit(V3(0, -1, 0), 0.5, 0.3, 7)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Draw(dst, r, cam)
	}
}

// gfx3dSceneFloor fills a world with the diorama's rough triangle budget.
func gfx3dSceneFloor() *Object {
	return &Object{Name: "floor", Mesh: Plane(30, 30, 15, 10), Mat: Material{DoubleSided: true}}
}
