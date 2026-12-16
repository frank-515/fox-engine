// Slots: more than one save, and a name on each.
//
// One file per game is what the platformer shipped, and it fails in the two ways a
// player notices: there is nowhere to experiment ("if I take the other door" costs
// the only run there is), and there is no autosave, so a crash costs the session.
// The mechanics here are small on purpose — a directory, a fixed set of names, and
// one index file that says what is in each — because the interesting part of saves
// is the migration, and that already lives in migrate.go.
//
// Meta is kept in a sidecar index rather than inside the save body. Writing it into
// the body would mean every game's schema has a reserved key, and a migration step
// written before the field existed would have to preserve something it never heard
// of. A separate file is one more atomic write and no interference at all.
package save

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// ErrNoSlot means the slot number is outside the range this store offers.
var ErrNoSlot = errors.New("save: no such slot")

// ErrSlotsFull means there was nothing to adopt a legacy save into: every slot is
// taken, and overwriting one silently is exactly the kind of surprise this package
// exists to avoid.
var ErrSlotsFull = errors.New("save: all slots are full")

// Meta is what a save screen shows without loading the save: when it was written,
// where the player was, how long they had been playing.
type Meta struct {
	When  time.Time `json:"when"`
	Scene string    `json:"scene,omitempty"`
	Play  float64   `json:"play,omitempty"`
	Note  string    `json:"note,omitempty"`
}

// SlotInfo is one row of a save screen.
type SlotInfo struct {
	Index int
	Meta  Meta
	// Exists is whether there is a file. Meta may be zero for a file that predates
	// the index — it was written by another build, or copied in by hand — in which
	// case the file's modification time is the best answer available.
	Exists bool
}

// Slotted is a save directory with numbered slots. Slot 0 is the autosave; 1..Count
// are the player's.
type Slotted struct {
	Dir   string
	Codec Codec
	Count int
}

// Auto is the autosave slot.
const Auto = 0

// indexName is the sidecar that remembers what each slot holds.
const indexName = "slots.json"

// slotFile is the on-disk name of a slot. The number is in the name so a player can
// copy one out of the directory without a tool.
func slotFile(i int) string { return "slot-" + strconv.Itoa(i) + ".json" }

// Path is where slot i lives.
func (s Slotted) Path(i int) string { return filepath.Join(s.Dir, slotFile(i)) }

// Count_ is the number of player slots; Count is the field, so this is the accessor
// a caller uses without caring whether the zero value means "the default".
func (s Slotted) Slots() int {
	if s.Count <= 0 {
		return 3
	}
	return s.Count
}

func (s Slotted) check(i int) error {
	if i < 0 || i > s.Slots() {
		return fmt.Errorf("%w: %d (have 0..%d)", ErrNoSlot, i, s.Slots())
	}
	return nil
}

// Save writes v into slot i and records when and where.
func (s Slotted) Save(i int, m Meta, v any) error {
	if err := s.check(i); err != nil {
		return err
	}
	if m.When.IsZero() {
		m.When = time.Now()
	}
	if err := s.Codec.Save(s.Path(i), v); err != nil {
		return err
	}
	return s.setMeta(i, m)
}

// Load reads slot i into v, running any migrations the file needs, and returns the
// metadata that was stored beside it.
func (s Slotted) Load(i int, v any) (Meta, error) {
	if err := s.check(i); err != nil {
		return Meta{}, err
	}
	if err := s.Codec.Load(s.Path(i), v); err != nil {
		return Meta{}, err
	}
	return s.meta(i), nil
}

// Delete removes slot i. Missing is success: "forget this" should never fail
// because there was nothing to forget.
func (s Slotted) Delete(i int) error {
	if err := s.check(i); err != nil {
		return err
	}
	if err := Remove(s.Path(i)); err != nil {
		return err
	}
	idx := s.readIndex()
	delete(idx, strconv.Itoa(i))
	return s.writeIndex(idx)
}

// List reports every slot, empty ones included, in display order: autosave first.
func (s Slotted) List() []SlotInfo {
	out := make([]SlotInfo, 0, s.Slots()+1)
	for i := 0; i <= s.Slots(); i++ {
		info := SlotInfo{Index: i, Meta: s.meta(i)}
		if st, err := os.Stat(s.Path(i)); err == nil {
			info.Exists = true
			if info.Meta.When.IsZero() {
				info.Meta.When = st.ModTime()
			}
		}
		out = append(out, info)
	}
	return out
}

// Latest is the most recently written slot, which is what "继续游戏" means. Ties go
// to the autosave: it is the one that reflects where the player actually stopped.
func (s Slotted) Latest() (int, bool) {
	best, found := -1, false
	var when time.Time
	for _, sl := range s.List() {
		if !sl.Exists {
			continue
		}
		if !found || sl.Meta.When.After(when) {
			best, when, found = sl.Index, sl.Meta.When, true
		}
	}
	return best, found
}

// Adopt copies a single-file save from before slots into the first empty player
// slot, so an upgrading player keeps their progress. The legacy file is left where
// it is: this is a copy, and deleting the only other copy of someone's progress is
// not a decision a save package should make on its own.
func (s Slotted) Adopt(legacy string, m Meta) (int, error) {
	data, err := os.ReadFile(legacy)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, ErrNotExist
		}
		return 0, fmt.Errorf("save: read legacy %s: %w", legacy, err)
	}
	for i := 1; i <= s.Slots(); i++ {
		if !Exists(s.Path(i)) {
			if err := WriteBytes(s.Path(i), data); err != nil {
				return 0, err
			}
			if m.When.IsZero() {
				m.When = time.Now()
			}
			m.Note = "从单文件存档迁入"
			if err := s.setMeta(i, m); err != nil {
				return 0, err
			}
			return i, nil
		}
	}
	return 0, ErrSlotsFull
}

// meta is the stored metadata for slot i, or the zero value when the index has
// nothing (an adopted file, a newer build's slot, a hand-copied save).
func (s Slotted) meta(i int) Meta {
	return s.readIndex()[strconv.Itoa(i)]
}

func (s Slotted) setMeta(i int, m Meta) error {
	idx := s.readIndex()
	idx[strconv.Itoa(i)] = m
	return s.writeIndex(idx)
}

// readIndex is deliberately forgiving: a corrupt index costs the timestamps, not
// the saves. Reporting it to the player would be noise — the slots still load.
func (s Slotted) readIndex() map[string]Meta {
	out := map[string]Meta{}
	data, err := os.ReadFile(filepath.Join(s.Dir, indexName))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(data, &out)
	return out
}

func (s Slotted) writeIndex(idx map[string]Meta) error {
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return fmt.Errorf("save: encode index: %w", err)
	}
	return WriteBytes(filepath.Join(s.Dir, indexName), append(data, '\n'))
}
