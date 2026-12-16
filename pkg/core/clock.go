// Package core holds the leaf-level primitives of Fox Engine: time, events and
// small data structures shared by every subsystem.
//
// Layering rule (enforced by internal/archtest): this package must never import
// another package of this module. Everything else may import it.
package core

// DefaultFixedStep is the fixed logical step: 60 ticks per second.
const DefaultFixedStep = 1.0 / 60.0

// maxFrameTime caps a single real frame delta at 250ms. Without it, a long
// stall (window drag, GC pause, debugger breakpoint) would be turned into a
// burst of fixed steps and could spiral.
const maxFrameTime = 0.25

// defaultMaxSteps limits how many fixed steps one frame may run.
const defaultMaxSteps = 8

// Clock converts real frame deltas into fixed logical steps and exposes the
// interpolation alpha renderers use to smooth motion between steps.
//
// Typical use, once per frame:
//
//	clock.Tick(realDelta)
//	for clock.NextStep() {
//		fixedUpdate(clock.FixedStep)
//	}
//	variableUpdate(clock.DeltaTime)
//	clock.EndFrame()
type Clock struct {
	// FixedStep is the length of one logical step in seconds.
	FixedStep float64
	// TimeScale multiplies real time: 1 normal, 0.5 slow motion, 0 frozen.
	TimeScale float64
	// RawDeltaTime is the last real (unscaled) frame delta in seconds.
	RawDeltaTime float64
	// DeltaTime is RawDeltaTime multiplied by TimeScale.
	DeltaTime float64
	// Alpha is the progress inside the current step, in [0,1). Renderers lerp
	// between the previous and the current state with it.
	Alpha float64
	// Elapsed is simulated time in seconds; it respects TimeScale.
	Elapsed float64
	// Steps is how many fixed steps ran during the last Tick cycle.
	Steps int
	// TotalSteps counts fixed steps since the clock was created.
	TotalSteps int64
	// MaxSteps is the upper bound of fixed steps per Tick cycle.
	MaxSteps int

	accumulator float64
}

// NewClock returns a clock with a 60Hz fixed step and no time scaling.
func NewClock(fixedStep float64) *Clock {
	if fixedStep <= 0 || fixedStep > 1 {
		fixedStep = DefaultFixedStep
	}
	return &Clock{
		FixedStep: fixedStep,
		TimeScale: 1,
		MaxSteps:  defaultMaxSteps,
	}
}

// Tick feeds a real frame delta into the accumulator. Call it once per frame,
// before the NextStep loop.
func (c *Clock) Tick(rawDelta float64) {
	if rawDelta < 0 {
		rawDelta = 0
	}
	if rawDelta > maxFrameTime {
		rawDelta = maxFrameTime
	}
	if c.TimeScale < 0 {
		c.TimeScale = 0
	}
	if c.MaxSteps <= 0 {
		c.MaxSteps = defaultMaxSteps
	}

	c.RawDeltaTime = rawDelta
	c.DeltaTime = rawDelta * c.TimeScale
	c.Elapsed += c.DeltaTime
	c.accumulator += c.DeltaTime
	c.Steps = 0

	// Drop surplus time instead of running an unbounded burst of steps.
	if limit := c.FixedStep * float64(c.MaxSteps); c.accumulator > limit {
		c.accumulator = limit
	}
}

// stepEpsilon absorbs the rounding error of repeated subtraction. FixedStep is
// 1/60, which is not exact in binary: a clock fed exactly one fixed step per frame
// falls a few picoseconds behind on every tick, and after a few hundred frames the
// deficit crosses a step boundary. A deterministic run then reports 59 steps for
// 70 frames, and a headless frame stops matching the frame the player saw.
const stepEpsilon = 1e-9

// NextStep reports whether another fixed step fits in the accumulator, and
// consumes it. Use it as the condition of a for loop.
func (c *Clock) NextStep() bool {
	if c.accumulator+stepEpsilon < c.FixedStep {
		return false
	}
	c.accumulator -= c.FixedStep
	if c.accumulator < 0 {
		// The epsilon let a step through; do not carry a negative remainder into
		// Alpha.
		c.accumulator = 0
	}
	c.Steps++
	c.TotalSteps++
	return true
}

// TickFrozen advances simulated time while the world is held still.
//
// A frozen engine is a photograph: no fixed step runs, no update runs, and the
// state does not change. Elapsed still has to move, because a screenshot that
// waits for the clock to settle ("FPS is meaningless in the first frames") would
// otherwise never be taken. It must move independently of TimeScale: a game that
// holds its clock at 0 for a hitstop keeps TimeScale at 0 for as long as the
// hitstop lasts, and since nothing updates while frozen it would never be lifted.
// Tying the shutter to a game-owned multiplier is how a capture hangs forever on
// a frame that happened to be a freeze frame.
func (c *Clock) TickFrozen(rawDelta float64) {
	if rawDelta < 0 {
		rawDelta = 0
	}
	if rawDelta > maxFrameTime {
		rawDelta = maxFrameTime
	}
	c.RawDeltaTime = rawDelta
	c.DeltaTime = rawDelta
	c.Elapsed += rawDelta
	c.Steps = 0
}

// EndFrame finalises the interpolation alpha. Call it after the step loop and
// before rendering.
func (c *Clock) EndFrame() {
	c.Alpha = 0
	if c.FixedStep > 0 {
		c.Alpha = c.accumulator / c.FixedStep
	}
	if c.Alpha < 0 {
		c.Alpha = 0
	}
	if c.Alpha >= 1 {
		c.Alpha = 0.999999
	}
}

// Pause freezes simulated time. Rendering and UI keep running.
func (c *Clock) Pause() { c.TimeScale = 0 }

// Resume restores normal speed.
func (c *Clock) Resume() { c.TimeScale = 1 }

// SetTimeScale sets the time scale, clamped to >= 0.
func (c *Clock) SetTimeScale(scale float64) {
	if scale < 0 {
		scale = 0
	}
	c.TimeScale = scale
}

// IsPaused reports whether simulated time is frozen.
func (c *Clock) IsPaused() bool { return c.TimeScale == 0 }
