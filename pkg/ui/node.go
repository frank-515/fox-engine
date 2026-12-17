package ui

import (
	"hash/fnv"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	foxtext "github.com/frank-515/fox-engine/pkg/text"
)

// This file is the engine's own UI layer: plain data, no device access.
//
// The layer used to sit next to an ebitenui wrapper, which meant a game had to
// pick one and live with the split. v0.14 keeps a single door: a Scene of Nodes.
// A Node carries its own rectangle, its own children and its own callbacks, and
// the scene walks it for picking, keyboard navigation, drawing and dumping.
//
// The one rule that makes the whole thing testable: nothing here reads Ebiten's
// mouse, keyboard or clock. A frame of intent arrives as an Input value, so the
// same click path runs in a window (input.go translates the real device), in a
// headless host (the protocol translates a request line) and in a unit test (a
// struct literal).

// Room reserved inside a slider: the name on the left, the value on the right.
const (
	sliderNameWidth  = 56
	sliderValueWidth = 34
	// sliderValueGap keeps the knob off the number it is reporting.
	sliderValueGap = 6
)

// dragThreshold is the distance, in logical pixels, that separates a click from a
// drag. Below it a press-and-release is a click; above it the pointer is carrying
// something (an item, a list, a window).
const dragThreshold = 3

// Kind is what a node draws and how it reacts.
type Kind string

// The widget kinds. Panel and Window are containers: they draw a frame and hold
// children. Label is decoration. The rest are controls.
const (
	Panel   Kind = "panel"
	Label   Kind = "label"
	Button  Kind = "button"
	Toggle  Kind = "toggle"
	Slider  Kind = "slider"
	Options Kind = "options"

	// Window is a floating window: a title bar you can drag, a close box, a body
	// that clips its children. Dragging moves the window's Rect only — children
	// are stored relative to it, so they follow without any bookkeeping.
	Window Kind = "window"
	// List is a scrolled, clipped list of text rows. Rows are virtual: a thousand
	// entries cost one node and only the visible ones are drawn.
	List Kind = "list"
	// Slot is an inventory cell. It holds at most one Item and takes part in
	// drag and drop.
	Slot Kind = "slot"
	// Progress is a read-only 0..1 bar.
	Progress Kind = "progress"
	// Separator is a one-pixel line.
	Separator Kind = "separator"
	// Sprite is an image drawn in the UI, for icons and portraits.
	Sprite Kind = "sprite"
	// Field is a one-line text input. It edits at the end — append, delete the last
	// rune — which is what a chat box or a rename dialog needs; moving a caret
	// inside the text is a later feature, not a silent half of this one.
	Field Kind = "field"
	// Grid is a virtual lattice of cells with its own pixel scroll. See Cols.
	Grid Kind = "grid"
	// Custom draws itself through OnDraw: a 3D icon, a chart, a minimap, an
	// animated portrait. It is the escape hatch that keeps every future widget
	// from needing a new Kind — and the reason the widget layer never has to know
	// what a mesh is.
	Custom Kind = "custom"
)

// Item is the thing a Slot holds and a drag carries. Colour is what the demo
// draws; a real game would put a sprite frame here instead.
type Item struct {
	Name   string
	Count  int
	Colour color.RGBA
}

// Coloured returns the item's colour, deriving a stable one from the name when
// the item was built without one. Two runs of the same binary agree, which is
// what a visual baseline needs.
func (it Item) Coloured() color.RGBA {
	if it.Colour.A != 0 {
		return it.Colour
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(it.Name))
	n := h.Sum32()
	return color.RGBA{
		R: uint8(80 + n%120),
		G: uint8(80 + (n>>8)%120),
		B: uint8(80 + (n>>16)%120),
		A: 255,
	}
}

// Node is one widget.
//
// Rect is in logical canvas pixels, relative to the parent's origin (top-level
// nodes are relative to the canvas). Fields are grouped by kind and the zero
// value of the unused ones is harmless, which keeps a Node a plain data record:
// easy to build, easy to diff, easy to read back in a hierarchy dump.
type Node struct {
	Kind Kind
	// Name is the stable identifier: what a test, a save file or an agent uses to
	// mean "this control". Unique inside a scene is the caller's job.
	Name string
	// Rect is relative to the parent, or to the canvas for a top-level node.
	Rect image.Rectangle
	// Text is the label. A window puts it in the title bar, a list ignores it, a
	// slot uses it as the item name when no Item is set.
	Text string
	// Hint is a one-line help string, shown as a tooltip while hovered.
	Hint string
	// Disabled greys a node out and keeps it out of keyboard navigation.
	Disabled bool
	// Hidden removes it from drawing, picking and navigation.
	Hidden bool

	// Press runs when a button is clicked or confirmed. Optional.
	Press func(*Node)
	// On is a toggle's state, and Changed runs after it flips.
	On      bool
	Changed func(*Node)

	// Value is a slider's position, 0..1. StepSize is the keyboard increment.
	Value    float64
	StepSize float64
	// Format renders the value; nil means a percentage.
	Format func(float64) string

	// Items and Index are an options row, and the rows of a list.
	Items []string
	Index int
	// Wrap makes a label or a list's rows wrap their text to the node's width
	// instead of running off the edge. With MaxLines = 0 the block takes as many
	// lines as it needs; a list sizes each row from the measured height (see Rows).
	Wrap bool
	// MaxLines caps a wrapped label: 0 means no cap, otherwise the last line ends
	// with an ellipsis. A list row is never capped by this — its height depends on
	// it, and a capped row would hide text the scroll bar promised.
	MaxLines int
	// Spans is a label's rich text: several runs in one paragraph, each with its own
	// colour, wrapped as a single block. When set it wins over Text.
	Spans []foxtext.Span
	// ItemSpans, when set, gives each list row its own colours: ItemSpans[i] must
	// spell the same text as Items[i] (it only adds colour, never length), which is
	// what lets a chat log colour the sender inside a wrapped message.
	ItemSpans [][]foxtext.Span
	// Rows, when set on a List, replaces the uniform row height with measured rows:
	// every item is wrapped to the list's width and each row is as tall as its text.
	// Such a list scrolls in pixels; leave it nil and the list keeps RowHeight and
	// scrolls in rows. Built with NewRows.
	Rows *Rows
	// Scroll is a list's scroll position in rows. It is state, not layout: the
	// physics writes it, drawing and picking read it.
	Scroll float64

	// Children are drawn after the node and picked before it, so a child wins a
	// click that lands on both. Clip cuts them off at the parent's edge.
	Children []*Node
	// Clip clips children to Rect. Windows, lists and scroll areas set it.
	Clip bool

	// Get and Drop make a node a drag source and a drop target. A slot that holds
	// something returns it from Get; a slot that accepts it implements Drop.
	Get  func(*Node) *Item
	Drop func(dst *Node, it *Item, src *Node) bool

	// Grid fields. A Grid is a virtual grid of cells drawn by a callback: it asks
	// for the cells that are on screen and nothing else, so a 200-slot bag costs
	// what a 20-slot one costs. Cells are not nodes: a bag of a thousand items
	// would otherwise be a thousand nodes to lay out, hit-test and dump.
	//
	//	Cols, CellW, CellH describe the lattice, Count how many cells exist.
	//	Scroll is the pixel offset of the first visible row of cells.
	Cols  int
	CellW int
	CellH int
	Count int
	// DrawCell paints cell idx into abs, which is already clipped to the grid.
	DrawCell func(dst *ebiten.Image, abs image.Rectangle, idx int)
	// PressCell runs when a cell is clicked or confirmed.
	PressCell func(idx int)

	// MaxLen caps what a Field accepts, in runes. 0 means no cap.
	MaxLen int
	// Caret is a Field's insertion point, in runes from the start of Text. Anchor
	// is the fixed end of the selection: -1 means no selection, otherwise the
	// selected runes are the ones between Anchor and Caret, either way round. The
	// zero value (Caret 0, Anchor 0) is read as "no selection" so a field built
	// with a literal keeps appending at the end until it is first focused.
	Caret  int
	Anchor int
	// Src is the image a Sprite draws.
	Src *ebiten.Image
	// OnDraw paints a Custom node. The rectangle is absolute, in canvas pixels,
	// and the node is already clipped to it, so a 3D viewport can be handed
	// straight to a renderer:
	//
	//	n.OnDraw = func(dst *ebiten.Image, r image.Rectangle) {
	//		world.Draw(dst, r, gfx3d.Orbit(target, yaw, pitch, dist))
	//	}
	//
	// Set Press as well and the node also takes clicks, which is what a
	// clickable 3D icon or a rotating preview needs.
	OnDraw func(dst *ebiten.Image, abs image.Rectangle)

	// Parent is set by Scene.Add and Node.Add; a top-level node has none.
	Parent *Node

	// Runtime state, owned by the scene.
	abs         image.Rectangle // absolute rect, recomputed by every layout pass
	vel         float64         // list: rows per frame of inertial scroll
	pressPt     image.Point
	pressSet    bool
	pressRow    float64
	moved       float64
	caretSeeded bool // a Field's caret has been placed at least once
}

// Add appends children and returns the parent, so a tree can be built in one
// expression.
func (n *Node) Add(children ...*Node) *Node {
	for _, c := range children {
		c.Parent = n
		n.Children = append(n.Children, c)
	}
	return n
}

// Focusable reports whether keyboard navigation may land on the node.
func (n *Node) Focusable() bool {
	if n.Hidden || n.Disabled {
		return false
	}
	if f := behavior(n.Kind).Focusable; f != nil {
		return f(n)
	}
	return false
}

// Bounds is the node's rectangle relative to its parent, for callers that do not
// want the field name.
func (n *Node) Bounds() image.Rectangle { return n.Rect }

// Summary renders the node's state as one short string, the way an agent wants to
// read it: "on", "80%", "中文", "12/40" for a list, or the item name for a slot.
func (n *Node) Summary() string {
	if f := behavior(n.Kind).Summary; f != nil {
		return f(n)
	}
	return ""
}

// item is the slot's contents, nil when empty.
func (n *Node) item() *Item {
	if n.Get != nil {
		return n.Get(n)
	}
	if n.Text == "" {
		return nil
	}
	return &Item{Name: n.Text}
}

// Nudge adjusts a node the way one arrow-key press does: one row for options and
// lists, one step for a slider. Direction is -1 or +1.
func (n *Node) Nudge(d int) {
	if d == 0 {
		return
	}
	if f := behavior(n.Kind).Step; f != nil && f(n, d) && n.Changed != nil {
		n.Changed(n)
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// clampF is clamp for arbitrary bounds, used by the scroll spring.
func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Input is one frame of intent, already translated out of whatever device
// produced it: real mouse and keys in a window, a request line in a headless
// host, a struct literal in a test.
type Input struct {
	// Mouse is the pointer in logical canvas pixels.
	Mouse image.Point
	// Down is the left button held.
	Down bool
	// Pressed is the frame the button went down.
	Pressed bool
	// Released is the frame it came up: a completed click at Mouse.
	Released bool
	// Wheel is the vertical scroll of this frame in rows, positive meaning "away
	// from the player" — the direction a list scrolls down.
	Wheel float64

	// Keyboard edges, one frame each. Named KeyDown and friends because Down above
	// is the mouse button; Go has one namespace per struct.
	KeyUp, KeyDown, KeyLeft, KeyRight, Activate bool

	// Pause is "open the pause screen": Escape in a window, Start on a pad, and
	// nothing else. It is separate from Cancel because on a pad B already means
	// "go back" inside a menu and something else entirely inside a game — using B
	// to open the pause screen in a game where B is also dash means every dash
	// pauses. Cancel still closes the menu once it is open.
	Pause bool

	// Tab is the traversal of one Tab press: +1 forwards, -1 backwards (Shift+Tab),
	// 0 for none. A direction rather than a bool, because a menu needs both ways
	// and a caller reading Tab once should not have to look at another field.
	Tab int
	// Cancel is "go back": Escape in a window, B on a pad. It leaves a modal, then
	// closes the front window, then reports that there was nothing to leave — the
	// host decides what an unhandled Cancel means (usually "quit").
	Cancel bool

	// Typed is the text entered this frame, as runes: IME composition, dead keys and
	// the keyboard layout are already resolved by the host, so a Chinese input
	// method's committed text arrives here exactly like an ASCII keypress does.
	Typed     []rune
	Backspace bool
	// Delete removes forward. It used to be folded into Backspace, which made
	// Delete-at-caret impossible; with a caret the two are different keys.
	Delete bool

	// Cursor motion and selection for the focused field. Home and End are edges, not
	// holds: a field is one line, so "to the start" is a jump, not a repeat.
	Home, End bool
	// Shift turns the next cursor motion into a selection, the way every text box
	// works. It is a level, not an edge: it is read in the same frame as a motion.
	Shift bool
	// SelectAll, Copy, Cut, Paste are the clipboard edges, already resolved from
	// Cmd/Ctrl combinations by the host. Copy and Cut on an empty selection do
	// nothing; Paste on an empty clipboard does nothing.
	SelectAll, Copy, Cut, Paste bool
}
