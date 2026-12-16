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
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	)
	flag.Parse()

	want := map[string]bool{}
	for _, n := range strings.Split(*only, ",") {
		if n = strings.TrimSpace(n); n != "" {
			want[n] = true
		}
	}

	shots := make([]demos.Shot, 0, len(demos.Shots()))
	for _, s := range demos.Shots() {
		if len(want) == 0 || want[s.Name] {
			shots = append(shots, s)
			delete(want, s.Name)
		}
	}
	if len(want) > 0 {
		var missing []string
		for n := range want {
			missing = append(missing, n)
		}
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
				results <- result{s.Name, run(s, *out, *quiet)}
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

// run executes one shot. The binary exits by itself: a capture run is a tool
// invocation, not a game session (the capture hook writes the pair and calls
// os.Exit).
func run(s demos.Shot, out string, quiet bool) error {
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
	cmd.Env = append(os.Environ(),
		append(append([]string{}, s.Env...),
			fmt.Sprintf("FOX_CAPTURE=%s", dir),
			fmt.Sprintf("FOX_CAPTURE_FRAME=%d", s.Frame),
		)...)
	// `go run` reports the child's exit status as 1; the capture hook exits 0.
	if !quiet {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(s.Dir), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "frame.png")); err != nil {
		return fmt.Errorf("no frame.png: %w", err)
	}
	return nil
}
