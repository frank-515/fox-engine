package camera

import (
	"math"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
)

func TestGeoMCentresTheCameraPosition(t *testing.T) {
	c := New(480, 270)
	c.Pos = core.V(1000, 400)

	m := c.GeoM()
	x, y := m.Apply(c.Pos.X, c.Pos.Y)
	if math.Abs(x-240) > 1e-9 || math.Abs(y-135) > 1e-9 {
		t.Fatalf("camera position maps to (%v,%v), want canvas centre (240,135)", x, y)
	}
}

func TestGeoMAppliesZoom(t *testing.T) {
	c := New(480, 270)
	c.Zoom = 2
	c.Pos = core.V(0, 0)

	// 10 world pixels to the right of the centre must land 20 canvas pixels
	// to the right of the centre.
	m := c.GeoM()
	x, y := m.Apply(10, 0)
	if math.Abs(x-260) > 1e-9 || math.Abs(y-135) > 1e-9 {
		t.Fatalf("zoomed mapping = (%v,%v), want (260,135)", x, y)
	}
}

func TestViewRectMatchesZoom(t *testing.T) {
	c := New(480, 270)
	c.Zoom = 2
	c.Pos = core.V(100, 100)

	r := c.ViewRect()
	want := core.R(100-120, 100-67.5, 240, 135)
	if r != want {
		t.Fatalf("ViewRect = %+v, want %+v", r, want)
	}
}

func TestClampKeepsViewInsideBounds(t *testing.T) {
	c := New(480, 270) // view is 480x270 at zoom 1
	c.Bounds = core.R(0, 0, 1000, 600)

	c.Pos = core.V(-500, -500) // far outside, top-left
	c.Update(0.016)
	if r := c.ViewRect(); r.X < 0 || r.Y < 0 {
		t.Fatalf("view escaped the bounds: %+v", r)
	}

	c.Pos = core.V(5000, 5000) // far outside, bottom-right
	c.Update(0.016)
	if r := c.ViewRect(); r.Right() > 1000.0001 || r.Bottom() > 600.0001 {
		t.Fatalf("view escaped the bounds: %+v", r)
	}
}

func TestClampCentresWhenViewIsLargerThanBounds(t *testing.T) {
	c := New(480, 270)
	c.Bounds = core.R(0, 0, 200, 100) // smaller than the view
	c.Pos = core.V(0, 0)
	c.Update(0.016)

	if want := 100.0; math.Abs(c.Pos.X-want) > 1e-9 {
		t.Fatalf("Pos.X = %v, want the bounds centre %v", c.Pos.X, want)
	}
}

func TestFollowSmoothsWithoutOvershoot(t *testing.T) {
	c := New(480, 270)
	c.Follow = true
	c.Target = core.V(100, 0)

	prev := 0.0
	for i := 0; i < 120; i++ {
		c.Update(1.0 / 60)
		if c.Pos.X < prev {
			t.Fatalf("camera moved backwards: %v after %v", c.Pos.X, prev)
		}
		if c.Pos.X > 100.0001 {
			t.Fatalf("camera overshot: %v", c.Pos.X)
		}
		prev = c.Pos.X
	}
	if math.Abs(c.Pos.X-100) > 0.5 {
		t.Fatalf("after 2s the camera should be at the target, got %v", c.Pos.X)
	}
}

func TestShakeDecaysToZeroAndStaysBounded(t *testing.T) {
	c := New(480, 270)
	c.Shake(4, 0.2)

	sawOffset := false
	for i := 0; i < 20; i++ {
		c.Update(1.0 / 60)
		off := c.WorldToScreen(c.Pos)
		if math.Abs(off.X-240) > 4.0001 || math.Abs(off.Y-135) > 4.0001 {
			t.Fatalf("shake offset (%v,%v) exceeds amplitude 4", off.X-240, off.Y-135)
		}
		if off.X != 240 || off.Y != 135 {
			sawOffset = true
		}
	}
	if !sawOffset {
		t.Fatal("shake produced no visible offset at all")
	}

	// Well past the duration the offset must be exactly zero again.
	for i := 0; i < 10; i++ {
		c.Update(1.0 / 60)
	}
	if p := c.WorldToScreen(c.Pos); p.X != 240 || p.Y != 135 {
		t.Fatalf("shake still active after it expired: %v", p)
	}
}

func TestShakeKeepsTheStrongerOfTwoHits(t *testing.T) {
	c := New(480, 270)
	c.Shake(6, 0.3)
	c.shakeAge = 0.05
	c.Shake(1, 0.1) // weaker: must not downgrade the running shake
	if math.Abs(c.shakeAmp-6) > 1e-9 {
		t.Fatalf("amplitude = %v, want the stronger 6", c.shakeAmp)
	}
}

func TestScreenToWorldRoundTrips(t *testing.T) {
	c := New(480, 270)
	c.Zoom = 3
	c.Pos = core.V(-40, 17)

	p := core.V(12.5, -8)
	back := c.ScreenToWorld(c.WorldToScreen(p))
	if math.Abs(back.X-p.X) > 1e-6 || math.Abs(back.Y-p.Y) > 1e-6 {
		t.Fatalf("round trip = %v, want %v", back, p)
	}
}

func TestZeroZoomFallsBackToOne(t *testing.T) {
	c := &Camera{ViewW: 480, ViewH: 270}
	if c.ZoomOrOne() != 1 {
		t.Fatalf("ZoomOrOne = %v, want 1", c.ZoomOrOne())
	}
	if w, _ := c.ViewSize(); w != 480 {
		t.Fatalf("ViewSize width = %v, want 480", w)
	}
}
