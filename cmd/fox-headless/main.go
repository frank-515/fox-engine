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
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	diorama "github.com/frank-515/fox-engine/examples/diorama/game"
	enchant "github.com/frank-515/fox-engine/examples/enchant/game"
	"github.com/frank-515/fox-engine/examples/platformer/game"
	topdown "github.com/frank-515/fox-engine/examples/topdown/game"
	uilab "github.com/frank-515/fox-engine/examples/uilab/game"
	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/headless"
)

// uilabFont is the pixel font the UI demo lays out against.
const uilabFont = "examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf"

// enchantFont is the same face; one font for every demo keeps the subsets honest.
const enchantFont = uilabFont

// startWindows says which floating windows a UI world should open at frame 0.
type startWindows struct {
	bag, set bool
	theme    string
	// menu and exhibit open the 3D demo on its title screen or on a chosen
	// exhibit, so a parity run can pin down which picture it means.
	menu    bool
	exhibit string
	// tab and modal open the UI demo on the 聊天 page or with a dialog up, so a
	// screenshot of a page that needs two clicks does not need a scripted run.
	tab   int
	modal bool
}

func main() {
	var (
		gameName = flag.String("game", "platformer", "which world to host: platformer | topdown | uilab | enchant | diorama")
		assetsD  = flag.String("assets", topdown.AssetsDir, "asset directory (topdown)")
		hud      = flag.Bool("hud", true, "draw the shooter's readout panel (topdown only)")
		auto     = flag.Bool("auto", false, "let the demo play itself (same as the window's FOX_AUTO=run)")
		bag      = flag.Bool("bag", false, "open the enchant demo's bag window at frame 0")
		set      = flag.Bool("set", false, "open the enchant demo's settings window at frame 0")
		theme    = flag.String("theme", "", "enchant demo's opening skin: dark | light | ember")
		menu     = flag.Bool("menu", false, "open the diorama on its title screen")
		exhibit  = flag.String("exhibit", "", "diorama: select an exhibit at frame 0 (fox | crate | ember)")
		uTab     = flag.Int("tab", 0, "uilab: which page to open at frame 0 (0 音频, 1 图像, 2 按键, 3 聊天)")
		uModal   = flag.Bool("modal", false, "uilab: open the confirm dialog at frame 0")
		tps      = flag.Int("tps", 60, "Ebiten updates per second; 0 = uncapped (commands are batched either way)")
		visible  = flag.Bool("visible", false, "show the window, for debugging a headless-only failure")
		quiet    = flag.Bool("quiet", false, "no per-command log lines on stderr")
	)
	flag.Parse()

	world, err := newWorld(*gameName, *auto, *assetsD, *hud, startWindows{
		bag: *bag, set: *set, theme: *theme, menu: *menu, exhibit: *exhibit,
		tab: *uTab, modal: *uModal,
	})
	if err != nil {
		log.Fatalf("headless: %v", err)
	}

	// The scale is the host's fact, not the game's: scene.json says how big the
	// picture would have been shown, and a headless run still opens 3x.
	sess := &headless.Session{World: world, WindowScale: 3}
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

// newWorld builds the requested game. Adding a third demo means adding a case
// here and nothing else: the protocol does not know what a platformer is.
func newWorld(name string, auto bool, assetsDir string, hud bool, start startWindows) (headless.World, error) {
	switch name {
	case "platformer":
		w := game.NewWorld(game.WorldOptions{
			Auto:   auto,
			NoSave: true, // a test must not inherit a save file from the developer
			// "sprites" is half the reason a headless host exists.
			TrackSprites: true,
			// Frame N must always be the same picture, or a captured frame is
			// not evidence of anything.
			Deterministic: true,
		})
		return demohost.New(w), nil

	case "topdown":
		// A headless shooter must not watch the asset directory (a reload would
		// make frame N depend on when the test ran), must not open a sound card,
		// and must not draw the frame-time overlay (its numbers change every run).
		// The HUD stays on: it is part of the picture a player sees.
		w, err := topdown.NewWorld(topdown.WorldOptions{
			AssetsDir:     assetsDir,
			HotReload:     false,
			NoAudio:       true,
			HUD:           hud,
			Auto:          autoModeName(auto),
			TrackSprites:  true,
			Deterministic: true,
		})
		if err != nil {
			return nil, err
		}
		return demohost.New(w), nil

	case "enchant":
		w, err := enchant.NewWorld(enchant.Options{
			FontPath:      enchantFont,
			StartBag:      start.bag,
			StartSettings: start.set,
			StartTheme:    start.theme,
		})
		if err != nil {
			return nil, err
		}
		return demohost.New(w), nil

	case "diorama":
		w, err := diorama.NewWorld(diorama.Options{
			FontPath:      uilabFont,
			Deterministic: true,
			StartMenu:     start.menu,
			StartItem:     start.exhibit,
		})
		if err != nil {
			return nil, err
		}
		return demohost.New(w), nil

	case "uilab":
		// The UI demo exists to be clicked. It loads a font and nothing else, so
		// there is no asset directory, no hot reload and no sound to switch off —
		// only determinism, which every headless world gets.
		w, err := uilab.NewWorld(uilab.Options{
			FontPath:      uilabFont,
			Deterministic: true,
			StartTab:      start.tab,
			StartModal:    start.modal,
		})
		if err != nil {
			return nil, err
		}
		return demohost.New(w), nil

	default:
		return nil, fmt.Errorf("unknown game %q (have: platformer, topdown, uilab, enchant, diorama)", name)
	}
}

// autoModeName maps the host's -auto flag to the demo's spelling.
func autoModeName(auto bool) string {
	if auto {
		return "run"
	}
	return ""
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
