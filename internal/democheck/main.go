// Command democheck keeps the demo registry honest.
//
// internal/demos is the single list of demos and screenshots. That is only worth
// something if the list still matches the disk: a registry that names a directory
// which moved, or a shot whose baseline was never committed, is worse than the
// hand-written Makefile lines it replaced, because now everything trusts it.
//
// Usage:
//
//	go run ./internal/democheck
package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/frank-515/fox-engine/internal/demos"
)

func main() {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "democheck: %v\n", err)
		os.Exit(2)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "democheck: %v\n", err)
		os.Exit(2)
	}

	names := demos.Names()
	if len(names) == 0 {
		add("the registry is empty")
	}
	seen := map[string]bool{}
	for _, d := range demos.All() {
		if seen[d.Name] {
			add("duplicate demo %q", d.Name)
		}
		seen[d.Name] = true
		if strings.TrimSpace(d.Summary) == "" {
			add("demo %q has no summary", d.Name)
		}
		dir := filepath.Join(root, filepath.FromSlash(d.Dir))
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			add("demo %q: directory %s is missing", d.Name, d.Dir)
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "main.go")); err != nil {
			add("demo %q: %s has no main.go", d.Name, d.Dir)
		}
		if d.Build == nil {
			add("demo %q has no Build", d.Name)
		}
	}

	shotSeen := map[string]bool{}
	for _, s := range demos.Shots() {
		if shotSeen[s.Name] {
			add("duplicate shot %q", s.Name)
		}
		shotSeen[s.Name] = true
		if s.Name == "" || s.Dir == "" {
			add("shot with empty name or dir: %+v", s)
			continue
		}
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(s.Dir))); err != nil || !st.IsDir() {
			add("shot %q: directory %s is missing", s.Name, s.Dir)
		}
		if s.Frame <= 0 {
			add("shot %q: frame %d is not positive", s.Name, s.Frame)
		}
		for _, kv := range s.Env {
			if !strings.HasPrefix(kv, "FOX_") || !strings.Contains(kv, "=") {
				add("shot %q: env %q is not a FOX_ variable assignment", s.Name, kv)
			}
		}
		// Every shot must have a committed baseline with the logical canvas size,
		// or visreg has nothing to compare against and would "pass" vacuously.
		path := demos.BaselinePath(s.Name)
		f, err := os.Open(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			add("shot %q: baseline %s is missing (run `make baseline`)", s.Name, path)
			continue
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil {
			add("shot %q: baseline %s is not a PNG: %v", s.Name, path, err)
			continue
		}
		if cfg.Width != 480 || cfg.Height != 270 {
			add("shot %q: baseline is %dx%d, want 480x270", s.Name, cfg.Width, cfg.Height)
		}
	}
	// A baseline without a shot is dead weight: either the picture is gone or the
	// table forgot it.
	entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(demos.BaselineDir)))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".png") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".png")
		if !shotSeen[name] {
			add("baseline %s has no shot in the registry", e.Name())
		}
	}

	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, "democheck: "+p)
		}
		fmt.Fprintf(os.Stderr, "democheck: %d problem(s)\n", len(problems))
		os.Exit(1)
	}
	fmt.Printf("democheck: %d demos, %d shots, every baseline present\n", len(demos.All()), len(demos.Shots()))
}
