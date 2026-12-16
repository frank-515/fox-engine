// Package ecs is the entity store: a thin layer over donburi that adds the one
// thing game code always ends up writing by hand — deferred destruction.
//
// The rule is that an entity is never removed while systems are iterating. A
// system calls World.Destroy and the entity survives until the frame is over;
// World.Flush, called once by the engine's update loop, does the removals.
package ecs

import (
	"github.com/yohamta/donburi"
	"github.com/yohamta/donburi/filter"

	"github.com/frank-515/fox-engine/pkg/core"
)

// World is an entity container with a destruction queue.
type World struct {
	donburi.World
	pending []donburi.Entity
}

// New returns an empty world.
func New() *World {
	return &World{World: donburi.NewWorld()}
}

// Spawn creates an entity, optionally with components already attached.
func (w *World) Spawn(components ...donburi.IComponentType) *donburi.Entry {
	return w.Entry(w.Create(components...))
}

// Destroy queues an entity for removal at the end of the frame. Destroying the
// same entity twice is harmless, which keeps systems simple.
func (w *World) Destroy(e *donburi.Entry) {
	if e == nil || !e.Valid() {
		return
	}
	w.pending = append(w.pending, e.Entity())
}

// DestroyEntity is Destroy for callers that only hold an entity handle.
func (w *World) DestroyEntity(e donburi.Entity) {
	if !w.Valid(e) {
		return
	}
	w.pending = append(w.pending, e)
}

// Pending reports how many entities are waiting for removal.
func (w *World) Pending() int { return len(w.pending) }

// Flush performs the queued removals. Call it once per frame, after every
// system has run.
func (w *World) Flush() {
	for _, e := range w.pending {
		if w.Valid(e) {
			w.Remove(e)
		}
	}
	w.pending = w.pending[:0]
}

// Query is a convenience wrapper that keeps the component list readable at the
// call site: Query(w).Each(ctPosition, ctVelocity, ...).
func Query(w donburi.World, required ...donburi.IComponentType) *donburi.Query {
	return donburi.NewQuery(filter.Contains(required...))
}

// Each runs fn for every entity that has the given components. It is the shape
// most systems want; use donburi.NewQuery directly when the filter is not
// "contains".
func Each(w donburi.World, fn func(*donburi.Entry), required ...donburi.IComponentType) {
	Query(w, required...).Each(w, fn)
}

// Position is the world-space position of an entity's anchor. What the anchor
// means is the game's choice: the demo treats it as a sprite's top-left corner,
// because that is what the renderer and the physics rect both take. The ECS only
// stores the number.
type Position struct {
	core.Vec2
}

// Velocity is world units per second.
type Velocity struct {
	core.Vec2
}

// NewPosition, NewVelocity and friends are component types. They are package
// level values on purpose: donburi looks components up by identity, and a game
// that creates its own duplicate type silently gets a second component.
var (
	CTPosition = donburi.NewComponentType[Position]()
	CTVelo     = donburi.NewComponentType[Velocity]()
	CTName     = donburi.NewComponentType[Name]()
)

// Name is a debug label, shown in scene dumps and the overlay.
type Name struct {
	Value string
}

// Pos reads the position of an entry, or the zero vector when it has none.
func Pos(e *donburi.Entry) core.Vec2 { return donburi.Get[Position](e, CTPosition).Vec2 }

// SetPos writes the position of an entry.
func SetPos(e *donburi.Entry, p core.Vec2) { donburi.Get[Position](e, CTPosition).Vec2 = p }

// Vel reads the velocity of an entry, or the zero vector when it has none.
func Vel(e *donburi.Entry) core.Vec2 { return donburi.Get[Velocity](e, CTVelo).Vec2 }

// NameOf returns the debug label of an entry, or "" when it has none.
func NameOf(e *donburi.Entry) string {
	if !e.HasComponent(CTName) {
		return ""
	}
	return donburi.Get[Name](e, CTName).Value
}
