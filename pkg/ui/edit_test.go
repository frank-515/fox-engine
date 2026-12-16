package ui

import (
	"image"
	"testing"
)

// editScene is one field, focused, at the start of a known caret.
func editScene(t *testing.T, text string) (*Scene, *Node) {
	t.Helper()
	f := loadFont(t)
	field := &Node{Kind: Field, Name: "in", Rect: image.Rect(0, 0, 200, 18), Text: text}
	sc := NewScene(320, 200, ThemeDark(), f.Face(), f.LineHeight())
	sc.SetFont(f)
	sc.Add(field)
	sc.FocusOn("in")
	return sc, field
}

func TestCaretStartsAtTheEndAndTypeAppends(t *testing.T) {
	sc, field := editScene(t, "hello")
	if field.Caret != 5 || field.Anchor >= 0 {
		t.Fatalf("seed caret %d anchor %d, want 5 and no selection", field.Caret, field.Anchor)
	}
	sc.Update(Input{Typed: []rune("!")})
	if field.Text != "hello!" {
		t.Fatalf("typing appended as %q", field.Text)
	}
}

func TestHomeEndAndInsertInTheMiddle(t *testing.T) {
	sc, field := editScene(t, "hello")
	sc.Update(Input{Home: true})
	if field.Caret != 0 {
		t.Fatalf("Home left the caret at %d", field.Caret)
	}
	sc.Update(Input{Typed: []rune(">")})
	if field.Text != ">hello" {
		t.Fatalf("insert at the start gave %q", field.Text)
	}
	sc.Update(Input{End: true})
	sc.Update(Input{Typed: []rune("<")})
	if field.Text != ">hello<" {
		t.Fatalf("insert at the end gave %q", field.Text)
	}
	sc.Update(Input{Home: true, KeyRight: true})
	// Home and Right in one frame: the motion is one step, not two, because both
	// arrive as state for the same frame.
	if field.Caret != 1 {
		t.Fatalf("home then right left the caret at %d, want 1", field.Caret)
	}
}

func TestShiftArrowSelectsAndTypingReplaces(t *testing.T) {
	sc, field := editScene(t, "abcdef")
	sc.Update(Input{Home: true})
	for i := 0; i < 3; i++ {
		sc.Update(Input{KeyRight: true, Shift: true})
	}
	if got := field.selection(); got != "abc" {
		t.Fatalf("selection is %q, want abc (caret %d anchor %d)", got, field.Caret, field.Anchor)
	}
	sc.Update(Input{Typed: []rune("X")})
	if field.Text != "Xdef" {
		t.Fatalf("typing over the selection gave %q", field.Text)
	}
	if field.Anchor >= 0 {
		t.Fatal("the selection survived the replace")
	}
}

func TestArrowWithoutShiftCollapsesToTheSelectionEnds(t *testing.T) {
	sc, field := editScene(t, "abcdef")
	sc.Update(Input{Home: true})
	sc.Update(Input{End: true, Shift: true})
	if got := field.selection(); got != "abcdef" {
		t.Fatalf("select-all-by-shift gave %q", got)
	}
	sc.Update(Input{KeyLeft: true})
	if field.Caret != 0 || field.Anchor >= 0 {
		t.Fatalf("left after a whole-line selection should collapse to the start: caret %d anchor %d", field.Caret, field.Anchor)
	}
	sc.Update(Input{End: true, Shift: true})
	sc.Update(Input{KeyRight: true})
	if field.Caret != 6 || field.Anchor >= 0 {
		t.Fatalf("right should collapse to the end: caret %d anchor %d", field.Caret, field.Anchor)
	}
}

func TestDeleteGoesForwardBackspaceGoesBack(t *testing.T) {
	sc, field := editScene(t, "abc")
	sc.Update(Input{Home: true})
	sc.Update(Input{Delete: true})
	if field.Text != "bc" || field.Caret != 0 {
		t.Fatalf("Delete gave %q caret %d", field.Text, field.Caret)
	}
	sc.Update(Input{End: true})
	sc.Update(Input{Backspace: true})
	if field.Text != "b" || field.Caret != 1 {
		t.Fatalf("Backspace gave %q caret %d", field.Text, field.Caret)
	}
	// Delete at the end and Backspace at the start do nothing, and must not move
	// the caret either: an inert key that scrolls the caret is worse than one that
	// does nothing.
	sc.Update(Input{Delete: true})
	if field.Text != "b" || field.Caret != 1 {
		t.Fatalf("Delete at the end changed %q caret %d", field.Text, field.Caret)
	}
	sc.Update(Input{Home: true, Backspace: true})
	if field.Text != "b" || field.Caret != 0 {
		t.Fatalf("Backspace at the start changed %q caret %d", field.Text, field.Caret)
	}
}

func TestCopyCutPasteBetweenFields(t *testing.T) {
	f := loadFont(t)
	a := &Node{Kind: Field, Name: "a", Rect: image.Rect(0, 0, 200, 18), Text: "fox"}
	b := &Node{Kind: Field, Name: "b", Rect: image.Rect(0, 30, 200, 48)}
	sc := NewScene(320, 200, ThemeDark(), f.Face(), f.LineHeight())
	sc.SetFont(f)
	sc.Add(a, b)

	sc.FocusOn("a")
	sc.Update(Input{SelectAll: true})
	sc.Update(Input{Copy: true})
	if sc.Clip != "fox" {
		t.Fatalf("Copy put %q on the clipboard", sc.Clip)
	}
	if a.Text != "fox" {
		t.Fatal("Copy changed the text")
	}

	sc.FocusOn("b")
	sc.Update(Input{Paste: true})
	if b.Text != "fox" {
		t.Fatalf("Paste gave %q", b.Text)
	}

	sc.FocusOn("a")
	sc.Update(Input{SelectAll: true, Cut: true})
	if a.Text != "" {
		t.Fatalf("Cut left %q", a.Text)
	}
	if sc.Clip != "fox" {
		t.Fatalf("Cut put %q on the clipboard", sc.Clip)
	}
}

func TestCopyWithoutSelectionIsInert(t *testing.T) {
	sc, field := editScene(t, "abc")
	sc.Clip = "keep"
	sc.Update(Input{Copy: true})
	if sc.Clip != "keep" {
		t.Fatalf("Copy with no selection overwrote the clipboard with %q", sc.Clip)
	}
	if field.Text != "abc" {
		t.Fatal("Copy with no selection edited the text")
	}
}

func TestClipboardHooksArePreferred(t *testing.T) {
	sc, field := editScene(t, "")
	sc.GetClip = func() string { return "外" }
	sc.Update(Input{Paste: true})
	if field.Text != "外" {
		t.Fatalf("Paste from the host clipboard gave %q", field.Text)
	}
	sc.Clip = ""
	sc.SetClip = func(v string) { sc.Clip = "host:" + v }
	sc.Update(Input{SelectAll: true, Copy: true})
	if sc.Clip != "host:外" {
		t.Fatalf("Copy did not reach the host clipboard: %q", sc.Clip)
	}
}

func TestPasteHonoursMaxLen(t *testing.T) {
	sc, field := editScene(t, "")
	field.MaxLen = 4
	sc.Clip = "abcdefgh"
	sc.Update(Input{Paste: true})
	if got := []rune(field.Text); len(got) != 4 {
		t.Fatalf("paste of 8 runes into a 4-rune field gave %q", field.Text)
	}
}

func TestCaretStepsByRuneNotByte(t *testing.T) {
	sc, field := editScene(t, "狐狸🦊")
	if field.Caret != 3 {
		t.Fatalf("caret seeded at %d, want 3 runes", field.Caret)
	}
	sc.Update(Input{Home: true})
	sc.Update(Input{KeyRight: true})
	if field.Caret != 1 {
		t.Fatalf("one right over 狐 left the caret at %d", field.Caret)
	}
	sc.Update(Input{KeyRight: true})
	sc.Update(Input{Typed: []rune("!")})
	if field.Text != "狐狸!🦊" {
		t.Fatalf("insert between runes gave %q", field.Text)
	}
}

func TestChangedFiresOnEditsOnly(t *testing.T) {
	sc, field := editScene(t, "abc")
	n := 0
	field.Changed = func(*Node) { n++ }
	sc.Update(Input{SelectAll: true})
	if n != 0 {
		t.Fatalf("selecting fired Changed %d times", n)
	}
	sc.Update(Input{Copy: true})
	if n != 0 {
		t.Fatalf("copying fired Changed %d times", n)
	}
	sc.Update(Input{Typed: []rune("z")})
	if n != 1 {
		t.Fatalf("typing fired Changed %d times", n)
	}
}

func TestExternalTextChangeClampsCaret(t *testing.T) {
	sc, field := editScene(t, "abcdef")
	field.Text = "ab" // a script or a load shortened it
	sc.Update(Input{Typed: []rune("X")})
	if field.Text != "abX" {
		t.Fatalf("caret was not clamped after the text shrank: %q (caret %d)", field.Text, field.Caret)
	}
}

func TestCaretSurvivesRefocus(t *testing.T) {
	f := loadFont(t)
	a := &Node{Kind: Field, Name: "a", Rect: image.Rect(0, 0, 200, 18), Text: "abc"}
	b := &Node{Kind: Button, Name: "b", Rect: image.Rect(0, 30, 80, 50), Text: "b"}
	sc := NewScene(320, 200, ThemeDark(), f.Face(), f.LineHeight())
	sc.SetFont(f)
	sc.Add(a, b)

	sc.FocusOn("a")
	sc.Update(Input{Home: true})
	sc.FocusOn("b")
	sc.FocusOn("a")
	if a.Caret != 0 {
		t.Fatalf("refocusing moved the caret back to %d: it must stay where the player left it", a.Caret)
	}
}
