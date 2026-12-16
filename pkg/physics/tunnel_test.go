package physics

import (
	"math"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
)

// A discrete overlap test can only see the world at the instants it is asked
// about it. These tests pin the consequence: nothing may cross a collider that
// is thinner than the distance it travels in one step.

func TestFastFallLandsOnThinPlatform(t *testing.T) {
	s := NewSpace()
	s.Add(Body{
		Rect:   core.R(0, 200, 200, 8),
		Layer:  Solid,
		Mask:   Bit(Player),
		OneWay: true,
	})
	id := s.Add(Body{
		Rect:  core.R(90, 0, 16, 16),
		Layer: Player,
		Mask:  Bit(Solid),
	})

	// Terminal velocity in the demo is 420; this is more than twice that, so a
	// single step covers 16.7 units — twice the platform's thickness.
	const speed = 1000
	for range 120 {
		s.Body(id).Vel = core.V(0, speed)
		s.Step(1.0 / 60.0)
	}

	b := s.Body(id)
	if bottom := b.Bottom(); math.Abs(bottom-200) > 0.001 {
		t.Fatalf("feet should rest on the platform at y=200, got %.3f (fell through?)", bottom)
	}
}

func TestFastMoveStopsAtThinWall(t *testing.T) {
	s := NewSpace()
	s.Add(Body{Rect: core.R(200, 0, 4, 300), Layer: Solid, Mask: Bit(Player)})
	id := s.Add(Body{Rect: core.R(0, 100, 16, 16), Layer: Player, Mask: Bit(Solid)})

	// 20 units per step through a 4-unit wall.
	for range 20 {
		s.Move(id, core.V(20, 0))
	}

	if right := s.Body(id).Right(); right > 200.0001 {
		t.Fatalf("body should be stopped at the wall's left edge x=200, got right edge %.3f", right)
	}
}

func TestUnobstructedMoveIsExact(t *testing.T) {
	s := NewSpace()
	id := s.Add(Body{Rect: core.R(0, 0, 16, 16), Layer: Player, Mask: Bit(Solid)})

	// Long enough to be split into several pieces; no colliders, so the pieces
	// must not leave a rounding residue behind.
	s.Move(id, core.V(100.3, -37.7))

	b := s.Body(id)
	if b.X != 100.3 || b.Y != -37.7 {
		t.Fatalf("free move should land exactly on the target: got (%.6f, %.6f)", b.X, b.Y)
	}
}

func TestSlowMoveIsOnePiece(t *testing.T) {
	s := NewSpace()
	id := s.Add(Body{Rect: core.R(0, 0, 16, 16), Layer: Player, Mask: Bit(Solid)})

	// The everyday case must stay bit-identical to the old behaviour: a step
	// shorter than maxSubStep moves the body once.
	got := s.Move(id, core.V(1.25, 2.5))
	if got != (core.Vec2{X: 1.25, Y: 2.5}) {
		t.Fatalf("short move should be applied as-is, got %+v", got)
	}
}
