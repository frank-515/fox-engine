package gfx3d

import "math"

// Mesh is a triangle soup with an optional normal and a texture coordinate per
// vertex. Everything the renderer draws ends up here, whether it came from a
// primitive, an OBJ file or a billboard built on the fly.
//
// Positions are in local space: an Object supplies the transform. Indices are
// three per triangle, in the winding whose cross product points out of the
// surface (with +Y down, that is clockwise on screen for a face you are looking
// at).
type Mesh struct {
	Positions []Vec3
	Normals   []Vec3
	UVs       []Vec2
	Indices   []uint32

	// TwoSided marks a sheet with no inside: a quad, a ground plane, a decal.
	// The renderer culls back faces by winding, and a flat card laid on the floor
	// has one side — the side pointing away from the camera — so without this it
	// is simply not drawn, with no error anywhere. Cards are two-sided by
	// construction (Quad and Plane set it); a solid primitive leaves it false.
	TwoSided bool
}

// TriCount returns how many triangles the mesh holds.
func (m *Mesh) TriCount() int { return len(m.Indices) / 3 }

// FaceNormal returns the unit normal of triangle t, computed from its winding.
//
// The renderer shades per face rather than per pixel, so this is the normal it
// lights and culls by: a mesh without Normals is still lit correctly, and a
// low-poly prop reads as faceted on purpose.
func (m *Mesh) FaceNormal(t int) Vec3 {
	if t < 0 || (t+1)*3 > len(m.Indices) {
		return Vec3{}
	}
	a := m.Positions[m.Indices[t*3]]
	b := m.Positions[m.Indices[t*3+1]]
	c := m.Positions[m.Indices[t*3+2]]
	return b.Sub(a).Cross(c.Sub(a)).Normalize()
}

// uvAt returns the texture coordinate of vertex i, or zero when the mesh carries
// none — a mesh built by hand for a solid colour needs no UVs at all.
func (m *Mesh) uvAt(i int) Vec2 {
	if i >= 0 && i < len(m.UVs) {
		return m.UVs[i]
	}
	return Vec2{}
}

// Bounds returns the axis-aligned box around the mesh in local space.
func (m *Mesh) Bounds() (min, max Vec3) {
	if len(m.Positions) == 0 {
		return Vec3{}, Vec3{}
	}
	min, max = m.Positions[0], m.Positions[0]
	for _, p := range m.Positions[1:] {
		min.X = math.Min(min.X, p.X)
		min.Y = math.Min(min.Y, p.Y)
		min.Z = math.Min(min.Z, p.Z)
		max.X = math.Max(max.X, p.X)
		max.Y = math.Max(max.Y, p.Y)
		max.Z = math.Max(max.Z, p.Z)
	}
	return min, max
}

// Clone returns a deep copy, for a mesh that will be baked or edited per object.
func (m *Mesh) Clone() *Mesh {
	out := &Mesh{
		Positions: append([]Vec3(nil), m.Positions...),
		UVs:       append([]Vec2(nil), m.UVs...),
		Indices:   append([]uint32(nil), m.Indices...),
		TwoSided:  m.TwoSided,
	}
	if len(m.Normals) > 0 {
		out.Normals = append([]Vec3(nil), m.Normals...)
	}
	return out
}

// Baked returns a copy with the transform applied to every position and normal.
// Baking is how a composite prop (a statue made of boxes) becomes one mesh.
func (m *Mesh) Baked(mtx Mat4) *Mesh {
	out := m.Clone()
	for i, p := range out.Positions {
		q := mtx.MulPoint(p)
		if q.W != 0 && q.W != 1 {
			q = V4(q.X/q.W, q.Y/q.W, q.Z/q.W, 1)
		}
		out.Positions[i] = V3(q.X, q.Y, q.Z)
	}
	for i, n := range out.Normals {
		out.Normals[i] = mtx.MulDir(n).Normalize()
	}
	return out
}

// Append adds another mesh to this one, offsetting its indices. It is how the
// primitives are composed into a single prop without a node tree.
func (m *Mesh) Append(o *Mesh) *Mesh {
	base := uint32(len(m.Positions))
	m.Positions = append(m.Positions, o.Positions...)
	m.UVs = append(m.UVs, o.UVs...)
	if len(o.Normals) > 0 {
		if len(m.Normals) == 0 {
			// Pad the normal list so the two stay aligned even if the first mesh
			// had none: a missing normal is fine, a shifted one is not.
			for range m.Positions[:base] {
				m.Normals = append(m.Normals, Vec3{})
			}
		}
		m.Normals = append(m.Normals, o.Normals...)
	} else if len(m.Normals) > 0 {
		for range o.Positions {
			m.Normals = append(m.Normals, Vec3{})
		}
	}
	for _, i := range o.Indices {
		m.Indices = append(m.Indices, i+base)
	}
	return m
}
