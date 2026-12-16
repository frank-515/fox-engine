package ui

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// The controls: the parts of the UI that hold state and take input.
//
// This file is separate from chrome.go on purpose. A control answers "what am I
// worth" and "what happens when I am clicked"; the chrome answers "what does a
// window look like". A game that reskins its frames does not touch a control, and
// a game that adds a widget does not touch the frame drawing. Both talk through
// the same Node record, so the split costs no indirection at runtime.

// Button is a labelled rectangle that runs Press when clicked or confirmed.
func NewButton(name, text string, r image.Rectangle, press func(*Node)) *Node {
	return &Node{Kind: Button, Name: name, Text: text, Rect: r, Press: press}
}

// Toggle is a checkbox with a label; Changed runs after it flips.
func NewToggle(name, text string, r image.Rectangle, on bool, changed func(*Node)) *Node {
	return &Node{Kind: Toggle, Name: name, Text: text, Rect: r, On: on, Changed: changed}
}

// Slider is a 0..1 bar; the label sits on the left, the readout on the right.
func NewSlider(name, text string, r image.Rectangle, value float64, changed func(*Node)) *Node {
	return &Node{Kind: Slider, Name: name, Text: text, Rect: r, Value: clamp01(value), Changed: changed}
}

// Options is a row that cycles through strings with the arrows or a click.
func NewOptions(name, text string, r image.Rectangle, items []string, index int, changed func(*Node)) *Node {
	if index < 0 || index >= len(items) {
		index = 0
	}
	return &Node{Kind: Options, Name: name, Text: text, Rect: r, Items: items, Index: index, Changed: changed}
}

// List is a clipped, scrolled column of rows. Rows are virtual: a thousand
// entries cost one node and one draw loop.
func NewList(name string, r image.Rectangle, items []string, index int) *Node {
	return &Node{Kind: List, Name: name, Rect: r, Items: items, Index: index, Clip: true}
}

// Slot is an inventory cell. get reports what it holds, drop accepts an item
// from another slot; either may be nil, which makes the slot a plain display.
func NewSlot(name string, r image.Rectangle, get func(*Node) *Item, drop func(dst *Node, it *Item, src *Node) bool) *Node {
	return &Node{Kind: Slot, Name: name, Rect: r, Get: get, Drop: drop}
}

// Progress is a read-only bar, 0..1, for cast times, loading and health.
func NewProgress(name string, r image.Rectangle, value float64) *Node {
	return &Node{Kind: Progress, Name: name, Rect: r, Value: clamp01(value)}
}

// Separator is a one-pixel line across its rectangle.
func NewSeparator(name string, r image.Rectangle) *Node {
	return &Node{Kind: Separator, Name: name, Rect: r}
}

// Sprite is an image placed in the UI, for icons and portraits. It is decoration:
// it draws, it does not take input.
func NewSprite(name string, r image.Rectangle, src *ebiten.Image) *Node {
	return &Node{Kind: Sprite, Name: name, Rect: r, Src: src}
}

// WithHint sets the tooltip line and returns the node, so a constructor chain
// reads as one sentence. The field itself is Hint; a method cannot share the name.
func (n *Node) WithHint(text string) *Node { n.Hint = text; return n }

// Disable greys a control out and removes it from navigation.
func (n *Node) Disable(v bool) *Node { n.Disabled = v; return n }

// SetItems replaces a list's or an options row's contents, keeping the index in
// range and the scroll inside the new length.
func (n *Node) SetItems(items []string) {
	n.Items = items
	if n.Index >= len(items) {
		n.Index = len(items) - 1
	}
	if n.Index < 0 {
		n.Index = 0
	}
	if n.Scroll < 0 {
		n.Scroll = 0
	}
}

// Selected is a list's selected row index.
func (n *Node) Selected() int { return n.Index }

// Select moves the highlight without firing callbacks, the way restoring a save
// does. It reports whether the row changed.
func (n *Node) Select(i int) bool {
	was := n.Index
	if i < 0 {
		i = 0
	}
	if i >= len(n.Items) && len(n.Items) > 0 {
		i = len(n.Items) - 1
	}
	n.Index = i
	return was != i
}

// ---------------------------------------------------------------------------
// behaviour shared by the click path and the frame path

// activateAt is the click body for a control. It is a method on Scene because a
// slider needs theme-independent geometry and a list needs its layout.
// slideTo moves a slider's knob to where the pointer is. It is separate from
// activateAt so the kind table can call it without pointing back at the table.
func slideTo(s *Scene, n *Node, pt image.Point) {
	lo, hi := s.sliderTrack(n)
	if hi <= lo {
		return
	}
	was := n.Value
	n.Value = clamp01((float64(pt.X) - float64(lo)) / float64(hi-lo))
	// Only a real change is a change: a press that lands where the knob already
	// is must not spam the game with audio-setting writes.
	if n.Value != was && n.Changed != nil {
		n.Changed(n)
	}
}

func (s *Scene) activateAt(n *Node, pt image.Point) {
	if b := behavior(n.Kind); b.Activate != nil {
		b.Activate(s, n, pt)
	}
}

// selectRow maps a point to a list row and selects it, firing Press for the row
// and Changed when the selection moved.
func (s *Scene) selectRow(n *Node, pt image.Point) {
	row := s.rowAt(n, pt)
	if row < 0 || row >= len(n.Items) {
		return
	}
	changed := row != n.Index
	n.Index = row
	if n.Press != nil {
		n.Press(n)
	}
	if changed && n.Changed != nil {
		n.Changed(n)
	}
}

func (s *Scene) rowAt(n *Node, pt image.Point) int {
	if pt.Y < n.abs.Min.Y {
		return -1
	}
	if n.Rows != nil {
		y := float64(pt.Y-n.abs.Min.Y) + n.Scroll
		if y >= n.Rows.Total() {
			return -1
		}
		return n.Rows.IndexAt(y)
	}
	return int(n.Scroll) + (pt.Y-n.abs.Min.Y)/s.Theme.RowHeight
}

// cellAt is rowAt for a grid: which cell of the lattice the point is over, or -1.
// It is pure arithmetic on the scroll offset, so a click on cell 4 000 of a
// 100 000-cell grid costs the same as a click on cell 3.
func (s *Scene) cellAt(n *Node, pt image.Point) int {
	if n.Cols <= 0 || n.CellW <= 0 || n.CellH <= 0 || n.Count <= 0 {
		return -1
	}
	x := pt.X - n.abs.Min.X
	y := pt.Y - n.abs.Min.Y + int(n.Scroll)
	if x < 0 || y < 0 {
		return -1
	}
	c, r := x/n.CellW, y/n.CellH
	if c >= n.Cols {
		return -1
	}
	idx := r*n.Cols + c
	if idx >= n.Count {
		return -1
	}
	return idx
}

// pixelScroll reports whether n scrolls in pixels instead of in rows: a wrapped
// list (variable row heights) and a grid both do.
func (s *Scene) pixelScroll(n *Node) bool {
	return n.Rows != nil || n.Kind == Grid
}

// wheelStep is how far one wheel notch moves n, in the units n.Scroll is in.
func (s *Scene) wheelStep(n *Node) float64 {
	if s.pixelScroll(n) {
		return float64(s.Theme.RowHeight)
	}
	return 1
}

// dragStep is how much scroll one dragged pixel is worth, in the same units.
func (s *Scene) dragStep(n *Node) float64 {
	if s.pixelScroll(n) {
		return 1
	}
	return 1 / float64(s.Theme.RowHeight)
}

// visibleRows is how many rows of a list fit inside it, at least one.
func (s *Scene) visibleRows(n *Node) int {
	rows := n.abs.Dy() / s.Theme.RowHeight
	if rows < 1 {
		rows = 1
	}
	return rows
}

// maxScroll is the last scroll position that still fills the list.
func (s *Scene) maxScroll(n *Node) float64 {
	if n.Rows != nil {
		return math.Max(0, n.Rows.Total()-float64(n.abs.Dy()))
	}
	if n.Kind == Grid {
		rows := (n.Count + n.Cols - 1) / n.Cols
		return math.Max(0, float64(rows*n.CellH-n.abs.Dy()))
	}
	over := len(n.Items) - s.visibleRows(n)
	if over < 0 {
		return 0
	}
	return float64(over)
}

// scrollTo keeps a row inside the window, the way the keyboard should.
func (s *Scene) scrollTo(n *Node, row int) {
	if n.Rows != nil {
		top, h := n.Rows.Top(row), n.Rows.Height(row)
		if top < n.Scroll {
			n.Scroll = top
		}
		if top+h > n.Scroll+float64(n.abs.Dy()) {
			n.Scroll = top + h - float64(n.abs.Dy())
		}
		n.Scroll = clampF(n.Scroll, 0, s.maxScroll(n))
		return
	}
	rows := s.visibleRows(n)
	if row < int(n.Scroll) {
		n.Scroll = float64(row)
	}
	if row >= int(n.Scroll)+rows {
		n.Scroll = float64(row - rows + 1)
	}
	n.Scroll = clampF(n.Scroll, 0, s.maxScroll(n))
}

// sliderTrack is the pixel span the value maps onto: everything but the name on
// the left and the value readout on the right. Draw and click both use it, so
// the knob lands where the pointer is.
func (s *Scene) sliderTrack(n *Node) (lo, hi float32) {
	lo = float32(n.abs.Min.X)
	if n.Text != "" {
		lo += sliderNameWidth
	}
	// The value is printed flush right, so the track has to stop short of it: at
	// 100% the knob sits at the track's end, and without this gap the knob would be
	// drawn on top of the first digit of "100%".
	hi = float32(n.abs.Max.X) - sliderValueWidth - sliderValueGap
	if hi <= lo {
		hi = float32(n.abs.Max.X)
	}
	return lo, hi
}
