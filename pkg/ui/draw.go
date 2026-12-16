package ui

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	foxtext "github.com/frank-515/fox-engine/pkg/text"
)

// Draw paints the whole scene onto the logical canvas.
//
// One pass, depth first: a node paints itself, then its children clipped to its
// own rectangle when it asked for clipping. The scrim goes down first so a modal
// subtree sits on top of a dimmed scene, and the toast, the tooltip and the
// carried item go last so nothing can cover them.
func (s *Scene) Draw(dst *ebiten.Image) {
	s.layout()
	if s.modal != nil {
		s.chrome().Scrim(dst, s)
	}
	for i, n := range s.nodes {
		front := i == len(s.nodes)-1
		s.drawNode(dst, n, front)
	}
	if s.Toast != "" {
		s.chrome().Toast(dst, s, s.Toast)
	}
	if s.drag != nil && s.drag.live {
		s.chrome().Ghost(dst, s, s.drag.item, s.mouse)
	} else if s.hover != nil && s.hover.Hint != "" {
		s.chrome().Tooltip(dst, s, s.hover.Hint, s.mouse)
	}
}

func (s *Scene) drawNode(dst *ebiten.Image, n *Node, front bool) {
	if n.Hidden {
		return
	}
	switch n.Kind {
	case Panel:
		s.chrome().Panel(dst, s, n)

	case Window:
		s.chrome().Window(dst, s, n, front)

	case Label:
		s.drawLabel(dst, n)

	case Button:
		th := s.Theme
		bg, border := th.Panel, th.PanelBorder
		if n.Disabled {
			bg, border = th.Panel, th.TextDim
		} else if n == s.hover || n == s.Focused() {
			bg, border = th.PanelHover, th.Accent
		}
		fillRect(dst, n.abs, bg)
		strokeRect(dst, n.abs, border)
		s.textCentered(dst, n.Text, n.abs, s.labelColor(n))

	case Toggle:
		th := s.Theme
		box := image.Rect(n.abs.Min.X, n.abs.Min.Y+(n.abs.Dy()-9)/2, n.abs.Min.X+9, n.abs.Min.Y+(n.abs.Dy()+9)/2)
		fillRect(dst, box, th.Panel)
		if n.On {
			fillRect(dst, box, th.Accent)
		}
		edge := th.PanelBorder
		if n == s.hover || n == s.Focused() {
			edge = th.Accent
		}
		strokeRect(dst, box, edge)
		if n.On {
			// A tick, drawn as two lines: a font glyph would be one more thing to
			// subset, and at 9x9 it would not read anyway.
			cx := float32(box.Min.X) + 4.5
			cy := float32(box.Min.Y) + 4.5
			vector.StrokeLine(dst, cx-2, cy, cx-0.5, cy+2, 1, th.Panel, false)
			vector.StrokeLine(dst, cx-0.5, cy+2, cx+2.5, cy-2.5, 1, th.Panel, false)
		}
		s.text(dst, n.Text, box.Max.X+5, s.textTop(n), s.labelColor(n))

	case Slider:
		// The name sits on the left and the value on the right, so the track is
		// what is left over. Clicking maps through the same track as drawing, so
		// a click at the knob's centre does not move the knob.
		th := s.Theme
		trackX, trackEnd := s.sliderTrack(n)
		if n.Text != "" {
			s.text(dst, n.Text, n.abs.Min.X, s.textTop(n), s.labelColor(n))
		}
		trackY := float32(n.abs.Min.Y) + float32(n.abs.Dy())/2 - 1
		trackW := trackEnd - trackX
		fillRect(dst, image.Rect(int(trackX), int(trackY), int(trackEnd), int(trackY)+2), th.PanelBorder)
		fillRect(dst, image.Rect(int(trackX), int(trackY), int(trackX+trackW*float32(n.Value)), int(trackY)+2), th.Accent)
		knobX := trackX + trackW*float32(n.Value)
		knob := color.Color(th.Text)
		if n == s.hover || n == s.Focused() {
			knob = th.Accent
		}
		vector.DrawFilledRect(dst, knobX-1, trackY-3, 3, 8, knob, false)
		s.text(dst, n.Summary(), n.abs.Max.X-sliderValueWidth, s.textTop(n), th.TextDim)

	case Options:
		s.text(dst, n.Text, n.abs.Min.X, s.textTop(n), s.labelColor(n))
		arrows := "< " + n.Summary() + " >"
		w, _ := text.Measure(arrows, s.Face, s.Line)
		s.text(dst, arrows, n.abs.Max.X-int(w), s.textTop(n), s.labelColor(n))
		if n == s.hover || n == s.Focused() {
			vector.StrokeRect(dst, float32(n.abs.Min.X)-2.5, float32(n.abs.Min.Y)+0.5,
				float32(n.abs.Dx())+4, float32(n.abs.Dy())-1, 1, s.Theme.Accent, false)
		}

	case List:
		s.drawList(dst, n)

	case Grid:
		s.drawGrid(dst, n)

	case Field:
		s.drawField(dst, n)

	case Slot:
		s.drawSlot(dst, n)

	case Progress:
		th := s.Theme
		fillRect(dst, n.abs, th.Panel)
		fillRect(dst, image.Rect(n.abs.Min.X, n.abs.Min.Y,
			n.abs.Min.X+int(float64(n.abs.Dx())*n.Value), n.abs.Max.Y), th.Accent)
		strokeRect(dst, n.abs, th.PanelBorder)
		if n.Text != "" {
			s.textCentered(dst, n.Text, n.abs, th.Text)
		}

	case Separator:
		y := n.abs.Min.Y + n.abs.Dy()/2
		vector.StrokeLine(dst, float32(n.abs.Min.X), float32(y), float32(n.abs.Max.X), float32(y), 1, s.Theme.PanelBorder, false)

	case Custom:
		if n.OnDraw != nil {
			n.OnDraw(dst, n.abs)
		}

	case Sprite:
		if n.Src != nil {
			op := &ebiten.DrawImageOptions{}
			b := n.Src.Bounds()
			if b.Dx() > 0 && b.Dy() > 0 {
				op.GeoM.Scale(float64(n.abs.Dx())/float64(b.Dx()), float64(n.abs.Dy())/float64(b.Dy()))
			}
			op.GeoM.Translate(float64(n.abs.Min.X), float64(n.abs.Min.Y))
			dst.DrawImage(n.Src, op)
		}
	}

	for _, c := range n.Children {
		child := dst
		if n.Clip {
			clip := n.abs
			// A window clips to its body, not to its title bar: a child placed at
			// y=0 means "top of the content", under the bar.
			if n.Kind == Window {
				clip = image.Rect(n.abs.Min.X, n.abs.Min.Y+s.titleHeight(), n.abs.Max.X, n.abs.Max.Y)
			}
			if sub, ok := dst.SubImage(clip).(*ebiten.Image); ok {
				child = sub
			}
		}
		s.drawNode(child, c, false)
	}

	// The keyboard focus ring goes on last, over the children: it is the one mark
	// that has to survive whatever the control painted inside, and it is drawn
	// outside the control's own rectangle so it never hides text.
	if s.ring && n == s.focus && n.Focusable() {
		r := n.abs.Inset(-2)
		vector.StrokeRect(dst, float32(r.Min.X)+0.5, float32(r.Min.Y)+0.5,
			float32(r.Dx())-1, float32(r.Dy())-1, 2, s.Theme.Accent, false)
	}
}

// drawList paints the visible rows, the selection and the scrollbar.
func (s *Scene) drawList(dst *ebiten.Image, n *Node) {
	if n.Rows != nil {
		s.drawWrappedList(dst, n)
		return
	}
	th := s.Theme
	fillRect(dst, n.abs, th.Panel)
	strokeRect(dst, n.abs, th.PanelBorder)

	rows := s.visibleRows(n)
	first := int(n.Scroll)
	frac := n.Scroll - float64(first)
	clip, ok := dst.SubImage(n.abs.Inset(1)).(*ebiten.Image)
	if !ok {
		return
	}

	for i := 0; i <= rows; i++ {
		idx := first + i
		if idx < 0 || idx >= len(n.Items) {
			continue
		}
		y := n.abs.Min.Y + 1 + int((float64(i)-frac)*float64(th.RowHeight))
		row := image.Rect(n.abs.Min.X+1, y, n.abs.Max.X-1, y+th.RowHeight)
		if !row.Overlaps(n.abs) {
			continue
		}
		if idx%2 == 1 {
			fillRect(clip, row, th.RowAlt)
		}
		if idx == n.Index {
			fillRect(clip, image.Rect(row.Min.X, row.Min.Y, row.Min.X+2, row.Max.Y), th.Accent)
			s.text(clip, n.Items[idx], row.Min.X+6, y+(th.RowHeight-int(s.Line))/2, th.Accent)
		} else {
			s.text(clip, n.Items[idx], row.Min.X+6, y+(th.RowHeight-int(s.Line))/2, th.Text)
		}
	}

	// Scrollbar: only when the list overflows.
	if max := s.maxScroll(n); max > 0 {
		track := image.Rect(n.abs.Max.X-4, n.abs.Min.Y+1, n.abs.Max.X-1, n.abs.Max.Y-1)
		fillRect(dst, track, th.PanelBorder)
		h := int(float64(track.Dy()) * float64(rows) / float64(len(n.Items)))
		if h < 8 {
			h = 8
		}
		y := track.Min.Y + int(float64(track.Dy()-h)*n.Scroll/max)
		fillRect(dst, image.Rect(track.Min.X, y, track.Max.X, y+h), th.Accent)
	}
}

// drawSlot paints one inventory cell and its item.
func (s *Scene) drawSlot(dst *ebiten.Image, n *Node) {
	th := s.Theme
	fillRect(dst, n.abs, th.Slot)
	edge := th.SlotBorder
	if n == s.hover || n == s.Focused() {
		edge = th.SlotHover
	}
	strokeRect(dst, n.abs, edge)

	it := n.item()
	if it == nil {
		return
	}
	inner := n.abs.Inset(3)
	if inner.Dx() > 0 && inner.Dy() > 0 {
		fillRect(dst, inner, it.Coloured())
	}
	if it.Count > 1 {
		s.text(dst, itoa(it.Count), n.abs.Max.X-7, n.abs.Max.Y-int(s.Line)-1, th.Text)
	}
}

func (s *Scene) labelColor(n *Node) color.Color {
	switch {
	case n.Disabled:
		return s.Theme.TextDim
	case n == s.hover || n == s.Focused():
		return s.Theme.Accent
	}
	return s.Theme.Text
}

func (s *Scene) textTop(n *Node) int {
	return n.abs.Min.Y + (n.abs.Dy()-int(s.Line))/2
}

func (s *Scene) text(dst *ebiten.Image, str string, x, y int, clr color.Color) {
	if str == "" || s.Face == nil {
		return
	}
	op := &text.DrawOptions{}
	op.GeoM.Translate(float64(x), float64(y))
	op.ColorScale.ScaleWithColor(clr)
	text.Draw(dst, str, s.Face, op)
}

func (s *Scene) textCentered(dst *ebiten.Image, str string, r image.Rectangle, clr color.Color) {
	w, _ := text.Measure(str, s.Face, s.Line)
	x := r.Min.X + (r.Dx()-int(w))/2
	s.text(dst, str, x, r.Min.Y+(r.Dy()-int(s.Line))/2, clr)
}

// drawLabel paints a label, wrapped when asked. A wrapped label grows downward
// from its rectangle's top: the rectangle is the column it wraps in, and its
// height is a minimum, not a clip — a label that needed four lines still shows
// four lines unless MaxLines caps it.
func (s *Scene) drawLabel(dst *ebiten.Image, n *Node) {
	clr := s.labelColor(n)
	if len(n.Spans) > 0 {
		if s.Text == nil {
			s.text(dst, foxtext.Plain(n.Spans), n.abs.Min.X, s.textTop(n), clr)
			return
		}
		s.Text.DrawSpans(dst, n.Spans, float64(n.abs.Min.X), float64(n.abs.Min.Y), float64(n.abs.Dx()), foxtext.Left, n.MaxLines)
		return
	}
	if !n.Wrap || s.Text == nil {
		s.text(dst, n.Text, n.abs.Min.X, s.textTop(n), clr)
		return
	}
	s.Text.DrawBlock(dst, n.Text, float64(n.abs.Min.X), float64(n.abs.Min.Y), float64(n.abs.Dx()), foxtext.Left, clr)
}

// drawGrid paints the cells of a virtual grid that are on screen. Everything the
// grid needs is arithmetic: which rows are visible from the scroll offset, which
// columns from the width. A grid of a hundred thousand cells costs the same as one
// of twenty, which is the reason it is a Kind and not a thousand Slot children.
func (s *Scene) drawGrid(dst *ebiten.Image, n *Node) {
	if n.Cols <= 0 || n.CellW <= 0 || n.CellH <= 0 || n.DrawCell == nil {
		return
	}
	rows := (n.Count + n.Cols - 1) / n.Cols
	firstRow := int(n.Scroll) / n.CellH
	lastRow := (int(n.Scroll) + n.abs.Dy()) / n.CellH
	if lastRow >= rows {
		lastRow = rows - 1
	}
	for r := firstRow; r <= lastRow; r++ {
		for c := 0; c < n.Cols; c++ {
			idx := r*n.Cols + c
			if idx >= n.Count {
				return
			}
			cell := image.Rect(
				n.abs.Min.X+c*n.CellW,
				n.abs.Min.Y+r*n.CellH-int(n.Scroll),
				n.abs.Min.X+(c+1)*n.CellW,
				n.abs.Min.Y+(r+1)*n.CellH-int(n.Scroll),
			)
			if !cell.Overlaps(n.abs) {
				continue
			}
			n.DrawCell(dst, cell, idx)
		}
	}
}

// drawWrappedList paints a list whose rows have their own heights: every item is
// wrapped to the list width and the row is as tall as its text. Only the rows that
// intersect the viewport are visited, which is what makes a hundred-message chat
// log cost the same as a five-message one — the heights were measured once, in
// NewRows, and the visible range is a binary search.
func (s *Scene) drawWrappedList(dst *ebiten.Image, n *Node) {
	th := s.Theme
	fillRect(dst, n.abs, th.Panel)
	strokeRect(dst, n.abs, th.PanelBorder)

	clip, ok := dst.SubImage(n.abs.Inset(1)).(*ebiten.Image)
	if !ok {
		return
	}
	first, last, _ := n.Rows.Visible(n.Scroll, n.Scroll+float64(n.abs.Dy()-2))
	for i := first; i < last; i++ {
		if i < 0 || i >= len(n.Items) {
			continue
		}
		top := n.abs.Min.Y + 1 + int(n.Rows.Top(i)-n.Scroll)
		h := int(n.Rows.Height(i))
		row := image.Rect(n.abs.Min.X+1, top, n.abs.Max.X-1, top+h)
		if i%2 == 1 {
			fillRect(clip, row, th.RowAlt)
		}
		clr := th.Text
		if i == n.Index {
			fillRect(clip, image.Rect(row.Min.X, row.Min.Y, row.Min.X+2, row.Max.Y), th.Accent)
			clr = th.Accent
		}
		if s.Text != nil && len(n.ItemSpans) > i {
			s.Text.DrawSpans(clip, n.ItemSpans[i], float64(row.Min.X+6), float64(row.Min.Y+2),
				float64(row.Dx()-12), foxtext.Left, 0)
		} else if s.Text != nil {
			s.Text.DrawBlock(clip, n.Items[i], float64(row.Min.X+6), float64(row.Min.Y+2),
				float64(row.Dx()-12), foxtext.Left, clr)
		} else {
			s.text(clip, n.Items[i], row.Min.X+6, row.Min.Y+2, clr)
		}
	}

	if max := s.maxScroll(n); max > 0 {
		track := image.Rect(n.abs.Max.X-4, n.abs.Min.Y+1, n.abs.Max.X-1, n.abs.Max.Y-1)
		fillRect(dst, track, th.PanelBorder)
		h := int(float64(track.Dy()) * float64(n.abs.Dy()) / (n.Rows.Total() + 1))
		if h < 8 {
			h = 8
		}
		y := track.Min.Y + int(float64(track.Dy()-h)*n.Scroll/max)
		fillRect(dst, image.Rect(track.Min.X, y, track.Max.X, y+h), th.Accent)
	}
}

// drawField paints a text input: frame, text, selection, caret.
//
// The caret is drawn at the caret index, not at the end of the string (D-219 had
// only the end), and only while the field has the focus — a caret in every field
// at once would say nothing about where typing goes. The selection is a translucent
// accent between the anchor and the caret, measured on the same face the text is
// drawn with, so the two can never disagree by a pixel.
func (s *Scene) drawField(dst *ebiten.Image, n *Node) {
	th := s.Theme
	fillRect(dst, n.abs, th.Panel)
	edge := th.PanelBorder
	if n == s.Focused() {
		edge = th.Accent
	}
	strokeRect(dst, n.abs, edge)
	x := n.abs.Min.X + 4
	y := s.textTop(n)

	if n == s.Focused() {
		if lo, hi, ok := n.editSel(); ok {
			r := []rune(n.Text)
			x0 := x + s.measure(string(r[:lo]))
			x1 := x + s.measure(string(r[:hi]))
			vector.DrawFilledRect(dst, float32(x0), float32(n.abs.Min.Y)+2,
				float32(x1-x0), float32(n.abs.Dy())-4, withAlpha(th.Accent, 0x55), false)
		}
	}

	s.text(dst, n.Text, x, y, s.labelColor(n))

	if n == s.Focused() {
		n.clampCaret()
		r := []rune(n.Text)
		cx := x + s.measure(string(r[:n.Caret]))
		vector.DrawFilledRect(dst, float32(cx)+0.5, float32(n.abs.Min.Y)+3, 1, float32(n.abs.Dy())-6, th.Accent, false)
	}
	if n.Text == "" && n.Hint != "" && n != s.Focused() {
		s.text(dst, n.Hint, x, y, th.TextDim)
	}
}

// measure is the width of a run of text in logical pixels, zero when the scene has
// no face (a headless scene that only checks behaviour).
func (s *Scene) measure(str string) int {
	if str == "" || s.Face == nil {
		return 0
	}
	w, _ := text.Measure(str, s.Face, s.Line)
	return int(w)
}

// withAlpha re-tints a theme colour with a new alpha, so a selection is the accent
// of whatever skin is loaded instead of one hard-coded blue.
func withAlpha(c color.Color, a uint8) color.Color {
	r, g, b, _ := c.RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: a}
}
