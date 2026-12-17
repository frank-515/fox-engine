package game

import (
	"os"
	"path/filepath"
	"testing"
)

// The book is a file, and a file that loses a high score because of a half
// written line is worse than no book. This pins the three states that matter:
// nothing yet, a round trip, and a corrupt file.
func TestRecordRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FOX_RECORD_DIR", dir)

	if r := LoadRecord(); r.Runs != 0 || r.Version == 0 {
		t.Fatalf("empty book: %+v, want zero runs and a version", r)
	}

	in := Record{Version: 1, Runs: 7, Wins: 2, BestTime: 194.5, BestKills: 41, BestWave: 5}
	if err := SaveRecord(in); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "records.json")); err != nil {
		t.Fatalf("records.json: %v", err)
	}
	got := LoadRecord()
	if got != in {
		t.Fatalf("round trip: got %+v want %+v", got, in)
	}
}

func TestCorruptRecordIsNotFatal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FOX_RECORD_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "records.json"), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := LoadRecord(); r.Runs != 0 {
		t.Fatalf("corrupt book should read as empty, got %+v", r)
	}
}

// noteResult is the only writer, and it has to report "new record" exactly when
// something beat the old one — the screen prints that word, so a false positive
// is a lie to the player.
func TestNoteResultFlagsNewBest(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FOX_RECORD_DIR", dir)

	w := &World{clock: 60, kills: 10, wave: 2, book: Record{Version: 1}}
	time1, kills1 := w.noteResult("dead")
	if !time1 || !kills1 {
		t.Fatalf("first run should set both bests: %v %v", time1, kills1)
	}
	if w.book.Runs != 1 || w.book.BestTime != 60 || w.book.BestKills != 10 || w.book.BestWave != 3 {
		t.Fatalf("book after first run: %+v", w.book)
	}

	w.clock, w.kills, w.wave = 30, 4, 1
	time2, kills2 := w.noteResult("dead")
	if time2 || kills2 {
		t.Fatalf("a worse run must not set a best: %v %v", time2, kills2)
	}
	if w.book.Runs != 2 || w.book.Wins != 0 {
		t.Fatalf("runs must still count: %+v", w.book)
	}

	w.clock, w.kills, w.wave = 300, 55, 4
	w.noteResult("won")
	if w.book.Wins != 1 || w.book.BestTime != 300 || w.book.BestKills != 55 {
		t.Fatalf("win should be counted: %+v", w.book)
	}
}
