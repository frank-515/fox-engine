package ui

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// Custom is the escape hatch that lets a widget draw itself — a 3D viewport, a
// chart, an animated portrait — without the widget layer learning what any of
// those are. These tests pin the two things that make it safe: it is clipped to
// its own rectangle, and it is decorative until it is given a Press.

func TestCustomDrawsIntoItsOwnRect(t *testing.T) {
	s := testScene()
	var got image.Rectangle
	var called bool
	n := &Node{Kind: Custom, Name: "icon", Rect: rect(20, 30, 60, 70)}
	n.OnDraw = func(dst *ebiten.Image, abs image.Rectangle) {
		called = true
		got = abs
	}
	s.Add(n)

	dst := ebiten.NewImage(480, 270)
	s.Draw(dst)

	if !called {
		t.Fatal("Custom.OnDraw was not called")
	}
	if got != rect(20, 30, 60, 70) {
		t.Fatalf("OnDraw got %v, want the absolute rect", got)
	}
}

func TestCustomIsDecorationUntilItHasAPress(t *testing.T) {
	s := testScene()
	deco := &Node{Kind: Custom, Name: "deco", Rect: rect(10, 10, 50, 50)}
	deco.OnDraw = func(*ebiten.Image, image.Rectangle) {}
	s.Add(deco)

	if got := s.Click(20, 20); got != nil {
		t.Fatalf("a decoration must not swallow clicks, got %v", got)
	}

	clicked := false
	icon := &Node{Kind: Custom, Name: "icon", Rect: rect(60, 60, 100, 100)}
	icon.OnDraw = func(*ebiten.Image, image.Rectangle) {}
	icon.Press = func(*Node) { clicked = true }
	s.Add(icon)

	if got := s.Click(70, 70); got != icon {
		t.Fatalf("a clickable 3D icon should take the click, got %v", got)
	}
	if !clicked {
		t.Fatal("Press did not run")
	}
	if !icon.Focusable() {
		t.Fatal("a clickable custom node should be reachable by keyboard too")
	}
}

// dragWindow moves a window by pressing its title bar and stepping the pointer,
// the way the window test in scene_test.go does.
func dragWindow(s *Scene, w *Node, dx, dy int) {
	from := image.Pt(w.Rect.Min.X+24, w.Rect.Min.Y+6)
	frame(s, Input{Mouse: from, Pressed: true, Down: true})
	for i := 1; i <= 3; i++ {
		frame(s, Input{Mouse: from.Add(image.Pt(dx*i/3, dy*i/3)), Down: true})
	}
	frame(s, Input{Mouse: from.Add(image.Pt(dx, dy)), Released: true})
}

func TestCustomInsideAWindowIsClippedAndMoves(t *testing.T) {
	s := testScene()
	win := &Node{Kind: Window, Name: "win", Text: "3D", Rect: rect(40, 40, 240, 200), Clip: true}
	icon := &Node{Kind: Custom, Name: "win.icon", Rect: rect(10, 30, 60, 80)}
	var abs image.Rectangle
	icon.OnDraw = func(_ *ebiten.Image, r image.Rectangle) { abs = r }
	win.Add(icon)
	s.Add(win)

	s.Draw(ebiten.NewImage(480, 270))
	if abs != rect(50, 70, 100, 120) {
		t.Fatalf("a child of a window starts under the title bar, got %v", abs)
	}

	// Dragging the title bar by (12, 8) must move the drawing too: the child
	// stores a relative rectangle and the layout pass is what follows it.
	dragWindow(s, win, 12, 8)
	s.Draw(ebiten.NewImage(480, 270))
	if abs.Min.X != 62 || abs.Min.Y != 78 {
		t.Fatalf("after moving the window the icon should be at (62,78), got %v", abs.Min)
	}
}
