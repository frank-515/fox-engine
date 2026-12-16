package gfx3d

import "math"

// Camera is a perspective camera in a world where +Y points down.
//
// Only three things define it: where the eye is, where it looks and how wide the
// cone is. There is no roll and no separate up control — a hand-held 3D view in
// a game essentially never rolls, and leaving it out removes a whole class of
// "which way is up" bugs.
type Camera struct {
	Pos    Vec3
	Target Vec3
	// Up is the world direction that appears up on screen. Zero means (0, -1, 0),
	// which is the world's up given that +Y points down.
	Up Vec3
	// FOV is the vertical field of view in radians. Zero means DefaultFOV.
	FOV float64
	// Near and Far clip the frustum. Zero means the package defaults.
	Near, Far float64
}

// Defaults for the fields a caller usually leaves alone.
const (
	// DefaultFOV is a 60 degree vertical cone. At 480x270 with a 3D prop in the
	// middle it frames a pedestal and its floor without fisheye.
	DefaultFOV = math.Pi / 3
	// DefaultNear is close enough that a camera can push into a prop without the
	// near plane cutting it in half.
	DefaultNear = 0.1
	// DefaultFar is far enough for a diorama and short enough that the depth
	// range stays useful.
	DefaultFar = 200
)

// fov resolves the field of view with its default.
func (c Camera) fov() float64 {
	if c.FOV > 0 {
		return c.FOV
	}
	return DefaultFOV
}

// near resolves the near plane with its default.
func (c Camera) near() float64 {
	if c.Near > 0 {
		return c.Near
	}
	return DefaultNear
}

// far resolves the far plane with its default.
func (c Camera) far() float64 {
	f := c.Far
	if f <= 0 {
		f = DefaultFar
	}
	if f <= c.near() {
		f = c.near() + 1
	}
	return f
}

// View returns the world-to-view matrix.
func (c Camera) View() Mat4 { return LookAt(c.Pos, c.Target, c.Up) }

// Proj returns the view-to-clip matrix for an aspect ratio.
func (c Camera) Proj(aspect float64) Mat4 {
	return Perspective(c.fov(), aspect, c.near(), c.far())
}

// ViewProj returns the world-to-clip matrix, the one the renderer uses.
func (c Camera) ViewProj(aspect float64) Mat4 { return Mul(c.Proj(aspect), c.View()) }

// Basis returns the camera's right, up and forward unit vectors in world space.
// A billboard is built from right and up, which is what makes it face the eye
// without any per-frame rotation of the mesh.
func (c Camera) Basis() (right, up, forward Vec3) {
	m := c.View()
	right = V3(m[0], m[1], m[2]).Normalize()
	up = V3(m[4], m[5], m[6]).Normalize()
	forward = V3(-m[8], -m[9], -m[10]).Normalize()
	return right, up, forward
}

// Orbit places the camera on a sphere around target: yaw turns around the
// vertical axis, pitch raises the eye above the floor, dist is the radius.
//
// With pitch 0 the eye sits level with the target and looks straight at it; a
// positive pitch looks down. This is the camera a 3D inventory, a character
// viewer or a title screen wants, and it is one call instead of three vectors:
//
//	cam := gfx3d.Orbit(gfx3d.V3(0, 0, 0), 0.6, 0.35, 12)
func Orbit(target Vec3, yaw, pitch, dist float64) Camera {
	cp := math.Cos(pitch)
	off := V3(
		-math.Sin(yaw)*cp*dist,
		-math.Sin(pitch)*dist,
		-math.Cos(yaw)*cp*dist,
	)
	return Camera{Pos: target.Add(off), Target: target}
}
