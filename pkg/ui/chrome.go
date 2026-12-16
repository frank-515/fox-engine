package ui

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Chrome is the frame around the controls: title bars, panel borders, the scrim
// behind a modal, tooltips, the toast and the item a pointer is carrying.
//
// It is an interface for one reason: a game with its own art direction should be
// able to draw a brass-framed window without forking the widget code. The pixel
// default below is what every demo uses; a game with a nine-slice texture
// implements this and passes it to Scene.Chrome.
//
// Controls are deliberately not here. A button knows its state and its callback;
// how the frame around it looks is this file's business. That split is what makes
// "restyle the UI" and "add a widget" independent changes.
type Chrome interface {
	// Window draws a floating window: shadow, body, title bar, close box. front
	// is true for the topmost window, which is the one that reads as active.
	Window(dst *ebiten.Image, s *Scene, n *Node, front bool)
	// Panel draws a plain surface with an optional title.
	Panel(dst *ebiten.Image, s *Scene, n *Node)
	// Scrim dims everything behind a modal subtree.
	Scrim(dst *ebiten.Image, s *Scene)
	// Tooltip draws the hover help for a widget at a canvas point.
	Tooltip(dst *ebiten.Image, s *Scene, text string, at image.Point)
	// Toast draws a short-lived message.
	Toast(dst *ebiten.Image, s *Scene, msg string)
	// Ghost draws the item a pointer is carrying.
	Ghost(dst *ebiten.Image, s *Scene, it Item, at image.Point)
}

// PixelChrome is the default Chrome: flat fills, one-pixel borders, no textures.
// It reads at 480x270 and it costs no assets, which is the right default for an
// engine whose demos must build from a clean checkout.
type PixelChrome struct{}

// DefaultChrome is the shared instance; a Scene with a nil Chrome uses it.
var DefaultChrome Chrome = PixelChrome{}

// Chrome returns the renderer a scene draws its frames with.
func (s *Scene) chrome() Chrome {
	if s.Chrome == nil {
		return DefaultChrome
	}
	return s.Chrome
}

func fillRect(dst *ebiten.Image, r image.Rectangle, c color.Color) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	vector.DrawFilledRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), c, false)
}

func strokeRect(dst *ebiten.Image, r image.Rectangle, c color.Color) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	vector.StrokeRect(dst, float32(r.Min.X)+0.5, float32(r.Min.Y)+0.5,
		float32(r.Dx())-1, float32(r.Dy())-1, 1, c, false)
}

// Window draws a floating window.
func (PixelChrome) Window(dst *ebiten.Image, s *Scene, n *Node, front bool) {
	r := n.abs
	th := s.Theme
	fillRect(dst, r.Add(image.Pt(2, 2)), th.Shadow)
	fillRect(dst, r, th.Panel)

	bar := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+th.TitleHeight)
	barColour := th.WindowBarIdle
	if front {
		barColour = th.WindowBar
	}
	fillRect(dst, bar, barColour)
	strokeRect(dst, r, th.PanelBorder)

	if n.Text != "" {
		s.text(dst, n.Text, r.Min.X+5, r.Min.Y+(th.TitleHeight-int(s.Line))/2, th.Text)
	}

	// Close box: a 10x10 frame with an X drawn as two lines. A glyph would be one
	// more thing to subset, and at this size it would not read anyway.
	box := s.closeBox(n)
	fillRect(dst, box, th.Panel)
	strokeRect(dst, box, th.PanelBorder)
	if s.hover != nil && s.inCloseBox(n, s.mouse) {
		strokeRect(dst, box, th.Accent)
	}
	vector.StrokeLine(dst, float32(box.Min.X)+2, float32(box.Min.Y)+2,
		float32(box.Max.X)-2, float32(box.Max.Y)-2, 1, th.TextDim, false)
	vector.StrokeLine(dst, float32(box.Max.X)-3, float32(box.Min.Y)+2,
		float32(box.Min.X)+2, float32(box.Max.Y)-2, 1, th.TextDim, false)
}

// Panel draws a plain surface with an optional title in the accent colour.
func (PixelChrome) Panel(dst *ebiten.Image, s *Scene, n *Node) {
	r := n.abs
	fillRect(dst, r, s.Theme.Panel)
	strokeRect(dst, r, s.Theme.PanelBorder)
	if n.Text != "" {
		s.text(dst, n.Text, r.Min.X+6, r.Min.Y+4, s.Theme.Accent)
	}
}

// Scrim dims the canvas behind a modal subtree.
func (PixelChrome) Scrim(dst *ebiten.Image, s *Scene) {
	fillRect(dst, image.Rect(0, 0, s.w, s.h), s.Theme.Scrim)
}

// Tooltip draws the hover help, above the pointer when there is room and below it
// when there is not, clamped inside the canvas either way.
func (PixelChrome) Tooltip(dst *ebiten.Image, s *Scene, str string, at image.Point) {
	w, _ := text.Measure(str, s.Face, s.Line)
	pad := 4
	box := image.Rect(at.X+10, at.Y-int(s.Line)-10, at.X+10+int(w)+2*pad, at.Y-6)
	if box.Max.X > s.w-2 {
		box = box.Add(image.Pt(s.w-2-box.Max.X, 0))
	}
	if box.Min.X < 2 {
		box = box.Add(image.Pt(2-box.Min.X, 0))
	}
	if box.Min.Y < 2 {
		box = box.Add(image.Pt(0, at.Y+18-box.Min.Y))
	}
	fillRect(dst, box, s.Theme.Tooltip)
	strokeRect(dst, box, s.Theme.Accent)
	s.text(dst, str, box.Min.X+pad, box.Min.Y+(box.Dy()-int(s.Line))/2, s.Theme.Text)
}

// Toast draws a short-lived message centred near the bottom.
func (PixelChrome) Toast(dst *ebiten.Image, s *Scene, msg string) {
	w, _ := text.Measure(msg, s.Face, s.Line)
	x := (s.w - int(w)) / 2
	y := s.h - int(s.Line) - 8
	pad := 6
	box := image.Rect(x-pad, y-3, x+int(w)+pad, y+int(s.Line)+3)
	fillRect(dst, box, s.Theme.Panel)
	strokeRect(dst, box, s.Theme.Accent)
	s.text(dst, msg, x, y, s.Theme.Text)
}

// Ghost draws the item the pointer carries.
func (PixelChrome) Ghost(dst *ebiten.Image, s *Scene, it Item, at image.Point) {
	size := s.Theme.SlotSize - 6
	r := image.Rect(at.X-size/2, at.Y-size/2, at.X-size/2+size, at.Y-size/2+size)
	fillRect(dst, r, it.Coloured())
	strokeRect(dst, r, s.Theme.Accent)
	if it.Count > 1 {
		s.text(dst, itoa(it.Count), r.Max.X-6, r.Max.Y-int(s.Line)+2, s.Theme.Text)
	}
}

// inTitle reports whether a point is on a window's draggable bar.
func (s *Scene) inTitle(n *Node, pt image.Point) bool {
	return pt.In(n.abs) && pt.Y < n.abs.Min.Y+s.Theme.TitleHeight
}

// inCloseBox reports whether a point is on a window's close box.
func (s *Scene) inCloseBox(n *Node, pt image.Point) bool {
	if n.Kind != Window {
		return false
	}
	return pt.In(s.closeBox(n))
}

// closeBox is the hit-tested and drawn rectangle of a window's close control.
func (s *Scene) closeBox(n *Node) image.Rectangle {
	s.layout()
	h := s.Theme.TitleHeight
	box := image.Rect(n.abs.Max.X-h-2, n.abs.Min.Y+2, n.abs.Max.X-2, n.abs.Min.Y+h-2)
	if box.Dx() < 6 {
		box = image.Rect(n.abs.Max.X-8, n.abs.Min.Y+2, n.abs.Max.X-2, n.abs.Min.Y+8)
	}
	return box
}

// itoa is a small integer formatter: the UI draws counts without pulling in
// strconv's interface machinery for a two-digit number.
func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [8]byte
	i := len(b)
	for v > 0 && i > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg && i > 0 {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
