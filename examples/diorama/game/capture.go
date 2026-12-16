package game

// Capture for the diorama demo: one finished frame as a PNG plus a small scene
// dump.
//
// The demo advances on fixed steps, so "capture frame 30 in a window" and "step
// 30 headlessly" are the same picture — which is the parity check the acceptance
// run relies on.

import (
	"encoding/json"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/engine"
)

// Capture writes frame.png and scene.json into dir at frame at, then exits.
type Capture struct {
	dir   string
	at    int
	frame int
	w     *World
}

// NewCapture builds the hook. at <= 0 means frame 30.
func NewCapture(w *World, dir string, at int) *Capture {
	if at <= 0 {
		at = 30
	}
	return &Capture{dir: dir, at: at, w: w}
}

// Name and Priority put it last: it captures the frame after everything drew.
func (c *Capture) Name() string  { return "dev.capture" }
func (c *Capture) Priority() int { return 1000 }

func (c *Capture) Update(*engine.Ctx) { c.frame++ }

func (c *Capture) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if dst == nil || c.frame < c.at {
		return
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		log.Fatalf("capture: %v", err)
	}
	f, err := os.Create(filepath.Join(c.dir, "frame.png"))
	if err != nil {
		log.Fatalf("capture: png: %v", err)
	}
	if err := png.Encode(f, dst); err != nil {
		log.Fatalf("capture: encode: %v", err)
	}
	if err := f.Close(); err != nil {
		log.Fatalf("capture: close: %v", err)
	}

	scene := map[string]any{
		"game":   "diorama",
		"frame":  c.frame,
		"screen": [2]int{viewW, viewH},
		"ui":     c.w.UINodes(),
		"state":  c.w.snapshotMap(),
	}
	raw, err := json.MarshalIndent(scene, "", "  ")
	if err != nil {
		log.Fatalf("capture: json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(c.dir, "scene.json"), append(raw, '\n'), 0o644); err != nil {
		log.Fatalf("capture: scene: %v", err)
	}
	log.Printf("capture: wrote %s after %d frames", c.dir, c.frame)
	os.Exit(0)
}
