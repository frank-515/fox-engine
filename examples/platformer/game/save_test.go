package game

// The save file's history, as bytes. These are the files this game actually
// shipped: the first build wrote no version at all and used "clears"/"best_x", a
// v1 file used "clearsTotal"/"best_x", and v2 renamed best_x. A player who has one
// of them must not lose it to a rename, and v3 must not hand the game a nil map to
// write its first flag into.

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSave(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "progress.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLegacySaveLoads(t *testing.T) {
	var s saveFile
	body := `{"level":"cave","clears":12,"deaths":4,"best_x":640.5}`
	if err := saveCodec.Load(writeSave(t, body), &s); err != nil {
		t.Fatalf("a shipped save must keep loading: %v", err)
	}
	if s.Level != "cave" || s.ClearsTotal != 12 || s.Deaths != 4 || s.Best != 640.5 {
		t.Fatalf("legacy load: %+v", s)
	}
	// The chain ends at v3, so the story's map exists even for a file from before
	// the story.
	if s.Flags == nil {
		t.Fatal("a legacy save arrives with a nil flags map and would panic on the first key pickup")
	}
}

func TestVersionOneSaveLoads(t *testing.T) {
	var s saveFile
	body := `{"version":1,"data":{"level":"field","clearsTotal":3,"deaths":0,"best_x":210}}`
	if err := saveCodec.Load(writeSave(t, body), &s); err != nil {
		t.Fatal(err)
	}
	if s.ClearsTotal != 3 || s.Best != 210 || s.Level != "field" {
		t.Fatalf("v1 load: %+v", s)
	}
}

// A v2 file has no story fields. Loading it must produce empty ones that can be
// written to, not nil ones that panic — the first write is a key pickup three
// seconds into the game.
func TestVersionTwoSaveGainsTheStory(t *testing.T) {
	var s saveFile
	body := `{"version":2,"data":{"level":"hills","clearsTotal":5,"deaths":1,"best":900}}`
	if err := saveCodec.Load(writeSave(t, body), &s); err != nil {
		t.Fatal(err)
	}
	if s.ClearsTotal != 5 || s.Best != 900 {
		t.Fatalf("v2 load: %+v", s)
	}
	if s.Flags == nil || len(s.Flags) != 0 {
		t.Fatalf("v2 flags = %v, want an empty map", s.Flags)
	}
	s.Flags["hasKey"] = true // the write that used to panic
	if len(s.Seen) != 0 {
		t.Fatalf("v2 seen = %v, want empty", s.Seen)
	}
}

func TestSaveRoundTripKeepsProgress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.json")
	in := saveFile{
		Level: "cave", ClearsTotal: 30, Deaths: 7, Best: 1024.25,
		Flags: map[string]bool{"hasKey": true, "hills_wind": true},
		Seen:  []string{"owl", "sign"},
	}
	if err := saveCodec.Save(path, in); err != nil {
		t.Fatal(err)
	}
	var out saveFile
	if err := saveCodec.Load(path, &out); err != nil {
		t.Fatal(err)
	}
	if out.Level != in.Level || out.ClearsTotal != in.ClearsTotal || out.Deaths != in.Deaths || out.Best != in.Best {
		t.Fatalf("round trip lost progress: got %+v, want %+v", out, in)
	}
	if !out.Flags["hasKey"] || len(out.Flags) != 2 {
		t.Fatalf("flags round trip: %+v", out.Flags)
	}
	if len(out.Seen) != 2 || out.Seen[0] != "owl" || out.Seen[1] != "sign" {
		t.Fatalf("seen round trip: %+v", out.Seen)
	}
}
