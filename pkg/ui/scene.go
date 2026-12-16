package ui

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	foxtext "github.com/frank-515/fox-engine/pkg/text"
)

// Scene is a tree of nodes plus the input state that gives them life.
//
// Order is draw order: later top-level nodes paint over earlier ones and win a
// pick, the same rule the sprite renderer uses. Inside a node the same holds for
// its children, and a child is picked before its parent — which is exactly what
// "the button on the panel takes the click" means.
//
// The tree is what v0.14 added. A flat list could hold a settings page; it could
// not hold a floating window whose contents clip and move with it, or a scrolled
// list. Node.Rect is relative to the parent, so dragging a window is one
// assignment to one rectangle and its contents follow.
type Scene struct {
	// Theme is the whole skin: colours and measurements. Swapping it restyles
	// every node on the next frame, no rebuild.
	Theme Theme
	// Face draws every string, Line is its line height.
	Face text.Face
	Line float64
	// Text, when set, is the same face with the engine's own text layer on top, and
	// it is what makes wrapping possible: text/v2 shapes a string but does not break
	// lines. A scene without it still draws — labels just clip at the node edge
	// instead of wrapping, and a wrapped list falls back to one line per row. Set it
	// with SetFont.
	Text *foxtext.Font
	// Chrome draws the frames around the controls. Nil means DefaultChrome, the
	// flat pixel skin; a game with its own art passes its own.
	Chrome Chrome

	nodes []*Node
	focus *Node
	hover *Node

	w, h int

	// modal, when set, is the only pickable subtree: a dialog, a menu, a modal
	// window. Nil means the whole scene is live.
	modal *Node

	// Toast is a short message drawn near the bottom for a few frames. The scene
	// owns the counter so a caller does not need a timer of its own.
	Toast     string
	toastLeft int

	// mouse is the last pointer position, kept for tooltips and drag ghosts.
	mouse image.Point

	// drag is an item being carried between slots; win is a window being moved.
	drag    *dragState
	win     *winDrag
	armed   *Node
	closeAt *Node

	// ring says the focus was moved by the keyboard, so the focused control draws
	// a visible ring. A mouse user does not need one — they can see the pointer —
	// and drawing it for them makes every screen look like a form. Any click,
	// press or pad confirm puts it back to false: the ring follows the hand that
	// is actually driving.
	ring bool

	// Clip is the scene's clipboard: what Copy and Cut wrote, what Paste inserts.
	// In-process by design — pkg/ui does not reach the operating system. A host
	// that wants the real clipboard sets GetClip and SetClip, and the scene prefers
	// them, so Cmd+C in a game can land in the player's notes app.
	Clip    string
	GetClip func() string
	SetClip func(string)

	// OnCancel, when set, is consulted by Cancel after the scene has nothing left
	// to close: it is the hook where a host puts "leave this screen" or "quit".
	OnCancel func() bool
}

// dragState is an item in flight: where it came from, what it is.
type dragState struct {
	src  *Node
	item Item
	from image.Point
	live bool
}

// winDrag is a window being moved by its title bar.
type winDrag struct {
	n   *Node
	off image.Point
}

// NewScene builds an empty scene for a logical canvas.
func NewScene(width, height int, th Theme, face text.Face, line float64) *Scene {
	if line <= 0 {
		line = 12
	}
	return &Scene{Theme: th.Normalize(), Face: face, Line: line, w: width, h: height}
}

// titleHeight is a window's title bar, tall enough for the loaded font.
//
// The theme carries a number (14) because a theme is data, but the bar has to hold
// the text the scene actually draws: at a 13px face the line height is 16 and a
// 14-pixel bar clips the title in half. Measuring here means a skin can set a
// minimum and every font still fits — a window whose title is cut is the kind of
// thing a player notices before anything else in the frame.
func (s *Scene) titleHeight() int {
	h := s.Theme.TitleHeight
	if need := int(s.Line) + 6; need > h {
		h = need
	}
	return h
}

// SetFont gives the scene the wrapping text layer and returns it, so a caller can
// chain it onto NewScene. The face and the line height follow the font, which
// keeps the two from drifting apart.
func (s *Scene) SetFont(f *foxtext.Font) *Scene {
	s.Text = f
	if f != nil {
		s.Face = f.Face()
		s.Line = f.LineHeight()
	}
	return s
}

// Add appends top-level nodes; later nodes are on top.
func (s *Scene) Add(nodes ...*Node) *Scene {
	for _, n := range nodes {
		n.Parent = nil
		s.nodes = append(s.nodes, n)
	}
	return s
}

// AddTo appends children to an existing node. The node need not be top-level.
func (s *Scene) AddTo(parent *Node, children ...*Node) {
	parent.Add(children...)
}

// Nodes is the top-level, draw-ordered list.
func (s *Scene) Nodes() []*Node { return s.nodes }

// Size is the logical canvas the scene was built for.
func (s *Scene) Size() (int, int) { return s.w, s.h }

// SetModal makes a subtree the only live part of the scene, or clears it with
// nil. A modal node should be added last: the scrim is drawn under it, and a node
// drawn after it would paint over the dialog.
func (s *Scene) SetModal(n *Node) { s.modal = n }

// Modal reports the modal subtree, nil when nothing is modal.
func (s *Scene) Modal() *Node { return s.modal }

// Say shows a toast for frames frames.
func (s *Scene) Say(msg string, frames int) {
	s.Toast, s.toastLeft = msg, frames
}

// Hovered is the node under the pointer.
func (s *Scene) Hovered() *Node { return s.hover }

// Focused is the node keyboard navigation is on.
func (s *Scene) Focused() *Node {
	if s.focus != nil && s.focus.Focusable() && s.live(s.focus) {
		return s.focus
	}
	list := s.focusable()
	if len(list) == 0 {
		return nil
	}
	s.focus = list[0]
	s.focus.seedCaret()
	return s.focus
}

// Find returns the first node with a name, at any depth. Names are the contract
// with saves, tests and agents, so a plain search is enough — no index to keep in
// sync while a scene is rebuilt.
func (s *Scene) Find(name string) *Node {
	var found *Node
	s.Walk(func(n *Node, _ image.Rectangle) {
		if found == nil && n.Name == name {
			found = n
		}
	})
	return found
}

// Walk visits every visible node in draw order, reporting its absolute
// rectangle. Hidden subtrees are skipped: an agent that asks "what can I click"
// should not be told about a page that is not on screen.
func (s *Scene) Walk(fn func(n *Node, abs image.Rectangle)) {
	s.WalkDepth(func(n *Node, abs image.Rectangle, _ int) { fn(n, abs) })
}

// WalkDepth is Walk with the nesting level, for a dump that wants to show the
// tree shape rather than a flat list.
func (s *Scene) WalkDepth(fn func(n *Node, abs image.Rectangle, depth int)) {
	s.layout()
	var visit func(n *Node, depth int)
	visit = func(n *Node, depth int) {
		if n.Hidden {
			return
		}
		fn(n, n.abs, depth)
		for _, c := range n.Children {
			visit(c, depth+1)
		}
	}
	for _, n := range s.nodes {
		visit(n, 0)
	}
}

// Abs is a node's absolute rectangle as of the last layout pass. It is public
// because a caller drawing its own chrome around a widget needs the same numbers
// the picker uses.
func (s *Scene) Abs(n *Node) image.Rectangle {
	s.layout()
	return n.abs
}

// layout recomputes every absolute rectangle. Called at the top of Update and
// Draw: a window may have moved, a list may have scrolled, a page may have been
// rebuilt between the two.
func (s *Scene) layout() {
	var place func(n *Node, org image.Point)
	place = func(n *Node, org image.Point) {
		n.abs = n.Rect.Add(org)
		for _, c := range n.Children {
			place(c, n.abs.Min)
		}
	}
	for _, n := range s.nodes {
		place(n, image.Point{})
	}
}

// live reports whether a node may receive input: it is visible and, when a modal
// subtree is set, it lives inside it.
func (s *Scene) live(n *Node) bool {
	if n == nil || n.Hidden {
		return false
	}
	if s.modal == nil {
		return true
	}
	for p := n; p != nil; p = p.Parent {
		if p == s.modal {
			return true
		}
	}
	return false
}

// pickable is the set of kinds a click can land on. Panels and labels are
// containers and decoration: both are big enough to cover the controls a caller
// actually means.
func pickable(n *Node) bool { return n.Pickable() }

// Pick returns the topmost live node under a point.
func (s *Scene) Pick(x, y float64) *Node {
	s.layout()
	pt := image.Pt(int(x), int(y))
	for i := len(s.nodes) - 1; i >= 0; i-- {
		if h := s.pickIn(s.nodes[i], pt); h != nil {
			return h
		}
	}
	return nil
}

func (s *Scene) pickIn(n *Node, pt image.Point) *Node {
	if n.Hidden || !s.live(n) {
		return nil
	}
	if !pt.In(n.abs) {
		return nil
	}
	for i := len(n.Children) - 1; i >= 0; i-- {
		if h := s.pickIn(n.Children[i], pt); h != nil {
			return h
		}
	}
	if pickable(n) {
		return n
	}
	return nil
}

// Hover moves the pointer and updates the hovered node, without clicking.
func (s *Scene) Hover(x, y float64) *Node {
	s.layout()
	s.mouse = image.Pt(int(x), int(y))
	s.hover = s.Pick(x, y)
	return s.hover
}

// Click delivers a complete press-and-release at a canvas point in one call and
// returns the node that took it. It is the path an agent and a unit test use; a
// real pointer goes through Update, which spreads the same decision over frames.
func (s *Scene) Click(x, y float64) *Node {
	pt := image.Pt(int(x), int(y))
	s.layout()
	s.mouse = pt
	n := s.Pick(x, y)
	if n == nil || n.Disabled {
		return nil
	}
	if w := windowOf(n); w != nil {
		s.raise(w)
		if s.inCloseBox(w, pt) {
			s.closeWindow(w)
			return w
		}
	}
	s.focusOn(n)
	s.activateAt(n, pt)
	if n.Kind == List {
		s.selectRow(n, pt)
	}
	s.layout()
	return n
}

// FocusOn puts the keyboard focus on a node by name.
func (s *Scene) FocusOn(name string) bool {
	if n := s.Find(name); n != nil && n.Focusable() && s.live(n) {
		s.focus = n
		if n.Kind == Field && !n.caretSeeded {
			n.seedCaret()
		}
		return true
	}
	return false
}

// Cancel is "go back" for a screen that is one layer deep: it dismisses a modal
// dialog, then closes the front window, and hands an empty scene to OnCancel.
//
// The order is the layering order a player can see, top-down, and it is why the
// dialog is dismissed rather than closed through its own Press hook: a dialog that
// said no to Escape would be the one dialog holding the whole game. It returns the
// node it dismissed, or nil when there was nothing to dismiss.
func (s *Scene) Cancel() *Node {
	if s.modal != nil {
		m := s.modal
		s.modal = nil
		m.Hidden = true
		if s.focus != nil && !s.live(s.focus) {
			s.focus = nil
		}
		return m
	}
	for i := len(s.nodes) - 1; i >= 0; i-- {
		w := s.nodes[i]
		if w.Kind == Window && !w.Hidden {
			s.closeWindow(w)
			s.raiseNext()
			return w
		}
	}
	if s.OnCancel != nil {
		s.OnCancel()
	}
	return nil
}

// raiseNext brings the frontmost window that is still open to the front after a
// close, so the next click lands where the player can see it.
func (s *Scene) raiseNext() {
	for i := len(s.nodes) - 1; i >= 0; i-- {
		if s.nodes[i].Kind == Window && !s.nodes[i].Hidden {
			s.raise(s.nodes[i])
			return
		}
	}
}

// FocusRing reports whether the focused control should draw a focus ring: it is
// only true after the keyboard or a pad moved the focus.
func (s *Scene) FocusRing() bool { return s.ring }

// SetFocus raises the ring state by hand. A host that opens a screen on a pad
// ("press A to start") wants the ring visible before the first keypress.
func (s *Scene) SetFocusRing(on bool) { s.ring = on }

// Activate runs the focused node the way Enter does.
func (s *Scene) Activate() *Node {
	n := s.Focused()
	if n == nil {
		return nil
	}
	s.activateAt(n, image.Pt(n.abs.Min.X, n.abs.Min.Y))
	return n
}

// Update applies one frame of intent: pointer position, press, drag, release,
// wheel and the keyboard edges. It returns the node a release completed on.
func (s *Scene) Update(in Input) *Node {
	s.layout()
	s.mouse = in.Mouse
	s.tickToast()
	s.physics()
	s.editFocused(in)

	// Traversal first: Tab outranks the arrows, because Tab is the promise that
	// every focusable control can be reached without a mouse, and a field that
	// swallowed it would break that promise on the one screen that needs it most.
	if in.Tab != 0 {
		s.moveFocus(in.Tab)
		s.ring = true
	}
	if in.Cancel {
		s.Cancel()
	}

	hover := s.Pick(float64(in.Mouse.X), float64(in.Mouse.Y))
	s.hover = hover

	if in.Pressed {
		// A press means a hand on the pointer: the ring goes away so the two
		// focuses (pointer and keyboard) never both claim the eye.
		s.ring = false
		s.armed = nil
		s.closeAt = nil
		s.drag, s.win = nil, nil

		if w := windowOf(hover); w != nil {
			s.raise(w)
			if s.inCloseBox(w, in.Mouse) {
				s.closeAt = w
			} else if s.inTitle(w, in.Mouse) {
				s.win = &winDrag{n: w, off: in.Mouse.Sub(w.abs.Min)}
			}
		}
		if hover != nil && !hover.Disabled {
			s.focusOn(hover)
			// What a press means is the Kind's business: see kind.go.
			if b := behavior(hover.Kind); b.Press != nil {
				b.Press(s, hover, in.Mouse)
			}
			// An item under the pointer starts a drag that may become a
			// drag-and-drop once the pointer moves far enough.
			if !hover.Disabled && hover.Get != nil {
				if it := hover.Get(hover); it != nil {
					s.drag = &dragState{src: hover, item: *it, from: in.Mouse}
				}
			}
		}
	}

	if in.Down {
		if s.win != nil {
			s.win.n.Rect = image.Rect(
				in.Mouse.X-s.win.off.X, in.Mouse.Y-s.win.off.Y,
				in.Mouse.X-s.win.off.X+s.win.n.Rect.Dx(), in.Mouse.Y-s.win.off.Y+s.win.n.Rect.Dy())
			s.layout()
			s.hover = s.Pick(float64(in.Mouse.X), float64(in.Mouse.Y))
		}
		if s.armed != nil && s.armed.Kind == Slider {
			s.activateAt(s.armed, in.Mouse)
		}
		if s.drag != nil {
			d := in.Mouse.Sub(s.drag.from)
			if d.X*d.X+d.Y*d.Y > dragThreshold*dragThreshold {
				s.drag.live = true
			}
		}
		if hover != nil && hover.Kind == List && hover.pressSet {
			dy := hover.pressPt.Y - in.Mouse.Y
			if dy < 0 {
				dy = -dy
			}
			if dy > dragThreshold || hover.moved > 0 {
				hover.moved = float64(dy)
				hover.vel = hover.Scroll
				hover.Scroll = hover.pressRow + float64(hover.pressPt.Y-in.Mouse.Y)*s.dragStep(hover)
			}
		}
	}

	if in.Released {
		hit := s.hover
		switch {
		case s.win != nil:
			s.win = nil
		case s.closeAt != nil:
			if s.inCloseBox(s.closeAt, in.Mouse) {
				w := s.closeAt
				s.closeAt = nil
				s.closeWindow(w)
				return w
			}
			s.closeAt = nil
		case s.drag != nil && s.drag.live:
			s.drop(hit)
			s.drag = nil
			s.armed = nil
			return hit
		case hit != nil && hit.Kind == List && hit.pressSet:
			live := hit.moved > 0
			hit.pressSet, hit.moved = false, 0
			if !live {
				s.selectRow(hit, in.Mouse)
				return hit
			}
		case hit != nil && hit.Kind == Grid:
			hit.pressSet = false
			if idx := s.cellAt(hit, in.Mouse); idx >= 0 {
				changed := idx != hit.Index
				hit.Index = idx
				if hit.PressCell != nil {
					hit.PressCell(idx)
				}
				if changed && hit.Changed != nil {
					hit.Changed(hit)
				}
				return hit
			}
		case hit != nil && s.armed == hit:
			s.activateAt(hit, in.Mouse)
			s.armed = nil
			return hit
		}
		s.armed = nil
		s.drag = nil
	}

	// Wheel scrolls whatever list is under the pointer. Positive is towards the
	// end of the list, which is what a wheel-down reports; the focused list is not
	// a fallback, because a wheel aimed at nothing should do nothing.
	if in.Wheel != 0 {
		if n := s.listUnder(s.hover); n != nil {
			// The wheel is exact: it never overscrolls, because a wheel tick is
			// not a gesture and there is nothing to spring back from.
			n.Scroll = clampF(n.Scroll+in.Wheel*s.wheelStep(n), 0, s.maxScroll(n))
		}
	}

	if in.KeyDown || in.KeyUp || in.KeyLeft || in.KeyRight || in.Activate {
		n := s.Focused()
		if n == nil {
			return nil
		}
		s.ring = true
		switch {
		case in.KeyDown, in.KeyUp:
			// On a list the up/down pair belongs to the rows, not to the focus:
			// once the keyboard is in a list it should walk that list.
			d := 1
			if in.KeyUp {
				d = -1
			}
			if n.Kind == List {
				n.Nudge(d)
				s.scrollTo(n, n.Index)
			} else {
				s.moveFocus(d)
			}
		case in.KeyLeft, in.KeyRight:
			// In a text field the horizontal pair belongs to the caret, which
			// editFocused has already moved. Nudging a field has no meaning, and
			// walking the focus out of it on every left arrow would make editing
			// impossible.
			if n.Kind == Field {
				break
			}
			d := 1
			if in.KeyLeft {
				d = -1
			}
			n.Nudge(d)
		case in.Activate:
			return s.Activate()
		}
	}
	return nil
}

// drop resolves a released drag: the first ancestor of the node under the pointer
// that accepts the item wins.
func (s *Scene) drop(target *Node) bool {
	if s.drag == nil {
		return false
	}
	for n := target; n != nil; n = n.Parent {
		if n.Drop == nil {
			continue
		}
		if n.Drop(n, &s.drag.item, s.drag.src) {
			return true
		}
	}
	return false
}

// listUnder finds the list a node sits in, or the node itself.
func (s *Scene) listUnder(n *Node) *Node {
	for p := n; p != nil; p = p.Parent {
		if p.Kind == List || p.Kind == Grid {
			return p
		}
	}
	return nil
}

// windowOf finds the window a node sits in, or the node itself.
func windowOf(n *Node) *Node {
	for p := n; p != nil; p = p.Parent {
		if p.Kind == Window {
			return p
		}
	}
	return nil
}

// raise moves a window to the front: the last top-level node is drawn last and
// picked first, which is what "focused window" means here.
func (s *Scene) raise(w *Node) {
	for i, n := range s.nodes {
		if n != w {
			continue
		}
		copy(s.nodes[i:], s.nodes[i+1:])
		s.nodes[len(s.nodes)-1] = w
		return
	}
}

// closeWindow hides it and reports the close through Press, so a game can react
// (drop its inventory, unpause) without polling.
func (s *Scene) closeWindow(w *Node) {
	w.Hidden = true
	if w.Press != nil {
		w.Press(w)
	}
}

// focusOn sets the keyboard focus to a node, or to the nearest focusable ancestor
// of a decorative one (clicking a slot's icon focuses the slot).
func (s *Scene) focusOn(n *Node) {
	for p := n; p != nil; p = p.Parent {
		if p.Focusable() && s.live(p) {
			s.focus = p
			if p.Kind == Field && !p.caretSeeded {
				p.seedCaret()
			}
			return
		}
	}
}

// moveFocus walks the keyboard ring by d, wrapping at both ends.
func (s *Scene) moveFocus(d int) {
	list := s.focusable()
	if len(list) == 0 {
		return
	}
	at := -1
	for i, n := range list {
		if n == s.focus {
			at = i
			break
		}
	}
	if at < 0 {
		s.focus = list[0]
		return
	}
	at = (at + d) % len(list)
	if at < 0 {
		at += len(list)
	}
	s.focus = list[at]
}

// focusable lists every keyboard-reachable node, in draw order.
func (s *Scene) focusable() []*Node {
	out := make([]*Node, 0, 16)
	s.Walk(func(n *Node, _ image.Rectangle) {
		if n.Focusable() && s.live(n) {
			out = append(out, n)
		}
	})
	return out
}

// tickToast ages the toast by one frame.
func (s *Scene) tickToast() {
	if s.toastLeft <= 0 {
		return
	}
	s.toastLeft--
	if s.toastLeft == 0 {
		s.Toast = ""
	}
}

// physics advances the inertial scroll of every list and springs back any
// overscroll. It runs once per frame, before input, so a flick keeps moving while
// the pointer is elsewhere.
func (s *Scene) physics() {
	s.Walk(func(n *Node, _ image.Rectangle) {
		if n.Kind != List && n.Kind != Grid {
			return
		}
		if n.pressSet {
			return // being dragged: the pointer owns the position
		}
		if n.vel != 0 {
			n.Scroll += n.vel
			n.vel *= 0.90
			if n.vel > -0.05 && n.vel < 0.05 {
				n.vel = 0
			}
		}
		max := s.maxScroll(n)
		switch {
		case n.Scroll < 0:
			n.Scroll += (0 - n.Scroll) * 0.25
			if n.Scroll > -0.01 {
				n.Scroll = 0
			}
		case n.Scroll > max:
			n.Scroll += (max - n.Scroll) * 0.25
			if n.Scroll < max+0.01 {
				n.Scroll = max
			}
		}
	})
}

// HintOf is the hovered node's help text, for a game that draws its own footer.
func (s *Scene) HintOf() string {
	if s.hover == nil {
		return ""
	}
	return s.hover.Hint
}

// Dragging reports the item in flight, for a game that wants to draw its own
// cursor or play a pickup sound.
func (s *Scene) Dragging() (Item, bool) {
	if s.drag == nil || !s.drag.live {
		return Item{}, false
	}
	return s.drag.item, true
}
