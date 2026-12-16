package gfx3d

import "math"

// ShadowMapSize is the edge of the light-space depth map, in texels.
//
// 256 is chosen against the canvas, not against a monitor: a 480x270 scene with
// a few dozen props shows a soft step at 128 and nothing at 512 that a nearest
// filtered, 12-pixel-wide scene can resolve. It costs 64k floats a frame in a
// buffer that is reused, so the number is about quality, not memory.
const ShadowMapSize = 256

// shadowMap is the key light's view of the world: for every texel in light
// space, how far away the nearest opaque surface is. Shading then asks "is
// something nearer to the light than this point", which is the whole of a
// shadow.
type shadowMap struct {
	size  int
	depth []float64 // [0,1] light-space depth, +Inf where nothing was drawn
	view  Mat4
	proj  Mat4
	// radius is the world-space half-size the map covers, used to size the bias:
	// a texel that covers more world needs a bigger allowance for slope.
	radius float64
}

// ShadowsOn turns the key light's shadow map on or off. Off is the default: a
// scene that does not opt in pays nothing, and the two-frame cost of building a
// map is visible in the benchmark.
func (w *World) ShadowsOn(on bool) { w.shadows = on }

// buildShadow renders the depth map for the current world, or returns nil when
// there is nothing that could cast: no opaque object, or no key light.
func (w *World) buildShadow() *shadowMap {
	if !w.shadows {
		return nil
	}
	l := w.lightDir()
	if l.IsZero() {
		return nil
	}
	l = l.Normalize()

	// One box around everything that casts. Fitting the map to the world instead
	// of to a fixed box is what keeps a small scene from spending its whole
	// resolution on empty space.
	min, max, any := V3(0, 0, 0), V3(0, 0, 0), false
	for _, o := range w.Objects {
		if o == nil || o.Hidden || o.Billboard || o.Mesh == nil {
			// A billboard is a card that faces the eye; it has no volume to cast.
			continue
		}
		if o.Mat.Blend != BlendOpaque {
			continue
		}
		lo, hi := o.Mesh.Bounds()
		model := o.Model()
		for i := 0; i < 8; i++ {
			c := V3(lo.X, lo.Y, lo.Z)
			if i&1 != 0 {
				c.X = hi.X
			}
			if i&2 != 0 {
				c.Y = hi.Y
			}
			if i&4 != 0 {
				c.Z = hi.Z
			}
			q := model.MulPoint(c)
			p := V3(q.X, q.Y, q.Z)
			if !any {
				min, max, any = p, p, true
				continue
			}
			min.X, min.Y, min.Z = math.Min(min.X, p.X), math.Min(min.Y, p.Y), math.Min(min.Z, p.Z)
			max.X, max.Y, max.Z = math.Max(max.X, p.X), math.Max(max.Y, p.Y), math.Max(max.Z, p.Z)
		}
	}
	if !any {
		return nil
	}

	centre := min.Add(max).Scale(0.5)
	radius := max.Sub(min).Len() * 0.5
	if radius < 1e-3 {
		radius = 1
	}
	up := V3(0, -1, 0)
	if math.Abs(l.Y) > 0.9 {
		up = V3(0, 0, 1)
	}
	eye := centre.Add(l.Scale(radius * 4))
	view := LookAt(eye, centre, up)
	proj := Ortho(-radius*1.1, radius*1.1, -radius*1.1, radius*1.1, 0.01, radius*10)

	size := ShadowMapSize
	m := &shadowMap{size: size, depth: make([]float64, size*size), view: view, proj: proj, radius: radius}
	for i := range m.depth {
		m.depth[i] = math.Inf(1)
	}
	vp := Mul(proj, view)
	for _, o := range w.Objects {
		if o == nil || o.Hidden || o.Billboard || o.Mesh == nil || o.Mat.Blend != BlendOpaque {
			continue
		}
		model := o.Model()
		mv := Mul(vp, model)
		n := o.Mesh.TriCount()
		for t := 0; t < n; t++ {
			i0, i1, i2 := int(o.Mesh.Indices[t*3]), int(o.Mesh.Indices[t*3+1]), int(o.Mesh.Indices[t*3+2])
			if i0 >= len(o.Mesh.Positions) || i1 >= len(o.Mesh.Positions) || i2 >= len(o.Mesh.Positions) {
				continue
			}
			a := m.vertex(mv, o.Mesh.Positions[i0])
			b := m.vertex(mv, o.Mesh.Positions[i1])
			c := m.vertex(mv, o.Mesh.Positions[i2])
			m.raster(a, b, c)
		}
	}
	return m
}

// sv is one vertex in light space: screen position inside the map plus depth.
type sv struct {
	x, y, z float64
	ok      bool
}

// vertex projects a local position into the shadow map.
func (m *shadowMap) vertex(mv Mat4, p Vec3) sv {
	c := mv.MulPoint(p)
	if c.W <= 1e-9 {
		return sv{}
	}
	return sv{
		x:  (c.X/c.W*0.5 + 0.5) * float64(m.size),
		y:  (0.5 - c.Y/c.W*0.5) * float64(m.size),
		z:  c.Z/c.W*0.5 + 0.5,
		ok: true,
	}
}

// raster fills one triangle of the depth map. No culling: a shadow is cast by
// every surface the light can see, and asking the winding would drop the inside
// of a closed box that still blocks the light.
func (m *shadowMap) raster(a, b, c sv) {
	if !a.ok || !b.ok || !c.ok {
		return
	}
	area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
	if area == 0 || math.IsNaN(area) {
		return
	}
	if area < 0 {
		b, c = c, b
		area = -area
	}
	minX := int(math.Floor(minf(minf(a.x, b.x), c.x)))
	maxX := int(math.Ceil(maxf(maxf(a.x, b.x), c.x)))
	minY := int(math.Floor(minf(minf(a.y, b.y), c.y)))
	maxY := int(math.Ceil(maxf(maxf(a.y, b.y), c.y)))
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > m.size-1 {
		maxX = m.size - 1
	}
	if maxY > m.size-1 {
		maxY = m.size - 1
	}
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			l0 := ((b.x-px)*(c.y-py) - (b.y-py)*(c.x-px)) / area
			if l0 < 0 {
				continue
			}
			l1 := ((c.x-px)*(a.y-py) - (c.y-py)*(a.x-px)) / area
			if l1 < 0 {
				continue
			}
			l2 := 1 - l0 - l1
			if l2 < 0 {
				continue
			}
			z := l0*a.z + l1*b.z + l2*c.z
			i := y*m.size + x
			if z < m.depth[i] {
				m.depth[i] = z
			}
		}
	}
}

// lit returns 1 when the light reaches p and 0 when it does not, averaged over a
// 3x3 neighbourhood so an edge is a step the scene can live with rather than a
// staircase of single texels.
func (m *shadowMap) lit(p, n, l Vec3) float64 {
	if m == nil {
		return 1
	}
	vp := m.view.MulPoint(p)
	c := m.proj.MulPoint(Vec3{vp.X, vp.Y, vp.Z})
	if c.W <= 1e-9 {
		return 1
	}
	// The map is stored in screen space (y down, like a texture), so the point's
	// y is flipped the same way vertex() flipped it. Sampling the un-flipped y
	// reads the mirrored row and turns every self-comparison into a coin toss.
	u := c.X/c.W*0.5 + 0.5
	v := 1 - (c.Y/c.W*0.5 + 0.5)
	z := c.Z/c.W*0.5 + 0.5
	if u < 0 || u > 1 || v < 0 || v > 1 || z <= 0 || z >= 1 {
		// Outside the map the light is simply not blocked as far as we know:
		// guessing "shadow" there would ring the scene with darkness.
		return 1
	}
	// Slope-scaled bias: a surface at a grazing angle to the light covers many
	// texels per unit depth, and a constant bias either leaves stripes or
	// detaches the shadow from the object.
	ndl := math.Abs(n.Dot(l))
	bias := 0.0015 + 0.006*(1-ndl)
	fx := u*float64(m.size) - 0.5
	fy := v*float64(m.size) - 0.5
	ix, iy := int(math.Floor(fx)), int(math.Floor(fy))
	sum, count := 0.0, 0.0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			x := ix + dx
			y := iy + dy
			if x < 0 || y < 0 || x >= m.size || y >= m.size {
				sum++
				count++
				continue
			}
			if z-bias <= m.depth[y*m.size+x] {
				sum++
			}
			count++
		}
	}
	return sum / count
}
