// Package box2d is the engine's rigid-body backend: Box2D v3 behind the
// interfaces in pkg/physics.
//
// Box2D is the reference 2D solver — mass, rotation, restitution, friction,
// stacking, jointed bodies — and re-implementing it would be a project of its
// own. The port wrapped here (oliverbestmann/box2d-go) is Box2D's C translated
// to Go, so this package needs no cgo: it builds and tests under CGO_ENABLED=0
// like everything else in the engine.
//
// Two things are deliberately left to the caller:
//
//   - Step once per fixed update, not per frame. The solver is happiest with a
//     constant dt, and pkg/engine already hands one out.
//   - Box2D's Y axis points up in the usual 2D-physics convention; the engine's
//     renderer points it down. This adapter does not flip anything: a positive
//     gravity pulls bodies toward +Y, which on screen is down, and a positive
//     angle turns a body clockwise on screen. One convention, no surprises.
//
// Bodies here are positioned at their centre (unlike pkg/physics.Space, whose
// rectangles are positioned by their top-left corner) because that is what the
// solver integrates and what a rotating body actually needs.
package box2d

import (
	"math"

	b2 "github.com/oliverbestmann/box2d-go"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/physics"
)

// Interface checks: the adapter is the thing games hold, so it has to satisfy
// the contract exactly.
var (
	_ physics.RigidWorld = (*World)(nil)
	_ physics.Rigid      = (*Body)(nil)
)

// Config tunes a World.
type Config struct {
	// Gravity is in world units per second squared. The platformer demo's
	// gravity is 900 downward, so {0, 900} matches its feel.
	Gravity core.Vec2
	// SubSteps is the solver's iteration count per Step. Four is Box2D's
	// default and the right trade for 60 Hz; raise it for stiff stacks.
	SubSteps int32
	// DisableSleep keeps every body awake forever. Sleeping is on by default
	// because a pile of boxes that has settled should cost nothing.
	DisableSleep bool
	// MaxSpeed caps linear speed in units per second; 0 leaves the library
	// default (which is generous). Set it to stop a tunneling bullet.
	MaxSpeed float64
}

// DefaultGravity is what a side-on or top-down-with-falling-things game wants.
var DefaultGravity = core.Vec2{X: 0, Y: 900}

func (c Config) withDefaults() Config {
	if c.Gravity == (core.Vec2{}) {
		c.Gravity = DefaultGravity
	}
	if c.SubSteps <= 0 {
		c.SubSteps = 4
	}
	return c
}

// World is a Box2D simulation.
type World struct {
	cfg    Config
	b2     b2.World
	bodies []*Body
	byID   map[uintptr]*Body
	next   uintptr
	open   bool

	contacts []physics.RigidContact
}

// New starts a simulation. Close it when the scene unloads: the solver owns
// native-side memory that the garbage collector does not know about.
func New(cfg Config) *World {
	cfg = cfg.withDefaults()

	def := b2.DefaultWorldDef()
	def.Gravity = toB2(cfg.Gravity)
	// Single threaded: the engine already splits work by scene, and a worker
	// pool per world would oversubscribe a laptop.
	def.WorkerCount = 0

	w := &World{
		cfg:  cfg,
		b2:   b2.CreateWorld(def),
		byID: make(map[uintptr]*Body),
		open: true,
	}

	if cfg.DisableSleep {
		w.b2.EnableSleeping(0)
	}
	if cfg.MaxSpeed > 0 {
		w.b2.SetMaximumLinearSpeed(float32(cfg.MaxSpeed))
	}
	return w
}

// Add creates a body from a definition.
func (w *World) Add(def physics.RigidDef) physics.Rigid {
	if !w.open {
		panic("box2d: Add on a closed world")
	}

	id := w.next
	w.next++

	bd := b2.DefaultBodyDef()
	bd.Type1 = bodyType(def.Type)
	bd.Position = toB2(def.Pos)
	bd.Rotation = toRot(def.Angle)
	bd.UserData = id
	bd.FixedRotation = flag(def.FixedRotation)
	bd.IsBullet = flag(def.Bullet)

	body := w.b2.CreateBody(bd)

	sd := b2.DefaultShapeDef()
	// Same channel story as pkg/physics.Space: a body only collides with the
	// layers its mask lists, and a mask of zero collides with nothing.
	sd.Filter = b2.Filter{
		CategoryBits: uint64(def.Layer.Bit()),
		MaskBits:     uint64(def.Mask),
	}
	sd.Material.Friction = float32(def.Friction)
	sd.Material.Restitution = float32(def.Restitution)
	sd.IsSensor = flag(def.Sensor)
	sd.EnableContactEvents = 1
	sd.EnableSensorEvents = 1
	sd.EnableHitEvents = 1

	sd.Density = float32(def.Density)
	if def.Type == physics.DynamicBody && sd.Density == 0 {
		// A dynamic body with zero density has infinite mass in Box2D, which
		// turns it into a static body that happens to be able to move. Not what
		// anyone means by "dynamic", so give it something.
		sd.Density = 1
	}

	createShape(body, def.Shape, sd)

	b := &Body{
		w:       w,
		b:       body,
		id:      id,
		typ:     def.Type,
		data:    def.Data,
		alive:   true,
		lastPos: def.Pos,
		lastAng: def.Angle,
	}
	w.bodies = append(w.bodies, b)
	w.byID[id] = b
	return b
}

// createShape attaches the footprint described by shape to body.
func createShape(body b2.Body, shape physics.Shape, sd b2.ShapeDef) {
	switch shape.Kind {
	case physics.ShapeBox:
		if shape.HX <= 0 || shape.HY <= 0 {
			panic("box2d: box needs positive half extents")
		}
		body.CreatePolygonShape(sd, b2.MakeBox(float32(shape.HX), float32(shape.HY)))
	case physics.ShapeCircle:
		if shape.R <= 0 {
			panic("box2d: circle needs a positive radius")
		}
		body.CreateCircleShape(sd, b2.Circle{Center: b2.Vec2{}, Radius: float32(shape.R)})
	case physics.ShapePoly:
		pts := make([]b2.Vec2, len(shape.Points))
		for i, p := range shape.Points {
			pts[i] = toB2(p)
		}
		hull, ok := b2.ComputeHull(pts)
		if !ok {
			panic("box2d: polygon needs 3 to 8 points")
		}
		body.CreatePolygonShape(sd, b2.MakePolygon(hull, 0))
	default:
		panic("box2d: unknown shape kind")
	}
}

// Step advances the simulation by dt and returns the contacts that changed
// during this step: Enter, Exit, and Hit (an impact with a closing speed).
// Sensors report through the same channel, which is how a pickup knows it was
// walked into.
//
// The returned slice is reused by the next call, so copy it if you keep it.
func (w *World) Step(dt float64) []physics.RigidContact {
	if !w.open || dt <= 0 {
		return nil
	}

	w.b2.Step(float32(dt), w.cfg.SubSteps)

	w.contacts = w.contacts[:0]

	contacts := w.b2.GetContactEvents()
	for _, e := range contacts.BeginEvents {
		w.report(physics.Enter, e.ShapeIdA, e.ShapeIdB, core.Vec2{}, core.Vec2{}, 0)
	}
	for _, e := range contacts.EndEvents {
		w.report(physics.Exit, e.ShapeIdA, e.ShapeIdB, core.Vec2{}, core.Vec2{}, 0)
	}
	for _, e := range contacts.HitEvents {
		w.report(physics.Hit, e.ShapeIdA, e.ShapeIdB, fromB2(e.Normal), fromB2(e.Point), float64(e.ApproachSpeed))
	}

	sensors := w.b2.GetSensorEvents()
	for _, e := range sensors.BeginEvents {
		w.report(physics.Enter, e.SensorShapeId, e.VisitorShapeId, core.Vec2{}, core.Vec2{}, 0)
	}
	for _, e := range sensors.EndEvents {
		w.report(physics.Exit, e.SensorShapeId, e.VisitorShapeId, core.Vec2{}, core.Vec2{}, 0)
	}

	return w.contacts
}

// report appends one contact, dropping pairs that involve a body this world
// does not know (a shape that outlived its Go wrapper).
func (w *World) report(kind physics.Kind, a, b b2.ShapeId, normal, point core.Vec2, speed float64) {
	ba := w.owner(a)
	bb := w.owner(b)
	if ba == nil || bb == nil {
		return
	}
	w.contacts = append(w.contacts, physics.RigidContact{
		Kind:   kind,
		A:      ba,
		B:      bb,
		Normal: normal,
		Point:  point,
		Speed:  speed,
	})
}

// owner maps a shape id back to the Go body that owns it, via the user data the
// body was created with.
func (w *World) owner(id b2.ShapeId) *Body {
	shape := b2.Shape{Id: id}
	if shape.IsValid() == 0 {
		return nil
	}
	return w.byID[shape.GetBody().GetUserData()]
}

// Bodies lists the live bodies in creation order: the order is stable, which
// makes a captured frame reproducible.
func (w *World) Bodies() []physics.Rigid {
	out := make([]physics.Rigid, 0, len(w.bodies))
	for _, b := range w.bodies {
		if b.alive {
			out = append(out, b)
		}
	}
	return out
}

// Count is the number of live bodies.
func (w *World) Count() int {
	n := 0
	for _, b := range w.bodies {
		if b.alive {
			n++
		}
	}
	return n
}

// Stats returns Box2D's own counters: body, shape, contact and island counts,
// plus the bytes the solver allocated. Useful in the debug panel.
func (w *World) Stats() Stats {
	if !w.open {
		return Stats{}
	}
	c := w.b2.GetCounters()
	return Stats{
		Bodies:   int(c.BodyCount),
		Shapes:   int(c.ShapeCount),
		Contacts: int(c.ContactCount),
		Islands:  int(c.IslandCount),
		Bytes:    int(c.ByteCount),
	}
}

// Stats is a snapshot of the solver's workload.
type Stats struct {
	Bodies, Shapes, Contacts, Islands, Bytes int
}

// Close frees the simulation. Every body becomes dead; calling Step again is a
// no-op rather than a crash.
func (w *World) Close() {
	if !w.open {
		return
	}
	w.b2.DestroyWorld()
	w.open = false
	for _, b := range w.bodies {
		b.alive = false
	}
	w.bodies = nil
	w.byID = nil
}

// Body is one rigid body.
type Body struct {
	w    *World
	b    b2.Body
	id   uintptr
	typ  physics.RigidType
	data any

	alive bool
	// lastPos and lastAng are the last values read while the body was valid, so
	// a destroyed body still answers questions instead of poking a freed id.
	lastPos core.Vec2
	lastAng float64
}

// ID is stable for the life of the body and unique inside its world.
func (b *Body) ID() uint32 { return uint32(b.id) }

// Type says what the body's mass means.
func (b *Body) Type() physics.RigidType { return b.typ }

// Position is the body's centre in world space.
func (b *Body) Position() core.Vec2 {
	if !b.alive {
		return b.lastPos
	}
	b.lastPos = fromB2(b.b.GetPosition())
	return b.lastPos
}

// SetPosition teleports the body. On a dynamic body this is a cheat: the solver
// does not see the distance travelled, so nothing in between is hit.
func (b *Body) SetPosition(p core.Vec2) {
	b.lastPos = p
	if !b.alive {
		return
	}
	b.b.SetTransform(toB2(p), b.b.GetRotation())
}

// Angle is the body's rotation in radians.
func (b *Body) Angle() float64 {
	if !b.alive {
		return b.lastAng
	}
	b.lastAng = float64(b.b.GetRotation().Angle())
	return b.lastAng
}

// SetAngle rotates the body in place.
func (b *Body) SetAngle(a float64) {
	b.lastAng = a
	if !b.alive {
		return
	}
	b.b.SetTransform(b.b.GetPosition(), toRot(a))
}

// Velocity is the body's linear velocity in units per second.
func (b *Body) Velocity() core.Vec2 {
	if !b.alive {
		return core.Vec2{}
	}
	return fromB2(b.b.GetLinearVelocity())
}

// SetVelocity overrides the body's velocity: a character controller, a launch,
// a dash.
func (b *Body) SetVelocity(v core.Vec2) {
	if !b.alive {
		return
	}
	b.b.SetLinearVelocity(toB2(v))
}

// ApplyImpulse adds momentum at the centre of mass: jump, knockback, explosion.
func (b *Body) ApplyImpulse(v core.Vec2) {
	if !b.alive {
		return
	}
	b.b.ApplyLinearImpulseToCenter(toB2(v), 1)
}

// Mass is the body's mass; static bodies report 0.
func (b *Body) Mass() float64 {
	if !b.alive {
		return 0
	}
	return float64(b.b.GetMass())
}

// Awake reports whether the solver is still simulating this body. A sleeping
// body costs nothing until something touches it.
func (b *Body) Awake() bool {
	return b.alive && b.b.IsAwake() != 0
}

// Data is whatever the game attached to the body.
func (b *Body) Data() any { return b.data }

// SetData replaces the payload; the renderer's sync pass uses it to find the
// entity a body belongs to.
func (b *Body) SetData(v any) { b.data = v }

// Alive reports whether the body still exists.
func (b *Body) Alive() bool { return b.alive }

// Destroy removes the body from the world. Further calls are safe no-ops.
func (b *Body) Destroy() {
	if !b.alive {
		return
	}
	b.lastPos = b.Position()
	b.lastAng = b.Angle()
	b.b.DestroyBody()
	b.alive = false
	if b.w.byID != nil {
		delete(b.w.byID, b.id)
	}
}

func bodyType(t physics.RigidType) b2.BodyType {
	switch t {
	case physics.StaticBody:
		return b2.StaticBody
	case physics.KinematicBody:
		return b2.KinematicBody
	case physics.DynamicBody:
		return b2.DynamicBody
	}
	panic("box2d: unknown body type")
}

func toB2(v core.Vec2) b2.Vec2 { return b2.Vec2{X: float32(v.X), Y: float32(v.Y)} }

func fromB2(v b2.Vec2) core.Vec2 { return core.Vec2{X: float64(v.X), Y: float64(v.Y)} }

// toRot builds a rotation from an angle. Box2D stores a unit complex number
// rather than an angle, which avoids trigonometry in its inner loop.
func toRot(a float64) b2.Rot {
	return b2.Rot{C: float32(math.Cos(a)), S: float32(math.Sin(a))}
}

func flag(on bool) uint8 {
	if on {
		return 1
	}
	return 0
}
