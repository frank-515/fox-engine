package script

// A timeline is the "level script" part of level scripting: an ordered list of
// steps, each with a delay, run once when something starts it.
//
// It exists because a cutscene is not a trigger. "Open the gate" is a condition;
// "pause half a second, shake the screen, say two lines, then open the gate" is a
// sequence with timing, and bolting that onto a trigger's action list would make
// every action need a delay field and every trigger need a clock. Two shapes,
// two types.
//
// Pure logic: Update takes dt, so a test can run a five-second cutscene in a
// microsecond and assert the exact order of actions.

import "fmt"

// Step is one entry: wait After seconds, then run Then.
type Step struct {
	After float64  `json:"after,omitempty"`
	Then  []Action `json:"then"`
}

// Timeline runs steps in order, once.
type Timeline struct {
	steps []Step
	i     int
	t     float64
	done  bool
}

// NewTimeline validates and copies the steps.
func NewTimeline(steps []Step) (*Timeline, error) {
	var errs []error
	for i, s := range steps {
		if s.After < 0 {
			errs = append(errs, fmt.Errorf("script: timeline step %d has negative delay", i))
		}
		for j, a := range s.Then {
			if err := a.Validate(fmt.Sprintf("step[%d].then[%d]", i, j)); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if err := JoinErrors(errs); err != nil {
		return nil, err
	}
	return &Timeline{steps: append([]Step(nil), steps...)}, nil
}

// Update advances the clock and runs every step whose delay has elapsed.
//
// Steps with the same delay run in declaration order inside one call, so
// "shake and say at t=0.5" cannot reorder itself between two runs.
func (t *Timeline) Update(dt float64, env *Env, h Handler) error {
	if t.done {
		return nil
	}
	t.t += dt
	for t.i < len(t.steps) {
		s := t.steps[t.i]
		if t.t+1e-9 < s.After {
			break
		}
		t.i++
		if err := ApplyAll(env, s.Then, h); err != nil {
			return fmt.Errorf("script: timeline step %d: %w", t.i-1, err)
		}
	}
	if t.i >= len(t.steps) {
		t.done = true
	}
	return nil
}

// Done reports that every step has run.
func (t *Timeline) Done() bool { return t.done }

// Len is the number of steps.
func (t *Timeline) Len() int { return len(t.steps) }

// Index is the next step to run, which is what a debug line prints.
func (t *Timeline) Index() int { return t.i }

// Reset rewinds to the start, for a replay or a level restart.
func (t *Timeline) Reset() { t.i, t.t, t.done = 0, 0, false }
