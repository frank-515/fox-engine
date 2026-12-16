package ui

import (
	"image"
	"testing"
)

// The tree is the point of v0.14, so these tests are about containment and the
// input paths that only make sense once nodes can nest: a child winning a click,
// clipping, modality, a window moving its contents, a list scrolling, an item
// being dragged from one slot to another.

func testScene() *Scene { return NewScene(480, 270, ThemeDark(), nil, 12) }

func frame(s *Scene, in Input) *Node { return s.Update(in) }

func clickAt(s *Scene, x, y int) *Node {
	frame(s, Input{Mouse: pt(x, y), Pressed: true, Down: true})
	return frame(s, Input{Mouse: pt(x, y), Released: true})
}

func TestChildWinsTheClick(t *testing.T) {
	s := testScene()
	hit := ""
	panel := &Node{Kind: Panel, Name: "panel", Rect: rect(10, 10, 110, 110)}
	btn := NewButton("ok", "确定", rect(20, 20, 80, 40), func(*Node) { hit = "ok" })
	s.Add(panel.Add(btn))

	if got := s.Click(35, 35); got != btn {
		t.Fatalf("click on the button hit %v, want the button", got)
	}
	if hit != "ok" {
		t.Fatalf("press did not run: %q", hit)
	}
	if got := s.Click(15, 15); got != nil {
		t.Fatalf("click on the panel body hit %v, want nothing: a panel is a container", got)
	}
}

func TestClipKeepsChildrenInside(t *testing.T) {
	s := testScene()
	w := &Node{Kind: Window, Name: "win", Rect: rect(100, 100, 200, 180), Clip: true}
	w.Add(NewButton("inside", "内", rect(4, 20, 40, 36), func(*Node) {}),
		NewButton("outside", "外", rect(4, 200, 40, 216), func(*Node) {}))
	s.Add(w)

	if got := s.Pick(120, 125); got == nil || got.Name != "inside" {
		t.Fatalf("inside the window picked %v", got)
	}
	if got := s.Pick(120, 100+204); got != nil {
		t.Fatalf("a child below the window was pickable: %v", got)
	}
}

func TestModalBlocksEverythingOutsideIt(t *testing.T) {
	s := testScene()
	behind := ""
	below := NewButton("below", "底下", rect(10, 10, 90, 30), func(*Node) { behind = "below" })
	dialog := &Node{Kind: Panel, Name: "dialog", Rect: rect(100, 100, 300, 200)}
	ok := NewButton("ok", "确认", rect(10, 50, 90, 70), func(*Node) { behind = "ok" })
	dialog.Add(ok)
	s.Add(below, dialog)
	s.SetModal(dialog)

	s.Click(40, 20)
	if behind != "" {
		t.Fatalf("a click went through the modal to %q", behind)
	}
	s.Click(120, 160)
	if behind != "ok" {
		t.Fatalf("the modal button did not take the click: %q", behind)
	}
}

func TestWidgetsOnlyPickableWhenLive(t *testing.T) {
	s := testScene()
	n := NewButton("b", "按钮", rect(10, 10, 60, 30), func(*Node) {})
	n.Disabled = true
	s.Add(n)
	if got := s.Click(20, 15); got != nil {
		t.Fatalf("a disabled button was picked: %v", got)
	}
	n.Disabled = false
	n.Hidden = true
	if got := s.Click(20, 15); got != nil {
		t.Fatalf("a hidden button was picked: %v", got)
	}
}

func TestSliderMapsThroughItsTrack(t *testing.T) {
	s := testScene()
	var got float64
	sl := NewSlider("vol", "音量", rect(20, 40, 220, 60), 0, func(n *Node) { got = n.Value })
	s.Add(sl)

	// Track starts after the 56px name and ends 34px before the right edge:
	// 76..186. Clicking the middle should be about half.
	s.Click(131, 50)
	if got < 0.45 || got > 0.55 {
		t.Fatalf("mid-track click = %.2f, want about 0.5", got)
	}
}

func TestKeyboardMovesFocusThenNudges(t *testing.T) {
	s := testScene()
	var flipped int
	a := NewButton("a", "一", rect(10, 10, 60, 30), func(*Node) {})
	b := NewToggle("b", "二", rect(10, 40, 60, 60), false, func(*Node) { flipped++ })
	s.Add(a, b)

	s.Update(Input{})
	if f := s.Focused(); f != a {
		t.Fatalf("initial focus = %v, want a", f.Name)
	}
	s.Update(Input{KeyDown: true})
	if f := s.Focused(); f != b {
		t.Fatalf("after down, focus = %v, want b", f.Name)
	}
	s.Update(Input{KeyRight: true})
	if flipped != 1 || !b.On {
		t.Fatalf("right on a toggle: flipped=%d on=%v", flipped, b.On)
	}
	s.Update(Input{KeyLeft: true})
	if flipped != 2 || b.On {
		t.Fatalf("left on a toggle: flipped=%d on=%v", flipped, b.On)
	}
}

func TestListWheelScrollsAndClamps(t *testing.T) {
	s := testScene()
	items := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}
	l := NewList("items", rect(10, 10, 110, 10+5*18), items, 0)
	s.Add(l)

	// Five rows fit; ten rows of content means the last position is 5.
	for i := 0; i < 20; i++ {
		frame(s, Input{Mouse: pt(50, 40), Wheel: 10})
	}
	if l.Scroll > 5.01 {
		t.Fatalf("scroll ran past the end: %.2f > 5", l.Scroll)
	}
	for i := 0; i < 40; i++ {
		frame(s, Input{Mouse: pt(50, 40), Wheel: -10})
	}
	if l.Scroll < -0.01 {
		t.Fatalf("scroll ran past the start: %.2f < 0", l.Scroll)
	}
}

func TestListDragAndInertia(t *testing.T) {
	s := testScene()
	items := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	l := NewList("items", rect(10, 10, 110, 10+4*18), items, 0)
	s.Add(l)

	frame(s, Input{Mouse: pt(50, 60), Pressed: true, Down: true})
	for y := 60; y >= 30; y -= 6 {
		frame(s, Input{Mouse: pt(50, y), Down: true})
	}
	frame(s, Input{Mouse: pt(50, 30), Released: true})
	if l.Scroll < 1 {
		t.Fatalf("dragging up by 30px scrolled %.2f rows, want about 1.6", l.Scroll)
	}
	// Letting go keeps it moving for a few frames.
	before := l.Scroll
	frame(s, Input{Mouse: pt(50, 30)})
	if l.Scroll < before {
		t.Fatalf("inertia went backwards: %.2f -> %.2f", before, l.Scroll)
	}
}

func TestListClickSelectsRow(t *testing.T) {
	s := testScene()
	sel := -1
	l := NewList("items", rect(10, 10, 110, 10+4*18), []string{"a", "b", "c", "d", "e"}, 0)
	l.Changed = func(n *Node) { sel = n.Index }
	s.Add(l)

	clickAt(s, 50, 10+18*2+4)
	if l.Index != 2 || sel != 2 {
		t.Fatalf("clicked row 2: index=%d changed=%d", l.Index, sel)
	}
}

func TestSlotDragDropsOnTheOtherSlot(t *testing.T) {
	s := testScene()
	var inA, inB *Item
	item := &Item{Name: "紫水晶", Count: 3}
	inA = item
	a := NewSlot("slot.a", rect(10, 10, 28, 28),
		func(*Node) *Item { return inA },
		func(dst *Node, it *Item, src *Node) bool { inA, inB = nil, it; return true })
	b := NewSlot("slot.b", rect(40, 10, 58, 28),
		func(*Node) *Item { return inB },
		func(dst *Node, it *Item, src *Node) bool { inA, inB = nil, it; return true })
	s.Add(a, b)

	frame(s, Input{Mouse: pt(19, 19), Pressed: true, Down: true})
	frame(s, Input{Mouse: pt(35, 19), Down: true})
	frame(s, Input{Mouse: pt(49, 19), Down: true})
	if _, ok := s.Dragging(); !ok {
		t.Fatal("no item in flight after crossing the threshold")
	}
	frame(s, Input{Mouse: pt(49, 19), Released: true})

	if inA != nil {
		t.Fatalf("the source slot still holds the item")
	}
	if inB == nil || inB.Name != "紫水晶" || inB.Count != 3 {
		t.Fatalf("the target slot holds %v", inB)
	}
}

func TestWindowDragMovesItsChildren(t *testing.T) {
	s := testScene()
	btn := NewButton("inside", "内", rect(4, 20, 60, 36), func(*Node) {})
	w := &Node{Kind: Window, Name: "win", Text: "背包", Rect: rect(50, 40, 200, 160), Clip: true}
	w.Add(btn)
	s.Add(w)

	if got := s.Abs(btn).Min; got != (point(54, 60)) {
		t.Fatalf("button at %v before the drag", got)
	}
	// Title bar is 14px tall; grab it at its middle and move 30 right, 10 down.
	frame(s, Input{Mouse: pt(80, 46), Pressed: true, Down: true})
	frame(s, Input{Mouse: pt(110, 56), Down: true})
	frame(s, Input{Mouse: pt(110, 56), Released: true})

	if w.Rect.Min.X != 80 || w.Rect.Min.Y != 50 {
		t.Fatalf("window moved to %v, want (80,50)", w.Rect.Min)
	}
	if got := s.Abs(btn).Min; got != (point(84, 70)) {
		t.Fatalf("button followed to %v, want (84,70)", got)
	}
}

func TestWindowCloseBoxHidesIt(t *testing.T) {
	s := testScene()
	closed := 0
	w := &Node{Kind: Window, Name: "win", Text: "背包", Rect: rect(50, 40, 200, 160), Clip: true}
	w.Press = func(*Node) { closed++ }
	s.Add(w)

	box := s.closeBox(w)
	cx, cy := box.Min.X+2, box.Min.Y+2
	frame(s, Input{Mouse: pt(cx, cy), Pressed: true, Down: true})
	frame(s, Input{Mouse: pt(cx, cy), Released: true})
	if !w.Hidden || closed != 1 {
		t.Fatalf("close box: hidden=%v reported=%d", w.Hidden, closed)
	}
}

func TestWindowRaisesToTheFront(t *testing.T) {
	s := testScene()
	back := &Node{Kind: Window, Name: "back", Text: "后", Rect: rect(10, 10, 150, 120)}
	front := &Node{Kind: Window, Name: "front", Text: "前", Rect: rect(100, 60, 240, 170)}
	s.Add(back, front)

	clickAt(s, 20, 20)
	if got := s.Nodes()[len(s.Nodes())-1]; got != back {
		t.Fatalf("after clicking it, the back window is %v", got.Name)
	}
}

func TestToastExpires(t *testing.T) {
	s := testScene()
	s.Say("已保存", 2)
	if s.Toast != "已保存" {
		t.Fatal("toast not set")
	}
	frame(s, Input{})
	frame(s, Input{})
	if s.Toast != "" {
		t.Fatalf("toast survived its frames: %q", s.Toast)
	}
}

func TestWalkSkipsHiddenSubtrees(t *testing.T) {
	s := testScene()
	hidden := &Node{Kind: Panel, Name: "hidden", Hidden: true}
	hidden.Add(NewButton("deep", "深", rect(0, 0, 20, 20), func(*Node) {}))
	s.Add(hidden, NewButton("shown", "显", rect(30, 30, 60, 50), func(*Node) {}))

	var names []string
	s.WalkDepth(func(n *Node, _ image.Rectangle, _ int) { names = append(names, n.Name) })
	if len(names) != 1 || names[0] != "shown" {
		t.Fatalf("walk saw %v, want only shown", names)
	}
}

func TestFindReachesIntoWindows(t *testing.T) {
	s := testScene()
	w := &Node{Kind: Window, Name: "win", Rect: rect(0, 0, 100, 100)}
	w.Add(NewButton("deep.button", "深", rect(4, 20, 60, 36), func(*Node) {}))
	s.Add(w)

	if n := s.Find("deep.button"); n == nil || n.Name != "deep.button" {
		t.Fatalf("Find missed a nested node: %v", n)
	}
	if !s.FocusOn("deep.button") {
		t.Fatal("FocusOn refused a nested node")
	}
}

func TestMenuIsScriptable(t *testing.T) {
	s := testScene()
	pressed := ""
	// Name is what a script and a capture address a row by, and it is not the label:
	// these rows are Chinese and the assertions below say "menu.quit" either way.
	m := NewMenu(s, "暂停", []MenuRow{
		{Label: "继续", Name: "continue", OnPress: func() { pressed = "继续" }},
		{Label: "退出", Name: "quit", OnPress: func() { pressed = "退出" }},
	})
	if m.Visible() {
		t.Fatal("a new menu should start hidden")
	}
	m.Show()
	if s.Modal() != m.Panel() {
		t.Fatal("a shown menu must be modal")
	}
	if !s.FocusOn("menu.quit") {
		t.Fatal("menu rows are not findable by name")
	}
	m.Move(1)
	m.Confirm()
	if pressed != "退出" {
		t.Fatalf("confirm pressed %q", pressed)
	}
	m.Hide()
	if s.Modal() != nil {
		t.Fatal("hiding the menu must clear the modal")
	}
}
