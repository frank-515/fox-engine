// Command captureall runs every baseline capture in the demo registry.
//
// The Makefile used to spell out nine near-identical lines: one `go run` per
// picture, each with its own FOX_* environment. Adding a picture meant copying a
// line, and a typo in a frame number was invisible until somebody eyeballed a
// baseline. The table lives in internal/demos now; this tool is the loop.
//
// Usage:
//
//	go run ./internal/captureall -out dist/capture-visreg
//	go run ./internal/captureall -out dist/capture -only uilab,enchant"
package main

import (
	"syscall"
	"time"

	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/frank-515/fox-engine/internal/demos"
)

func main() {
	var (
		out    = flag.String("out", "dist/capture-visreg", "root directory for the captures")
		only   = flag.String("only", "", "comma-separated shot names (default: all)")
		par    = flag.Int("j", runtime.NumCPU(), "how many captures to run at once")
		quiet  = flag.Bool("quiet", true, "hide each capture's log output")
		noFail = flag.Bool("keep-going", false, "keep capturing after a failure")
		limit  = flag.Duration("timeout", 3*time.Minute, "kill a capture that runs longer than this")
	)
	flag.Parse()

	shots, missing := selectShots(demos.Shots(), *only)
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "captureall: no such shot: %s\n", strings.Join(missing, ", "))
		os.Exit(2)
	}
	if len(shots) == 0 {
		fmt.Fprintln(os.Stderr, "captureall: nothing to do")
		os.Exit(2)
	}

	if *par < 1 {
		*par = 1
	}
	type result struct {
		name string
		err  error
	}
	jobs := make(chan demos.Shot)
	results := make(chan result, len(shots))
	var wg sync.WaitGroup
	for i := 0; i < *par; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for s := range jobs {
				results <- result{s.Name, run(s, *out, *quiet, *limit)}
			}
		}()
	}
	go func() {
		for _, s := range shots {
			jobs <- s
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	failed := 0
	done := 0
	for r := range results {
		if r.err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "captureall: %s: %v\n", r.name, r.err)
			if !*noFail {
				// Drain the rest so no worker blocks on a full channel.
				for range results {
				}
				break
			}
			continue
		}
		done++
		if !*quiet {
			fmt.Printf("ok: %s -> %s\n", r.name, filepath.Join(*out, r.name, "frame.png"))
		}
	}
	if failed > 0 {
		os.Exit(1)
	}
	fmt.Printf("captureall: %d captures in %s\n", done, *out)
}

// selectShots applies -only. The filter is read from the request, not from a
// set that shrinks as it matches: deleting each hit and then asking
// "is the set empty?" turns "-only topdown" into "capture everything", which is
// exactly the bug this function was extracted to kill.
func selectShots(all []demos.Shot, only string) (shots []demos.Shot, missing []string) {
	want := map[string]bool{}
	for _, n := range strings.Split(only, ",") {
		if n = strings.TrimSpace(n); n != "" {
			want[n] = true
		}
	}
	got := map[string]bool{}
	for _, s := range all {
		if len(want) == 0 || want[s.Name] {
			shots = append(shots, s)
			got[s.Name] = true
		}
	}
	for n := range want {
		if !got[n] {
			missing = append(missing, n)
		}
	}
	sort.Strings(missing)
	return shots, missing
}

// run executes one shot. The binary exits by itself: a capture run is a tool
// invocation, not a game session (the capture hook writes the pair and calls
// os.Exit).
func run(s demos.Shot, out string, quiet bool, limit time.Duration) error {
	dir := filepath.Join(out, s.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// A stale frame.png would make a failed capture look successful.
	for _, f := range []string{"frame.png", "scene.json"} {
		if err := os.Remove(filepath.Join(dir, f)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	args := append([]string{"run", s.Dir}, s.Args...)
	cmd := exec.Command("go", args...)
	// Silence is not a preference here: `make visreg` runs the real windowed
	// game twenty-three times, and the shooter has a looping music track. A
	// capture run has no player, so it must not open the sound card at all —
	// set once, for every shot, rather than trusting each row to remember.
	cmd.Env = append(os.Environ(),
		append(append([]string{}, s.Env...),
			fmt.Sprintf("FOX_CAPTURE=%s", dir),
			fmt.Sprintf("FOX_CAPTURE_FRAME=%d", s.Frame),
			"FOX_NO_AUDIO=1",
		)...)
	// `go run` reports the child's exit status as 1; the capture hook exits 0.
	if !quiet {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}
	if err := runKillable(cmd, limit); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(s.Dir), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "frame.png")); err != nil {
		return fmt.Errorf("no frame.png: %w", err)
	}
	return nil
}

// runKillable runs cmd and makes sure it, and anything it spawned, is dead when
// this returns.
//
// `go run` is a wrapper: the game is a child of it. Killing the wrapper leaves
// the game alive with no window owner — on a desktop that is a frozen window
// sitting on the screen with nothing to close it, which is how a capture run
// turned into "the game is stuck". So the child gets its own process group and
// a timeout, and the group is killed on both paths.
func runKillable(cmd *exec.Cmd, limit time.Duration) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	pgid := cmd.Process.Pid
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var err error
	select {
	case err = <-done:
	case <-time.After(limit):
		err = fmt.Errorf("no frame after %s (killed; the capture hung)", limit)
	}
	// Always take the group down: a well-behaved capture has already exited, and
	// signalling a dead group is a no-op.
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
	return err
}
