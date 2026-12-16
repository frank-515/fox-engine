package game

import (
	"os"
	"path/filepath"
	"testing"
)

// These are the saves this game actually shipped, byte for byte: the first build
// wrote no version at all and used "clears"/"best_x". A player who has one of
// them must not lose it to a field rename.
func TestLegacySaveLoads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.json")
	legacy := `{"level":"cave","clears":12,"deaths":4,"best_x":640.5}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	var s saveFile
	if err := saveCodec.Load(path, &s); err != nil {
		t.Fatalf("a shipped save must keep loading: %v", err)
	}
	want := saveFile{Level: "cave", ClearsTotal: 12, Deaths: 4, Best: 640.5}
	if s != want {
		t.Fatalf("legacy load: got %+v, want %+v", s, want)
	}
}

// A file written by the version between the two renames.
func TestVersionOneSaveLoads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.json")
	v1 := `{"version":1,"data":{"level":"field","clearsTotal":3,"deaths":0,"best_x":210}}`
	if err := os.WriteFile(path, []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	var s saveFile
	if err := saveCodec.Load(path, &s); err != nil {
		t.Fatal(err)
	}
	if s.ClearsTotal != 3 || s.Best != 210 || s.Level != "field" {
		t.Fatalf("v1 load: %+v", s)
	}
}

func TestSaveRoundTripKeepsProgress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.json")
	in := saveFile{Level: "cave", ClearsTotal: 30, Deaths: 7, Best: 1024.25}
	if err := saveCodec.Save(path, in); err != nil {
		t.Fatal(err)
	}
	var out saveFile
	if err := saveCodec.Load(path, &out); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("round trip: got %+v, want %+v", out, in)
	}
}
