package gfx3d

// The rasteriser: a CPU frame buffer with a depth buffer, perspective-correct
// attribute interpolation and per-pixel lighting.
//
// The renderer used to sort triangles by average depth and hand them to
// DrawTriangles. That is the painter's algorithm, and it has two failures that
// cannot be patched from the outside: a triangle that pierces another one is
// decided per triangle instead of per pixel, so the two flicker as the camera
// moves, and a billboard has no way to be occluded by a mesh that is merely
// closer in the middle. Depth has to be resolved per pixel, which means we
// rasterise.
//
// The output is one image per Draw, so the rest of the engine (a UI viewport, a
// panel's icon, the whole canvas) does not know or care that the pixels were
// produced on the CPU. 480x270 is 129,600 pixels: the whole frame is cheaper to
// fill here than the batches it used to take.

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// frame is the depth-buffered target of one Draw call. It is reused between
// frames: a steady frame allocates nothing.
type frame struct {
	w, h int
	// pix is RGBA, premultiplied, so it can be uploaded as-is. A pixel is either
	// written (alpha 255) or untouched (all zero), which is what lets the 3D
	// layer sit inside a UI panel without painting over the panel.
	pix []byte
	// dep is view-space depth, nearest wins. Initialised to +Inf per frame.
	dep []float32
	img *ebiten.Image
}

func (f *frame) resize(w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	if f.w == w && f.h == h {
		return
	}
	f.w, f.h = w, h
	f.pix = make([]byte, w*h*4)
	f.dep = make([]float32, w*h)
	f.img = nil
}

func (f *frame) begin() {
	clear(f.pix)
	for i := range f.dep {
		f.dep[i] = math.MaxFloat32
	}
}

// PointLight is a light with a position and a reach.
//
// There is no falloff exponent and no shadow: two knobs (reach, brightness) is
// what a 480x270 scene can show, and a light without a shadow is honest about
// being a lamp rather than a sun.
type PointLight struct {
	// Pos is the world position of the lamp.
	Pos Vec3
	// Color tints what it lights. Zero means white.
	Color color.RGBA
	// Radius is how far it reaches, in world units. Zero means DefaultLightRadius.
	Radius float64
	// Intensity scales the contribution. Zero means 1.
	Intensity float64
}

// DefaultLightRadius is the reach of a point light with no Radius set.
const DefaultLightRadius = 6.0

// shader is everything the pixel stage needs, resolved once per Draw.
type shader struct {
	ambient float64
	dir     Vec3
	lights  []PointLight
}

// light returns the multiplier for a surface point: the ambient floor, the key
// light, and every point light within reach.
func (s *shader) light(n, p Vec3) (r, g, b float64) {
	r, g, b = s.ambient, s.ambient, s.ambient
	if d := n.Dot(s.dir); d > 0 {
		r += d
		g += d
		b += d
	}
	for i := range s.lights {
		l := &s.lights[i]
		dx := l.Pos.X - p.X
		dy := l.Pos.Y - p.Y
		dz := l.Pos.Z - p.Z
		d2 := dx*dx + dy*dy + dz*dz
		reach := l.Radius
		if reach <= 0 {
			reach = DefaultLightRadius
		}
		if d2 >= reach*reach {
			continue
		}
		d := math.Sqrt(d2)
		if d < 1e-6 {
			d = 1e-6
		}
		nl := (n.X*dx + n.Y*dy + n.Z*dz) / d
		if nl <= 0 {
			continue
		}
		// A smooth quadratic falloff to zero at the reach: no hard edge where a
		// light stops, which is what "a lamp in a room" looks like.
		t := 1 - d/reach
		att := t * t
		if l.Intensity > 0 {
			att *= l.Intensity
		}
		cr, cg, cb := 1.0, 1.0, 1.0
		if l.Color.A != 0 || l.Color.R != 0 || l.Color.G != 0 || l.Color.B != 0 {
			cr, cg, cb = float64(l.Color.R)/255, float64(l.Color.G)/255, float64(l.Color.B)/255
		}
		k := nl * att
		r += k * cr
		g += k * cg
		b += k * cb
	}
	return r, g, b
}

// rVert is a vertex after clipping and projection: screen position, the
// perspective attribute, and what the pixel stage interpolates.
type rVert struct {
	x, y float64
	// invW is 1/viewZ. Interpolating it linearly in screen space is what makes
	// the depth and the texture coordinates perspective-correct.
	invW    float64
	u, v    float64
	wp      Vec3
	n       Vec3
	visible bool
}

// project turns one view-space vertex into a raster vertex inside a viewport.
func project(v viewVert, proj Mat4, width, height float64) rVert {
	c := proj.MulPoint(v.p)
	if c.W <= 1e-9 {
		return rVert{}
	}
	inv := 1 / c.W
	return rVert{
		x:       (c.X*inv*0.5 + 0.5) * width,
		y:       (0.5 - c.Y*inv*0.5) * height,
		invW:    inv,
		u:       v.uv.X,
		v:       v.uv.Y,
		wp:      v.wp,
		n:       v.n,
		visible: true,
	}
}

// raster fills one triangle, depth-tested per pixel.
//
// tint is the material colour, tex may be nil (solid colour), unlit skips the
// light. It returns how many pixels it wrote and how many it lost to the depth
// test, which is what the stats and the tests read.
func (f *frame) raster(a, b, c rVert, tex *Texture, tint color.RGBA, sh *shader, unlit bool, blend Blend) (wrote, occluded int) {
	if !a.visible || !b.visible || !c.visible {
		return 0, 0
	}
	area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
	if area == 0 || math.IsNaN(area) || math.IsInf(area, 0) {
		return 0, 0
	}
	// A negative area is a back face that survived (a two-sided material). Winding
	// is already resolved by the caller, so uploading the triangle in the other
	// order is enough to keep one code path.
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
	if maxX > f.w-1 {
		maxX = f.w - 1
	}
	if maxY > f.h-1 {
		maxY = f.h - 1
	}
	if minX > maxX || minY > maxY {
		return 0, 0
	}

	tr := float64(tint.R) / 255
	tg := float64(tint.G) / 255
	tb := float64(tint.B) / 255
	ta := float64(tint.A) / 255

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5

			// Screen-space barycentrics. They are affine; every attribute below
			// is divided by w and re-divided once, which is what perspective
			// correctness means.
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

			iw := l0*a.invW + l1*b.invW + l2*c.invW
			if iw <= 0 {
				continue
			}
			depth := 1 / iw
			di := y*f.w + x
			if !(depth < float64(f.dep[di])) {
				occluded++
				continue
			}

			// Perspective-correct attributes: interpolate attr/w, multiply by w.
			u := (l0*a.u*a.invW + l1*b.u*b.invW + l2*c.u*c.invW) * depth
			v := (l0*a.v*a.invW + l1*b.v*b.invW + l2*c.v*c.invW) * depth

			cr, cg, cb, ca := 1.0, 1.0, 1.0, 1.0
			if tex != nil {
				cr, cg, cb, ca = tex.at(u, v)
			}
			if blend == BlendOpaque && ca*ta < 0.5 {
				// Alpha test, not blending: a cut-out sprite is cut out, and the
				// depth buffer stays a statement about what is visible.
				continue
			}
			if blend != BlendOpaque && ca*ta <= 0 {
				continue
			}

			lr, lg, lb := 1.0, 1.0, 1.0
			if !unlit {
				nx := (l0*a.n.X*a.invW + l1*b.n.X*b.invW + l2*c.n.X*c.invW) * depth
				ny := (l0*a.n.Y*a.invW + l1*b.n.Y*b.invW + l2*c.n.Y*c.invW) * depth
				nz := (l0*a.n.Z*a.invW + l1*b.n.Z*b.invW + l2*c.n.Z*c.invW) * depth
				if ln := math.Sqrt(nx*nx + ny*ny + nz*nz); ln > 1e-9 {
					px3 := (l0*a.wp.X*a.invW + l1*b.wp.X*b.invW + l2*c.wp.X*c.invW) * depth
					py3 := (l0*a.wp.Y*a.invW + l1*b.wp.Y*b.invW + l2*c.wp.Y*c.invW) * depth
					pz3 := (l0*a.wp.Z*a.invW + l1*b.wp.Z*b.invW + l2*c.wp.Z*c.invW) * depth
					lr, lg, lb = sh.light(V3(nx/ln, ny/ln, nz/ln), V3(px3, py3, pz3))
				}
			}
			// The texel, the tint and the light, per channel: a point light can be
			// coloured, so one scalar brightness would be wrong. Alpha is applied by
			// the blend below, once, as premultiplication.
			rf := clamp01(cr * tr * lr)
			gf := clamp01(cg * tg * lg)
			bf := clamp01(cb * tb * lb)
			i := di * 4
			a8 := ta * ca
			switch blend {
			case BlendAdd:
				// Light adds; it does not tint the scene towards its own colour.
				f.pix[i+0] = add8(f.pix[i+0], rf*a8)
				f.pix[i+1] = add8(f.pix[i+1], gf*a8)
				f.pix[i+2] = add8(f.pix[i+2], bf*a8)
				if f.pix[i+3] < 255 {
					f.pix[i+3] = uint8(clamp01(float64(f.pix[i+3])/255+a8)*255 + 0.5)
				}
			case BlendAlpha:
				// Premultiplied source-over, into a premultiplied buffer.
				inv := 1 - a8
				f.pix[i+0] = uint8(clamp01(rf*a8+float64(f.pix[i+0])/255*inv)*255 + 0.5)
				f.pix[i+1] = uint8(clamp01(gf*a8+float64(f.pix[i+1])/255*inv)*255 + 0.5)
				f.pix[i+2] = uint8(clamp01(bf*a8+float64(f.pix[i+2])/255*inv)*255 + 0.5)
				f.pix[i+3] = uint8(clamp01(a8+float64(f.pix[i+3])/255*inv)*255 + 0.5)
			default:
				f.pix[i+0] = uint8(rf*ta*255 + 0.5)
				f.pix[i+1] = uint8(gf*ta*255 + 0.5)
				f.pix[i+2] = uint8(bf*ta*255 + 0.5)
				f.pix[i+3] = 255
			}
			if blend.writesDepth() {
				f.dep[di] = float32(depth)
			}
			wrote++
		}
	}
	return wrote, occluded
}

// add8 saturates one premultiplied channel.
func add8(dst byte, src float64) byte {
	v := float64(dst)/255 + src
	if v > 1 {
		v = 1
	}
	return uint8(v*255 + 0.5)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
