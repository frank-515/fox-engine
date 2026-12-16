package main

import (
	"testing"

	"github.com/frank-515/fox-engine/internal/demos"
)

// The picker's rows are the demo table, not a copy of it. A sixth demo added to
// internal/demos has to appear here with no edit to this file.
func TestMenuRowsAreTheDemoTable(t *testing.T) {
	m := newMenuModel(demos.All())
	if len(m.rows) != len(demos.All()) {
		t.Fatalf("picker has %d rows, table has %d", len(m.rows), len(demos.All()))
	}
	for i, d := range demos.All() {
		if m.rows[i].Name != d.Name || m.rows[i].Dir != d.Dir {
			t.Errorf("row %d = %+v, want %+v", i, m.rows[i], d)
		}
	}
	// Every row must be able to say what it is: an empty summary draws an empty
	// line and reads like a bug.
	for _, d := range demos.All() {
		if d.Summary == "" {
			t.Errorf("%s has no summary to show", d.Name)
		}
	}
}

// Wrapping is the behaviour that makes ↑ on the first row useful. Off-by-one
// here is invisible until someone flicks the wheel past the top.
func TestMenuCursorWrapsBothWays(t *testing.T) {
	m := newMenuModel(demos.All())
	n := len(m.rows)

	m.Move(-1)
	if m.cursor != n-1 {
		t.Errorf("↑ from the first row = %d, want %d", m.cursor, n-1)
	}
	m.Move(1)
	if m.cursor != 0 {
		t.Errorf("↓ from the last row = %d, want 0", m.cursor)
	}
	m.Move(n + 1)
	if m.cursor != 1 {
		t.Errorf("↓ past a whole lap = %d, want 1", m.cursor)
	}
	if got := m.Choose(); got != m.rows[1].Name {
		t.Errorf("Choose = %q, want %q", got, m.rows[1].Name)
	}
}

// A click has to land on the row drawn under the mouse. Sharing rowRect between
// drawing and hit testing is what guarantees that; this test pins the mapping.
func TestMenuRowAtMatchesTheRowRect(t *testing.T) {
	m := newMenuModel(demos.All())
	for i := range m.rows {
		r := rowRect(i)
		mid := r.Min.Add(r.Max).Div(2)
		if got := m.RowAt(mid.X, mid.Y); got != i {
			t.Errorf("click at %v (middle of row %d) hit row %d", mid, i, got)
		}
	}
	// Above the first row and below the last there is no row; a hit test that
	// clamps would start the wrong demo from a click on the title.
	if got := m.RowAt(menuW/2, 10); got != -1 {
		t.Errorf("click on the title hit row %d", got)
	}
	if got := m.RowAt(menuW/2, menuH-10); got != -1 {
		t.Errorf("click on the help line hit row %d", got)
	}
}

// Rows must fit in the window they are drawn in: a sixth demo would be the one
// that pushes the last row under the help line, and nothing would say so.
func TestMenuRowsFitInTheWindow(t *testing.T) {
	last := rowRect(len(demos.All()) - 1)
	if last.Max.Y > menuH-40 {
		t.Fatalf("last row ends at y=%d, leaving no room for the help line in a %d-high window",
			last.Max.Y, menuH)
	}
	if last.Max.Y > menuH {
		t.Fatalf("last row ends at y=%d, past the bottom of a %d-high window", last.Max.Y, menuH)
	}
}

// Choosing with nothing to choose must not look like a choice: it returns "" and
// the caller stays in the window instead of starting demo #0.
func TestMenuChooseOnEmptyTable(t *testing.T) {
	m := newMenuModel(nil)
	if got := m.Choose(); got != "" {
		t.Errorf("Choose on an empty table = %q, want empty", got)
	}
	m.Move(1) // must not panic on modulo by zero
	if m.cursor != 0 {
		t.Errorf("cursor moved on an empty table: %d", m.cursor)
	}
}
