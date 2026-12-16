package engine

import "github.com/frank-515/fox-engine/pkg/core"

// Ctx is the per-frame context handed to every module callback.
//
// It deliberately exposes services as concrete fields instead of a stringly
// typed service locator: a typo becomes a compile error, not a nil panic at
// runtime. As later phases land (ECS world, assets, input, physics, audio,
// UI) they gain fields here.
type Ctx struct {
	// Config is the engine configuration, already defaulted.
	Config Config
	// Clock reports frame delta, fixed step, interpolation alpha and time scale.
	Clock *core.Clock
	// Events is the global typed event bus. Handlers run on Flush, which the
	// engine calls once per frame after all updates.
	Events *core.Bus
	// Screen is the logical canvas modules draw into.
	Screen *Screen
	// Frame carries timing statistics for the debug overlay.
	Frame *FrameStats
}
