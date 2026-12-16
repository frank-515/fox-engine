// Package scene orchestrates level changes: fade out, swap, fade in.
//
// Loading a scene is `assets.Loader`'s job, and it is fast enough that a game can
// do it in one frame. What a game cannot do in one frame is the *feel* of a
// change: cut to black, drop the old level's assets, load the new one, fade back.
// That orchestration is what this package owns, and it owns it as data, so a test
// can step it without a renderer.
//
// Layering: the loader arrives as a two-method interface, not as pkg/assets, so
// this package stays testable with a fake and readable in one screen.
package scene

// Loader is the part of the asset loader a level change needs. A packed build, a
// directory checkout and a fake all satisfy it.
type Loader interface {
	// LoadScene brings a scene's assets in; it must be idempotent.
	LoadScene(name string) error
	// ReleaseScene drops a reference; the loader frees at zero.
	ReleaseScene(name string) error
}

// Phase is where a transition is in its life.
type Phase uint8

const (
	// Idle means no change is in flight.
	Idle Phase = iota
	// FadingOut is the black-out before the swap.
	FadingOut
	// Swapping is the single frame where assets change hands.
	Swapping
	// FadingIn is the reveal after the swap.
	FadingIn
)

// String makes phases readable in logs and in a debug panel.
func (p Phase) String() string {
	switch p {
	case FadingOut:
		return "out"
	case Swapping:
		return "swap"
	case FadingIn:
		return "in"
	}
	return "idle"
}

// Transition is one level change, with the two fade durations a game wants to
// tune independently (a short fade in after a long fade out feels snappy).
type Transition struct {
	// OutTime and InTime are in seconds. Zero means "no fade on that side".
	OutTime, InTime float64

	phase   Phase
	t       float64
	current string
	err     error
	from    string
	to      string

	loader Loader
	// onSwap runs between the fades, after the assets changed. A game uses it to
	// rebuild its entities for the new level.
	onSwap func(name string)
	// onError collects a load failure instead of hiding it: a broken manifest
	// should be loud, not a black screen that never lifts.
	onError func(error)
}

// New returns a transition with the given fade times, in seconds.
func New(out, in float64) *Transition {
	return &Transition{OutTime: out, InTime: in}
}

// SetLoader attaches the asset loader the swap will use.
func (t *Transition) SetLoader(l Loader) { t.loader = l }

// OnSwap sets the callback run after the assets changed hands.
func (t *Transition) OnSwap(fn func(name string)) { t.onSwap = fn }

// OnError sets the callback for a failed load. Without one, the failure is
// recorded in LastError and the transition still completes, so the game is
// never stuck on a black screen.
func (t *Transition) OnError(fn func(error)) { t.onError = fn }

// LastError is the most recent load failure, or nil.
func (t *Transition) LastError() error { return t.err }
func (t *Transition) setErr(err error) {
	t.err = err
	if err != nil && t.onError != nil {
		t.onError(err)
	}
}

// Go starts a change from the current scene to name. Calling it mid-transition
// is allowed and replaces the destination: the outgoing scene is still released
// exactly once, and no fade restarts.
func (t *Transition) Go(name string) {
	if t.phase == Idle {
		t.from = t.current
		t.t = 0
	}
	t.to = name
	if t.phase == Idle {
		if t.OutTime <= 0 {
			t.swap()
			return
		}
		t.phase = FadingOut
	}
}

// Update advances the transition by dt seconds and reports whether a change is
// still in flight. It must be called once per frame, before drawing.
func (t *Transition) Update(dt float64) bool {
	switch t.phase {
	// A fixed step accumulates rounding error (12 frames of 1/60s land just
	// short of 0.2s), so completion is compared with a tolerance roughly one
	// frame's worth of float noise.
	case FadingOut:
		t.t += dt
		if t.t+timeEps >= t.OutTime {
			t.swap()
		}
	case FadingIn:
		t.t += dt
		if t.t+timeEps >= t.InTime {
			t.phase = Idle
			t.t = 0
		}
	}
	return t.phase != Idle
}

// swap is the one-frame hand-off: release the old scene, load the new one, tell
// the game, then start the fade in.
func (t *Transition) swap() {
	if t.loader != nil {
		if t.from != "" && t.from != t.to {
			t.setErr(t.loader.ReleaseScene(t.from))
		}
		if t.to != "" {
			t.setErr(t.loader.LoadScene(t.to))
		}
	}
	t.current = t.to
	t.from = t.to
	if t.onSwap != nil {
		t.onSwap(t.to)
	}
	t.t = 0
	if t.InTime <= 0 {
		t.phase = Idle
		return
	}
	t.phase = FadingIn
}

// Alpha is how black the screen should be, 0..1. It rises during the fade out,
// holds at 1 for the swap frame, and falls during the fade in.
func (t *Transition) Alpha() float64 {
	switch t.phase {
	case FadingOut:
		if t.OutTime <= 0 {
			return 1
		}
		a := t.t / t.OutTime
		return clamp01(a)
	case Swapping:
		return 1
	case FadingIn:
		if t.InTime <= 0 {
			return 0
		}
		a := 1 - t.t/t.InTime
		return clamp01(a)
	}
	return 0
}

// Phase reports the current phase.
func (t *Transition) Phase() Phase { return t.phase }

// Active reports whether a change is in flight.
func (t *Transition) Active() bool { return t.phase != Idle }

// Current is the scene that is loaded right now.
func (t *Transition) Current() string { return t.current }

// Target is where the transition is heading, or the current scene when idle.
func (t *Transition) Target() string {
	if t.to != "" {
		return t.to
	}
	return t.current
}

// SetCurrent declares a scene as already loaded, for the first level a game
// loads by hand before any transition exists.
func (t *Transition) SetCurrent(name string) {
	t.current, t.from, t.to = name, name, name
}

// timeEps absorbs floating-point accumulation in fixed-step fades.
const timeEps = 1e-9

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
