package save

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func store(t *testing.T) Slotted {
	t.Helper()
	return Slotted{Dir: t.TempDir(), Codec: codec(), Count: 3}
}

// The basic loop, with the metadata that makes a save screen a screen and not a
// list of numbers.
func TestSlotRoundTripKeepsMeta(t *testing.T) {
	s := store(t)
	want := prog{Level: "cave", ClearsTotal: 7}
	when := time.Date(2026, 12, 16, 10, 30, 0, 0, time.UTC)
	if err := s.Save(2, Meta{When: when, Scene: "cave 3", Play: 412}, want); err != nil {
		t.Fatalf("save: %v", err)
	}
	var got prog
	m, err := s.Load(2, &got)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got != want {
		t.Fatalf("loaded %+v, want %+v", got, want)
	}
	if !m.When.Equal(when) || m.Scene != "cave 3" || m.Play != 412 {
		t.Fatalf("meta = %+v", m)
	}
}

// A slot written by an older build has to migrate on read, exactly like the single
// file used to: the slot layer must not become a hole in the migration promise.
func TestSlotLoadMigratesAnOldBody(t *testing.T) {
	s := store(t)
	legacy := write(t, t.TempDir(), `{"level":"cave","clears":12}`)
	data, err := os.ReadFile(legacy)
	if err != nil {
		t.Fatal(err)
	}
	// Copy the pre-version body straight into slot 1, the way an adopted file lands.
	if err := WriteBytes(s.Path(1), data); err != nil {
		t.Fatal(err)
	}
	var got prog
	if _, err := s.Load(1, &got); err != nil {
		t.Fatalf("load of a legacy slot: %v", err)
	}
	if got.Level != "cave" || got.ClearsTotal != 12 {
		t.Fatalf("migration lost the body: %+v", got)
	}
}

// An upgrading player finds their progress in slot 1, with a note that says where
// it came from, and the old file is still there.
func TestAdoptLegacySaveIntoTheFirstEmptySlot(t *testing.T) {
	s := store(t)
	dir := t.TempDir()
	legacy := write(t, dir, `{"level":"cave","clears":3}`)

	i, err := s.Adopt(legacy, Meta{Scene: "cave"})
	if err != nil {
		t.Fatalf("adopt: %v", err)
	}
	if i != 1 {
		t.Fatalf("adopted into slot %d, want 1", i)
	}
	if !Exists(legacy) {
		t.Fatal("adopt deleted the legacy file")
	}
	var got prog
	if _, err := s.Load(1, &got); err != nil || got.Level != "cave" {
		t.Fatalf("adopted slot does not load: %v %+v", err, got)
	}
	if m := s.meta(1); m.Note == "" {
		t.Fatal("adopted slot has no note saying where it came from")
	}

	// Second adopt fills slot 2, not slot 1 again.
	if i, err := s.Adopt(legacy, Meta{}); err != nil || i != 2 {
		t.Fatalf("second adopt = slot %d, %v; want 2", i, err)
	}
}

func TestAdoptRefusesToOverwriteWhenFull(t *testing.T) {
	s := store(t)
	legacy := write(t, t.TempDir(), `{"level":"cave"}`)
	for i := 1; i <= 3; i++ {
		if err := s.Save(i, Meta{}, prog{Level: "cave"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Adopt(legacy, Meta{}); !errors.Is(err, ErrSlotsFull) {
		t.Fatalf("adopt into a full store = %v, want ErrSlotsFull", err)
	}
}

func TestAdoptMissingLegacyIsNotExist(t *testing.T) {
	s := store(t)
	if _, err := s.Adopt(filepath.Join(t.TempDir(), "nope.json"), Meta{}); !errors.Is(err, ErrNotExist) {
		t.Fatalf("adopt of a missing file = %v, want ErrNotExist", err)
	}
}

// "Continue" is the autosave when it is the newest thing written, and a slot when
// the player saved more recently by hand.
func TestLatestPicksTheNewestSlot(t *testing.T) {
	s := store(t)
	base := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	if err := s.Save(Auto, Meta{When: base}, prog{Level: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(2, Meta{When: base.Add(time.Minute)}, prog{Level: "b"}); err != nil {
		t.Fatal(err)
	}
	if i, ok := s.Latest(); !ok || i != 2 {
		t.Fatalf("latest = %d, %v; want 2", i, ok)
	}
	if err := s.Save(Auto, Meta{When: base.Add(time.Hour)}, prog{Level: "c"}); err != nil {
		t.Fatal(err)
	}
	if i, _ := s.Latest(); i != Auto {
		t.Fatalf("latest = %d after a newer autosave, want %d", i, Auto)
	}
	if _, ok := store(t).Latest(); ok {
		t.Fatal("an empty store reported a latest slot")
	}
}

func TestSlotDeleteIsIdempotentAndDropsMeta(t *testing.T) {
	s := store(t)
	if err := s.Save(3, Meta{Scene: "cave"}, prog{}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(3); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.Delete(3); err != nil {
		t.Fatalf("second delete: %v", err)
	}
	if Exists(s.Path(3)) {
		t.Fatal("slot file survived the delete")
	}
	if m := s.meta(3); !m.When.IsZero() {
		t.Fatalf("metadata survived the delete: %+v", m)
	}
}

// A save copied in by hand has no index entry. Listing it must still show a time,
// or the row looks empty and the player cannot tell it is there.
func TestListInfersTimeForUnindexedFiles(t *testing.T) {
	s := store(t)
	if err := WriteBytes(s.Path(1), []byte(`{"version":1,"data":{}}`)); err != nil {
		t.Fatal(err)
	}
	list := s.List()
	if len(list) != 4 {
		t.Fatalf("list has %d rows, want 4 (auto + 3)", len(list))
	}
	if !list[1].Exists || list[1].Meta.When.IsZero() {
		t.Fatalf("unindexed slot 1 = %+v, want exists with a time", list[1])
	}
	if list[0].Index != Auto || list[0].Exists {
		t.Fatalf("first row is not the empty autosave: %+v", list[0])
	}
}

func TestSlotRangeIsChecked(t *testing.T) {
	s := store(t)
	for _, i := range []int{-1, 4} {
		if err := s.Save(i, Meta{}, prog{}); !errors.Is(err, ErrNoSlot) {
			t.Fatalf("save into slot %d = %v, want ErrNoSlot", i, err)
		}
	}
}
