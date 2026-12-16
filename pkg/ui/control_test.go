package ui

import (
	"image/color"
	"testing"
)

func TestSummaryFormats(t *testing.T) {
	cases := []struct {
		n    *Node
		want string
	}{
		{NewToggle("t", "", rect(0, 0, 10, 10), true, nil), "on"},
		{NewToggle("t", "", rect(0, 0, 10, 10), false, nil), "off"},
		{NewSlider("s", "", rect(0, 0, 10, 10), 0.5, nil), "50%"},
		{NewOptions("o", "", rect(0, 0, 10, 10), []string{"甲", "乙"}, 1, nil), "乙"},
		{NewList("l", rect(0, 0, 10, 10), []string{"a", "b", "c"}, 0), "1/3"},
		{&Node{Kind: Slot, Text: "石头"}, "石头"},
		{&Node{Kind: Slot, Get: func(*Node) *Item { return &Item{Name: "绿宝石", Count: 2} }}, "绿宝石 x2"},
		{&Node{Kind: Button, Text: "按钮"}, ""},
	}
	for i, c := range cases {
		if got := c.n.Summary(); got != c.want {
			t.Errorf("case %d: Summary = %q, want %q", i, got, c.want)
		}
	}
}

func TestSliderFormatOverride(t *testing.T) {
	n := NewSlider("hp", "生命", rect(0, 0, 100, 16), 0.7, nil)
	n.Format = func(v float64) string { return "70 / 100" }
	if got := n.Summary(); got != "70 / 100" {
		t.Fatalf("Summary = %q", got)
	}
}

func TestToggleNudgeIsDirectional(t *testing.T) {
	var calls int
	n := NewToggle("t", "", rect(0, 0, 10, 10), false, func(*Node) { calls++ })
	n.Nudge(1)
	n.Nudge(1)
	if !n.On || calls != 1 {
		t.Fatalf("on=%v calls=%d, want one real change", n.On, calls)
	}
	n.Nudge(-1)
	n.Nudge(-1)
	if n.On || calls != 2 {
		t.Fatalf("on=%v calls=%d after two lefts", n.On, calls)
	}
}

func TestSliderNudgeClamps(t *testing.T) {
	n := NewSlider("s", "", rect(0, 0, 10, 10), 0.95, nil)
	n.Nudge(1)
	n.Nudge(1)
	if n.Value != 1 {
		t.Fatalf("value = %v, want clamped 1", n.Value)
	}
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	n.Nudge(-1)
	if n.Value != 0 {
		t.Fatalf("value = %v, want clamped 0", n.Value)
	}
}

func TestOptionsNudgeWraps(t *testing.T) {
	n := NewOptions("o", "", rect(0, 0, 10, 10), []string{"a", "b", "c"}, 2, nil)
	n.Nudge(1)
	if n.Index != 0 {
		t.Fatalf("index = %d, want wrap to 0", n.Index)
	}
	n.Nudge(-1)
	if n.Index != 2 {
		t.Fatalf("index = %d, want wrap to 2", n.Index)
	}
}

func TestListNudgeStopsAtTheEnds(t *testing.T) {
	n := NewList("l", rect(0, 0, 100, 90), []string{"a", "b", "c"}, 0)
	n.Nudge(-1)
	if n.Index != 0 {
		t.Fatalf("index = %d, want 0", n.Index)
	}
	n.Nudge(1)
	n.Nudge(1)
	n.Nudge(1)
	if n.Index != 2 {
		t.Fatalf("index = %d, want 2", n.Index)
	}
}

func TestSelectDoesNotFire(t *testing.T) {
	called := false
	n := NewList("l", rect(0, 0, 100, 90), []string{"a", "b"}, 0)
	n.Changed = func(*Node) { called = true }
	if !n.Select(1) || n.Index != 1 {
		t.Fatalf("Select(1) = index %d", n.Index)
	}
	if called {
		t.Fatal("Select fired Changed: restoring a save should be silent")
	}
	n.Select(9)
	if n.Index != 1 {
		t.Fatalf("Select clamped to %d, want 1", n.Index)
	}
}

func TestFocusableKinds(t *testing.T) {
	if (&Node{Kind: Panel}).Focusable() {
		t.Error("panel is focusable")
	}
	if (&Node{Kind: Slot}).Focusable() {
		t.Error("a plain display slot is focusable")
	}
	if !(&Node{Kind: Slot, Drop: func(*Node, *Item, *Node) bool { return true }}).Focusable() {
		t.Error("a drop target slot is not focusable")
	}
	if (&Node{Kind: Label, Disabled: true}).Focusable() {
		t.Error("a disabled label is focusable")
	}
	if !NewProgress("p", rect(0, 0, 10, 10), 0.2).Kind.valid() {
		t.Error("progress kind is not valid")
	}
}

// valid is a test-only helper: any declared Kind counts.
func (k Kind) valid() bool {
	switch k {
	case Panel, Label, Button, Toggle, Slider, Options, Window, List, Slot, Progress, Separator, Sprite:
		return true
	}
	return false
}

func TestItemColourIsStable(t *testing.T) {
	a := Item{Name: "青金石"}.Coloured()
	b := Item{Name: "青金石"}.Coloured()
	if a != b {
		t.Fatalf("the same name gave two colours: %v %v", a, b)
	}
	fixed := Item{Name: "青金石", Colour: color.RGBA{R: 1, G: 2, B: 3, A: 255}}.Coloured()
	if fixed != (color.RGBA{R: 1, G: 2, B: 3, A: 255}) {
		t.Fatalf("an explicit colour was overridden: %v", fixed)
	}
}

func TestThemeNormalizeFillsMeasurements(t *testing.T) {
	th := Theme{Name: "custom"}.Normalize()
	if th.RowHeight != ThemeDark().RowHeight || th.TitleHeight != ThemeDark().TitleHeight {
		t.Fatalf("measurements not filled: %+v", th)
	}
	if th.Accent == nil {
		t.Fatal("accent not filled")
	}
}
