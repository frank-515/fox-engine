package core

import "testing"

func runFrame(c *Clock, delta float64) int {
	c.Tick(delta)
	n := 0
	for c.NextStep() {
		n++
	}
	c.EndFrame()
	return n
}

func TestClockRunsStepsMatchingRealTime(t *testing.T) {
	c := NewClock(DefaultFixedStep)

	// 60 frames of 1/60s must produce roughly 60 steps.
	total := 0
	for i := 0; i < 60; i++ {
		total += runFrame(c, 1.0/60.0)
	}
	if total < 58 || total > 62 {
		t.Fatalf("expected about 60 steps, got %d", total)
	}
}

func TestClockAccumulatesAcrossSmallDeltas(t *testing.T) {
	c := NewClock(DefaultFixedStep)

	// Three frames at a third of a step produce one step on the third frame.
	if n := runFrame(c, DefaultFixedStep/3); n != 0 {
		t.Fatalf("frame 1: expected 0 steps, got %d", n)
	}
	if n := runFrame(c, DefaultFixedStep/3); n != 0 {
		t.Fatalf("frame 2: expected 0 steps, got %d", n)
	}
	if n := runFrame(c, DefaultFixedStep/3); n != 1 {
		t.Fatalf("frame 3: expected 1 step, got %d", n)
	}
}

func TestClockAlphaTracksProgressInsideStep(t *testing.T) {
	c := NewClock(DefaultFixedStep)
	runFrame(c, DefaultFixedStep*0.5)

	if c.Alpha < 0.49 || c.Alpha > 0.51 {
		t.Fatalf("expected alpha about 0.5, got %f", c.Alpha)
	}
}

func TestClockClampsHugeDelta(t *testing.T) {
	c := NewClock(DefaultFixedStep)
	n := runFrame(c, 10.0) // a 10 second stall

	if n > c.MaxSteps {
		t.Fatalf("expected at most %d steps, got %d", c.MaxSteps, n)
	}
	if n == 0 {
		t.Fatal("expected the clamped delta to still produce steps")
	}
}

func TestClockTimeScaleFreezesSimulation(t *testing.T) {
	c := NewClock(DefaultFixedStep)
	c.Pause()

	if !c.IsPaused() {
		t.Fatal("expected clock to be paused")
	}
	if n := runFrame(c, 1.0/60.0); n != 0 {
		t.Fatalf("paused clock must not step, got %d", n)
	}

	c.SetTimeScale(0.5)
	c.Tick(1.0 / 30.0)
	if c.DeltaTime < 1.0/60.0-1e-9 || c.DeltaTime > 1.0/60.0+1e-9 {
		t.Fatalf("expected half-speed delta, got %f", c.DeltaTime)
	}
}

func TestClockNegativeInputIsIgnored(t *testing.T) {
	c := NewClock(DefaultFixedStep)
	runFrame(c, -1)
	if c.DeltaTime != 0 || c.Elapsed != 0 {
		t.Fatalf("negative delta must be ignored, got dt=%f elapsed=%f", c.DeltaTime, c.Elapsed)
	}
}

// A deterministic clock must be exact over a long run: one fixed step in, one
// fixed step out, however many frames later. Without the epsilon in NextStep the
// binary rounding of 1/60 makes a 70-frame run report 59 steps.
func TestNextStepIsExactOverManyTicks(t *testing.T) {
	c := NewClock(DefaultFixedStep)
	for i := 0; i < 5000; i++ {
		c.Tick(c.FixedStep)
		steps := 0
		for c.NextStep() {
			steps++
		}
		if steps != 1 {
			t.Fatalf("frame %d: expected exactly 1 fixed step, got %d", i+1, steps)
		}
		c.EndFrame()
	}
	if c.TotalSteps != 5000 {
		t.Fatalf("expected 5000 total steps, got %d", c.TotalSteps)
	}
	if c.Alpha < 0 || c.Alpha >= 1 {
		t.Fatalf("alpha must stay in [0,1), got %v", c.Alpha)
	}
}

// The cap still holds: a long stall must not turn into an unbounded burst.
func TestNextStepRespectsMaxSteps(t *testing.T) {
	c := NewClock(DefaultFixedStep)
	c.MaxSteps = 4
	c.Tick(10) // a ten-second stall
	steps := 0
	for c.NextStep() {
		steps++
	}
	if steps > 4 {
		t.Fatalf("MaxSteps 4 must cap the burst, got %d", steps)
	}
}

// A frozen engine must be able to reach a settled clock even while the game holds
// TimeScale at zero (a hitstop, a pause menu). TickFrozen is that clock: it moves
// simulated time and nothing else.
func TestTickFrozenIgnoresTimeScale(t *testing.T) {
	c := NewClock(DefaultFixedStep)
	c.Pause()
	c.TickFrozen(0.2)
	if c.Elapsed != 0.2 {
		t.Fatalf("elapsed = %v, want 0.2 even at TimeScale 0", c.Elapsed)
	}
	if c.Steps != 0 || c.TotalSteps != 0 {
		t.Fatalf("a frozen tick must not run steps: %d/%d", c.Steps, c.TotalSteps)
	}
	// The clock is still paused for normal ticks: freezing time is the game's, not
	// the capture's, decision.
	c.Tick(0.2)
	if c.Elapsed != 0.2 {
		t.Fatalf("elapsed = %v after a paused Tick, want it unchanged", c.Elapsed)
	}
}
