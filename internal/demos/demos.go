// Package demos is the one table of the demos this repo ships.
//
// On this branch it is two: Ember Ring first (the branch's game, and therefore
// the default a host runs) and the hello starter from the template. The engine
// tools never need to know a game's name beyond this table.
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

	// fox-new:imports — generated demos import here; keep both markers
	ember "github.com/frank-515/fox-engine/examples/ember/game"
	hello "github.com/frank-515/fox-engine/examples/hello/game"
	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/headless"
)

// FontPixel is the pixel face the demos lay their text out against. One font for
// the whole repo keeps the subset honest: what is in this file is every glyph
// that can be drawn.
const FontPixel = "assets/fonts/fusion-pixel-12px-sc.ttf"

// Options is what a host can ask of any demo.
//
// Arena and Form are game-specific hints the engine carries so that a game can
// read them from -map / -form without changing the host; a demo that has no use
// for them ignores them.
type Options struct {
	Auto  bool   // let the game play itself (captures, soak runs)
	Debug bool   // the debug overlay (off for captures)
	Arena int    // which room to build: an index into the game's maps
	Form  int    // which variant to start in: the game decides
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
	// The game first: demos.Default() is the first row, so fox-headless, the MCP
	// server and captureall run Ember Ring unless told otherwise.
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
	// fox-new:begin — generated demos land here; keep both markers
	{
		Name:    "hello",
		Dir:     "./examples/hello",
		Summary: "hello: the starter demo (one square, four actions)",
		Build: func(o Options) (headless.World, error) {
			w, err := hello.NewWorld(hello.Options{Deterministic: true, Auto: o.Auto})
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

// Default is the demo a host runs when no -game is given: the first in the
// table, which is the generated starter.
func Default() string {
	if len(registry) == 0 {
		return ""
	}
	return registry[0].Name
}

// Dir returns the runnable package path of a demo ("./examples/<name>"), or ""
// for a name that is not in the table.
func Dir(name string) string {
	for _, d := range registry {
		if d.Name == name {
			return d.Dir
		}
	}
	return ""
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

// shots is the baseline table. Adding a picture means adding a row, and a game
// branch adds its own pictures of its own states.
var shots = []Shot{
	// 190 and not 200: 200 lands inside a hurt flash, and a baseline that is a red
	// wash is a baseline nobody can read a regression out of.
	{Name: "ember", Dir: "./examples/ember", Frame: 190,
		Env: []string{"FOX_DET=1", "FOX_AUTO_BOOL=1"}},
	{Name: "ember-hounds", Dir: "./examples/ember", Frame: 2100,
		Env: []string{"FOX_DET=1", "FOX_AUTO_BOOL=1"}},
	// The third room, in the other fire form: stone floor instead of ash, and the
	// verb that leaves a barrier rather than a pool.
	{Name: "ember-tomb", Dir: "./examples/ember", Frame: 400,
		Args: []string{"-map", "2", "-form", "1"},
		Env:  []string{"FOX_DET=1", "FOX_AUTO_BOOL=1"}},
	{Name: "hello", Dir: "./examples/hello", Frame: 60,
		Env: []string{"FOX_DET=1", "FOX_AUTO_BOOL=1"}},
}

// Shots returns the baseline table.
func Shots() []Shot { return append([]Shot(nil), shots...) }

// BaselineDir is where the committed pictures live.
const BaselineDir = "docs/img/baselines"

// BaselinePath is the committed file for a shot.
func BaselinePath(name string) string { return BaselineDir + "/" + name + ".png" }
