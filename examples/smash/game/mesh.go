package game

// Geometry that the marble cannot buy: the corridor ribbons that follow the
// path, the frame around a pane, and the octahedron a crystal is cut from.
// Every mesh here is built once (per chunk or shared across panes) and then
// only moved: the frame budget belongs to the rasteriser, not to allocation.

import (
	"math"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// floorMesh is the floor ribbon of one chunk, following the corridor's curve.
func floorMesh(z0, z1 float64, segs int) *gfx3d.Mesh {
	m := &gfx3d.Mesh{}
	for j := 0; j <= segs; j++ {
		z := z0 + (z1-z0)*float64(j)/float64(segs)
		cx := pathX(z)
		for _, side := range []float64{-1, 1} {
			x := cx + side*(halfW+0.7)
			m.Positions = append(m.Positions, gfx3d.V3(x, 0, z))
			m.Normals = append(m.Normals, gfx3d.V3(0, -1, 0))
			m.UVs = append(m.UVs, gfx3d.V2(x/1.8, z/1.8))
		}
	}
	m.Indices = stripIndices(segs, 2)
	m.TwoSided = true
	return m
}

// ceilMesh is the ceiling ribbon.
func ceilMesh(z0, z1 float64, segs int) *gfx3d.Mesh {
	m := &gfx3d.Mesh{}
	for j := 0; j <= segs; j++ {
		z := z0 + (z1-z0)*float64(j)/float64(segs)
		cx := pathX(z)
		for _, side := range []float64{-1, 1} {
			x := cx + side*(halfW+0.7)
			m.Positions = append(m.Positions, gfx3d.V3(x, ceilY, z))
			m.Normals = append(m.Normals, gfx3d.V3(0, 1, 0))
			m.UVs = append(m.UVs, gfx3d.V2(x/1.8, z/1.8))
		}
	}
	m.Indices = stripIndices(segs, 2)
	m.TwoSided = true
	return m
}

// wallMesh is one side wall between two heights (y0 lower, y1 upper; both are
// world y with +Y down, so y1 is the smaller number).
func wallMesh(z0, z1 float64, side, y0, y1, inset float64, segs int) *gfx3d.Mesh {
	m := &gfx3d.Mesh{}
	for j := 0; j <= segs; j++ {
		z := z0 + (z1-z0)*float64(j)/float64(segs)
		x := pathX(z) + side*(halfW-inset)
		// two rows: floor edge then ceiling edge.
		m.Positions = append(m.Positions,
			gfx3d.V3(x, y0, z),
			gfx3d.V3(x, y1, z))
		n := gfx3d.V3(-side, 0, 0)
		m.Normals = append(m.Normals, n, n)
		m.UVs = append(m.UVs,
			gfx3d.V2(z/2.2, y0/2.2),
			gfx3d.V2(z/2.2, y1/2.2))
	}
	m.Indices = stripIndices(segs, 2)
	m.TwoSided = true
	return m
}

// stripMesh is a narrow ribbon on the ceiling — the light strip. Its u runs
// across the strip so stripTex's band stays centred, v along the corridor.
func stripMesh(z0, z1 float64, half float64, y float64, segs int) *gfx3d.Mesh {
	m := &gfx3d.Mesh{}
	for j := 0; j <= segs; j++ {
		z := z0 + (z1-z0)*float64(j)/float64(segs)
		cx := pathX(z)
		m.Positions = append(m.Positions,
			gfx3d.V3(cx-half, y, z),
			gfx3d.V3(cx+half, y, z))
		m.Normals = append(m.Normals, gfx3d.V3(0, 1, 0), gfx3d.V3(0, 1, 0))
		m.UVs = append(m.UVs, gfx3d.V2(0, z*0.4), gfx3d.V2(1, z*0.4))
	}
	m.Indices = stripIndices(segs, 2)
	m.TwoSided = true
	return m
}

// stripIndices joins `segs` columns of `cols` vertices into quads.
func stripIndices(segs, cols int) []uint32 {
	idx := make([]uint32, 0, segs*(cols-1)*6)
	for j := 0; j < segs; j++ {
		for c := 0; c < cols-1; c++ {
			a := uint32(j*cols + c)
			b := a + 1
			cc := a + uint32(cols)
			d := cc + 1
			idx = append(idx, a, b, d, a, d, cc)
		}
	}
	return idx
}

// frameMesh is the brass border around a glass sheet: four thin boxes.
func frameMesh(w, h, t, d float64) *gfx3d.Mesh {
	m := gfx3d.Box(w+2*t, t, d).Baked(gfx3d.Translate(0, -h/2-t/2, 0))
	m.Append(gfx3d.Box(w+2*t, t, d).Baked(gfx3d.Translate(0, h/2+t/2, 0)))
	m.Append(gfx3d.Box(t, h, d).Baked(gfx3d.Translate(-w/2-t/2, 0, 0)))
	m.Append(gfx3d.Box(t, h, d).Baked(gfx3d.Translate(w/2+t/2, 0, 0)))
	return m
}

// octaMesh is the crystal: two four-sided pyramids sharing an equator.
// Vertices: top (0,-h/2,0), bottom (0,+h/2,0) and four around the middle.
func octaMesh(w, h float64) *gfx3d.Mesh {
	r := w / 2
	pos := []gfx3d.Vec3{
		gfx3d.V3(0, -h/2, 0), // 0 top
		gfx3d.V3(r, 0, 0),    // 1 +x
		gfx3d.V3(0, 0, r),    // 2 +z
		gfx3d.V3(-r, 0, 0),   // 3 -x
		gfx3d.V3(0, 0, -r),   // 4 -z
		gfx3d.V3(0, h/2, 0),  // 5 bottom
	}
	faces := [][3]int{
		{0, 1, 2}, {0, 2, 3}, {0, 3, 4}, {0, 4, 1},
		{5, 2, 1}, {5, 3, 2}, {5, 4, 3}, {5, 1, 4},
	}
	m := &gfx3d.Mesh{}
	for _, f := range faces {
		a, b, c := pos[f[0]], pos[f[1]], pos[f[2]]
		// Outward normal from the winding; the mesh is double-sided so winding
		// is only a convenience for the lit normal.
		n := b.Sub(a).Cross(c.Sub(a)).Normalize()
		if n.Dot(a.Add(b).Add(c).Scale(1.0/3)) < 0 {
			n = n.Scale(-1)
		}
		base := uint32(len(m.Positions))
		for _, p := range []gfx3d.Vec3{a, b, c} {
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, gfx3d.V2((p.X/w+0.5), (p.Y/h+0.5)))
		}
		m.Indices = append(m.Indices, base, base+1, base+2)
	}
	m.TwoSided = true
	_ = math.Pi
	return m
}

// floorStripMesh is a narrow inlay ribbon on the floor riding beside the
// centreline at a lateral offset (offset < 0: left, > 0: right). Used for the
// brass floor inlay that gives the bottom of the frame a drawn edge.
func floorStripMesh(z0, z1, offset, width float64, segs int) *gfx3d.Mesh {
	m := &gfx3d.Mesh{}
	for j := 0; j <= segs; j++ {
		z := z0 + (z1-z0)*float64(j)/float64(segs)
		cx := pathX(z) + offset
		m.Positions = append(m.Positions,
			gfx3d.V3(cx-width/2, 0.015, z),
			gfx3d.V3(cx+width/2, 0.015, z))
		m.Normals = append(m.Normals, gfx3d.V3(0, -1, 0), gfx3d.V3(0, -1, 0))
		m.UVs = append(m.UVs, gfx3d.V2(0, z*0.4), gfx3d.V2(1, z*0.4))
	}
	m.Indices = stripIndices(segs, 2)
	m.TwoSided = true
	return m
}
