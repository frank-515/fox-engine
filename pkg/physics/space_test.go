package physics

import (
	"testing"
	"time"

	"github.com/frank-515/fox-engine/pkg/core"
)

func staticBody(x, y, w, h float64) Body {
	return Body{Rect: core.R(x, y, w, h), Layer: Solid, Mask: Bit(Player) | Bit(Enemy) | Bit(Bullet) | Bit(Debris) | Bit(Pickup)}
}

func playerBody(x, y float64) Body {
	return Body{Rect: core.R(x, y, 16, 16), Layer: Player, Mask: Bit(Solid) | Bit(Enemy) | Bit(Pickup)}
}

func TestAddRemoveAndLookup(t *testing.T) {
	s := NewSpace()
	id := s.Add(playerBody(0, 0))
	if s.Len() != 1 || s.Body(id) == nil {
		t.Fatal("body was not stored")
	}
	s.Remove(id)
	if s.Len() != 0 || s.Body(id) != nil {
		t.Fatal("body was not removed")
	}
	s.Remove(id) // idempotent
}

func TestMoveIsBlockedByASolidWall(t *testing.T) {
	s := NewSpace()
	s.Add(staticBody(100, 0, 32, 200))
	p := s.Add(playerBody(0, 0))

	s.Move(p, core.V(120, 0))
	if got := s.Body(p); got.X != 100-16 {
		t.Fatalf("x = %v, want 84 (flush against the wall)", got.X)
	}
}

func TestMoveSlidesAlongAWall(t *testing.T) {
	s := NewSpace()
	s.Add(staticBody(100, 0, 32, 200))
	p := s.Add(playerBody(0, 0))

	// Down and to the right into the wall: X stops, Y keeps going.
	s.Move(p, core.V(120, 40))
	got := s.Body(p)
	if got.X != 84 {
		t.Fatalf("x = %v, want 84", got.X)
	}
	if got.Y != 40 {
		t.Fatalf("y = %v, want 40 (sliding)", got.Y)
	}
}

func TestMaskDecidesWhatCollides(t *testing.T) {
	s := NewSpace()
	// Debris is a layer the player does not mask, so it is walked through.
	s.Add(Body{Rect: core.R(100, 0, 32, 200), Layer: Debris, Mask: Bit(Bullet)})
	p := s.Add(playerBody(0, 0))

	s.Move(p, core.V(120, 0))
	if got := s.Body(p); got.X != 120 {
		t.Fatalf("x = %v, unaffected body was blocked", got.X)
	}
}

func TestSensorsReportButDoNotBlock(t *testing.T) {
	s := NewSpace()
	pickup := s.Add(Body{
		Rect: core.R(20, 0, 16, 16), Layer: Pickup, Mask: Bit(Player), Sensor: true,
	})
	p := s.Add(playerBody(0, 0))

	s.Move(p, core.V(10, 0))
	if got := s.Body(p); got.X != 10 {
		t.Fatalf("x = %v, sensor blocked the player", got.X)
	}

	contacts := s.Step(1.0 / 60)
	if len(contacts) != 1 || contacts[0].Kind != Enter {
		t.Fatalf("contacts = %v", contacts)
	}
	if set := map[BodyID]bool{contacts[0].A: true, contacts[0].B: true}; !set[p] || !set[pickup] {
		t.Fatalf("contact names the wrong bodies: %v", contacts[0])
	}
}

func TestContactsEnterStayExit(t *testing.T) {
	s := NewSpace()
	wall := s.Add(staticBody(100, 0, 32, 200))
	p := s.Add(playerBody(90, 0)) // overlapping the wall at 100..132

	if c := s.Step(1.0 / 60); len(c) != 1 || c[0].Kind != Enter {
		t.Fatalf("frame 1: %v", c)
	}
	if c := s.Step(1.0 / 60); len(c) != 1 || c[0].Kind != Stay {
		t.Fatalf("frame 2: %v", c)
	}

	s.Body(p).X = 0
	if c := s.Step(1.0 / 60); len(c) != 1 || c[0].Kind != Exit {
		t.Fatalf("frame 3: %v", c)
	}
	if c := s.Step(1.0 / 60); len(c) != 0 {
		t.Fatalf("frame 4 should be quiet: %v", c)
	}
	_ = wall
}

func TestStepIntegratesVelocity(t *testing.T) {
	s := NewSpace()
	b := playerBody(0, 0)
	b.Vel = core.V(60, 0)
	id := s.Add(b)

	s.Step(0.5)
	if got := s.Body(id); got.X != 30 {
		t.Fatalf("x = %v, want 30", got.X)
	}
}

func TestRemovedBodyEmitsNoPhantomExit(t *testing.T) {
	s := NewSpace()
	s.Add(staticBody(100, 0, 32, 200))
	p := s.Add(playerBody(90, 0))

	if c := s.Step(1.0 / 60); len(c) != 1 {
		t.Fatalf("expected an enter, got %v", c)
	}
	s.Remove(p)
	if c := s.Step(1.0 / 60); len(c) != 0 {
		t.Fatalf("exit for a removed body: %v", c)
	}
}

func TestOverlapQuery(t *testing.T) {
	s := NewSpace()
	a := s.Add(Body{Rect: core.R(0, 0, 16, 16), Layer: Enemy, Mask: Bit(Bullet)})
	s.Add(Body{Rect: core.R(200, 200, 16, 16), Layer: Enemy, Mask: Bit(Bullet)})
	s.Add(Body{Rect: core.R(4, 4, 16, 16), Layer: Solid})

	hits := s.Overlap(core.R(2, 2, 8, 8), Bit(Enemy))
	if len(hits) != 1 || hits[0] != a {
		t.Fatalf("hits = %v", hits)
	}
}

func TestBodySpanningCellsIsFoundOnce(t *testing.T) {
	s := NewSpaceCell(8)
	big := s.Add(Body{Rect: core.R(0, 0, 64, 64), Layer: Enemy, Mask: Bit(Bullet)})

	hits := s.Overlap(core.R(4, 4, 4, 4), Bit(Enemy))
	if len(hits) != 1 || hits[0] != big {
		t.Fatalf("a body spanning many cells was returned %d times", len(hits))
	}
}

func TestStepBudgetWithManyBodies(t *testing.T) {
	if raceEnabled {
		t.Skip("wall-clock budget is measured without -race; run `make test` for it")
	}
	s := NewSpace()

	// 300 bodies standing still (the level) ...
	for i := 0; i < 300; i++ {
		x := float64(i%20) * 40
		y := float64(i/20) * 40
		s.Add(staticBody(x, y, 16, 16))
	}
	// ... and 1000 bullets flying through them.
	bullets := make([]BodyID, 0, 1000)
	for i := 0; i < 1000; i++ {
		b := Body{
			Rect:  core.R(float64(i%100)*7, float64(i/100)*20, 4, 4),
			Vel:   core.V(120, 30),
			Layer: Bullet,
			Mask:  Bit(Enemy) | Bit(Solid),
		}
		bullets = append(bullets, s.Add(b))
	}

	steps := 60
	start := time.Now()
	for i := 0; i < steps; i++ {
		s.Step(1.0 / 60)
		// Recycle bullets that left the level, the way a pool would.
		for _, id := range bullets {
			b := s.Body(id)
			if b.X > 900 || b.Y > 900 {
				b.X, b.Y = 0, float64(i%80)
			}
		}
	}
	perStep := time.Since(start) / time.Duration(steps)
	// The frame budget for physics in the plan is 4 ms; leave room for the rest
	// of the loop by asserting well under it.
	if perStep > 4*time.Millisecond {
		t.Fatalf("step took %v with 1300 bodies, budget is 4ms", perStep)
	}
	t.Logf("1300 bodies: %v per step", perStep)
}

func TestLayerNames(t *testing.T) {
	for l, want := range map[Layer]string{
		Solid: "solid", Player: "player", Enemy: "enemy",
		Bullet: "bullet", Pickup: "pickup", Debris: "debris", Sensor: "sensor",
	} {
		if got := l.String(); got != want {
			t.Errorf("layer %d = %q, want %q", l, got, want)
		}
	}
	if Kind(Enter).String() != "enter" || Kind(Exit).String() != "exit" {
		t.Error("contact kind names are wrong")
	}
}

// A body that slides until it stops against a wall is *touching* it, not
// overlapping it: resolution leaves no gap and no penetration. Contacts must
// still fire, or a game can never hear about the wall it is leaning on.
func TestTouchingWallReportsEnterOnce(t *testing.T) {
	s := NewSpace()
	w := s.Add(Body{Rect: core.R(100, 0, 32, 200), Layer: Solid, Mask: Bit(Player)})
	p := s.Add(playerBody(0, 0))

	enters := 0
	for frame := 0; frame < 60; frame++ {
		s.Move(p, core.V(4, 0))
		for _, c := range s.Step(0) {
			if c.Kind == Enter && touches(c, p, w) {
				enters++
			}
		}
	}
	if enters != 1 {
		t.Fatalf("%d Enter events for one approach, want exactly 1", enters)
	}
	b := s.Body(p)
	if got := b.Right(); got != 100 {
		t.Fatalf("right edge = %v, want flush against the wall at 100", got)
	}

	cs := s.Step(0)
	var saw bool
	for _, c := range cs {
		if c.Kind == Stay && touches(c, p, w) {
			saw = true
		}
	}
	if !saw {
		t.Fatalf("resting on a wall must report Stay, got %v", cs)
	}
}

// touching reports whether a contact pair mentions both ids.
func touches(c Contact, a, b BodyID) bool {
	return (c.A == a && c.B == b) || (c.A == b && c.B == a)
}
