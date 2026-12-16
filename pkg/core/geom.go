package core

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// Vec2 is a 2D point or vector in world space.
//
// Units are logical pixels and +Y points down, which matches both Ebiten and
// screen space. The engine keeps exactly one coordinate system (decision
// D-04): an isometric or raycast view is a projection performed inside the
// camera, never a second set of coordinates for gameplay to deal with.
type Vec2 struct {
	X, Y float64
}

// V builds a Vec2. It is shorter than the struct literal at call sites, which
// matters because positions appear everywhere in game code.
func V(x, y float64) Vec2 { return Vec2{X: x, Y: y} }

// Add returns a+b.
func (a Vec2) Add(b Vec2) Vec2 { return Vec2{X: a.X + b.X, Y: a.Y + b.Y} }

// Sub returns a-b.
func (a Vec2) Sub(b Vec2) Vec2 { return Vec2{X: a.X - b.X, Y: a.Y - b.Y} }

// Mul scales both components by s.
func (a Vec2) Mul(s float64) Vec2 { return Vec2{X: a.X * s, Y: a.Y * s} }

// Dot returns the dot product.
func (a Vec2) Dot(b Vec2) float64 { return a.X*b.X + a.Y*b.Y }

// Len returns the euclidean length.
func (a Vec2) Len() float64 { return math.Hypot(a.X, a.Y) }

// Normalized returns a unit vector, or the zero vector for a zero input. It
// never returns NaN, so callers do not need a guard before dividing.
func (a Vec2) Normalized() Vec2 {
	l := a.Len()
	if l == 0 {
		return Vec2{}
	}
	return Vec2{X: a.X / l, Y: a.Y / l}
}

// Lerp interpolates from a to b. t is clamped to [0, 1] so a stuttering frame
// can never push an object past its target.
func (a Vec2) Lerp(b Vec2, t float64) Vec2 {
	t = math.Min(1, math.Max(0, t))
	return Vec2{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
}

// Round snaps to whole pixels, which keeps pixel art from shimmering.
func (a Vec2) Round() Vec2 { return Vec2{X: math.Round(a.X), Y: math.Round(a.Y)} }

// Rect is an axis-aligned rectangle. X, Y is the top-left corner.
type Rect struct {
	X, Y, W, H float64
}

// R builds a Rect.
func R(x, y, w, h float64) Rect { return Rect{X: x, Y: y, W: w, H: h} }

// Right returns the right edge.
func (r Rect) Right() float64 { return r.X + r.W }

// Bottom returns the bottom edge.
func (r Rect) Bottom() float64 { return r.Y + r.H }

// Center returns the middle of the rectangle.
func (r Rect) Center() Vec2 { return Vec2{X: r.X + r.W/2, Y: r.Y + r.H/2} }

// Min returns the top-left corner.
func (r Rect) Min() Vec2 { return Vec2{X: r.X, Y: r.Y} }

// Max returns the bottom-right corner.
func (r Rect) Max() Vec2 { return Vec2{X: r.Right(), Y: r.Bottom()} }

// Empty reports whether the rectangle covers no area. Culling and bounds
// clamping both treat an empty rect as "no constraint", so this is the switch
// they test.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Contains reports whether p is inside the half-open rectangle.
func (r Rect) Contains(p Vec2) bool {
	return p.X >= r.X && p.X < r.Right() && p.Y >= r.Y && p.Y < r.Bottom()
}

// Intersects reports whether two rectangles share any area.
func (r Rect) Intersects(o Rect) bool {
	return r.X < o.Right() && o.X < r.Right() && r.Y < o.Bottom() && o.Y < r.Bottom()
}

// Expand grows the rectangle by d on every side; it shrinks for negative d.
func (r Rect) Expand(d float64) Rect {
	return Rect{X: r.X - d, Y: r.Y - d, W: r.W + 2*d, H: r.H + 2*d}
}

// Translate moves the rectangle.
func (r Rect) Translate(dx, dy float64) Rect {
	return Rect{X: r.X + dx, Y: r.Y + dy, W: r.W, H: r.H}
}

// Union returns the smallest rectangle containing both.
func (r Rect) Union(o Rect) Rect {
	x0 := math.Min(r.X, o.X)
	y0 := math.Min(r.Y, o.Y)
	x1 := math.Max(r.Right(), o.Right())
	y1 := math.Max(r.Bottom(), o.Bottom())
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// Transform maps world space onto the logical canvas.
//
// The camera implements it, but the interface lives here so that renderers and
// debug drawing can consume a camera without importing pkg/camera. That keeps
// the subsystems independent, which the architecture test enforces.
type Transform interface {
	// GeoM returns the world-to-canvas matrix, shake and zoom included.
	GeoM() ebiten.GeoM
	// ViewRect returns the world rectangle that is currently visible.
	ViewRect() Rect
}

// Projector is the optional half of a camera: a projection that is not a plain
// translation of the world.
//
// An isometric or rotated camera shears the whole picture, and a tree sheared by
// 45 degrees looks like a tree falling over. Games solve that by projecting each
// sprite's *position* through the camera while drawing the sprite itself upright.
// A camera that wants that implements Projector and says so; a renderer that
// supports it asks. Neither side needs to know about the other.
type Projector interface {
	// Billboards reports whether sprites should be drawn upright.
	Billboards() bool
	// WorldMatrix maps sprite-local space at world point p onto the canvas:
	// the camera's placement and zoom, without its rotation or shear.
	WorldMatrix(p Vec2) ebiten.GeoM
}
