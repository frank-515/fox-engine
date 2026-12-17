package gfx3d

import "math"

// Mat4 is a 4x4 matrix in row-major order: element (r, c) is m[r*4+c].
//
// Row-major reads like the maths on paper and the multiply loop walks whole
// rows, which is the only thing that matters at this size. There is no Matrix
// interface and no generic: four by four is the whole vocabulary a simple 3D
// layer needs, and a concrete type keeps every call site a plain function.
type Mat4 [16]float64

// Identity returns the identity matrix.
func Identity() Mat4 {
	return Mat4{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

// At returns element (r, c).
func (m Mat4) At(r, c int) float64 { return m[r*4+c] }

// Mul returns a·b: b is applied to a point first, then a.
func Mul(a, b Mat4) Mat4 {
	var o Mat4
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			o[r*4+c] = a[r*4+0]*b[0*4+c] +
				a[r*4+1]*b[1*4+c] +
				a[r*4+2]*b[2*4+c] +
				a[r*4+3]*b[3*4+c]
		}
	}
	return o
}

// MulVec4 applies the matrix to a 4-vector.
func (m Mat4) MulVec4(v Vec4) Vec4 {
	return Vec4{
		X: m[0]*v.X + m[1]*v.Y + m[2]*v.Z + m[3]*v.W,
		Y: m[4]*v.X + m[5]*v.Y + m[6]*v.Z + m[7]*v.W,
		Z: m[8]*v.X + m[9]*v.Y + m[10]*v.Z + m[11]*v.W,
		W: m[12]*v.X + m[13]*v.Y + m[14]*v.Z + m[15]*v.W,
	}
}

// MulPoint applies the matrix to a point (w = 1) and returns the raw 4-vector.
//
// The perspective divide is deliberately left to the caller: clipping has to
// happen on the un-divided coordinates, and a divide inside a helper would make
// that impossible without a second matrix.
func (m Mat4) MulPoint(p Vec3) Vec4 {
	return Vec4{
		X: m[0]*p.X + m[1]*p.Y + m[2]*p.Z + m[3],
		Y: m[4]*p.X + m[5]*p.Y + m[6]*p.Z + m[7],
		Z: m[8]*p.X + m[9]*p.Y + m[10]*p.Z + m[11],
		W: m[12]*p.X + m[13]*p.Y + m[14]*p.Z + m[15],
	}
}

// MulDir applies the linear part only, for directions and normals.
func (m Mat4) MulDir(d Vec3) Vec3 {
	return Vec3{
		X: m[0]*d.X + m[1]*d.Y + m[2]*d.Z,
		Y: m[4]*d.X + m[5]*d.Y + m[6]*d.Z,
		Z: m[8]*d.X + m[9]*d.Y + m[10]*d.Z,
	}
}

// Mirrored reports whether the linear part of the matrix flips handedness, i.e.
// whether the transform contains a reflection (an odd number of negative scale
// axes).
//
// It matters for normals. MulDir is the correct normal transform only while the
// matrix is rotation-and-positive-scale: under a reflection the geometry's
// winding inverts, so a face that was front-facing is now back-facing, and
// pushing its authored normal through the same matrix leaves it pointing into
// the object's inside. The caller negates after MulDir when this is true. A
// brazier modelled upright and then flipped with Scale(1,-1,1) to hang its bowl
// downward is exactly the case: the bowl's cap came out black because its normal
// was being lit from the wrong side.
func (m Mat4) Mirrored() bool {
	det := m[0]*(m[5]*m[10]-m[6]*m[9]) -
		m[1]*(m[4]*m[10]-m[6]*m[8]) +
		m[2]*(m[4]*m[9]-m[5]*m[8])
	return det < 0
}

// Translate returns a translation matrix.
func Translate(x, y, z float64) Mat4 {
	m := Identity()
	m[3], m[7], m[11] = x, y, z
	return m
}

// Scale returns a scale matrix.
func Scale(x, y, z float64) Mat4 {
	m := Identity()
	m[0], m[5], m[10] = x, y, z
	return m
}

// RotX returns a rotation of rad radians about +X.
func RotX(rad float64) Mat4 {
	s, c := math.Sincos(rad)
	m := Identity()
	m[5], m[6] = c, -s
	m[9], m[10] = s, c
	return m
}

// RotY returns a rotation of rad radians about +Y — a yaw, in this engine the
// turn that spins a prop on a pedestal.
func RotY(rad float64) Mat4 {
	s, c := math.Sincos(rad)
	m := Identity()
	m[0], m[2] = c, s
	m[8], m[10] = -s, c
	return m
}

// RotZ returns a rotation of rad radians about +Z.
func RotZ(rad float64) Mat4 {
	s, c := math.Sincos(rad)
	m := Identity()
	m[0], m[1] = c, -s
	m[4], m[5] = s, c
	return m
}

// Perspective returns a right-handed perspective projection looking down -Z in
// view space, with the near plane mapping to z = -1 and the far plane to z = +1.
//
// fovY is the vertical field of view in radians: the canvas is 480x270, so a
// wide vertical field keeps a 3/4 view readable without fisheye at the corners.
func Perspective(fovY, aspect, near, far float64) Mat4 {
	if aspect <= 0 {
		aspect = 1
	}
	if near <= 0 {
		near = 0.1
	}
	if far <= near {
		far = near + 100
	}
	f := 1 / math.Tan(fovY/2)
	return Mat4{
		f / aspect, 0, 0, 0,
		0, f, 0, 0,
		0, 0, (far + near) / (near - far), 2 * far * near / (near - far),
		0, 0, -1, 0,
	}
}

// Ortho returns an orthographic projection: no foreshortening, which is what a
// flat diagram or a UI-style 3D icon wants.
func Ortho(left, right, bottom, top, near, far float64) Mat4 {
	if right == left {
		right = left + 1
	}
	if top == bottom {
		top = bottom + 1
	}
	if far == near {
		far = near + 1
	}
	return Mat4{
		2 / (right - left), 0, 0, -(right + left) / (right - left),
		0, 2 / (top - bottom), 0, -(top + bottom) / (top - bottom),
		0, 0, -2 / (far - near), -(far + near) / (far - near),
		0, 0, 0, 1,
	}
}

// LookAt returns a view matrix for a camera at eye looking at target.
//
// up may be any vector not parallel to the view direction; the zero vector means
// (0, -1, 0), the world's up given that +Y points down.
func LookAt(eye, target, up Vec3) Mat4 {
	f := target.Sub(eye).Normalize()
	if f.IsZero() {
		f = V3(0, 0, 1)
	}
	if up.IsZero() {
		up = V3(0, -1, 0)
	}
	s := f.Cross(up).Normalize()
	if s.IsZero() {
		// Looking straight along up: any perpendicular will do, and picking one
		// deterministically keeps a frame reproducible.
		s = f.Cross(V3(1, 0, 0)).Normalize()
	}
	u := s.Cross(f)
	return Mat4{
		s.X, s.Y, s.Z, -s.Dot(eye),
		u.X, u.Y, u.Z, -u.Dot(eye),
		-f.X, -f.Y, -f.Z, f.Dot(eye),
		0, 0, 0, 1,
	}
}

// TRS builds a model matrix: scale, then rotate about X, Y and Z in that order,
// then translate. The rotation components are literal — rot.X turns about the X
// axis, rot.Y about Y, rot.Z about Z — because anything else is a trap: a caller
// who writes V3(0, math.Pi, 0) means "half turn about Y", and a mapping that
// quietly reads that as a pitch flips the model upside down instead.
//
// A zero scale component means 1, so an Object can leave Scale unset and still
// be visible.
func TRS(pos, rot, scale Vec3) Mat4 {
	sx, sy, sz := scale.X, scale.Y, scale.Z
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	if sz == 0 {
		sz = 1
	}
	m := Mul(Translate(pos.X, pos.Y, pos.Z), RotZ(rot.Z))
	m = Mul(m, RotY(rot.Y))
	m = Mul(m, RotX(rot.X))
	return Mul(m, Scale(sx, sy, sz))
}
