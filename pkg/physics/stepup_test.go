package physics

// Step assist: a body that is standing on something may walk over a lip up to
// StepUp tall instead of being stopped by it. This is what keeps a character
// from catching on the end of a ramp, a stair tread or a kerb, and it is the
// reason the platformer's slopes can meet a ledge without a hidden wall.

import (
	"math"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
)

// kerbSpace builds flat ground whose top is y=200, plus a ledge of the given
// height starting at x=100, and a 16x16 body standing at x=80.
func kerbSpace(stepUp, ledge float64) (*Space, BodyID) {
	s := NewSpace()
	s.Add(Body{Rect: core.R(0, 200, 400, 20), Layer: Solid, Mask: Bit(Player)})
	if ledge > 0 {
		s.Add(Body{Rect: core.R(100, 200-ledge, 100, ledge), Layer: Solid, Mask: Bit(Player)})
	}
	id := s.Add(Body{
		Rect:   core.R(80, 184, 16, 16), // feet exactly on the ground
		Layer:  Player,
		Mask:   Bit(Solid),
		StepUp: stepUp,
	})
	return s, id
}

func TestStepUpWalksOntoKerb(t *testing.T) {
	s, id := kerbSpace(6, 4)

	got := s.Move(id, core.V(30, 0))
	b := s.Body(id)
	if math.Abs(b.X-110) > 0.001 {
		t.Fatalf("x = %.3f, want 110: the body should have stepped over the kerb", b.X)
	}
	if math.Abs(got.Y+4) > 0.001 {
		t.Fatalf("reported dy = %.3f, want -4: Move reports the applied displacement, lift included", got.Y)
	}
	if math.Abs(b.Bottom()-196) > 0.001 {
		t.Fatalf("feet = %.3f, want 196: the body should be standing on top of the kerb", b.Bottom())
	}
}

func TestStepUpLiftsNoMoreThanNeeded(t *testing.T) {
	s, id := kerbSpace(6, 2)
	s.Move(id, core.V(30, 0))
	if got := s.Body(id).Bottom(); math.Abs(got-198) > 0.001 {
		t.Fatalf("feet = %.3f, want 198: a two unit kerb must not lift the body six", got)
	}
}

func TestStepUpRefusesTallWall(t *testing.T) {
	s, id := kerbSpace(6, 12)
	s.Move(id, core.V(30, 0))
	b := s.Body(id)
	if math.Abs(b.X-84) > 0.001 {
		t.Fatalf("x = %.3f, want 84: a twelve unit wall is taller than StepUp=6", b.X)
	}
	if math.Abs(b.Bottom()-200) > 0.001 {
		t.Fatalf("feet = %.3f, want 200: the body must stay on the ground", b.Bottom())
	}
}

func TestStepUpOffByDefault(t *testing.T) {
	s, id := kerbSpace(0, 4)
	s.Move(id, core.V(30, 0))
	if got := s.Body(id).X; math.Abs(got-84) > 0.001 {
		t.Fatalf("x = %.3f, want 84: without StepUp a kerb is a wall", got)
	}
}

func TestStepUpNeedsGroundUnderfoot(t *testing.T) {
	// The body is in mid-air: the kerb is still ahead, but with nothing within a
	// unit underfoot there is no step assist, so it blocks like a wall.
	s := NewSpace()
	s.Add(Body{Rect: core.R(0, 300, 500, 20), Layer: Solid, Mask: Bit(Player)}) // far below
	s.Add(Body{Rect: core.R(100, 196, 100, 4), Layer: Solid, Mask: Bit(Player)})
	id := s.Add(Body{
		Rect:   core.R(80, 184, 16, 16),
		Layer:  Player,
		Mask:   Bit(Solid),
		StepUp: 6,
	})
	s.Move(id, core.V(30, 0))
	if got := s.Body(id).X; math.Abs(got-84) > 0.001 {
		t.Fatalf("x = %.3f, want 84: a body with no ground underfoot must not climb", got)
	}
}

func TestStepUpWillNotEnterACeiling(t *testing.T) {
	s, id := kerbSpace(6, 4)
	// A ceiling two units above the body's head: the lift has nowhere to go.
	s.Add(Body{Rect: core.R(100, 176, 100, 6), Layer: Solid, Mask: Bit(Player)})
	s.Move(id, core.V(30, 0))
	if got := s.Body(id).X; math.Abs(got-84) > 0.001 {
		t.Fatalf("x = %.3f, want 84: lifting into a ceiling must be refused", got)
	}
}

// A ramp ending at a ledge is the case that motivated the feature: the feet are
// placed by the body's centre, so the leading edge meets the ledge while the
// feet are still a couple of units below its top.
func TestStepUpCarriesARampOntoTheLedge(t *testing.T) {
	s := NewSpace()
	s.Add(Body{Rect: core.R(0, 200, 100, 60), Layer: Solid, Mask: Bit(Player)})
	s.Add(Body{Rect: core.R(100, 172, 70, 88), Slope: -0.4, Layer: Solid, Mask: Bit(Player)})
	s.Add(Body{Rect: core.R(170, 174, 90, 86), Layer: Solid, Mask: Bit(Player)}) // ledge, 2 units lower
	id := s.Add(Body{
		Rect:   core.R(20, 184, 16, 16),
		Layer:  Player,
		Mask:   Bit(Solid),
		StepUp: 6,
	})

	// Walk right with gravity, the way the demo drives it, until the ledge is
	// reached (past it there is nothing to stand on and no more test).
	for range 180 {
		if s.Body(id).X >= 180 {
			break
		}
		b := s.Body(id)
		b.Vel.X = 110
		b.Vel.Y = math.Min(b.Vel.Y+900.0/60.0, 420)
		s.Step(1.0 / 60.0)
	}

	b := s.Body(id)
	if b.X < 180 {
		t.Fatalf("x = %.3f: the body never made it onto the ledge", b.X)
	}
	if got := b.Bottom(); math.Abs(got-174) > 1.5 {
		t.Fatalf("feet = %.3f, want ~174: the body should be standing on the ledge", got)
	}
}
