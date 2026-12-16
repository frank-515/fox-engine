// Package light is the engine's 2D lighting: a light map drawn at half
// resolution, and one shader that multiplies the picture by it.
//
// The model is the one a 2D game can actually afford. Lights do not know about
// geometry; each one paints a falloff into an offscreen image, the image is
// multiplied over the finished scene, and an ambient floor keeps the unlit parts
// readable (D-372). That costs one full-target quad per light at half
// resolution, and it is why 64 lights are cheap: 64 × 240×135 fragments, not 64 ×
// 480×270 of shader work per foreground sprite.
//
// What it deliberately does not do is shadows. A light here passes through walls,
// and the honest name for that is "no occlusion" — see the package's entry in
// docs/DECISIONS.md rather than assuming a future someone remembered it.
package light

import (
	"errors"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/render"
	"github.com/frank-515/fox-engine/pkg/shader"
)

// Kind is how a light distributes its reach.
type Kind int

const (
	// Point is a bare falloff: a candle, a glow, an explosion.
	Point Kind = iota
	// Spot is a point with a cone around Angle; Cone is its half width in
	// radians. A window shaft, a torch held in front of the fox.
	Spot
)

// Light is one light source in scene pixels. The zero value is a black point
// light of radius 0, which paints nothing — an unset light fails quietly instead
// of flooding the screen.
type Light struct {
	Kind      Kind
	X, Y      float64 // centre, in scene pixels
	Radius    float64 // reach, in scene pixels; 0 paints nothing
	Intensity float32 // multiplier on Color; 1 is "as bright as the colour"
	Color     [3]float32
	Angle     float64 // Spot only: direction, radians, 0 is +x
	Cone      float64 // Spot only: half width, radians
}

// Attenuation is the falloff: t is the distance over the radius, and the curve is
// (1-t)² — monotone, exactly 0 at the rim, and cheap in a fragment shader. This
// function is the specification the light2d shader implements; the test pins the
// two together at the rim and in the middle rather than trusting them to rhyme.
func Attenuation(t float64) float64 {
	if t <= 0 {
		return 1
	}
	if t >= 1 {
		return 0
	}
	a := 1 - t
	return a * a
}

// At is Attenuation at a distance in scene pixels.
func (l Light) At(d float64) float64 {
	if l.Radius <= 0 {
		return 0
	}
	return Attenuation(d / l.Radius)
}

// Covers reports whether a point can receive anything from this light. It is the
// cheap rejection a caller uses to skip adding lights that paint nothing.
func (l Light) Covers(x, y float64) bool { return l.At(math.Hypot(l.X-x, l.Y-y)) > 0 }

var (
	// ErrNilImage is returned when a composite is handed an image it cannot use.
	ErrNilImage = errors.New("light: nil image")
	// ErrNoShader is returned when the lighting shaders are not registered. It
	// cannot happen with the built-in library, so it means a caller Reset() the
	// registry.
	ErrNoShader = errors.New("light: lighting shader missing")
)

// Map is the light target plus the lights queued for it. One per scene; Resize
// when the canvas does.
//
// The map is half resolution by construction: the caller passes the size it
// wants and the conventional value is half the canvas, because a falloff has no
// detail worth full resolution and this halves the fragments per light.
type Map struct {
	w, h   int
	sceneW int
	sceneH int

	target  *render.Target
	lights  []Light
	normals *ebiten.Image
	normalK float32
	spec    float32

	drawn int
	fails int
	last  time.Duration
}

// NewMap makes a map of w×h light-map pixels covering a sceneW×sceneH scene. The
// scene size is what the shaders convert uv into, so it must be the logical
// canvas, not the map size.
func NewMap(w, h, sceneW, sceneH int) *Map {
	m := &Map{w: clampSize(w), h: clampSize(h), sceneW: clampSize(sceneW), sceneH: clampSize(sceneH)}
	m.target = render.NewTarget(m.w, m.h)
	return m
}

func clampSize(v int) int {
	if v < 1 {
		return 1
	}
	return v
}

// Resize changes both the map size and the scene it covers. It reports whether
// anything was reallocated, the way render.Target does.
func (m *Map) Resize(w, h, sceneW, sceneH int) bool {
	m.w, m.h = clampSize(w), clampSize(h)
	m.sceneW, m.sceneH = clampSize(sceneW), clampSize(sceneH)
	return m.target.Resize(m.w, m.h)
}

// Size is the light-map size in pixels.
func (m *Map) Size() (int, int) { return m.w, m.h }

// Scene is the scene size the shaders convert uv into.
func (m *Map) Scene() (int, int) { return m.sceneW, m.sceneH }

// Clear drops the queued lights and blanks the map. It is called once a frame,
// before the lights of that frame are added.
func (m *Map) Clear() {
	m.lights = m.lights[:0]
	m.target.Clear()
}

// Release frees the target. A world calls it from Close.
func (m *Map) Release() { m.target.Release() }

// Add queues a light for the next Draw. Queuing instead of painting keeps the
// order the caller's, and lets Draw skip the whole pass when nothing was added.
func (m *Map) Add(l Light) { m.lights = append(m.lights, l) }

// Count is how many lights were added since the last Clear.
func (m *Map) Count() int { return len(m.lights) }

// Drawn is how many lights the last Draw painted.
func (m *Map) Drawn() int { return m.drawn }

// Fails is how many times a Draw could not get a program. A non-zero value means
// the picture lost its lighting, so the demos put it on screen.
func (m *Map) Fails() int { return m.fails }

// Cost is how long the last Draw took to submit its quads.
func (m *Map) Cost() time.Duration { return m.last }

// Allocs is how many times the target was reallocated, for the same reason
// render.Target keeps the counter: a per-frame allocation is invisible until it
// is not.
func (m *Map) Allocs() int { return m.target.Allocs() }

// Image is the map itself. It is what Composite multiplies over the scene.
func (m *Map) Image() *ebiten.Image { return m.target.Image() }

// SetNormals attaches a normal map covering the scene, which turns the lighting
// from "a glow on a flat picture" into "a surface catching light". strength 0
// detaches it again; 1 is full N·L.
func (m *Map) SetNormals(img *ebiten.Image, strength float32) {
	m.normals = img
	if strength < 0 {
		strength = 0
	}
	if strength > 1 {
		strength = 1
	}
	m.normalK = strength
}

// SetSpecular turns on a highlight with the given exponent (8 is a soft sheen, 64
// a tight glint). It only does anything with a normal map attached.
func (m *Map) SetSpecular(power float32) {
	if power < 0 {
		power = 0
	}
	m.spec = power
}

// Draw paints the queued lights into the map, additively, and empties the queue.
// The error is the Kage compile error, if the lighting shader is broken — the
// caller that ignores it gets an unlit picture rather than a crash.
func (m *Map) Draw() error {
	m.target.Resize(m.w, m.h)
	m.target.Clear()
	if len(m.lights) == 0 {
		m.drawn = 0
		m.last = 0
		return nil
	}
	prog0, ok := shader.Get("light2d")
	if !ok {
		m.fails++
		return ErrNoShader
	}
	prog, err := prog0.Program()
	if err != nil {
		m.fails++
		return err
	}
	b := m.target.Image().Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	vs := quad(w, h)
	is := []uint16{0, 1, 2, 1, 2, 3}
	// One uniform map for the whole frame, mutated per light: Merged builds a map
	// and three slices, and doing that 64 times a frame is 64× the garbage for
	// values that change by two floats (D-373).
	u := shader.Merged("light2d", nil)
	own := func(key string, n int) []float32 {
		v := make([]float32, n)
		u[key] = v
		return v
	}
	pos := own("LightPos", 2)
	scene := own("Scene", 2)
	col := own("Color", 3)
	scene[0], scene[1] = float32(m.sceneW), float32(m.sceneH)
	imgs := [4]*ebiten.Image{}
	if m.normals != nil && m.normalK > 0 {
		imgs[0] = m.normals
	}

	start := time.Now()
	painted := 0
	for _, l := range m.lights {
		if l.Radius <= 0 || l.Intensity <= 0 {
			continue
		}
		painted++
		pos[0], pos[1] = float32(l.X), float32(l.Y)
		col[0], col[1], col[2] = l.Color[0], l.Color[1], l.Color[2]
		u["Radius"] = float32(l.Radius)
		u["Intensity"] = l.Intensity
		u["Kind"] = float32(l.Kind)
		u["Angle"] = float32(l.Angle)
		u["Cone"] = float32(l.Cone)
		u["NormalMix"] = m.normalK
		u["Spec"] = m.spec
		m.target.Image().DrawTrianglesShader(vs, is, prog, &ebiten.DrawTrianglesShaderOptions{
			Images:   imgs,
			Uniforms: u,
			Blend:    render.BlendAdd,
		})
	}
	m.last = time.Since(start)
	m.drawn = painted
	m.lights = m.lights[:0]
	return nil
}

// quad is a full-image quad whose source coordinates are the image's own pixels,
// the same convention render.Chain uses.
func quad(w, h float32) []ebiten.Vertex {
	return []ebiten.Vertex{
		{DstX: 0, DstY: 0, SrcX: 0, SrcY: 0, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: w, DstY: 0, SrcX: w, SrcY: 0, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: 0, DstY: h, SrcX: 0, SrcY: h, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: w, DstY: h, SrcX: w, SrcY: h, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
	}
}
