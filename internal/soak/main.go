// Command soak runs every demo for a long time and watches the one number that a
// five-second smoke test cannot see: whether memory keeps growing.
//
// Why it is a separate tool and not a unit test:
//
//   - A leak is a property of the *loop*, and the loop needs a real host process.
//     `go test` would either be too fast to show a slow climb or too slow to keep
//     in the PR gate.
//   - The interesting failure is "heap grows 40 KB per thousand frames", which is
//     invisible in one frame and fatal in an hour. Only a long run and a slope can
//     tell that from a warm cache.
//
// It drives cmd/fox-headless over its own protocol, the same way a tool does, so
// what it measures is what a player's build runs. Silence is not optional: every
// child gets FOX_NO_AUDIO=1 (DECISIONS D-379: anything nobody is watching must not
// make noise).
//
// Usage:
//
//	make soak                       # every demo, 3000 frames each
//	go run ./internal/soak -frames 6000 -only topdown -v
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/meminfo"
)

var (
	binPath = flag.String("bin", "dist/fox-headless", "path to the fox-headless binary")
	root    = flag.String("root", ".", "module root to run the demos from")
	frames  = flag.Int("frames", 3000, "frames to run each demo")
	settle  = flag.Bool("settle", true, "judge only a settled window: stop when the slope is flat, extend up to 2x when it is not")
	step    = flag.Int("step", 250, "frames between memory samples")
	// Thresholds are deliberately generous: this is a leak detector, not a
	// memory budget. A demo that allocates 4 KB per 1000 frames for a minute is
	// fine; one that allocates 40 KB is leaking a per-frame object.
	maxKB   = flag.Float64("max-kb", 24, "fail if the heap grows more than this KB per 1000 frames")
	maxObj  = flag.Float64("max-obj", 2000, "fail if live objects grow more than this per 1000 frames")
	only    = flag.String("only", "", "run only demos whose name contains this text")
	verbose = flag.Bool("v", false, "print every sample")
)

// demos is the list the host supports, kept here rather than read from the
// registry so a demo that stops answering shows up as a failure instead of
// quietly leaving the soak.
var demos = []struct {
	name string
	args []string
	env  map[string]string
}{
	{name: "platformer", args: []string{"-game", "platformer", "-auto"}, env: map[string]string{"FOX_AUTO": "run"}},
	{name: "topdown", args: []string{"-game", "topdown", "-auto", "-hud=false"}, env: map[string]string{"FOX_AUTO": "run", "FOX_LUA": "1"}},
	{name: "uilab", args: []string{"-game", "uilab"}},
	{name: "diorama", args: []string{"-game", "diorama", "-exhibit", "crate"}},
	{name: "enchant", args: []string{"-game", "enchant", "-bag"}},
}

func main() {
	flag.Parse()
	if _, err := os.Stat(*binPath); err != nil {
		fmt.Printf("FAIL  build the host first (make headless-build): %v\n", err)
		os.Exit(1)
	}
	if *step <= 0 {
		*step = 250
	}

	failures := 0
	ran := 0
	for _, d := range demos {
		if *only != "" && !strings.Contains(d.name, *only) {
			continue
		}
		ran++
		if !soakOne(d.name, d.args, d.env) {
			failures++
		}
	}
	if ran == 0 {
		fmt.Printf("FAIL  no demo matched %q\n", *only)
		os.Exit(1)
	}
	if failures > 0 {
		fmt.Printf("\n%d of %d demo(s) leaked\n", failures, ran)
		os.Exit(failures)
	}
	fmt.Printf("\nall %d demo(s) held their memory over %d frames\n", ran, *frames)
}

// over reports whether the current window is still above the thresholds.
func over(t meminfo.Trend) bool {
	return t.GrowthPerKFrame()/1024 > *maxKB || t.ObjectsPerKFrame() > *maxObj
}

// soakOne runs one demo and reports one line. The session is torn down with
// "quit" and a wait, not a kill: a host that dies on quit is itself a bug worth
// seeing.
func soakOne(name string, args []string, env map[string]string) bool {
	cmd := exec.Command(*binPath, args...)
	cmd.Dir = *root
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "FOX_NO_AUDIO=1")
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		fmt.Printf("FAIL  %-10s stdin: %v\n", name, err)
		return false
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		fmt.Printf("FAIL  %-10s stdout: %v\n", name, err)
		return false
	}
	if err := cmd.Start(); err != nil {
		fmt.Printf("FAIL  %-10s start: %v\n", name, err)
		return false
	}
	cli := headless.NewClient(stdout, stdin)
	quit := func() {
		_, _ = cli.Call(headless.Request{Cmd: "quit"})
		_ = cmd.Wait()
	}

	call := func(req headless.Request) (headless.Reply, bool) {
		rep, err := cli.Call(req)
		if err != nil {
			fmt.Printf("FAIL  %-10s %s: %v\n", name, req.Cmd, err)
			return rep, false
		}
		if !rep.OK {
			fmt.Printf("FAIL  %-10s %s: %s\n", name, req.Cmd, rep.Error)
			return rep, false
		}
		return rep, true
	}

	if _, ok := call(headless.Request{Cmd: "hello"}); !ok {
		quit()
		return false
	}

	// Warm-up is real: the first frames load fonts, build atlases, the shadow map
	// and the light map. Measuring from frame zero calls that step a leak, and so
	// does judging a window that happens to sit on the tail of the ramp — which is
	// exactly what happened the first time this tool ran: `enchant` climbed to
	// 175 MB in one run and plateaued at 119 MB in the next three, and the first
	// run was reported as a leak. The fix is not a bigger threshold; it is to
	// judge a window that has stopped moving.
	//
	// So: sample, and once the run is past startup, ask whether the slope has
	// settled. Settled and below the line means the demo is done — stop early
	// instead of burning frames. Not settled at the planned budget means one
	// extension (up to 2x), because a real leak never settles either: it fails the
	// same test later, which is the honest answer.
	var trend meminfo.Trend
	trend.Window = 8
	var first, last meminfo.Snapshot
	sampled := 0
	budget := *frames
	extended := false
	const settleAt = 2000 // frames: below this the startup ramp is still in the window

	for f := 0; f < budget; f += *step {
		n := *step
		if f+n > budget {
			n = budget - f
		}
		if _, ok := call(headless.Request{Cmd: "step", N: n}); !ok {
			quit()
			return false
		}
		rep, ok := call(headless.Request{Cmd: "mem", GC: true})
		if !ok || rep.Mem == nil {
			fmt.Printf("FAIL  %-10s mem: %s\n", name, rep.Error)
			quit()
			return false
		}
		s := *rep.Mem
		s.Frame = f + n
		if sampled == 0 {
			first = s
		}
		last = s
		trend.Add(s)
		sampled++
		if *verbose {
			fmt.Printf("      %-10s f%-6d heap %-10s objs %-8d gc %d\n",
				name, s.Frame, meminfo.MB(s.HeapAlloc), s.HeapObjects, s.NumGC)
		}
		if !*settle {
			continue
		}
		if s.Frame >= settleAt && trend.Samples() >= trend.Window && !over(trend) {
			break // settled: this is the steady state, nothing more to learn
		}
		if s.Frame+*step >= budget && !extended && over(trend) {
			extended = true
			budget = *frames * 2
			fmt.Printf("      %-10s still climbing at %d frames, extending to %d\n", name, *frames, budget)
		}
	}
	quit()

	// Drop the first sample from the judgement: it is the warm-up edge, and the
	// trend's window already handles the rest.
	kb := trend.GrowthPerKFrame() / 1024
	objs := trend.ObjectsPerKFrame()
	bad := kb > *maxKB || objs > *maxObj
	verdict := "ok  "
	if bad {
		verdict = "LEAK"
	}
	// "boot" is the first sample and is expected to be much smaller than "steady":
	// fonts, atlases, the shadow map and the light map are all allocated lazily
	// on the first frames that draw. Printing the pair makes that shape visible
	// instead of hiding it behind one number.
	fmt.Printf("%s  %-10s %6d frames  boot %s  steady %s  ceiling %s  %s\n",
		verdict, name, *frames, meminfo.MB(first.HeapAlloc), meminfo.MB(last.HeapAlloc),
		meminfo.MB(last.HeapSys), trend.String())
	if bad {
		fmt.Printf("      over threshold: %.0f KB/1k frames (max %.0f), %.0f objects/1k (max %.0f)\n",
			kb, *maxKB, objs, *maxObj)
	}
	return !bad
}
