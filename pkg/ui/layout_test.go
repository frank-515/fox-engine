package ui

import (
	"image"
	"os"
	"testing"

	foxtext "github.com/frank-515/fox-engine/pkg/text"
)

// The layout helpers are pure functions on rectangles, so the tests are too: no
// scene, no font, no frames.

func TestPlacePinsEveryCorner(t *testing.T) {
	area := image.Rect(10, 20, 110, 70) // 100×50
	cases := []struct {
		a    Anchor
		want image.Point
	}{
		{TopLeft, image.Pt(10, 20)},
		{TopCenter, image.Pt(50, 20)},
		{TopRight, image.Pt(90, 20)},
		{MiddleLeft, image.Pt(10, 35)},
		{MiddleCenter, image.Pt(50, 35)},
		{MiddleRight, image.Pt(90, 35)},
		{BottomLeft, image.Pt(10, 50)},
		{BottomCenter, image.Pt(50, 50)},
		{BottomRight, image.Pt(90, 50)},
	}
	for _, c := range cases {
		got := Place(area, c.a, 20, 20)
		if got.Min != c.want {
			t.Errorf("Place(%v) = %v, want min %v", c.a, got.Min, c.want)
		}
		if got.Dx() != 20 || got.Dy() != 20 {
			t.Errorf("Place(%v) changed the size: %v", c.a, got)
		}
	}
}

func TestPlaceAppliesTheAnchorOffset(t *testing.T) {
	area := image.Rect(0, 0, 100, 100)
	got := Place(area, Anchor{H: HRight, V: VBottom, DX: -4, DY: -6}, 10, 10)
	if want := image.Rect(86, 84, 96, 94); got != want {
		t.Fatalf("Place with offset = %v, want %v", got, want)
	}
}

// TestPlaceDoesNotRecentlyreAnOversizedChild: a right-aligned thing that is wider
// than its area must still be right-aligned (overflowing on the left), not
// silently centred, or a label jumps when the window narrows.
func TestPlaceDoesNotRecentreAnOversizedChild(t *testing.T) {
	area := image.Rect(0, 0, 50, 50)
	got := Place(area, TopRight, 80, 10)
	if got.Min.X != -30 {
		t.Fatalf("oversized right-aligned child at x=%d, want -30", got.Min.X)
	}
}

func TestVBoxStacksWithGaps(t *testing.T) {
	area := image.Rect(0, 0, 100, 80)
	f := VBox(area, 4)
	a := f.Next(10)
	b := f.Next(20)
	if a != image.Rect(0, 0, 100, 10) {
		t.Fatalf("first row = %v", a)
	}
	if b != image.Rect(0, 14, 100, 34) {
		t.Fatalf("second row = %v, want it 4 px below the first", b)
	}
	rest := f.Rest()
	if rest != image.Rect(0, 34, 100, 80) {
		t.Fatalf("rest = %v", rest)
	}
	if f.Cursor() != image.Pt(0, 34) {
		t.Fatalf("cursor = %v", f.Cursor())
	}
}

func TestHBoxStacksSideways(t *testing.T) {
	area := image.Rect(10, 10, 110, 40)
	f := HBox(area, 6)
	a := f.NextSized(30, 0)
	b := f.NextSized(20, 12)
	if a != image.Rect(10, 10, 40, 40) {
		t.Fatalf("first = %v", a)
	}
	if b != image.Rect(46, 10, 66, 22) {
		t.Fatalf("second = %v (explicit cross size must be honoured)", b)
	}
}

func TestThemeInsetShrinksByPadding(t *testing.T) {
	th := ThemeDark().Normalize()
	area := image.Rect(0, 0, 40, 30)
	got := th.Inset(area)
	if got.Min != image.Pt(th.Pad, th.Pad) {
		t.Fatalf("inset = %v with pad %d", got, th.Pad)
	}
	// A too-small area collapses to a point rather than turning inside out.
	tiny := th.Inset(image.Rect(0, 0, 1, 1))
	if tiny.Dx() != 0 || tiny.Dy() != 0 {
		t.Fatalf("tiny inset = %v, want a degenerate rect", tiny)
	}
}

func loadFont(t *testing.T) *foxtext.Font {
	t.Helper()
	const path = "../../examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf"
	if _, err := os.Stat(path); err != nil {
		t.Skip("font asset not present: ", err)
	}
	f, err := foxtext.LoadFile(path, 12)
	if err != nil {
		t.Fatalf("load font: %v", err)
	}
	return f
}

// TestRowsmeasuresEveryItem: a wrapped list's geometry must come from the text,
// not from a fixed row height, or a three-line message overlaps the next one.
func TestRowsMeasureEveryItem(t *testing.T) {
	f := loadFont(t)
	items := []string{
		"短",
		"这是一条会换行的长消息，用来验证行高真的按文本测量而不是写死。",
		"中等长度的一句话",
	}
	rows := NewRows(items, f, 90, f.LineHeight())
	if rows.Len() != 3 {
		t.Fatalf("Len = %d", rows.Len())
	}
	line := f.LineHeight()
	if rows.Height(0) != line {
		t.Errorf("one-line row is %v tall, want %v", rows.Height(0), line)
	}
	if rows.Height(1) <= rows.Height(0) {
		t.Errorf("the long message must be taller: %v vs %v", rows.Height(1), rows.Height(0))
	}
	if rows.Total() != rows.Height(0)+rows.Height(1)+rows.Height(2) {
		t.Errorf("Total %v does not add up", rows.Total())
	}
	if rows.Top(1) != rows.Height(0) {
		t.Errorf("Top(1) = %v, want %v", rows.Top(1), rows.Height(0))
	}
}

// TestRowsIndexAtClampsAndFinds: clicking the middle of a tall row must select
// that row, and clicking below the last one must select the last one.
func TestRowsIndexAtClampsAndFinds(t *testing.T) {
	f := loadFont(t)
	rows := NewRows([]string{"一二三四五六七八九十", "短", "第五行"}, f, 40, f.LineHeight())
	h0 := rows.Height(0)
	if got := rows.IndexAt(h0 / 2); got != 0 {
		t.Fatalf("inside the first row: %d", got)
	}
	if got := rows.IndexAt(h0 + 1); got != 1 {
		t.Fatalf("just past the first row: %d", got)
	}
	if got := rows.IndexAt(rows.Total() + 100); got != 2 {
		t.Fatalf("below the end: %d, want the last row", got)
	}
	if got := rows.IndexAt(-5); got != 0 {
		t.Fatalf("above the start: %d", got)
	}
}

// TestRowsVisibleIsBoundedByTheViewport is the virtualisation claim in one test:
// a thousand rows, a viewport of one hundred pixels, a handful visited.
func TestRowsVisibleIsBoundedByTheViewport(t *testing.T) {
	f := loadFont(t)
	items := make([]string, 1000)
	for i := range items {
		items[i] = "消息"
	}
	rows := NewRows(items, f, 100, f.LineHeight())
	first, last, off := rows.Visible(300, 400)
	if first == 0 {
		t.Fatalf("scrolled view started at row 0")
	}
	if n := last - first; n > 12 {
		t.Fatalf("%d rows visited for a 100 px viewport at %v px/row", n, f.LineHeight())
	}
	if off != rows.Top(first) {
		t.Fatalf("offset %v != Top(first) %v", off, rows.Top(first))
	}
	if last != len(items) && rows.Top(last) < 400 {
		t.Fatalf("range ends before the viewport does: %v", rows.Top(last))
	}
}

// TestRowsScrollsInPixels: the wheel on a wrapped list moves by a row height, not
// by a row index, so one notch of a tall row does not skip it.
func TestRowsScrollsInPixels(t *testing.T) {
	f := loadFont(t)
	items := make([]string, 40)
	for i := range items {
		items[i] = "一二三四五六七八九十一二三四五六七八九十"
	}
	l := NewList("log", image.Rect(0, 0, 120, 60), items, 0)
	l.Rows = NewRows(items, f, 108, f.LineHeight())
	sc := NewScene(480, 270, ThemeDark(), f.Face(), f.LineHeight())
	sc.SetFont(f)
	sc.Add(l)
	sc.Update(Input{Mouse: image.Pt(50, 30), Wheel: 1})
	if l.Scroll < 1 {
		t.Fatalf("one notch scrolled %v, want a row height (scroll is in pixels here)", l.Scroll)
	}
	if l.Scroll > sc.maxScroll(l)+0.01 {
		t.Fatalf("scrolled past the end: %v > %v", l.Scroll, sc.maxScroll(l))
	}
}

// TestWrappedListRowClickSelectsTheRightRow: the row hit-test must use the same
// measured heights as drawing, or the click lands one row off.
func TestWrappedListRowClickSelectsTheRightRow(t *testing.T) {
	f := loadFont(t)
	items := []string{"短", "这是一条会换行的长消息，占掉好几行的高度。", "第三"}
	l := NewList("log", image.Rect(0, 0, 140, 80), items, 0)
	l.Rows = NewRows(items, f, 128, f.LineHeight())
	l.Clip = true
	sc := NewScene(480, 270, ThemeDark(), f.Face(), f.LineHeight())
	sc.SetFont(f)
	sc.Add(l)

	// The second row starts below the first; click its middle.
	y := int(l.Rows.Top(1) + l.Rows.Height(1)/2)
	sc.Update(Input{Mouse: image.Pt(40, y), Pressed: true})
	sc.Update(Input{Mouse: image.Pt(40, y), Released: true})
	if l.Index != 1 {
		t.Fatalf("click at y=%d selected row %d, want 1", y, l.Index)
	}
}

// TestGridPicksByArithmetic: a cell index comes from the scroll offset and the
// lattice, not from a node per cell.
func TestGridPicksByArithmetic(t *testing.T) {
	var pressed = -1
	g := &Node{Kind: Grid, Name: "bag", Rect: image.Rect(0, 0, 40, 20),
		Cols: 4, CellW: 10, CellH: 10, Count: 400,
		PressCell: func(i int) { pressed = i }}
	sc := NewScene(480, 270, ThemeDark(), nil, 12)
	sc.Add(g)

	// Second row, third column.
	pt := image.Pt(25, 15)
	sc.Update(Input{Mouse: pt, Pressed: true})
	sc.Update(Input{Mouse: pt, Released: true})
	if pressed != 1*4+2 {
		t.Fatalf("pressed cell %d, want 6", pressed)
	}
	if g.Index != 6 {
		t.Fatalf("Index = %d, want 6", g.Index)
	}
	if got := g.Summary(); got != "7/400" {
		t.Fatalf("Summary = %q", got)
	}

	// Scroll down by 10 px: the content moves up, so the same point is now over
	// the third row of the lattice.
	g.Scroll = 10
	sc.Update(Input{Mouse: pt, Pressed: true})
	sc.Update(Input{Mouse: pt, Released: true})
	if pressed != 2*4+2 {
		t.Fatalf("after scrolling, pressed cell %d, want 10", pressed)
	}

	// Beyond the last cell nothing is pressed, and the index stays put.
	pt = image.Pt(5, 19)
	g.Scroll = 10_000
	sc.Update(Input{Mouse: pt, Pressed: true})
	sc.Update(Input{Mouse: pt, Released: true})
	if pressed != 10 {
		t.Fatalf("click past the end changed the selection to %d", pressed)
	}
}

// TestGridScrollClampsToItsContent keeps a grid from scrolling into empty space.
func TestGridScrollClampsToItsContent(t *testing.T) {
	g := &Node{Kind: Grid, Name: "bag", Rect: image.Rect(0, 0, 40, 20),
		Cols: 4, CellW: 10, CellH: 10, Count: 400}
	sc := NewScene(480, 270, ThemeDark(), nil, 12)
	sc.Add(g)
	for i := 0; i < 200; i++ {
		sc.Update(Input{Mouse: image.Pt(5, 5), Wheel: 10})
	}
	rows := (400 + 4 - 1) / 4
	want := float64(rows*10 - 20)
	if g.Scroll != want {
		t.Fatalf("grid scroll %v, want %v", g.Scroll, want)
	}
}

// TestLabelWrapDrawsWithoutAFontIsSafe: a scene built without SetFont must still
// draw a wrapped label (unwrapped), not panic.
func TestLabelWrapDrawsWithoutAFontIsSafe(t *testing.T) {
	l := &Node{Kind: Label, Name: "l", Rect: image.Rect(0, 0, 40, 10), Text: "很久很久以前", Wrap: true}
	sc := NewScene(480, 270, ThemeDark(), nil, 12)
	sc.Add(l)
	sc.Update(Input{})
	if sc.Text != nil {
		t.Fatal("the fixture is supposed to have no wrapping font")
	}
}

// TestFieldEditsAtTheEnd covers what a chat box actually needs: type, delete, cap.
func TestFieldEditsAtTheEnd(t *testing.T) {
	f := loadFont(t)
	field := &Node{Kind: Field, Name: "chat.input", Rect: image.Rect(0, 0, 200, 16), MaxLen: 6}
	sc := NewScene(480, 270, ThemeDark(), f.Face(), f.LineHeight())
	sc.SetFont(f)
	sc.Add(field)

	// Click it, then type.
	sc.Update(Input{Mouse: image.Pt(10, 8), Pressed: true})
	sc.Update(Input{Mouse: image.Pt(10, 8), Released: true})
	if sc.Focused() != field {
		t.Fatal("clicking the field must focus it")
	}
	sc.Update(Input{Typed: []rune("狐狸")})
	if field.Text != "狐狸" {
		t.Fatalf("typed %q", field.Text)
	}
	sc.Update(Input{Typed: []rune("abcde")}) // 2 + 5 > MaxLen 6
	if got := []rune(field.Text); len(got) != 6 {
		t.Fatalf("MaxLen not honoured: %q (%d runes)", field.Text, len(got))
	}
	sc.Update(Input{Backspace: true})
	if got := []rune(field.Text); len(got) != 5 {
		t.Fatalf("backspace left %q", field.Text)
	}
	// A control character is not text.
	sc.Update(Input{Typed: []rune{'\n', '\t'}})
	if got := []rune(field.Text); len(got) != 5 {
		t.Fatalf("control runes were inserted: %q", field.Text)
	}
}

// TestFieldIgnoresTypingWithoutFocus: two fields, one focus — only one changes.
func TestFieldIgnoresTypingWithoutFocus(t *testing.T) {
	f := loadFont(t)
	a := &Node{Kind: Field, Name: "a", Rect: image.Rect(0, 0, 100, 16)}
	b := &Node{Kind: Field, Name: "b", Rect: image.Rect(0, 20, 100, 36), Text: "b"}
	sc := NewScene(480, 270, ThemeDark(), f.Face(), f.LineHeight())
	sc.SetFont(f)
	sc.Add(a, b)
	sc.FocusOn("b")
	sc.Update(Input{Typed: []rune("x")})
	if a.Text != "" {
		t.Fatalf("the unfocused field changed: %q", a.Text)
	}
	if b.Text != "bx" {
		t.Fatalf("the focused field is %q, want bx", b.Text)
	}
}

// TestFieldChangedFiresOncePerFrame: a chat box appends on Changed, so a stale
// callback would double-post.
func TestFieldChangedFiresOncePerFrame(t *testing.T) {
	f := loadFont(t)
	field := &Node{Kind: Field, Name: "f", Rect: image.Rect(0, 0, 100, 16)}
	calls := 0
	field.Changed = func(*Node) { calls++ }
	sc := NewScene(480, 270, ThemeDark(), f.Face(), f.LineHeight())
	sc.SetFont(f)
	sc.Add(field)
	sc.FocusOn("f")
	sc.Update(Input{Typed: []rune("ab")})
	if calls != 1 {
		t.Fatalf("Changed ran %d times for one frame of typing", calls)
	}
	sc.Update(Input{}) // no typing: no callback
	if calls != 1 {
		t.Fatalf("Changed ran on an idle frame: %d", calls)
	}
}
