// Package debugdraw draws developer geometry on top of the scene: bounding
// boxes, rays, grid lines. Shapes are queued in world space during gameplay and
// stroked once, after the sprites, so a wireframe can never be hidden behind a
// sprite it is supposed to explain.
//
// It is switched off with F2 and stamps a single 1px stroke, which keeps the
// cost at roughly one path per shape.
package debugdraw

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/engine"
)

// Priority keeps wireframes above sprites (500) and below the overlay (1000).
const Priority = 900

type shapeKind uint8

const (
	kindRect shapeKind = iota
	kindLine
)

type shape struct {
	kind shapeKind
	r    core.Rect
	a, b core.Vec2
	clr  color.Color
}

// Drawer is the wireframe module.
type Drawer struct {
	cam     core.Transform
	Enabled bool
	shapes  []shape
}

// New creates a wireframe drawer that projects through cam. cam may be nil, in
// which case shapes are drawn in canvas coordinates.
func New(cam core.Transform) *Drawer {
	return &Drawer{cam: cam, Enabled: true}
}

// Name implements engine.Module.
func (d *Drawer) Name() string { return "debug.wire" }

// Priority implements engine.Module.
func (d *Drawer) Priority() int { return Priority }

// Update toggles the wireframes with F2.
func (d *Drawer) Update(_ *engine.Ctx) {
	if inpututil.IsKeyJustPressed(ebiten.KeyF2) {
		d.Enabled = !d.Enabled
	}
}

// Rect queues a rectangle outline.
func (d *Drawer) Rect(r core.Rect, clr color.Color) {
	d.shapes = append(d.shapes, shape{kind: kindRect, r: r, clr: clr})
}

// Line queues a line segment between two world points.
func (d *Drawer) Line(a, b core.Vec2, clr color.Color) {
	d.shapes = append(d.shapes, shape{kind: kindLine, a: a, b: b, clr: clr})
}

// Cross queues a small plus sign, handy for pivots and targets.
func (d *Drawer) Cross(p core.Vec2, size float64, clr color.Color) {
	d.Line(core.V(p.X-size, p.Y), core.V(p.X+size, p.Y), clr)
	d.Line(core.V(p.X, p.Y-size), core.V(p.X, p.Y+size), clr)
}

// Draw strokes everything queued and empties the list.
func (d *Drawer) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	n := len(d.shapes)
	if n == 0 {
		return
	}
	if !d.Enabled || dst == nil {
		d.shapes = d.shapes[:0]
		return
	}

	var camM ebiten.GeoM
	if d.cam != nil {
		camM = d.cam.GeoM()
	}
	opts := &vector.StrokeOptions{Width: 1}
	dop := &vector.DrawPathOptions{AntiAlias: false}

	var path vector.Path
	for i := range d.shapes {
		s := &d.shapes[i]
		path.Reset()
		switch s.kind {
		case kindRect:
			corners := [4]core.Vec2{
				{X: s.r.X, Y: s.r.Y},
				{X: s.r.Right(), Y: s.r.Y},
				{X: s.r.Right(), Y: s.r.Bottom()},
				{X: s.r.X, Y: s.r.Bottom()},
			}
			for j, c := range corners {
				x, y := camM.Apply(c.X, c.Y)
				if j == 0 {
					path.MoveTo(float32(x), float32(y))
				} else {
					path.LineTo(float32(x), float32(y))
				}
			}
			path.Close()
		case kindLine:
			x0, y0 := camM.Apply(s.a.X, s.a.Y)
			x1, y1 := camM.Apply(s.b.X, s.b.Y)
			path.MoveTo(float32(x0), float32(y0))
			path.LineTo(float32(x1), float32(y1))
		}
		dop.ColorScale.ScaleWithColor(s.clr)
		vector.StrokePath(dst, &path, opts, dop)
	}
	d.shapes = d.shapes[:0]
}
