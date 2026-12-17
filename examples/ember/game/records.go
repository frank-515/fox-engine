package game

// The local record book: how the runs went, kept on disk between launches.
//
// This is the smallest thing that makes a game feel like a game and not a
// demo — "is this better than last time" needs a last time. It is deliberately
// one JSON file next to the replays, no database, no migration: five numbers
// and a version.
//
// It is also deliberately *not* part of the simulation. Nothing here is read by
// stepSim, so a record file can be deleted, corrupted or from another machine
// and a recording still replays bit for bit.

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"github.com/frank-515/fox-engine/pkg/appdir"
)

// Record is the whole record book. Field order is the file; new fields must be
// additive and zero-valued, so an old file loads as "no record yet".
type Record struct {
	Version   int     `json:"version"`
	Runs      int     `json:"runs"`
	Wins      int     `json:"wins"`
	BestTime  float64 `json:"best_time"`  // seconds survived, best of any run
	BestKills int     `json:"best_kills"` // kills in one run, best
	BestWave  int     `json:"best_wave"`  // furthest wave reached, 1-based
}

// recordPath is where the book lives. FOX_RECORD_DIR wins so tests and tools can
// point it at a temp dir; otherwise the per-user support directory, never the
// working directory (a double-clicked build has cwd "/").
func recordPath() (string, error) {
	root := os.Getenv("FOX_RECORD_DIR")
	if root == "" {
		sup, err := appdir.Support("Fox")
		if err != nil {
			return "", err
		}
		root = filepath.Join(sup, "ember")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(root, "records.json"), nil
}

// LoadRecord reads the book, returning a zero Record when there is none. A
// corrupt file is logged and ignored rather than fatal: losing a high score is
// annoying, refusing to start the game is not acceptable.
func LoadRecord() Record {
	path, err := recordPath()
	if err != nil {
		return Record{Version: 1}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Record{Version: 1}
	}
	var r Record
	if err := json.Unmarshal(b, &r); err != nil {
		log.Printf("ember: records %s: %v", path, err)
		return Record{Version: 1}
	}
	if r.Version == 0 {
		r.Version = 1
	}
	return r
}

// SaveRecord writes the book. It writes a temp file and renames, so a crash in
// the middle of a save cannot leave half a JSON file where the book was.
func SaveRecord(r Record) error {
	path, err := recordPath()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// noteResult folds one finished run into the book: always counts the run, and
// reports whether this one set a new best time or best kills — the screen says
// so, which is the entire reward.
func (w *World) noteResult(result string) (newTime, newKills bool) {
	r := w.book
	if r.Version == 0 {
		r.Version = 1
	}
	r.Runs++
	if result == "won" {
		r.Wins++
	}
	if w.clock > r.BestTime {
		r.BestTime = w.clock
		newTime = true
	}
	if w.kills > r.BestKills {
		r.BestKills = w.kills
		newKills = true
	}
	if wave := w.wave + 1; wave > r.BestWave {
		r.BestWave = wave
	}
	w.book = r
	if err := SaveRecord(r); err != nil {
		log.Printf("ember: records: %v", err)
	}
	w.newBest = newTime || newKills
	return newTime, newKills
}
