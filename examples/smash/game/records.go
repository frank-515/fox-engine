package game

// Player progress that outlives a run: the best distance, and the furthest
// checkpoint so the next session can pick up where the last one broke.

import (
	"errors"
	"path/filepath"

	"github.com/frank-515/fox-engine/pkg/save"
)

type record struct {
	Best          int `json:"best_m"`         // furthest distance ever reached, metres
	BestZone      int `json:"best_zone"`      // furthest checkpoint reached (zone index)
	ContinueBalls int `json:"continue_balls"` // balls at that checkpoint
	Runs          int `json:"runs"`
	Smashed       int `json:"smashed"`
	Crystals      int `json:"crystals"`
}

func recordPath() string {
	dir, err := save.Dir("splinter")
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "record.json")
}

// recordCodec versions record.json. Version 0 is the pre-versioned file the
// first release wrote (a bare JSON object); its migration is the identity
// step, so an old save keeps its numbers and is wrapped the next time it is
// written.
var recordCodec = save.Codec{
	Version: 2,
	Migrations: map[int]save.Migration{
		0: func(raw []byte) ([]byte, error) { return raw, nil },
		1: func(raw []byte) ([]byte, error) { return raw, nil },
	},
}

func loadRecord(path string) record {
	var r record
	if path == "" {
		return r
	}
	if _, err := loadWithRecovery(path, recordCodec, &r); err != nil && !errors.Is(err, save.ErrNotExist) {
		// A damaged save is not worth a crash: start clean, the next write heals it.
		return record{}
	}
	return r
}

func saveRecord(path string, r record) {
	if path == "" {
		return
	}
	_ = saveWithBackup(path, recordCodec, r)
}
