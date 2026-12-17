package demohost

import (
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/appdir"
	"github.com/frank-515/fox-engine/pkg/buildinfo"
	"github.com/frank-515/fox-engine/pkg/crash"
)

// LogKeep is how many sessions of fox.log are kept. Three is enough to answer
// "did this happen before?" without turning a log directory into an archive.
const LogKeep = 3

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

// crashParent is where crash bundles land:
//
//	FOX_CRASH_DIR                      an explicit wish (a tool, a test)
//	~/Library/Application Support/Fox/crash    the shipped answer
//	dist/crash                         when the home directory is unusable
//
// A bundle in the working directory is a bundle nobody finds: a double-clicked app
// has cwd "/", so the old default wrote to "/dist/crash" and failed silently.
func crashParent() string {
	if v := os.Getenv("FOX_CRASH_DIR"); v != "" {
		if err := os.MkdirAll(v, 0o755); err == nil {
			return v
		}
	}
	if dir, err := appdir.CrashRoot(buildinfo.App); err == nil {
		return dir
	}
	dir := filepath.Join("dist", "crash")
	_ = os.MkdirAll(dir, 0o755)
	return dir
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
		// A capture is a tool call; it stays quiet. It also must not inherit the
		// OS cursor: a menu highlights whatever row the mouse happens to be over,
		// so the same capture gave two different pictures depending on where the
		// person's hand was — which is a baseline that fails for a reason that is
		// not in the tree. Off the canvas is what "nobody is pointing" means to a
		// widget (D-377).
		ebiten.SetWindowVisible(false)
		Cursor = func() (image.Point, bool) { return image.Pt(-1, -1), true }
	}
	// Settings load once per process, for every demo, and this is the one place
	// they are guaranteed to be read: the window, the volume and the language the
	// player chose last time. Without this line a demo ignored the settings file
	// entirely and a language picked in one demo was lost in the next.
	ApplySettings(LoadSettings())
	// A shipped game's stderr goes nowhere: a double-clicked .app has no terminal,
	// so "it crashed" would leave a bundle with no story of how it got there. The
	// log is opened for a real session and skipped for a capture, whose only job is
	// to write a frame and exit (D-379's cousin: a tool run does not leave litter).
	if !Asked() && !EnvBool("FOX_HIDDEN", false) {
		if f, err := appdir.OpenLog(buildinfo.App, "fox", LogKeep); err == nil {
			log.SetOutput(io.MultiWriter(os.Stderr, f))
			// Deliberately not closed: the process is about to end and closing it
			// on a panic path can itself panic. The OS closes it.
		} else {
			fmt.Fprintf(os.Stderr, "fox: log file unavailable: %v\n", err)
		}
	}
	log.Printf("%s", buildinfo.String())
	return crash.Guard(w.Name(), crashParent(), func() any {
		scene, err := w.Snapshot()
		if err != nil {
			return map[string]string{"error": err.Error()}
		}
		return scene
	}, w.Run)
}
