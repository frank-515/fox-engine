package game

// Hierarchy: the frame as an ordered list of things, for tools.
//
// The rasteriser produces a picture; a tool that wants to click on the fox needs
// to know where the fox landed, and a tool that wants to describe the room needs
// to know what is in it. Without this file an agent could only look at pixels and
// guess — the protocol's `hierarchy` and `pick` commands would answer "this game
// does not describe its frame".
//
// It costs no extra state: the same camera and the same object list the renderer
// uses are read again, and every object's own AABB is projected. The numbers are
// therefore the picture's numbers, not a second opinion.

import (
	"math"
	"sort"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
	"github.com/frank-515/fox-engine/pkg/headless"
)

// layers of the frame, bottom to top. The room is one layer because it is drawn
// by one depth-sorted pass; the actors and the effect quads sit above it.
const (
	layerRoom  = 0
	layerActor = 1
	layerFX    = 2
)

// Hierarchy implements headless.Hierarchical.
func (w *World) Hierarchy() (headless.Hierarchy, error) {
	cam := w.camera()
	aspect := float64(viewW) / float64(viewH)
	vp := cam.ViewProj(aspect)

	type item struct {
		node  headless.Node
		depth float64
	}
	items := make([]item, 0, len(w.hall.Objects))

	for _, o := range w.hall.Objects {
		if o == nil || o.Hidden {
			continue
		}
		if o.Mesh == nil && !o.Billboard {
			continue
		}
		lo, hi := o.AABB()
		screen, behind := projectBox(vp, lo, hi)
		if behind {
			continue
		}
		// World rect: the floor footprint, which is what a tool reasoning about
		// the room wants — screen rect: where it was drawn.
		centre := lo.Add(hi).Scale(0.5)
		depth := centre.Sub(cam.Pos).Len()
		node := headless.Node{
			Name:   o.Name,
			Layer:  hierarchyLayer(o.Name),
			SortY:  centre.Z,
			World:  [4]float64{lo.X, lo.Z, hi.X - lo.X, hi.Z - lo.Z},
			Screen: screen,
			Culled: screen[2] <= 0 || screen[3] <= 0 ||
				screen[0] > viewW || screen[1] > viewH ||
				screen[0]+screen[2] < 0 || screen[1]+screen[3] < 0,
		}
		items = append(items, item{node: node, depth: depth})
	}

	// Painter order: far first. Within the same depth the name decides, so two
	// runs of the same frame cannot disagree about the order of equal-depth props.
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].depth != items[j].depth {
			return items[i].depth > items[j].depth
		}
		if items[i].node.Layer != items[j].node.Layer {
			return items[i].node.Layer < items[j].node.Layer
		}
		return items[i].node.Name < items[j].node.Name
	})

	h := headless.Hierarchy{
		Nodes: make([]headless.Node, 0, len(items)),
		Frame: w.frame,
		Camera: headless.CameraInfo{
			Pos:        [2]float64{cam.Pos.X, cam.Pos.Z},
			Zoom:       1,
			Projection: "perspective",
			View:       [4]float64{0, 0, viewW, viewH},
		},
	}
	for i, it := range items {
		n := it.node
		n.Order = i
		h.Nodes = append(h.Nodes, n)
		if n.Culled {
			h.Culled++
		} else {
			h.Drawn++
		}
	}
	h.Sprites = len(h.Nodes)
	h.Layers = headless.GroupLayers(h.Nodes)
	return h, nil
}

// hierarchyLayer names the band an object belongs to. It reads the same prefix
// convention the room builder uses (see buildRoom), so a new prop lands in the
// right band without a second table to maintain.
func hierarchyLayer(name string) int {
	switch {
	case len(name) >= 3 && name[:3] == "fx.":
		return layerFX
	case len(name) >= 6 && name[:6] == "actor.":
		return layerActor
	default:
		return layerRoom
	}
}

// projectBox turns a world-space AABB into the canvas rectangle it covers.
//
// behind reports "the whole box is behind the camera", which is the one case
// where a projected rectangle would be a mirrored lie: a point behind the eye has
// a negative w, and dividing by it flips the point across the screen.
func projectBox(vp gfx3d.Mat4, lo, hi gfx3d.Vec3) (rect [4]float64, behind bool) {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	front := false
	for i := 0; i < 8; i++ {
		p := gfx3d.Vec3{
			X: lo.X, Y: lo.Y, Z: lo.Z,
		}
		if i&1 != 0 {
			p.X = hi.X
		}
		if i&2 != 0 {
			p.Y = hi.Y
		}
		if i&4 != 0 {
			p.Z = hi.Z
		}
		c := vp.MulPoint(p)
		if c.W <= 1e-9 {
			continue
		}
		front = true
		inv := 1 / c.W
		sx := (c.X*inv*0.5 + 0.5) * float64(viewW)
		sy := (0.5 - c.Y*inv*0.5) * float64(viewH)
		minX, minY = math.Min(minX, sx), math.Min(minY, sy)
		maxX, maxY = math.Max(maxX, sx), math.Max(maxY, sy)
	}
	if !front {
		return [4]float64{}, true
	}
	return [4]float64{minX, minY, maxX - minX, maxY - minY}, false
}
