package ui

import (
	"image"
	"testing"
)

// newTestScene builds a scene without a font: everything here is hit testing and
// state, which never touches a face. Drawing is covered by the visual demos.
func newTestScene() *Scene { return NewScene(480, 270, DefaultPalette(), nil, 12) }

func addButton(s *Scene, name string, r image.Rectangle, press func(*Node)) *Node {
	n := &Node{Kind: Button, Name: name, Text: name, Rect: r, Press: press}
	s.Add(n)
	return n
}

func TestPickSkipsPanelsAndLabels(t *testing.T) {
	s := newTestScene()
	s.Add(&Node{Kind: Panel, Name: "body", Rect: image.Rect(0, 0, 200, 200)})
	s.Add(&Node{Kind: Label, Name: "title", Text: "x", Rect: image.Rect(10, 10, 180, 26)})
	b := addButton(s, "ok", image.Rect(10, 40, 60, 56), nil)

	// The label covers the point and was added after the panel: neither may win.
	if got := s.Pick(20, 14); got != nil {
		t.Fatalf("a label took the pick: %q", got.Name)
	}
	if got := s.Pick(20, 48); got != b {
		t.Fatalf("button was not picked, got %v", got)
	}
	if got := s.Pick(300, 100); got != nil {
		t.Fatalf("empty space returned %q", got.Name)
	}
}

func TestPickPrefersTheTopmostControl(t *testing.T) {
	s := newTestScene()
	under := addButton(s, "under", image.Rect(10, 10, 100, 40), nil)
	over := addButton(s, "over", image.Rect(10, 10, 100, 40), nil)
	if got := s.Pick(50, 20); got != over {
		t.Fatalf("expected the later node %q, got %v", over.Name, got)
	}
	if got := s.Pick(50, 20); got == under {
		t.Fatal("the first node must not win a shared area")
	}
}

func TestHiddenAndDisabledNodes(t *testing.T) {
	s := newTestScene()
	hidden := addButton(s, "hidden", image.Rect(10, 10, 60, 30), nil)
	hidden.Hidden = true
	off := addButton(s, "off", image.Rect(10, 40, 60, 60), nil)
	off.Disabled = true

	if got := s.Pick(20, 20); got != nil {
		t.Fatalf("hidden node was picked: %q", got.Name)
	}
	if got := s.Pick(20, 50); got != off {
		t.Fatalf("a disabled button must still be describable, got %v", got)
	}
	if s.Click(20, 50) != nil {
		t.Fatal("a disabled button must not take the click")
	}
	if s.FocusOn("hidden") {
		t.Fatal("hidden node must not take focus")
	}
	if s.FocusOn("off") {
		t.Fatal("disabled node must not take focus")
	}
}

func TestClickPressesOnRelease(t *testing.T) {
	s := newTestScene()
	presses := 0
	addButton(s, "ok", image.Rect(10, 10, 60, 30), func(*Node) { presses++ })

	s.Update(Input{Mouse: image.Pt(20, 20), Pressed: true, Down: true})
	if presses != 0 {
		t.Fatal("a press alone must not fire a button")
	}
	hit := s.Update(Input{Mouse: image.Pt(20, 20), Released: true})
	if hit == nil || hit.Name != "ok" {
		t.Fatalf("release should report the button, got %v", hit)
	}
	if presses != 1 {
		t.Fatalf("presses = %d, want 1", presses)
	}
	if s.Focused() == nil || s.Focused().Name != "ok" {
		t.Fatal("clicking must move the keyboard focus to the clicked node")
	}
}

func TestClickOutsideReleasesNothing(t *testing.T) {
	s := newTestScene()
	presses := 0
	addButton(s, "ok", image.Rect(10, 10, 60, 30), func(*Node) { presses++ })

	s.Update(Input{Mouse: image.Pt(20, 20), Pressed: true, Down: true})
	if hit := s.Update(Input{Mouse: image.Pt(300, 200), Released: true}); hit != nil {
		t.Fatalf("releasing over nothing fired %q", hit.Name)
	}
	if presses != 0 {
		t.Fatalf("presses = %d, want 0", presses)
	}
}

func TestSliderDragMapsThroughTheVisibleTrack(t *testing.T) {
	s := newTestScene()
	n := &Node{Kind: Slider, Name: "vol", Text: "音量", Rect: image.Rect(10, 10, 210, 26)}
	s.Add(n)
	lo, hi := n.sliderTrack()
	if lo <= 10 || hi >= 210 {
		t.Fatalf("track %v..%v does not reserve the name and the readout", lo, hi)
	}

	// Clicking the middle of the track is 50%, not 25% of the whole rect.
	s.Update(Input{Mouse: image.Pt(int((lo+hi)/2), 18), Pressed: true, Down: true})
	if n.Value < 0.45 || n.Value > 0.55 {
		t.Fatalf("mid-track click = %.2f, want ~0.5", n.Value)
	}
	// Dragging right of the track clamps to 1.
	s.Update(Input{Mouse: image.Pt(208, 18), Down: true})
	if n.Value != 1 {
		t.Fatalf("drag past the right end = %.2f, want 1", n.Value)
	}
	// Releasing ends the drag and does not fire the slider again.
	before := n.Value
	if hit := s.Update(Input{Mouse: image.Pt(208, 18), Released: true}); hit != nil {
		t.Fatalf("release after a drag reported %q", hit.Name)
	}
	if n.Value != before {
		t.Fatalf("release changed the value to %.2f", n.Value)
	}
}

func TestSliderValueClampsAndFiresChanged(t *testing.T) {
	s := newTestScene()
	calls := 0
	n := &Node{Kind: Slider, Name: "vol", Rect: image.Rect(0, 0, 100, 16)}
	n.Changed = func(*Node) { calls++ }
	s.Add(n)

	// A click outside the rect is not delivered at all; a click inside but past
	// the track end still clamps to 1.
	if got := s.Click(-50, 8); got != nil {
		t.Fatalf("a click outside every node hit %q", got.Name)
	}
	if n.Value != 0 {
		t.Fatalf("value after a stray click = %.2f, want 0", n.Value)
	}
	s.Click(33, 8)
	if n.Value < 0.45 || n.Value > 0.55 {
		t.Fatalf("click mid-track = %.2f, want ~0.5", n.Value)
	}
	s.Click(95, 8)
	if n.Value != 1 {
		t.Fatalf("click past the track end = %.2f, want 1", n.Value)
	}
	if calls != 2 {
		t.Fatalf("Changed fired %d times, want 2", calls)
	}
	// The same point twice is not a new value, so it must not fire again.
	s.Click(95, 8)
	if calls != 2 {
		t.Fatalf("a no-op click fired Changed (%d calls)", calls)
	}
}

func TestNudgeStepsAndClamps(t *testing.T) {
	sl := &Node{Kind: Slider, Name: "s", Value: 0.5, StepSize: 0.1}
	sl.Nudge(1)
	if sl.Value < 0.59 || sl.Value > 0.61 {
		t.Fatalf("nudge +1 = %.2f, want 0.6", sl.Value)
	}
	for i := 0; i < 20; i++ {
		sl.Nudge(1)
	}
	if sl.Value != 1 {
		t.Fatalf("slider ran past 1: %.2f", sl.Value)
	}
	for i := 0; i < 30; i++ {
		sl.Nudge(-1)
	}
	if sl.Value != 0 {
		t.Fatalf("slider ran below 0: %.2f", sl.Value)
	}

	// A toggle is directional: right is on, left is off, and leaning the same
	// way twice is not a second change.
	flips := 0
	tg := &Node{Kind: Toggle, Name: "t"}
	tg.Changed = func(*Node) { flips++ }
	tg.Nudge(1)
	if !tg.On {
		t.Fatal("right on a toggle should turn it on")
	}
	tg.Nudge(1)
	if !tg.On || flips != 1 {
		t.Fatalf("a repeated right must not fire again: on=%v flips=%d", tg.On, flips)
	}
	tg.Nudge(-1)
	if tg.On || flips != 2 {
		t.Fatalf("left on a toggle should turn it off: on=%v flips=%d", tg.On, flips)
	}

	op := &Node{Kind: Options, Name: "o", Items: []string{"a", "b", "c"}, StepSize: 1}
	op.Nudge(1)
	op.Nudge(1)
	op.Nudge(1)
	if op.Index != 0 {
		t.Fatalf("options should wrap to 0 after three steps on three items, got %d", op.Index)
	}
	op.Nudge(-1)
	if op.Index != 2 {
		t.Fatalf("options should wrap backwards to 2, got %d", op.Index)
	}
}

func TestToggleAndOptionsFireOnKeyboardActivate(t *testing.T) {
	s := newTestScene()
	tg := &Node{Kind: Toggle, Name: "mute", Rect: image.Rect(0, 0, 100, 16)}
	changed := 0
	tg.Changed = func(*Node) { changed++ }
	op := &Node{Kind: Options, Name: "res", Items: []string{"a", "b"}, Rect: image.Rect(0, 20, 100, 36)}
	s.Add(tg, op)

	s.FocusOn("mute")
	s.Update(Input{Activate: true})
	if !tg.On || changed != 1 {
		t.Fatalf("Enter on a toggle: on=%v changed=%d", tg.On, changed)
	}
	s.FocusOn("res")
	s.Update(Input{Activate: true})
	if op.Index != 1 {
		t.Fatalf("Enter on an option row = %d, want 1", op.Index)
	}
}

func TestKeyboardFocusWraps(t *testing.T) {
	s := newTestScene()
	addButton(s, "a", image.Rect(0, 0, 10, 10), nil)
	addButton(s, "b", image.Rect(0, 20, 10, 30), nil)
	addButton(s, "c", image.Rect(0, 40, 10, 50), nil)

	if got := s.Focused(); got == nil || got.Name != "a" {
		t.Fatalf("focus starts on %v, want a", got)
	}
	s.Update(Input{KeyDown: true})
	s.Update(Input{KeyDown: true})
	if got := s.Focused(); got.Name != "c" {
		t.Fatalf("two downs = %q, want c", got.Name)
	}
	s.Update(Input{KeyDown: true})
	if got := s.Focused(); got.Name != "a" {
		t.Fatalf("down past the end = %q, want a (wrap)", got.Name)
	}
	s.Update(Input{KeyUp: true})
	if got := s.Focused(); got.Name != "c" {
		t.Fatalf("up from the start = %q, want c (wrap)", got.Name)
	}
}

func TestFocusOnByName(t *testing.T) {
	s := newTestScene()
	addButton(s, "a", image.Rect(0, 0, 10, 10), nil)
	addButton(s, "b", image.Rect(0, 20, 10, 30), nil)
	if !s.FocusOn("b") {
		t.Fatal("FocusOn(b) failed")
	}
	if s.Focused().Name != "b" {
		t.Fatalf("focus is %q, want b", s.Focused().Name)
	}
	if s.FocusOn("nope") {
		t.Fatal("FocusOn on a missing name must report false")
	}
	if s.Focused().Name != "b" {
		t.Fatal("a failed FocusOn must not move the focus")
	}
}

func TestModalBlocksWhatIsBehindIt(t *testing.T) {
	s := newTestScene()
	behind := 0
	addButton(s, "save", image.Rect(10, 10, 100, 40), func(*Node) { behind++ })
	s.Add(&Node{Kind: Panel, Name: "bg", Rect: image.Rect(0, 0, 480, 270)})

	start := len(s.Nodes())
	yes := 0
	addButton(s, "yes", image.Rect(150, 100, 250, 130), func(*Node) { yes++ })
	s.SetModal(start)

	if s.Click(20, 20) != nil {
		t.Fatal("a modal group must swallow clicks meant for the page behind it")
	}
	if behind != 0 {
		t.Fatalf("the button behind the dialog fired %d times", behind)
	}
	if got := s.Click(200, 110); got == nil || got.Name != "yes" {
		t.Fatalf("the dialog's own button was not clickable: %v", got)
	}
	if yes != 1 {
		t.Fatalf("dialog button fired %d times", yes)
	}

	// Keyboard focus is confined to the modal group too.
	for i := 0; i < 4; i++ {
		s.Update(Input{KeyDown: true})
		if s.Focused().Name == "save" {
			t.Fatal("keyboard navigation reached a control behind the dialog")
		}
	}

	s.SetModal(-1)
	if got := s.Click(20, 20); got == nil || got.Name != "save" {
		t.Fatalf("after clearing the modal the page is not clickable: %v", got)
	}
}

func TestHoverFollowsThePointer(t *testing.T) {
	s := newTestScene()
	b := addButton(s, "ok", image.Rect(10, 10, 60, 30), nil)
	s.Hover(20, 20)
	if s.Hovered() != b {
		t.Fatalf("hover = %v, want ok", s.Hovered())
	}
	s.Hover(300, 200)
	if s.Hovered() != nil {
		t.Fatalf("hover over nothing = %q", s.Hovered().Name)
	}
}

func TestToastExpires(t *testing.T) {
	s := newTestScene()
	s.Say("saved", 2)
	if s.Toast != "saved" {
		t.Fatal("Say did not set the toast")
	}
	s.Update(Input{})
	if s.Toast != "saved" {
		t.Fatal("toast vanished one frame early")
	}
	s.Update(Input{})
	if s.Toast != "" {
		t.Fatalf("toast survived %d frames", 2)
	}
}

func TestSummaryFormats(t *testing.T) {
	cases := []struct {
		n    Node
		want string
	}{
		{Node{Kind: Toggle, On: true}, "on"},
		{Node{Kind: Toggle}, "off"},
		{Node{Kind: Slider, Value: 0.8}, "80%"},
		{Node{Kind: Options, Items: []string{"a", "b"}, Index: 1}, "b"},
		{Node{Kind: Options}, ""},
	}
	for i, c := range cases {
		if got := c.n.Summary(); got != c.want {
			t.Errorf("case %d: Summary() = %q, want %q", i, got, c.want)
		}
	}
}

func TestFocusableKinds(t *testing.T) {
	cases := []struct {
		k    Kind
		want bool
	}{
		{Panel, false}, {Label, false}, {Button, true}, {Toggle, true}, {Slider, true}, {Options, true},
	}
	for _, c := range cases {
		n := &Node{Kind: c.k}
		if got := n.Focusable(); got != c.want {
			t.Errorf("%s.Focusable() = %v, want %v", c.k, got, c.want)
		}
	}
}

func TestEmptySceneIsSafe(t *testing.T) {
	s := newTestScene()
	if s.Focused() != nil {
		t.Fatal("empty scene has no focus")
	}
	if s.Activate() != nil {
		t.Fatal("empty scene has nothing to activate")
	}
	if s.Click(10, 10) != nil {
		t.Fatal("empty scene has nothing to click")
	}
	if hit := s.Update(Input{KeyDown: true, Activate: true, Mouse: image.Pt(1, 1), Pressed: true, Down: true, Released: true}); hit != nil {
		t.Fatal("empty scene reported a hit")
	}
}
