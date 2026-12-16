package camera

import (
	"math"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
)

func V(x, y float64) core.Vec2 { return core.Vec2{X: x, Y: y} }

func near(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func TestIsoProjectionIsTwoToOne(t *testing.T) {
	c := New(480, 270)
	c.Projection = Iso
	// No shake, no rotation: a world step of +1 on X must land half as far down
	// the screen as it is across, which is the 2:1 diamond of pixel isometric.
	x0, y0 := c.ScreenToWorld(V(240, 135)).X, c.ScreenToWorld(V(240, 135)).Y
	p0 := c.WorldToScreen(V(x0, y0))
	p1 := c.WorldToScreen(V(x0+1, y0))
	p2 := c.WorldToScreen(V(x0, y0+1))
	if !near(p1.X-p0.X, 1, 1e-9) || !near(p1.Y-p0.Y, 0.5, 1e-9) {
		t.Errorf("world +X maps to (%v, %v), want (1, 0.5)", p1.X-p0.X, p1.Y-p0.Y)
	}
	if !near(p2.X-p0.X, -1, 1e-9) || !near(p2.Y-p0.Y, 0.5, 1e-9) {
		t.Errorf("world +Y maps to (%v, %v), want (-1, 0.5)", p2.X-p0.X, p2.Y-p0.Y)
	}
}

func TestScreenWorldRoundTripIso(t *testing.T) {
	c := New(480, 270)
	c.Projection = Iso
	c.IsoRatio = 0.6
	c.Rotation = 0.3
	c.Zoom = 2
	c.Snap(V(120, 40))
	for _, w := range []core.Vec2{V(97, 41), V(200, 300), V(-50, 12)} {
		back := c.ScreenToWorld(c.WorldToScreen(w))
		if !near(back.X, w.X, 1e-9) || !near(back.Y, w.Y, 1e-9) {
			t.Errorf("round trip of %v gave %v", w, back)
		}
	}
}

func TestViewRectUnderRotationContainsTheTruth(t *testing.T) {
	c := New(480, 270)
	ortho := c.ViewRect()
	c.Rotation = math.Pi / 4
	rot := c.ViewRect()
	// A 45 degree view covers more world than the axis-aligned one, and its
	// bounding box must still contain the corners of the screen.
	if rot.W <= ortho.W || rot.H <= ortho.H {
		t.Errorf("rotated view %v is not larger than %v", rot, ortho)
	}
	for _, s := range []core.Vec2{V(0, 0), V(479, 269), V(0, 269), V(479, 0)} {
		w := c.ScreenToWorld(s)
		if !rot.Contains(w) {
			t.Errorf("screen corner %v maps to %v outside ViewRect %v", s, w, rot)
		}
	}
}

func TestViewRectIsoContainsCorners(t *testing.T) {
	c := New(480, 270)
	c.Projection = Iso
	view := c.ViewRect()
	for _, s := range []core.Vec2{V(0, 0), V(479, 0), V(0, 269), V(479, 269)} {
		w := c.ScreenToWorld(s)
		if !view.Contains(w) {
			t.Errorf("corner %v maps to %v outside %v", s, w, view)
		}
	}
}

func TestBillboardsOnlyWhenSheared(t *testing.T) {
	c := New(480, 270)
	if c.Billboards() {
		t.Error("a plain orthographic camera asked for billboards")
	}
	c.Rotation = 0.1
	if !c.Billboards() {
		t.Error("a rotated camera did not ask for billboards")
	}
	c.Rotation = 0
	c.Projection = Iso
	if !c.Billboards() {
		t.Error("an isometric camera did not ask for billboards")
	}
}

func TestWorldMatrixKeepsSpritesUpright(t *testing.T) {
	c := New(480, 270)
	c.Projection = Iso
	c.Snap(V(100, 100))
	p := V(140, 80)

	// The sprite's position must land exactly where the projection puts it...
	projX, projY := c.WorldToScreen(p).X, c.WorldToScreen(p).Y
	wm := c.WorldMatrix(p)
	sx, sy := wm.Apply(0, 0)
	if !near(sx, projX, 1e-9) || !near(sy, projY, 1e-9) {
		t.Errorf("WorldMatrix origin = (%v, %v), projected point = (%v, %v)", sx, sy, projX, projY)
	}

	// ...and a 16x16 sprite must stay 16x16, not become a diamond.
	ax, ay := wm.Apply(16, 0)
	bx, by := wm.Apply(0, 16)
	if !near(ax-sx, 16, 1e-9) || !near(ay-sy, 0, 1e-9) {
		t.Errorf("sprite X axis = (%v, %v), want (16, 0)", ax-sx, ay-sy)
	}
	if !near(bx-sx, 0, 1e-9) || !near(by-sy, 16, 1e-9) {
		t.Errorf("sprite Y axis = (%v, %v), want (0, 16)", bx-sx, by-sy)
	}
}

func TestProjectionString(t *testing.T) {
	if Ortho.String() != "ortho" || Iso.String() != "iso" {
		t.Error("projection names changed")
	}
}
