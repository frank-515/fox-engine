package demohost

import (
	"encoding/json"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// Source is what a capture needs from the thing it photographs.
type Source interface {
	Name() string
	Snapshot() (any, error)
}

// frameSource is a source that can hand back the finished frame: both layers,
// flattened. A source that cannot is captured as the world layer alone, which is
// what every single-canvas demo did before the split.
type frameSource interface {
	Buffer() *ebiten.Image
}

type sizedSource interface {
	Size() (int, int)
}

type sceneSource interface {
	Scene() *ui.Scene
}

// Freezer is a source that can stop its own clock. A capture freezes it on the
// frame it wants, so the picture cannot drift: with vsync off a loaded machine
// runs several updates between two draws, and "the first draw at frame >= N"
// would photograph N+2 — which is how an animated baseline starts flapping.
type Freezer interface{ Freeze() }

// Document is scene.json. The type lives in pkg/headless because the protocol's
// frame command writes the same file: one shape, two writers, no chance of the
// screenshot and the tool disagreeing about what a capture is.
type Document = headless.SceneFile

// Capture writes frame.png and scene.json when the frame is right, then exits.
//
// It replaces five near-identical copies. The differences between those copies
// were three things — how long to wait for the clock, which frame counts as "the
// one", and whether to wait for a moment instead of a frame — and all three are
// options now.
type Capture struct {
	src    Source
	dir    string
	at     int
	settle float64
	hold   func() bool
	giveUp int
	frame  int
	said   bool
}

// Option adjusts a capture.
type Option func(*Capture)

// WithSettle waits for the game clock as well as the frame count. Ebiten's
// measured FPS is meaningless in the first frames, so a scene that reports it
// needs about a second before the numbers mean anything.
func WithSettle(seconds float64) Option {
	return func(c *Capture) { c.settle = seconds }
}

// WithShutter keeps the shutter closed until hold reports true, and gives up
// after four times the requested frame with one log line.
//
// This is for captures that must show a moment rather than a frame: a hitstop
// slows the world down, so "frame 118" is not the same moment on every machine,
// while "a frame with a live freeze and a spark" is.
func WithShutter(hold func() bool) Option {
	return func(c *Capture) { c.hold = hold }
}

// NewCapture builds the hook. at <= 0 means frame 30.
func NewCapture(src Source, dir string, at int, opts ...Option) *Capture {
	if at <= 0 {
		at = 30
	}
	c := &Capture{src: src, dir: dir, at: at, giveUp: at * 4}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Name and Priority put it last: it captures the frame after everything drew.
func (c *Capture) Name() string  { return "dev.capture" }
func (c *Capture) Priority() int { return 1200 }

// Update counts frames and freezes the world on the frame the shutter opens.
//
// Freezing on "frame == at" alone was wrong for every capture that also waits for
// the clock: the shot asks for frame 20, the settle asks for 0.6s (frame ~56), and
// the frozen world stops the very clock the shutter is waiting for. The picture
// then showed a state the shot was never meant to pin — a dialogue that had not
// been typed out yet, a fox that had not fallen into frame. So the freeze happens
// on the frame that satisfies both, and a shuttered capture (hold) is never
// frozen: its condition is a moment in a live world, not a frame number.
func (c *Capture) Update(ctx *engine.Ctx) {
	c.frame++
	if c.frame < c.at || c.hold != nil {
		return
	}
	if ctx != nil && ctx.Clock != nil && ctx.Clock.Elapsed < c.settle {
		return
	}
	if f, ok := c.src.(Freezer); ok {
		f.Freeze()
	}
}

// Draw writes both artefacts for the chosen frame, then exits the process. A
// capture run is a tool invocation, not a game session.
func (c *Capture) Draw(ctx *engine.Ctx, dst *ebiten.Image) {
	// The picture a baseline holds is the finished frame, so a source that can
	// flatten its own layers wins over the world canvas this module was handed.
	// Otherwise every capture of a game with a HUD would silently photograph the
	// room and leave the numbers out.
	if f, ok := c.src.(frameSource); ok {
		if img := f.Buffer(); img != nil {
			dst = img
		}
	}
	if dst == nil || c.frame < c.at || ctx.Clock.Elapsed < c.settle {
		return
	}
	if c.hold != nil && !c.hold() {
		if c.frame > c.giveUp {
			if !c.said {
				c.said = true
				log.Printf("capture: condition never held by frame %d, dumping anyway", c.frame)
			}
		} else {
			return
		}
	}
	doc, err := c.Document(ctx)
	if err != nil {
		log.Fatalf("capture: state: %v", err)
	}
	if err := c.Write(dst, doc); err != nil {
		log.Fatalf("capture: %v", err)
	}
	log.Printf("capture: wrote %s after %d frames (%.2fs)", c.dir, c.frame, ctx.Clock.Elapsed)
	os.Exit(0)
}

// Document builds scene.json for the current frame. Exported so a test can build
// one without a window, an exit or a file.
func (c *Capture) Document(ctx *engine.Ctx) (Document, error) {
	var doc Document
	doc.Game = c.src.Name()
	doc.Frame = c.frame
	if s, ok := c.src.(sizedSource); ok {
		doc.Screen.W, doc.Screen.H = s.Size()
	}
	if ctx != nil {
		doc.Screen.Scale = ctx.Config.WindowScale
	}
	if s, ok := c.src.(sceneSource); ok {
		doc.UI = Nodes(s.Scene())
	}
	state, err := c.src.Snapshot()
	if err != nil {
		return doc, err
	}
	doc.State = state
	return doc, nil
}

// Write puts the picture and its description on disk.
func (c *Capture) Write(dst *ebiten.Image, doc Document) error {
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(c.dir, "frame.png"))
	if err != nil {
		return err
	}
	if err := png.Encode(f, dst); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.dir, "scene.json"), append(raw, '\n'), 0o644)
}
