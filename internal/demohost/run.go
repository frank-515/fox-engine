package demohost

import (
	"fmt"
	"os"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/crash"
)

// Runnable is a demo's window-side world: it owns the loop and can describe
// itself. Every example's World type already satisfies it, so a main does not
// have to pass names or closures.
type Runnable interface {
	Name() string
	Run() error
	Snapshot() (any, error)
}

// Asked reports whether this process is a capture (FOX_CAPTURE is set).
func Asked() bool { return EnvString("FOX_CAPTURE", "") != "" }

// Run starts the window and turns a crash into a bundle plus a readable error.
//
// A panic in the loop used to end the process with a stack on stderr and nothing
// else: no scene, no frame, no idea which demo. The engine already converts the
// panic into an error (pkg/engine's PanicError), so the only thing missing was
// writing it down — which is what this does, in the same shape the headless host
// uses, so a crash from `go run ./examples/platformer` and one from an MCP run are
// the same folder of files.
func Run(w Runnable) error {
	// A capture is a tool invocation, not a session: its window must never
	// appear. It also must not be closable — a stray click on a popping window
	// kills the run with exit 0 and no frame.png, which looks exactly like a
	// broken baseline and is the reason `make visreg` could fail while the
	// capture itself was fine.
	if EnvBool("FOX_HIDDEN", false) {
		// Say it out loud: a hidden window and a window stuck behind the terminal
		// look identical from the outside, and only one of them is on purpose.
		fmt.Fprintf(os.Stderr, "fox: %s window hidden (FOX_HIDDEN=1)\n", w.Name())
		ebiten.SetWindowVisible(false)
	} else if Asked() {
		// A capture is a tool call; it stays quiet.
		ebiten.SetWindowVisible(false)
	}
	// Settings load once per process, for every demo, and this is the one place
	// they are guaranteed to be read: the window, the volume and the language the
	// player chose last time. Without this line a demo ignored the settings file
	// entirely and a language picked in one demo was lost in the next.
	ApplySettings(LoadSettings())
	return crash.Guard(w.Name(), "", func() any {
		scene, err := w.Snapshot()
		if err != nil {
			return map[string]string{"error": err.Error()}
		}
		return scene
	}, w.Run)
}
