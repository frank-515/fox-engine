package physics

import (
	"math"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
)

// platformer builds a space with one 16x16 actor that masks solids.
func platformer() (*Space, BodyID) {
	s := NewSpace()
	actor := s.Add(Body{
		Rect:  core.R(100, 100, 16, 16),
		Layer: Player,
		Mask:  Bit(Solid),
	})
	return s, actor
}

func TestOneWayLandingFromAbove(t *testing.T) {
	s, actor := platformer()
	plat := s.Add(Body{
		Rect:   core.R(0, 150, 300, 8),
		Layer:  Solid,
		OneWay: true,
	})
	_ = plat

	// One frame of falling: gravity at 60Hz moves an actor a few pixels, so the
	// feet cross the platform top this frame.
	s.Move(actor, core.V(0, 40))
	b := s.Body(actor)
	if got := b.Bottom(); math.Abs(got-150) > 0.01 {
		t.Errorf("bottom = %v, want to rest on 150", got)
	}
}

func TestOneWayPassesThroughFromBelow(t *testing.T) {
	s, actor := platformer()
	s.Add(Body{Rect: core.R(0, 150, 300, 8), Layer: Solid, OneWay: true})

	// Jumping up: the head must go straight through.
	s.Move(actor, core.V(0, -80))
	b := s.Body(actor)
	if b.Y != 20 {
		t.Errorf("Y = %v, want 20 (moved freely upward)", b.Y)
	}
}

func TestOneWayIgnoresBodiesAlreadyInside(t *testing.T) {
	s, actor := platformer()
	s.Add(Body{Rect: core.R(0, 100, 300, 8), Layer: Solid, OneWay: true})
	// The actor spawns inside the platform slab. A body that is already inside
	// must not be yanked to the surface: that would teleport it upward forever.
	s.Move(actor, core.V(0, 10))
	if y := s.Body(actor).Y; y != 110 {
		t.Errorf("Y = %v, want 110: the platform grabbed a body that was inside it", y)
	}
}

func TestDropThrough(t *testing.T) {
	s, actor := platformer()
	s.Add(Body{Rect: core.R(0, 150, 300, 8), Layer: Solid, OneWay: true})

	b := s.Body(actor)
	b.Y = 150 - b.H // standing on the platform
	b.DropThrough = 0.2

	s.Move(actor, core.V(0, 40))
	if y := s.Body(actor).Y; y <= 150 {
		t.Fatalf("Y = %v: the body did not fall through", y)
	}

	// The window expires: landing works again.
	for i := 0; i < 20; i++ { // 0.33s of fixed steps
		s.Step(1.0 / 60)
	}
	if s.Body(actor).DropThrough != 0 {
		t.Errorf("DropThrough = %v, want it to expire", s.Body(actor).DropThrough)
	}
}

func TestSlopeWalksUp(t *testing.T) {
	s, actor := platformer()
	// A 45 degree ramp: 64 wide, rising 64 over its span, top-left at Y=200.
	rampID := s.Add(Body{
		Rect:  core.R(100, 136, 64, 64),
		Layer: Solid,
		Slope: -1, // surface goes up as x grows
	})
	ramp := s.Body(rampID)

	// Place the feet on the ramp's low end and walk right, one frame at a time,
	// with a little gravity like a real character has.
	body := s.Body(actor)
	body.X = 101
	body.Y = ramp.SurfaceAt(body.Center().X) - body.H
	start := body.Y

	for i := 0; i < 10; i++ {
		before := body.Y
		s.Move(actor, core.V(2, 4))
		if body.Y > before {
			t.Fatalf("frame %d: Y rose from %v to %v while walking up", i, before, body.Y)
		}
		surf := ramp.SurfaceAt(body.Center().X)
		if math.Abs(body.Bottom()-surf) > 0.01 {
			t.Fatalf("frame %d: feet at %v, surface at %v", i, body.Bottom(), surf)
		}
	}
	if body.Y >= start {
		t.Errorf("Y = %v after walking right, want above the start %v", body.Y, start)
	}
	if body.X < 115 {
		t.Errorf("X = %v: the ramp blocked horizontal movement", body.X)
	}

	// Walking left must come back down the same way.
	for i := 0; i < 10; i++ {
		s.Move(actor, core.V(-2, 4))
		if surf := ramp.SurfaceAt(body.Center().X); math.Abs(body.Bottom()-surf) > 0.01 {
			t.Fatalf("frame %d walking back: feet at %v, surface at %v", i, body.Bottom(), surf)
		}
	}
	if math.Abs(body.Y-start) > 0.01 {
		t.Errorf("Y = %v after walking back, want %v", body.Y, start)
	}
}

func TestSlopeNeverBlocksFromTheSide(t *testing.T) {
	s, actor := platformer()
	// Same ramp, but the actor is at its base level and walks into the low end.
	s.Add(Body{Rect: core.R(100, 136, 64, 64), Layer: Solid, Slope: -1})
	body := s.Body(actor)
	body.Y = 200 - body.H // feet level with the ramp's tall end
	s.Move(actor, core.V(-30, 0))
	if body.X != 70 {
		t.Errorf("X = %v, want 70: a slope acted as a wall", body.X)
	}
}

func TestFlatSlopeBehavesLikeGround(t *testing.T) {
	s, actor := platformer()
	s.Add(Body{Rect: core.R(0, 200, 300, 16), Layer: Solid})
	s.Move(actor, core.V(0, 90))
	if got := s.Body(actor).Bottom(); math.Abs(got-200) > 0.01 {
		t.Errorf("bottom = %v, want 200", got)
	}
}

func TestSurfaceAtClampsToSpan(t *testing.T) {
	b := Body{Rect: core.R(10, 100, 20, 10), Slope: 0.5}
	if got := b.SurfaceAt(20); got != 105 {
		t.Errorf("SurfaceAt(20) = %v, want 105", got)
	}
	if got := b.SurfaceAt(0); got != 100 {
		t.Errorf("SurfaceAt(left of the body) = %v, want the left edge 100", got)
	}
	if got := b.SurfaceAt(1000); got != 110 {
		t.Errorf("SurfaceAt(right of the body) = %v, want the right edge 110", got)
	}
	flat := Body{Rect: core.R(0, 5, 10, 10)}
	if got := flat.SurfaceAt(3); got != 5 {
		t.Errorf("flat SurfaceAt = %v, want 5", got)
	}
}
