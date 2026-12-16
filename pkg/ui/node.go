package ui

import (
	"fmt"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// This file is the engine's own UI layer, next to the ebitenui wrapper in ui.go.
//
// The difference is who owns the input. Ebitenui reads the mouse and keyboard
// from Ebiten itself, which is fine for a game but useless for a test host, a
// replay or an agent: there is no way to say "click 120,80" and get a
// deterministic answer. This layer takes an Input value, decides what was hit,
// and returns what happened — so the same click path runs in a window, in a
// headless host and in a unit test.
//
// It is deliberately small: labels, buttons, toggles, sliders, option rows and
// panels. Enough for a settings screen, a pause menu and a shop; a game that
// needs a rich text editor still reaches for ebitenui through ui.New.

// Room reserved inside a slider: the name on the left, the value on the right.
const (
	sliderNameWidth  = 56
	sliderValueWidth = 34
)

// Kind is what a node draws and how it reacts.
type Kind string

// The widget kinds. A panel is a container: it draws a frame and swallows nothing.
const (
	Panel   Kind = "panel"
	Label   Kind = "label"
	Button  Kind = "button"
	Toggle  Kind = "toggle"
	Slider  Kind = "slider"
	Options Kind = "options"
)

// Node is one widget.
//
// Fields are grouped by kind and the zero value of the unused ones is harmless:
// a Button ignores Items, a Slider ignores On. That keeps the struct a plain
// data record, which is what makes it easy to build, diff and read back in a
// hierarchy dump.
type Node struct {
	Kind Kind
	// Name is the stable identifier: what a test, a save file or an agent uses to
	// mean "this control". It must be unique inside a scene.
	Name string
	// Rect is in logical canvas pixels.
	Rect image.Rectangle
	// Text is the label. Sliders and options draw it before their value.
	Text string
	// Hint is a one-line help string, shown while hovered.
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

	// Items and Index are an options row.
	Items []string
	Index int
}

// Focusable reports whether keyboard navigation may land on the node.
func (n *Node) Focusable() bool {
	if n.Hidden || n.Disabled {
		return false
	}
	switch n.Kind {
	case Button, Toggle, Slider, Options:
		return true
	}
	return false
}

// Bounds is the node's rectangle, for callers that do not want the field name.
func (n *Node) Bounds() image.Rectangle { return n.Rect }

// Summary renders the node's state as one short string, the way an agent wants to
// read it: "on", "off", "80%", "中文", or "" for things that carry no state.
func (n *Node) Summary() string {
	switch n.Kind {
	case Toggle:
		if n.On {
			return "on"
		}
		return "off"
	case Slider:
		if n.Format != nil {
			return n.Format(n.Value)
		}
		return fmt.Sprintf("%.0f%%", n.Value*100)
	case Options:
		if n.Index >= 0 && n.Index < len(n.Items) {
			return n.Items[n.Index]
		}
		return ""
	}
	return ""
}

// Nudge adjusts a node the way one arrow-key press does: one row for options,
// one step for a slider. Direction is -1 or +1.
func (n *Node) Nudge(d int) {
	if d == 0 {
		return
	}
	changed := false
	switch n.Kind {
	case Slider:
		step := n.StepSize
		if step <= 0 {
			step = 0.05
		}
		was := n.Value
		n.Value = clamp01(n.Value + float64(d)*step)
		changed = n.Value != was
	case Toggle:
		// Directional, not a flip-flop: right turns it on, left turns it off,
		// and leaning the same way twice is not a new change.
		was := n.On
		n.On = d > 0
		changed = n.On != was
	case Options:
		if len(n.Items) == 0 {
			return
		}
		n.Index = (n.Index + d + len(n.Items)) % len(n.Items)
		changed = true
	default:
		return
	}
	if changed && n.Changed != nil {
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

	// Keyboard edges, one frame each. Named KeyDown and friends because Down above
	// is the mouse button; Go has one namespace per struct.
	KeyUp, KeyDown, KeyLeft, KeyRight, Activate bool
}

// Scene is an ordered list of nodes plus the input state that gives them life.
//
// Order is draw order: later nodes paint over earlier ones and win a pick, the
// same rule the sprite renderer uses. A modal panel appended last therefore
// blocks everything under it, which is what a modal is.
type Scene struct {
	Pal  Palette
	Face text.Face
	// Line is the font's line height; text is centred on rows using it.
	Line float64

	nodes []*Node
	focus int
	hover *Node
	drag  *Node

	w, h int
	// Modal, when set, marks the index of the first node that belongs to a modal
	// group: only nodes from that index up are pickable, so the panel behind a
	// dialog cannot be clicked through.
	modal int
	// Toast is a short message drawn near the bottom for a few frames. The scene
	// owns the counter so a caller does not need a timer of its own.
	Toast     string
	toastLeft int
}

// NewScene builds an empty scene for a logical canvas.
func NewScene(width, height int, p Palette, face text.Face, line float64) *Scene {
	if line <= 0 {
		line = 12
	}
	return &Scene{Pal: p, Face: face, Line: line, w: width, h: height, modal: -1}
}

// Add appends nodes; later nodes are on top.
func (s *Scene) Add(nodes ...*Node) *Scene {
	s.nodes = append(s.nodes, nodes...)
	return s
}

// Nodes is the draw-ordered list.
func (s *Scene) Nodes() []*Node { return s.nodes }

// Size is the logical canvas the scene was built for.
func (s *Scene) Size() (int, int) { return s.w, s.h }

// SetModal starts a modal group at index i (must be the length before the modal
// nodes are added). Pass -1 to clear it, which is what closing a dialog does.
func (s *Scene) SetModal(i int) { s.modal = i }

// Modal reports the current modal group start, -1 when nothing is modal.
func (s *Scene) Modal() int { return s.modal }

// Say shows a toast for frames frames.
func (s *Scene) Say(msg string, frames int) {
	s.Toast, s.toastLeft = msg, frames
}

// Hovered is the node under the pointer.
func (s *Scene) Hovered() *Node { return s.hover }

// Focused is the node keyboard navigation is on.
func (s *Scene) Focused() *Node {
	list := s.focusable()
	if len(list) == 0 {
		return nil
	}
	if s.focus < 0 || s.focus >= len(list) {
		s.focus = 0
	}
	return list[s.focus]
}

func (s *Scene) focusable() []*Node {
	out := make([]*Node, 0, len(s.nodes))
	for i, n := range s.nodes {
		if s.modal >= 0 && i < s.modal {
			continue
		}
		if n.Focusable() {
			out = append(out, n)
		}
	}
	return out
}

// sliderTrack is the pixel span the value maps onto: everything but the name on
// the left and the value readout on the right. Draw and click both use it, so
// the knob lands where the pointer is.
func (n *Node) sliderTrack() (lo, hi float32) {
	lo = float32(n.Rect.Min.X)
	if n.Text != "" {
		lo += sliderNameWidth
	}
	hi = float32(n.Rect.Max.X) - sliderValueWidth
	if hi <= lo {
		hi = float32(n.Rect.Max.X)
	}
	return lo, hi
}

// scrimColour dims everything behind a modal group.
var scrimColour = color.RGBA{R: 0, G: 0, B: 0, A: 150}

// Pick returns the topmost node under a point, honouring the modal group.
//
// Panels are containers and labels are decoration: neither can be clicked, and
// both are big enough to cover the controls a caller actually means. Only the
// four interactive kinds are pickable.
func (s *Scene) Pick(x, y float64) *Node {
	pt := image.Pt(int(x), int(y))
	for i := len(s.nodes) - 1; i >= 0; i-- {
		if s.modal >= 0 && i < s.modal {
			break
		}
		n := s.nodes[i]
		if n.Hidden || n.Kind == Panel || n.Kind == Label {
			continue
		}
		if pt.In(n.Rect) {
			return n
		}
	}
	return nil
}

// Hover moves the pointer and updates the hovered node, without clicking.
func (s *Scene) Hover(x, y float64) *Node {
	s.hover = s.Pick(x, y)
	return s.hover
}

// Click delivers a press at a canvas point and returns the node that took it.
func (s *Scene) Click(x, y float64) *Node {
	n := s.Pick(x, y)
	if n == nil || n.Disabled {
		return nil
	}
	s.focusOn(n)
	s.activate(n, float64(x))
	return n
}

// FocusOn puts the keyboard focus on a node by name.
func (s *Scene) FocusOn(name string) bool {
	for _, n := range s.focusable() {
		if n.Name == name {
			s.focusOn(n)
			return true
		}
	}
	return false
}

func (s *Scene) focusOn(n *Node) {
	for i, f := range s.focusable() {
		if f == n {
			s.focus = i
			return
		}
	}
}

// Activate runs the focused node the way Enter does.
func (s *Scene) Activate() *Node {
	n := s.Focused()
	if n == nil {
		return nil
	}
	s.activate(n, float64(n.Rect.Min.X))
	return n
}

func (s *Scene) activate(n *Node, x float64) {
	switch n.Kind {
	case Button:
		if n.Press != nil {
			n.Press(n)
		}
	case Toggle:
		n.On = !n.On
		if n.Changed != nil {
			n.Changed(n)
		}
	case Slider:
		if lo, hi := n.sliderTrack(); hi > lo {
			was := n.Value
			n.Value = clamp01((x - float64(lo)) / float64(hi-lo))
			// Only a real change is a change: a press that lands where the knob
			// already is must not spam the game with audio-setting writes.
			if n.Value != was && n.Changed != nil {
				n.Changed(n)
			}
		}
	case Options:
		n.Nudge(1)
	}
}

// Update applies one frame of intent: pointer position, press, drag, release and
// the keyboard edges. It returns the node a release completed on, if any.
func (s *Scene) Update(in Input) *Node {
	if s.toastLeft > 0 {
		s.toastLeft--
		if s.toastLeft == 0 {
			s.Toast = ""
		}
	}

	s.hover = s.Pick(float64(in.Mouse.X), float64(in.Mouse.Y))

	if in.Pressed {
		if h := s.hover; h != nil && !h.Disabled && h.Kind == Slider {
			s.drag = h
			s.activate(h, float64(in.Mouse.X))
		}
	}
	if in.Down && s.drag != nil {
		s.activate(s.drag, float64(in.Mouse.X))
	}
	if in.Released {
		if s.drag != nil {
			s.drag = nil
			return nil
		}
		if h := s.hover; h != nil {
			s.focusOn(h)
			s.activate(h, float64(in.Mouse.X))
			return h
		}
	}

	list := s.focusable()
	if len(list) == 0 {
		return nil
	}
	if s.focus >= len(list) {
		s.focus = 0
	}
	if in.KeyDown {
		s.focus = (s.focus + 1) % len(list)
	}
	if in.KeyUp {
		s.focus = (s.focus - 1 + len(list)) % len(list)
	}
	if in.KeyLeft {
		list[s.focus].Nudge(-1)
	}
	if in.KeyRight {
		list[s.focus].Nudge(1)
	}
	if in.Activate {
		return s.Activate()
	}
	return nil
}

// Draw paints the scene in order onto the logical canvas.
func (s *Scene) Draw(dst *ebiten.Image) {
	for i, n := range s.nodes {
		// A modal group gets a scrim behind it. Without one the panel colour is
		// the page colour, so the dialog reads as transparent and the rows
		// underneath compete with the question being asked.
		if s.modal >= 0 && i == s.modal {
			vector.DrawFilledRect(dst, 0, 0, float32(s.w), float32(s.h), scrimColour, false)
		}
		if n.Hidden {
			continue
		}
		s.draw(dst, n)
	}
	if s.Toast != "" {
		s.drawToast(dst)
	}
}

func (s *Scene) draw(dst *ebiten.Image, n *Node) {
	r := n.Rect
	focused := n == s.Focused()
	hovered := n == s.hover

	switch n.Kind {
	case Panel:
		vector.DrawFilledRect(dst, float32(r.Min.X), float32(r.Min.Y),
			float32(r.Dx()), float32(r.Dy()), s.Pal.Panel, false)
		vector.StrokeRect(dst, float32(r.Min.X)+0.5, float32(r.Min.Y)+0.5,
			float32(r.Dx())-1, float32(r.Dy())-1, 1, s.Pal.PanelBorder, false)
		if n.Text != "" {
			s.text(dst, n.Text, r.Min.X+6, r.Min.Y+4, s.Pal.Accent)
		}

	case Label:
		s.text(dst, n.Text, r.Min.X, s.textTop(n), s.labelColor(n))

	case Button:
		bg, border := s.Pal.Panel, s.Pal.PanelBorder
		if n.Disabled {
			bg, border = s.Pal.Panel, s.Pal.TextDim
		} else if focused || hovered {
			bg, border = s.Pal.PanelHover, s.Pal.Accent
		}
		vector.DrawFilledRect(dst, float32(r.Min.X), float32(r.Min.Y),
			float32(r.Dx()), float32(r.Dy()), bg, false)
		vector.StrokeRect(dst, float32(r.Min.X)+0.5, float32(r.Min.Y)+0.5,
			float32(r.Dx())-1, float32(r.Dy())-1, 1, border, false)
		s.textCentered(dst, n.Text, r, s.labelColor(n))

	case Toggle:
		box := image.Rect(r.Min.X, r.Min.Y+(r.Dy()-9)/2, r.Min.X+9, r.Min.Y+(r.Dy()+9)/2)
		fill := s.Pal.Panel
		if n.On {
			fill = s.Pal.Accent
		}
		vector.DrawFilledRect(dst, float32(box.Min.X), float32(box.Min.Y),
			float32(box.Dx()), float32(box.Dy()), fill, false)
		edge := s.Pal.PanelBorder
		if focused || hovered {
			edge = s.Pal.Accent
		}
		vector.StrokeRect(dst, float32(box.Min.X)+0.5, float32(box.Min.Y)+0.5,
			float32(box.Dx())-1, float32(box.Dy())-1, 1, edge, false)
		// A tick, drawn as two lines: a font glyph would be one more thing to
		// subset, and at 9x9 it would not read anyway.
		if n.On {
			cx := float32(box.Min.X) + 4.5
			cy := float32(box.Min.Y) + 4.5
			vector.StrokeLine(dst, cx-2, cy, cx-0.5, cy+2, 1, s.Pal.Panel, false)
			vector.StrokeLine(dst, cx-0.5, cy+2, cx+2.5, cy-2.5, 1, s.Pal.Panel, false)
		}
		s.text(dst, n.Text, box.Max.X+5, s.textTop(n), s.labelColor(n))

	case Slider:
		// The name sits on the left and the value on the right, so the track is
		// what is left over. Clicking maps through the same track as drawing, so
		// a click at the knob's centre does not move the knob.
		trackX, trackEnd := n.sliderTrack()
		if n.Text != "" {
			s.text(dst, n.Text, r.Min.X, s.textTop(n), s.labelColor(n))
		}
		trackY := float32(r.Min.Y) + float32(r.Dy())/2 - 1
		trackW := trackEnd - trackX
		vector.DrawFilledRect(dst, trackX, trackY, trackW, 2, s.Pal.PanelBorder, false)
		vector.DrawFilledRect(dst, trackX, trackY, trackW*float32(n.Value), 2, s.Pal.Accent, false)
		knobX := trackX + trackW*float32(n.Value)
		knob := color.Color(s.Pal.Text)
		if focused || hovered {
			knob = s.Pal.Accent
		}
		vector.DrawFilledRect(dst, knobX-1, trackY-3, 3, 8, knob, false)
		s.text(dst, n.Summary(), r.Max.X-34, s.textTop(n), s.Pal.TextDim)

	case Options:
		s.text(dst, n.Text, r.Min.X, s.textTop(n), s.labelColor(n))
		arrows := "< " + n.Summary() + " >"
		w, _ := text.Measure(arrows, s.Face, s.Line)
		s.text(dst, arrows, r.Max.X-int(w), s.textTop(n), s.labelColor(n))
		if focused || hovered {
			vector.StrokeRect(dst, float32(r.Min.X)-2.5, float32(r.Min.Y)+0.5,
				float32(r.Dx())+4, float32(r.Dy())-1, 1, s.Pal.Accent, false)
		}
	}
}

func (s *Scene) labelColor(n *Node) color.Color {
	switch {
	case n.Disabled:
		return s.Pal.TextDim
	case n == s.hover || n == s.Focused():
		return s.Pal.Accent
	}
	return s.Pal.Text
}

func (s *Scene) textTop(n *Node) int {
	return n.Rect.Min.Y + (n.Rect.Dy()-int(s.Line))/2
}

func (s *Scene) text(dst *ebiten.Image, str string, x, y int, clr color.Color) {
	if str == "" {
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
	s.text(dst, str, x, s.textTop(&Node{Rect: r}), clr)
}

func (s *Scene) drawToast(dst *ebiten.Image) {
	w, _ := text.Measure(s.Toast, s.Face, s.Line)
	x := (s.w - int(w)) / 2
	y := s.h - int(s.Line) - 8
	pad := 6
	vector.DrawFilledRect(dst, float32(x-pad), float32(y-3),
		float32(w)+float32(2*pad), float32(s.Line)+6, s.Pal.Panel, false)
	vector.StrokeRect(dst, float32(x-pad)+0.5, float32(y-3)+0.5,
		float32(w)+float32(2*pad)-1, float32(s.Line)+5, 1, s.Pal.Accent, false)
	s.text(dst, s.Toast, x, y, s.Pal.Text)
}

// HintOf is the hovered node's help text, for a game that draws its own footer.
func (s *Scene) HintOf() string {
	if s.hover == nil {
		return ""
	}
	return s.hover.Hint
}
