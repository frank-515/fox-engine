package gfx3d

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// DefaultAmbient is the floor of the shading ramp: the darkest a face facing
// away from the light can get. Pure black would flatten a cube's silhouette
// against a dark background, and a little ambient keeps every edge readable.
const DefaultAmbient = 0.3

// Material is how a surface looks: a texture, a tint, a normal map and a few
// switches.
//
// There is no shader program and no specular term. A texture, a Lambert term
// and a tangent-space normal map is what a 480x270 canvas can show, and leaving
// the rest out is what keeps this layer auditable.
type Material struct {
	// Texture is sampled with nearest filtering and repeating coordinates, so a
	// ground plane can tile it. Pass a standalone image, not a slice of an atlas:
	// wrapping would sample the neighbour.
	//
	// Nil means solid colour, drawn from a 1x1 white texture.
	Texture *Texture
	// Color tints the texture. Zero means white.
	Color color.RGBA
	// Unlit skips the light entirely, for a UI icon that must keep its colours.
	Unlit bool
	// DoubleSided draws and lights both faces, for an open box or a leaf.
	DoubleSided bool
	// NormalMap is a tangent-space normal map: red/green tilt the surface normal,
	// blue is the outward component. Nil means the mesh's own normals, which is
	// what a low-poly prop wants.
	NormalMap *Texture
	// NormalStrength scales the map's tilt. Zero means 1, so a flat map is a
	// no-op and "turn it down" is a number between 0 and 1.
	NormalStrength float64
	// Blend says how the result meets what is already in the frame buffer. The
	// default is opaque: a cut-out at alpha 0.5, which is what a leaf and a crate
	// decal want and what keeps the depth buffer honest.
	Blend Blend
	// UVScale multiplies a mesh's texture coordinates, which is how a wall gets
	// stones instead of one stone smeared across nineteen units. Zero means 1,1, so
	// an untouched material keeps its authored UVs. Billboards ignore it: a sprite
	// is one full image by definition.
	UVScale Vec2
	// Smooth asks for bilinear filtering at level zero. A pixel-art sprite leaves
	// it off (a 32px fox must stay crisp); a procedural glow — a fire, a light
	// pool, a soft shadow — turns it on, because a radial gradient scaled up by
	// nearest is a staircase with a colour ramp painted on it.
	Smooth bool
	// FlipX mirrors a billboard left to right. It exists because an actor sprite
	// is painted facing one way and walks both ways: without it a side-on cut-out
	// runs backwards half the time (D-412). Meshes ignore it — mirroring a mesh
	// flips its winding, which turns every front face into a back face.
	FlipX bool
}

// Blend is how a surface meets the pixels already in the frame.
//
// This is a per material switch rather than a per pixel guess: a glow is a glow
// because the artist said so, not because the texture happened to fade out.
type Blend uint8

const (
	// BlendOpaque writes colour and depth, and cuts alpha below 0.5. A cut-out.
	BlendOpaque Blend = iota
	// BlendAlpha is source-over: the glow fades into the scene. Depth is tested
	// but not written, so a soft card never hides what is behind it.
	BlendAlpha
	// BlendAdd adds light: an ember, a lantern, a muzzle flash. Depth is tested
	// but not written.
	BlendAdd
)

// writesDepth reports whether this blend owns the depth buffer.
func (b Blend) writesDepth() bool { return b == BlendOpaque }

// tintColor resolves the tint with its default.
func (m Material) tintColor() color.RGBA {
	c := m.Color
	if c.R == 0 && c.G == 0 && c.B == 0 {
		c.R, c.G, c.B = 255, 255, 255
	}
	if c.A == 0 {
		c.A = 255
	}
	return c
}

// Object is one mesh placed in the world.
//
// It is a plain struct with no parent and no children: a scene of a few dozen
// props is a list, and a list is what the headless protocol can dump and what a
// save file can hold.
type Object struct {
	// Name is the stable identifier an agent or a test uses to mean this prop.
	Name string
	Mesh *Mesh
	Mat  Material
	Pos  Vec3
	// Rot is yaw about +Y, then pitch about +X, then roll about +Z, in radians.
	// Spinning a prop is Rot.X alone, which is why that axis comes first.
	Rot Vec3
	// Scale is a multiplier per axis; a zero component means 1.
	Scale Vec3
	// Spin is added to Rot.X every second by Tick, in radians. Zero is still.
	Spin float64

	// Billboard makes the object a quad that always faces the camera. Scale.X and
	// Scale.Y are then its width and height in world units and Mesh is ignored.
	Billboard bool
	// Hidden keeps the object out of the frame without removing it.
	Hidden bool
}

// Model returns the object's model matrix.
func (o *Object) Model() Mat4 { return TRS(o.Pos, o.Rot, o.Scale) }

// AABB returns the world-space axis-aligned box around the object.
//
// It is the cheap way to ask a question a picture cannot answer: "is this prop
// anywhere near the room?" A prop that has been placed under the floor, scaled by
// a negative Y, or rotated into the wall draws nothing at all, cites no error,
// and looks exactly like a prop whose name was never spelled right.
func (o *Object) AABB() (min, max Vec3) {
	var pts [8]Vec3
	if o.Billboard {
		// A billboard turns to face the camera, so no single orientation is the
		// truth: take the footprint that contains every one of them.
		hx, hy := o.Scale.X*0.5, o.Scale.Y*0.5
		if hx == 0 {
			hx = 0.5
		}
		if hy == 0 {
			hy = 0.5
		}
		r := math.Max(hx, hy)
		pts = [8]Vec3{
			V3(o.Pos.X-r, o.Pos.Y-hy, o.Pos.Z-r), V3(o.Pos.X+r, o.Pos.Y-hy, o.Pos.Z-r),
			V3(o.Pos.X+r, o.Pos.Y-hy, o.Pos.Z+r), V3(o.Pos.X-r, o.Pos.Y-hy, o.Pos.Z+r),
			V3(o.Pos.X-r, o.Pos.Y+hy, o.Pos.Z-r), V3(o.Pos.X+r, o.Pos.Y+hy, o.Pos.Z-r),
			V3(o.Pos.X+r, o.Pos.Y+hy, o.Pos.Z+r), V3(o.Pos.X-r, o.Pos.Y+hy, o.Pos.Z+r),
		}
		min, max = pts[0], pts[0]
		for _, p := range pts[1:] {
			min, max = minMin(min, p), maxMax(max, p)
		}
		return min, max
	}
	lo, hi := o.MeshBounds()
	mtx := o.Model()
	i := 0
	for _, x := range [2]float64{lo.X, hi.X} {
		for _, y := range [2]float64{lo.Y, hi.Y} {
			for _, z := range [2]float64{lo.Z, hi.Z} {
				v := mtx.MulPoint(V3(x, y, z))
				pts[i] = V3(v.X, v.Y, v.Z)
				i++
			}
		}
	}
	min, max = pts[0], pts[0]
	for _, p := range pts[1:] {
		min, max = minMin(min, p), maxMax(max, p)
	}
	return min, max
}

// MeshBounds returns the mesh's own box, or an empty one at the origin when the
// object has no mesh (a billboard supplies its own size).
func (o *Object) MeshBounds() (min, max Vec3) {
	if o.Mesh == nil {
		return Vec3{}, Vec3{}
	}
	return o.Mesh.Bounds()
}

func minMin(a, b Vec3) Vec3 {
	return V3(math.Min(a.X, b.X), math.Min(a.Y, b.Y), math.Min(a.Z, b.Z))
}

func maxMax(a, b Vec3) Vec3 {
	return V3(math.Max(a.X, b.X), math.Max(a.Y, b.Y), math.Max(a.Z, b.Z))
}

// Audit reports the objects that cannot appear inside the given box.
//
// It exists because the two worst bugs in this engine's own art pass were both
// invisible geometry: pillars flipped below the floor by a scale sign, and floor
// decals culled by their own winding. Neither logged anything, and both cost a
// capture-and-stare cycle per attempt. A scene built by code can be asked this
// question in a test and answer in one line.
func (w *World) Audit(lo, hi Vec3) []string {
	var out []string
	for _, o := range w.Objects {
		if o == nil || o.Hidden || o.Mesh == nil && !o.Billboard {
			continue
		}
		mn, mx := o.AABB()
		if mx.X < lo.X || mn.X > hi.X || mx.Y < lo.Y || mn.Y > hi.Y || mx.Z < lo.Z || mn.Z > hi.Z {
			out = append(out, o.Name)
		}
	}
	return out
}

// World is a flat list of objects plus the lighting.
//
// Draw keeps its scratch buffers here: a frame allocates nothing once the
// buffers have grown, which is the difference between 60 fps and a garbage
// collection every other second on the 300-entity budget.
type World struct {
	Objects []*Object
	// Light points from the surface towards the light. Zero means a key light
	// from above, right and slightly in front.
	Light Vec3
	// Ambient is the floor of the shading ramp, 0..1. Zero means DefaultAmbient.
	Ambient float64
	// Hemisphere, 0..1, tilts the ambient term towards the sky: 0 is a flat floor
	// of light, 1 gives a surface that points up all of it and one that points
	// down none. It is what separates a lit floor from the wall behind it without
	// adding a light.
	Hemisphere float64
	// Wrap is how much light a face that is level with a lamp receives, 0..1.
	// Zero means DefaultWrap; a negative value is plain Lambert, which is what a
	// test that pins a shading number wants.
	Wrap float64
	// Lights are point lights with a reach. They are added, not replaced: the key
	// light above always exists, and a lamp is what a room adds to it.
	Lights []PointLight
	// Post is the full-frame pass applied after the world is drawn: vignette,
	// bloom, contrast, saturation, dither. Zero value means no pass at all.
	// It runs in frame-buffer pixels, so at Sample above 1 an effect measured in
	// pixels (a bloom radius, a dither cell) is that many times finer on screen.
	Post Post
	// Filter is the sampling used when the frame buffer lands in dst. Nearest by
	// default: a 480x270 room drawn at 480x270 is exact, and a nearest sample of
	// an exact blit is the cheapest thing there is. Set it to FilterLinear for
	// smooth art, and pair it with Sample 2 so the linear pass is averaging real
	// sub-pixels instead of inventing them.
	Filter ebiten.Filter
	// Sample supersamples: 2 renders at twice the rectangle's width and height and
	// downsamples once, which anti-aliases every edge — geometry, texture and
	// light term alike — for four times the fill cost. Zero and 1 both mean off.
	//
	// This is the answer to "the engine can only do pixels": a supersampled frame
	// has no stair-steps, at the price of a quarter of the frame budget. The
	// pixel style is unaffected because the default is off.
	Sample int

	// shadows is the key light's shadow map switch, set through ShadowsOn.
	shadows bool

	// frame is the depth-buffered target of one Draw, reused every frame.
	frame frame
	// blendBuf is the sorted list of blended objects for the second pass: reused
	// between frames so a steady frame allocates nothing.
	blendBuf []*Object
}

// New returns a world with the default light and pixel-art sampling.
func New() *World {
	return &World{Light: V3(0.45, -1, 0.4), Filter: ebiten.FilterNearest}
}

// MaxSample is the largest supersampling factor Sample accepts. Four is where
// the fill cost stops being worth the edge quality, and where a 480x270 room
// still fits in an ordinary frame buffer.
const MaxSample = 4

// sampleScale resolves Sample to the factor actually used, clamped to 1..MaxSample.
func (w *World) sampleScale() int {
	ss := w.Sample
	if ss < 1 {
		ss = 1
	}
	if ss > MaxSample {
		ss = MaxSample
	}
	return ss
}

// SampleFactor reports the supersampling the next Draw will use, after clamping:
// 1 means off. Tools print it; a benchmark asserts it.
func (w *World) SampleFactor() int { return w.sampleScale() }

// filter resolves the blit sampling; zero means nearest, the pixel-art default.
func (w *World) filter() ebiten.Filter {
	if w.Filter == ebiten.FilterLinear {
		return ebiten.FilterLinear
	}
	return ebiten.FilterNearest
}

// lightDir resolves the light direction.
func (w *World) lightDir() Vec3 {
	l := w.Light
	if l.IsZero() {
		l = V3(0.45, -1, 0.4)
	}
	return l.Normalize()
}

// wrap resolves the Lambert wrap: negative is off, zero is the default.
func (w *World) wrap() float64 {
	switch {
	case w.Wrap < 0:
		return 0
	case w.Wrap == 0:
		return DefaultWrap
	case w.Wrap > 1:
		return 1
	}
	return w.Wrap
}

// hemisphere resolves the ambient gradient, clamped to 0..1.
func (w *World) hemisphere() float64 {
	if w.Hemisphere < 0 {
		return 0
	}
	if w.Hemisphere > 1 {
		return 1
	}
	return w.Hemisphere
}

// ambient resolves the ambient term.
func (w *World) ambient() float64 {
	if w.Ambient <= 0 {
		return DefaultAmbient
	}
	if w.Ambient > 1 {
		return 1
	}
	return w.Ambient
}

// Add appends an object and returns it, so a world can be built in one
// expression.
func (w *World) Add(o *Object) *Object {
	if o == nil {
		return nil
	}
	w.Objects = append(w.Objects, o)
	return o
}

// Get finds an object by name.
func (w *World) Get(name string) *Object {
	for _, o := range w.Objects {
		if o != nil && o.Name == name {
			return o
		}
	}
	return nil
}

// Remove drops an object by name and reports whether it was there.
func (w *World) Remove(name string) bool {
	for i, o := range w.Objects {
		if o != nil && o.Name == name {
			w.Objects = append(w.Objects[:i], w.Objects[i+1:]...)
			return true
		}
	}
	return false
}

// Clear empties the world but keeps the light and the scratch buffers.
func (w *World) Clear() { w.Objects = w.Objects[:0] }

// Count returns how many objects the world holds, hidden ones included.
func (w *World) Count() int { return len(w.Objects) }

// billboardUVs is the card's texture coordinates, one per corner in the same
// order the corners are built (top-left, top-right, bottom-right, bottom-left).
// A flip swaps u and keeps v: mirroring must not turn the sprite upside down.
func billboardUVs(flip bool) [4]Vec2 {
	if flip {
		return [4]Vec2{V2(1, 0), V2(0, 0), V2(0, 1), V2(1, 1)}
	}
	return [4]Vec2{V2(0, 0), V2(1, 0), V2(1, 1), V2(0, 1)}
}

// AddBillboard adds a camera-facing quad: an ember, a tree, a name tag.
func (w *World) AddBillboard(name string, tex *Texture, pos Vec3, size Vec2, mat Material) *Object {
	mat.Texture = tex
	mat.DoubleSided = true
	return w.Add(&Object{
		Name:      name,
		Mat:       mat,
		Pos:       pos,
		Scale:     V3(size.X, size.Y, 1),
		Billboard: true,
	})
}

// Tick advances the world's own animation: the spin of each prop. Everything
// else is the game's business.
func (w *World) Tick(dt float64) {
	for _, o := range w.Objects {
		if o != nil && o.Spin != 0 {
			o.Rot.X += o.Spin * dt
		}
	}
}

// SetSpin changes an object's spin rate, in radians per second.
func (w *World) SetSpin(name string, rad float64) bool {
	if o := w.Get(name); o != nil {
		o.Spin = rad
		return true
	}
	return false
}
