package ui

import (
	"image"
	"testing"

	foxtext "github.com/frank-515/fox-engine/pkg/text"
)

// fontScene is a scene with the repository's pixel face, because measuring text
// needs a face: with a nil one every label measures 0 and the width test below
// would pass on nothing.
func fontScene(t *testing.T) *Scene {
	t.Helper()
	f, err := foxtext.LoadFile("../../examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf", 12)
	if err != nil {
		t.Skipf("no font in the tree: %v", err)
	}
	return NewScene(480, 270, ThemeDark(), nil, 12).SetFont(f)
}

// TestMenuRowsFitTheFont is the regression for the pause menu that looked like
// doubled text: the rows were a hard-coded 16 tall under a 12px CJK face, so the
// glyphs touched both borders and the two-pixel focus ring outside the row read as
// a second ruling line through the label. The row has to be taller than the line
// by enough for one ring, and the title has to stop before the first row starts.
func TestMenuRowsFitTheFont(t *testing.T) {
	s := testScene() // line 12, theme dark: pad 8, spacing 6
	m := NewMenu(s, "暂停", []MenuRow{{Label: "继续"}, {Label: "设置"}, {Label: "退出"}})

	if got, want := len(m.rows), 3; got != want {
		t.Fatalf("rows: got %d, want %d", got, want)
	}
	for _, r := range m.rows {
		// 8 = 2 ring + 2×2 margin on each side of a 12px line.
		if r.Rect.Dy() < int(s.Line)+8 {
			t.Fatalf("%s row is %d tall for a %.0fpx line: the ring will cross the label",
				r.Name, r.Rect.Dy(), s.Line)
		}
	}
	title := image.Rect(s.Theme.Pad, s.Theme.Pad, m.panel.Rect.Dx()-s.Theme.Pad, s.Theme.Pad+int(s.Line))
	if first := m.rows[0].Rect; first.Min.Y <= title.Max.Y {
		t.Fatalf("first row starts at y=%d, title ends at y=%d: they overlap", first.Min.Y, title.Max.Y)
	}
	last := m.rows[len(m.rows)-1].Rect
	if last.Max.Y > m.panel.Rect.Dy()-s.Theme.Pad {
		t.Fatalf("last row ends at y=%d, panel inner edge is y=%d: it is clipped",
			last.Max.Y, m.panel.Rect.Dy()-s.Theme.Pad)
	}
}

// TestMenuWidensForLongerLabels: a 2-character CJK row fits 156, but a long label
// has to widen the panel instead of running out of it. Measured, not guessed.
func TestMenuWidensForLongerLabels(t *testing.T) {
	s := fontScene(t)
	short := NewMenu(s, "", []MenuRow{{Label: "继续"}})
	long := NewMenu(s, "", []MenuRow{{Label: "继续上一个存档并回到标题画面"}})
	if long.panel.Rect.Dx() <= short.panel.Rect.Dx() {
		t.Fatalf("a long label did not widen the menu: short %d, long %d",
			short.panel.Rect.Dx(), long.panel.Rect.Dx())
	}
	row := long.rows[0].Rect
	if need := s.measure("继续上一个存档并回到标题画面"); row.Dx() < need {
		t.Fatalf("row is %d wide for a %dpx label", row.Dx(), need)
	}
	// Both stay on the canvas.
	if long.panel.Rect.Min.X < 0 || long.panel.Rect.Max.X > 480 {
		t.Fatalf("widened menu runs off the canvas: %v", long.panel.Rect)
	}
}
