// Package save writes and reads player progress as JSON.
//
// The interesting part of saving is not json.Marshal, it is not corrupting the
// file the player already has. A crash or a power cut in the middle of a write
// must leave the previous save intact, so every write goes to a temporary file in
// the same directory and is renamed over the target. Rename is atomic on the
// filesystems this engine targets, so a reader either sees the old file or the
// new one, never half of each.
package save

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrNotExist is returned by Load when there is no save yet. A game treats it as
// "start a new run", not as an error to show the player.
var ErrNotExist = errors.New("save: no file")

// Write encodes v as indented JSON and stores it at path, atomically.
func Write(path string, v any) error {
	if path == "" {
		return errors.New("save: empty path")
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("save: encode %s: %w", path, err)
	}
	data = append(data, '\n')
	return WriteBytes(path, data)
}

// WriteBytes stores raw bytes at path with the same atomic swap.
func WriteBytes(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("save: create %s: %w", dir, err)
	}
	// The temp file must live in the target directory: rename cannot cross
	// filesystems, and /tmp is usually a different one.
	f, err := os.CreateTemp(dir, ".save-*")
	if err != nil {
		return fmt.Errorf("save: temp file: %w", err)
	}
	tmp := f.Name()
	// If anything below fails, the temp file must not be left behind.
	defer func() {
		if tmp != "" {
			os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("save: write %s: %w", tmp, err)
	}
	// Sync before rename: without it a power cut can leave a renamed but empty
	// file, which is the one failure mode rename alone does not cover.
	if err := f.Sync(); err != nil {
		f.Close()
		return fmt.Errorf("save: sync %s: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("save: close %s: %w", tmp, err)
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return fmt.Errorf("save: chmod %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("save: rename to %s: %w", path, err)
	}
	tmp = "" // renamed away: the cleanup must not delete it
	return nil
}

// Load decodes the save at path into v. It returns ErrNotExist when the file is
// absent, and a wrapped json error when the file is there but damaged: those are
// different situations for a game, and a caller should be able to tell them apart
// with errors.Is(err, save.ErrNotExist).
func Load(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return ErrNotExist
		}
		return fmt.Errorf("save: read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("save: decode %s: %w", path, err)
	}
	return nil
}

// Exists reports whether a save file is present.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Remove deletes a save, missing file included: "forget my progress" should never
// fail because there was nothing to forget.
func Remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("save: remove %s: %w", path, err)
	}
	return nil
}

// Dir is where a game keeps its saves: the user configuration directory for the
// platform, under the game's own name. On macOS that is
// ~/Library/Application Support/<app>.
func Dir(app string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("save: user config dir: %w", err)
	}
	return filepath.Join(base, app), nil
}

// Path joins a save name onto a game directory, creating nothing.
func Path(dir, name string) string { return filepath.Join(dir, name) }
