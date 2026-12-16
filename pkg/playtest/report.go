// Package playtest is the contract between a game that can drive itself and the
// tooling that judges the run.
//
// A capture proves what one frame looks like. It says nothing about whether the
// game still *works*: a sprite could be drawn at the right place while input does
// nothing, bullets never spawn, or the player teleports into a wall. So the demo
// can be told to play itself for a while (FOX_PLAYTEST), write down what happened,
// and hand that report to this package, which knows what "still works" means for
// this game and refuses the run if the numbers look wrong.
//
// The report is deliberately flat JSON with stable field names: it is read by a
// human after a failure, and by internal/playtest on every run.
package playtest

// Report is what one self-playing run measured.
type Report struct {
	// Frames is how many Update ticks the run took. Zero means it never ran.
	Frames int `json:"frames"`
	// Duration is the run length in seconds of game time.
	Duration float64 `json:"duration"`
	// FramesPerSecond is the observed rate, so a run that only "worked" because
	// it ran at 2 fps is visible.
	FramesPerSecond float64 `json:"fps"`

	// Distance the player covered, in world units.
	Distance float64 `json:"distance"`
	// Jumps and Dashes count the respective actions actually executed.
	Jumps  int `json:"jumps"`
	Dashes int `json:"dashes"`
	// Shots fired, and Bullets is how many were still alive at the end.
	Shots   int `json:"shots"`
	Bullets int `json:"bullets"`

	// Damage dealt and taken, totals over the run.
	DamageDealt float64 `json:"damage_dealt"`
	DamageTaken float64 `json:"damage_taken"`
	// Broken is the number of destructible props removed by damage.
	Broken int `json:"broken"`
	// Deaths is how many times the player's health reached zero.
	Deaths int `json:"deaths"`

	// Peak entity count, so "it stayed playable at 400 entities" is a number.
	PeakEntities int `json:"peak_entities"`
	// PeakContacts is the largest number of contact pairs in one physics step.
	PeakContacts int `json:"peak_contacts"`
	// WorstStepMs is the slowest fixed step, in milliseconds.
	WorstStepMs float64 `json:"worst_step_ms"`

	// NonFinite counts positions or velocities that became NaN or infinite.
	// It must stay zero: one NaN silently kills culling and physics.
	NonFinite int `json:"non_finite"`
	// OutOfWorld counts bodies that left the level rectangle. The demo's walls
	// should make this impossible, so a non-zero value is a real bug.
	OutOfWorld int `json:"out_of_world"`
	// Stuck is how many consecutive frames at the end the player did not move
	// while input was pushing, which is how "walked into a corner and froze"
	// shows up as data instead of as a player complaint.
	Stuck int `json:"stuck"`

	// Scene and Build identify what was played.
	Scene string `json:"scene"`
	Build string `json:"build"`
}

// Minimums is what a run has to reach to be worth trusting. A caller sets the
// ones it cares about; zero means "do not check this".
type Minimums struct {
	Frames       int
	Distance     float64
	Shots        int
	Broken       int
	DamageDealt  float64
	PeakEntities int
	FramesPerSec float64
}

// Violation is one failed expectation, phrased so it can be printed as-is.
type Violation struct {
	Field string `json:"field"`
	Want  string `json:"want"`
	Got   string `json:"got"`
}

// String renders a violation for a log line.
func (v Violation) String() string {
	return v.Field + ": want " + v.Want + ", got " + v.Got
}

// Check returns every expectation the report fails. An empty slice means the run
// is acceptable. The always-on checks come first: a run with a NaN anywhere is a
// failure no matter how good the other numbers look.
func Check(r Report, min Minimums) []Violation {
	var out []Violation

	if r.Frames <= 0 {
		out = append(out, Violation{"frames", "> 0", "0"})
	}
	if r.NonFinite != 0 {
		out = append(out, Violation{"non_finite", "0", itoa(r.NonFinite)})
	}
	if r.OutOfWorld != 0 {
		out = append(out, Violation{"out_of_world", "0", itoa(r.OutOfWorld)})
	}
	if r.Stuck > 0 {
		out = append(out, Violation{"stuck", "0", itoa(r.Stuck)})
	}

	if min.Frames > 0 && r.Frames < min.Frames {
		out = append(out, Violation{"frames", atLeast(min.Frames), itoa(r.Frames)})
	}
	if min.Distance > 0 && r.Distance < min.Distance {
		out = append(out, Violation{"distance", atLeastF(min.Distance), ftoa(r.Distance)})
	}
	if min.Shots > 0 && r.Shots < min.Shots {
		out = append(out, Violation{"shots", atLeast(min.Shots), itoa(r.Shots)})
	}
	if min.Broken > 0 && r.Broken < min.Broken {
		out = append(out, Violation{"broken", atLeast(min.Broken), itoa(r.Broken)})
	}
	if min.DamageDealt > 0 && r.DamageDealt < min.DamageDealt {
		out = append(out, Violation{"damage_dealt", atLeastF(min.DamageDealt), ftoa(r.DamageDealt)})
	}
	if min.PeakEntities > 0 && r.PeakEntities < min.PeakEntities {
		out = append(out, Violation{"peak_entities", atLeast(min.PeakEntities), itoa(r.PeakEntities)})
	}
	if min.FramesPerSec > 0 && r.FramesPerSecond < min.FramesPerSec {
		out = append(out, Violation{"fps", atLeastF(min.FramesPerSec), ftoa(r.FramesPerSecond)})
	}
	return out
}
