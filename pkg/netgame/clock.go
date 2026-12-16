package netgame

import "math"

// TickRate is the simulation rate: 60 commands per second, which is also the
// render rate the rest of the engine assumes. Lockstep at a rate different from
// the display is possible, but then every animation needs a time base of its
// own; this package keeps the two equal and says so.
const TickRate = 60

// Step is one tick in seconds.
const Step = 1.0 / TickRate

// MaxCatchUp caps how many ticks one frame may run. A hitch of 300 ms would
// otherwise ask for 18 ticks at once, which makes the hitch longer; the cap
// turns a stall into a visible slow-down instead of a spiral.
const MaxCatchUp = 5

// Clock accumulates real time and hands out whole ticks.
//
// The game loop calls Advance with its frame delta and runs the returned number
// of ticks; Alpha says how far between two ticks the display is, which is what
// interpolation needs to draw smooth motion on a 144 Hz screen from a 60 Hz
// simulation.
//
// A Clock is not a goroutine and owns no timer: the caller decides the pace, so a
// test can run a second of simulation in microseconds and get the same ticks.
type Clock struct {
	acc   float64 // seconds not yet turned into ticks
	alpha float64 // 0..1 into the next tick
}

// Advance turns dt seconds into whole ticks, returning how many to run.
//
// dt is clamped: negative deltas (a clock that stepped backwards) count as zero,
// and anything over one second is treated as one second so a breakpoint in a
// debugger does not fast-forward a match.
func (c *Clock) Advance(dt float64) int {
	if dt < 0 || math.IsNaN(dt) {
		dt = 0
	}
	if dt > 1 {
		dt = 1
	}
	c.acc += dt
	n := 0
	for c.acc >= Step && n < MaxCatchUp {
		c.acc -= Step
		n++
	}
	// Whatever is left when the cap bites is dropped, not carried: carrying it
	// would ask for even more ticks next frame, which is the spiral the cap
	// exists to stop.
	if c.acc >= Step {
		c.acc = math.Mod(c.acc, Step)
	}
	c.alpha = c.acc / Step
	return n
}

// Alpha is how far the display is between the last tick and the next, in [0,1).
func (c *Clock) Alpha() float64 { return c.alpha }

// Reset drops the accumulator, for a level change or a pause.
func (c *Clock) Reset() {
	c.acc = 0
	c.alpha = 0
}
