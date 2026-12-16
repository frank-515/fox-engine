package demohost

import (
	"image"

	"github.com/frank-515/fox-engine/pkg/ui"
)

// UINode is one widget in a scene, flattened with its absolute rectangle.
//
// Before this file a capture said "ui: open" and nothing else: the frame showed
// a menu, and no tool could say which row was focused or where the panel was. An
// agent asked "click 设置" had to guess a pixel. This is the tree the frame is
// drawn from, in the same coordinates as the canvas, so a click can be aimed and
// a layout bug can be measured instead of eyeballed.
//
// It is deliberately a flat list: a walker that returns depth plus a name is
// enough to rebuild the shape, and a flat list keeps the snapshot small.
//
// Hidden subtrees are not listed, because the walker it uses is the one picking
// uses: a tree an agent can click is the tree worth aiming at. A hidden page that
// is already built is invisible to this dump, so a tool that needs "is a screen
// waiting behind this one" asks the module, not the tree.
type UINode struct {
	Depth  int    `json:"-"`
	Indent int    `json:"indent"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Text   string `json:"text,omitempty"`
	// Rect is x0,y0,x1,y1 on the canvas: absolute, because that is what a pointer
	// and a crop both use.
	Rect      [4]int `json:"rect"`
	Focus     bool   `json:"focus,omitempty"`
	Hover     bool   `json:"hover,omitempty"`
	Modal     bool   `json:"modal,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
	Disabled  bool   `json:"disabled,omitempty"`
	Focusable bool   `json:"focusable,omitempty"`
	Summary   string `json:"summary,omitempty"`
}

// UITree flattens a scene for a snapshot. A nil scene is an empty tree, so a demo
// with no UI does not have to guard the call.
//
// Hidden nodes are included (with Hidden set) rather than skipped: "the row is
// there but invisible" is exactly the state a pause menu spends most of its life
// in, and a dump that dropped it would show an empty screen for a working menu.
func UITree(sc *ui.Scene) []UINode {
	if sc == nil {
		return []UINode{}
	}
	out := make([]UINode, 0, 16)
	sc.WalkDepth(func(n *ui.Node, abs image.Rectangle, depth int) {
		out = append(out, UINode{
			Depth:     depth,
			Indent:    depth,
			Name:      n.Name,
			Kind:      string(n.Kind),
			Text:      n.Text,
			Rect:      [4]int{abs.Min.X, abs.Min.Y, abs.Dx(), abs.Dy()},
			Focus:     n == sc.Focused(),
			Hover:     n == sc.Hovered(),
			Modal:     n == sc.Modal(),
			Disabled:  n.Disabled,
			Focusable: n.Focusable(),
			Summary:   n.Summary(),
		})
	})
	return out
}
