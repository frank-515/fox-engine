package gfx3d

// Primitives are the shapes a game actually places: a box for a crate or a
// statue's limb, a ground plane, a quad for something that faces the camera. A
// low-poly prop is built by appending boxes and baking them into one mesh, which
// is why Append exists and why there is no node tree here.
//
// Every face carries its own four vertices so the normal stays sharp at the
// corner: a shared corner would average the two faces and round a crate that is
// supposed to look cut from wood.

// addQuad appends a quad given its corners in the order top-left, top-right,
// bottom-right, bottom-left and the matching texture coordinates.
//
// The two triangles are (0,1,2) and (0,2,3); flip reverses the winding for a
// face whose normal has to point the other way, which is the whole difference
// between the +Z and the -Z face of a box.
func addQuad(m *Mesh, c [4]Vec3, uv [4]Vec2, flip bool) {
	n := c[1].Sub(c[0]).Cross(c[2].Sub(c[0])).Normalize()
	if flip {
		n = n.Scale(-1)
	}
	base := uint32(len(m.Positions))
	m.Positions = append(m.Positions, c[0], c[1], c[2], c[3])
	m.Normals = append(m.Normals, n, n, n, n)
	m.UVs = append(m.UVs, uv[0], uv[1], uv[2], uv[3])
	if flip {
		m.Indices = append(m.Indices, base, base+2, base+1, base, base+3, base+2)
		return
	}
	m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
}

// Box returns an axis-aligned box of the given size, centred on the origin.
//
// Box(1, 1, 1) is a unit cube: the size is the full extent, not the half, because
// a caller placing a crate thinks "20 cm wide", not "10 cm of half-extent".
func Box(w, h, d float64) *Mesh {
	m := &Mesh{}
	hx, hy, hz := w/2, h/2, d/2
	tl := V2(0, 0)
	tr := V2(1, 0)
	br := V2(1, 1)
	bl := V2(0, 1)
	boxUV := [4]Vec2{tl, tr, br, bl}

	// +Z, the far face.
	addQuad(m, [4]Vec3{
		V3(-hx, -hy, hz), V3(hx, -hy, hz), V3(hx, hy, hz), V3(-hx, hy, hz),
	}, boxUV, false)
	// -Z, the near face: wound the other way so its normal points at the camera.
	addQuad(m, [4]Vec3{
		V3(hx, -hy, -hz), V3(-hx, -hy, -hz), V3(-hx, hy, -hz), V3(hx, hy, -hz),
	}, boxUV, false)
	// +X and -X.
	addQuad(m, [4]Vec3{
		V3(hx, -hy, hz), V3(hx, -hy, -hz), V3(hx, hy, -hz), V3(hx, hy, hz),
	}, boxUV, false)
	addQuad(m, [4]Vec3{
		V3(-hx, -hy, -hz), V3(-hx, -hy, hz), V3(-hx, hy, hz), V3(-hx, hy, -hz),
	}, boxUV, false)
	// -Y is the top, because +Y points down.
	addQuad(m, [4]Vec3{
		V3(-hx, -hy, -hz), V3(hx, -hy, -hz), V3(hx, -hy, hz), V3(-hx, -hy, hz),
	}, boxUV, false)
	// +Y is the bottom.
	addQuad(m, [4]Vec3{
		V3(-hx, hy, hz), V3(hx, hy, hz), V3(hx, hy, -hz), V3(-hx, hy, -hz),
	}, boxUV, false)
	return m
}

// Cube returns a box with equal sides.
func Cube(size float64) *Mesh { return Box(size, size, size) }

// Plane returns a ground quad on the XZ plane at y = 0, facing up (-Y).
//
// segs splits the plane into segs x segs cells and tiles sets how many times the
// texture repeats across it. Both matter for the same reason: a single huge quad
// would be interpolated affinely and bend a checkerboard, and a tiled texture
// needs texture coordinates beyond 1 to repeat at all.
func Plane(w, d, tiles float64, segs int) *Mesh {
	if segs < 1 {
		segs = 1
	}
	if tiles <= 0 {
		tiles = 1
	}
	m := &Mesh{}
	step := uint32(segs + 1)
	for j := 0; j <= segs; j++ {
		for i := 0; i <= segs; i++ {
			x := -w/2 + w*float64(i)/float64(segs)
			z := -d/2 + d*float64(j)/float64(segs)
			m.Positions = append(m.Positions, V3(x, 0, z))
			m.Normals = append(m.Normals, V3(0, -1, 0))
			m.UVs = append(m.UVs, V2(tiles*float64(i)/float64(segs), tiles*float64(j)/float64(segs)))
		}
	}
	for j := 0; j < segs; j++ {
		for i := 0; i < segs; i++ {
			a := uint32(j)*step + uint32(i)
			b := a + 1
			c := a + step + 1
			d := a + step
			// Wound so the cross product points up: (x+, z+) is clockwise seen
			// from above when +Y is down.
			m.Indices = append(m.Indices, a, b, c, a, c, d)
		}
	}
	return m
}

// Quad returns an upright quad of the given size on the XY plane, facing -Z: the
// plane a camera at negative z looks at. It is what a billboard and a portrait
// are made of.
func Quad(w, h float64) *Mesh {
	m := &Mesh{}
	hx, hy := w/2, h/2
	addQuad(m, [4]Vec3{
		V3(-hx, -hy, 0), V3(hx, -hy, 0), V3(hx, hy, 0), V3(-hx, hy, 0),
	}, [4]Vec2{V2(0, 0), V2(1, 0), V2(1, 1), V2(0, 1)}, true)
	return m
}
