package shader

// The built-in library. Two groups:
//
//	Sprite effects — used per sprite through render.Sprite.Shader.
//	Post passes    — used on a whole render target, through render.Chain.
//
// Every one of them is written to survive being applied to a 1x1 quad and to a
// 480x270 screen: no assumption about size, no loops (Kage's loops want constant
// bounds, and an unrolled 5-tap reads better than a loop that might not unroll).
//
// Uniform names are capitalised because Kage exposes globals to the host by
// name; the comment above each one says what a sensible default is, and
// InitBuiltins sets those defaults so a caller that knows nothing still gets a
// sane picture.

func init() { InitBuiltins() }

// BuiltinNames is the set TestBuiltins compiles. Post passes are separated from
// sprite effects only by documentation: the same registry holds both, because a
// chain pass is just a shader that happens to cover a target.
var (
	// SpriteEffects are applied per quad.
	SpriteEffects = []string{"dissolve", "outline", "wave", "scanline", "grayscale", "radial"}
	// PostPasses are applied to a render target.
	PostPasses = []string{"bright", "blur", "vignette", "chromatic", "crt"}
	// Blends combine two images: they are neither a sprite effect nor a chain
	// pass. multiply lights a picture from a light map; light2d paints one light
	// into that map.
	Blends = []string{"multiply", "light2d"}
)

// InitBuiltins registers the built-in library and its default uniforms. It runs
// from init, so importing the package is enough; calling it again is harmless.
func InitBuiltins() {
	register("dissolve", dissolveSrc, map[string]any{
		"Amount": 0.0, "Seed": 0.0, "Edge": []float32{1, 0.62, 0.25, 1},
	})
	register("outline", outlineSrc, map[string]any{
		"Width": 1.0, "Tint": []float32{0.06, 0.05, 0.09, 1},
	})
	register("wave", waveSrc, map[string]any{
		"Time": 0.0, "Amp": 1.5, "Freq": 0.35, "Speed": 4.0,
	})
	register("scanline", scanlineSrc, map[string]any{
		"Time": 0.0, "Strength": 0.25, "Density": 0.5,
	})
	register("grayscale", grayscaleSrc, map[string]any{
		"Strength": 1.0,
	})
	register("radial", radialSrc, map[string]any{
		"Center": []float32{0, 0}, "Radius": 0.85, "Softness": 0.35, "Floor": 0.15,
	})
	register("bright", brightSrc, map[string]any{
		"Threshold": 0.72,
	})
	register("blur", blurSrc, map[string]any{
		"Dir": []float32{1, 0}, "Radius": 2.0,
	})
	register("vignette", vignetteSrc, map[string]any{
		"Strength": 0.45, "Radius": 0.55,
	})
	register("chromatic", chromaticSrc, map[string]any{
		"Amount": 1.5,
	})
	register("crt", crtSrc, map[string]any{
		"Strength": 0.35, "Curve": 0.06,
	})
	register("multiply", multiplySrc, map[string]any{
		"Ambient": 0.18,
	})
	register("light2d", light2dSrc, map[string]any{
		"LightPos": []float32{0, 0}, "Radius": 64.0, "Scene": []float32{480, 270},
		"Color": []float32{1, 0.86, 0.66}, "Intensity": 1.0,
		"Kind": 0.0, "Angle": 0.0, "Cone": 0.9, "NormalMix": 0.0, "Spec": 0.0,
	})
}

func register(name, src string, defaults map[string]any) {
	MustCompile(name, []byte(src))
	if err := Set(name, defaults); err != nil {
		// The defaults are written three lines above; a failure here is a bug in
		// this file, so it must not be quiet.
		panic(err)
	}
}

// --- sprite effects ---------------------------------------------------------

// dissolve erases the sprite in a noise pattern. Amount 0 is untouched, 1 is
// gone; pixels about to vanish flash in Edge for a frame or two, which is what
// makes a death read as "burned away" rather than "faded".
const dissolveSrc = `//kage:unit pixels
package main

var Amount float
var Seed float
var Edge vec4

func noise(p vec2) float {
	return fract(sin(dot(p, vec2(12.9898, 78.233)) + Seed) * 43758.5453)
}

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src) * color
	if c.a <= 0.0 {
		return vec4(0)
	}
	n := noise(floor(src))
	if n <= Amount {
		return vec4(0)
	}
	if n <= Amount+0.08 {
		return vec4(Edge.rgb, Edge.a * c.a)
	}
	return c
}`

// outline draws a border around the sprite's opaque pixels. Width is in pixels;
// Tint is the border colour. Interior pixels are untouched, so it composes with
// a tint through the vertex colour.
const outlineSrc = `//kage:unit pixels
package main

var Width float
var Tint vec4

func alphaAt(p vec2) float {
	return imageSrc0At(p).a
}

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src) * color
	if c.a > 0.02 {
		return c
	}
	a := alphaAt(src + vec2(Width, 0))
	a = max(a, alphaAt(src + vec2(-Width, 0)))
	a = max(a, alphaAt(src + vec2(0, Width)))
	a = max(a, alphaAt(src + vec2(0, -Width)))
	a = max(a, alphaAt(src + vec2(Width, Width) * 0.7071))
	a = max(a, alphaAt(src + vec2(-Width, -Width) * 0.7071))
	a = max(a, alphaAt(src + vec2(Width, -Width) * 0.7071))
	a = max(a, alphaAt(src + vec2(-Width, Width) * 0.7071))
	if a > 0.5 {
		return vec4(Tint.rgb, Tint.a * a)
	}
	return vec4(0)
}`

// wave displaces each pixel horizontally by a sine of its row, for water and
// heat haze. Amplitude is in pixels.
const waveSrc = `//kage:unit pixels
package main

var Time float
var Amp float
var Freq float
var Speed float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	off := Amp * sin(src.y*Freq + Time*Speed)
	shifted := vec2(src.x + off, src.y)
	return imageSrc0At(shifted) * color
}`

// scanline darkens every other bundle of rows. Density is the number of pixels
// per band; Strength is how much the dark half drops.
const scanlineSrc = `//kage:unit pixels
package main

var Time float
var Strength float
var Density float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src) * color
	period := max(Density, 1.0) * 2.0
	band := mod(floor(src.y) + floor(Time*8.0), period)
	dark := 1.0
	if band < period*0.5 {
		dark = 1.0 - Strength
	}
	return vec4(c.rgb*dark, c.a)
}`

// grayscale desaturates. Strength 1 is fully grey, 0 is untouched, and the
// weights are the Rec.601 ones so skin keeps its brightness.
const grayscaleSrc = `//kage:unit pixels
package main

var Strength float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src) * color
	g := dot(c.rgb, vec3(0.299, 0.587, 0.114))
	return vec4(mix(c.rgb, vec3(g)*vec3(1,1,1), Strength), c.a)
}`

// radial keeps a circle around Center bright and pulls everything outside down
// to Floor: the 2D stand-in for a field of view.
//
// The coordinates are the ones vignette uses and that actually work under
// Ebiten: distance from the canvas centre, in halves of the longer side, so the
// whole visible area is roughly 0..1.4. Center is an offset from the middle in
// the same unit, which is how a mask follows the player without any dependency
// on the device scale factor or on the target's size in pixels.
const radialSrc = `//kage:unit pixels
package main

var Center vec2
var Radius float
var Softness float
var Floor float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	cc := imageSrc0At(src) * color
	sz := imageDstSize()
	p := (dst.xy-imageDstOrigin()-sz*0.5) / max(sz.x, sz.y) * 2.0 - Center
	d := length(p)
	k := 1.0 - smoothstep(Radius-Softness, Radius+Softness, d)
	f := mix(Floor, 1.0, k)
	return vec4(cc.rgb*f, cc.a)
}`

// --- post passes ------------------------------------------------------------

// bright keeps what is above Threshold and drops the rest to black: the first
// step of a bloom. The alpha channel is forced opaque so the two blur passes see
// a solid picture rather than a mostly-transparent one.
const brightSrc = `//kage:unit pixels
package main

var Threshold float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	l := max(c.r, max(c.g, c.b))
	k := smoothstep(Threshold, 1.0, l)
	return vec4(c.rgb*k, k)
}`

// blur is one direction of a separable 5-tap gaussian. Dir picks the axis, Radius
// the spacing in pixels; the caller runs it twice (horizontal into a temp, then
// vertical back) because a 2D gaussian in one pass costs 25 taps.
//
// Out-of-range taps read as transparent black in Kage, so a blur also fades the
// outer Radius pixels. For a bloom that is invisible (the source is black there);
// for a full-screen blur it is the reason to sample with a border or accept a
// soft frame edge.
const blurSrc = `//kage:unit pixels
package main

var Dir vec2
var Radius float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	d := Dir * Radius
	c := imageSrc0At(src) * 6.0
	c += (imageSrc0At(src - d) + imageSrc0At(src + d)) * 4.0
	c += imageSrc0At(src - d*2.0) + imageSrc0At(src + d*2.0)
	return c / 16.0
}`

// vignette darkens the corners. Radius is where the darkening starts as a
// fraction of the half-diagonal, Strength how much it reaches at the corner.
const vignetteSrc = `//kage:unit pixels
package main

var Strength float
var Radius float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	sz := imageDstSize()
	p := (dst.xy-imageDstOrigin()-sz*0.5) / max(sz.x, sz.y) * 2.0
	d := length(p)
	k := 1.0 - Strength*smoothstep(Radius, 1.35, d)
	return vec4(c.rgb*k, c.a)
}`

// chromatic splits the red and blue channels outward from the centre. Amount is
// in pixels at the edge; the centre stays aligned so text in the middle of the
// screen is still readable.
const chromaticSrc = `//kage:unit pixels
package main

var Amount float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	sz := imageDstSize()
	ss := imageSrc0Size()
	p := (dst.xy-imageDstOrigin()-sz*0.5) / sz
	o := p * Amount * (ss / sz)
	return vec4(imageSrc0At(src+o).r, c.g, imageSrc0At(src-o).b, c.a)
}`

// crt is a scanline plus a gentle barrel bend: the cheap, readable half of a
// CRT look. Curve is how far the edges bulge (0 is flat), Strength how deep the
// lines go.
const crtSrc = `//kage:unit pixels
package main

var Strength float
var Curve float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	sz := imageDstSize()
	ss := imageSrc0Size()
	p := (dst.xy-imageDstOrigin()-sz*0.5) / (sz*0.5)
	bend := vec2(Curve, Curve*1.3) * p.yx * p.yx
	q := (p+bend*sign(p))*0.5 + 0.5
	c := imageSrc0At(imageSrc0Origin() + q*ss)
	band := 0.5 + 0.5*cos(q.y*sz.y*3.14159265)
	return vec4(c.rgb*mix(1.0, band, Strength), c.a)
}`

// --- blends ------------------------------------------------------------------

// multiply is the 2D lighting composite: scene × (light map + ambient). The two
// images are different sizes — the light map runs at half resolution — so the
// scene is read at its own texel coordinate and the light map through a
// normalised uv, which is the only way to keep them aligned (D-370).
//
// The bridge is subtler than it looks: imageSrcNAt takes a position in image 0's
// texture and only *translates* it, so a half-size source must be addressed as
// imageSrc0Origin() + uv*imageSrc1Size(). Writing imageSrc1Origin()+uv*size
// double-applies the origin, and the region test then rejects most of the map —
// which reads as "the light map is black" rather than as a coordinate bug
// (D-372).
//
// Ambient is a floor, not a gain: a room with no light in reach must still show
// its shapes, or the picture reads as a broken renderer rather than as night.
const multiplySrc = `//kage:unit pixels
package main

var Ambient float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	uv := (dst.xy - imageDstOrigin()) / imageDstSize()
	l := imageSrc1At(imageSrc0Origin() + uv*imageSrc1Size())
	v := clamp(l.rgb+vec3(Ambient, Ambient, Ambient), 0.0, 1.6)
	return vec4(c.rgb*v, c.a)
}`

// light2d paints one light into the light map: a full-target quad per light,
// added up. No normals means a plain radial falloff (Kind 0), a cone mask on top
// of it (Kind 1), or — with NormalMix above zero — a real N·L term read from a
// normal map, plus an optional highlight.
//
// Every position is in scene pixels: LightPos from the caller, and the pixel
// under the fragment from the light map's own uv × Scene. The shader therefore
// knows nothing about device scale, and the half-resolution light map costs
// nothing in correctness.
const light2dSrc = `//kage:unit pixels
package main

var LightPos vec2
var Radius float
var Scene vec2
var Color vec3
var Intensity float
var Kind float
var Angle float
var Cone float
var NormalMix float
var Spec float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	uv := (dst.xy - imageDstOrigin()) / imageDstSize()
	p := uv * Scene
	toL := LightPos - p
	d := length(toL)
	t := d / max(Radius, 0.001)
	att := max(1.0-t, 0.0)
	att = att * att
	if Kind > 0.5 && Kind < 1.5 {
		dir := -toL / max(d, 0.001)
		a := atan2(dir.y, dir.x)
		delta := abs(a-Angle)
		if delta > 3.14159265 {
			delta = 6.2831853 - delta
		}
		att = att * (1.0 - smoothstep(Cone*0.65, Cone, delta))
	}
	var out vec3
	out = Color * Intensity * att
	if NormalMix > 0.0 {
		n := imageSrc0At(imageSrc0Origin() + uv*imageSrc0Size()).rgb*2.0 - 1.0
		nz := normalize(n)
		// The lamp floats above the floor: without a height, the fragment directly
		// under it has no light direction at all (N·L of a level surface and a
		// horizontal ray is 0), so the middle of every pool would go black. A
		// height proportional to the radius keeps the cone the same shape at any
		// scale.
		hgt := max(Radius*0.35, 0.001)
		l3 := normalize(vec3(toL, hgt))
		ndl := max(dot(nz, l3), 0.0)
		out = Color * Intensity * att * mix(1.0, ndl, NormalMix)
		if Spec > 0.0 {
			h := normalize(l3 + vec3(0.0, 0.0, 1.0))
			sh := pow(max(dot(nz, h), 0.0), max(Spec, 1.0))
			out = out + vec3(sh, sh, sh)*att*Intensity*0.5
		}
	}
	return vec4(out, att)
}`
