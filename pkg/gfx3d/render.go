package gfx3d

import (
	"image"
	"image/color"
	"sort"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
)

// Renderer tuning.
//
// splitPixels is in logical pixels: a textured triangle bigger than this is cut
// until its pieces are smaller, because Ebiten interpolates texture coordinates
// affinely across a triangle and one big quad visibly bends a checkerboard under
// perspective. splittable is the texture-coordinate spread below which a face is
// treated as flat and left alone.
const (
	splitPixels   = 36.0
	maxSplit      = 4
	splittable    = 0.02
	maxBatchVerts = 6000
)

// Stats is what the last frame cost: the numbers the HUD prints, the benchmark
// asserts and the headless state reports.
type Stats struct {
	// Objects and Tris are what the world offered.
	Objects, Tris int
	// Culled counts triangles dropped by backface culling.
	Culled int
	// Clipped counts triangles that touched the near plane and were cut.
	Clipped int
	// Subdivided counts the extra triangles the perspective fix produced.
	Subdivided int
	// Drawn counts triangles handed to the GPU, Batches the draw calls they took.
	Drawn, Batches int
}

// screenVert is one projected vertex, ready for ebiten.Vertex.
type screenVert struct {
	x, y       float64
	u, v       float64
	r, g, b, a float64
}

// tri is one triangle after culling, clipping, projection, shading and
// subdivision — everything but the batch it lands in.
type tri struct {
	tex   *ebiten.Image
	depth float64
	v     [3]screenVert
}

// viewVert is a vertex in view space, before projection: what clipping needs.
type viewVert struct {
	p  Vec3
	uv Vec2
}

var (
	whiteOnce sync.Once
	whiteTex  *ebiten.Image
)

// White returns the 1x1 texture an untextured material samples.
//
// Solid colour is then just a white texture multiplied by the vertex colour,
// which is why there is one draw path instead of two.
func White() *ebiten.Image {
	whiteOnce.Do(func() {
		whiteTex = ebiten.NewImage(1, 1)
		whiteTex.Fill(color.White)
	})
	return whiteTex
}

// Draw renders the world into one rectangle of dst.
//
// The rectangle is the viewport: it decides the aspect ratio, it clips the
// result and it is where the projection lands. That single signature is what
// lets the same renderer fill the whole canvas for a scene, a 24x24 square
// inside a UI panel for an icon, or the sliver behind a menu title.
func (w *World) Draw(dst *ebiten.Image, r image.Rectangle, cam Camera) Stats {
	var st Stats
	if dst == nil || r.Empty() {
		return st
	}
	sub, ok := dst.SubImage(r).(*ebiten.Image)
	if !ok {
		return st
	}

	width, height := float64(r.Dx()), float64(r.Dy())
	p := &pass{
		proj:   cam.Proj(width / height),
		ox:     float64(r.Min.X),
		oy:     float64(r.Min.Y),
		width:  width,
		height: height,
		st:     &st,
	}

	view := cam.View()
	eye := cam.Pos
	light := w.lightDir()
	ambient := w.ambient()
	right, up, fwd := cam.Basis()
	near := cam.near()

	tris := w.tris[:0]
	for _, o := range w.Objects {
		if o == nil || o.Hidden || (o.Mesh == nil && !o.Billboard) {
			continue
		}
		st.Objects++
		tex := o.Mat.Texture
		p.textured = tex != nil
		if tex == nil {
			tex = White()
		}
		tint := o.Mat.tintColor()

		if o.Billboard {
			st.Tris += 2
			// A billboard is a quad built in the camera's own basis, so it faces
			// the eye without rotating the mesh: two vectors and a centre.
			wx, wy := o.Scale.X, o.Scale.Y
			if wx == 0 {
				wx = 1
			}
			if wy == 0 {
				wy = 1
			}
			c := o.Pos
			corners := [4]Vec3{
				c.Sub(right.Scale(wx / 2)).Add(up.Scale(wy / 2)),
				c.Add(right.Scale(wx / 2)).Add(up.Scale(wy / 2)),
				c.Add(right.Scale(wx / 2)).Sub(up.Scale(wy / 2)),
				c.Sub(right.Scale(wx / 2)).Sub(up.Scale(wy / 2)),
			}
			// Lighting uses the camera's forward axis, so a card that faces the
			// player is lit like a card and does not go black when the world
			// light comes from behind it.
			shade := 1.0
			if !o.Mat.Unlit {
				shade = ambient + (1-ambient)*absf(fwd.Dot(light))
			}
			col := scaleColor(tint, shade)
			quads := [4]viewVert{}
			uvs := [4]Vec2{V2(0, 0), V2(1, 0), V2(1, 1), V2(0, 1)}
			for i, c := range corners {
				q := view.MulPoint(c)
				quads[i] = viewVert{p: V3(q.X, q.Y, q.Z), uv: uvs[i]}
			}
			p.emit(quads[0], quads[1], quads[2], tex, col, &tris, 0)
			p.emit(quads[0], quads[2], quads[3], tex, col, &tris, 0)
			continue
		}

		model := o.Model()
		mv := Mul(view, model)
		nTris := o.Mesh.TriCount()
		st.Tris += nTris
		for t := 0; t < nTris; t++ {
			i0 := int(o.Mesh.Indices[t*3])
			i1 := int(o.Mesh.Indices[t*3+1])
			i2 := int(o.Mesh.Indices[t*3+2])
			if i0 >= len(o.Mesh.Positions) || i1 >= len(o.Mesh.Positions) || i2 >= len(o.Mesh.Positions) {
				continue
			}
			l0, l1, l2 := o.Mesh.Positions[i0], o.Mesh.Positions[i1], o.Mesh.Positions[i2]

			// World-space normal, for the light and the facing test.
			nWorld := model.MulDir(l1.Sub(l0).Cross(l2.Sub(l0)).Normalize()).Normalize()
			if nWorld.IsZero() {
				continue
			}
			centre := l0.Add(l1).Add(l2).Scale(1.0 / 3.0)
			centreWorld := model.MulPoint(centre)
			toEye := V3(centreWorld.X-eye.X, centreWorld.Y-eye.Y, centreWorld.Z-eye.Z)
			if nWorld.Dot(toEye) >= 0 {
				if !o.Mat.DoubleSided {
					st.Culled++
					continue
				}
				// The back of a two-sided surface is lit as if it faced the eye:
				// otherwise the inside of an open crate goes black.
				nWorld = nWorld.Scale(-1)
			}

			shade := 1.0
			if !o.Mat.Unlit {
				d := nWorld.Dot(light)
				if d < 0 {
					d = 0
				}
				shade = ambient + (1-ambient)*d
			}
			col := scaleColor(tint, shade)

			// View space, where clipping is a plane at z = -near.
			in := [3]viewVert{}
			pts := [3]Vec3{l0, l1, l2}
			uvs := [3]Vec2{o.Mesh.uvAt(i0), o.Mesh.uvAt(i1), o.Mesh.uvAt(i2)}
			for k := 0; k < 3; k++ {
				q := mv.MulPoint(pts[k])
				in[k] = viewVert{p: V3(q.X, q.Y, q.Z), uv: uvs[k]}
			}

			// Clip against the near plane. A triangle straddling it becomes a
			// quad, which the fan below turns back into two triangles.
			kept := clipNear(&in, near)
			if len(kept) < 3 {
				continue
			}
			if len(kept) > 3 {
				st.Clipped++
			}
			for k := 1; k+1 < len(kept); k++ {
				p.emit(kept[0], kept[k], kept[k+1], tex, col, &tris, 0)
			}
		}
	}

	if len(tris) == 0 {
		w.tris = tris[:0]
		return st
	}

	// Painter's algorithm: far triangles first. Stable, so two triangles at the
	// same depth keep the order the world listed them in and a frame stays
	// reproducible.
	sort.SliceStable(tris, func(i, j int) bool { return tris[i].depth > tris[j].depth })

	verts := w.verts[:0]
	idx := w.idx[:0]
	cur := tris[0].tex

	flush := func() {
		if len(idx) == 0 {
			return
		}
		op := &ebiten.DrawTrianglesOptions{Filter: ebiten.FilterNearest}
		if cur != White() {
			op.Address = ebiten.AddressRepeat
		}
		sub.DrawTriangles(verts, idx, cur, op)
		st.Batches++
		verts = verts[:0]
		idx = idx[:0]
	}

	for _, t := range tris {
		if t.tex != cur || len(verts)+3 > maxBatchVerts {
			flush()
			cur = t.tex
		}
		bounds := t.tex.Bounds()
		base := uint16(len(verts))
		for _, v := range t.v {
			verts = append(verts, ebiten.Vertex{
				DstX:   float32(v.x),
				DstY:   float32(v.y),
				SrcX:   float32(bounds.Min.X) + float32(v.u)*float32(bounds.Dx()),
				SrcY:   float32(bounds.Min.Y) + float32(v.v)*float32(bounds.Dy()),
				ColorR: float32(v.r),
				ColorG: float32(v.g),
				ColorB: float32(v.b),
				ColorA: float32(v.a),
			})
		}
		idx = append(idx, base, base+1, base+2)
		st.Drawn++
	}
	flush()

	// Keep the capacity, drop the contents: a steady frame allocates nothing.
	w.tris = tris[:0]
	w.verts = verts[:0]
	w.idx = idx[:0]
	return st
}

// pass carries the viewport of one Draw call, so the recursive helpers do not
// have to thread eight numbers through every call.
type pass struct {
	proj     Mat4
	ox, oy   float64
	width    float64
	height   float64
	textured bool
	st       *Stats
}

// emit projects one triangle and, when its texture would smear, cuts it in two
// and tries again.
//
// The cut happens in view space, so texture coordinates interpolate exactly, but
// the decision is made in screen space, so a triangle far away is left alone
// however large it is in the world. Flat-coloured triangles are never cut: there
// is nothing to distort.
func (p *pass) emit(a, b, c viewVert, tex *ebiten.Image, col color.RGBA, out *[]tri, depth int) {
	pa, oka := p.project(a)
	pb, okb := p.project(b)
	pc, okc := p.project(c)
	if !oka || !okb || !okc {
		return
	}

	if depth < maxSplit && p.textured && uvSpread(a.uv, b.uv, c.uv) > splittable {
		eab := dist2(pa, pb)
		ebc := dist2(pb, pc)
		eca := dist2(pc, pa)
		longest := eab
		if ebc > longest {
			longest = ebc
		}
		if eca > longest {
			longest = eca
		}
		if longest > splitPixels*splitPixels {
			p.st.Subdivided++
			// Cut the longest edge first: halving the longest side converges on
			// evenly sized pieces fastest.
			if longest == eab {
				m := midView(a, b)
				p.emit(a, m, c, tex, col, out, depth+1)
				p.emit(m, b, c, tex, col, out, depth+1)
				return
			}
			if longest == ebc {
				m := midView(b, c)
				p.emit(a, b, m, tex, col, out, depth+1)
				p.emit(a, m, c, tex, col, out, depth+1)
				return
			}
			m := midView(c, a)
			p.emit(a, b, m, tex, col, out, depth+1)
			p.emit(b, c, m, tex, col, out, depth+1)
			return
		}
	}

	*out = append(*out, tri{
		tex:   tex,
		depth: (pa.depth + pb.depth + pc.depth) / 3,
		v:     [3]screenVert{pa.vert(col), pb.vert(col), pc.vert(col)},
	})
}

// projected is one vertex on the canvas plus its depth.
type projected struct {
	x, y  float64
	depth float64
	// u, v carry the texture coordinates through the projection. Dropping them
	// here is not a detail: every textured triangle would sample one texel, which
	// looks like a flat colour until the texel happens to be transparent.
	u, v float64
}

// vert fills in the colour, which is per triangle and already shaded.
func (p projected) vert(col color.RGBA) screenVert {
	return screenVert{
		x: p.x, y: p.y,
		u: p.u, v: p.v,
		r: float64(col.R) / 255,
		g: float64(col.G) / 255,
		b: float64(col.B) / 255,
		a: float64(col.A) / 255,
	}
}

// project maps a view-space point onto the canvas.
func (p *pass) project(v viewVert) (projected, bool) {
	c := p.proj.MulPoint(v.p)
	if c.W <= 1e-9 {
		return projected{}, false
	}
	inv := 1 / c.W
	// NDC has y up, the canvas has y down: the flip is here, once.
	return projected{
		x:     p.ox + (c.X*inv*0.5+0.5)*p.width,
		y:     p.oy + (0.5-c.Y*inv*0.5)*p.height,
		depth: -v.p.Z,
		u:     v.uv.X,
		v:     v.uv.Y,
	}, true
}

// clipNear cuts a triangle against the plane z = -near and returns the polygon
// that survives: three or four vertices, or none.
func clipNear(in *[3]viewVert, near float64) []viewVert {
	out := make([]viewVert, 0, 4)
	for i := 0; i < 3; i++ {
		a := in[i]
		b := in[(i+1)%3]
		ain := -a.p.Z >= near
		bin := -b.p.Z >= near
		if ain {
			out = append(out, a)
		}
		if ain != bin {
			// The edge crosses the plane: interpolate both attributes, which for
			// a straight edge in view space is exact.
			dz := b.p.Z - a.p.Z
			if dz == 0 {
				continue
			}
			t := (-near - a.p.Z) / dz
			out = append(out, viewVert{p: a.p.Lerp(b.p, t), uv: Vec2Lerp(a.uv, b.uv, t)})
		}
	}
	return out
}

// midView returns the halfway vertex of an edge.
func midView(a, b viewVert) viewVert {
	return viewVert{p: a.p.Lerp(b.p, 0.5), uv: Vec2Lerp(a.uv, b.uv, 0.5)}
}

// dist2 is the squared screen distance between two projected points.
func dist2(a, b projected) float64 {
	dx := a.x - b.x
	dy := a.y - b.y
	return dx*dx + dy*dy
}

// uvSpread is how much texture the triangle covers, roughly: the larger of the
// two coordinate ranges. A flat-coloured triangle has zero spread and is never
// subdivided.
func uvSpread(a, b, c Vec2) float64 {
	du := maxf(maxf(a.X, b.X), c.X) - minf(minf(a.X, b.X), c.X)
	dv := maxf(maxf(a.Y, b.Y), c.Y) - minf(minf(a.Y, b.Y), c.Y)
	return maxf(du, dv)
}

// scaleColor multiplies a colour's channels by s, keeping alpha.
func scaleColor(c color.RGBA, s float64) color.RGBA {
	if s < 0 {
		s = 0
	}
	if s > 1 {
		s = 1
	}
	return color.RGBA{
		R: uint8(float64(c.R) * s),
		G: uint8(float64(c.G) * s),
		B: uint8(float64(c.B) * s),
		A: c.A,
	}
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func absf(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
