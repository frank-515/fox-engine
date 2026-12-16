package ui

import (
	"image"

	foxtext "github.com/frank-515/fox-engine/pkg/text"
)

// Anchors and flow.
//
// Every widget before this file placed itself with a hand-written image.Rect:
// "the row starts 12 px in, is 18 tall, the next one starts 44". That is fine for
// two rows and becomes a source of drift at fifteen — one row changes height and
// every rectangle below it has to be edited by hand, and the one that is missed
// overlaps its neighbour (the footer buttons used to do exactly that).
//
// The two helpers here cover almost every case without introducing a constraint
// solver: a Flow hands out consecutive rectangles along one axis, and Place puts
// one rectangle somewhere inside another by anchor. Both are pure functions on
// rectangles, so a layout can be tested without a scene.

// HAlign is where a rectangle sits horizontally inside its area.
type HAlign uint8

// VAlign is where a rectangle sits vertically inside its area.
type VAlign uint8

const (
	// HLeft, HCenter and HRight pin the rectangle's left edge, its centre or its
	// right edge to the area.
	HLeft HAlign = iota
	HCenter
	HRight

	// VTop, VMiddle and VBottom are the vertical equivalents.
	VTop VAlign = iota
	VMiddle
	VBottom
)

// Anchor says how to place a rectangle of a given size inside an area, with an
// extra offset in case two anchored things share a corner.
type Anchor struct {
	H  HAlign
	V  VAlign
	DX int
	DY int
}

// Prebuilt anchors for the common corners and edges.
var (
	TopLeft      = Anchor{H: HLeft, V: VTop}
	TopCenter    = Anchor{H: HCenter, V: VTop}
	TopRight     = Anchor{H: HRight, V: VTop}
	MiddleLeft   = Anchor{H: HLeft, V: VMiddle}
	MiddleCenter = Anchor{H: HCenter, V: VMiddle}
	MiddleRight  = Anchor{H: HRight, V: VMiddle}
	BottomLeft   = Anchor{H: HLeft, V: VBottom}
	BottomCenter = Anchor{H: HCenter, V: VBottom}
	BottomRight  = Anchor{H: HRight, V: VBottom}
)

// Place puts a w×h rectangle inside area according to a, then shifts it by the
// anchor's offset. A rectangle larger than the area is still placed by the same
// rule, so a left-aligned thing never jumps to the middle when it overflows.
func Place(area image.Rectangle, a Anchor, w, h int) image.Rectangle {
	x := area.Min.X
	switch a.H {
	case HCenter:
		x = area.Min.X + (area.Dx()-w)/2
	case HRight:
		x = area.Max.X - w
	}
	y := area.Min.Y
	switch a.V {
	case VMiddle:
		y = area.Min.Y + (area.Dy()-h)/2
	case VBottom:
		y = area.Max.Y - h
	}
	return image.Rect(x+a.DX, y+a.DY, x+a.DX+w, y+a.DY+h)
}

// Inset returns area shrunk by the theme's inner padding, which is the rectangle
// a panel's contents should be laid out in.
func (t Theme) Inset(area image.Rectangle) image.Rectangle {
	r := area.Inset(t.Pad)
	if r.Dx() < 0 || r.Dy() < 0 {
		return image.Rectangle{Min: area.Min, Max: area.Min}
	}
	return r
}

// Flow hands out rectangles along one axis: a column (VBox) or a row (HBox).
//
//	f := ui.VBox(pane, 4)
//	title := f.Next(14)   // full width, 14 tall
//	body := f.Next(40)    // starts 18 px below the title
//	rest := f.Rest()      // whatever is left, for a list or a paragraph
type Flow struct {
	area     image.Rectangle
	gap      int
	vertical bool
	used     int
}

// VBox flows down: each Next spans the full width of area.
func VBox(area image.Rectangle, gap int) *Flow {
	return &Flow{area: area, gap: gap, vertical: true}
}

// HBox flows across: each Next spans the full height of area.
func HBox(area image.Rectangle, gap int) *Flow {
	return &Flow{area: area, gap: gap}
}

// Next hands out a rectangle that spans the cross axis and is size pixels along
// the flow axis, leaving gap pixels before it when something came first.
func (f *Flow) Next(size int) image.Rectangle {
	return f.NextSized(size, 0)
}

// NextSized hands out a rectangle of size pixels along the flow axis and cross
// pixels across it; cross <= 0 means "span the whole area".
func (f *Flow) NextSized(size, cross int) image.Rectangle {
	if f.used > 0 {
		f.used += f.gap
	}
	var r image.Rectangle
	if f.vertical {
		if cross <= 0 {
			cross = f.area.Dx()
		}
		r = image.Rect(f.area.Min.X, f.area.Min.Y+f.used,
			f.area.Min.X+cross, f.area.Min.Y+f.used+size)
	} else {
		if cross <= 0 {
			cross = f.area.Dy()
		}
		r = image.Rect(f.area.Min.X+f.used, f.area.Min.Y,
			f.area.Min.X+f.used+size, f.area.Min.Y+cross)
	}
	f.used += size
	return r
}

// Rest is what is left after the rectangles handed out so far: the body of a
// dialog, the viewport of a log. It is not affected by the gap.
func (f *Flow) Rest() image.Rectangle {
	if f.vertical {
		return image.Rect(f.area.Min.X, f.area.Min.Y+f.used, f.area.Max.X, f.area.Max.Y)
	}
	return image.Rect(f.area.Min.X+f.used, f.area.Min.Y, f.area.Max.X, f.area.Max.Y)
}

// Cursor is the point the next rectangle starts at, for a layout that needs to
// draw something between rows.
func (f *Flow) Cursor() image.Point {
	if f.vertical {
		return image.Pt(f.area.Min.X, f.area.Min.Y+f.used)
	}
	return image.Pt(f.area.Min.X+f.used, f.area.Min.Y)
}

// Rows measures a list of strings once, so a wrapped list can answer "which row
// is at 137 px" and "how tall is the whole thing" without re-wrapping every row
// on every frame. Text wrapping is cached inside pkg/text, but the row heights
// themselves have to be summed, and that is what this type keeps.
//
// A list built with Rows scrolls in pixels; a list without it keeps the uniform
// RowHeight and scrolls in rows. Both keep working, and the difference is confined
// to this file plus three branches in the scene.
type Rows struct {
	heights []float64 // per row
	tops    []float64 // len(heights)+1 cumulative offsets
}

// NewRows wraps every item at width and records the height of the wrapped block.
// A nil font falls back to one line per row, so a scene without a text.Font still
// lays out (it just cannot wrap).
func NewRows(items []string, font *foxtext.Font, width, line float64) *Rows {
	if line <= 0 {
		line = 12
	}
	r := &Rows{
		heights: make([]float64, len(items)),
		tops:    make([]float64, len(items)+1),
	}
	for i, s := range items {
		h := 1.0
		if font != nil && width > 0 {
			h = float64(len(font.Wrap(s, width)))
			if h < 1 {
				h = 1
			}
		}
		r.heights[i] = h * line
		r.tops[i+1] = r.tops[i] + r.heights[i]
	}
	return r
}

// Len is how many rows there are.
func (r *Rows) Len() int {
	if r == nil {
		return 0
	}
	return len(r.heights)
}

// Total is the height of every row together, in pixels.
func (r *Rows) Total() float64 {
	if r == nil || len(r.tops) == 0 {
		return 0
	}
	return r.tops[len(r.tops)-1]
}

// Top is the y offset of row i, relative to the first row.
func (r *Rows) Top(i int) float64 {
	if r == nil || len(r.tops) == 0 {
		return 0
	}
	if i < 0 {
		return 0
	}
	if i >= len(r.tops) {
		return r.tops[len(r.tops)-1]
	}
	return r.tops[i]
}

// Height is the height of one row.
func (r *Rows) Height(i int) float64 {
	if r == nil || i < 0 || i >= len(r.heights) {
		return 0
	}
	return r.heights[i]
}

// IndexAt is the row at y pixels from the top of the content. It clamps: a point
// past the end picks the last row, which is what a click on the empty space below
// a short list should do.
func (r *Rows) IndexAt(y float64) int {
	if r == nil || len(r.heights) == 0 {
		return -1
	}
	if y < 0 {
		return 0
	}
	lo, hi := 0, len(r.heights)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if r.tops[mid] <= y {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// Visible returns the half-open range of rows that intersect [y0, y1), plus the
// pixel offset of the first one. This is the whole point of the type: a thousand
// messages cost the sum over the visible dozen.
func (r *Rows) Visible(y0, y1 float64) (first, last int, offset float64) {
	if r == nil || len(r.heights) == 0 {
		return 0, 0, 0
	}
	first = r.IndexAt(y0)
	last = r.IndexAt(y1) + 1
	if last > len(r.heights) {
		last = len(r.heights)
	}
	return first, last, r.tops[first]
}
