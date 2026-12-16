package headless

import "fmt"

// The UI half of the protocol.
//
// A widget is not a sprite: it has no world position, it has no depth key, and it
// exists to be clicked. So it gets its own node type and its own commands rather
// than being squeezed into the sprite hierarchy — an agent that wants to press
// "Apply" needs the rectangle and the state, not a layer sort.
//
// v0.14 made the UI a tree, because windows and lists need one. The dump followed:
// Parent and Depth say where a node sits, and Rect stays absolute, so a click can
// still go straight back in without walking anything.

// UINode is one widget as the scene last laid it out. Rect is canvas pixels, the
// same space as pick and click.
type UINode struct {
	// Order is the draw index inside the UI tree; the last one is on top.
	Order int `json:"order"`
	// Name is the stable identifier a test or an agent uses.
	Name string `json:"name"`
	// Kind is panel, label, button, toggle, slider, options, window, list, slot,
	// progress, separator or sprite.
	Kind string `json:"kind"`
	// Parent is the name of the container this node sits in; empty at the top.
	Parent string `json:"parent,omitempty"`
	// Depth is the nesting level: 0 for a top-level node.
	Depth int `json:"depth"`
	// Rect is x, y, width, height in canvas pixels, absolute.
	Rect [4]float64 `json:"rect"`
	// Text is the visible label.
	Text string `json:"text,omitempty"`
	// Value is the widget's state: "on"/"off", "80%", the chosen option, "3/12"
	// for a list, the item name for a slot.
	Value string `json:"value,omitempty"`
	// Scroll is how many rows a scrolling list has been turned past, 0 for the
	// top. It is separate from Value because a wheel moves the view without
	// moving the selection, and a check wants to tell those two apart.
	Scroll int `json:"scroll,omitempty"`
	// Focused is where the keyboard is, Hovered is where the pointer is.
	Focused bool `json:"focused,omitempty"`
	Hovered bool `json:"hovered,omitempty"`
	// Enabled is the inverse of a widget's Disabled flag.
	Enabled bool `json:"enabled"`
	// Focusable says whether keyboard navigation can land on it at all.
	Focusable bool `json:"focusable,omitempty"`
}

// Point reports whether a canvas point falls inside the widget.
func (n UINode) Point(x, y float64) bool {
	r := n.Rect
	return x >= r[0] && x <= r[0]+r[2] && y >= r[1] && y <= r[1]+r[3]
}

// Interactive is the optional half of World that makes the UI layer scriptable.
//
// It is separate from World for the same reason Hierarchical is: a world with no
// widgets should not have to answer questions about them. A world that does
// implement it gets ui/click/hover for free.
type Interactive interface {
	// UINodes lists the widgets in draw order, bottom first.
	UINodes() []UINode
	// UIClick presses at a canvas point and reports the widget that took it,
	// empty when the click landed on nothing.
	UIClick(x, y float64) (string, error)
	// UIHover moves the pointer without pressing, for "what would I hit".
	UIHover(x, y float64) error
}

// Dragger is the optional half that carries an item from one point to another.
// A drag is three frames at least — press, move past the threshold, release — so
// it cannot be faked with two clicks.
type Dragger interface {
	UIDrag(x1, y1, x2, y2 float64) (string, error)
}

// Scroller is the optional half that turns a wheel.
type Scroller interface {
	UIScroll(x, y, dy float64) error
}

// Typer is the optional half that types text into whatever has focus. It is the
// only way to test a text field, a chat box or a search bar: a click cannot put
// characters in, and synthesising key codes would need a keyboard layout table
// that the OS owns, not us.
type Typer interface {
	UIType(s string) error
}

func (s *Session) uiType(text string) error {
	t, ok := As[Typer](s.World)
	if !ok {
		return fmt.Errorf("this world has no typing support (it does not implement headless.Typer)")
	}
	if text == "" {
		return fmt.Errorf("type needs a non-empty text")
	}
	if err := t.UIType(text); err != nil {
		return err
	}
	_, err := s.World.Step(1)
	return err
}

// interactive returns the world's UI hook, or an error naming the reason there is
// none. The error is what an agent reads when it asks a sprite world to click.
func (s *Session) interactive() (Interactive, error) {
	ui, ok := As[Interactive](s.World)
	if !ok {
		return nil, fmt.Errorf("this world has no UI layer (it does not implement headless.Interactive)")
	}
	return ui, nil
}

// uiNodes is the list the protocol answers with, sorted by draw order so "the
// last one is on top" holds for widgets exactly as it does for sprites.
func (s *Session) uiNodes() ([]UINode, error) {
	ui, err := s.interactive()
	if err != nil {
		return nil, err
	}
	return ui.UINodes(), nil
}

// DefaultUILimit caps how many widgets one reply carries: a settings screen is
// twenty, an inventory window a hundred, and nobody reads a thousand.
const DefaultUILimit = 64

// uiClick presses at a canvas point, then steps one frame. The step is on
// purpose: a button that opens a panel has to be able to change the frame a
// screenshot then captures.
func (s *Session) uiClick(x, y float64) (string, error) {
	ui, err := s.interactive()
	if err != nil {
		return "", err
	}
	name, err := ui.UIClick(x, y)
	if err != nil {
		return "", err
	}
	if _, err := s.World.Step(1); err != nil {
		return "", err
	}
	return name, nil
}

// uiDrag runs a press-move-release gesture and returns the node that took the
// release. The world owns the frames because only it knows how to feed its own
// scene; this end just checks that it can.
func (s *Session) uiDrag(x1, y1, x2, y2 float64) (string, error) {
	d, ok := As[Dragger](s.World)
	if !ok {
		return "", fmt.Errorf("this world has no drag support (it does not implement headless.Dragger)")
	}
	name, err := d.UIDrag(x1, y1, x2, y2)
	if err != nil {
		return "", err
	}
	if _, err := s.World.Step(1); err != nil {
		return "", err
	}
	return name, nil
}

// uiScroll turns the wheel at a canvas point.
func (s *Session) uiScroll(x, y, dy float64) error {
	sc, ok := As[Scroller](s.World)
	if !ok {
		return fmt.Errorf("this world has no scroll support (it does not implement headless.Scroller)")
	}
	if err := sc.UIScroll(x, y, dy); err != nil {
		return err
	}
	_, err := s.World.Step(1)
	return err
}

// widgetValue reads a widget's state by name, for the reply that follows a click.
func (s *Session) widgetValue(name string) string {
	if name == "" {
		return ""
	}
	nodes, err := s.uiNodes()
	if err != nil {
		return ""
	}
	for _, n := range nodes {
		if n.Name == name {
			return n.Value
		}
	}
	return ""
}

// focusedWidget is the name of the keyboard-focused widget, if any.
func (s *Session) focusedWidget() string {
	nodes, err := s.uiNodes()
	if err != nil {
		return ""
	}
	for _, n := range nodes {
		if n.Focused {
			return n.Name
		}
	}
	return ""
}

// hoveredWidget is the name of the widget under the pointer, if any.
func (s *Session) hoveredWidget() string {
	nodes, err := s.uiNodes()
	if err != nil {
		return ""
	}
	for _, n := range nodes {
		if n.Hovered {
			return n.Name
		}
	}
	return ""
}
