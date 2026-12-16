package box2d

import (
	"image/color"
	"math"

	b2 "github.com/oliverbestmann/box2d-go"

	"github.com/frank-515/fox-engine/pkg/core"
)

// Wire is the drawing sink used by DebugDraw: one stroked line in world space.
// pkg/debugdraw.Drawer satisfies it, which is how the F2 wireframe covers rigid
// bodies without this package importing the debug renderer.
type Wire interface {
	Line(a, b core.Vec2, clr color.Color)
}

// DebugDraw strokes the solver's view of the world: shape outlines, plus
// whatever else Box2D is told to include. It draws once per call, after the
// sprites, so a wireframe is never hidden behind the thing it explains.
//
// A nil Wire or a closed world draws nothing.
func (w *World) DebugDraw(dst Wire, clr color.Color) {
	if dst == nil || !w.open {
		return
	}

	line := func(a, b b2.Vec2) { dst.Line(fromB2(a), fromB2(b), clr) }

	dd := b2.DebugDraw{DrawShapes: true}
	dd.DrawingBounds = b2.AABB{
		LowerBound: b2.Vec2{X: -1e6, Y: -1e6},
		UpperBound: b2.Vec2{X: 1e6, Y: 1e6},
	}
	dd.UseDrawingBounds = false

	// A solid polygon arrives as local vertices plus the body transform.
	dd.DrawSolidPolygon = func(t b2.Transform, vertices []b2.Vec2, _ float32, _ b2.HexColor) {
		ring(vertices, func(a, b b2.Vec2) {
			line(apply(t, a), apply(t, b))
		})
	}
	dd.DrawPolygon = func(vertices []b2.Vec2, _ b2.HexColor) {
		ring(vertices, line)
	}
	dd.DrawCircle = func(center b2.Vec2, radius float32, _ b2.HexColor) {
		circle(func(a, b b2.Vec2) { line(a, b) }, center, radius)
	}
	dd.DrawSolidCircle = func(t b2.Transform, radius float32, _ b2.HexColor) {
		circle(func(a, b b2.Vec2) { line(apply(t, a), apply(t, b)) }, b2.Vec2{}, radius)
	}
	dd.DrawSegment = func(p1, p2 b2.Vec2, _ b2.HexColor) { line(p1, p2) }
	dd.DrawPoint = func(p b2.Vec2, size float32, _ b2.HexColor) {
		h := size / 2
		line(b2.Vec2{X: p.X - h, Y: p.Y}, b2.Vec2{X: p.X + h, Y: p.Y})
		line(b2.Vec2{X: p.X, Y: p.Y - h}, b2.Vec2{X: p.X, Y: p.Y + h})
	}

	w.b2.Draw(dd)
}

// ring strokes a closed loop through the vertices.
func ring(vertices []b2.Vec2, line func(a, b b2.Vec2)) {
	if len(vertices) < 2 {
		return
	}
	for i := range vertices {
		line(vertices[i], vertices[(i+1)%len(vertices)])
	}
}

// circleSegments is the wireframe resolution of a circle: 16 lines is plenty at
// a 480x270 logical canvas.
const circleSegments = 16

func circle(line func(a, b b2.Vec2), center b2.Vec2, radius float32) {
	var prev b2.Vec2
	for i := 0; i <= circleSegments; i++ {
		a := 2 * math.Pi * float64(i) / circleSegments
		p := b2.Vec2{
			X: center.X + radius*float32(math.Cos(a)),
			Y: center.Y + radius*float32(math.Sin(a)),
		}
		if i > 0 {
			line(prev, p)
		}
		prev = p
	}
}

// apply transforms a local point into world space.
func apply(t b2.Transform, v b2.Vec2) b2.Vec2 {
	return b2.Vec2{
		X: t.P.X + t.Q.C*v.X - t.Q.S*v.Y,
		Y: t.P.Y + t.Q.S*v.X + t.Q.C*v.Y,
	}
}
