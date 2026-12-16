package ui

import (
	"image"
	"testing"
)

// allKinds is every Kind this package declares. A new widget added to node.go
// and forgotten here fails the completeness test below, which is the point: the
// table is only a single source of truth if a missing row is an error.
var allKinds = []Kind{
	Panel, Label, Button, Toggle, Slider, Options,
	Window, List, Slot, Progress, Separator, Sprite, Field, Grid, Custom,
}

func TestEveryKindHasABehaviour(t *testing.T) {
	for _, k := range allKinds {
		if _, ok := kindTable[k]; !ok {
			t.Errorf("kind %q has no entry in kindTable: it would be invisible to picking, focus and dumping", k)
		}
	}
	if len(kindTable) != len(allKinds) {
		t.Errorf("kindTable has %d entries for %d kinds: a row is for a kind that no longer exists",
			len(kindTable), len(allKinds))
	}
}

// The membership rules that used to live in six switches, pinned.
func TestBehaviourMembership(t *testing.T) {
	cases := []struct {
		kind      Kind
		pickable  bool
		focusable bool
	}{
		{Button, true, true},
		{Toggle, true, true},
		{Slider, true, true},
		{Options, true, true},
		{List, true, true},
		{Grid, true, true},
		{Field, true, true},
		// A window is a drag handle, never a keyboard stop.
		{Window, true, false},
		// Decoration.
		{Panel, false, false},
		{Label, false, false},
		{Progress, false, false},
		{Separator, false, false},
		{Sprite, false, false},
	}
	for _, c := range cases {
		n := &Node{Kind: c.kind, Rect: image.Rect(0, 0, 10, 10)}
		if got := n.Pickable(); got != c.pickable {
			t.Errorf("%s pickable = %v, want %v", c.kind, got, c.pickable)
		}
		if got := n.Focusable(); got != c.focusable {
			t.Errorf("%s focusable = %v, want %v", c.kind, got, c.focusable)
		}
	}
}

// Custom and Slot are conditional: a decoration stays decoration, and an empty
// slot that neither gives nor takes an item is not a stop on the tab ring.
func TestBehaviourIsConditional(t *testing.T) {
	decoration := &Node{Kind: Custom, Rect: image.Rect(0, 0, 10, 10)}
	if decoration.Pickable() || decoration.Focusable() {
		t.Fatal("a custom node without Press is decoration")
	}
	clickable := &Node{Kind: Custom, Press: func(*Node) {}, Rect: image.Rect(0, 0, 10, 10)}
	if !clickable.Pickable() || !clickable.Focusable() {
		t.Fatal("a custom node with Press is a control")
	}

	empty := &Node{Kind: Slot, Rect: image.Rect(0, 0, 10, 10)}
	if empty.Focusable() {
		t.Fatal("an inert slot is not focusable")
	}
	taking := &Node{Kind: Slot, Drop: func(*Node, *Item, *Node) bool { return true }, Rect: image.Rect(0, 0, 10, 10)}
	if !taking.Focusable() {
		t.Fatal("a slot that accepts drops is focusable")
	}
}

// Hidden and disabled nodes are out of reach whatever their kind says.
func TestHiddenAndDisabledAreNotFocusable(t *testing.T) {
	hidden := &Node{Kind: Button, Hidden: true, Rect: image.Rect(0, 0, 10, 10)}
	disabled := &Node{Kind: Button, Disabled: true, Rect: image.Rect(0, 0, 10, 10)}
	if hidden.Focusable() || disabled.Focusable() {
		t.Fatal("hidden or disabled nodes must not take focus")
	}
	if hidden.Pickable() {
		t.Fatal("hidden nodes must not be pickable")
	}
}

// A step fires Changed only when something actually moved; this is what keeps a
// one-item options row from spamming the game on every arrow press.
func TestStepFiresChangedOnlyOnRealMove(t *testing.T) {
	changed := 0
	list := &Node{Kind: List, Items: []string{"a", "b"}, Rect: image.Rect(0, 0, 10, 10)}
	list.Changed = func(*Node) { changed++ }
	list.Nudge(1)
	if list.Index != 1 || changed != 1 {
		t.Fatalf("down one row: index %d, changed %d", list.Index, changed)
	}
	list.Nudge(1) // already at the bottom
	if list.Index != 1 || changed != 1 {
		t.Fatalf("pushing past the end must not report a change: index %d, changed %d", list.Index, changed)
	}

	toggle := &Node{Kind: Toggle, Rect: image.Rect(0, 0, 10, 10)}
	toggle.Changed = func(*Node) { changed++ }
	toggle.Nudge(1)
	toggle.Nudge(1) // same direction twice is not a new change
	if !toggle.On || changed != 2 {
		t.Fatalf("toggle: on %v, changed %d", toggle.On, changed)
	}
}
