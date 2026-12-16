package box2d

import (
	"image/color"
	"math"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/physics"
)

const dt = 1.0 / 60.0

var gravity = core.Vec2{X: 0, Y: 900}

// newWorld builds a world with the demo's gravity and closes it with the test.
func newWorld(t *testing.T) *World {
	t.Helper()
	w := New(Config{Gravity: gravity})
	t.Cleanup(w.Close)
	return w
}

// ground adds a wide static slab whose top surface is at topY.
func ground(w *World, topY float64, restitution float64) physics.Rigid {
	return w.Add(physics.RigidDef{
		Type:        physics.StaticBody,
		Pos:         core.Vec2{X: 200, Y: topY + 10},
		Shape:       physics.BoxShape(200, 10),
		Restitution: restitution,
		Layer:       physics.Solid,
		Mask:        physics.Bit(physics.Solid) | physics.Bit(physics.Player) | physics.Bit(physics.Enemy) | physics.Bit(physics.Debris),
	})
}

// stepAll runs n steps and returns every contact reported along the way.
func stepAll(w *World, n int) []physics.RigidContact {
	var all []physics.RigidContact
	for range n {
		for _, c := range w.Step(dt) {
			all = append(all, c)
		}
	}
	return all
}

func finite(p core.Vec2) bool {
	return !math.IsNaN(p.X) && !math.IsNaN(p.Y) && !math.IsInf(p.X, 0) && !math.IsInf(p.Y, 0)
}

func TestBoxFallsAndRestsOnGround(t *testing.T) {
	w := newWorld(t)
	ground(w, 196, 0)

	box := w.Add(physics.RigidDef{
		Type:  physics.DynamicBody,
		Pos:   core.Vec2{X: 200, Y: 0},
		Shape: physics.BoxShape(4, 4),
		Layer: physics.Debris,
		Mask:  physics.Bit(physics.Solid),
	})

	stepAll(w, 240)

	p := box.Position()
	if !finite(p) {
		t.Fatalf("position is not finite: %+v", p)
	}
	// Ground top is y=196 and the box is a half extent of 4: it rests at 192.
	if math.Abs(p.Y-192) > 1.5 {
		t.Errorf("box should rest at y≈192, got %.2f", p.Y)
	}
	if v := box.Velocity(); math.Abs(v.Y) > 5 {
		t.Errorf("box should be at rest, velocity %+v", v)
	}
}

func TestRestitutionMakesItBounce(t *testing.T) {
	w := newWorld(t)
	ground(w, 196, 0.8)

	ball := w.Add(physics.RigidDef{
		Type:        physics.DynamicBody,
		Pos:         core.Vec2{X: 200, Y: 150},
		Shape:       physics.CircleShape(4),
		Restitution: 0.8,
		Layer:       physics.Debris,
		Mask:        physics.Bit(physics.Solid),
	})

	// Fall, hit, and rebound: track the lowest point reached after impact.
	var touched bool
	var contactedAt float64
	minAfter := math.Inf(1)
	for range 240 {
		w.Step(dt)
		if !touched && ball.Position().Y > 185 {
			touched = true
			contactedAt = ball.Position().Y
			continue
		}
		if touched {
			minAfter = math.Min(minAfter, ball.Position().Y)
		}
	}

	if !touched {
		t.Fatal("the ball never reached the ground")
	}
	if minAfter >= contactedAt-5 {
		t.Errorf("a 0.8 restitution ball should bounce back up: left contact at y=%.2f, highest rebound %.2f", contactedAt, minAfter)
	}
}

func TestSensorReportsEnterAndExit(t *testing.T) {
	w := newWorld(t)

	trigger := w.Add(physics.RigidDef{
		Type:   physics.StaticBody,
		Pos:    core.Vec2{X: 200, Y: 100},
		Shape:  physics.CircleShape(20),
		Sensor: true,
		Layer:  physics.Sensor,
		Mask:   physics.Bit(physics.Player),
	})
	player := w.Add(physics.RigidDef{
		Type:  physics.DynamicBody,
		Pos:   core.Vec2{X: 200, Y: 20},
		Shape: physics.BoxShape(4, 4),
		Layer: physics.Player,
		Mask:  physics.Bit(physics.Sensor),
	})

	contacts := stepAll(w, 200)

	var enters, exits int
	for _, c := range contacts {
		if c.A != physics.Rigid(trigger) && c.B != physics.Rigid(trigger) {
			continue
		}
		switch c.Kind {
		case physics.Enter:
			enters++
		case physics.Exit:
			exits++
		}
	}

	if enters != 1 || exits != 1 {
		t.Fatalf("want one Enter and one Exit through the trigger, got %d and %d", enters, exits)
	}
	// A sensor never blocks: the player keeps falling through it.
	if player.Position().Y < 100 {
		t.Errorf("sensor blocked the player, y=%.2f", player.Position().Y)
	}
}

func TestHitEventCarriesSpeedAndPoint(t *testing.T) {
	w := newWorld(t)
	ground(w, 196, 0)

	w.Add(physics.RigidDef{
		Type:  physics.DynamicBody,
		Pos:   core.Vec2{X: 200, Y: 100},
		Shape: physics.BoxShape(4, 4),
		Layer: physics.Debris,
		Mask:  physics.Bit(physics.Solid),
	})

	var hit *physics.RigidContact
	for _, c := range stepAll(w, 120) {
		if c.Kind == physics.Hit {
			hit = &c
			break
		}
	}
	if hit == nil {
		t.Fatal("expected a Hit contact when the box lands")
	}
	if hit.Speed <= 0 {
		t.Errorf("hit speed should be positive, got %.2f", hit.Speed)
	}
	if hit.Point.Y < 190 || hit.Point.Y > 200 {
		t.Errorf("hit point should be at the ground surface, got %+v", hit.Point)
	}
}

func TestDestroyedBodyIsSafe(t *testing.T) {
	w := newWorld(t)
	ground(w, 196, 0)

	box := w.Add(physics.RigidDef{
		Type:  physics.DynamicBody,
		Pos:   core.Vec2{X: 200, Y: 100},
		Shape: physics.BoxShape(4, 4),
		Layer: physics.Debris,
		Mask:  physics.Bit(physics.Solid),
	})
	stepAll(w, 10)

	before := w.Count()
	box.Destroy()

	if box.Alive() {
		t.Error("a destroyed body reports itself alive")
	}
	if got := w.Count(); got != before-1 {
		t.Errorf("count should drop by one: %d then %d", before, got)
	}
	// Reading a dead body must not touch the solver: it returns the last state.
	if p := box.Position(); !finite(p) {
		t.Errorf("dead body position is not finite: %+v", p)
	}
	box.Destroy()                     // idempotent
	box.SetVelocity(core.Vec2{X: 10}) // must not panic
	box.ApplyImpulse(core.Vec2{X: 10})
}

func TestPolygonBodyLands(t *testing.T) {
	w := newWorld(t)
	ground(w, 196, 0)

	var pts []core.Vec2
	for i := range 6 {
		a := 2 * math.Pi * float64(i) / 6
		pts = append(pts, core.Vec2{X: 6 * math.Cos(a), Y: 6 * math.Sin(a)})
	}
	hex := w.Add(physics.RigidDef{
		Type:  physics.DynamicBody,
		Pos:   core.Vec2{X: 200, Y: 100},
		Shape: physics.PolyShape(pts...),
		Layer: physics.Debris,
		Mask:  physics.Bit(physics.Solid),
	})

	stepAll(w, 300)

	p := hex.Position()
	if !finite(p) {
		t.Fatalf("hexagon position is not finite: %+v", p)
	}
	if p.Y < 180 || p.Y > 200 {
		t.Errorf("hexagon should settle on the ground, y=%.2f", p.Y)
	}
}

func TestDeterministic(t *testing.T) {
	run := func() []core.Vec2 {
		w := New(Config{Gravity: gravity})
		defer w.Close()
		ground(w, 196, 0.2)

		var bodies []physics.Rigid
		for i := range 20 {
			bodies = append(bodies, w.Add(physics.RigidDef{
				Type:        physics.DynamicBody,
				Pos:         core.Vec2{X: 60 + float64(i)*7, Y: float64(20 + i*5)},
				Angle:       float64(i) * 0.3,
				Shape:       physics.BoxShape(3, 3),
				Restitution: 0.2,
				Layer:       physics.Debris,
				Mask:        physics.Bit(physics.Solid) | physics.Bit(physics.Debris),
			}))
		}
		stepAll(w, 180)

		out := make([]core.Vec2, len(bodies))
		for i, b := range bodies {
			out[i] = b.Position()
		}
		return out
	}

	a, b := run(), run()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("body %d diverged: %+v vs %+v", i, a[i], b[i])
		}
	}
}

func TestMaskStopsContacts(t *testing.T) {
	w := newWorld(t)

	w.Add(physics.RigidDef{
		Type:  physics.DynamicBody,
		Pos:   core.Vec2{X: 200, Y: 100},
		Shape: physics.BoxShape(8, 8),
		Layer: physics.Player,
		// Masks nothing: nothing can touch it.
		Mask: 0,
	})
	w.Add(physics.RigidDef{
		Type:  physics.DynamicBody,
		Pos:   core.Vec2{X: 205, Y: 100},
		Shape: physics.BoxShape(8, 8),
		Layer: physics.Enemy,
		Mask:  physics.Bit(physics.Player),
	})

	for _, c := range stepAll(w, 60) {
		t.Errorf("bodies with disjoint masks reported a contact: %+v", c)
	}
}

func TestImpulseScalesWithMass(t *testing.T) {
	w := New(Config{Gravity: core.Vec2{}, DisableSleep: true})
	defer w.Close()

	light := w.Add(physics.RigidDef{
		Type: physics.DynamicBody, Shape: physics.BoxShape(4, 4),
		Density: 1, Layer: physics.Debris, Mask: physics.Bit(physics.Debris),
	})
	heavy := w.Add(physics.RigidDef{
		Type: physics.DynamicBody, Shape: physics.BoxShape(4, 4),
		Density: 10, Layer: physics.Debris, Mask: physics.Bit(physics.Debris),
	})

	if light.Mass() >= heavy.Mass() {
		t.Fatalf("density should drive mass: %f vs %f", light.Mass(), heavy.Mass())
	}

	light.ApplyImpulse(core.Vec2{X: 100})
	heavy.ApplyImpulse(core.Vec2{X: 100})

	if light.Velocity().X <= heavy.Velocity().X {
		t.Errorf("same impulse should move the lighter body faster: %+v vs %+v", light.Velocity(), heavy.Velocity())
	}

	wall := w.Add(physics.RigidDef{Type: physics.StaticBody, Shape: physics.BoxShape(4, 60)})
	wall.ApplyImpulse(core.Vec2{X: 1000})
	if v := wall.Velocity(); v != (core.Vec2{}) {
		t.Errorf("a static body must not move, got %+v", v)
	}
}

func TestManyBodiesStayFinite(t *testing.T) {
	w := newWorld(t)
	ground(w, 250, 0)

	var bodies []physics.Rigid
	for i := range 300 {
		bodies = append(bodies, w.Add(physics.RigidDef{
			Type:  physics.DynamicBody,
			Pos:   core.Vec2{X: 40 + float64(i%20)*8, Y: float64(i/20) * 8},
			Shape: physics.BoxShape(3, 3),
			Layer: physics.Debris,
			Mask:  physics.Bit(physics.Solid) | physics.Bit(physics.Debris),
		}))
	}
	if got := w.Count(); got != 301 {
		t.Fatalf("want 301 bodies, got %d", got)
	}

	stepAll(w, 180)

	for i, b := range bodies {
		if p := b.Position(); !finite(p) {
			t.Fatalf("body %d went non-finite: %+v", i, p)
		}
	}

	stats := w.Stats()
	if stats.Bodies != 301 || stats.Shapes != 301 {
		t.Errorf("solver counters look wrong: %+v", stats)
	}
	t.Logf("300 boxes: %d contacts, %d islands, %d bytes", stats.Contacts, stats.Islands, stats.Bytes)
}

func TestStepAfterCloseIsNoOp(t *testing.T) {
	w := New(Config{Gravity: gravity})
	b := w.Add(physics.RigidDef{Type: physics.DynamicBody, Shape: physics.BoxShape(4, 4)})
	w.Close()

	if got := w.Step(dt); got != nil {
		t.Errorf("stepping a closed world should report nothing, got %d contacts", len(got))
	}
	if b.Alive() {
		t.Error("closing the world should kill its bodies")
	}
	if got := w.Count(); got != 0 {
		t.Errorf("closed world should have no bodies, got %d", got)
	}
	w.Close() // idempotent
}

// recorder collects the lines a debug pass emits.
type recorder struct {
	lines [][2]core.Vec2
}

func (r *recorder) Line(a, b core.Vec2, _ color.Color) {
	r.lines = append(r.lines, [2]core.Vec2{a, b})
}

func TestDebugDrawStrokesShapes(t *testing.T) {
	w := newWorld(t)
	ground(w, 196, 0)
	w.Add(physics.RigidDef{Type: physics.DynamicBody, Pos: core.Vec2{X: 200, Y: 100}, Shape: physics.CircleShape(6)})
	w.Add(physics.RigidDef{Type: physics.DynamicBody, Pos: core.Vec2{X: 210, Y: 100}, Shape: physics.BoxShape(6, 6)})
	w.Step(dt)

	rec := &recorder{}
	w.DebugDraw(rec, color.White)

	// A box is 4 edges, a circle is 16 segments: the ground adds 4 more.
	if len(rec.lines) < 20 {
		t.Errorf("expected the box, the circle and the ground to be stroked, got %d lines", len(rec.lines))
	}
	for _, l := range rec.lines {
		if !finite(l[0]) || !finite(l[1]) {
			t.Fatalf("debug line is not finite: %+v", l)
		}
	}
}

// benchWorld builds the shape of the engine's performance target: 300 crates on
// the ground, plus (optionally) 1000 bullets in flight.
func benchWorld(b *testing.B, bullets int) *World {
	b.Helper()
	w := New(Config{Gravity: gravity})
	ground(w, 400, 0.1)

	for i := range 300 {
		w.Add(physics.RigidDef{
			Type:  physics.DynamicBody,
			Pos:   core.Vec2{X: 20 + float64(i%20)*10, Y: 390 - float64(i/20)*9},
			Shape: physics.BoxShape(4, 4),
			Layer: physics.Debris,
			Mask:  physics.Bit(physics.Solid) | physics.Bit(physics.Debris),
		})
	}
	for i := range bullets {
		w.Add(physics.RigidDef{
			Type:  physics.DynamicBody,
			Pos:   core.Vec2{X: float64(i % 100), Y: float64(i / 100)},
			Shape: physics.CircleShape(1),
			// Bullets fly fast and must not tunnel: that is what IsBullet is for.
			Bullet: true,
			Layer:  physics.Bullet,
			Mask:   physics.Bit(physics.Solid) | physics.Bit(physics.Debris),
		})
	}
	return w
}

func BenchmarkStep300(b *testing.B) {
	w := benchWorld(b, 0)
	defer w.Close()
	for b.Loop() {
		w.Step(dt)
	}
}

func BenchmarkStep300Plus1000Bullets(b *testing.B) {
	w := benchWorld(b, 1000)
	defer w.Close()
	for b.Loop() {
		w.Step(dt)
	}
}
