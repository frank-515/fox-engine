package game

import (
	"runtime"
	"testing"
	"time"
)

// The headless host builds a world, steps it, and throws it away. If a world
// leaks, a test suite that resets twenty times leaks twenty times, and the
// symptom shows up much later as a machine that cannot open files.
//
// Hot reload is the interesting case: the watcher is a goroutine plus a directory
// handle, and it is started in newGame rather than in Init, so the engine's
// module list does not know about it.

// newTestWorld builds the same world the demo runs, from the repository root.
func newTestWorld(t *testing.T) *World {
	t.Helper()
	w, err := NewWorld(WorldOptions{
		AssetsDir:     "../../../examples/topdown/assets",
		HotReload:     true,
		HotMode:       "watch",
		NoAudio:       true,
		Deterministic: true,
	})
	if err != nil {
		t.Fatalf("new world: %v", err)
	}
	return w
}

// TestResetReleasesTheWatcher is the regression test for a leak found by counting
// goroutines: before World.Close closed the watcher, every reset left one behind.
func TestResetReleasesTheWatcher(t *testing.T) {
	w := newTestWorld(t)
	defer w.Close()

	// Warm up: the first world allocates the goroutines that are not per-reset.
	if _, err := w.Advance(0); err != nil {
		t.Fatalf("step: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	runtime.GC()
	before := runtime.NumGoroutine()

	for i := 0; i < 5; i++ {
		if err := w.Reset(); err != nil {
			t.Fatalf("reset %d: %v", i, err)
		}
		if _, err := w.Advance(0); err != nil {
			t.Fatalf("step after reset %d: %v", i, err)
		}
	}

	time.Sleep(100 * time.Millisecond)
	runtime.GC()
	after := runtime.NumGoroutine()

	// A watcher loop is not instant to shut down, so allow a little slack; a leak
	// shows up as roughly two per reset, i.e. ten here.
	if after > before+3 {
		t.Fatalf("goroutines grew from %d to %d after 5 resets", before, after)
	}
}

// TestCloseIsIdempotent: a defer and an explicit call must not double-close.
func TestCloseIsIdempotent(t *testing.T) {
	w := newTestWorld(t)
	if _, err := w.Advance(0); err != nil {
		t.Fatalf("step: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("first close: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
}
