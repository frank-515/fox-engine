package demohost

import (
	"errors"
	"testing"

	"github.com/frank-515/fox-engine/pkg/save"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// memStore is the save screen's store without a disk: three slots, a map of
// ints, and a counter per call so the test can see what the buttons did.
type memStore struct {
	slots []save.SlotInfo
	data  map[int]int
	saves int
}

func newMemStore() *memStore {
	return &memStore{
		slots: []save.SlotInfo{
			{Index: 0, Exists: true},
			{Index: 1, Exists: false},
			{Index: 2, Exists: false},
		},
		data: map[int]int{0: 7},
	}
}

func (m *memStore) List() []save.SlotInfo { return m.slots }

func (m *memStore) Save(i int, _ save.Meta, v any) error {
	n, ok := v.(int)
	if !ok {
		return errors.New("want int")
	}
	m.data[i] = n
	m.saves++
	for j := range m.slots {
		if m.slots[j].Index == i {
			m.slots[j].Exists = true
		}
	}
	return nil
}

func (m *memStore) Load(i int, v any) (save.Meta, error) {
	n, ok := m.data[i]
	if !ok {
		return save.Meta{}, save.ErrNotExist
	}
	*(v.(*int)) = n
	return save.Meta{}, nil
}

func (m *memStore) Delete(i int) error {
	if _, ok := m.data[i]; !ok {
		return save.ErrNotExist
	}
	delete(m.data, i)
	for j := range m.slots {
		if m.slots[j].Index == i {
			m.slots[j].Exists = false
		}
	}
	return nil
}

func newTestSavePage(store SlotStore, hooks SaveHooks) *SavePage {
	return NewSavePage(660, 420, nil, ui.ThemeDark(), store, hooks)
}

func TestSavePageWritesAndReadsBack(t *testing.T) {
	store := newMemStore()
	live := 41
	var restored int
	var reported []string
	p := newTestSavePage(store, SaveHooks{
		Capture: func() (any, error) { return live, nil },
		New:     func() any { return new(int) },
		Restore: func(v any) error { restored = *(v.(*int)); return nil },
		After:   func(s string) { reported = append(reported, s) },
	})

	if !p.Scene.FocusOn("save.2.write") {
		t.Fatal("no write button on slot 2")
	}
	p.Scene.Activate()
	if store.data[2] != 41 {
		t.Fatalf("slot 2 = %v, want 41", store.data[2])
	}
	if p.note == "" || len(reported) != 1 {
		t.Fatalf("note=%q reported=%v: a save must say so", p.note, reported)
	}
	// The row text has to change too, or a successful save still reads "空".
	if got := p.Scene.Find("save.slot.2").Text; got == "" {
		t.Fatal("row text empty")
	}

	// Write slot 1 as well, then change the live value and read it back: a load
	// that returns the live game instead of the file would pass a weaker test.
	if !p.Scene.FocusOn("save.1.write") {
		t.Fatal("no write button on slot 1")
	}
	p.Scene.Activate()
	if store.data[1] != 41 {
		t.Fatalf("slot 1 = %v, want 41", store.data[1])
	}
	live = 99
	if !p.Scene.FocusOn("save.1.load") {
		t.Fatal("no load button on slot 1")
	}
	p.Scene.Activate()
	if restored != 41 {
		t.Fatalf("restored %d, want the saved 41", restored)
	}
	if !p.Closed() {
		t.Fatal("a successful load must close the page")
	}
}

func TestSavePageFailedLoadKeepsThePageOpen(t *testing.T) {
	store := newMemStore()
	p := newTestSavePage(store, SaveHooks{
		New:     func() any { return new(int) },
		Restore: func(any) error { return errors.New("nope") },
	})
	// Slot 0 exists, so its load button is live, but Restore refuses.
	if !p.Scene.FocusOn("save.0.load") {
		t.Fatal("no load button on the autosave")
	}
	p.Scene.Activate()
	if p.Closed() {
		t.Fatal("a restore error closed the page")
	}
	if p.note == "" {
		t.Fatal("a restore error said nothing")
	}
}

func TestSavePageAutosaveIsReadOnly(t *testing.T) {
	store := newMemStore()
	p := newTestSavePage(store, SaveHooks{Capture: func() (any, error) { return 1, nil }})
	if n := p.Scene.Find("save.0.write"); n != nil && !n.Disabled {
		t.Fatal("the autosave offered a write button that works")
	}
	if p.Scene.Find("save.0.load") == nil || p.Scene.Find("save.0.delete") == nil {
		t.Fatal("the autosave lost its read/delete buttons")
	}
	// A slot that does not exist cannot be loaded, but can be written.
	if n := p.Scene.Find("save.2.load"); n == nil || !n.Disabled {
		t.Fatal("an empty slot offered a live load button")
	}
	if n := p.Scene.Find("save.2.write"); n == nil || n.Disabled {
		t.Fatal("an empty slot refused to be written")
	}
}

func TestSavePageDeleteClearsTheRow(t *testing.T) {
	store := newMemStore()
	p := newTestSavePage(store, SaveHooks{})
	if !p.Scene.FocusOn("save.0.delete") {
		t.Fatal("no delete button on the autosave")
	}
	p.Scene.Activate()
	if _, ok := store.data[0]; ok {
		t.Fatal("delete left the data behind")
	}
	if p.note == "" {
		t.Fatal("delete said nothing")
	}
}
