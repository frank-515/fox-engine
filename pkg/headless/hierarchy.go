package headless

import (
	"errors"
	"sort"
)

// Node is one sprite as the last frame placed it.
//
// Two rectangles, deliberately: World is where the game thinks the sprite is,
// Screen is where the frame put it (camera, pivot, rotation and pixel snapping
// applied). A tool that wants to click something needs Screen; a tool that wants
// to reason about the level needs World. Having both in one record is what lets
// an agent say "the coin at world (812, 96) is drawn at screen (301, 40+8)" without
// re-implementing the camera.
type Node struct {
	// Order is the draw index: 0 is painted first, the last node is on top.
	Order int `json:"order"`
	// Name is the sprite's label, empty when the game did not name it.
	Name string `json:"name"`
	// Layer is the draw layer, lower draws first.
	Layer int `json:"layer"`
	// SortY is the depth key inside the layer.
	SortY float64 `json:"sortY"`
	// World is the world AABB: x, y, width, height.
	World [4]float64 `json:"world"`
	// Screen is the canvas AABB: x, y, width, height.
	Screen [4]float64 `json:"screen"`
	// Culled is true when the camera could not see it. Culled nodes keep their
	// would-be Screen rect, so "off to the left" is distinguishable from "gone".
	Culled bool `json:"culled"`
}

// Point reports whether a canvas point falls inside the node's screen rect.
func (n Node) Point(x, y float64) bool {
	r := n.Screen
	return x >= r[0] && x <= r[0]+r[2] && y >= r[1] && y <= r[1]+r[3]
}

// Layer rolls up the nodes drawn on one layer.
type Layer struct {
	Layer   int      `json:"layer"`
	Sprites int      `json:"sprites"`
	Drawn   int      `json:"drawn"`
	Culled  int      `json:"culled"`
	Names   []string `json:"names"`
}

// CameraInfo is the camera the frame was drawn through. A tool that has this can
// turn a world point into a pixel and back without guessing.
type CameraInfo struct {
	Pos        [2]float64 `json:"pos"`
	Zoom       float64    `json:"zoom"`
	Rotation   float64    `json:"rotation"`
	Projection string     `json:"projection"`
	View       [4]float64 `json:"view"`
}

// Hierarchy is one frame explained as a stack: the camera, the layers bottom-up,
// and every node in draw order.
type Hierarchy struct {
	Camera  CameraInfo `json:"camera"`
	Layers  []Layer    `json:"layers"`
	Nodes   []Node     `json:"nodes"`
	Sprites int        `json:"sprites"`
	Drawn   int        `json:"drawn"`
	Culled  int        `json:"culled"`
	Frame   int        `json:"frame"`
}

// Hierarchical is the optional half of World that makes a frame explainable:
// without it a tool can see the pixels but not what is in them.
//
// It is separate from World so a world can be headless without being
// introspectable (a menu screen, a benchmark), and separate from the demos so
// the protocol stays data-only.
type Hierarchical interface {
	Hierarchy() (Hierarchy, error)
}

// GroupLayers builds the layer roll-up from nodes that are already in draw order.
//
// Layers are sorted ascending: layer 400 is a background and 600 an overlay, so
// the list reads bottom to top, the same order the renderer draws.
func GroupLayers(nodes []Node) []Layer {
	index := make(map[int]int, 8)
	out := make([]Layer, 0, 8)
	for _, n := range nodes {
		i, ok := index[n.Layer]
		if !ok {
			i = len(out)
			index[n.Layer] = i
			out = append(out, Layer{Layer: n.Layer})
		}
		l := &out[i]
		l.Sprites++
		if n.Culled {
			l.Culled++
		} else {
			l.Drawn++
		}
		if n.Name != "" {
			l.Names = append(l.Names, n.Name)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Layer < out[b].Layer })
	return out
}

// hierarchy asks the world for its frame structure.
func (s *Session) hierarchy() (Hierarchy, error) {
	if s.World == nil {
		return Hierarchy{}, errors.New("hierarchy: no world")
	}
	h, ok := As[Hierarchical](s.World)
	if !ok {
		return Hierarchy{}, errors.New("hierarchy: this world cannot describe its draw order")
	}
	out, err := h.Hierarchy()
	if err != nil {
		return Hierarchy{}, err
	}
	// Worlds ship nodes; the roll-up is derived here so it cannot disagree with
	// the node list it claims to summarise.
	if len(out.Layers) == 0 && len(out.Nodes) > 0 {
		out.Layers = GroupLayers(out.Nodes)
	}
	return out, nil
}

// pick returns the nodes under a canvas point, topmost first.
//
// Topmost first is the order a person means by "what did I click": the last thing
// painted is the thing in front. limit caps the answer (default 8, 0 means the
// default); the reply also carries the full hit count, so truncation is visible.
func (s *Session) pick(x, y float64, limit int) ([]Node, int, error) {
	h, err := s.hierarchy()
	if err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = DefaultPickLimit
	}
	var hits []Node
	for i := len(h.Nodes) - 1; i >= 0; i-- {
		n := h.Nodes[i]
		if n.Culled || !n.Point(x, y) {
			continue
		}
		hits = append(hits, n)
	}
	total := len(hits)
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, total, nil
}

// DefaultPickLimit is how many hits pick returns unless asked otherwise: enough
// to see "sky, hill, tile, fox", not enough to paste a whole level into context.
const DefaultPickLimit = 8
