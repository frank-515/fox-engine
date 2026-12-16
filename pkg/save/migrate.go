// Migration: the half of saving that outlives the code that wrote the file.
//
// A save is a promise to a player who has already played. Renaming a struct
// field breaks that promise silently — json.Unmarshal leaves the field at zero,
// the player's 30 clears become 0, and nothing anywhere reports an error. The
// fix is not discipline, it is a number in the file and a chain of steps that
// carries an old file up to the current schema.

package save

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// ErrNewer is returned when the file was written by a build with a higher schema
// number than this one. Loading it anyway would read half the fields and write
// the loss back on the next save, so it is refused instead.
var ErrNewer = errors.New("save: file is from a newer build")

// Migration carries a document from version N to version N+1. It receives the
// stored body (the part below "data", not the envelope) and returns the body the
// next step expects.
//
// It works on bytes, not on the game's struct: a migration must be able to read
// a shape the current code has already forgotten how to declare.
type Migration func(raw []byte) ([]byte, error)

// Codec is a save file plus its schema history.
type Codec struct {
	// Version is the schema this build writes. It must be >= 1: version 0 is
	// reserved for files written before there was a version at all.
	Version int
	// Migrations holds the upgrade steps, keyed by the version they read.
	// Migrations[0] takes a pre-version file to version 1.
	Migrations map[int]Migration
}

// envelope is the file on disk: the body plus the number that says how to read
// it. The body is kept raw so it survives a migration without being re-encoded
// through a struct that may no longer match.
type envelope struct {
	Version int             `json:"version"`
	Data    json.RawMessage `json:"data"`
}

// Save writes v at path with the current version stamped on it.
func (c Codec) Save(path string, v any) error {
	if c.Version < 1 {
		return fmt.Errorf("save: codec version %d is not a real schema (use >= 1)", c.Version)
	}
	body, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("save: encode: %w", err)
	}
	doc := envelope{Version: c.Version, Data: body}
	// Indent the whole thing: a save a person can open and read is a save a bug
	// report can contain.
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("save: encode envelope: %w", err)
	}
	return WriteBytes(path, append(data, '\n'))
}

// Load reads the file at path, migrates its body to the current version and
// decodes it into v. It returns ErrNotExist when there is no file.
func (c Codec) Load(path string, v any) error {
	ver, body, err := c.read(path)
	if err != nil {
		return err
	}
	if ver > c.Version {
		return fmt.Errorf("%w: file v%d, this build v%d", ErrNewer, ver, c.Version)
	}
	for ver < c.Version {
		step, ok := c.Migrations[ver]
		if !ok {
			return fmt.Errorf("save: no migration from version %d to %d (file read by a build that dropped a step)", ver, ver+1)
		}
		body, err = step(body)
		if err != nil {
			return fmt.Errorf("save: migrate v%d -> v%d: %w", ver, ver+1, err)
		}
		ver++
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("save: decode %s: %w", path, err)
	}
	return nil
}

// read returns the stored version and body. A file without a version key is a
// pre-version save: version 0, and the whole document is the body.
func (c Codec) read(path string) (int, json.RawMessage, error) {
	data, err := readFile(path)
	if err != nil {
		return 0, nil, err
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return 0, nil, fmt.Errorf("save: decode %s: %w", path, err)
	}
	rawVer, hasVer := probe["version"]
	rawData, hasData := probe["data"]
	if !hasVer || !hasData {
		// Legacy: the file is the body. Not an error, and not a special case the
		// caller has to know about, because every planted old save looks like it.
		return 0, json.RawMessage(data), nil
	}
	var ver int
	if err := json.Unmarshal(rawVer, &ver); err != nil {
		return 0, nil, fmt.Errorf("save: version in %s: %w", path, err)
	}
	return ver, rawData, nil
}

// readFile is os.ReadFile with "no file" mapped to ErrNotExist, so a caller can
// keep using errors.Is after the codec layer.
func readFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotExist
		}
		return nil, fmt.Errorf("save: read %s: %w", path, err)
	}
	return data, nil
}

// RenameKey is the migration step for the most common break: a field renamed.
// It is exported because a game should not have to write byte surgery to rename
// one key, and because the tests of it are the tests of every such step.
func RenameKey(raw []byte, from, to string) ([]byte, error) {
	return EditKeys(raw, func(m map[string]any) error {
		v, ok := m[from]
		if !ok {
			return nil // already migrated, or never written: both fine
		}
		delete(m, from)
		m[to] = v
		return nil
	})
}

// EditKeys decodes raw into a generic object, hands it to edit and re-encodes.
// Numbers survive as float64, so an edit that changes a value must expect that.
func EditKeys(raw []byte, edit func(map[string]any) error) ([]byte, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("edit: decode: %w", err)
	}
	if m == nil {
		m = map[string]any{}
	}
	if err := edit(m); err != nil {
		return nil, err
	}
	out, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("edit: encode: %w", err)
	}
	return out, nil
}
