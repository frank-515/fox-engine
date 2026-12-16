package game

import (
	"os"
	"testing"

	"github.com/frank-515/fox-engine/pkg/save"
)

// TestPlatformerPersistsToTheAutosaveSlot: progress goes to slot 0 of a slotted
// store, not to the old single file. The temp dir keeps the player's real save out
// of a test run.
func TestPlatformerPersistsToTheAutosaveSlot(t *testing.T) {
	w := NewWorld(WorldOptions{NoSave: true, Deterministic: true})
	defer w.Close()

	dir := t.TempDir()
	w.g.slots = save.Slotted{Dir: dir, Codec: saveCodec, Count: 3}
	w.g.save.ClearsTotal = 4
	w.g.persist()

	if _, err := os.Stat(w.g.slots.Path(save.Auto)); err != nil {
		t.Fatalf("no autosave written: %v", err)
	}
	var back saveFile
	if _, err := w.g.slots.Load(save.Auto, &back); err != nil {
		t.Fatal(err)
	}
	if back.ClearsTotal != 4 {
		t.Fatalf("clears = %d, want 4", back.ClearsTotal)
	}
	if w.g.saveNote == "" {
		t.Fatal("a save said nothing")
	}
}

// TestPlatformerApplySaveReentersTheSavedLevel: loading a slot has to put the
// player where the slot says, not where they were standing.
func TestPlatformerApplySaveReentersTheSavedLevel(t *testing.T) {
	w := NewWorld(WorldOptions{NoSave: true, Deterministic: true})
	defer w.Close()

	// Init runs on the first step: the level is chosen there, from the save.
	if _, err := w.Advance(0); err != nil {
		t.Fatal(err)
	}
	if w.g.cur.name != "hills" {
		t.Fatalf("started in %q, want hills", w.g.cur.name)
	}
	if err := w.g.applySave(saveFile{Level: "cave", ClearsTotal: 3}); err != nil {
		t.Fatal(err)
	}
	if w.g.cur.name != "cave" {
		t.Fatalf("loaded into %q, want cave", w.g.cur.name)
	}
	if w.g.clears != 3 {
		t.Fatalf("clears = %d, want 3", w.g.clears)
	}
	if w.g.save.Flags == nil {
		t.Fatal("a loaded save left Flags nil: the first pickup would panic")
	}
}

// TestPlatformerSampleSaveScreenHasAllFourUnderstandings: the page is built from
// the game's own store, and a game with no store has no page (a capture run must
// not invent one).
func TestPlatformerSavePageFollowsTheStore(t *testing.T) {
	w := NewWorld(WorldOptions{NoSave: true, Deterministic: true})
	defer w.Close()

	if w.g.slots.Dir != "" {
		t.Fatal("a no-save world built a store")
	}
	if page := w.g.savePage(480, 270); page != nil {
		t.Fatal("a no-save world offered a save page")
	}
	w.g.slots = save.Slotted{Dir: t.TempDir(), Codec: saveCodec, Count: 3}
	if page := w.g.savePage(480, 270); page == nil {
		t.Fatal("a world with a store offered no save page")
	}
}
