// Command headlesscheck is the acceptance harness for the headless protocol.
//
// It drives dist/fox-headless over its JSON-lines stdin/stdout — the same surface
// an agent or a CI job talks to — and asserts the things the mode is for:
// determinism, input, capture, the frame document, and clean exits.
//
// The harness is demo-agnostic on purpose: it asks the host which demo it is
// running (its default), which actions that demo declares, and which optional
// capabilities (draw list, hierarchy, player position) it exposes. A check that
// needs a capability the demo does not have prints "skip" with the reason
// instead of passing vacuously or failing a template it cannot apply to.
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

	"github.com/frank-515/fox-engine/internal/demos"
	"github.com/frank-515/fox-engine/pkg/headless"
)

var (
	binPath  = flag.String("bin", "dist/fox-headless", "the host binary (make headless-build)")
	root     = flag.String("root", ".", "repository root, the working directory for every run")
	only     = flag.String("only", "", "run only the checks whose name contains this")
	keep     = flag.Bool("keep", false, "keep the temporary directories")
	verbose  = flag.Bool("v", false, "print every reply")
	parity   = flag.Bool("parity", true, "also compare a windowed capture with the headless frame")
	failures int
)

// The demo under test is whatever the host runs by default: the first row of
// the registry (hello on the template branch, the game on a game branch), and
// the actions are whatever that demo declares in ping. Neither is spelled out
// here, so the same harness runs on every branch.
var (
	game    string
	actions []string
)

func main() {
	flag.Parse()
	if _, err := os.Stat(*binPath); err != nil {
		fmt.Printf("FAIL  build the host first (make headless-build): %v\n", err)
		os.Exit(1)
	}
	probe()

	run("protocol", checkProtocol)
	run("determinism", checkDeterminism)
	run("reset", checkReset)
	run("resetRepeated", checkResetRepeated)
	run("input", checkInput)
	run("sprites", checkSprites)
	run("hierarchy", checkHierarchy)
	run("pick", checkPick)
	run("shot", checkShot)
	run("diff", checkDiff)
	run("frameFiles", checkFrameFiles)
	run("errorsAreNotFatal", checkErrorsAreNotFatal)
	run("cleanExit", checkCleanExit)
	run("mem", checkMem)

	// Parity is the only check that needs a display: it runs the windowed build,
	// photographs it, and requires the host's frame to be the same bytes.
	if *parity && (*only == "" || strings.Contains("parity", *only)) {
		checkParity(60)
	}

	if failures > 0 {
		fmt.Printf("\n%d check(s) failed\n", failures)
		os.Exit(failures)
	}
	fmt.Printf("\nall checks passed\n")
}

// probe asks a default host who it is and which actions it takes, so the checks
// below do not hard-code a demo's name or verbs.
func probe() {
	h := start("probe")
	defer h.stop()
	rep := h.cmd(headless.Request{Cmd: "ping"})
	if rep.OK {
		game = rep.Game
		actions = rep.Actions
	}
}

// act finds the demo's action whose name contains sub ("right" matches both
// "right" and "move.right").
func act(sub string) string {
	for _, a := range actions {
		if strings.Contains(a, sub) {
			return a
		}
	}
	return ""
}

// isPlayerName reports whether a sprite or node name looks like the player: the
// template calls its square "square", Ember calls its fox "fox"/"actor.fox".
func isPlayerName(name string) bool {
	return strings.Contains(name, "fox") || strings.Contains(name, "square") || strings.Contains(name, "player")
}

// run calls a check unless -only was given and does not match it.
func run(name string, fn func()) {
	if *only != "" && !strings.Contains(name, *only) {
		return
	}
	fn()
}

// ---------------------------------------------------------------------------
// checks

// checkProtocol is the handshake: the host says who it is, how big the canvas is,
// which actions it takes and which commands it answers.
func checkProtocol() {
	ok("protocol: reports a game name", game != "", game)
	h := start("protocol")
	defer h.stop()

	rep := h.cmd(headless.Request{Cmd: "ping"})
	if !ok("protocol: ping answers", rep.OK, rep.Error) {
		return
	}
	ok("protocol: reports the 480x270 screen", rep.Width == 480 && rep.Height == 270,
		fmt.Sprintf("%dx%d", rep.Width, rep.Height))
	ok("protocol: advertises at least one action", len(rep.Actions) > 0, fmt.Sprint(rep.Actions))
	ok("protocol: advertises commands", len(rep.Commands) >= 10, fmt.Sprint(len(rep.Commands)))
}

// checkDeterminism is the whole point of the mode: the same script must produce
// the same pixels, in this process and in the next one.
func checkDeterminism() {
	a := runOnce("determinism-a", 200, "-auto")
	b := runOnce("determinism-b", 200, "-auto")
	if !ok("determinism: both runs produced a frame", a != "" && b != "", a+" / "+b) {
		return
	}
	ok("determinism: frame 200 is byte-identical across processes", a == b, a+" vs "+b)
}

func checkReset() {
	h := start("reset", "-auto")
	defer h.stop()

	fresh := h.digest(120)
	h.cmd(headless.Request{Cmd: "step", N: 60})
	h.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(h.dir, "before.png")})
	h.cmd(headless.Request{Cmd: "reset"})
	after := h.digest(120)
	ok("reset: rewinds to frame 0 and replays to the same digest", after == fresh, fresh+" vs "+after)
}

// checkResetRepeated is the host-level guard for "restart the room": twenty
// resets must leave a world that still runs and still produces the same frame as
// a world that was never reset.
func checkResetRepeated() {
	a := start("reset-loop")
	defer a.stop()

	for i := 0; i < 20; i++ {
		if rep := a.cmd(headless.Request{Cmd: "reset"}); !rep.OK {
			fail("reset: twenty resets", fmt.Sprintf("reset %d: %s", i+1, rep.Error))
			return
		}
	}
	a.cmd(headless.Request{Cmd: "step", N: 10})
	looped := a.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(a.dir, "looped.png")}).Hash

	b := start("reset-fresh")
	defer b.stop()
	b.cmd(headless.Request{Cmd: "step", N: 10})
	fresh := b.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(b.dir, "fresh.png")}).Hash

	ok("reset: twenty resets leave the same frame as a fresh world",
		looped != "" && looped == fresh, fmt.Sprintf("looped %s, fresh %s", looped, fresh))
}

// checkInput proves the protocol's input is the game's input: a held direction
// moves the player, letting go stops it, and a tap is one frame of movement.
// It needs a demo whose snapshot carries a player position; a demo without one
// (the shooter is a camera with an aim point, not a walker) is skipped.
func checkInput() {
	right, up := act("right"), act("up")
	if right == "" || up == "" {
		skip("input", "the demo declares no right/up action")
		return
	}
	h := start("input")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 10})
	x0, z0, hasPos := h.pos()
	if !hasPos {
		skip("input", "the demo's snapshot carries no player position (not a walker)")
		return
	}

	h.cmd(headless.Request{Cmd: "hold", Action: right, N: 20})
	x1, _, _ := h.pos()
	ok("input: holding right moves the player right", x1 > x0+0.2, fmt.Sprintf("x %.2f -> %.2f", x0, x1))

	h.cmd(headless.Request{Cmd: "step", N: 20})
	x2, _, _ := h.pos()
	ok("input: letting go stops it", abs(x2-x1) < 0.05, fmt.Sprintf("x %.2f -> %.2f", x1, x2))

	h.cmd(headless.Request{Cmd: "hold", Action: up, N: 20})
	_, z3, _ := h.pos()
	ok("input: holding up moves the player up", z3 < z0-0.2, fmt.Sprintf("y %.2f -> %.2f", z0, z3))

	// A single-frame press is the same verb at a smaller dose: the world applies
	// it exactly once, not once per command.
	h.cmd(headless.Request{Cmd: "reset"})
	h.cmd(headless.Request{Cmd: "step", N: 10})
	xa, _, _ := h.pos()
	h.cmd(headless.Request{Cmd: "press", Action: right})
	h.cmd(headless.Request{Cmd: "step", N: 1})
	xb, _, _ := h.pos()
	h.cmd(headless.Request{Cmd: "step", N: 19})
	xc, _, _ := h.pos()
	ok("input: a tap is one frame of movement", xb > xa && abs(xc-xb) < 0.05,
		fmt.Sprintf("%.2f -> %.2f -> %.2f", xa, xb, xc))
}

func checkSprites() {
	h := start("sprites")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 10})
	rep := h.cmd(headless.Request{Cmd: "sprites"})
	if rep.Count == 0 {
		skip("sprites", "the demo exposes no draw list (Sprites() is empty)")
		return
	}
	named, player := 0, false
	for _, s := range rep.Sprites {
		if s.Name != "" {
			named++
		}
		if isPlayerName(s.Name) {
			player = true
		}
	}
	ok("sprites: every entry is named", named == len(rep.Sprites),
		fmt.Sprintf("%d/%d", named, len(rep.Sprites)))
	ok("sprites: the player is in the list", player, fmt.Sprint(rep.Sprites))
	if rep.Count > 1 {
		ok("sprites: limit trims the list", len(h.cmd(headless.Request{Cmd: "sprites", Limit: 1}).Sprites) == 1, "")
	}
}

// checkHierarchy proves the frame can be explained, not just photographed: every
// node the frame drew carries a world box and a screen box. A demo that does not
// implement headless.Hierarchical is skipped.
func checkHierarchy() {
	h := start("hierarchy", "-auto")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 30})
	rep := h.cmd(headless.Request{Cmd: "hierarchy"})
	if rep.Hierarchy == nil {
		skip("hierarchy", rep.Error)
		return
	}
	fr := *rep.Hierarchy
	ok("hierarchy: nodes are in draw order", ordered(fr.Nodes), fmt.Sprintf("%d nodes", len(fr.Nodes)))
	ok("hierarchy: drawn + culled equals the node count",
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
	h := start("pick")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 30})
	fr := h.cmd(headless.Request{Cmd: "hierarchy"})
	if fr.Hierarchy == nil {
		skip("pick", fr.Error)
		return
	}
	var player *headless.Node
	for i := range fr.Hierarchy.Nodes {
		if isPlayerName(fr.Hierarchy.Nodes[i].Name) {
			player = &fr.Hierarchy.Nodes[i]
			break
		}
	}
	if player == nil {
		skip("pick", "no node looks like the player")
		return
	}
	cx := player.Screen[0] + player.Screen[2]/2
	cy := player.Screen[1] + player.Screen[3]/2

	rep := h.cmd(headless.Request{Cmd: "pick", X: cx, Y: cy})
	if !ok("pick: the point under the player answers", rep.OK, rep.Error) {
		return
	}
	top := ""
	if len(rep.Hits) > 0 {
		top = rep.Hits[0].Name
	}
	// The player node is "actor.fox" on Ember and "square" on the template; the
	// topmost hit must belong to the same object (same name or a child of it).
	prefix := strings.Split(player.Name, ".")[0]
	ok("pick: a point inside the player hits the player", top != "" && strings.HasPrefix(top, prefix),
		fmt.Sprintf("got %q at (%.0f, %.0f), player %q", top, cx, cy, player.Name))

	// A corner of the canvas is the room, not the player.
	corner := h.cmd(headless.Request{Cmd: "pick", X: 479, Y: 0})
	if len(corner.Hits) > 0 && strings.HasPrefix(corner.Hits[0].Name, prefix) {
		fail("pick: a far corner is not the player", "topmost hit at the corner was the player")
		return
	}
	fmt.Println("ok    pick: a far corner is not the player")
}

// checkShot proves act-then-look is one atomic step: the tape runs, the frame is
// taken afterwards, and a clip really crops.
func checkShot() {
	up := act("up")
	if up == "" {
		skip("shot", "the demo declares no up action")
		return
	}
	h := start("shot")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 60})

	script := []headless.Request{
		{Cmd: "press", Action: up},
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

	// Same tape, no clip: a different picture by construction.
	full := h.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(h.dir, "full.png")})
	ok("shot: a clipped frame is not the whole frame", rep.Hash != full.Hash, rep.Hash+" vs "+full.Hash)
}

// checkDiff makes "nothing moved" and "something moved" measurable.
func checkDiff() {
	h := start("diff")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: 60})
	ref := filepath.Join(h.dir, "ref.png")
	h.cmd(headless.Request{Cmd: "frame", Path: ref})

	same := h.cmd(headless.Request{Cmd: "diff", Path: ref})
	if !ok("diff: comparing a frame with itself works", same.OK && same.Diff != nil, same.Error) {
		return
	}
	ok("diff: an untouched frame is identical", same.Diff.Changed == 0, fmt.Sprint(same.Diff.Changed))

	// Six frames of nothing, as a control. A game with animation breathes while
	// idle, so the question is not "did anything change" but "did the action
	// change *more* than doing nothing did".
	h.cmd(headless.Request{Cmd: "step", N: 6})
	idle := h.cmd(headless.Request{Cmd: "diff", Path: ref})
	if !ok("diff: an idle second of frames can be compared", idle.OK && idle.Diff != nil, idle.Error) {
		return
	}
	idleChanged := idle.Diff.Changed

	// Try the demo's own verbs until one visibly moves the frame: a walker's
	// right, or a menu's right/fire when the demo opens on a title screen.
	var moved headless.Reply
	var used string
	for _, sub := range []string{"right", "fire", "enter", "up", "left"} {
		a := act(sub)
		if a == "" {
			continue
		}
		h.cmd(headless.Request{Cmd: "reset"})
		h.cmd(headless.Request{Cmd: "step", N: 60})
		h.cmd(headless.Request{Cmd: "hold", Action: a, N: 6})
		moved = h.cmd(headless.Request{Cmd: "diff", Path: ref, Out: filepath.Join(h.dir, "diff.png")})
		if moved.OK && moved.Diff != nil && moved.Diff.Changed > idleChanged {
			used = a
			break
		}
	}
	if !ok("diff: a held action changes more than the idle frames did", used != "",
		fmt.Sprintf("tried the demo's actions; best changed=%v", diffChanged(moved))) {
		return
	}
	fmt.Printf("ok    diff: evidence %q changed %d pixels (idle %d)\n", used, moved.Diff.Changed, idleChanged)
	ok("diff: a diff image is written on request", moved.Diff.Path != "", moved.Diff.Path)
}

func diffChanged(rep headless.Reply) any {
	if rep.Diff == nil {
		return rep.Error
	}
	return rep.Diff.Changed
}

func checkFrameFiles() {
	h := start("frame", "-auto")
	defer h.stop()

	pngPath := filepath.Join(h.dir, "one.png")
	rep := h.cmd(headless.Request{Cmd: "frame", Path: pngPath})
	ok("frame: a file path writes that PNG", rep.FramePath == pngPath && rep.Bytes > 1000,
		fmt.Sprintf("%s, %d bytes", rep.FramePath, rep.Bytes))

	dir := filepath.Join(h.dir, "shot")
	rep = h.cmd(headless.Request{Cmd: "frame", Path: dir})
	ok("frame: a directory path writes frame.png", rep.FramePath == filepath.Join(dir, "frame.png"), rep.FramePath)
	_, err := os.Stat(filepath.Join(dir, "scene.json"))
	ok("frame: a directory path also writes scene.json", err == nil, fmt.Sprint(err))

	// The game's own capture hook writes the same file, so both writers must
	// agree on the envelope: game, frame, screen, and the snapshot flat on top
	// (docs read scene.json["<game key>"], so a "state" wrapper would break
	// them silently).
	scene := decodeScene(filepath.Join(dir, "scene.json"))
	ok("frame: scene.json names the game", scene["game"] == game, fmt.Sprintf("game=%v", scene["game"]))
	ok("frame: scene.json carries the frame number", scene["frame"] != nil, fmt.Sprintf("frame=%v", scene["frame"]))
	if screen, isMap := scene["screen"].(map[string]any); ok("frame: scene.json states the canvas", isMap,
		fmt.Sprintf("screen=%v", scene["screen"])) {
		ok("frame: canvas has w/h/scale", screen["w"] == 480.0 && screen["h"] == 270.0 && screen["scale"] == 3.0,
			fmt.Sprint(screen))
	}
	_, wrapped := scene["world"].(map[string]any)
	_, nestedState := scene["state"].(map[string]any)
	ok("frame: the snapshot is flat, not wrapped", !wrapped && !nestedState,
		fmt.Sprintf("world=%v state-map=%v", wrapped, nestedState))
	own := 0
	for k := range scene {
		if k != "game" && k != "frame" && k != "screen" {
			own++
		}
	}
	ok("frame: the snapshot carries the demo's own keys", own >= 2, fmt.Sprintf("%d extra key(s) in %v", own, keys(scene)))

	ok("frame: a digest identifies the picture", len(rep.Hash) == 16, rep.Hash)
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// checkErrorsAreNotFatal is a regression guard: an early version decoded the
// stream with json.Decoder, which can stop consuming after a syntax error and
// wedge the loop.
func checkErrorsAreNotFatal() {
	h := start("errors")
	defer h.stop()

	bad := h.raw(`{"id":1,"cmd":"nope"}`)
	ok("errors: an unknown command is reported", strings.Contains(bad.Error, "unknown command"), bad.Error)
	_ = h.raw(`{"cmd":`)
	rep := h.cmd(headless.Request{Cmd: "ping"})
	ok("errors: a broken line does not kill the session", rep.OK, rep.Error)

	rep = h.cmd(headless.Request{Cmd: "step", N: 10})
	ok("errors: the world keeps running afterwards", rep.Ran == 10, fmt.Sprint(rep.Ran))
}

// checkCleanExit is the guard for "quitting is not a crash": a host told to quit
// must exit with status 0 and no error line.
func checkCleanExit() {
	h := start("clean-exit", "-auto")
	h.cmd(headless.Request{Cmd: "step", N: 5})
	code := h.stopCode()
	ok("exit: quitting is a normal end, not a failure", code == 0, fmt.Sprintf("exit status %d", code))
}

// checkParity runs the windowed build to a capture and requires the host's frame
// to be the same bytes. It is the guard for "the headless frame is the real
// frame", and the reason the host exists at all.
func checkParity(frames int) {
	name := "parity:" + game
	runDir := demos.Dir(game)
	if runDir == "" {
		fail(name, "the demo "+game+" has no directory in the registry")
		return
	}
	dir, err := os.MkdirTemp("", "fox-parity-")
	if err != nil {
		fail(name, err.Error())
		return
	}
	if !*keep {
		defer os.RemoveAll(dir)
	}

	cmd := exec.Command("go", "run", runDir)
	cmd.Dir = *root
	cmd.Env = append(os.Environ(),
		"FOX_CAPTURE="+dir,
		fmt.Sprintf("FOX_CAPTURE_FRAME=%d", frames),
		"CGO_ENABLED=0",
		// The parity run is a photograph, not a session: nobody is watching.
		"FOX_NO_AUDIO=1",
		"FOX_AUTO_BOOL=1",
		"FOX_DET=1",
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

	h := start(name, "-auto")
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

// ordered reports whether n[i].Order == i: the draw sequence has no holes.
func ordered(nodes []headless.Node) bool {
	for i, n := range nodes {
		if n.Order != i {
			return false
		}
	}
	return len(nodes) > 0
}

// ---------------------------------------------------------------------------
// host plumbing

func start(name string, argv ...string) *host {
	dir, err := os.MkdirTemp("", "fox-headless-check-")
	if err != nil {
		fail(name+": temp dir", err.Error())
		os.Exit(failures)
	}
	// No -game: the host runs its own default, which is the demo this branch
	// ships as the first row of the registry.
	args := append([]string{"-quiet"}, argv...)
	cmd := exec.Command(*binPath, args...)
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

type host struct {
	name string
	dir  string
	proc *exec.Cmd
	cli  *headless.Client
	last headless.Reply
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

// pos is the player's position from the demo's own snapshot: "px"/"pz" (Ember)
// or "pos": [x, y] (the template's square). has is false when the snapshot
// carries neither.
func (h *host) pos() (x, z float64, has bool) {
	b, _ := json.Marshal(h.cmd(headless.Request{Cmd: "state"}).State)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return 0, 0, false
	}
	if px, ok1 := m["px"].(float64); ok1 {
		if pz, ok2 := m["pz"].(float64); ok2 {
			return px, pz, true
		}
	}
	if p, ok := m["pos"].([]any); ok && len(p) >= 2 {
		px, ok1 := p[0].(float64)
		pz, ok2 := p[1].(float64)
		if ok1 && ok2 {
			return px, pz, true
		}
	}
	return 0, 0, false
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

func skip(name, why string) {
	fmt.Printf("skip  %s\n      %s\n", name, why)
}

func fail(name, detail string) {
	failures++
	fmt.Printf("FAIL  %s\n      %s\n", name, detail)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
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
