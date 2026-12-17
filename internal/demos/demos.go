// Package demos is the one table of the demos this repo ships.
//
// It used to be seven: a side-scroller, a shooter, a UI lab, an enchant table, a
// 3D hall, a Sokoban and a Box2D sandbox. Each existed to photograph one
// capability of the engine, and together they were the answer to "what can this
// thing do". That answer was a catalogue, not a game: nothing in the repo asked
// whether the capabilities fit together.
//
// So they are gone, and what is left is the one thing this repo ships — Ember
// Ring — with the engine underneath it. The tag `demos-freeze` is the last commit
// that had the other seven, for anyone who wants to read how a capability demo
// looked; the capabilities themselves are proven by the engine's own tests, and a
// package that still needs a picture proves it with the game's picture.
//
// The table survives because four readers still need one answer to "which demos
// exist":
//
//   - cmd/fox-headless builds a world through Build.
//   - cmd/fox-mcp lists and validates names through Names/Has.
//   - internal/captureall runs the Shot list (baselines, visual regression).
//   - internal/democheck proves the table is consistent with the disk.
package demos

import (
	"fmt"

	ember "github.com/frank-515/fox-engine/examples/ember/game"
	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/headless"
)

// FontPixel is the pixel face the game lays its text out against. One font for
// the whole repo keeps the subset honest: what is in this file is every glyph
// that can be drawn.
const FontPixel = "assets/fonts/fusion-pixel-12px-sc.ttf"

// Options is what a host can ask of any demo.
type Options struct {
	Auto  bool   // let the game play itself (captures, soak runs)
	Debug bool   // the debug overlay (off for captures)
	Arena int    // which room to build: an index into the game's maps
	Form  int    // which fire shape to start in: 0 pool, 1 wall
	Seed  uint64 // run seed: the same seed and inputs give the same run
}

// Demo is one buildable world.
type Demo struct {
	Name    string
	Dir     string // the window binary, for "go run"
	Summary string
	Build   func(Options) (headless.World, error)
}

// registry is the table. Order is the order a help line lists them.
var registry = []Demo{
	// fox-new:begin — generated demos land here; keep both markers
	{
		Name:    "ember",
		Dir:     "./examples/ember",
		Summary: "Ember Ring: a fox, a dagger and fires in a dark 3D arena",
		Build: func(o Options) (headless.World, error) {
			w, err := ember.NewWorld(ember.Options{
				FontPath:      FontPixel,
				Deterministic: true,
				Auto:          o.Auto,
				Arena:         o.Arena,
				Form:          o.Form,
				Seed:          o.Seed,
				Style:         demohost.Style(),
			})
			if err != nil {
				return nil, err
			}
			return demohost.New(w), nil
		},
	},
	// fox-new:end
}

// All returns the table.
func All() []Demo { return append([]Demo(nil), registry...) }

// Names lists demo names in table order.
func Names() []string {
	out := make([]string, 0, len(registry))
	for _, d := range registry {
		out = append(out, d.Name)
	}
	return out
}

// Has reports whether a name is in the table.
func Has(name string) bool {
	for _, d := range registry {
		if d.Name == name {
			return true
		}
	}
	return false
}

// Build constructs a world by name. The error names the choices, because the
// caller is usually a person who typed a flag.
func Build(name string, o Options) (headless.World, error) {
	for _, d := range registry {
		if d.Name == name {
			return d.Build(o)
		}
	}
	return nil, fmt.Errorf("unknown game %q (have: %v)", name, Names())
}

// Shot is one picture a baseline run produces.
//
// It carries the environment and arguments because those are part of the
// picture: a capture of the second wave is a different baseline from a capture of
// the first, and "which env made this file" belongs next to the file, not in a
// Makefile line nine targets away.
type Shot struct {
	Name  string   // baseline id, also the dist subdirectory
	Dir   string   // program to run
	Frame int      // FOX_CAPTURE_FRAME
	Args  []string // extra argv
	Env   []string // extra environment
}

// Deterministic is what every baseline capture shares: fixed clock, no overlay,
// no HUD whose numbers change per run.
var Deterministic = []string{"FOX_DET=1", "FOX_DEBUG=0", "FOX_HUD=0"}

// shots is the baseline table. Adding a picture means adding a row.
//
// Three pictures, because this repo ships one game. The catalogue that used to
// live here had one row per capability (a shooter's pause menu, a UI lab's
// dialog, an enchant table's skin); what replaces it is fewer pictures of the
// real thing plus the engine's own tests.
var shots = []Shot{
	// 190 and not 200: 200 lands inside a hurt flash, and a baseline that is a red
	// wash is a baseline nobody can read a regression out of.
	{Name: "ember", Dir: "./examples/ember", Frame: 190,
		Env: []string{"FOX_DET=1", "FOX_AUTO_BOOL=1"}},
	{Name: "ember-hounds", Dir: "./examples/ember", Frame: 2100,
		Env: []string{"FOX_DET=1", "FOX_AUTO_BOOL=1"}},
	// The third room, in the other fire form: stone floor instead of ash, and the
	// verb that leaves a barrier rather than a pool. It exists because a single
	// frame hides exactly the things this round changed — the world layer's
	// sub-pixel offset and the anchor of a primitive.
	{Name: "ember-tomb", Dir: "./examples/ember", Frame: 400,
		Args: []string{"-map", "2", "-form", "1"},
		Env:  []string{"FOX_DET=1", "FOX_AUTO_BOOL=1"}},
}

// Shots returns the baseline table.
func Shots() []Shot { return append([]Shot(nil), shots...) }

// BaselineDir is where the committed pictures live.
const BaselineDir = "docs/img/baselines"

// BaselinePath is the committed file for a shot.
func BaselinePath(name string) string { return BaselineDir + "/" + name + ".png" }
