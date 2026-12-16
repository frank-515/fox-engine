// Package camera provides the 2D camera the renderer draws through: a world
// point shown at the centre of the canvas, a zoom, optional level bounds,
// smooth follow, and screen shake.
//
// The camera knows nothing about Ebiten's game loop or about modules. It is
// driven by calling Update with a delta time, which makes it trivial to test
// and lets a game own it instead of hiding it behind a service locator.
package camera

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank515/fox-engine/pkg/core"
)

// DefaultSmoothTime is the follow half-life in seconds: after this long the
// camera has closed half the remaining distance to its target. 80 ms keeps the
// motion visible without feeling laggy.
const DefaultSmoothTime = 0.08

// ShakeFrequency is how fast the shake oscillates, in hertz.
const ShakeFrequency = 26.0

// Camera maps world space onto the logical canvas.
//
// The zero value is not usable; call New. Fields are exported on purpose: game
// code tweaks Zoom or Bounds directly instead of going through setters, and the
// geometry is recomputed on demand every frame.
type Camera struct {
	// Pos is the world point that lands at the centre of the canvas.
	Pos core.Vec2
	// Zoom is the magnification. 1 means one world pixel per canvas pixel.
	Zoom float64
	// ViewW and ViewH are the canvas size in pixels (the logical resolution).
	ViewW, ViewH int
	// Bounds limits Pos so the camera never shows outside the level. An empty
	// rect disables clamping.
	Bounds core.Rect
	// Follow makes Update steer Pos toward Target.
	Follow bool
	// Target is the world point the camera should centre on.
	Target core.Vec2
	// SmoothTime is the follow half-life in seconds. Zero snaps instantly.
	SmoothTime float64

	shakeAmp  float64
	shakeDur  float64
	shakeAge  float64
	shakeOff  core.Vec2
	lastDelta float64
}

// New creates a camera for a canvas of the given logical size.
func New(viewW, viewH int) *Camera {
	return &Camera{Zoom: 1, ViewW: viewW, ViewH: viewH, SmoothTime: DefaultSmoothTime}
}

// SetViewport updates the canvas size after a resolution change.
func (c *Camera) SetViewport(w, h int) {
	c.ViewW, c.ViewH = w, h
}

// ZoomOrOne returns the zoom, treating a non-positive value as 1 so a
// half-configured camera cannot produce a degenerate matrix.
func (c *Camera) ZoomOrOne() float64 {
	if c.Zoom <= 0 {
		return 1
	}
	return c.Zoom
}

// ViewSize returns the visible world size in world units.
func (c *Camera) ViewSize() (w, h float64) {
	z := c.ZoomOrOne()
	return float64(c.ViewW) / z, float64(c.ViewH) / z
}

// ViewRect returns the world rectangle currently visible, ignoring shake.
//
// Culling uses this and pads it a little, so the shake offset (a few pixels at
// most) can never pop a sprite at the screen edge.
func (c *Camera) ViewRect() core.Rect {
	w, h := c.ViewSize()
	return core.Rect{X: c.Pos.X - w/2, Y: c.Pos.Y - h/2, W: w, H: h}
}

// GeoM returns the world-to-canvas matrix: translate to the origin, zoom, then
// move to the centre of the canvas. Shake is folded into the position.
func (c *Camera) GeoM() ebiten.GeoM {
	z := c.ZoomOrOne()
	p := c.Pos.Add(c.shakeOff)

	var m ebiten.GeoM
	m.Translate(-p.X, -p.Y)
	m.Scale(z, z)
	m.Translate(float64(c.ViewW)/2, float64(c.ViewH)/2)
	return m
}

// ScreenToWorld converts a canvas position (for example the mouse) to world
// space. Shake is ignored so picking does not jitter along with the picture.
func (c *Camera) ScreenToWorld(p core.Vec2) core.Vec2 {
	z := c.ZoomOrOne()
	return core.Vec2{
		X: (p.X-float64(c.ViewW)/2)/z + c.Pos.X,
		Y: (p.Y-float64(c.ViewH)/2)/z + c.Pos.Y,
	}
}

// WorldToScreen converts a world position to canvas space.
func (c *Camera) WorldToScreen(p core.Vec2) core.Vec2 {
	var m = c.GeoM()
	x, y := m.Apply(p.X, p.Y)
	return core.Vec2{X: x, Y: y}
}

// Snap centres the camera on p immediately, clamping to bounds.
func (c *Camera) Snap(p core.Vec2) {
	c.Pos = p
	if c.Follow {
		c.Target = p
	}
	c.clamp()
}

// Shake starts a screen shake. A running shake is replaced, not stacked, which
// keeps rapid hits from turning the screen into noise.
func (c *Camera) Shake(amplitude, duration float64) {
	if amplitude <= 0 || duration <= 0 {
		return
	}
	if c.shakeDur > 0 && amplitude < c.shakeAmp*(1-c.shakeAge/c.shakeDur) {
		// Keep the stronger of the two rather than restarting weaker.
		return
	}
	c.shakeAmp = amplitude
	c.shakeDur = duration
	c.shakeAge = 0
}

// Update advances smoothing and shake. Call it once per frame from Update, not
// from FixedUpdate: this is presentation, it may follow the real clock.
func (c *Camera) Update(dt float64) {
	if dt <= 0 {
		return
	}
	if c.Follow {
		if c.SmoothTime > 0 {
			// Half-life smoothing is frame-rate independent: a stutter closes
			// the same fraction of the gap it would have over two smaller ones.
			k := 1 - math.Pow(0.5, dt/c.SmoothTime)
			c.Pos = c.Pos.Lerp(c.Target, k)
		} else {
			c.Pos = c.Target
		}
	}
	c.updateShake(dt)
	c.clamp()
	c.lastDelta = dt
}

// DefaultShakeOffset returns the offset a camera would have at the given age of
// a shake with the given amplitude and duration. Exposed for tests and for
// tools that want to preview the curve.
func DefaultShakeOffset(amplitude, duration, age float64) core.Vec2 {
	if duration <= 0 || age < 0 || age >= duration {
		return core.Vec2{}
	}
	// Linear decay: the first frame is the loudest, then it fades out.
	env := amplitude * (1 - age/duration)
	w := 2 * math.Pi * ShakeFrequency * age
	return core.Vec2{X: env * math.Sin(w), Y: env * math.Cos(w*1.31+1.7)}
}

func (c *Camera) updateShake(dt float64) {
	if c.shakeDur <= 0 {
		c.shakeOff = core.Vec2{}
		return
	}
	c.shakeAge += dt
	if c.shakeAge >= c.shakeDur {
		c.shakeAmp, c.shakeDur, c.shakeAge = 0, 0, 0
		c.shakeOff = core.Vec2{}
		return
	}
	c.shakeOff = DefaultShakeOffset(c.shakeAmp, c.shakeDur, c.shakeAge)
}

// clamp keeps the view inside Bounds. If the view is larger than the bounds on
// an axis, the camera centres on that axis instead of fighting the edges.
func (c *Camera) clamp() {
	if c.Bounds.Empty() {
		return
	}
	w, h := c.ViewSize()

	if w >= c.Bounds.W {
		c.Pos.X = c.Bounds.X + c.Bounds.W/2
	} else {
		c.Pos.X = math.Min(math.Max(c.Pos.X, c.Bounds.X+w/2), c.Bounds.Right()-w/2)
	}
	if h >= c.Bounds.H {
		c.Pos.Y = c.Bounds.Y + c.Bounds.H/2
	} else {
		c.Pos.Y = math.Min(math.Max(c.Pos.Y, c.Bounds.Y+h/2), c.Bounds.Bottom()-h/2)
	}
}
