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
