package demohost

import "github.com/frank-515/fox-engine/pkg/crash"

// Runnable is a demo's window-side world: it owns the loop and can describe
// itself. Every example's World type already satisfies it, so a main does not
// have to pass names or closures.
type Runnable interface {
	Name() string
	Run() error
	Snapshot() (any, error)
}

// Run starts the window and turns a crash into a bundle plus a readable error.
//
// A panic in the loop used to end the process with a stack on stderr and nothing
// else: no scene, no frame, no idea which demo. The engine already converts the
// panic into an error (pkg/engine's PanicError), so the only thing missing was
// writing it down — which is what this does, in the same shape the headless host
// uses, so a crash from `go run ./examples/platformer` and one from an MCP run are
// the same folder of files.
func Run(w Runnable) error {
	return crash.Guard(w.Name(), "", func() any {
		scene, err := w.Snapshot()
		if err != nil {
			return map[string]string{"error": err.Error()}
		}
		return scene
	}, w.Run)
}
