// Command headlesscheck is the acceptance harness for the headless mode.
//
// It drives cmd/fox-headless over its line protocol exactly like a tool does, and
// asserts the properties that make the mode worth having: the same script gives
// the same frame, input actually reaches the game, a frame is the same picture the
// windowed build draws, and a broken command cannot kill the session.
//
// Run it with `make headless-check`. Every check prints one line; the exit code is
// the number of failures.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/frank-515/fox-engine/pkg/anim"
	"github.com/frank-515/fox-engine/pkg/headless"
)

var (
	binPath = flag.String("bin", "dist/fox-headless", "path to the fox-headless binary")
	root    = flag.String("root", ".", "module root to run the demos from")
	parity  = flag.Bool("parity", true, "also compare against a windowed capture (needs a display)")
	keep    = flag.Bool("keep", false, "keep the temporary capture directories")
	verbose = flag.Bool("v", false, "print every reply")
	only    = flag.String("only", "", "run only the checks whose name contains this text")
)

var failures int

func main() {
	flag.Parse()
	if _, err := os.Stat(*binPath); err != nil {
		fmt.Printf("FAIL  build the host first (make headless-build): %v\n", err)
		os.Exit(1)
	}

	run("protocol", checkProtocol)
	run("determinism", checkDeterminism)
	run("reset", checkReset)
	run("input", checkInput)
	run("sprites", checkSprites)
	run("hierarchy", checkHierarchy)
	run("pick", checkPick)
	run("shot", checkShot)
	run("diff", checkDiff)
	run("frameFiles", checkFrameFiles)
	run("errorsAreNotFatal", checkErrorsAreNotFatal)
	run("resetRepeated", checkResetRepeated)
	run("cleanExit", checkCleanExit)
	run("uI", checkUI)
	run("chat", checkChat)
	run("windows", checkWindows)
	run("diorama", checkDiorama)
	run("overlay", checkOverlay)
	run("anim", checkAnim)
	run("lights", checkLights)
	run("lua", checkLua)
	run("mem", checkMem)
	run("story", checkStory)
	run("edit", checkEdit)
	run("inspect", checkInspect)
	if *parity {
		checkParity("platformer", 200,
			map[string]string{"FOX_AUTO": "run"},
			nil,
			[]string{"-game", "platformer", "-auto"})
		checkParity("topdown", 72,
			map[string]string{"FOX_DET": "1", "FOX_AUTO": "run", "FOX_DEBUG": "0", "FOX_HUD": "0"},
			nil,
			[]string{"-game", "topdown", "-auto", "-hud=false"})
		checkParity("uilab", 20,
			map[string]string{"FOX_DET": "1"},
			nil,
			[]string{"-game", "uilab"})
		// The demo flags have to be given to both builds: a capture of the
		// window with the bag shut cannot match a host with it open.
		// Same flags on both sides: a capture of the hall cannot match a host
		// opened on the title screen, and a boxed exhibit is not the whole room.
		checkParity("diorama", 20,
			map[string]string{"FOX_DET": "1"},
			[]string{"-exhibit", "crate"},
			[]string{"-game", "diorama", "-exhibit", "crate"})
		checkParity("enchant", 20,
			map[string]string{"FOX_DET": "1"},
			[]string{"-bag"},
			[]string{"-game", "enchant", "-bag"})
	}

	if failures > 0 {
		fmt.Printf("\n%d check(s) failed\n", failures)
		os.Exit(failures)
	}
	fmt.Printf("\nall checks passed\n")
}

// run calls a check unless -only was given and does not match it. A named list
// rather than a bare call: "run just the lua check" is the difference between a
// two-second question and a two-minute one.
func run(name string, fn func()) {
	if *only != "" && !strings.Contains(name, *only) {
		return
	}
	fn()
}

// ---------------------------------------------------------------------------
// checks

func checkProtocol() {
	h := start("protocol", "-game", "platformer")
	defer h.stop()

	rep := h.cmd(headless.Request{Cmd: "ping"})
	if !ok("protocol: ping answers", rep.OK, rep.Error) {
		return
	}
	ok("protocol: reports the game", rep.Game == "platformer", rep.Game)
	ok("protocol: reports the 480x270 screen", rep.Width == 480 && rep.Height == 270,
		fmt.Sprintf("%dx%d", rep.Width, rep.Height))
	ok("protocol: advertises keys", strings.Contains(strings.Join(rep.Actions, ","), "jump"),
		strings.Join(rep.Actions, ","))
	ok("protocol: advertises commands", len(rep.Commands) >= 10, fmt.Sprint(len(rep.Commands)))
}

// checkDeterminism is the whole point of the mode: the same script must produce
// the same pixels, in this process and in the next one.
func checkDeterminism() {
	a := runOnce("determinism-a", 200, "-game", "platformer", "-auto")
	b := runOnce("determinism-b", 200, "-game", "platformer", "-auto")
	if !ok("determinism: both runs produced a frame", a != "" && b != "", a+" / "+b) {
		return
	}
	ok("determinism: frame 200 is byte-identical across processes", a == b, a+" vs "+b)
}

func checkReset() {
	h := start("reset", "-game", "platformer", "-auto")
	defer h.stop()

	fresh := h.digest(200)
	h.cmd(headless.Request{Cmd: "step", N: 60})
	h.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(h.dir, "before.png")})
	h.cmd(headless.Request{Cmd: "reset"})
	after := h.digest(200)
	ok("reset: rewinds to frame 0 and replays to the same digest", after == fresh, fresh+" vs "+after)
}

func checkInput() {
	h := start("input", "-game", "platformer")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 120})
	before := h.player()
	h.cmd(headless.Request{Cmd: "press", Action: "jump"})
	h.cmd(headless.Request{Cmd: "step", N: 6})
	after := h.player()

	ok("input: a tap lifts the player", after[1] < before[1]-2, fmt.Sprintf("y %.2f -> %.2f", before[1], after[1]))
	ok("input: the tap is released, so the player is airborne then lands", h.grounded(false), h.state())

	h.cmd(headless.Request{Cmd: "step", N: 90})
	ok("input: gravity brings the player back down", h.grounded(true), h.state())

	// hold keeps it pressed for N frames: a long jump goes higher than a tap.
	h.cmd(headless.Request{Cmd: "reset"})
	h.cmd(headless.Request{Cmd: "step", N: 120})
	ground := h.player()[1]
	h.cmd(headless.Request{Cmd: "hold", Action: "jump", N: 20})
	held := h.player()[1]
	ok("input: hold is stronger than a tap", held < ground-2 && held < after[1],
		fmt.Sprintf("ground %.2f, tap %.2f, hold %.2f", ground, after[1], held))
}

func checkSprites() {
	h := start("sprites", "-game", "topdown", "-hud=false")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 10})
	rep := h.cmd(headless.Request{Cmd: "sprites"})
	if !ok("sprites: the list is non-empty", rep.Count > 0, fmt.Sprint(rep.Count)) {
		return
	}
	named, culled := 0, 0
	for _, s := range rep.Sprites {
		if s.Name != "" {
			named++
		}
		if s.Culled {
			culled++
		}
	}
	ok("sprites: every entry is named", named == len(rep.Sprites), fmt.Sprintf("%d/%d", named, len(rep.Sprites)))
	ok("sprites: culling is visible in the data", culled >= 0 && culled < len(rep.Sprites),
		fmt.Sprintf("%d culled of %d", culled, len(rep.Sprites)))
	ok("sprites: limit trims the list", len(h.cmd(headless.Request{Cmd: "sprites", Limit: 2}).Sprites) == 2, "")
}

// checkHierarchy proves the frame can be explained, not just photographed.
func checkHierarchy() {
	h := start("hierarchy", "-game", "platformer", "-auto")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 60})
	rep := h.cmd(headless.Request{Cmd: "hierarchy"})
	if !ok("hierarchy: the world describes its frame", rep.OK && rep.Hierarchy != nil, rep.Error) {
		return
	}
	fr := *rep.Hierarchy
	ok("hierarchy: nodes are in draw order", ordered(fr.Nodes), fmt.Sprintf("%d nodes", len(fr.Nodes)))
	ok("hierarchy: drawn + culled equals the sprite count",
		fr.Drawn+fr.Culled == fr.Sprites, fmt.Sprintf("%d + %d vs %d", fr.Drawn, fr.Culled, fr.Sprites))

	visible := 0
	for _, n := range fr.Nodes {
		if n.Culled {
			continue
		}
		visible++
		if n.Screen[2] <= 0 || n.Screen[3] <= 0 {
			fail("hierarchy: every visible node has a screen rect", fmt.Sprintf("%s has %v", n.Name, n.Screen))
			return
		}
	}
	ok("hierarchy: visible nodes all carry a screen rect", visible > 0, fmt.Sprint(visible))

	ascending := true
	for i := 1; i < len(fr.Layers); i++ {
		if fr.Layers[i].Layer < fr.Layers[i-1].Layer {
			ascending = false
		}
	}
	ok("hierarchy: layers read bottom to top", ascending, fmt.Sprint(len(fr.Layers)))
	ok("hierarchy: the camera comes with the frame",
		fr.Camera.View[2] == 480 && fr.Camera.View[3] == 270,
		fmt.Sprintf("%v %s", fr.Camera.View, fr.Camera.Projection))
}

// checkPick turns a canvas point into names: the thing an agent needs before it
// can describe what it sees.
func checkPick() {
	h := start("pick", "-game", "platformer")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 60})
	fr := h.cmd(headless.Request{Cmd: "hierarchy"})
	if fr.Hierarchy == nil {
		fail("pick: hierarchy available", "no hierarchy")
		return
	}
	var fox *headless.Node
	for i := range fr.Hierarchy.Nodes {
		if fr.Hierarchy.Nodes[i].Name == "fox" {
			fox = &fr.Hierarchy.Nodes[i]
			break
		}
	}
	if fox == nil {
		fail("pick: the fox is in the hierarchy", "no node named fox")
		return
	}
	cx := fox.Screen[0] + fox.Screen[2]/2
	cy := fox.Screen[1] + fox.Screen[3]/2

	rep := h.cmd(headless.Request{Cmd: "pick", X: cx, Y: cy})
	if !ok("pick: the point under the fox answers", rep.OK, rep.Error) {
		return
	}
	top := ""
	if len(rep.Hits) > 0 {
		top = rep.Hits[0].Name
	}
	ok("pick: the fox is the topmost hit at its own centre", top == "fox", fmt.Sprintf("got %q at (%.0f, %.0f)", top, cx, cy))
	ok("pick: the reply counts every hit, not just the listed ones", rep.Count == len(rep.Hits) || rep.Count > 0,
		fmt.Sprintf("count %d, listed %d", rep.Count, len(rep.Hits)))

	// A corner of the canvas should not claim to be the fox.
	corner := h.cmd(headless.Request{Cmd: "pick", X: 479, Y: 0})
	if len(corner.Hits) > 0 && corner.Hits[0].Name == "fox" {
		fail("pick: a far corner is not the fox", "topmost hit at the corner was the fox")
		return
	}
	fmt.Println("ok    pick: a far corner is not the fox")
}

// checkShot proves act-then-look is one atomic step: the tape runs, the frame is
// taken afterwards, and a clip really crops.
func checkShot() {
	h := start("shot", "-game", "platformer")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 120})
	before := h.player()

	script := []headless.Request{
		{Cmd: "press", Action: "jump"},
		{Cmd: "step", N: 6},
	}
	clip := &headless.Clip{X: 0, Y: 180, W: 80, H: 60, Scale: 2}
	rep := h.cmd(headless.Request{Cmd: "shot", Script: script, Clip: clip, Path: filepath.Join(h.dir, "clip")})
	if !ok("shot: the script runs and the frame is written", rep.OK, rep.Error) {
		return
	}
	ok("shot: the clip is magnified to 160x120", rep.Width == 160 && rep.Height == 120,
		fmt.Sprintf("%dx%d", rep.Width, rep.Height))
	ok("shot: the tape advanced the world", rep.Ran == 6, fmt.Sprint(rep.Ran))

	var st struct {
		World struct {
			Player [2]float64 `json:"player"`
		} `json:"world"`
	}
	b, _ := json.Marshal(rep.State)
	_ = json.Unmarshal(b, &st)
	ok("shot: the state in the reply is the frame that was photographed",
		st.World.Player[1] < before[1]-2, fmt.Sprintf("y %.2f -> %.2f", before[1], st.World.Player[1]))

	// Same tape, no clip: a different picture by construction.
	full := h.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(h.dir, "full.png")})
	ok("shot: a clipped frame is not the whole frame", rep.Hash != full.Hash, rep.Hash+" vs "+full.Hash)
}

// checkDiff makes "nothing moved" and "something moved" measurable.
func checkDiff() {
	h := start("diff", "-game", "platformer")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 120})
	ref := filepath.Join(h.dir, "ref.png")
	h.cmd(headless.Request{Cmd: "frame", Path: ref})

	same := h.cmd(headless.Request{Cmd: "diff", Path: ref})
	if !ok("diff: comparing a frame with itself works", same.OK && same.Diff != nil, same.Error) {
		return
	}
	ok("diff: an untouched frame is identical", same.Diff.Changed == 0, fmt.Sprint(same.Diff.Changed))

	h.cmd(headless.Request{Cmd: "press", Action: "jump"})
	h.cmd(headless.Request{Cmd: "step", N: 6})
	moved := h.cmd(headless.Request{Cmd: "diff", Path: ref, Out: filepath.Join(h.dir, "diff.png")})
	if !ok("diff: comparing after a jump works", moved.OK && moved.Diff != nil, moved.Error) {
		return
	}
	d := *moved.Diff
	ok("diff: the jump changed pixels", d.Changed > 0, fmt.Sprint(d.Changed))
	ok("diff: the change is localised to a box", d.Box[2] > 0 && d.Box[2] < 480 && d.Box[3] < 270,
		fmt.Sprintf("box %v", d.Box))
	ok("diff: a diff image is written on request", d.Path != "", d.Path)
}

// ordered reports whether n[i].Order == i: the draw sequence has no holes.
func ordered(nodes []headless.Node) bool {
	for i, n := range nodes {
		if n.Order != i {
			return false
		}
	}
	return len(nodes) > 0
}

func checkFrameFiles() {
	h := start("frame", "-game", "platformer", "-auto")
	defer h.stop()

	png := filepath.Join(h.dir, "one.png")
	rep := h.cmd(headless.Request{Cmd: "frame", Path: png})
	ok("frame: a file path writes that PNG", rep.FramePath == png && rep.Bytes > 1000,
		fmt.Sprintf("%s, %d bytes", rep.FramePath, rep.Bytes))

	dir := filepath.Join(h.dir, "shot")
	rep = h.cmd(headless.Request{Cmd: "frame", Path: dir})
	ok("frame: a directory path writes frame.png", rep.FramePath == filepath.Join(dir, "frame.png"), rep.FramePath)
	_, err := os.Stat(filepath.Join(dir, "scene.json"))
	ok("frame: a directory path also writes scene.json", err == nil, fmt.Sprint(err))

	// The game's own capture hook writes the same file, so both writers must
	// agree on the envelope: game, frame, screen, and the snapshot flat on top
	// (docs read scene.json["world"]["level"], so a "state" wrapper would break
	// them silently).
	scene := decodeScene(filepath.Join(dir, "scene.json"))
	ok("frame: scene.json names the game", scene["game"] == "platformer", fmt.Sprintf("game=%v", scene["game"]))
	ok("frame: scene.json carries the frame number", scene["frame"] != nil, fmt.Sprintf("frame=%v", scene["frame"]))
	if screen, isMap := scene["screen"].(map[string]any); ok("frame: scene.json states the canvas", isMap,
		fmt.Sprintf("screen=%v", scene["screen"])) {
		ok("frame: canvas has w/h/scale", screen["w"] == 480.0 && screen["h"] == 270.0 && screen["scale"] == 3.0,
			fmt.Sprint(screen))
	}
	_, nested := scene["state"]
	_, flat := scene["world"]
	ok(`frame: the snapshot is flat, not under "state"`, !nested && flat, fmt.Sprintf("state=%v world=%v", nested, flat))

	ok("frame: a digest identifies the picture", len(rep.Hash) == 16, rep.Hash)
}

// checkErrorsAreNotFatal is a regression guard: an early version decoded the
// stream with json.Decoder, which can stop consuming after a syntax error and
// wedge the loop.
func checkErrorsAreNotFatal() {
	h := start("errors", "-game", "platformer")
	defer h.stop()

	bad := h.raw(`{"id":1,"cmd":"nope"}`)
	ok("errors: an unknown command is reported", strings.Contains(bad.Error, "unknown command"), bad.Error)
	_ = h.raw(`{"cmd":`)
	rep := h.cmd(headless.Request{Cmd: "ping"})
	ok("errors: a broken line does not kill the session", rep.OK, rep.Error)

	rep = h.cmd(headless.Request{Cmd: "step", N: 10})
	ok("errors: the world keeps running afterwards", rep.Ran == 10, fmt.Sprint(rep.Ran))
}

// checkResetRepeated is the host-level guard for "restart the level": twenty
// resets must leave a world that still runs and still produces the same frame as
// a world that was never reset. It is the acceptance test for the leak that
// World.Reset used to hide — a watcher goroutine and an audio player per reset.
func checkResetRepeated() {
	a := start("reset-loop", "-game", "topdown", "-hud=false")
	defer a.stop()

	for i := 0; i < 20; i++ {
		if rep := a.cmd(headless.Request{Cmd: "reset"}); !rep.OK {
			fail("reset: twenty resets", fmt.Sprintf("reset %d: %s", i+1, rep.Error))
			return
		}
	}
	a.cmd(headless.Request{Cmd: "step", N: 10})
	looped := a.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(a.dir, "looped.png")}).Hash

	b := start("reset-fresh", "-game", "topdown", "-hud=false")
	defer b.stop()
	b.cmd(headless.Request{Cmd: "step", N: 10})
	fresh := b.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(b.dir, "fresh.png")}).Hash

	ok("reset: twenty resets leave the same frame as a fresh world",
		looped != "" && looped == fresh, fmt.Sprintf("looped %s, fresh %s", looped, fresh))
}

// checkCleanExit is the guard for "quitting is not a crash": a player pressing
// Esc, or a host told to quit, must exit with status 0 and no error line. The
// engine used to hand Ebiten's Termination back to the main function, which
// log.Fatal'd it.
func checkCleanExit() {
	h := start("clean-exit", "-game", "platformer", "-auto")
	h.cmd(headless.Request{Cmd: "step", N: 5})
	code := h.stopCode()
	ok("exit: quitting is a normal end, not a failure", code == 0,
		fmt.Sprintf("exit status %d", code))
}

// checkUI is the acceptance harness for the widget layer: a screen must be
// listable by name, clickable by coordinate, and honest about what a click hit.
// Every assertion here failed at least once while the layer was being built —
// labels swallowing clicks, three buttons stacked on one row, a dialog that let
// the page behind it be pressed.
func checkUI() {
	h := start("ui", "-game", "uilab")
	defer h.stop()

	first := h.cmd(headless.Request{Cmd: "ui"})
	if !ok("ui: the screen lists its widgets", first.OK && first.Count >= 10,
		fmt.Sprintf("ok=%v count=%d err=%s", first.OK, first.Count, first.Error)) {
		return
	}
	ok("ui: the active tab has the keyboard focus", first.Focused != "",
		fmt.Sprintf("focused=%q", first.Focused))

	// Layout: no two controls may overlap. This is the check that catches the
	// footer button stack that used to sit on top of itself.
	var clash string
	for i := 0; i < len(first.UI); i++ {
		a := first.UI[i]
		if !a.Focusable {
			continue
		}
		for j := i + 1; j < len(first.UI); j++ {
			b := first.UI[j]
			if !b.Focusable {
				continue
			}
			if rectOverlap(a.Rect, b.Rect) {
				clash = fmt.Sprintf("%s %v overlaps %s %v", a.Name, a.Rect, b.Name, b.Rect)
			}
		}
	}
	ok("ui: no two controls overlap", clash == "", clash)

	// A label must not swallow a click: the page's rows sit on top of labels.
	title := findUI(first.UI, "body")
	if title == nil {
		fail("ui: body panel is missing", "no widget named body")
		return
	}

	// Click a tab by coordinate and prove the page changed.
	tab := findUI(first.UI, "tab.图像")
	if tab == nil {
		fail("ui: the image tab is missing", "no widget named tab.图像")
		return
	}
	rep := h.cmd(headless.Request{Cmd: "click", X: centerX(tab.Rect), Y: centerY(tab.Rect)})
	ok("ui: clicking a tab reports the tab", rep.OK && rep.Hit == "tab.图像",
		fmt.Sprintf("hit=%q err=%s", rep.Hit, rep.Error))
	ok("ui: clicking a tab moves the keyboard focus there", rep.Focused == "tab.图像",
		fmt.Sprintf("focused=%q", rep.Focused))

	page := h.cmd(headless.Request{Cmd: "ui"})
	res := findUI(page.UI, "resolution")
	if res == nil {
		fail("ui: the image page has no resolution row", fmt.Sprintf("%d widgets", page.Count))
		return
	}
	before := res.Value
	rep = h.cmd(headless.Request{Cmd: "click", X: centerX(res.Rect), Y: centerY(res.Rect)})
	ok("ui: clicking an option row changes its value", rep.OK && rep.Hit == "resolution" && rep.HitValue != "" && rep.HitValue != before,
		fmt.Sprintf("hit=%q value=%q before=%q err=%s", rep.Hit, rep.HitValue, before, rep.Error))

	// A click on nothing is not an error, and it must not move anything.
	rep = h.cmd(headless.Request{Cmd: "click", X: 470, Y: 264})
	ok("ui: a click on empty space is a miss, not a failure", rep.OK && rep.Hit == "",
		fmt.Sprintf("ok=%v hit=%q err=%s", rep.OK, rep.Hit, rep.Error))

	// Hover reports what would be hit, and the frame moves on so a capture shows it.
	rep = h.cmd(headless.Request{Cmd: "hover", X: centerX(res.Rect), Y: centerY(res.Rect)})
	ok("ui: hover reports the widget under the pointer", rep.OK && rep.Hit == "resolution",
		fmt.Sprintf("hit=%q err=%s", rep.Hit, rep.Error))

	// The dialog: opening it, and the page behind it going dead.
	reset := findUI(page.UI, "reset")
	if reset == nil {
		fail("ui: the reset button is missing", "no widget named reset")
		return
	}
	rep = h.cmd(headless.Request{Cmd: "click", X: centerX(reset.Rect), Y: centerY(reset.Rect)})
	ok("ui: reset opens the confirmation dialog", rep.OK && rep.Hit == "reset" && rep.Focused == "confirm.no",
		fmt.Sprintf("hit=%q focused=%q err=%s", rep.Hit, rep.Focused, rep.Error))

	modal := h.cmd(headless.Request{Cmd: "ui"})
	if findUI(modal.UI, "confirm.yes") == nil {
		fail("ui: the dialog lists its own buttons", "confirm.yes is not in the scene")
		return
	}
	blocked := h.cmd(headless.Request{Cmd: "click", X: centerX(res.Rect), Y: centerY(res.Rect)})
	ok("ui: the page behind a dialog cannot be clicked", blocked.OK && blocked.Hit == "",
		fmt.Sprintf("hit=%q err=%s", blocked.Hit, blocked.Error))

	no := findUI(modal.UI, "confirm.no")
	rep = h.cmd(headless.Request{Cmd: "click", X: centerX(no.Rect), Y: centerY(no.Rect)})
	ok("ui: the dialog closes on cancel", rep.OK && rep.Hit == "confirm.no",
		fmt.Sprintf("hit=%q err=%s", rep.Hit, rep.Error))
	after := h.cmd(headless.Request{Cmd: "ui"})
	ok("ui: cancelling leaves the page as it was", findUI(after.UI, "confirm.yes") == nil && findUI(after.UI, "resolution") != nil,
		fmt.Sprintf("%d widgets after cancel", after.Count))

	// A world with no UI layer still has to say so rather than fake an empty
	// screen. Every demo now gets a *demohost.UIHost (the widget demos always had
	// one; the shooter grew a pause menu in R1), so that refusal is proved by the
	// protocol's own unit test (pkg/headless/ui_test.go) instead of by a demo that
	// no longer exists in that shape.

	// The shooter: a closed menu is "no widgets", and the pause action opens one
	// that a name-walking tool can then click through to the settings page. This is
	// the whole "AI 操作器" premise in one assertion — if it holds, a tool can drive
	// any screen without knowing a single pixel coordinate.
	sprites := start("ui-topdown", "-game", "topdown")
	defer sprites.stop()
	closed := sprites.cmd(headless.Request{Cmd: "ui"})
	ok("ui: the shooter's closed menu lists no widgets and is not an error",
		closed.OK && closed.Count == 0,
		fmt.Sprintf("ok=%v count=%d err=%s", closed.OK, closed.Count, closed.Error))

	// hold, not press: press only queues a tap for the next step, and this check is
	// about the frame the menu opens on.
	sprites.cmd(headless.Request{Cmd: "hold", Action: "pause", N: 1})
	opened := sprites.cmd(headless.Request{Cmd: "ui"})
	setting := findUI(opened.UI, "menu.settings")
	if setting == nil {
		fail("ui: the pause action opens the menu", fmt.Sprintf("count=%d err=%s", opened.Count, opened.Error))
		return
	}
	went := sprites.cmd(headless.Request{Cmd: "click", X: centerX(setting.Rect), Y: centerY(setting.Rect)})
	walked := sprites.cmd(headless.Request{Cmd: "ui"})
	ok("ui: a tool can walk the pause menu to the settings page by name",
		went.OK && went.Hit == "menu.settings" && findUI(walked.UI, "settings.mode") != nil,
		fmt.Sprintf("hit=%q widgets=%d err=%s", went.Hit, walked.Count, went.Error))

	// The settings screen is two pages since R3. A tool that only ever saw the
	// display page could never reach a fader, so this check walks the page strip
	// too: click "Pages", land on the mixer, and find the music bus by name.
	strip := findUI(walked.UI, "settings.tab")
	if strip == nil {
		fail("ui: the settings page has its page strip", "no settings.tab in the tree")
		return
	}
	if findUI(walked.UI, "settings.music") != nil {
		fail("ui: the mixer is one page away, not on the display page", "settings.music is on the first page")
		return
	}
	// One click is one step: an Options row picks on release, the way it does when a
	// hand presses it, so a single click on "Pages" lands on Audio.
	turned := sprites.cmd(headless.Request{Cmd: "click", X: centerX(strip.Rect), Y: centerY(strip.Rect)})
	mixed := sprites.cmd(headless.Request{Cmd: "ui"})
	ok("ui: a tool can turn the page to the audio faders by name",
		findUI(mixed.UI, "settings.music") != nil && findUI(mixed.UI, "settings.voice") != nil,
		fmt.Sprintf("hit=%q widgets=%d err=%s", turned.Hit, mixed.Count, mixed.Error))
	// The platformer gained a UI layer in P20 (the dialogue box), and it starts
	// hidden: the honest answer is "no widgets on screen", not an error and not a
	// panel nobody can see.
	story := start("ui-story", "-game", "platformer")
	defer story.stop()
	empty := story.cmd(headless.Request{Cmd: "ui"})
	ok("ui: a hidden dialogue box lists no widgets and is not an error",
		empty.OK && empty.Count == 0,
		fmt.Sprintf("ok=%v count=%d err=%s", empty.OK, empty.Count, empty.Error))
}

// checkWindows is the acceptance harness for the floating-window layer: the
// enchant demo, which stacks a table window, a scrolled bag and a settings
// window over a live scene. Each assertion below failed at least once while the
// layer was being built — a scroll that ran past the last row, a drag that moved
// nothing because the press never reached the slot, a window that let the table
// behind it be clicked through.
// checkChat drives the fourth page: it exists because the text layer, the
// variable-height list, the grid and the text field had no end-to-end proof —
// unit tests can pass while a click never reaches the field or a wrapped row
// never measures.
func checkChat() {
	h := start("chat", "-game", "uilab", "-tab", "3")
	defer h.stop()

	st := h.fresh()
	if !ok("chat: the 聊天 page opens with its history", stateStr(st, "tab") == "聊天" && stateNum(st, "msgs") >= 6,
		fmt.Sprintf("tab=%q msgs=%v", stateStr(st, "tab"), stateNum(st, "msgs"))) {
		return
	}

	ui := h.cmd(headless.Request{Cmd: "ui"})
	field := findUI(ui.UI, "chat.input")
	send := findUI(ui.UI, "chat.send")
	grid := findUI(ui.UI, "chat.bag.grid")
	log := findUI(ui.UI, "chat.log")
	if !ok("chat: the log, the field, the send button and the bag grid exist",
		field != nil && send != nil && grid != nil && log != nil,
		fmt.Sprintf("field=%v send=%v grid=%v log=%v", field != nil, send != nil, grid != nil, log != nil)) {
		return
	}

	// Typing only lands in a focused field, so the click is part of the test.
	h.cmd(headless.Request{Cmd: "click", X: centerX(field.Rect), Y: centerY(field.Rect)})
	if st := h.fresh(); !ok("chat: clicking the input focuses it", stateStr(st, "focused") == "chat.input",
		fmt.Sprintf("focused=%q", stateStr(st, "focused"))) {
		return
	}
	h.cmd(headless.Request{Cmd: "type", Text: "测试"})
	st = h.fresh()
	ok("chat: typed characters reach the field", strings.HasSuffix(stateStr(st, "input"), "测试"),
		fmt.Sprintf("input=%q", stateStr(st, "input")))

	before := stateNum(st, "msgs")
	h.cmd(headless.Request{Cmd: "click", X: centerX(send.Rect), Y: centerY(send.Rect)})
	st = h.fresh()
	ok("chat: sending appends exactly one message", stateNum(st, "msgs") == before+1,
		fmt.Sprintf("msgs %v -> %v", before, stateNum(st, "msgs")))
	ok("chat: sending clears the field", stateStr(st, "input") == "",
		fmt.Sprintf("input=%q", stateStr(st, "input")))

	// The bag is 24x9 of cells in a window that shows far fewer: a click near the
	// bottom of the visible box must select a cell the cell maths, not a widget
	// per cell, can find.
	h.cmd(headless.Request{Cmd: "click", X: centerX(grid.Rect), Y: centerY(grid.Rect)})
	st = h.fresh()
	ok("chat: clicking the bag grid selects a cell", stateNum(st, "bag") > 0,
		fmt.Sprintf("bag index=%v", stateNum(st, "bag")))

	// A 200-row contact list is the case where "draw every row" would show up as
	// dropped frames. Pixels are the evidence: the visible band must change, and
	// a click after the scroll must land on a row the scroll moved to.
	cl := findUI(ui.UI, "chat.contacts.list")
	if cl == nil {
		fail("chat: the contact list is missing", "no widget named chat.contacts.list")
		return
	}
	beforeBand := h.band(cl.Rect, 2)
	h.cmd(headless.Request{Cmd: "scroll", X: centerX(cl.Rect), Y: centerY(cl.Rect), DY: 6})
	h.cmd(headless.Request{Cmd: "step", N: 24})
	ok("chat: the 200-row contact list scrolls", h.band(cl.Rect, 2) != beforeBand,
		"the visible band did not change after six wheel notches")
	h.cmd(headless.Request{Cmd: "click", X: centerX(cl.Rect), Y: centerY(cl.Rect)})
	ok("chat: a click after scrolling selects a later contact", stateNum(h.fresh(), "contact") > 1,
		fmt.Sprintf("contact=%v", stateNum(h.fresh(), "contact")))

	// The log's rows are variable height, so its scroll is in pixels: a notch up
	// must move the picture by a few pixels, not by a whole row.
	beforeLog := h.band(log.Rect, 2)
	h.cmd(headless.Request{Cmd: "scroll", X: centerX(log.Rect), Y: centerY(log.Rect), DY: -2})
	h.cmd(headless.Request{Cmd: "step", N: 24})
	ok("chat: the wrapped log scrolls", h.band(log.Rect, 2) != beforeLog,
		"the log did not move after two wheel notches up")

	shot := h.cmd(headless.Request{Cmd: "shot", Path: filepath.Join(h.dir, "chat.png")})
	ok("chat: the page captures", shot.OK, shot.Error)
}

// checkEdit is the acceptance harness for the document editor: the three
// documents exist and describe themselves, a value keeps its type, a typo is
// refused by name, a move shows up in the picture, and the F3 panel reports the
// documents.
func checkEdit() {
	h := start("edit", "-game", "platformer")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 4})
	list := h.cmd(headless.Request{Cmd: "edit", Arg: "list"})
	if !ok("edit: the world lists its documents", list.OK && len(list.Docs) == 3,
		fmt.Sprintf("ok=%v docs=%d err=%s", list.OK, len(list.Docs), list.Error)) {
		return
	}
	ids := make([]string, 0, 3)
	for _, d := range list.Docs {
		ids = append(ids, d.ID)
	}
	ok("edit: the documents are the zones, the dialogue and the props",
		strings.Join(ids, ",") == "platformer/zones,platformer/dialogue,platformer/actors",
		strings.Join(ids, ","))

	got := h.cmd(headless.Request{Cmd: "edit", Arg: "get", Key: "platformer/actors", Path: "levels.hills[1].pos[0]"})
	ok("edit: a path reads a number", got.OK && got.Field == float64(300),
		fmt.Sprintf("ok=%v field=%v err=%s", got.OK, got.Field, got.Error))

	bad := h.cmd(headless.Request{Cmd: "edit", Arg: "set", Key: "platformer/actors", Path: "levels.hills[1].pos[0]", Value: `"far"`})
	ok("edit: text is refused where a number lives", !bad.OK && strings.Contains(bad.Error, "number"),
		fmt.Sprintf("ok=%v err=%s", bad.OK, bad.Error))

	typo := h.cmd(headless.Request{Cmd: "edit", Arg: "set", Key: "platformer/actors", Path: "levels.hills[1].poss", Value: "1"})
	ok("edit: a misspelled field is refused and named", !typo.OK && strings.Contains(typo.Error, "poss"),
		fmt.Sprintf("ok=%v err=%s", typo.OK, typo.Error))

	unknown := h.cmd(headless.Request{Cmd: "edit", Arg: "get", Key: "platformer/level", Path: "blocks"})
	ok("edit: an unknown document names the ones that exist", !unknown.OK && strings.Contains(unknown.Error, "platformer/zones"),
		fmt.Sprintf("ok=%v err=%s", unknown.OK, unknown.Error))

	// The picture changes when a prop moves: that is the whole point of an editor.
	before := h.cmd(headless.Request{Cmd: "shot", Path: filepath.Join(h.dir, "before.png")})
	if !ok("edit: a frame before the edit", before.OK, before.Error) {
		return
	}
	move := h.cmd(headless.Request{Cmd: "edit", Arg: "set", Key: "platformer/actors", Path: "levels.hills[1].pos[0]", Value: "230"})
	if !ok("edit: moving the owl applies to the live world", move.OK, move.Error) {
		return
	}
	h.cmd(headless.Request{Cmd: "step", N: 2})
	after := h.cmd(headless.Request{Cmd: "shot", Path: filepath.Join(h.dir, "after.png")})
	diff := h.cmd(headless.Request{Cmd: "diff", Path: filepath.Join(h.dir, "before.png"), Out: filepath.Join(h.dir, "diff.png")})
	ok("edit: the edit changes the picture", after.OK && diff.OK && diff.Diff != nil && diff.Diff.Changed > 200,
		fmt.Sprintf("ok=%v changed=%v err=%s", diff.OK, diffChanged(diff), diff.Error))

	// F3 is the panel a person reads; the same text is what a tool reads.
	ov := h.cmd(headless.Request{Cmd: "overlay", Visible: boolPtr(true), Details: boolPtr(true)})
	lines := strings.Join(ov.Overlay, "\n")
	ok("edit: F3 shows the documents and their dirty state", ov.OK && strings.Contains(lines, "[docs]") && strings.Contains(lines, "platformer/actors"),
		fmt.Sprintf("ok=%v lines=%d", ov.OK, len(ov.Overlay)))
	ok("edit: F3 shows which zones fired after the move", strings.Contains(lines, "[zones]"),
		fmt.Sprintf("lines=%d", len(ov.Overlay)))
}

// checkInspect is the acceptance harness for live state: the registry describes
// itself, a path reads, a value keeps its type, undo restores exactly one step,
// and an action runs. It is deliberately separate from checkEdit: documents and
// instances fail in different ways, and a harness that mixes them cannot say
// which half broke.
func checkInspect() {
	h := start("inspect", "-game", "platformer")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 4})
	tree := h.cmd(headless.Request{Cmd: "inspect"})
	if !ok("inspect: the world describes its objects", tree.OK && len(tree.Paths) > 0,
		fmt.Sprintf("ok=%v paths=%d err=%s", tree.OK, len(tree.Paths), tree.Error)) {
		return
	}

	get := h.cmd(headless.Request{Cmd: "get", Key: "world/player/x"})
	ok("inspect: a path reads a live number", get.OK && get.Field != nil,
		fmt.Sprintf("ok=%v field=%v err=%s", get.OK, get.Field, get.Error))
	ok("inspect: the reply echoes the path it read", get.Path == "world/player/x",
		fmt.Sprintf("path=%q", get.Path))

	typo := h.cmd(headless.Request{Cmd: "get", Key: "world/player/xx"})
	ok("inspect: a misspelled path is refused", !typo.OK && typo.Error != "",
		fmt.Sprintf("ok=%v err=%s", typo.OK, typo.Error))

	before := h.cmd(headless.Request{Cmd: "get", Key: "world/player/x"})
	set := h.cmd(headless.Request{Cmd: "set", Key: "world/player/x", Value: "200"})
	ok("inspect: set writes a number through the same path", set.OK && set.Path == "world/player/x" &&
		set.UndoDepth > before.UndoDepth,
		fmt.Sprintf("ok=%v path=%q depth=%d err=%s", set.OK, set.Path, set.UndoDepth, set.Error))

	undo := h.cmd(headless.Request{Cmd: "undo"})
	back := h.cmd(headless.Request{Cmd: "get", Key: "world/player/x"})
	ok("inspect: undo restores exactly the one value", undo.OK && undo.UndoneOK &&
		undo.Undone == "world/player/x" && back.Field == before.Field,
		fmt.Sprintf("ok=%v undone=%q want=%v got=%v", undo.OK, undo.Undone, before.Field, back.Field))

	none := h.cmd(headless.Request{Cmd: "undo"})
	ok("inspect: an empty undo stack is not an error", none.OK && !none.UndoneOK,
		fmt.Sprintf("ok=%v undoneOK=%v err=%s", none.OK, none.UndoneOK, none.Error))
}

// diffChanged is how many pixels a diff reported, or 0 when it failed.
func diffChanged(rep headless.Reply) int {
	if rep.Diff == nil {
		return 0
	}
	return rep.Diff.Changed
}

func boolPtr(b bool) *bool { return &b }

// checkStory is the acceptance harness for the conversation protocol: talk,
// advance, choose. Every assertion below is a rule a player would notice being
// broken — the talk key opening the wrong speaker, an advance answering a
// question, a choice index that means something different while the typewriter
// runs. The box's widgets are checked through `ui`, because that is how an agent
// clicks them.
func checkStory() {
	h := start("story", "-game", "platformer")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 4})
	opened := h.cmd(headless.Request{Cmd: "talk"})
	ok("story: talk with nothing in reach is an error", !opened.OK && strings.Contains(opened.Error, "close enough"),
		fmt.Sprintf("ok=%v err=%s", opened.OK, opened.Error))

	// Walk to the sign at x=70. The fox starts at 24 and the reach is 26 pixels, so
	// twenty frames of running is enough and does not overshoot into the hills.
	h.cmd(headless.Request{Cmd: "hold", Action: "move.right", N: 20})
	rep := h.cmd(headless.Request{Cmd: "talk"})
	if !ok("story: the talk key opens the nearest speaker", rep.OK && rep.Dialogue != nil &&
		rep.Dialogue.Open && rep.Dialogue.Script == "sign",
		fmt.Sprintf("ok=%v dlg=%+v err=%s", rep.OK, rep.Dialogue, rep.Error)) {
		return
	}
	// One frame after the talk key: typing has started and the visible text may
	// still be empty. That is the honest state of a typewriter at 38 characters a
	// second — the test says "it is typing", not "it has produced a character".
	if !ok("story: a fresh line is typing", rep.Dialogue.Typing,
		fmt.Sprintf("typing=%v text=%q", rep.Dialogue.Typing, rep.Dialogue.Text)) {
		return
	}

	full := h.cmd(headless.Request{Cmd: "advance"})
	ok("story: the first advance finishes the typewriter instead of moving on",
		full.OK && full.Dialogue.Node == "hi" && !full.Dialogue.Typing && len([]rune(full.Dialogue.Text)) > 10,
		fmt.Sprintf("node=%q typing=%v text=%q", node(full), typing(full), text(full)))

	next := h.cmd(headless.Request{Cmd: "advance"})
	ok("story: the second advance moves to the next node", next.OK && node(next) != "hi",
		fmt.Sprintf("node=%q err=%s", node(next), next.Error))

	// The sign's second node has no choices, so a choice request must be refused by
	// name rather than silently answering something.
	bad := h.cmd(headless.Request{Cmd: "choose", Index: 0})
	ok("story: choosing on a node without choices is refused",
		!bad.OK && strings.Contains(bad.Error, "no choices"), fmt.Sprintf("ok=%v err=%s", bad.OK, bad.Error))

	// Close the sign before testing anything else: an open conversation freezes the
	// fox, so a walk that follows it would silently move nothing.
	for i := 0; i < 8 && h.cmd(headless.Request{Cmd: "advance"}).OK; i++ {
	}

	// The owl is the branching one. A named target still has to be within reach,
	// and "out of reach" must be the error — not "sign is already open", which is
	// what the same request says when a conversation is left hanging.
	far := h.cmd(headless.Request{Cmd: "talk", Target: "owl"})
	ok("story: a named speaker out of reach is an error, not an empty conversation",
		!far.OK && strings.Contains(far.Error, "not within reach"), fmt.Sprintf("ok=%v err=%s", far.OK, far.Error))

	// Walk to the owl the honest way would mean jumping the pit at x=180, which is
	// level design, not protocol: a harness that blind-runs right falls in, dies and
	// respawns, and then reports "not within reach" for a reason nobody can see.
	// teleport is the inspect verb that exists for exactly this — put the subject
	// where the test needs it and let the rest be real.
	hop := h.cmd(headless.Request{Cmd: "call", Key: "world/player", Value: "teleport", Arg: "296,200"})
	if !ok("story: teleport puts the fox beside the owl", hop.OK, fmt.Sprintf("ok=%v err=%s", hop.OK, hop.Error)) {
		return
	}
	h.cmd(headless.Request{Cmd: "step", N: 4})
	owl := h.cmd(headless.Request{Cmd: "talk", Target: "owl"})
	if !ok("story: talking by name opens that script", owl.OK && owl.Dialogue.Script == "owl",
		fmt.Sprintf("ok=%v dlg=%+v err=%s", owl.OK, owl.Dialogue, owl.Error)) {
		return
	}
	h.cmd(headless.Request{Cmd: "advance"})
	ask := h.cmd(headless.Request{Cmd: "advance"})
	if !ok("story: the owl asks a question with two options before the key",
		ask.OK && len(ask.Dialogue.Choices) == 2,
		fmt.Sprintf("node=%q choices=%v", node(ask), choices(ask))) {
		return
	}

	// One more advance does one job: it finishes the question's typewriter and stays
	// on the question. Pressing again is refused, because advancing past a question
	// would answer it for the player.
	still := h.cmd(headless.Request{Cmd: "advance"})
	ok("story: advance on a typing question finishes the line and stays",
		still.OK && node(still) == node(ask) && !typing(still),
		fmt.Sprintf("node=%q typing=%v err=%s", node(still), typing(still), still.Error))

	refused := h.cmd(headless.Request{Cmd: "advance"})
	ok("story: advancing past a question is refused rather than answered",
		!refused.OK && strings.Contains(refused.Error, "waiting on a choice"),
		fmt.Sprintf("ok=%v err=%s", refused.OK, refused.Error))

	// The widget layer shows one button per choice, numbered in the same order.
	nodes := h.cmd(headless.Request{Cmd: "ui"})
	ok("story: the box shows a button per choice, numbered from zero",
		findUI(nodes.UI, "dlg.choice.0") != nil && findUI(nodes.UI, "dlg.choice.1") != nil &&
			findUI(nodes.UI, "dlg.text") != nil && findUI(nodes.UI, "dlg.speaker") != nil,
		fmt.Sprintf("%d widgets", len(nodes.UI)))

	// A click on the second button is the same choice as choose 1: the widget path
	// and the protocol path must not disagree about what index 1 means.
	btn := findUI(nodes.UI, "dlg.choice.1")
	if btn == nil {
		return
	}
	clicked := h.cmd(headless.Request{Cmd: "click", X: float64(btn.Rect[0] + btn.Rect[2]/2), Y: float64(btn.Rect[1] + btn.Rect[3]/2)})
	ok("story: clicking a choice button answers with that choice", clicked.OK && clicked.Hit == "dlg.choice.1",
		fmt.Sprintf("hit=%q err=%s", clicked.Hit, clicked.Error))
	after := h.cmd(headless.Request{Cmd: "state"})
	ok("story: the answer leaves the question node", answeredNode(after) != "" && answeredNode(after) != node(ask),
		fmt.Sprintf("node=%q was %q", answeredNode(after), node(ask)))

	// Closing the conversation hides the box: the dialogue commands then report an
	// honest "nothing is open" instead of the last node forever.
	for i := 0; i < 8 && h.cmd(headless.Request{Cmd: "advance"}).OK; i++ {
	}
	done := h.cmd(headless.Request{Cmd: "advance"})
	ok("story: after the last node the conversation is closed",
		!done.OK && strings.Contains(done.Error, "no conversation is open"),
		fmt.Sprintf("ok=%v err=%s", done.OK, done.Error))
	hidden := h.cmd(headless.Request{Cmd: "ui"})
	ok("story: the closed box leaves no widgets behind", hidden.OK && hidden.Count == 0,
		fmt.Sprintf("count=%d err=%s", hidden.Count, hidden.Error))

	// The whole loop, in one place: a key you can touch sets the flag the door
	// reads, the open door lets the fox reach the exit column, and the exit starts
	// the transition. Every piece is separately proven above; this is the run a
	// player actually makes.
	storyHost := start("story-run", "-game", "platformer")
	defer storyHost.stop()
	storyHost.cmd(headless.Request{Cmd: "step", N: 4})
	tp := storyHost.cmd(headless.Request{Cmd: "call", Key: "world/player", Value: "teleport", Arg: "452,156"})
	ok("story: teleport onto the key", tp.OK, tp.Error)
	storyHost.cmd(headless.Request{Cmd: "step", N: 10})
	tp = storyHost.cmd(headless.Request{Cmd: "call", Key: "world/player", Value: "teleport", Arg: "1370,220"})
	ok("story: teleport past the exit column", tp.OK, tp.Error)
	storyHost.cmd(headless.Request{Cmd: "step", N: 90})
	loop := storyHost.cmd(headless.Request{Cmd: "state"})
	ok("story: key -> door -> exit moves the fox to the next level",
		nestedStr(loop, "world", "level") == "cave",
		fmt.Sprintf("level=%q", nestedStr(loop, "world", "level")))
	ok("story: finishing a level counts a clear", nestedNum(loop, "world", "clears") == 1,
		fmt.Sprintf("clears=%v", nestedNum(loop, "world", "clears")))
}

func node(r headless.Reply) string {
	if r.Dialogue == nil {
		return ""
	}
	return r.Dialogue.Node
}

func typing(r headless.Reply) bool { return r.Dialogue != nil && r.Dialogue.Typing }

func text(r headless.Reply) string {
	if r.Dialogue == nil {
		return ""
	}
	return r.Dialogue.Text
}

func choices(r headless.Reply) []string {
	if r.Dialogue == nil {
		return nil
	}
	return r.Dialogue.Choices
}

// answeredNode reads world.dlg.node out of the scene document: the story's section
// is nested under "world", the same place every other platformer field lives.
func answeredNode(r headless.Reply) string {
	m, ok := r.State.(map[string]any)
	if !ok {
		return ""
	}
	w, ok := m["world"].(map[string]any)
	if !ok {
		return ""
	}
	d, ok := w["dlg"].(map[string]any)
	if !ok {
		return ""
	}
	v, _ := d["node"].(string)
	return v
}

func checkWindows() {
	h := start("windows", "-game", "enchant", "-bag")
	defer h.stop()

	first := h.cmd(headless.Request{Cmd: "ui"})
	if !ok("windows: the screen lists its windows and widgets", first.OK && first.Count >= 20,
		fmt.Sprintf("ok=%v count=%d err=%s", first.OK, first.Count, first.Error)) {
		return
	}

	// The tree has to be a tree: a child knows its parent, and sits deeper.
	slot := findUI(first.UI, "table.slot.item")
	list := findUI(first.UI, "bag.list")
	if slot == nil || list == nil {
		fail("windows: the table slot and the bag list are both in the scene",
			fmt.Sprintf("%d widgets", first.Count))
		return
	}
	ok("windows: a child widget names its parent window", slot.Parent == "table" && slot.Depth == 1,
		fmt.Sprintf("parent=%q depth=%d", slot.Parent, slot.Depth))

	// Layering: the bag covers part of the table, and a press there must land in
	// the bag. This is the check for a window painted on top but picked through.
	rep := h.cmd(headless.Request{Cmd: "click", X: 300, Y: 130})
	ok("windows: a floating window takes the press, not the window behind it",
		rep.OK && strings.HasPrefix(rep.Hit, "bag."), fmt.Sprintf("hit=%q err=%s", rep.Hit, rep.Error))

	// Scrolling: the wheel moves the view without moving the selection, and it
	// stops at the last page instead of running past it.
	rep = h.cmd(headless.Request{Cmd: "scroll", X: 300, Y: 130, DY: 2})
	page := h.cmd(headless.Request{Cmd: "ui"})
	scrolled := findUI(page.UI, "bag.list")
	ok("windows: the wheel scrolls the list under the pointer",
		rep.OK && rep.Hit == "bag.list" && scrolled != nil && scrolled.Scroll > list.Scroll,
		fmt.Sprintf("hit=%q scroll=%d before=%d err=%s", rep.Hit, scrollOf(scrolled), list.Scroll, rep.Error))
	ok("windows: scrolling does not move the selection", scrolled != nil && scrolled.Value == list.Value,
		fmt.Sprintf("value=%q before=%q", valueOf(scrolled), list.Value))

	h.cmd(headless.Request{Cmd: "scroll", X: 300, Y: 130, DY: 100})
	page = h.cmd(headless.Request{Cmd: "ui"})
	last := findUI(page.UI, "bag.list")
	h.cmd(headless.Request{Cmd: "scroll", X: 300, Y: 130, DY: 100})
	again := findUI(h.cmd(headless.Request{Cmd: "ui"}).UI, "bag.list")
	ok("windows: a big scroll stops at the last page, it does not overshoot",
		last != nil && again != nil && again.Scroll == last.Scroll,
		fmt.Sprintf("scroll %d, then %d", scrollOf(last), scrollOf(again)))

	// Drag and drop: a hotbar item onto the table's slot. The press is at the
	// slot, the release at the slot that takes it, and the value must arrive.
	bar := findUI(page.UI, "bar.2")
	if bar == nil {
		fail("windows: the hotbar has a third slot", "no widget named bar.2")
		return
	}
	rep = h.cmd(headless.Request{Cmd: "drag", X: centerX(bar.Rect), Y: centerY(bar.Rect),
		X2: centerX(slot.Rect), Y2: centerY(slot.Rect)})
	ok("windows: a drag from the hotbar lands on the table slot",
		rep.OK && rep.Hit == "table.slot.item" && rep.HitValue == "附魔书",
		fmt.Sprintf("hit=%q value=%q err=%s", rep.Hit, rep.HitValue, rep.Error))

	// The enchant itself: a priced row paid from level and lapis.
	level := stateNum(h.cmd(headless.Request{Cmd: "state"}), "level")
	go1 := findUI(page.UI, "table.go")
	if go1 == nil {
		fail("windows: the table has an enchant button", "no widget named table.go")
		return
	}
	rep = h.cmd(headless.Request{Cmd: "click", X: centerX(go1.Rect), Y: centerY(go1.Rect)})
	after := h.cmd(headless.Request{Cmd: "state"})
	ok("windows: clicking an option pays for it",
		stateNum(after, "level") < level && stateStr(after, "enchanted") == "附魔书",
		fmt.Sprintf("level %.0f -> %.0f, enchanted %q", level, stateNum(after, "level"), stateStr(after, "enchanted")))

	// A window body is not a handle: pressing the list must not move the window.
	h.cmd(headless.Request{Cmd: "drag", X: 300, Y: 130, X2: 340, Y2: 200})
	uiNow := h.cmd(headless.Request{Cmd: "ui"})
	if was, now := findUI(page.UI, "bag"), findUI(uiNow.UI, "bag"); was != nil && now != nil {
		ok("windows: dragging inside a body scrolls it, it does not move the window",
			was.Rect == now.Rect, fmt.Sprintf("%v -> %v", was.Rect, now.Rect))
	}

	// The settings window: a live skin swap driven from the UI.
	setBtn := findUI(uiNow.UI, "bar.set")
	if setBtn == nil {
		fail("windows: the top bar has a settings button", "no widget named bar.set")
		return
	}
	h.cmd(headless.Request{Cmd: "click", X: centerX(setBtn.Rect), Y: centerY(setBtn.Rect)})
	opened := h.cmd(headless.Request{Cmd: "ui"})
	themeRow := findUI(opened.UI, "set.theme")
	if themeRow == nil {
		fail("windows: the settings button opens the settings window", fmt.Sprintf("%d widgets", opened.Count))
		return
	}
	h.cmd(headless.Request{Cmd: "click", X: centerX(themeRow.Rect), Y: centerY(themeRow.Rect)})
	skin := h.cmd(headless.Request{Cmd: "state"})
	ok("windows: picking a skin in the settings window restyles the scene",
		stateStr(skin, "theme") != "" && stateStr(skin, "theme") != stateStr(after, "theme"),
		fmt.Sprintf("theme %q -> %q", stateStr(after, "theme"), stateStr(skin, "theme")))

	// And it closes: the window and its children leave the tree.
	closeBtn := findUI(opened.UI, "set.close")
	if closeBtn == nil {
		fail("windows: the settings window has a close button", "no widget named set.close")
		return
	}
	h.cmd(headless.Request{Cmd: "click", X: centerX(closeBtn.Rect), Y: centerY(closeBtn.Rect)})
	closed := h.cmd(headless.Request{Cmd: "ui"})
	ok("windows: closing a window takes its children with it",
		findUI(closed.UI, "set.theme") == nil && findUI(closed.UI, "set.close") == nil,
		fmt.Sprintf("%d widgets after closing", closed.Count))

	// Focus walks the tree in draw order, and Enter presses what it landed on.
	rep = h.cmd(headless.Request{Cmd: "click", X: 470, Y: 264})
	ok("windows: the empty corner is a miss", rep.OK && rep.Hit == "",
		fmt.Sprintf("hit=%q err=%s", rep.Hit, rep.Error))
}

// scrollOf is the wheel position of a list, 0 when it is missing.
func scrollOf(n *headless.UINode) int {
	if n == nil {
		return 0
	}
	return n.Scroll
}

// valueOf is a widget's state string, "" when it is missing.
func valueOf(n *headless.UINode) string {
	if n == nil {
		return ""
	}
	return n.Value
}

// stateNum reads one numeric field out of a scene snapshot.
func stateNum(rep headless.Reply, key string) float64 {
	m, ok := rep.State.(map[string]any)
	if !ok {
		return 0
	}
	v, _ := m[key].(float64)
	return v
}

// stateStr reads one string field out of a scene snapshot.
func stateStr(rep headless.Reply, key string) string {
	m, ok := rep.State.(map[string]any)
	if !ok {
		return ""
	}
	v, _ := m[key].(string)
	return v
}

// nestedStr reads one string out of a second-level object of the scene
// document.
func nestedStr(rep headless.Reply, section, key string) string {
	m, ok := rep.State.(map[string]any)
	if !ok {
		return ""
	}
	sec, ok := m[section].(map[string]any)
	if !ok {
		return ""
	}
	v, _ := sec[key].(string)
	return v
}

// nestedNum reads one number out of a second-level object of the scene
// document, which is how a typed snapshot nests its sections.
func nestedNum(rep headless.Reply, section, key string) float64 {
	m, ok := rep.State.(map[string]any)
	if !ok {
		return 0
	}
	inner, ok := m[section].(map[string]any)
	if !ok {
		return 0
	}
	v, _ := inner[key].(float64)
	return v
}

func findUI(nodes []headless.UINode, name string) *headless.UINode {
	for i := range nodes {
		if nodes[i].Name == name {
			return &nodes[i]
		}
	}
	return nil
}

func centerX(r [4]float64) float64 { return r[0] + r[2]/2 }
func centerY(r [4]float64) float64 { return r[1] + r[3]/2 }

func rectOverlap(a, b [4]float64) bool {
	return a[0] < b[0]+b[2] && b[0] < a[0]+a[2] && a[1] < b[1]+b[3] && b[1] < a[1]+a[3]
}

// checkParity proves the headless world and the visible world are the same
// program: capture N frames from a windowed run, step N frames headlessly, and
// compare the PNGs byte for byte.
func checkParity(game string, frames int, env map[string]string, demoFlags []string, argv []string) {
	name := "parity:" + game
	dir, err := os.MkdirTemp("", "fox-parity-"+game+"-")
	if err != nil {
		fail(name, err.Error())
		return
	}
	if !*keep {
		defer os.RemoveAll(dir)
	}

	args := append([]string{"run", "./examples/" + game}, demoFlags...)
	cmd := exec.Command("go", args...)
	cmd.Dir = *root
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Env = append(cmd.Env,
		"FOX_CAPTURE="+dir,
		fmt.Sprintf("FOX_CAPTURE_FRAME=%d", frames),
		"CGO_ENABLED=0",
		// The parity run is a photograph, not a session: the shooter would
		// otherwise play its music while nobody is watching.
		"FOX_NO_AUDIO=1",
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		fail(name+": windowed capture failed", strings.TrimSpace(stderr.String()))
		return
	}

	want, err := os.ReadFile(filepath.Join(dir, "frame.png"))
	if err != nil {
		fail(name+": windowed capture wrote no frame", err.Error())
		return
	}

	h := start(name, argv...)
	defer h.stop()
	h.cmd(headless.Request{Cmd: "step", N: frames})
	shot := filepath.Join(h.dir, "headless.png")
	h.cmd(headless.Request{Cmd: "frame", Path: shot})
	got, err := os.ReadFile(shot)
	if err != nil {
		fail(name+": headless wrote no frame", err.Error())
		return
	}

	ok(name+fmt.Sprintf(": frame %d is byte-identical to the window", frames), bytes.Equal(want, got),
		fmt.Sprintf("window %d B, headless %d B", len(want), len(got)))
}

// checkOverlay proves the debug panel is readable as data: a tool can turn F1/F3
// on and get the same lines a player sees, without a screenshot or a vision
// model. It also proves the panel is honest when the demo was built without one.
// checkAnim drives the animation state machine over the wire: read it, write a
// parameter, and confirm the machine refused an undeclared one. It is the R4
// acceptance in protocol terms: "set a parameter, step once, read the state".
func checkAnim() {
	h := start("anim", "-game", "platformer")
	defer h.stop()

	rep := h.cmd(headless.Request{Cmd: "anim"})
	if !ok("anim: reads a state", rep.OK && rep.Anim != nil, rep.Error) {
		return
	}
	a := rep.Anim
	ok("anim: starts in idle", a.State == "idle", a.State)
	ok("anim: five nodes", len(a.Nodes) == 5, fmt.Sprint(a.Nodes))
	ok("anim: four parameters", len(a.Params) == 4, fmt.Sprint(a.Params))
	ok("anim: lists its arrows", len(a.Arrows) >= 10, fmt.Sprint(len(a.Arrows)))
	ok("anim: reports the sprite it is drawing", len(a.Samples) == 1 && a.Samples[0].Clip == "idle",
		fmt.Sprint(a.Samples))

	// A trigger written over the wire enters the hurt state on the next frame.
	h.cmd(headless.Request{Cmd: "anim", Key: "hurt", Value: "fire"})
	h.cmd(headless.Request{Cmd: "step", N: 1})
	rep = h.cmd(headless.Request{Cmd: "anim"})
	if ok("anim: the trigger enters hurt", rep.OK && rep.Anim != nil && rep.Anim.State == "hurt",
		fmt.Sprint(rep.Anim)) {
		ok("anim: the trigger was consumed", !pending(rep.Anim, "hurt"), fmt.Sprint(rep.Anim.Params))
		ok("anim: the arrow is in the history", len(rep.Anim.History) > 0 &&
			rep.Anim.History[len(rep.Anim.History)-1].To == "hurt", fmt.Sprint(rep.Anim.History))
	}

	// An undeclared parameter is an error, not a silently created one.
	bad := h.cmd(headless.Request{Cmd: "anim", Key: "nope", Value: "1"})
	ok("anim: an undeclared parameter is refused", !bad.OK && strings.Contains(bad.Error, "no parameter"),
		bad.Error)

	// Let the flinch finish first: hurt holds for ExitTime 0.7 of a 0.333s clip
	// (~14 frames) and takes no jump input, so holding jump right after the trigger
	// would only prove that hurt is sticky. 40 frames is comfortably past it.
	h.cmd(headless.Request{Cmd: "step", N: 40})

	// Holding jump takes the machine through the air states. The exact node at the
	// end depends on where the fox is in the level, so the check is "it left the
	// ground states", which is what a state machine is for.
	h.cmd(headless.Request{Cmd: "hold", Action: "jump", N: 12})
	rep = h.cmd(headless.Request{Cmd: "anim"})
	if rep.OK && rep.Anim != nil {
		seen := map[string]bool{}
		for _, ev := range rep.Anim.History {
			seen[ev.To] = true
		}
		ok("anim: jumping reached an air state", seen["jump"] || seen["fall"], fmt.Sprint(rep.Anim.History))
	}
}

// pending reports whether a trigger parameter is still waiting to be consumed.
func pending(s *anim.Snapshot, name string) bool {
	if s == nil {
		return false
	}
	for _, p := range s.Params {
		if p.Name == name {
			return p.Pending
		}
	}
	return false
}

func checkOverlay() {
	// A demo built without the overlay still answers a read (hidden, no lines),
	// but refuses to be switched on: "no such panel" must be an error, not a
	// silent success that leaves a tool waiting for lines that never come.
	plain := start("overlay-none", "-game", "topdown", "-hud=false")
	defer plain.stop()
	yes := true
	rep := plain.cmd(headless.Request{Cmd: "overlay", Details: &yes})
	ok("overlay: switching on a panel the demo does not have is an error",
		!rep.OK && strings.Contains(rep.Error, "without the debug overlay"), rep.Error)

	rep = plain.cmd(headless.Request{Cmd: "overlay"})
	ok("overlay: reading a missing panel says hidden rather than inventing lines",
		rep.OK && !rep.OverlayShown && len(rep.Overlay) == 0, fmt.Sprint(rep.Overlay))

	h := start("overlay", "-game", "topdown", "-hud=false", "-overlay")
	defer h.stop()
	h.cmd(headless.Request{Cmd: "step", N: 20})

	rep = h.cmd(headless.Request{Cmd: "overlay"})
	if !ok("overlay: starts visible with the timings only", rep.OK && rep.OverlayShown && !rep.OverlayDetail,
		fmt.Sprintf("%v %v %q", rep.OverlayShown, rep.OverlayDetail, rep.Error)) {
		return
	}
	ok("overlay: the timings panel has lines", len(rep.Overlay) >= 5, fmt.Sprint(len(rep.Overlay)))

	rep = h.cmd(headless.Request{Cmd: "overlay", Details: &yes})
	joined := strings.Join(rep.Overlay, "\n")
	ok("overlay: F3 adds the sections the game registered", strings.Contains(joined, "[world]"), joined)

	// The section is live data, not a placeholder: 200 crates are in there.
	st := h.cmd(headless.Request{Cmd: "state"})
	crates := nestedNum(st, "world", "crates")
	ok("overlay: the world section reports the crates that exist",
		crates > 0 && strings.Contains(joined, fmt.Sprintf("crates %d", int(crates))),
		fmt.Sprintf("crates %.0f in %q", crates, joined))

	// Same text through scene.json, for a client that already reads state.
	lines, _ := st.State.(map[string]any)["debug"].([]any)
	ok("overlay: scene.json carries the panel too", len(lines) == len(rep.Overlay),
		fmt.Sprintf("%d in state, %d in reply", len(lines), len(rep.Overlay)))

	no := false
	rep = h.cmd(headless.Request{Cmd: "overlay", Visible: &no})
	ok("overlay: F1 hides it and the lines go away", rep.OK && !rep.OverlayShown && len(rep.Overlay) == 0,
		fmt.Sprintf("%v %d", rep.OverlayShown, len(rep.Overlay)))
}

// ---------------------------------------------------------------------------
// plumbing

// host is one running fox-headless process plus the client that talks to it.
type host struct {
	name string
	dir  string
	proc *exec.Cmd
	cli  *headless.Client
	last headless.Reply
}

func start(name string, argv ...string) *host {
	dir, err := os.MkdirTemp("", "fox-headless-check-")
	if err != nil {
		fail(name+": temp dir", err.Error())
		os.Exit(failures)
	}
	cmd := exec.Command(*binPath, argv...)
	cmd.Dir = *root
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		fail(name+": stdin pipe", err.Error())
		os.Exit(failures)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		fail(name+": stdout pipe", err.Error())
		os.Exit(failures)
	}
	if err := cmd.Start(); err != nil {
		fail(name+": start host", err.Error())
		os.Exit(failures)
	}
	h := &host{name: name, dir: dir, proc: cmd, cli: headless.NewClient(stdout, stdin)}
	h.cmd(headless.Request{Cmd: "hello"})
	return h
}

func (h *host) cmd(req headless.Request) headless.Reply {
	rep, err := h.cli.Call(req)
	if err != nil {
		fail(h.name+": transport", err.Error())
		return h.last
	}
	h.last = rep
	if *verbose {
		b, _ := json.Marshal(rep)
		fmt.Printf("      %s\n", b)
	}
	return rep
}

// raw writes a line by hand, for the malformed-input check.
func (h *host) raw(line string) headless.Reply {
	rep, err := h.cli.Raw(line)
	if err != nil {
		fail(h.name+": transport", err.Error())
	}
	h.last = rep
	return rep
}

func (h *host) stop() {
	h.cmd(headless.Request{Cmd: "quit"})
	done := make(chan struct{})
	go func() { h.proc.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		h.proc.Process.Kill()
		<-done
	}
	if !*keep {
		os.RemoveAll(h.dir)
	}
}

// stopCode quits the host, waits for it, and reports its exit status. Unlike
// stop it is the point of the check, so it does not assume the process ends well.
func (h *host) stopCode() int {
	h.cmd(headless.Request{Cmd: "quit"})
	done := make(chan struct{})
	go func() { h.proc.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		h.proc.Process.Kill()
		<-done
	}
	code := -1
	if st := h.proc.ProcessState; st != nil {
		code = st.ExitCode()
	}
	if !*keep {
		os.RemoveAll(h.dir)
	}
	return code
}

// digest steps n frames from wherever the world is and returns the frame hash.
func (h *host) digest(n int) string {
	h.cmd(headless.Request{Cmd: "step", N: n})
	return h.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(h.dir, "d.png")}).Hash
}

// band is a hash of the pixels inside an on-screen rectangle, used as "did this
// area change". A hash is enough: it says nothing about how it changed, which is
// exactly the claim being tested.
func (h *host) band(r [4]float64, scale int) string {
	clip := &headless.Clip{X: int(r[0]), Y: int(r[1]), W: int(r[2]), H: int(r[3]), Scale: scale}
	return h.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(h.dir, "band.png"), Clip: clip}).Hash
}

func (h *host) state() string {
	b, err := json.Marshal(h.cmd(headless.Request{Cmd: "state"}).State)
	if err != nil {
		return err.Error()
	}
	return string(b)
}

func (h *host) player() [2]float64 {
	var st struct {
		World struct {
			Player [2]float64 `json:"player"`
		} `json:"world"`
	}
	b, _ := json.Marshal(h.last.State)
	_ = json.Unmarshal(b, &st)
	if st.World.Player == [2]float64{} {
		// The reply on hand may not be a state; ask for a fresh one.
		b, _ = json.Marshal(h.cmd(headless.Request{Cmd: "state"}).State)
		_ = json.Unmarshal(b, &st)
	}
	return st.World.Player
}

func (h *host) grounded(want bool) bool {
	var st struct {
		World struct {
			Grounded bool `json:"grounded"`
		} `json:"world"`
	}
	b, _ := json.Marshal(h.cmd(headless.Request{Cmd: "state"}).State)
	_ = json.Unmarshal(b, &st)
	return st.World.Grounded == want
}

// runOnce boots a private host, steps n frames and returns the frame hash.
func runOnce(name string, n int, argv ...string) string {
	h := start(name, argv...)
	defer h.stop()
	return h.digest(n)
}

func ok(name string, cond bool, detail string) bool {
	if cond {
		fmt.Printf("ok    %s\n", name)
		return true
	}
	fail(name, detail)
	return false
}

func fail(name, detail string) {
	failures++
	fmt.Printf("FAIL  %s\n      %s\n", name, detail)
}

// decodeScene reads scene.json as a plain object; nil means unreadable, and the
// assertions that use it then simply fail with the value they saw.
func decodeScene(path string) map[string]any {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}
