package physics

import "github.com/frank-515/fox-engine/pkg/core"

// This file is the rigid-body half of the collision layer.
//
// Space (space.go) is an AABB mover: walls that stop a character, platforms it
// can stand on, sensors that report a contact. It has no mass, no rotation and
// no stacking, which is exactly what a top-down shooter or a platformer needs
// and nothing it does not.
//
// Some games need the other thing: crates that tumble, balls that bounce, things
// that pile up. That is a real solver, and re-implementing one is a project in
// itself, so it comes from Box2D behind the interfaces below. Gameplay code
// talks to RigidWorld and Rigid and never imports a solver.

// ShapeKind names the footprint of a rigid body.
type ShapeKind uint8

const (
	// ShapeBox is an axis-aligned rectangle given by half extents.
	ShapeBox ShapeKind = iota
	// ShapeCircle is a disc.
	ShapeCircle
	// ShapePoly is a convex hull of up to 8 points.
	ShapePoly
)

// Shape is a rigid body's footprint, described without naming a backend.
type Shape struct {
	Kind ShapeKind
	// HX, HY are half extents; used by ShapeBox.
	HX, HY float64
	// R is the radius; used by ShapeCircle.
	R float64
	// Points is the hull, counter-clockwise in the renderer's Y-down screen
	// space; used by ShapePoly. At most 8 points (a Box2D limit).
	Points []core.Vec2
}

// BoxShape makes a rectangle from its half extents.
func BoxShape(hx, hy float64) Shape { return Shape{Kind: ShapeBox, HX: hx, HY: hy} }

// CircleShape makes a disc.
func CircleShape(r float64) Shape { return Shape{Kind: ShapeCircle, R: r} }

// PolyShape makes a convex hull. The points are taken as given; a backend is
// allowed to compute the hull itself if they are not convex.
func PolyShape(points ...core.Vec2) Shape {
	return Shape{Kind: ShapePoly, Points: points}
}

// RigidType is what a body's mass means: nothing, infinite, or real.
type RigidType uint8

const (
	// StaticBody never moves on its own: ground, walls.
	StaticBody RigidType = iota
	// KinematicBody moves by its velocity alone and pushes dynamic bodies.
	KinematicBody
	// DynamicBody has mass, is moved by forces and collides with everything.
	DynamicBody
)

// RigidDef describes a body to add to a rigid world.
type RigidDef struct {
	Type  RigidType
	Pos   core.Vec2
	Angle float64
	Shape Shape

	// Density is mass per unit area. A dynamic body with density 0 gets a
	// default of 1 so it is not silently infinite mass.
	Density float64
	// Friction and Restitution are surface properties; a restitution of 1
	// bounces without loss, 0 does not bounce.
	Friction    float64
	Restitution float64

	// Sensor bodies report contacts but nothing collides with them.
	Sensor bool
	// FixedRotation keeps a body upright (characters usually want this).
	FixedRotation bool
	// Bullet enables continuous collision detection for fast movers.
	Bullet bool

	// Layer and Mask use the same six channels as Space, so a rigid body and an
	// AABB body can share one collision story.
	Layer Layer
	Mask  Mask

	// Data is whatever the game wants to hang off the body, usually an entity.
	Data any
}

// Rigid is a body with mass and rotation.
type Rigid interface {
	// ID is stable for the life of the body and unique inside its world.
	ID() uint32
	Position() core.Vec2
	SetPosition(core.Vec2)
	Angle() float64
	Velocity() core.Vec2
	SetVelocity(core.Vec2)
	// ApplyImpulse adds an instantaneous change of momentum: jumps, knockback,
	// explosions. Mass divides it, so heavy things move less.
	ApplyImpulse(core.Vec2)
	// Mass is the body's mass in kilograms; a body with no mass (static) is 0.
	// It decides how far an impulse throws it, so gameplay reads it for knockback.
	Mass() float64
	Data() any
	Alive() bool
	Destroy()
}

// RigidContact is one pair reported by a rigid world after a Step.
type RigidContact struct {
	Kind Kind
	A, B Rigid
	// Normal points from A to B at the contact.
	Normal core.Vec2
	// Point is the contact position in world space (Hit only).
	Point core.Vec2
	// Speed is the closing speed at impact (Hit only), in units per second.
	Speed float64
}

// RigidWorld is a rigid-body backend: add bodies, step them, read what touched.
type RigidWorld interface {
	Add(RigidDef) Rigid
	// Step advances the simulation and returns the contacts that changed state
	// (or hit) during this step. Call it once per fixed update, not per frame.
	Step(dt float64) []RigidContact
	Bodies() []Rigid
	Count() int
	// Close frees the simulation. The world is unusable after it.
	Close()
}
