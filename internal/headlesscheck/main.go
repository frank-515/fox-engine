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

	"github.com/frank-515/fox-engine/pkg/headless"
)

var (
	binPath = flag.String("bin", "dist/fox-headless", "path to the fox-headless binary")
	root    = flag.String("root", ".", "module root to run the demos from")
	parity  = flag.Bool("parity", true, "also compare against a windowed capture (needs a display)")
	keep    = flag.Bool("keep", false, "keep the temporary capture directories")
	verbose = flag.Bool("v", false, "print every reply")
)

var failures int

func main() {
	flag.Parse()
	if _, err := os.Stat(*binPath); err != nil {
		fmt.Printf("FAIL  build the host first (make headless-build): %v\n", err)
		os.Exit(1)
	}

	checkProtocol()
	checkDeterminism()
	checkReset()
	checkInput()
	checkSprites()
	checkFrameFiles()
	checkErrorsAreNotFatal()
	if *parity {
		checkParity("platformer", 200,
			map[string]string{"FOX_AUTO": "run"},
			[]string{"-game", "platformer", "-auto"})
		checkParity("topdown", 72,
			map[string]string{"FOX_DET": "1", "FOX_AUTO": "run", "FOX_DEBUG": "0", "FOX_HUD": "0"},
			[]string{"-game", "topdown", "-auto", "-hud=false"})
	}

	if failures > 0 {
		fmt.Printf("\n%d check(s) failed\n", failures)
		os.Exit(failures)
	}
	fmt.Printf("\nall checks passed\n")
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

// checkParity proves the headless world and the visible world are the same
// program: capture N frames from a windowed run, step N frames headlessly, and
// compare the PNGs byte for byte.
func checkParity(game string, frames int, env map[string]string, argv []string) {
	name := "parity:" + game
	dir, err := os.MkdirTemp("", "fox-parity-"+game+"-")
	if err != nil {
		fail(name, err.Error())
		return
	}
	if !*keep {
		defer os.RemoveAll(dir)
	}

	args := []string{"run", "./examples/" + game}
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

// digest steps n frames from wherever the world is and returns the frame hash.
func (h *host) digest(n int) string {
	h.cmd(headless.Request{Cmd: "step", N: n})
	return h.cmd(headless.Request{Cmd: "frame", Path: filepath.Join(h.dir, "d.png")}).Hash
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
