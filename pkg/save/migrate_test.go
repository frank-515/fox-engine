package save

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// codec is the fixture: a two-step history whose shape matches the platformer
// demo, so the tests read like the file they are about.
func codec() Codec {
	return Codec{
		Version: 2,
		Migrations: map[int]Migration{
			0: func(raw []byte) ([]byte, error) { return RenameKey(raw, "clears", "clearsTotal") },
			1: func(raw []byte) ([]byte, error) {
				return EditKeys(raw, func(m map[string]any) error {
					v, ok := m["best_x"]
					if !ok {
						return nil
					}
					delete(m, "best_x")
					f, _ := v.(float64)
					if f < 0 {
						f = 0 // a value migration, not only a rename
					}
					m["best"] = f
					return nil
				})
			},
		},
	}
}

type prog struct {
	Level       string  `json:"level"`
	ClearsTotal int     `json:"clearsTotal"`
	Best        float64 `json:"best"`
}

func write(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "progress.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCodecRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "progress.json")
	in := prog{Level: "cave", ClearsTotal: 7, Best: 312.5}
	if err := codec().Save(path, in); err != nil {
		t.Fatal(err)
	}
	var out prog
	if err := codec().Load(path, &out); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("round trip: got %+v, want %+v", out, in)
	}
	// The file must say which schema it is, or the next rename is unreadable.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Version *int            `json:"version"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Version == nil || *doc.Version != 2 {
		t.Fatalf("version stamp: %v", doc.Version)
	}
}

// Real migration 1: a file written before versioning, with the old key names.
func TestLoadLegacyUnversionedFile(t *testing.T) {
	path := write(t, t.TempDir(), `{"level":"cave","clears":9,"deaths":3,"best_x":120.5}`)
	var out prog
	if err := codec().Load(path, &out); err != nil {
		t.Fatal(err)
	}
	want := prog{Level: "cave", ClearsTotal: 9, Best: 120.5}
	if out != want {
		t.Fatalf("legacy load: got %+v, want %+v", out, want)
	}
}

// Real migration 2: a version-1 file, which has clearsTotal but still best_x.
func TestLoadVersion1File(t *testing.T) {
	path := write(t, t.TempDir(), `{"version":1,"data":{"level":"field","clearsTotal":4,"deaths":1,"best_x":88}}`)
	var out prog
	if err := codec().Load(path, &out); err != nil {
		t.Fatal(err)
	}
	if out.ClearsTotal != 4 || out.Best != 88 || out.Level != "field" {
		t.Fatalf("v1 load: got %+v", out)
	}
}

// The clamp is the part a rename-only migration would get wrong.
func TestMigrationClampsNegativeValue(t *testing.T) {
	path := write(t, t.TempDir(), `{"version":1,"data":{"level":"cave","clearsTotal":1,"best_x":-5}}`)
	var out prog
	if err := codec().Load(path, &out); err != nil {
		t.Fatal(err)
	}
	if out.Best != 0 {
		t.Fatalf("negative best survived: %v", out.Best)
	}
}

// A file from a newer build must fail loudly. Reading it would drop the fields
// this build never heard of and write that loss back on the next save.
func TestNewerVersionRefused(t *testing.T) {
	path := write(t, t.TempDir(), `{"version":99,"data":{"level":"cave"}}`)
	err := codec().Load(path, &prog{})
	if !errors.Is(err, ErrNewer) {
		t.Fatalf("want ErrNewer, got %v", err)
	}
}

func TestMissingStepIsNamed(t *testing.T) {
	c := Codec{Version: 3, Migrations: map[int]Migration{0: func(raw []byte) ([]byte, error) { return raw, nil }}}
	err := c.Load(write(t, t.TempDir(), `{"version":1,"data":{}}`), &prog{})
	if err == nil {
		t.Fatal("a gap in the chain must not load")
	}
	if got := err.Error(); !contains(got, "version 1 to 2") {
		t.Fatalf("error should name the missing step: %q", got)
	}
}

func TestMissingFile(t *testing.T) {
	err := codec().Load(filepath.Join(t.TempDir(), "nope.json"), &prog{})
	if !errors.Is(err, ErrNotExist) {
		t.Fatalf("want ErrNotExist, got %v", err)
	}
}

func TestDamagedFileIsNotSilence(t *testing.T) {
	path := write(t, t.TempDir(), `{"level":`)
	if err := codec().Load(path, &prog{}); err == nil {
		t.Fatal("truncated json must error")
	}
}

func TestSaveRejectsZeroVersion(t *testing.T) {
	c := Codec{}
	if err := c.Save(filepath.Join(t.TempDir(), "x.json"), prog{}); err == nil {
		t.Fatal("a codec with no version would write files nothing can migrate")
	}
}

// The migration must leave the neighbouring keys alone: a rename that eats the
// rest of the document is the other way this goes wrong.
func TestRenameKeepsOtherKeys(t *testing.T) {
	out, err := RenameKey([]byte(`{"clears":1,"deaths":2,"level":"cave"}`), "clears", "clearsTotal")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m["deaths"] != 2.0 || m["level"] != "cave" || m["clearsTotal"] != 1.0 {
		t.Fatalf("rename damaged the document: %v", m)
	}
	if _, ok := m["clears"]; ok {
		t.Fatalf("old key survived: %v", m)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
