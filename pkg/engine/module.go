package engine

import (
	"github.com/hajimehoshi/ebiten/v2"
)

// Module is the contract every engine subsystem implements.
//
// A module only needs to declare its identity and ordering. The engine then
// checks which optional interfaces it implements and hooks it into the
// matching phases:
//
//	Init          once, lazily, on the first frame
//	FixedUpdate   0..n times per frame at a fixed step (physics, deterministic logic)
//	Update        exactly once per frame with variable delta time (AI, animation, UI)
//	Draw          exactly once per frame, into the logical canvas
//	Close         once, when the engine stops, in reverse Init order
//
// Keeping the phases separate is what makes "300 entities + 1000 bullets at
// 60fps" achievable later: physics runs on a stable clock while rendering can
// interpolate freely.
type Module interface {
	// Name identifies the module in logs and error messages.
	Name() string
	// Priority orders the module inside each phase, lower runs first.
	Priority() int
}

// Initializer is run once before the first update.
type Initializer interface {
	Init(*Ctx) error
}

// Updater runs once per frame with variable delta time.
type Updater interface {
	Update(*Ctx)
}

// FixedUpdater runs zero or more times per frame with a fixed step.
type FixedUpdater interface {
	FixedUpdate(*Ctx, float64)
}

// Drawer renders into the logical canvas.
type Drawer interface {
	Draw(*Ctx, *ebiten.Image)
}

// Closer releases what Init acquired: open files, watchers, goroutines, audio
// voices. It is optional, and run once in reverse Init order — the engine calls
// it on the way out of Run, and a harness calls it through Engine.Close.
//
// A module that never initialised is never closed: it has nothing to release.
type Closer interface {
	Close() error
}
