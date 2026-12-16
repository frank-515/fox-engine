package ui

import (
	"image"
	"testing"
)

// navScene builds a scene with three buttons and one focused-by-default field so a
// traversal test has something to walk in both directions.
func navScene(t *testing.T) (*Scene, *Node, *Node, *Node) {
	t.Helper()
	f := loadFont(t)
	sc := NewScene(320, 200, ThemeDark(), f.Face(), f.LineHeight())
	a := &Node{Kind: Button, Name: "a", Rect: image.Rect(0, 0, 80, 20), Text: "a"}
	b := &Node{Kind: Button, Name: "b", Rect: image.Rect(0, 24, 80, 44), Text: "b"}
	c := &Node{Kind: Button, Name: "c", Rect: image.Rect(0, 48, 80, 68), Text: "c"}
	sc.Add(a, b, c)
	return sc, a, b, c
}

func TestTabWalksTheRingAndWraps(t *testing.T) {
	sc, a, b, c := navScene(t)
	// The scene starts with the first focusable control focused, so the first Tab
	// is the second control: the ring is a position, not a history.
	steps := []*Node{b, c, a, b}
	for i, want := range steps {
		sc.Update(Input{Tab: 1})
		if got := sc.Focused(); got != want {
			t.Fatalf("step %d: focus is %v, want %v", i, got.Name, want.Name)
		}
	}
	if !sc.FocusRing() {
		t.Fatal("Tab must raise the focus ring: a keyboard user needs to see where they are")
	}
}

func TestShiftTabGoesBackwards(t *testing.T) {
	sc, a, b, c := navScene(t)
	sc.FocusOn("a")
	sc.Update(Input{Tab: -1})
	if got := sc.Focused(); got != c {
		t.Fatalf("Shift+Tab from the first control wrapped to %v, want c", got.Name)
	}
	sc.Update(Input{Tab: -1})
	if got := sc.Focused(); got != b {
		t.Fatalf("second Shift+Tab landed on %v, want b", got.Name)
	}
	sc.Update(Input{Tab: 1})
	if got := sc.Focused(); got != c || a == c {
		t.Fatalf("going forward again landed on %v, want c", got.Name)
	}
}

func TestTabSkipsDisabledHiddenAndModalShadowed(t *testing.T) {
	sc, a, b, c := navScene(t)
	b.Disabled = true
	sc.FocusOn("a")
	sc.Update(Input{Tab: 1})
	if got := sc.Focused(); got != c {
		t.Fatalf("disabled b took the focus: %v", got.Name)
	}
	_ = a

	c.Hidden = true
	sc.FocusOn("a")
	sc.Update(Input{Tab: 1})
	if got := sc.Focused(); got != a {
		t.Fatalf("hidden c took the focus: %v", got.Name)
	}

	dialog := &Node{Kind: Button, Name: "ok", Rect: image.Rect(100, 100, 160, 120)}
	sc.Add(dialog)
	sc.SetModal(dialog)
	sc.Update(Input{Tab: 1})
	if got := sc.Focused(); got != dialog {
		t.Fatalf("outside a modal the ring must not reach: %v", got.Name)
	}
}

func TestClickLowersTheFocusRing(t *testing.T) {
	sc, _, b, _ := navScene(t)
	sc.SetFocusRing(true)
	sc.Update(Input{Mouse: image.Pt(10, 30), Pressed: true})
	if sc.FocusRing() {
		t.Fatal("a mouse press must hide the ring: the pointer is the focus now")
	}
	if sc.Focused() != b {
		t.Fatalf("the press did not focus b: %v", sc.Focused())
	}
}

func TestCancelDismissesTheModalFirst(t *testing.T) {
	sc, a, _, _ := navScene(t)
	dialog := &Node{Kind: Button, Name: "ok", Rect: image.Rect(0, 100, 80, 120)}
	sc.Add(dialog)
	sc.SetModal(dialog)
	sc.FocusOn("ok")

	if got := sc.Cancel(); got != dialog {
		t.Fatalf("Cancel returned %v, want the dialog", got)
	}
	if !dialog.Hidden || sc.Modal() != nil {
		t.Fatal("the dialog is still up after Cancel")
	}
	if sc.Focused() == dialog {
		t.Fatal("the focus stayed on a hidden control")
	}
	// The second Cancel has no window to close and must reach the host hook.
	called := 0
	sc.OnCancel = func() bool { called++; return true }
	sc.Cancel()
	if called != 1 {
		t.Fatalf("OnCancel ran %d times, want 1", called)
	}
	_ = a
}

func TestCancelClosesTheFrontWindowNotTheBack(t *testing.T) {
	sc, _, _, _ := navScene(t)
	back := &Node{Kind: Window, Name: "back", Rect: image.Rect(0, 0, 100, 60)}
	front := &Node{Kind: Window, Name: "front", Rect: image.Rect(10, 10, 110, 70)}
	sc.Add(back, front)

	if got := sc.Cancel(); got != front {
		t.Fatalf("Cancel closed %v, want the front window", got)
	}
	if !front.Hidden {
		t.Fatal("front window still visible")
	}
	if sc.Focused() == front {
		t.Fatal("the focus stayed on a closed window")
	}
	if got := sc.Cancel(); got != back {
		t.Fatalf("second Cancel closed %v, want the one behind", got)
	}
	if got := sc.Cancel(); got != nil {
		t.Fatalf("third Cancel closed %v, but there is nothing left", got)
	}
}

func TestArrowKeysStillMoveFocusAndActivateRuns(t *testing.T) {
	sc, a, b, _ := navScene(t)
	sc.FocusOn("a")
	sc.Update(Input{KeyDown: true})
	if sc.Focused() != b {
		t.Fatalf("down arrow went to %v", sc.Focused().Name)
	}
	pressed := 0
	b.Press = func(*Node) { pressed++ }
	sc.Update(Input{Activate: true})
	if pressed != 1 {
		t.Fatalf("Activate on the focused button ran %d times", pressed)
	}
	if !sc.FocusRing() {
		t.Fatal("arrow navigation is keyboard navigation and must show the ring")
	}
	_ = a
}

func TestFieldOwnsTheHorizontalKeys(t *testing.T) {
	f := loadFont(t)
	field := &Node{Kind: Field, Name: "in", Rect: image.Rect(0, 0, 200, 18), Text: "abc"}
	btn := &Node{Kind: Button, Name: "go", Rect: image.Rect(0, 40, 80, 60), Text: "go"}
	sc := NewScene(320, 200, ThemeDark(), f.Face(), f.LineHeight())
	sc.SetFont(f)
	sc.Add(field, btn)
	sc.FocusOn("in")

	// Caret is seeded at the end; one left arrow walks inside the text and the
	// focus must not leave the field.
	sc.Update(Input{KeyLeft: true})
	if sc.Focused() != field {
		t.Fatalf("the left arrow left the field: %v", sc.Focused().Name)
	}
	if field.Caret != 2 {
		t.Fatalf("caret is %d after one left arrow, want 2", field.Caret)
	}
	// Up/down still leave, because a field has no rows.
	sc.Update(Input{KeyDown: true})
	if sc.Focused() != btn {
		t.Fatalf("the down arrow did not leave the field: %v", sc.Focused().Name)
	}
}
