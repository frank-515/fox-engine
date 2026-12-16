package headless

import "fmt"

// The UI half of the protocol.
//
// A widget is not a sprite: it has no world position, it has no depth key, and it
// exists to be clicked. So it gets its own node type and its own commands rather
// than being squeezed into the sprite hierarchy — an agent that wants to press
// "Apply" needs the rectangle and the state, not a layer sort.

// UINode is one widget as the scene last laid it out. Rect is canvas pixels, the
// same space as pick and clip, so a click can go straight back in.
type UINode struct {
	// Order is the draw index inside the UI scene; the last one is on top.
	Order int `json:"order"`
	// Name is the stable identifier a test or an agent uses.
	Name string `json:"name"`
	// Kind is panel, label, button, toggle, slider or options.
	Kind string `json:"kind"`
	// Rect is x, y, width, height in canvas pixels.
	Rect [4]float64 `json:"rect"`
	// Text is the visible label.
	Text string `json:"text,omitempty"`
	// Value is the widget's state: "on"/"off", "80%", the chosen option.
	Value string `json:"value,omitempty"`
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
// implement it gets pick/click/hover for free.
type Interactive interface {
	// UINodes lists the widgets in draw order, bottom first.
	UINodes() []UINode
	// UIClick presses at a canvas point and reports the widget that took it,
	// empty when the click landed on nothing.
	UIClick(x, y float64) (string, error)
	// UIHover moves the pointer without pressing, for "what would I hit".
	UIHover(x, y float64) error
}

// interactive returns the world's UI hook, or an error naming the reason there
// is none. The error is what an agent reads when it asks a sprite world to click.
func (s *Session) interactive() (Interactive, error) {
	ui, ok := s.World.(Interactive)
	if !ok {
		return nil, fmt.Errorf("this world has no UI layer (it does not implement headless.Interactive)")
	}
	return ui, nil
}

// uiNodes is the list the protocol answers with. It is sorted by draw order, so
// "the last one is on top" holds for widgets exactly as it does for sprites.
func (s *Session) uiNodes() ([]UINode, error) {
	ui, err := s.interactive()
	if err != nil {
		return nil, err
	}
	return ui.UINodes(), nil
}

// DefaultUILimit caps how many widgets one reply carries: a settings screen is
// twenty, a debug panel can be a hundred, and nobody reads a thousand.
const DefaultUILimit = 64

// uiClick presses at a canvas point, then steps one frame. The step is on
// purpose: a button that opens a panel has to be able to change the frame a
// screenshot then captures, and "click, then step" is the smallest sequence that
// makes that true without the caller knowing the game's update order.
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
