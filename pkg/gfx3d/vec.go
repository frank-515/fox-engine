package gfx3d

import "math"

// Vec2 is a texture coordinate, or a point already projected onto the canvas.
type Vec2 struct{ X, Y float64 }

// Vec3 is a point or a direction in world space.
//
// The axes match the 2D side on purpose: +X right, +Z away from the viewer, and
// +Y down. Keeping one mental model across the engine is worth the odd sign: a
// position (x, 0, z) sits on the ground plane exactly where a 2D sprite with the
// same x and z would, and "up" is -Y everywhere. Orbit and the camera helpers
// hide the sign for the common case, so a game places things on y = 0 and never
// thinks about it again.
type Vec3 struct{ X, Y, Z float64 }

// V3 is shorthand for a Vec3 literal.
func V3(x, y, z float64) Vec3 { return Vec3{x, y, z} }

// V2 is shorthand for a Vec2 literal.
func V2(x, y float64) Vec2 { return Vec2{x, y} }

// Add returns v + o.
func (v Vec3) Add(o Vec3) Vec3 { return Vec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }

// Sub returns v - o.
func (v Vec3) Sub(o Vec3) Vec3 { return Vec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }

// Scale returns v scaled by s.
func (v Vec3) Scale(s float64) Vec3 { return Vec3{v.X * s, v.Y * s, v.Z * s} }

// Mul returns the component-wise product, which is what a scale vector wants.
func (v Vec3) Mul(o Vec3) Vec3 { return Vec3{v.X * o.X, v.Y * o.Y, v.Z * o.Z} }

// Dot returns the dot product.
func (v Vec3) Dot(o Vec3) float64 { return v.X*o.X + v.Y*o.Y + v.Z*o.Z }

// Cross returns the cross product. With y down, cross(right, up) points away
// from the camera, which is the sign every normal in this package is built from.
func (v Vec3) Cross(o Vec3) Vec3 {
	return Vec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}

// LenSq returns the squared length, for comparisons that do not need the root.
func (v Vec3) LenSq() float64 { return v.Dot(v) }

// Len returns the length.
func (v Vec3) Len() float64 { return math.Sqrt(v.Dot(v)) }

// Normalize returns a unit vector, or the zero vector when v is too short to
// have a direction. Returning zero rather than NaN keeps one degenerate triangle
// from poisoning a whole frame.
func (v Vec3) Normalize() Vec3 {
	l := v.Len()
	if l < 1e-12 {
		return Vec3{}
	}
	return v.Scale(1 / l)
}

// Lerp returns the point a fraction t of the way from v to o.
func (v Vec3) Lerp(o Vec3, t float64) Vec3 {
	return Vec3{
		v.X + (o.X-v.X)*t,
		v.Y + (o.Y-v.Y)*t,
		v.Z + (o.Z-v.Z)*t,
	}
}

// IsZero reports whether every component is zero, the test Vector uses to mean
// "unset".
func (v Vec3) IsZero() bool { return v.X == 0 && v.Y == 0 && v.Z == 0 }

// Vec4 is a homogeneous coordinate: what a projection produces before the divide.
type Vec4 struct{ X, Y, Z, W float64 }

// V4 is shorthand for a Vec4 literal.
func V4(x, y, z, w float64) Vec4 { return Vec4{x, y, z, w} }

// Vec2Lerp returns the point a fraction t of the way from a to b.
func Vec2Lerp(a, b Vec2, t float64) Vec2 {
	return Vec2{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t}
}
