package save

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type progress struct {
	Level   int      `json:"level"`
	Score   int      `json:"score"`
	Unlocks []string `json:"unlocks"`
}

func sample() progress {
	return progress{Level: 3, Score: 1200, Unlocks: []string{"dash", "shotgun"}}
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slot1.json")
	in := sample()
	if err := Write(path, in); err != nil {
		t.Fatalf("Write: %v", err)
	}
	var out progress
	if err := Load(path, &out); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if out.Level != in.Level || out.Score != in.Score || len(out.Unlocks) != 2 {
		t.Errorf("round trip lost data: %+v", out)
	}
	// The file should be human-readable JSON: saves get inspected while debugging.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(raw) {
		t.Errorf("saved file is not valid JSON:\n%s", raw)
	}
	if raw[len(raw)-1] != '\n' {
		t.Error("saved file does not end with a newline")
	}
}

func TestMissingIsErrNotExist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "none.json")
	var out progress
	err := Load(path, &out)
	if !errors.Is(err, ErrNotExist) {
		t.Fatalf("err = %v, want ErrNotExist", err)
	}
	if Exists(path) {
		t.Error("Exists said yes for a missing file")
	}
}

func TestCorruptIsNotNotExist(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out progress
	err := Load(path, &out)
	if err == nil || errors.Is(err, ErrNotExist) {
		t.Fatalf("err = %v, want a decode error that is not ErrNotExist", err)
	}
}

func TestOverwriteKeepsOldOnFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "slot1.json")
	if err := Write(path, sample()); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)

	// A value json cannot encode fails before the old file is touched.
	if err := Write(path, map[string]any{"bad": func() {}}); err == nil {
		t.Fatal("Write accepted an unencodable value")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Error("a failed write damaged the existing save")
	}
	// And no temp files are left lying around.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("leftover files after a failed write: %v", names)
	}
}

func TestWriteCreatesMissingDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "deeper", "slot.json")
	if err := Write(path, sample()); err != nil {
		t.Fatalf("Write into a missing directory: %v", err)
	}
	if !Exists(path) {
		t.Error("file not created")
	}
}

func TestWriteBytesAndRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "raw.json")
	if err := WriteBytes(path, []byte("{\"level\":1}\n")); err != nil {
		t.Fatal(err)
	}
	var out progress
	if err := Load(path, &out); err != nil {
		t.Fatal(err)
	}
	if out.Level != 1 {
		t.Errorf("level = %d, want 1", out.Level)
	}
	if err := Remove(path); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if err := Remove(path); err != nil {
		t.Fatalf("Remove of a missing file: %v", err)
	}
	if Exists(path) {
		t.Error("file survived Remove")
	}
}

func TestEmptyPathIsAnError(t *testing.T) {
	if err := Write("", sample()); err == nil {
		t.Error("Write accepted an empty path")
	}
}

func TestDirAndPath(t *testing.T) {
	dir, err := Dir("fox-engine")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(dir) || filepath.Base(dir) != "fox-engine" {
		t.Errorf("Dir = %q, want an absolute path ending in fox-engine", dir)
	}
	if Path(dir, "slot1.json") != filepath.Join(dir, "slot1.json") {
		t.Error("Path did not join")
	}
}
