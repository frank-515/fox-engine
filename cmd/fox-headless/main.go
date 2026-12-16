// Command fox-headless runs a Fox game with no player and no visible window, and
// lets a harness drive it over stdin/stdout.
//
// Why a separate process and not a library call: on macOS the windowing system
// wants the process's main thread, and an MCP server is already using its own
// main loop. A child process solves that with no cooperation from the server, and
// it buys three things a library call cannot: a crash in the game cannot take the
// server down, "kill the run" is unambiguous, and starting from a clean slate is
// just starting again.
//
// The window is created but *not shown* (`SetWindowVisible(false)`). That sounds
// backwards for a headless mode, and it is the whole trick: without a graphics
// context there are no pixels, and the one thing worth testing beyond the
// simulation is the picture. A fully hidden window still runs the real Ebiten
// loop, so "frame" returns what the player would have seen.
//
// Usage:
//
//	go run ./cmd/fox-headless -game platformer
//	echo '{"id":1,"cmd":"step","n":120}' | go run ./cmd/fox-headless
//
// The protocol is documented in docs/HEADLESS.md.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"image/png"
	"io"
	"log"
	"os"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/internal/demos"
	"github.com/frank-515/fox-engine/pkg/crash"
	"github.com/frank-515/fox-engine/pkg/headless"
)

func main() {
	var (
		gameName = flag.String("game", "platformer", "which world to host: platformer | topdown | uilab | enchant | diorama | sokoban")
		assetsD  = flag.String("assets", "", "asset directory (topdown; empty means the demo default)")
		hud      = flag.Bool("hud", true, "draw the shooter's readout panel (topdown only)")
		overlay  = flag.Bool("overlay", false, "turn the F1/F3 debug overlay on (its text lands in scene.json as debug[])")
		auto     = flag.Bool("auto", false, "let the demo play itself (same as the window's FOX_AUTO=run)")
		bag      = flag.Bool("bag", false, "open the enchant demo's bag window at frame 0")
		set      = flag.Bool("set", false, "open the enchant demo's settings window at frame 0")
		theme    = flag.String("theme", "", "enchant demo's opening skin: dark | light | ember")
		menu     = flag.Bool("menu", false, "open the diorama on its title screen")
		exhibit  = flag.String("exhibit", "", "diorama: select an exhibit at frame 0 (fox | crate | ember)")
		uTab     = flag.Int("tab", 0, "uilab: which page to open at frame 0 (0 音频, 1 图像, 2 按键, 3 聊天)")
		uModal   = flag.Bool("modal", false, "uilab: open the confirm dialog at frame 0")
		level    = flag.Int("level", 0, "sokoban: which room to open at frame 0 (1..8, 0 = first)")
		tps      = flag.Int("tps", 60, "Ebiten updates per second; 0 = uncapped (commands are batched either way)")
		visible  = flag.Bool("visible", false, "show the window, for debugging a headless-only failure")
		quiet    = flag.Bool("quiet", false, "no per-command log lines on stderr")
	)
	flag.Parse()

	world, err := demos.Build(*gameName, demos.Options{
		Auto:      *auto,
		AssetsDir: *assetsD,
		HUD:       *hud,
		Debug:     *overlay,
		Start: demos.Start{
			Tab: *uTab, Modal: *uModal,
			Bag: *bag, Settings: *set, Theme: *theme,
			Menu: *menu, Exhibit: *exhibit, Level: *level,
		},
	})
	if err != nil {
		log.Fatalf("headless: %v", err)
	}

	// The scale is the host's fact, not the game's: scene.json says how big the
	// picture would have been shown, and a headless run still opens 3x.
	sess := &headless.Session{World: world, WindowScale: 3}
	// A panic during a scripted run used to end the process with a stack on
	// stderr and no evidence: no scene, no frame, no idea which command did it.
	// The session already hands a host the error behind every failed command; when
	// that error is a recovered panic, write the same bundle the window writes, so
	// `dist/crash/<game>-<time>/` answers "what was the world like" for an agent
	// as well as a person.
	sess.OnFail = func(req headless.Request, err error) {
		if !crash.IsCrash(err) {
			return
		}
		dir, werr := writeCrash("", *gameName, req, err, world)
		if werr != nil {
			log.Printf("headless: crash report failed: %v", werr)
			return
		}
		log.Printf("headless: crash report: %s", dir)
	}
	if !*quiet {
		// stderr only: stdout is the protocol channel and one stray line there
		// would corrupt every reply after it.
		sess.Logf = log.Printf
	}

	ebiten.SetWindowTitle("Fox Engine - headless " + *gameName)
	ebiten.SetWindowSize(480*3, 270*3)
	ebiten.SetWindowVisible(*visible)
	ebiten.SetVsyncEnabled(false)
	if *tps > 0 {
		ebiten.SetTPS(*tps)
	}

	start := time.Now()
	h := newHost(sess, os.Stdout)
	go h.read()
	if err := ebiten.RunGame(h); err != nil && err != ebiten.Termination {
		log.Fatalf("headless: %v", err)
	}
	h.flush()
	// A pak keeps a file open; a world that owns one gets to close it.
	if c, ok := world.(interface{ Close() error }); ok {
		_ = c.Close()
	}
	log.Printf("headless: %s done after %s (%d commands)", *gameName, time.Since(start).Round(time.Millisecond), h.handled)
}

// writeCrash writes the bundle for a panic that reached a command. It is a
// function rather than a closure so a test can call it with a fake world and a
// temporary directory: "the report is written" is a claim that should be
// checkable without inducing a crash in a real game.
func writeCrash(dir, game string, req headless.Request, err error, w headless.World) (string, error) {
	return crash.Write(crash.Bundle{
		Dir:      dir,
		Game:     game,
		Err:      err,
		Note:     "headless host: " + req.Cmd,
		Commands: tailRequests(),
		Scene:    sceneOf(w),
		Frame:    framePNG(w),
	})
}

// recent is the last few requests, so a crash bundle can say what the run was
// doing instead of only where it died. The session's logger writes text; this
// keeps the requests themselves.
var recent struct {
	mu    sync.Mutex
	lines []string
}

const recentMax = 32

func remember(req headless.Request) {
	b, err := json.Marshal(req)
	if err != nil {
		return
	}
	recent.mu.Lock()
	defer recent.mu.Unlock()
	recent.lines = append(recent.lines, string(b))
	if len(recent.lines) > recentMax {
		recent.lines = recent.lines[len(recent.lines)-recentMax:]
	}
}

func tailRequests() []string {
	recent.mu.Lock()
	defer recent.mu.Unlock()
	return append([]string(nil), recent.lines...)
}

// sceneOf describes the world, with its own recover: a world that panics while
// being described must not take the report with it.
func sceneOf(w headless.World) (out any) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	s, err := w.Snapshot()
	if err != nil {
		return map[string]string{"error": err.Error()}
	}
	return s
}

// framePNG is the last painted frame, when the world can produce one.
func framePNG(w headless.World) []byte {
	img, err := w.Frame()
	if err != nil || img == nil {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

// job is one line from stdin: either a parsed request or the reason it did not
// parse. Errors travel as jobs so that a malformed line still gets an answer, in
// order, from the same writer as every other reply.
type job struct {
	req headless.Request
	bad string
}

// host is the Ebiten game that does nothing on its own and everything on demand.
type host struct {
	sess *headless.Session
	jobs chan job
	out  *bufio.Writer

	handled int
}

func newHost(sess *headless.Session, w io.Writer) *host {
	return &host{
		sess: sess,
		jobs: make(chan job, 256),
		out:  bufio.NewWriterSize(w, 1<<16),
	}
}

// read decodes stdin into jobs. When stdin closes the channel closes with it,
// which is how Update learns to stop: no input means nothing left to do.
func (h *host) read() {
	in := bufio.NewReaderSize(os.Stdin, 1<<16)
	for {
		line, err := in.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			var req headless.Request
			if uerr := json.Unmarshal(line, &req); uerr != nil {
				h.jobs <- job{bad: "bad request: " + uerr.Error()}
			} else {
				h.jobs <- job{req: req}
			}
		}
		if err != nil {
			close(h.jobs)
			return
		}
	}
}

// Update drains every pending command. Draining all of them (not one per frame)
// is what makes "step 600" take a few milliseconds instead of ten seconds of
// waiting for the next tick.
func (h *host) Update() error {
	for {
		select {
		case j, ok := <-h.jobs:
			if !ok {
				return ebiten.Termination
			}
			rep, quit := h.run(j)
			if err := h.write(rep); err != nil {
				return err
			}
			if quit {
				return ebiten.Termination
			}
		default:
			return nil
		}
	}
}

// Draw draws nothing: the window is not shown and the frame a harness asks for is
// rendered on demand by the world. Returning immediately keeps the loop from
// presenting a screen nobody will ever see.
func (h *host) Draw(*ebiten.Image) {}

func (h *host) Layout(outsideWidth, outsideHeight int) (int, int) {
	return 480, 270
}

func (h *host) run(j job) (headless.Reply, bool) {
	h.handled++
	if j.bad != "" {
		return headless.Reply{OK: false, Error: j.bad}, false
	}
	remember(j.req)
	return h.sess.Do(j.req)
}

func (h *host) write(rep headless.Reply) error {
	data, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	if _, err := h.out.Write(append(data, '\n')); err != nil {
		return err
	}
	return h.out.Flush()
}

func (h *host) flush() { _ = h.out.Flush() }
