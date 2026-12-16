// Package physics is the engine's collision layer.
//
// It is deliberately not a rigid-body simulator. Phase 3 needs two things: walls
// that characters cannot pass through, and contact events that gameplay can
// react to (shake the camera, flash a sprite, spawn debris). Rotation, stacking
// and joints are box2d's job, and box2d will arrive behind the same Space API.
//
// The broadphase is a uniform grid (a flat hash of cells), because the target is
// 300 entities plus 1000 bullets at 60 Hz: brute force would be half a million
// pair tests per frame, a grid is a few thousand.
package physics

import (
	"math"

	"github.com/frank515/fox-engine/pkg/core"
)

// Layer names a collision channel. Six layers plus a sensor channel, as decided
// in the plan.
type Layer uint8

const (
	Solid Layer = iota
	Player
	Enemy
	Bullet
	Pickup
	Debris
	Sensor // trigger volumes: they report contacts, they never block
	layerCount
)

// String makes layers readable in debug output.
func (l Layer) String() string {
	switch l {
	case Solid:
		return "solid"
	case Player:
		return "player"
	case Enemy:
		return "enemy"
	case Bullet:
		return "bullet"
	case Pickup:
		return "pickup"
	case Debris:
		return "debris"
	case Sensor:
		return "sensor"
	}
	return "unknown"
}

// Bit returns the layer as a mask bit.
func (l Layer) Bit() Mask { return Mask(1) << l }

// Bit is the shortest way to write a single-layer mask.
func Bit(l Layer) Mask { return l.Bit() }

// Mask is a set of layers a body tests against.
type Mask uint16

// Has reports whether the mask contains the layer.
func (m Mask) Has(l Layer) bool { return m&l.Bit() != 0 }

// BodyID identifies a body inside one Space. Its zero value is invalid, so a
// struct field of this type is safe to leave unset.
type BodyID uint32

// Body is one axis-aligned box.
//
// X, Y is the top-left corner, not the centre: sprites are positioned by their
// feet and the renderer already reasons in top-left rectangles, so keeping one
// convention avoids a whole class of off-by-half-a-sprite bugs.
type Body struct {
	core.Rect
	// Vel is in world units per second; Step integrates it.
	Vel core.Vec2
	// Layer is the channel this body belongs to.
	Layer Layer
	// Mask lists the layers this body collides with. A body that does not mask
	// another layer is walked through by it.
	Mask Mask
	// Sensor bodies report contacts but never block movement.
	Sensor bool
	// OneWay makes a solid one-directional: it stops bodies falling onto it
	// from above and lets everything else through. This is the platform in every
	// platformer — a mushroom top you can jump up through and land on.
	OneWay bool
	// DropThrough is a countdown, in seconds, during which this body ignores
	// OneWay platforms. Player input ("hold down + jump") sets it so a character
	// can fall through the platform it is standing on. Step decrements it.
	DropThrough float64
	// Slope is the rise of the top surface per unit of horizontal distance
	// (dy/dx). Zero is flat. A body with Slope is walkable ground: it is never
	// solid from the side, so a character can walk up it from either end.
	Slope float64
	// Data is whatever the game wants to hang off the body, usually an entity.
	Data any

	active bool
}

// Center returns the middle of the body.
func (b *Body) Center() core.Vec2 { return b.Rect.Center() }

// SurfaceAt is the world Y of the walkable top surface at world X. For a flat
// body it is just Y; for a slope it follows Slope and is clamped to the body's
// horizontal span, so a character at the far edge stands on the edge height
// rather than on a surface that does not exist there.
func (b *Body) SurfaceAt(x float64) float64 {
	if b.Slope == 0 {
		return b.Y
	}
	if x < b.X {
		x = b.X
	}
	if x > b.Right() {
		x = b.Right()
	}
	return b.Y + (x-b.X)*b.Slope
}

// angled reports whether this body needs the slope treatment.
func (b *Body) angled() bool { return b.Slope != 0 }

// Kind is what a contact event means.
type Kind uint8

const (
	// Exit is first so the zero value of a Kind is not "Enter" by accident.
	Exit Kind = iota
	Enter
	Stay
)

// String makes contacts readable in logs.
func (k Kind) String() string {
	switch k {
	case Enter:
		return "enter"
	case Stay:
		return "stay"
	}
	return "exit"
}

// Contact is one pair overlap, reported once per frame for the pair's state.
type Contact struct {
	Kind Kind
	A, B BodyID
}

type pair struct{ a, b BodyID }

// Space is a set of bodies plus the grid used to find their neighbours.
type Space struct {
	cell      float64
	bodies    map[BodyID]*Body
	order     []BodyID // stable iteration for deterministic contacts
	next      BodyID
	cellOf    map[int64][]BodyID
	gridStale bool
	overlaps  map[pair]bool // pairs that overlapped last frame
	current   map[pair]bool // pairs that overlap this frame (reused, swapped)
	tmpCells  []int64       // scratch for cell lookups, valid only within a call
	candBuf   []BodyID      // scratch for candidate lists
	seenBuf   map[BodyID]bool
}

// DefaultCell is the grid cell size. It is a compromise: too small and a body
// spans many cells, too large and every query scans a crowded bucket. At the
// demo's scale 64 keeps a 16x16 sprite in one or two cells.
const DefaultCell = 64.0

// NewSpace returns an empty space with the default cell size.
func NewSpace() *Space { return NewSpaceCell(DefaultCell) }

// NewSpaceCell returns an empty space with a custom cell size.
func NewSpaceCell(cell float64) *Space {
	if cell <= 0 {
		cell = DefaultCell
	}
	return &Space{
		cell:     cell,
		bodies:   make(map[BodyID]*Body),
		cellOf:   make(map[int64][]BodyID),
		overlaps: make(map[pair]bool),
		current:  make(map[pair]bool),
		seenBuf:  make(map[BodyID]bool),
	}
}

// Add inserts a body and returns its id.
func (s *Space) Add(b Body) BodyID {
	s.next++
	b.active = true
	id := s.next
	s.bodies[id] = &b
	s.order = append(s.order, id)
	s.gridStale = true
	return id
}

// Remove deletes a body and forgets any contact it was part of, so a removed
// body cannot produce a phantom Exit on the next Step.
func (s *Space) Remove(id BodyID) {
	if _, ok := s.bodies[id]; !ok {
		return
	}
	delete(s.bodies, id)
	for i, other := range s.order {
		if other == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	for p := range s.overlaps {
		if p.a == id || p.b == id {
			delete(s.overlaps, p)
		}
	}
	s.gridStale = true
}

// Body returns the body, or nil when the id is not in this space.
func (s *Space) Body(id BodyID) *Body { return s.bodies[id] }

// Each visits every body in insertion order. Debug drawing and tooling use it;
// gameplay should prefer the contact list, which is already pair-resolved.
func (s *Space) Each(fn func(id BodyID, b *Body)) {
	for _, id := range s.order {
		fn(id, s.bodies[id])
	}
}

// Len returns the number of bodies.
func (s *Space) Len() int { return len(s.bodies) }

// Move displaces a body, sliding along anything solid instead of tunnelling. It
// returns the displacement actually applied.
//
// The axes are resolved separately, which is what makes a character slide along
// a wall rather than stop dead: X is resolved against the wall's side, then Y
// continues freely.
func (s *Space) Move(id BodyID, delta core.Vec2) core.Vec2 {
	b, ok := s.bodies[id]
	if !ok {
		return core.Vec2{}
	}
	if s.gridStale {
		s.rebuildGrid()
	}
	before := core.V(b.X, b.Y)
	// The vertical pass needs to know where the feet were before the move: that
	// is what separates "landing on the platform" from "jumping up through it".
	prevBottom := b.Bottom()

	if delta.X != 0 {
		b.X += delta.X
		s.resolveAxis(b, delta.X, true, prevBottom)
	}
	if delta.Y != 0 {
		b.Y += delta.Y
		s.resolveAxis(b, delta.Y, false, prevBottom)
	}
	return core.V(core.V(b.X, b.Y).X-before.X, core.V(b.X, b.Y).Y-before.Y)
}

// resolveAxis pushes b back out of every blocking body along one axis. It is a
// full scan over bodies whose layer b masks; at the demo's scale that is dozens,
// and the grid is used for contact reporting where the counts are larger.
// oneWayTolerance is how far above a one-way platform's surface the feet must
// have been before the move to count as landing on it. Half a pixel: enough to
// absorb rounding in the fixed step, small enough that a character that is
// already inside the platform cannot grab its top edge.
const oneWayTolerance = 0.5

func (s *Space) resolveAxis(b *Body, delta float64, horizontal bool, prevBottom float64) {
	if b.Sensor {
		return
	}
	// Only bodies the sweep could have touched matter. The query rect is grown
	// by the step's displacement, so a fast body still sees the wall it just
	// entered instead of the cell it left.
	sweep := b.Rect.Expand(math.Abs(delta))
	if !horizontal {
		// A slope can lift the feet onto a surface that is up to slopeMaxStep
		// below them, so the candidate query has to look that far ahead too.
		sweep = sweep.Expand(slopeMaxStep)
	}
	for _, other := range s.candidates(sweep) {
		o := s.bodies[other]
		if o == b || o == nil || o.Sensor || !b.Mask.Has(o.Layer) {
			continue
		}
		if o.angled() {
			// A slope is ground, not a wall: it is resolved only from above, at
			// the height of its surface under the character's centre. The centre
			// must be inside the slope's horizontal span, otherwise a character
			// standing in mid-air past the end of the ramp would be snapped onto
			// the edge height that the clamp reports there.
			if horizontal || delta < 0 {
				continue
			}
			cx := b.Center().X
			if cx < o.X || cx > o.Right() {
				continue
			}
			surf := o.SurfaceAt(cx)
			// Only surfaces within one step of the feet count. Farther away and
			// the body is either falling freely above the ramp or walking past
			// underneath it.
			if math.Abs(prevBottom-surf) > slopeMaxStep {
				continue
			}
			b.Y = surf - b.H
			continue
		}
		if o.OneWay {
			// Pass through from below, from the side, and while dropping.
			if delta < 0 || b.DropThrough > 0 || prevBottom > o.Y+oneWayTolerance {
				continue
			}
		}
		if !b.Rect.Intersects(o.Rect) {
			continue
		}
		if horizontal {
			if delta > 0 {
				b.X = o.X - b.W
			} else {
				b.X = o.Right()
			}
		} else {
			if delta > 0 {
				b.Y = o.Y - b.H
			} else {
				b.Y = o.Bottom()
			}
		}
	}
}

// Step integrates velocities, then reports every contact pair whose state
// changed. Call it from FixedUpdate with the fixed step, never with a variable
// delta: determinism is the point of the fixed step.
func (s *Space) Step(dt float64) []Contact {
	if s.gridStale {
		s.rebuildGrid()
	}
	for _, id := range s.order {
		b := s.bodies[id]
		// The drop-through window is wall-clock, so it must tick even for a body
		// standing still on the platform it is dropping through.
		if b.DropThrough > 0 {
			b.DropThrough -= dt
			if b.DropThrough < 0 {
				b.DropThrough = 0
			}
		}
		if b.Vel.X == 0 && b.Vel.Y == 0 {
			continue
		}
		s.Move(id, core.V(b.Vel.X*dt, b.Vel.Y*dt))
	}
	return s.contacts()
}

// contacts rebuilds the grid, finds overlaps and diffs them against last frame.
func (s *Space) contacts() []Contact {
	s.rebuildGrid()

	cur := s.current
	clear(cur)

	for _, id := range s.order {
		b := s.bodies[id]
		for _, key := range s.cellsInto(b.Rect) {
			for _, other := range s.cellOf[key] {
				if other <= id {
					continue
				}
				o := s.bodies[other]
				if !s.pairCollides(b, o) || !touching(b.Rect, o.Rect) {
					continue
				}
				// Adding to the map is the de-duplication: a pair that shares
				// several cells is only reported once.
				cur[pair{a: id, b: other}] = true
			}
		}
	}

	out := make([]Contact, 0, len(cur))
	for p := range cur {
		if s.overlaps[p] {
			out = append(out, Contact{Kind: Stay, A: p.a, B: p.b})
		} else {
			out = append(out, Contact{Kind: Enter, A: p.a, B: p.b})
		}
	}
	for p := range s.overlaps {
		if !cur[p] {
			out = append(out, Contact{Kind: Exit, A: p.a, B: p.b})
		}
	}

	// Swap the two maps instead of allocating a new one every frame.
	s.overlaps, s.current = cur, s.overlaps
	return sortContacts(out)
}

// contactEpsilon is how close two boxes must be to count as touching. Resolution
// stops a body exactly at the surface, so a strict overlap test would never
// report the wall the body is leaning on: contacts need a margin, and 0.05 of a
// pixel is invisible while being large enough to swallow float error.
const contactEpsilon = 0.05

// slopeMaxStep is how far a body may be lifted onto a slope in one move. One
// tile: enough to walk up a 45 degree ramp at normal speed (about 2px of rise
// per frame), small enough that a body standing under the ramp is not launched
// onto it.
const slopeMaxStep = 16.0

// touching reports whether two rects overlap, or sit within contactEpsilon.
func touching(a, b core.Rect) bool {
	return a.Expand(contactEpsilon).Intersects(b)
}

// pairCollides applies the mask rule in one direction: a body tests the layers
// it masks. Two bodies interact when either masks the other, which keeps the
// rule simple enough to reason about ("bullets mask enemies" is enough).
func (s *Space) pairCollides(a, b *Body) bool {
	return a.Mask.Has(b.Layer) || b.Mask.Has(a.Layer)
}

// candidates returns the distinct bodies whose cells overlap rect.
func (s *Space) candidates(rect core.Rect) []BodyID {
	// Duplicates are harmless here: resolving the same wall twice is idempotent,
	// so the extra map lookup per candidate is not worth it.
	out := s.candBuf[:0]
	for _, key := range s.cellsInto(rect) {
		out = append(out, s.cellOf[key]...)
	}
	s.candBuf = out
	return out
}

// rebuildGrid fills the uniform grid with the bodies that can be seen.
func (s *Space) rebuildGrid() {
	for key := range s.cellOf {
		delete(s.cellOf, key)
	}
	for _, id := range s.order {
		b := s.bodies[id]
		for _, key := range s.cellsFor(b.Rect) {
			s.cellOf[key] = append(s.cellOf[key], id)
		}
	}
	s.gridStale = false
}

// cellsInto is cellsFor with the space's scratch buffer, for callers on the hot
// path. The result is only valid until the next call.
func (s *Space) cellsInto(r core.Rect) []int64 {
	s.tmpCells = s.appendCells(s.tmpCells[:0], r)
	return s.tmpCells
}

// cellsFor returns the grid keys a rectangle covers.
func (s *Space) cellsFor(r core.Rect) []int64 {
	return s.appendCells(nil, r)
}

// appendCells appends the grid keys a rectangle covers to dst.
func (s *Space) appendCells(dst []int64, r core.Rect) []int64 {
	x0 := int64(math.Floor(r.X / s.cell))
	x1 := int64(math.Floor((r.Right() - 1e-9) / s.cell))
	y0 := int64(math.Floor(r.Y / s.cell))
	y1 := int64(math.Floor((r.Bottom() - 1e-9) / s.cell))

	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			dst = append(dst, packCell(x, y))
		}
	}
	return dst
}

// packCell packs a cell coordinate into one int64 key.
func packCell(x, y int64) int64 { return x<<32 ^ (y & 0xffffffff) }

// Overlap returns the ids of bodies intersecting rect whose layer is in mask.
// It is the query bullets use for "what did I hit" and gameplay uses for
// "what is under the cursor".
func (s *Space) Overlap(rect core.Rect, mask Mask) []BodyID {
	s.rebuildGrid()
	seen := s.seenBuf
	clear(seen)
	out := make([]BodyID, 0, 8)
	for _, key := range s.cellsInto(rect) {
		for _, id := range s.cellOf[key] {
			if seen[id] {
				continue
			}
			b := s.bodies[id]
			if !mask.Has(b.Layer) || !rect.Intersects(b.Rect) {
				continue
			}
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// sortContacts makes Step output deterministic, so tests and replays agree.
func sortContacts(in []Contact) []Contact {
	for i := 1; i < len(in); i++ {
		for j := i; j > 0; j-- {
			a, b := in[j-1], in[j]
			if a.A < b.A || (a.A == b.A && (a.B < b.B || (a.B == b.B && a.Kind <= b.Kind))) {
				break
			}
			in[j-1], in[j] = b, a
		}
	}
	return in
}
