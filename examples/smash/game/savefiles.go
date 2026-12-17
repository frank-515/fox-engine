package game

// Save file plumbing shared by settings.json, progress.json and record.json:
// every write keeps the previous good file as a .bak beside the new one, and
// every load that fails (truncated by a power cut, hand-edited into invalid
// JSON, written by a newer build) retries the .bak and restores it. That turns
// "the file was half written when the laptop died" into a recovered session
// instead of a wiped save.

import (
	"errors"
	"os"

	"github.com/frank-515/fox-engine/pkg/save"
)

// saveWithBackup writes v through codec, first copying the existing main file
// to path+".bak". A missing main file leaves any old backup in place.
func saveWithBackup(path string, codec save.Codec, v any) error {
	if path == "" {
		return nil
	}
	if old, err := os.ReadFile(path); err == nil && len(old) > 0 {
		// Only back up a file that decodes as a save envelope at all; a file that
		// is already garbage should not overwrite a good backup.
		if jsonLooksLikeSave(old) {
			_ = save.WriteBytes(path+".bak", old)
		}
	}
	return codec.Save(path, v)
}

// loadWithRecovery loads path, and on any failure (other than a clean write
// error on the backup) retries path+".bak", restores it over the main file and
// reports recovered=true. If neither file loads, err is the original error.
func loadWithRecovery(path string, codec save.Codec, v any) (recovered bool, err error) {
	if path == "" {
		return false, save.ErrNotExist
	}
	err = codec.Load(path, v)
	if err == nil {
		return false, nil
	}
	if errors.Is(err, save.ErrNewer) {
		// Written by a newer build: refuse rather than clobber it with an old backup.
		return false, err
	}
	if errors.Is(err, save.ErrNotExist) {
		// No main file: fall through to the backup in case an interrupted swap
		// left one behind.
		if _, statErr := os.Stat(path + ".bak"); statErr != nil {
			return false, err
		}
	}
	if bakErr := codec.Load(path+".bak", v); bakErr == nil {
		if raw, rerr := os.ReadFile(path + ".bak"); rerr == nil {
			_ = save.WriteBytes(path, raw)
		}
		return true, nil
	}
	return false, err
}

// jsonLooksLikeSave is a cheap sanity check: a save file must at least start
// with '{'. It keeps an obviously junk main file from clobbering a good .bak.
func jsonLooksLikeSave(raw []byte) bool {
	for _, c := range raw {
		switch c {
		case ' ', '\t', '\r', '\n':
			continue
		case '{':
			return true
		default:
			return false
		}
	}
	return false
}
