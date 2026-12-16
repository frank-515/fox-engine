// Package attr holds small numeric attribute sets (hit points, speed, damage)
// with change notifications.
//
// The point of a separate package is the event: gameplay code should not walk
// the world every frame to notice that something died. A set reports "hp went
// from 1 to 0" the moment it happens, and whoever cares subscribes.
//
// Layering rule (enforced by internal/archtest): this package may import
// pkg/core and nothing else from the module.
package attr

import "sort"

// Name identifies one attribute inside a set. A string, not an enum, so a game
// can add "armor" without touching the engine.
type Name string

// Change describes one value transition. It is delivered after the value has
// been written, so a subscriber that reads Get sees the new number.
type Change struct {
	Name Name
	Old  float64
	New  float64
}

// Set is a named bag of float64 values with subscribers.
//
// The zero value is not usable; call New. Subscribers run synchronously inside
// Set/Add, in subscription order. A subscriber that cancels itself while being
// called is safe, because the list is copied before the walk.
type Set struct {
	values map[Name]float64
	subs   []*subscription
}

type subscription struct {
	fn        func(Change)
	cancelled bool
}

// New returns a set seeded with the given values. The map is copied.
func New(initial map[Name]float64) *Set {
	s := &Set{values: make(map[Name]float64, len(initial))}
	for k, v := range initial {
		s.values[k] = v
	}
	return s
}

// Get returns the value, or 0 for an attribute that was never set. A missing
// attribute reading as zero is deliberate: "no armor" and "armor 0" are the same
// thing in practice, and it keeps gameplay code free of ok-checks.
func (s *Set) Get(n Name) float64 { return s.values[n] }

// Has reports whether the attribute exists, for the cases where "unset" and
// "zero" must differ (a HUD that hides an absent stat).
func (s *Set) Has(n Name) bool {
	_, ok := s.values[n]
	return ok
}

// Set writes a value and notifies subscribers if it actually changed. Returns
// true when the value moved.
func (s *Set) Set(n Name, v float64) bool {
	old, ok := s.values[n]
	if ok && old == v {
		return false
	}
	s.values[n] = v
	s.emit(Change{Name: n, Old: old, New: v})
	return true
}

// Add is Set(current+delta). It returns the new value and whether it changed.
func (s *Set) Add(n Name, delta float64) (float64, bool) {
	v := s.values[n] + delta
	return v, s.Set(n, v)
}

// Clamp keeps a value inside [lo, hi], writing only when it has to.
func (s *Set) Clamp(n Name, lo, hi float64) {
	v := s.values[n]
	if v < lo {
		s.Set(n, lo)
	} else if v > hi {
		s.Set(n, hi)
	}
}

// Subscribe registers a callback and returns a cancel function. Cancel is
// idempotent and safe to call from inside the callback.
func (s *Set) Subscribe(fn func(Change)) func() {
	if fn == nil {
		return func() {}
	}
	sub := &subscription{fn: fn}
	s.subs = append(s.subs, sub)
	return func() {
		if sub.cancelled {
			return
		}
		sub.cancelled = true
		for i, cand := range s.subs {
			if cand == sub {
				s.subs = append(s.subs[:i], s.subs[i+1:]...)
				return
			}
		}
	}
}

// emit copies the subscriber list first: a callback may subscribe or cancel.
func (s *Set) emit(c Change) {
	subs := make([]*subscription, len(s.subs))
	copy(subs, s.subs)
	for _, sub := range subs {
		if sub.cancelled {
			continue
		}
		sub.fn(c)
	}
}

// Names returns the attribute names in sorted order, so a HUD or a scene dump is
// stable across runs.
func (s *Set) Names() []Name {
	out := make([]Name, 0, len(s.values))
	for n := range s.values {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Snapshot copies the values. Used by scene dumps and tests.
func (s *Set) Snapshot() map[Name]float64 {
	out := make(map[Name]float64, len(s.values))
	for k, v := range s.values {
		out[k] = v
	}
	return out
}

// Clone returns an independent copy: same values, no shared subscribers.
func (s *Set) Clone() *Set {
	return New(s.values)
}
