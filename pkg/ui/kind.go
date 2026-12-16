package ui

import (
	"fmt"
	"image"
)

// This file is the widget behaviour table: what each Kind means to the scene.
//
// Six switches used to answer these six questions in six different places —
// "can it be picked", "can focus land on it", "what does a press arm", "what does
// a click do", "what is its state in one line", "what does one arrow key do" — and
// adding a widget meant finding all six. The compiler could not help: a Kind
// missing from one switch was simply a widget that could be clicked but not
// focused, or focused but not drawn with a value.
//
// Here a Kind appears once and either fills in a behaviour or leaves it nil, and
// nil is a decision the reader can see, not a forgotten case.

// kindBehavior is one Kind's answers. A nil function means "this kind does not
// do that": nil Focusable is not focusable, nil Activate ignores clicks.
type kindBehavior struct {
	// Pickable decides whether a pointer over the node belongs to it.
	Pickable func(n *Node) bool
	// Focusable decides whether keyboard navigation may land on it.
	Focusable func(n *Node) bool
	// Press is what mouse-down does: arm for the click, start a drag, take focus.
	// It gets the point because a slider jumps its knob to where it was pressed.
	Press func(s *Scene, n *Node, pt image.Point)
	// Activate is the click itself, on release.
	Activate func(s *Scene, n *Node, pt image.Point)
	// Summary is the one-line state an agent or a HUD reads.
	Summary func(n *Node) string
	// Step is one arrow key; it reports whether the value moved.
	Step func(n *Node, d int) bool
}

// arm is the press every clickable control shares: remember what the pointer went
// down on, so the release can tell a click from a drag.
func arm(s *Scene, n *Node, _ image.Point) { s.armed = n }

// always and never are the common predicates, named so the table reads as
// decisions instead of closures.
func always(*Node) bool { return true }
func never(*Node) bool  { return false }

// kindTable is the single place a Kind is described.
var kindTable = map[Kind]kindBehavior{
	// Containers. A panel is decoration with children; a window is also drag
	// handle, so it is pickable but never takes focus.
	Panel: {Focusable: never},
	Window: {
		Pickable: always,
		// A window is dragged by its title bar, not armed for a click: the drag
		// path owns it, and arming would make every window press look like a
		// pending button.
		Focusable: never,
	},
	Label:     {Focusable: never},
	Separator: {Focusable: never},
	Progress:  {Focusable: never},
	Sprite:    {Focusable: never},

	Button: {
		Pickable:  always,
		Focusable: always,
		Press:     arm,
		Activate: func(s *Scene, n *Node, _ image.Point) {
			if n.Press != nil {
				n.Press(n)
			}
		},
	},

	Toggle: {
		Pickable:  always,
		Focusable: always,
		Press:     arm,
		Activate: func(_ *Scene, n *Node, _ image.Point) {
			n.On = !n.On
			if n.Changed != nil {
				n.Changed(n)
			}
		},
		Summary: func(n *Node) string {
			if n.On {
				return "on"
			}
			return "off"
		},
		// Directional, not a flip-flop: right turns it on, left turns it off,
		// and leaning the same way twice is not a new change.
		Step: func(n *Node, d int) bool {
			was := n.On
			n.On = d > 0
			return n.On != was
		},
	},

	Slider: {
		Pickable:  always,
		Focusable: always,
		// A press on the track jumps the knob there: the scene owns the geometry
		// (the name and the value take room off the ends), so the behaviour is a
		// method rather than arithmetic on the node.
		Press: func(s *Scene, n *Node, pt image.Point) {
			s.armed = n
			slideTo(s, n, pt)
		},
		Activate: func(s *Scene, n *Node, pt image.Point) { slideTo(s, n, pt) },
		Summary: func(n *Node) string {
			if n.Format != nil {
				return n.Format(n.Value)
			}
			return fmt.Sprintf("%.0f%%", n.Value*100)
		},
		Step: func(n *Node, d int) bool {
			step := n.StepSize
			if step <= 0 {
				step = 0.05
			}
			was := n.Value
			n.Value = clamp01(n.Value + float64(d)*step)
			return n.Value != was
		},
	},

	Options: {
		Pickable:  always,
		Focusable: always,
		Press:     arm,
		// A click on an options row steps it forward, exactly like the right
		// arrow; the step body is written out rather than calling Nudge because
		// Nudge reads this table back (a compile-time cycle).
		Activate: func(_ *Scene, n *Node, _ image.Point) {
			if len(n.Items) == 0 {
				return
			}
			n.Index = (n.Index + 1) % len(n.Items)
			if n.Changed != nil {
				n.Changed(n)
			}
		},
		Summary: func(n *Node) string {
			if n.Index >= 0 && n.Index < len(n.Items) {
				return n.Items[n.Index]
			}
			return ""
		},
		Step: func(n *Node, d int) bool {
			if len(n.Items) == 0 {
				return false
			}
			n.Index = (n.Index + d + len(n.Items)) % len(n.Items)
			return true
		},
	},

	List: {
		Pickable:  always,
		Focusable: always,
		// A press on a row may become a drag of the list, so it records where and
		// at which scroll offset the pointer went down.
		Press: func(_ *Scene, n *Node, pt image.Point) {
			n.pressPt, n.pressSet = pt, true
			n.pressRow, n.moved, n.vel = n.Scroll, 0, 0
		},
		// Selecting a row on release is the scene's job (a press that moved is a
		// drag, not a click), so a List has no Activate of its own.
		Summary: func(n *Node) string {
			return fmt.Sprintf("%d/%d", n.Index+1, len(n.Items))
		},
		Step: func(n *Node, d int) bool {
			if len(n.Items) == 0 {
				return false
			}
			next := n.Index + d
			if next < 0 {
				next = 0
			}
			if next >= len(n.Items) {
				next = len(n.Items) - 1
			}
			moved := next != n.Index
			n.Index = next
			return moved
		},
	},

	Grid: {
		Pickable:  always,
		Focusable: always,
		// A grid is picked by arithmetic on release; pressing only takes the
		// focus, so a click that turns into a wheel scroll still lands on the
		// same cell.
		Press: func(_ *Scene, n *Node, pt image.Point) {
			n.pressPt, n.pressSet = pt, true
		},
		// Same as List: the release path maps the point to a cell.
		Summary: func(n *Node) string {
			return fmt.Sprintf("%d/%d", n.Index+1, n.Count)
		},
	},

	Slot: {
		Pickable: always,
		// An empty slot that can neither give nor take an item is decoration.
		Focusable: func(n *Node) bool { return n.Get != nil || n.Drop != nil },
		Press:     arm,
		Activate: func(_ *Scene, n *Node, _ image.Point) {
			if n.Press != nil {
				n.Press(n)
			}
		},
		Summary: func(n *Node) string {
			if it := n.item(); it != nil {
				if it.Count > 1 {
					return fmt.Sprintf("%s x%d", it.Name, it.Count)
				}
				return it.Name
			}
			return ""
		},
	},

	Field: {
		Pickable:  always,
		Focusable: always,
		Press:     arm,
		Summary: func(n *Node) string {
			if n.Text == "" {
				return n.Hint
			}
			return n.Text
		},
	},

	Custom: {
		// Drawing alone is decoration; a Press makes it a control. A clickable 3D
		// icon is focusable and clickable exactly like a button.
		Pickable:  func(n *Node) bool { return n.Press != nil },
		Focusable: func(n *Node) bool { return n.Press != nil },
		Activate: func(_ *Scene, n *Node, _ image.Point) {
			if n.Press != nil {
				n.Press(n)
			}
		},
	},
}

// behavior returns the table entry for a Kind. An unknown Kind (one a caller
// invented) behaves like decoration: it draws if it was told to, and takes no
// part in picking or focus. That is the safe default for a string-typed enum.
func behavior(k Kind) kindBehavior { return kindTable[k] }

// Pickable reports whether a pointer over the node belongs to it.
func (n *Node) Pickable() bool {
	if n.Hidden {
		return false
	}
	if f := behavior(n.Kind).Pickable; f != nil {
		return f(n)
	}
	return false
}
