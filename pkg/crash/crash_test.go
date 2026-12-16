package crash

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeCrash is the shape pkg/engine's PanicError presents, without importing it.
type fakeCrash struct{ msg string }

func (f fakeCrash) Error() string      { return f.msg }
func (f fakeCrash) CrashStack() []byte { return []byte("goroutine 1 [running]:\n  boom") }
func (f fakeCrash) CrashPhase() string { return "step" }

func readReport(t *testing.T, dir string) Report {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	var r Report
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatalf("report json: %v", err)
	}
	return r
}

func TestWriteBundleCarriesEverything(t *testing.T) {
	dir, err := Write(Bundle{
		Dir:      t.TempDir(),
		Game:     "platformer",
		Err:      fakeCrash{"engine: panic during step (frame 42): index out of range"},
		Scene:    map[string]any{"world": map[string]any{"level": 2}},
		Commands: []string{"step 60", "set world/player x 9"},
		Frame:    []byte("\x89PNG fake"),
	})
	if err != nil {
		t.Fatal(err)
	}
	r := readReport(t, dir)
	if r.Game != "platformer" || r.Phase != "step" {
		t.Fatalf("report header wrong: %+v", r)
	}
	if !strings.Contains(r.Panic, "frame 42") {
		t.Fatalf("panic text lost: %q", r.Panic)
	}
	if !r.HasScene || !r.HasFrame {
		t.Fatalf("hasScene=%v hasFrame=%v, want both", r.HasScene, r.HasFrame)
	}
	if len(r.Commands) != 2 || r.Commands[1] != "set world/player x 9" {
		t.Fatalf("commands: %v", r.Commands)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "stack.txt")); err != nil || !strings.Contains(string(b), "boom") {
		t.Fatalf("stack.txt: %v %q", err, b)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "scene.json")); err != nil || !strings.Contains(string(b), "\"level\": 2") {
		t.Fatalf("scene.json: %v %q", err, b)
	}
}

func TestWriteWithoutSceneOrFrameSaysSo(t *testing.T) {
	dir, err := Write(Bundle{Dir: t.TempDir(), Game: "empty", Err: errors.New("boom")})
	if err != nil {
		t.Fatal(err)
	}
	r := readReport(t, dir)
	if r.HasScene || r.HasFrame {
		t.Fatalf("claimed files it did not write: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(dir, "stack.txt")); !os.IsNotExist(err) {
		t.Fatalf("stack.txt written for a plain error")
	}
}

func TestWriteNamesAreFilesystemSafe(t *testing.T) {
	parent := t.TempDir()
	dir, err := Write(Bundle{Dir: parent, Game: "weird/name with spaces", Err: errors.New("x")})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(dir) != parent {
		t.Fatalf("bundle escaped parent: %s", dir)
	}
	if strings.ContainsAny(filepath.Base(dir), "/ ") {
		t.Fatalf("unsafe folder name: %s", filepath.Base(dir))
	}
}

func TestWriteUniquePerCrash(t *testing.T) {
	parent := t.TempDir()
	a, _ := Write(Bundle{Dir: parent, Game: "g", Err: errors.New("x")})
	b, _ := Write(Bundle{Dir: parent, Game: "g", Err: errors.New("x")})
	if a == b {
		t.Fatalf("two crashes shared %s", a)
	}
}

func TestGuardWritesOnlyForCrashes(t *testing.T) {
	parent := t.TempDir()
	// A plain error is the game saying "no", not a crash: no bundle.
	plain := Guard("g", parent, nil, func() error { return errors.New("asset missing") })
	if plain == nil || IsCrash(plain) || strings.Contains(plain.Error(), "crash report") {
		t.Fatalf("plain error was reported as a crash: %v", plain)
	}
	if entries, _ := os.ReadDir(parent); len(entries) != 0 {
		t.Fatalf("bundle written for a plain error: %v", entries)
	}

	// A recovered panic is a crash: bundle written, path in the message.
	got := Guard("g", parent, func() any { return map[string]int{"hp": 3} }, func() error {
		return fakeCrash{"engine: panic during draw: boom"}
	})
	if !IsCrash(got) || !strings.Contains(got.Error(), "crash report:") {
		t.Fatalf("crash not reported: %v", got)
	}
	if len(StackOf(got)) == 0 {
		t.Fatal("stack lost through the wrap")
	}
	entries, _ := os.ReadDir(parent)
	if len(entries) != 1 {
		t.Fatalf("want one bundle, got %v", entries)
	}
}

func TestGuardSurvivesScenePanic(t *testing.T) {
	parent := t.TempDir()
	got := Guard("g", parent, func() any { panic("scene is broken too") }, func() error {
		return fakeCrash{"engine: panic during step: x"}
	})
	if !strings.Contains(got.Error(), "crash report:") {
		t.Fatalf("scene panic lost the report: %v", got)
	}
	entries, _ := os.ReadDir(parent)
	if len(entries) != 1 {
		t.Fatalf("want one bundle, got %v", entries)
	}
	data, err := os.ReadFile(filepath.Join(parent, entries[0].Name(), "scene.json"))
	if err != nil {
		t.Fatalf("scene.json: %v", err)
	}
	if !strings.Contains(string(data), "scene unavailable") {
		t.Fatalf("scene panicked but file says %q", data)
	}
}
