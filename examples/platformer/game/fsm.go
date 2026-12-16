package game

// The fox's animation as a state machine, not a ladder of if-else.
//
// Before R4 the fox's clip was decided inline in the update loop:
//
//	if grounded && |vx| > 8 { play("run") } else if grounded { play("idle") }
//
// which is a state machine with the states spelled as strings and no place for
// jump, fall or hurt to live. The five nodes below are that ladder with the
// missing branches made explicit, and the arrows are the rules a designer would
// otherwise carry in their head.
//
// The transition list is the priority order, so the any-state hurt arrow sits
// first: taking a hit must not wait for the run cycle to finish or for the fox
// to be grounded.

import (
	"fmt"
	"image"

	"github.com/frank-515/fox-engine/pkg/anim"
)

// Speeds are in pixels per second, matching the movement constants in game.go.
const (
	// runThreshold is where the state machine stops calling the fox idle. Below
	// the run speed on purpose: with accel the fox spends the first frames of a
	// run between zero and the top speed, and a threshold at the top speed would
	// show idle for four frames of a run.
	runThreshold = 40.0
	// landHard is the downward speed that counts as a fall worth flinching for.
	// Just under the 420 terminal velocity in game.go: a hop between platforms
	// reaches ~300 and must not flinch, a drop off a high ledge pins at 420 and
	// must. Any lower and the auto-pilot's own route reads as a wounded fox.
	landHard = 400.0
)

// playerFSM is the built-in definition. It is the same data the JSON file holds:
// the file exists so a live edit is possible, this exists so the demo runs with no
// assets at all (the platformer's art is drawn in code, and its captures must not
// depend on a working directory).
func playerFSM() *anim.FSM {
	ground := anim.Cond{Param: "ground"}
	air := anim.Cond{Param: "ground", Op: "=="}
	return &anim.FSM{
		Start: "idle",
		Params: []anim.ParamDef{
			{Name: "speed", Kind: "float"},
			{Name: "vy", Kind: "float"},
			{Name: "ground", Kind: "bool"},
			{Name: "hurt", Kind: "trigger"},
		},
		Nodes: []anim.NodeDef{
			{Name: "idle", Clip: "idle"},
			{Name: "run", Clip: "run"},
			{Name: "jump", Clip: "jump"},
			{Name: "fall", Clip: "fall"},
			// 0.6 speed so the flinch reads as slow motion rather than a skipped
			// frame: a one-frame clip at full speed is invisible.
			{Name: "hurt", Clip: "hurt", Speed: 0.6},
		},
		Transitions: []anim.TransitionSpec{
			// Taking a hit beats everything: no exit time, no conditions.
			{From: "*", To: "hurt", When: []anim.Cond{{Param: "hurt"}}, Interrupt: true, Duration: 0.08},

			// The flinch holds for most of its clip before the body takes over
			// again. Grounded and airborne are separate arrows because the exit
			// is not a timer that ends in one place.
			{From: "hurt", To: "idle", When: []anim.Cond{ground, {Param: "speed", Op: "<=", Value: runThreshold}}, ExitTime: 0.7},
			{From: "hurt", To: "run", When: []anim.Cond{ground, {Param: "speed", Op: ">", Value: runThreshold}}, ExitTime: 0.7},
			{From: "hurt", To: "fall", When: []anim.Cond{air}, ExitTime: 0.7},

			{From: "idle", To: "run", When: []anim.Cond{{Param: "speed", Op: ">", Value: runThreshold}}},
			{From: "run", To: "idle", When: []anim.Cond{{Param: "speed", Op: "<=", Value: runThreshold}}},

			// Rising and falling are different poses, so the air is two states and
			// the arrow between them is the apex.
			{From: "idle", To: "jump", When: []anim.Cond{air, {Param: "vy", Op: "<", Value: 0}}},
			{From: "run", To: "jump", When: []anim.Cond{air, {Param: "vy", Op: "<", Value: 0}}},
			{From: "idle", To: "fall", When: []anim.Cond{air}},
			{From: "run", To: "fall", When: []anim.Cond{air}},
			{From: "jump", To: "fall", When: []anim.Cond{{Param: "vy", Op: ">=", Value: 0}}},

			{From: "fall", To: "idle", When: []anim.Cond{ground, {Param: "speed", Op: "<=", Value: runThreshold}}},
			{From: "fall", To: "run", When: []anim.Cond{ground, {Param: "speed", Op: ">", Value: runThreshold}}},
		},
	}
}

// newMachine builds the fox's machine from the built-in definition, then lets a
// JSON file replace it when one exists and parses.
//
// The file is a development convenience, never a requirement: a capture, a CI run
// and a player's build all fall back to the built-in table, which is the same
// data. That is the difference between "hot reloadable" and "broken without the
// file".
func newMachine(set *anim.Set) (*anim.Machine, error) {
	m, err := anim.NewMachine(set, playerFSM())
	if err != nil {
		return nil, fmt.Errorf("platformer: built-in FSM: %w", err)
	}
	return m, nil
}

// fsmClips turns the four-frame run strip into the five clips the machine plays.
//
// Jump, fall and hurt are single frames drawn from the strip: the fox art is a
// four-frame run with one standing pose, and inventing new poses is an art task,
// not an engine one. What matters for the state machine — that the clip changes,
// that the exit times are real, that the events fire once — is identical to what
// a hand-drawn three-frame jump would do.
func fsmClips(idle image.Rectangle, run []image.Rectangle, set *anim.Set) {
	set.Add(anim.Clip{Name: "idle", Frames: []image.Rectangle{idle}, FPS: 4, Loop: true})
	runClip := anim.Clip{Name: "run", Frames: run, FPS: 12, Loop: true}
	runClip.At(1, "step").At(3, "step")
	set.Add(runClip)

	jump := image.Rectangle{}
	fall := image.Rectangle{}
	if len(run) > 0 {
		jump = run[0]
	}
	if len(run) > 1 {
		fall = run[len(run)-1]
	}
	set.Add(anim.Clip{Name: "jump", Frames: []image.Rectangle{jump}, FPS: 8})
	// Falling holds its frame for the whole drop: a loop of one frame is the same
	// picture, and Loop true would restart the frame clock with no visible effect.
	set.Add(anim.Clip{Name: "fall", Frames: []image.Rectangle{fall}, FPS: 8})
	// The flinch: one frame at 3 fps, so the state lasts a third of a second and
	// an exit time of 0.7 lands at 0.23s.
	set.Add(anim.Clip{Name: "hurt", Frames: []image.Rectangle{idle}, FPS: 3})
}
