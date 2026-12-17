// Package demos is the one table of the demos this repo ships.
//
// Before it, "which demos exist" was written down in five places: the headless
// host's flag text and switch, the MCP server's whitelist and its tool
// description, the Makefile's nine capture lines, the acceptance harness and the
// parity list. Adding a demo meant editing all five, and forgetting one produced
// a demo that "does not exist" to a tool that should have seen it.
//
// One table, four readers:
//
//   - cmd/fox-headless builds a world through Build.
//   - cmd/fox-mcp lists and validates names through Names/Has.
//   - internal/captureall runs the Shot list (baselines, visual regression).
//   - internal/democheck proves the table is consistent.
package demos

import (
	"fmt"
	"os"

	"github.com/frank-515/fox-engine/examples/diorama/game"
	ember "github.com/frank-515/fox-engine/examples/ember/game"
	enchant "github.com/frank-515/fox-engine/examples/enchant/game"
	platformer "github.com/frank-515/fox-engine/examples/platformer/game"
	sokoban "github.com/frank-515/fox-engine/examples/sokoban/game"
	topdown "github.com/frank-515/fox-engine/examples/topdown/game"
	uilab "github.com/frank-515/fox-engine/examples/uilab/game"
	// fox-new:imports — generated demos import here; keep both markers
	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/headless"
)

// FontPixel is the pixel face the UI demos lay out against. One font for every
// demo keeps the subsets honest.
const FontPixel = "examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf"

// Start says which screen or window a UI demo opens on, so a screenshot of a
// page that needs two clicks does not need a scripted run first.
type Start struct {
	Tab      int    // uilab page index (0 音频, 1 图像, 2 按键, 3 聊天)
	Modal    bool   // uilab confirm dialog up
	Bag      bool   // enchant bag window open
	Settings bool   // enchant settings window open
	Theme    string // opening skin name ("" = the demo's first preset)
	Menu     bool   // diorama title screen
	Exhibit  string // diorama exhibit (fox | crate | ember)
	Level    int    // sokoban opening room, 1-based (0 = first room)
}

// Options is what a host can ask of any demo.
type Options struct {
	Auto      bool   // let the demo play itself
	AssetsDir string // topdown's asset directory ("" = the demo's default)
	HUD       bool   // topdown's readout panel
	Debug     bool   // topdown's F1/F3 overlay (off for captures)
	Start     Start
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
		Name:    "platformer",
		Dir:     "./examples/platformer",
		Summary: "side-scroller: run, jump, one-way platforms, slopes, two levels",
		Build: func(o Options) (headless.World, error) {
			return demohost.New(platformer.NewWorld(platformer.WorldOptions{
				Auto:      o.Auto,
				OpenStory: os.Getenv("FOX_STORY"),
				// A test must not inherit a save file from the developer.
				NoSave:        true,
				TrackSprites:  true,
				Deterministic: true,
				// Hidden, so no baseline shows it; a harness can ask for it with
				// the overlay command and then photograph it.
				Debug: true,
			})), nil
		},
	},
	{
		Name:    "topdown",
		Dir:     "./examples/topdown",
		Summary: "top-down shooter: 200 crates, shooting, hitstop, pause menu",
		Build: func(o Options) (headless.World, error) {
			// A headless shooter must not watch the asset directory, must not open
			// a sound card and must not draw wall-clock numbers, or frame N stops
			// being the same picture twice.
			w, err := topdown.NewWorld(topdown.WorldOptions{
				AssetsDir:     o.AssetsDir,
				HotReload:     false,
				NoAudio:       true,
				HUD:           o.HUD,
				Debug:         o.Debug,
				Auto:          autoMode(o.Auto),
				TrackSprites:  true,
				Deterministic: true,
				// The two picture switches are env-driven in the window build and
				// were not forwarded here, so a host could not be asked for them at
				// all: FOX_VISION=1 on the headless side drew the plain frame. Same
				// names, same defaults, one source of truth (D-376).
				Vision: demohost.EnvBool("FOX_VISION", false),
				Lights: demohost.EnvBool("FOX_LIGHTS", false),
				// Same reason as the two above: a switch the window build has and
				// the host does not is a switch a tool cannot reach (D-380).
				Lua:        demohost.EnvBool("FOX_LUA", false),
				ModulesDir: demohost.EnvString("FOX_MODULES", topdown.ModulesDir),
			})
			if err != nil {
				return nil, err
			}
			return demohost.New(w), nil
		},
	},
	{
		Name:    "uilab",
		Dir:     "./examples/uilab",
		Summary: "UI lab: tabs, sliders, toggles, a dialog, a chat page with a field",
		Build: func(o Options) (headless.World, error) {
			w, err := uilab.NewWorld(uilab.Options{
				FontPath:      FontPixel,
				Deterministic: true,
				StartTab:      o.Start.Tab,
				StartModal:    o.Start.Modal,
			})
			if err != nil {
				return nil, err
			}
			return demohost.New(w), nil
		},
	},
	{
		Name:    "enchant",
		Dir:     "./examples/enchant",
		Summary: "enchanting table: floating windows, slots, drag and drop, skins",
		Build: func(o Options) (headless.World, error) {
			w, err := enchant.NewWorld(enchant.Options{
				FontPath:      FontPixel,
				StartBag:      o.Start.Bag,
				StartSettings: o.Start.Settings,
				StartTheme:    o.Start.Theme,
			})
			if err != nil {
				return nil, err
			}
			return demohost.New(w), nil
		},
	},
	{
		Name:    "diorama",
		Dir:     "./examples/diorama",
		Summary: "3D hall: rasteriser, orbit camera, a statue, a box, embers",
		Build: func(o Options) (headless.World, error) {
			w, err := game.NewWorld(game.Options{
				FontPath:      FontPixel,
				Deterministic: true,
				StartMenu:     o.Start.Menu,
				StartItem:     o.Start.Exhibit,
			})
			if err != nil {
				return nil, err
			}
			return demohost.New(w), nil
		},
	},
	{
		Name:    "sokoban",
		Dir:     "./examples/sokoban",
		Summary: "cozy Sokoban: eight hand-made rooms, a fox, crates and rugs",
		Build: func(o Options) (headless.World, error) {
			w, err := sokoban.NewWorld(sokoban.Options{
				FontPath:      FontPixel,
				StartLevel:    o.Start.Level,
				Deterministic: true,
				NoSave:        true,
				NoAudio:       true,
			})
			if err != nil {
				return nil, err
			}
			return demohost.New(w), nil
		},
	},
	{
		Name:    "ember",
		Dir:     "./examples/ember",
		Summary: "arena: a fox, a dagger, four fires, a 3D room that goes dark",
		Build: func(o Options) (headless.World, error) {
			w, err := ember.NewWorld(ember.Options{
				FontPath:      FontPixel,
				Deterministic: true,
				Auto:          o.Auto,
			})
			if err != nil {
				return nil, err
			}
			return demohost.New(w), nil
		},
	},
	// fox-new:end
}

func autoMode(auto bool) string {
	if auto {
		return "run"
	}
	return ""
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
// picture: a capture at frame 20 of the light skin is a different baseline from
// frame 20 of the dark one, and "which env made this file" belongs next to the
// file, not in a Makefile line nine targets away.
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

// shots is the baseline table. Adding a demo with a picture means adding a row.
var shots = []Shot{
	// Ember Ring: the fight the room was built for, and the second wave where the
	// hounds arrive — the two frames that show light is a resource, not a filter.
	// 190 and not 200: 200 lands inside a hurt flash, and a baseline that is a red
	// wash is a baseline nobody can read a regression out of.
	{Name: "ember", Dir: "./examples/ember", Frame: 190,
		Env: []string{"FOX_DET=1", "FOX_AUTO_BOOL=1"}},
	{Name: "ember-hounds", Dir: "./examples/ember", Frame: 2100,
		Env: []string{"FOX_DET=1", "FOX_AUTO_BOOL=1"}},
	{Name: "topdown", Dir: "./examples/topdown", Frame: 70,
		Env: append(append([]string{}, Deterministic...), "FOX_AUTO=run")},
	{Name: "platformer", Dir: "./examples/platformer", Frame: 200, Env: []string{"FOX_AUTO=run"}},
	// The shared pause screen, over a running shooter. R1 replaced the shooter's
	// private F3 menu with this one; the baseline is what "Esc works" looks like.
	{Name: "topdown-menu", Dir: "./examples/topdown", Frame: 40,
		Env: append(append([]string{}, Deterministic...), "FOX_AUTO=run", "FOX_MENU=1")},
	// The story baseline: the dialogue box with a whole line typed out, which is the
	// one surface every screenshot before P20 was missing.
	// The settings screen in English. R2's whole point is that this row changes
	// what the player reads, so the baseline is a picture of text that is not
	// Chinese: FOX_LOCALE forces the language and leaves the settings file alone.
	// FOX_CONFIG_DIR pins the settings file inside dist: a baseline must not depend
	// on whether the person running it happens to have one at ~/Library, and the
	// status line says which file the settings went to.
	{Name: "settings-en", Dir: "./examples/topdown", Frame: 30,
		Env: append(append([]string{}, Deterministic...), "FOX_AUTO=run", "FOX_SETTINGS=1",
			"FOX_LOCALE=en", "FOX_CONFIG_DIR=dist/capture-config/settings-en")},
	// The audio page of the same screen: the three bus faders are what R3 added to
	// the mixer, and a row nobody can reach is a row nobody can trust. Same pinned
	// config directory so the picture does not depend on a local settings file.
	{Name: "settings-audio", Dir: "./examples/topdown", Frame: 30,
		Env: append(append([]string{}, Deterministic...), "FOX_AUTO=run", "FOX_SETTINGS=1",
			"FOX_SETTINGS_TAB=audio", "FOX_LOCALE=en",
			"FOX_CONFIG_DIR=dist/capture-config/settings-audio")},
	{Name: "platformer-story", Dir: "./examples/platformer", Frame: 20, Args: []string{"-story", "owl"}, Env: Deterministic},
	// R4's F3 block: the fox mid-run with the state machine's panel open. Frame 150
	// is where the last five arrows include a jump and a fall, which is the point of
	// the picture — a panel showing only "idle" proves nothing.
	// FOX_FSM= turns the hot-reload watch off so a file on the developer's disk
	// cannot change what the baseline recorded.
	{Name: "platformer-anim", Dir: "./examples/platformer", Frame: 150, Args: []string{"-f3"},
		Env: append(append([]string{}, Deterministic...), "FOX_AUTO=run", "FOX_FSM=")},
	{Name: "crates", Dir: "./examples/crates", Frame: 240, Env: []string{"FOX_WIRE=1"}},
	{Name: "uilab", Dir: "./examples/uilab", Frame: 20, Env: Deterministic},
	{Name: "uilab-chat", Dir: "./examples/uilab", Frame: 20, Args: []string{"-tab", "3"}, Env: Deterministic},
	{Name: "uilab-modal", Dir: "./examples/uilab", Frame: 20, Args: []string{"-modal"}, Env: Deterministic},
	{Name: "enchant", Dir: "./examples/enchant", Frame: 20, Args: []string{"-bag"}, Env: Deterministic},
	{Name: "enchant-table", Dir: "./examples/enchant", Frame: 20, Env: Deterministic},
	{Name: "enchant-light", Dir: "./examples/enchant", Frame: 20, Args: []string{"-bag", "-theme", "light"}, Env: Deterministic},
	// Two P19 baselines, each pinning a surface the earlier eleven did not: a
	// skin plus a second window, and a 3D exhibit under a different material.
	{Name: "enchant-ember", Dir: "./examples/enchant", Frame: 20, Args: []string{"-set", "-theme", "ember"}, Env: Deterministic},
	{Name: "diorama-ember", Dir: "./examples/diorama", Frame: 20, Args: []string{"-exhibit", "ember"}, Env: Deterministic},
	{Name: "diorama", Dir: "./examples/diorama", Frame: 20, Args: []string{"-exhibit", "crate"}, Env: Deterministic},
	{Name: "diorama-menu", Dir: "./examples/diorama", Frame: 20, Args: []string{"-menu"}, Env: Deterministic},
	// R5's three shader baselines. Each one is the same frame as an older row with
	// one thing switched on, so the diff between the two pictures is exactly the
	// effect: a field-of-view mask on the running shooter, a death mid-burn on the
	// fox, a bloom pass over the room.
	{Name: "topdown-vision", Dir: "./examples/topdown", Frame: 70,
		Env: append(append([]string{}, Deterministic...), "FOX_AUTO=run", "FOX_VISION=1")},
	{Name: "topdown-lights", Dir: "./examples/topdown", Frame: 70,
		Env: append(append([]string{}, Deterministic...), "FOX_AUTO=run", "FOX_LIGHTS=1")},
	{Name: "diorama-lit", Dir: "./examples/diorama", Frame: 30, Args: []string{"-lit"}, Env: Deterministic},
	{Name: "platformer-dissolve", Dir: "./examples/platformer", Frame: 200,
		Env: []string{"FOX_AUTO=run", "FOX_DISSOLVE=0.55"}},
	{Name: "diorama-bloom", Dir: "./examples/diorama", Frame: 20, Args: []string{"-exhibit", "crate", "-bloom"}, Env: Deterministic},
	// The cozy Sokoban's first room: the fox, one crate, one rug, the hint line.
	// FOX_NO_SAVE/FOX_NO_AUDIO keep a developer's progress file and sound card out
	// of the picture; FOX_LEVEL pins the room rather than continuing from disk.
	{Name: "sokoban", Dir: "./examples/sokoban", Frame: 30,
		Env: append(append([]string{}, Deterministic...), "FOX_LEVEL=1", "FOX_NO_SAVE=1", "FOX_NO_AUDIO=1")},
}

// Shots returns the baseline table.
func Shots() []Shot { return append([]Shot(nil), shots...) }

// BaselineDir is where the committed pictures live.
const BaselineDir = "docs/img/baselines"

// BaselinePath is the committed file for a shot.
func BaselinePath(name string) string { return BaselineDir + "/" + name + ".png" }
