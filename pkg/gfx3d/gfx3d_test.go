package gfx3d

import (
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// near returns the projection of p to normalised device coordinates.
func ndc(t *testing.T, m Mat4, p Vec3) (x, y, z float64, ok bool) {
	t.Helper()
	c := m.MulPoint(p)
	if math.Abs(c.W) < 1e-12 {
		return 0, 0, 0, false
	}
	return c.X / c.W, c.Y / c.W, c.Z / c.W, true
}

func TestPerspectiveMapsNearAndFarToTheCube(t *testing.T) {
	m := Perspective(DefaultFOV, 16.0/9.0, 1, 100)
	if _, _, z, ok := ndc(t, m, V3(0, 0, -1)); !ok || math.Abs(z+1) > 1e-9 {
		t.Fatalf("near plane should map to z=-1, got %v %v", z, ok)
	}
	if _, _, z, ok := ndc(t, m, V3(0, 0, -100)); !ok || math.Abs(z-1) > 1e-9 {
		t.Fatalf("far plane should map to z=+1, got %v %v", z, ok)
	}
	// A point on the edge of the vertical cone lands exactly on the top or the
	// bottom edge. Which sign it gets depends on the view-space axis, where y
	// still points down: LookAt is what turns that into "up on screen".
	half := math.Tan(DefaultFOV/2) * 5
	_, y, _, ok := ndc(t, m, V3(0, -half, -5))
	if !ok || math.Abs(math.Abs(y)-1) > 1e-9 {
		t.Fatalf("edge of the cone should map to y=+-1, got %v", y)
	}
}

func TestPerspectiveAspectWidensTheSides(t *testing.T) {
	wide := Perspective(DefaultFOV, 2, 0.1, 100)
	tall := Perspective(DefaultFOV, 1, 0.1, 100)
	half := math.Tan(DefaultFOV/2) * 5
	xw, _, _, _ := ndc(t, wide, V3(half, 0, -5))
	xt, _, _, _ := ndc(t, tall, V3(half, 0, -5))
	if !(xt > xw) {
		t.Fatalf("a narrower aspect must push the same x further out: wide %v tall %v", xw, xt)
	}
}

func TestLookAtPutsTheTargetInFront(t *testing.T) {
	eye := V3(0, 5, -10)
	target := V3(0, 0, 0)
	v := LookAt(eye, target, V3(0, -1, 0))
	c := v.MulPoint(target)
	if math.Abs(c.X) > 1e-9 || math.Abs(c.Y) > 1e-9 {
		t.Fatalf("target should land on the view axis, got (%v, %v)", c.X, c.Y)
	}
	dist := eye.Sub(target).Len()
	if math.Abs(c.Z+dist) > 1e-9 {
		t.Fatalf("target should be %v in front, got z=%v", dist, c.Z)
	}
}

func TestLookAtUpIsUp(t *testing.T) {
	// A point higher in the world (smaller y) must project above the target.
	v := LookAt(V3(0, 0, -10), V3(0, 0, 0), V3(0, -1, 0))
	high := v.MulPoint(V3(0, -2, 0))
	low := v.MulPoint(V3(0, 2, 0))
	if !(high.Y > low.Y) {
		t.Fatalf("up should have a larger view y: high %v low %v", high.Y, low.Y)
	}
}

func TestTRSAppliesScaleThenRotationThenTranslation(t *testing.T) {
	m := TRS(V3(1, 2, 3), V3(0, math.Pi/2, 0), V3(2, 2, 2))
	// A unit +X point, doubled, then yawed 90 degrees about +Y, lands on -Z.
	p := m.MulPoint(V3(1, 0, 0))
	if math.Abs(p.X-1) > 1e-9 || math.Abs(p.Z-1) > 1e-9 {
		t.Fatalf("expected (1, 2, 1), got (%v, %v, %v)", p.X, p.Y, p.Z)
	}
}

func TestCubeFacesPointOutward(t *testing.T) {
	m := Cube(2)
	if m.TriCount() != 12 {
		t.Fatalf("a cube is 12 triangles, got %d", m.TriCount())
	}
	for i := 0; i < m.TriCount(); i++ {
		n := m.FaceNormal(i)
		a := m.Positions[m.Indices[i*3]]
		b := m.Positions[m.Indices[i*3+1]]
		c := m.Positions[m.Indices[i*3+2]]
		centre := a.Add(b).Add(c).Scale(1.0 / 3.0)
		if n.Dot(centre) <= 0 {
			t.Fatalf("triangle %d faces inward: normal %v at %v", i, n, centre)
		}
	}
}

func TestPlaneFacesUpAndTiles(t *testing.T) {
	m := Plane(10, 10, 4, 2)
	if m.TriCount() != 8 {
		t.Fatalf("a 2x2-segment plane is 8 triangles, got %d", m.TriCount())
	}
	for i := 0; i < m.TriCount(); i++ {
		if n := m.FaceNormal(i); math.Abs(n.Y+1) > 1e-9 {
			t.Fatalf("triangle %d should face up (0,-1,0), got %v", i, n)
		}
	}
	// The far corner carries the tiling factor, which is what makes a texture
	// repeat instead of stretching.
	maxU := 0.0
	for _, uv := range m.UVs {
		maxU = math.Max(maxU, uv.X)
	}
	if math.Abs(maxU-4) > 1e-9 {
		t.Fatalf("expected uv to reach the tile count 4, got %v", maxU)
	}
}

func TestQuadFacesTheCamera(t *testing.T) {
	m := Quad(4, 2)
	if m.TriCount() != 2 {
		t.Fatalf("a quad is 2 triangles, got %d", m.TriCount())
	}
	for i := 0; i < m.TriCount(); i++ {
		if n := m.FaceNormal(i); math.Abs(n.Z+1) > 1e-9 {
			t.Fatalf("triangle %d should face -Z, got %v", i, n)
		}
	}
}

func TestOrbitKeepsDistanceAndRaisesTheEye(t *testing.T) {
	target := V3(1, 0, 2)
	cam := Orbit(target, 0.7, 0.4, 9)
	if d := cam.Pos.Sub(target).Len(); math.Abs(d-9) > 1e-9 {
		t.Fatalf("orbit radius should stay 9, got %v", d)
	}
	if !(cam.Pos.Y < target.Y) {
		t.Fatalf("a positive pitch must put the eye above the target, got y=%v", cam.Pos.Y)
	}
	level := Orbit(target, 0, 0, 9)
	if math.Abs(level.Pos.Y-target.Y) > 1e-9 {
		t.Fatalf("pitch 0 should be level, got y=%v", level.Pos.Y)
	}
}

func TestClipNearKeepsTheVisiblePart(t *testing.T) {
	// One vertex in front of the near plane, two behind it: the visible sliver is
	// a triangle of three vertices, because each crossing edge contributes one.
	in := [3]viewVert{
		{p: V3(0, 0, -5), uv: V2(0, 0)},
		{p: V3(0, 1, 1), uv: V2(0, 1)},
		{p: V3(0, -1, 1), uv: V2(1, 0)},
	}
	out := clipNear(&in, 0.5)
	if len(out) != 3 {
		t.Fatalf("expected 3 vertices after clipping, got %d", len(out))
	}
	// Two vertices in front and one behind is the case that becomes a quad: the
	// fan then needs two triangles instead of one.
	quadIn := [3]viewVert{
		{p: V3(-1, 0, -5)}, {p: V3(1, 0, -5)}, {p: V3(0, 1, 2)},
	}
	if got := clipNear(&quadIn, 0.5); len(got) != 4 {
		t.Fatalf("expected 4 vertices for the straddling case, got %d", len(got))
	}
	for _, v := range out {
		if -v.p.Z < 0.5-1e-9 {
			t.Fatalf("vertex %v is behind the near plane", v.p)
		}
	}
	// Entirely behind: nothing survives.
	behind := [3]viewVert{
		{p: V3(0, 0, 1)}, {p: V3(1, 0, 1)}, {p: V3(0, 1, 1)},
	}
	if got := clipNear(&behind, 0.5); len(got) != 0 {
		t.Fatalf("a triangle behind the camera should vanish, got %d vertices", len(got))
	}
	// Entirely in front: untouched.
	front := [3]viewVert{
		{p: V3(0, 0, -4)}, {p: V3(1, 0, -4)}, {p: V3(0, 1, -4)},
	}
	if got := clipNear(&front, 0.5); len(got) != 3 {
		t.Fatalf("a visible triangle should keep three vertices, got %d", len(got))
	}
}

func TestMeshAppendKeepsIndicesAligned(t *testing.T) {
	m := Cube(1)
	before := len(m.Positions)
	m.Append(Cube(1))
	if len(m.Indices) != 36*2 {
		t.Fatalf("two cubes are 24 triangles, got %d indices", len(m.Indices))
	}
	for _, i := range m.Indices[36:] {
		if int(i) < before {
			t.Fatalf("appended index %d points into the first mesh", i)
		}
	}
}

func TestBakedMovesPositions(t *testing.T) {
	m := Cube(2).Baked(Translate(5, 0, 0))
	min, max := m.Bounds()
	if math.Abs(min.X-4) > 1e-9 || math.Abs(max.X-6) > 1e-9 {
		t.Fatalf("baked cube should sit at x=5, got %v..%v", min.X, max.X)
	}
}

// Every face of a taper has to point away from the solid, or half of it vanishes
// under back-face culling — which for a statue limb looks like a hole straight
// through the limb rather than like a winding mistake.
func TestTaperFacesPointOutwards(t *testing.T) {
	m := Taper(2, 1.6, 0.8, 0.6, 1.4)
	if got := m.TriCount(); got != 12 {
		t.Fatalf("a frustum is six quads, so 12 triangles, got %d", got)
	}
	// Faces that face away from the axis on the sides, up on the cap, down on the
	// base: comparing each normal against the direction from the centre of the
	// solid to the centre of the face catches a flipped quad.
	centre := V3(0, 0, 0) // a taper is centred, like a box
	for tri := 0; tri < m.TriCount(); tri++ {
		n := m.FaceNormal(tri)
		// Average of the triangle's own corners, against the frustum's centring.
		var c Vec3
		for i := 0; i < 3; i++ {
			idx := m.Indices[tri*3+i]
			c = c.Add(m.Positions[idx])
		}
		c = c.Scale(1.0 / 3.0)
		out := c.Sub(centre)
		if out.Len() < 1e-9 {
			continue
		}
		if n.Dot(out.Normalize()) <= 0 {
			t.Fatalf("triangle %d faces inwards: normal %v, face centre %v", tri, n, c)
		}
	}
}

// The two caps have to be at the requested heights: a caller stands a solid on
// the floor by placing it at y = -h/2, so where the caps land has to be exact.
func TestTaperSpansRequestedHeight(t *testing.T) {
	m := Taper(1, 1, 0.4, 0.4, 2)
	min, max := m.Bounds()
	if max.Y > 1+1e-9 || min.Y < -1-1e-9 {
		t.Fatalf("a taper of height 2 should span y=-1..1, got %v..%v", min.Y, max.Y)
	}
	if max.X > 0.5+1e-9 || min.X < -0.5-1e-9 {
		t.Fatalf("the base is 1 wide, so x should stay within ±0.5, got %v..%v", min.X, max.X)
	}
}

// Every solid shares one anchor. A box and a taper of the same height, placed at
// the same y, have to occupy the same slice of the world: that is the property
// callers rely on when they compute `y = -h/2` to stand something on the floor,
// and it is what Taper alone used to break by growing upwards from y=0.
func TestSolidsShareOneAnchor(t *testing.T) {
	const h = 1.6
	box := Box(1, h, 1)
	taper := Taper(1, 1, 0.6, 0.6, h)
	for _, m := range []*Mesh{box, taper} {
		min, max := m.Bounds()
		if math.Abs(min.Y+h/2) > 1e-9 || math.Abs(max.Y-h/2) > 1e-9 {
			t.Fatalf("a solid of height %v should span y=-%v..%v, got %v..%v",
				h, h/2, h/2, min.Y, max.Y)
		}
	}
	// And the corner case that started it: stood on the floor at y = -h/2, both
	// reach exactly the floor and nothing pokes through it.
	for _, m := range []*Mesh{box, taper} {
		min, max := m.Bounds()
		if bottom := max.Y - h/2; math.Abs(bottom) > 1e-9 {
			t.Fatalf("stood at y=-h/2 the solid should end at the floor, got %v", bottom)
		}
		if min.Y >= max.Y {
			t.Fatalf("degenerate bounds %v..%v", min.Y, max.Y)
		}
	}
}

// Supersampling is opt-in: a world that never asks for it renders at exactly the
// rectangle it was given, which is the pixel-art path every baseline was shot
// with. Asking for it is clamped, because a typo of 20 must not allocate twenty
// times the frame buffer.
func TestSampleIsOffByDefaultAndClamped(t *testing.T) {
	w := New()
	if got := w.SampleFactor(); got != 1 {
		t.Fatalf("fresh world samples %dx, want 1", got)
	}
	if w.Filter != ebiten.FilterNearest {
		t.Fatalf("fresh world filter = %v, want nearest", w.Filter)
	}
	for _, c := range []struct{ sample, want int }{
		{-1, 1}, {0, 1}, {1, 1}, {2, 2}, {4, 4}, {20, MaxSample},
	} {
		w.Sample = c.sample
		if got := w.SampleFactor(); got != c.want {
			t.Errorf("Sample %d resolves to %d, want %d", c.sample, got, c.want)
		}
	}
}
