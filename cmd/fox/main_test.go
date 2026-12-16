package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/frank-515/fox-engine/internal/demos"
)

// list must name every demo the table knows, with the directory that actually
// exists. A launcher that lists a demo whose directory was renamed is worse than
// no launcher: it fails on double-click, in another process, with no console.
func TestListNamesEveryDemoAndRealDirectory(t *testing.T) {
	dir := root()
	var buf bytes.Buffer
	if err := list(&buf, dir); err != nil {
		t.Fatalf("list: %v", err)
	}
	out := buf.String()
	for _, d := range demos.All() {
		if !strings.Contains(out, d.Name) {
			t.Errorf("list does not mention %q:\n%s", d.Name, out)
		}
		if _, err := os.Stat(filepath.Join(dir, d.Dir)); err != nil {
			t.Errorf("%s points at %s, which does not exist: %v", d.Name, d.Dir, err)
		}
	}
	if !strings.Contains(out, "fox run") {
		t.Errorf("list never says how to start something:\n%s", out)
	}
}

// The launcher is the answer to "an HTML page cannot start a process": what it
// writes has to be executable, has to be valid shell, and has to carry an
// absolute path — a double-clicked .command starts in the home directory.
func TestLauncherWritesRunnableScripts(t *testing.T) {
	out := t.TempDir()
	dir := root()
	if err := writeLauncher(out, dir); err != nil {
		t.Fatalf("writeLauncher: %v", err)
	}

	for _, d := range demos.All() {
		path := filepath.Join(out, d.Name+".command")
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("%s: %v", d.Name, err)
		}
		if info.Mode()&0o111 == 0 {
			t.Errorf("%s is not executable (mode %v) — double-click would open it in an editor", path, info.Mode())
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if !strings.Contains(string(body), dir) {
			t.Errorf("%s does not mention the module root %q:\n%s", path, dir, body)
		}
		if !strings.Contains(string(body), d.Dir) {
			t.Errorf("%s does not run %s:\n%s", path, d.Dir, body)
		}
		// sh -n parses without running: the cheapest way to prove the script is
		// shell and not, say, HTML that happens to end in .command.
		shell, err := exec.LookPath("sh")
		if err != nil {
			t.Skip("no sh on PATH")
		}
		if out, err := exec.Command(shell, "-n", path).CombinedOutput(); err != nil {
			t.Errorf("%s does not parse: %v\n%s", path, err, out)
		}
	}

	html, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatalf("index.html: %v", err)
	}
	for _, d := range demos.All() {
		if !strings.Contains(string(html), d.Name+".command") {
			t.Errorf("index.html does not point at %s.command", d.Name)
		}
	}
	// The picker script is what a first-time visitor should double-click, so it
	// has to exist and be executable like the rest.
	info, err := os.Stat(filepath.Join(out, "fox-menu.command"))
	if err != nil {
		t.Fatalf("fox-menu.command: %v", err)
	}
	if info.Mode()&0o111 == 0 {
		t.Errorf("fox-menu.command is not executable (mode %v)", info.Mode())
	}
	if !strings.Contains(string(html), "fox-menu.command") {
		t.Error("index.html does not mention the picker")
	}
}

// A launcher regenerated over an old one must not accumulate: same inputs, same
// files, nothing left over.
func TestLauncherIsIdempotent(t *testing.T) {
	out := t.TempDir()
	dir := root()
	for i := 0; i < 2; i++ {
		if err := writeLauncher(out, dir); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if want := len(demos.All()) + 2; len(entries) != want {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("after two runs there are %d files, want %d (%d demos + picker + index.html): %v",
			len(entries), want, len(demos.All()), names)
	}
}

// `fox run` from a subdirectory is a normal thing to do; the root has to be
// found by walking up, not by assuming the working directory.
func TestRootFindsTheModuleFromASubdirectory(t *testing.T) {
	want := root()
	sub := filepath.Join(want, "pkg", "ui")
	t.Chdir(sub)
	if got := root(); got != want {
		t.Fatalf("root() from %s = %q, want %q", sub, got, want)
	}
}

// An unknown demo must fail loudly and name the alternatives; silence here is
// how "which demos exist" drifts apart from reality again.
func TestRunRejectsUnknownDemo(t *testing.T) {
	err := run([]string{"run", "no-such-demo"})
	if err == nil {
		t.Fatal("run accepted a demo that does not exist")
	}
	for _, name := range demos.Names() {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not list %q: %v", name, err)
		}
	}
}
