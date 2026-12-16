package ui

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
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
		s.text(dst, n.Text, n.abs.Min.X, s.textTop(n), s.labelColor(n))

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
				clip = image.Rect(n.abs.Min.X, n.abs.Min.Y+s.Theme.TitleHeight, n.abs.Max.X, n.abs.Max.Y)
			}
			if sub, ok := dst.SubImage(clip).(*ebiten.Image); ok {
				child = sub
			}
		}
		s.drawNode(child, c, false)
	}
}

// drawList paints the visible rows, the selection and the scrollbar.
func (s *Scene) drawList(dst *ebiten.Image, n *Node) {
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
