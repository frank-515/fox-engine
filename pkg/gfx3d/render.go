package gfx3d

import (
	"image"
	"image/color"
	"math"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"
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
	// Drawn counts triangles that reached the rasteriser.
	Drawn int
	// Pixels is how many pixels the frame wrote, Occluded how many were covered
	// by something nearer. Their ratio is the only honest measure of overdraw,
	// and the reason a depth buffer is worth its cost.
	Pixels, Occluded int
	// Batches is how many times the frame buffer was handed to the GPU: one per
	// Draw that produced pixels.
	Batches int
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

	// The projection is laid out against the rectangle the caller asked for; the
	// frame buffer may be a multiple of it, which is what supersampling buys: the
	// same picture, sampled Sample times finer before it is averaged down.
	width, height := float64(r.Dx()), float64(r.Dy())
	ss := w.sampleScale()
	fw, fh := r.Dx()*ss, r.Dy()*ss
	w.frame.resize(fw, fh)
	if w.frame.w != fw || w.frame.h != fh {
		return st
	}
	f := &w.frame
	f.begin()

	proj := cam.Proj(width / height)
	view := cam.View()
	eye := cam.Pos
	right, up, fwd := cam.Basis()
	near := cam.near()
	sh := &shader{
		ambient: w.ambient(),
		hemi:    w.hemisphere(),
		wrap:    w.wrap(),
		dir:     w.lightDir(),
		lights:  w.Lights,
	}
	if sm := w.buildShadow(); sm != nil {
		sh.shadow = sm
	}

	// Two passes: opaque first, then blended surfaces from far to near. A glow has
	// to see the scene it sits on, and two glows have to see each other in the
	// right order. Mixing them in one pass is what makes additive sprites look
	// like they punched a hole in a crate.
	e := drawEnv{
		f: f, proj: proj, view: view,
		width: float64(f.w), height: float64(f.h),
		sh: sh, right: right, up: up, fwd: fwd, eye: eye, near: near,
	}
	w.drawPass(&st, false, e)
	w.drawPass(&st, true, e)

	if st.Pixels == 0 {
		return st
	}
	// Post runs on the pixels we already own, once, after both passes: it is the
	// last thing that sees a complete frame.
	w.Post.apply(f.pix, f.w, f.h)
	if f.img == nil {
		f.img = ebiten.NewImage(f.w, f.h)
	}
	f.img.WritePixels(f.pix)
	op := &ebiten.DrawImageOptions{Filter: w.filter()}
	if ss > 1 {
		inv := 1 / float64(ss)
		op.GeoM.Scale(inv, inv)
	}
	op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
	dst.DrawImage(f.img, op)
	st.Batches++
	return st
}

// viewVert is a vertex in view space, before projection: what clipping needs and
// what the pixel stage inherits.
type viewVert struct {
	p  Vec3
	uv Vec2
	// n is the world-space normal and wp the world-space position: the light is
	// evaluated per pixel, so both have to survive the projection. t is the
	// tangent, which only a normal-mapped material reads.
	n  Vec3
	t  Vec3
	wp Vec3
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
			// The edge crosses the plane: interpolate every attribute, which for
			// a straight edge in view space is exact.
			dz := b.p.Z - a.p.Z
			if dz == 0 {
				continue
			}
			t := (-near - a.p.Z) / dz
			out = append(out, viewVert{
				p:  a.p.Lerp(b.p, t),
				uv: Vec2Lerp(a.uv, b.uv, t),
				n:  a.n.Add(b.n.Sub(a.n).Scale(t)).Normalize(),
				t:  a.t.Add(b.t.Sub(a.t).Scale(t)),
				wp: a.wp.Lerp(b.wp, t),
			})
		}
	}
	return out
}

// drawEnv is the state one Draw call resolves once and every object shares.
type drawEnv struct {
	f              *frame
	proj, view     Mat4
	width, height  float64
	sh             *shader
	right, up, fwd Vec3
	eye            Vec3
	near           float64
}

// drawPass draws either the opaque objects (in list order) or the blended ones
// (sorted far to near, because a transparent surface has to be composited over
// what it covers).
func (w *World) drawPass(st *Stats, blended bool, e drawEnv) {
	w.blendBuf = w.blendBuf[:0]
	for _, o := range w.Objects {
		if o == nil || o.Hidden || (o.Mesh == nil && !o.Billboard) {
			continue
		}
		if (o.Mat.Blend != BlendOpaque) != blended {
			continue
		}
		if blended {
			w.blendBuf = append(w.blendBuf, o)
			continue
		}
		st.Objects++
		e.draw(o, st)
	}
	if !blended {
		return
	}
	sort.SliceStable(w.blendBuf, func(i, j int) bool {
		return e.dist(w.blendBuf[i]) > e.dist(w.blendBuf[j])
	})
	for _, o := range w.blendBuf {
		st.Objects++
		e.draw(o, st)
	}
}

// dist is how far a prop is from the eye, which is the only ordering a blended
// surface needs.
func (e *drawEnv) dist(o *Object) float64 {
	d := o.Pos.Sub(e.eye)
	return d.X*d.X + d.Y*d.Y + d.Z*d.Z
}

// draw rasterises one object.
func (e *drawEnv) draw(o *Object, st *Stats) {
	tex := o.Mat.Texture
	if tex == nil {
		tex = White()
	}
	tint := o.Mat.tintColor()

	if o.Billboard {
		st.Tris += 2
		wx, wy := o.Scale.X, o.Scale.Y
		if wx == 0 {
			wx = 1
		}
		if wy == 0 {
			wy = 1
		}
		c := o.Pos
		corners := [4]Vec3{
			c.Sub(e.right.Scale(wx / 2)).Add(e.up.Scale(wy / 2)),
			c.Add(e.right.Scale(wx / 2)).Add(e.up.Scale(wy / 2)),
			c.Add(e.right.Scale(wx / 2)).Sub(e.up.Scale(wy / 2)),
			c.Sub(e.right.Scale(wx / 2)).Sub(e.up.Scale(wy / 2)),
		}
		// A card faces the eye, so its normal is the eye's own axis reversed:
		// lit like a card, and never black because the world light comes from
		// behind it.
		n := e.fwd.Scale(-1)
		uvs := billboardUVs(o.Mat.FlipX)
		quads := [4]viewVert{}
		for i, c := range corners {
			q := e.view.MulPoint(c)
			quads[i] = viewVert{p: V3(q.X, q.Y, q.Z), uv: uvs[i], n: n, wp: c}
		}
		m := e.surf(o, tex, tint)
		for _, pair := range [][3]int{{0, 1, 2}, {0, 2, 3}} {
			a, b, c := quads[pair[0]], quads[pair[1]], quads[pair[2]]
			pa := project(a, e.proj, e.width, e.height)
			pb := project(b, e.proj, e.width, e.height)
			pc := project(c, e.proj, e.width, e.height)
			wrote, occ := e.f.raster(pa, pb, pc, m, e.sh, triLOD(pa, pb, pc, tex))
			st.Occluded += occ
			st.Drawn++
			st.Pixels += wrote
		}
		return
	}

	model := o.Model()
	mv := Mul(e.view, model)
	// A reflected model (Scale(1,-1,1) to hang a bowl downward, for one) inverts
	// the winding, so every normal has to be negated after the transform or the
	// object is lit from inside out.
	reflected := model.Mirrored()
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

		// World-space normal, for the light and the facing test. Authored
		// normals win when the mesh has them: a glTF character is smooth and
		// must not turn into facets because the loader was cheaper.
		face := model.MulDir(l1.Sub(l0).Cross(l2.Sub(l0)).Normalize()).Normalize()
		if reflected {
			face = face.Scale(-1)
		}
		if face.IsZero() {
			continue
		}
		smooth := len(o.Mesh.Normals) > maxi(i0, maxi(i1, i2))
		nWorld := face
		ns := [3]Vec3{face, face, face}
		if smooth {
			ns[0] = model.MulDir(o.Mesh.Normals[i0]).Normalize()
			ns[1] = model.MulDir(o.Mesh.Normals[i1]).Normalize()
			ns[2] = model.MulDir(o.Mesh.Normals[i2]).Normalize()
			if reflected {
				for k := range ns {
					ns[k] = ns[k].Scale(-1)
				}
			}
			nWorld = ns[0].Add(ns[1]).Add(ns[2]).Normalize()
			if nWorld.IsZero() {
				nWorld = face
			}
		}
		centre := l0.Add(l1).Add(l2).Scale(1.0 / 3.0)
		centreWorld := model.MulPoint(centre)
		toEye := V3(centreWorld.X-e.eye.X, centreWorld.Y-e.eye.Y, centreWorld.Z-e.eye.Z)
		// Culling is decided by the winding, not by the authored normal: a
		// mesh whose normals all point inwards is still a closed surface.
		if face.Dot(toEye) >= 0 {
			if !o.Mat.DoubleSided && !o.Mesh.TwoSided {
				st.Culled++
				continue
			}
			// The back of a two-sided surface is lit as if it faced the eye:
			// otherwise the inside of an open crate goes black.
			nWorld = nWorld.Scale(-1)
			for k := range ns {
				ns[k] = ns[k].Scale(-1)
			}
		}

		// View space, where clipping is a plane at z = -near.
		in := [3]viewVert{}
		pts := [3]Vec3{l0, l1, l2}
		uvs := [3]Vec2{o.Mesh.uvAt(i0), o.Mesh.uvAt(i1), o.Mesh.uvAt(i2)}
		// UVScale is applied before the tangent is taken, so a normal map tilts with
		// the same tiling the colour map has.
		if sx, sy := o.Mat.UVScale.X, o.Mat.UVScale.Y; sx != 0 || sy != 0 {
			if sx == 0 {
				sx = 1
			}
			if sy == 0 {
				sy = 1
			}
			for k := range uvs {
				uvs[k] = V2(uvs[k].X*sx, uvs[k].Y*sy)
			}
		}
		tans := [3]Vec3{}
		if o.Mat.NormalMap != nil {
			tan := model.MulDir(tangentOf(l0, l1, l2, uvs[0], uvs[1], uvs[2])).Normalize()
			for k := 0; k < 3; k++ {
				// Orthogonalise per vertex so a smoothed normal and the face's
				// tangent still form a right angle at every corner.
				tk := tan.Sub(ns[k].Scale(ns[k].Dot(tan)))
				if tk.IsZero() {
					tk = perpendicular(ns[k])
				}
				tans[k] = tk.Normalize()
			}
		}
		for k := 0; k < 3; k++ {
			q := mv.MulPoint(pts[k])
			wp := model.MulPoint(pts[k])
			in[k] = viewVert{p: V3(q.X, q.Y, q.Z), uv: uvs[k], n: ns[k], t: tans[k], wp: V3(wp.X, wp.Y, wp.Z)}
		}

		// Clip against the near plane. A triangle straddling it becomes a
		// quad, which the fan below turns back into two triangles.
		kept := clipNear(&in, e.near)
		if len(kept) < 3 {
			continue
		}
		if len(kept) > 3 {
			st.Clipped++
		}
		m := e.surf(o, tex, tint)
		for k := 1; k+1 < len(kept); k++ {
			a := project(kept[0], e.proj, e.width, e.height)
			b := project(kept[k], e.proj, e.width, e.height)
			c := project(kept[k+1], e.proj, e.width, e.height)
			wrote, occ := e.f.raster(a, b, c, m, e.sh, triLOD(a, b, c, tex))
			st.Occluded += occ
			st.Drawn++
			st.Pixels += wrote
		}
	}
}

// surf resolves an object's material for the pixel stage.
func (e *drawEnv) surf(o *Object, tex *Texture, tint color.RGBA) surf {
	return surf{
		tex:    tex,
		tint:   tint,
		normal: o.Mat.NormalMap,
		nscale: o.Mat.NormalStrength,
		unlit:  o.Mat.Unlit,
		smooth: o.Mat.Smooth,
		blend:  o.Mat.Blend,
	}
}

// tangentOf is the triangle's tangent along +U, from the UV derivatives: the
// direction in the mesh that moves one texel to the right. Degenerate UVs (a
// mesh with no UVs at all) have no answer, so it returns zero and the caller
// falls back to any perpendicular.
func tangentOf(p0, p1, p2 Vec3, uv0, uv1, uv2 Vec2) Vec3 {
	e1 := p1.Sub(p0)
	e2 := p2.Sub(p0)
	d1 := V2(uv1.X-uv0.X, uv1.Y-uv0.Y)
	d2 := V2(uv2.X-uv0.X, uv2.Y-uv0.Y)
	den := d1.X*d2.Y - d2.X*d1.Y
	if math.Abs(den) < 1e-12 {
		return Vec3{}
	}
	t := e1.Scale(d2.Y).Sub(e2.Scale(d1.Y)).Scale(1 / den)
	if t.IsZero() {
		return Vec3{}
	}
	return t.Normalize()
}

func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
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
