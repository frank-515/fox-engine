package engine

import "github.com/frank-515/fox-engine/pkg/core"

// Config describes how the engine window and main loop behave.
//
// Width and Height are the logical resolution: every module draws into a
// canvas of exactly that size, and the engine scales it up to the window with
// an integer factor (see Screen). That is what keeps pixel art square.
type Config struct {
	// Title is the window title.
	Title string
	// Width and Height are the logical (pixel-art) resolution, e.g. 480x270.
	Width, Height int
	// WindowScale is the initial window size multiplier. Default 3.
	WindowScale int
	// TPS is the Ebiten update rate. Default 60.
	TPS int
	// FixedStep is the fixed logical step in seconds. Default 1/60.
	FixedStep float64
	// DisableResize locks the window to its initial size. Resizing is allowed
	// by default; the negative flag exists because the zero value of a positive
	// one would silently mean "off".
	DisableResize bool
	// DisableVsync turns off vertical sync. On by default: without it the loop
	// runs thousands of frames per second and burns a core for nothing.
	DisableVsync bool
	// Deterministic feeds the clock a constant frame delta instead of the real
	// one. Every frame then advances the world by exactly one fixed step, so a
	// given frame number always shows the same picture — which is what makes
	// screenshots comparable and a captured run reproducible. It is for captures,
	// replays and tests; a game you play should leave it off.
	Deterministic bool
	// CrashOnPanic re-raises a panic from Update or Draw instead of turning it
	// into a sticky error. Off by default: a shipped game should show "the game
	// hit a bug" and shut down cleanly rather than drop a stack dump on a player
	// mid-frame. Tests and fuzzing turn it on to get the real panic.
	CrashOnPanic bool
	// NoQuitKey leaves the Escape key to the game. The engine quits on Escape by
	// default, which is the wrong default for a game with a pause menu.
	NoQuitKey bool
}

// withDefaults fills in every zero value with a sane one.
func (c Config) withDefaults() Config {
	if c.Title == "" {
		c.Title = "Fox Engine"
	}
	if c.Width <= 0 {
		c.Width = 480
	}
	if c.Height <= 0 {
		c.Height = 270
	}
	if c.WindowScale <= 0 {
		c.WindowScale = 3
	}
	if c.TPS <= 0 {
		c.TPS = 60
	}
	if c.FixedStep <= 0 {
		c.FixedStep = core.DefaultFixedStep
	}
	return c
}
