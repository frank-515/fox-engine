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
	// A floor is a sheet: seen from below it must still be a floor. Culling it
	// would make the one surface every scene has the one surface that can vanish.
	m.TwoSided = true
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
	m.TwoSided = true
	return m
}

// Taper returns a frustum: a rectangle of bw x bd at the bottom narrowing or
// widening into a tw x td rectangle at the top, h tall.
//
// A box can only make a crate. Everything that has to look carved — a statue's
// limb, a tree trunk, a roof, a bone — is a box whose ends differ, and stacking
// boxes to fake that gives the stepped silhouette that reads as "programmer art"
// from across the room. Taper(bw, bd, tw, td, h): bottom width and depth, top
// width and depth, height.
//
// It is centred on the origin exactly like Box, in all three axes. That shared
// anchor is the point: a solid of height h placed at y has its bottom at y+h/2
// and its top at y-h/2 whether it is a box or a taper. Taper used to grow
// upwards from y=0 instead, so a pillar authored the same way as a crate stood
// on the floor while the crate sank, and the fix at the call site was a
// Scale(1,-1,1) that quietly made every later height edit wrong. One anchor,
// one rule. To stand a solid on the floor, put it at y = -h/2.
func Taper(bw, bd, tw, td, h float64) *Mesh {
	m := &Mesh{}
	bx, bz := bw/2, bd/2
	tx, tz := tw/2, td/2
	bottom, top := h/2, -h/2

	// Corner order: bottom 0..3 counter-clockwise from (-x,-z), then the same at
	// the top. Each face is wound so its normal points out of the solid.
	b0 := V3(-bx, bottom, -bz)
	b1 := V3(bx, bottom, -bz)
	b2 := V3(bx, bottom, bz)
	b3 := V3(-bx, bottom, bz)
	t0 := V3(-tx, top, -tz)
	t1 := V3(tx, top, -tz)
	t2 := V3(tx, top, tz)
	t3 := V3(-tx, top, tz)

	uv := [4]Vec2{V2(0, 0), V2(1, 0), V2(1, 1), V2(0, 1)}
	// -Z, the face towards the visitor.
	addQuad(m, [4]Vec3{b0, b1, t1, t0}, uv, false)
	// +Z.
	addQuad(m, [4]Vec3{b2, b3, t3, t2}, uv, false)
	// +X and -X.
	addQuad(m, [4]Vec3{b1, b2, t2, t1}, uv, false)
	addQuad(m, [4]Vec3{b3, b0, t0, t3}, uv, false)
	// The top cap points up, the bottom cap points down.
	addQuad(m, [4]Vec3{t0, t1, t2, t3}, uv, false)
	addQuad(m, [4]Vec3{b3, b2, b1, b0}, uv, false)
	return m
}
