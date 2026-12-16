// Package parallax draws layered backgrounds that move at different speeds.
//
// A parallax background is the cheapest way to make a flat 2D world feel deep:
// the far mountains scroll at a tenth of the camera speed, the near bushes at
// half. The only real decision is what "speed" is measured against, so this
// package defines Factor as a fraction of camera movement — 0 pins a layer to the
// screen (sky, HUD-style fog), 1 moves it with the world (a foreground fence).
//
// The offset math is exported on its own (Offset) so it can be tested, and so a
// game can reuse the same rule for non-image layers such as fog or particles.
package parallax

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// Layer is one scrolling strip.
type Layer struct {
	// Image is the texture. A nil image draws nothing and is skipped, which lets
	// a game declare the layer list in a table and fill textures as they load.
	Image *ebiten.Image
	// Factor is how much camera movement the layer follows: 0 is a fixed
	// backdrop, 1 moves in lockstep with the world, 0.2 is a distant hill.
	Factor float64
	// Y is the top edge in screen pixels (logical pixels, not window pixels).
	Y float64
	// Scale multiplies the image size; 1 uses the texture as-is.
	Scale float64
	// RepeatX tiles the image horizontally so a short strip fills a wide screen.
	RepeatX bool
	// RepeatY tiles vertically, for a tall gradient behind a vertical level.
	RepeatY bool
	// Alpha is the layer opacity, 0..1. Zero is treated as "fully opaque" so a
	// zero-valued Layer still draws — the common struct-literal default.
	Alpha float64
	// Tint multiplies the texture; nil means no tint.
	Tint color.Color
	// ParallaxY follows vertical camera movement with the same Factor. Off by
	// default: most 2D games scroll horizontally only.
	ParallaxY bool
}

// System is an ordered stack of layers, drawn back to front.
type System struct {
	layers []Layer
}

// New returns an empty system.
func New() *System { return &System{} }

// Add appends a layer at the back of the stack and returns the system for
// chaining.
func (s *System) Add(l Layer) *System {
	s.layers = append(s.layers, l)
	return s
}

// Len is the number of layers.
func (s *System) Len() int { return len(s.layers) }

// Layers returns a copy of the stack, so a debug panel can inspect it without
// being able to mutate the draw order.
func (s *System) Layers() []Layer { return append([]Layer(nil), s.layers...) }

// Offset is how far a layer of the given factor should be shifted for a camera at
// camPos. Negative and positive camera positions both work: the rule is purely
// multiplicative.
func Offset(camPos, factor float64) float64 { return -camPos * factor }

// wrap reduces v into [0, period) so a repeating layer can be drawn from a single
// origin. period <= 0 disables the wrap.
func wrap(v, period float64) float64 {
	if period <= 0 {
		return v
	}
	v = math.Mod(v, period)
	if v > 0 {
		v -= period
	}
	return v
}

// Draw paints every layer into dst. camX/camY are the camera centre in world
// units, viewW/viewH the logical screen size.
func (s *System) Draw(dst *ebiten.Image, camX, camY float64, viewW, viewH int) {
	if dst == nil {
		return
	}
	for i := range s.layers {
		l := &s.layers[i]
		if l.Image == nil {
			continue
		}
		scale := l.Scale
		if scale <= 0 {
			scale = 1
		}
		w := float64(l.Image.Bounds().Dx()) * scale
		h := float64(l.Image.Bounds().Dy()) * scale
		if w <= 0 || h <= 0 {
			continue
		}

		// A repeating layer is drawn starting one period to the left of its
		// wrapped offset, so the seam is always off-screen.
		dx := Offset(camX, l.Factor)
		if l.RepeatX {
			dx = wrap(dx, w)
		}
		dy := l.Y
		if l.ParallaxY {
			dy += Offset(camY, l.Factor)
		}
		if l.RepeatY {
			dy = wrap(dy, h)
		}

		x0, y0 := dx, dy
		if l.RepeatX {
			x0 -= w
		}
		if l.RepeatY {
			y0 -= h
		}

		// Each tile gets its own options: a GeoM accumulates, so reusing one and
		// translating it per tile would walk the tiles off to the left.
		base := &ebiten.DrawImageOptions{}
		if l.Tint != nil {
			r, g, b, a := l.Tint.RGBA()
			base.ColorScale.Scale(float32(r)/0xffff, float32(g)/0xffff, float32(b)/0xffff, float32(a)/0xffff)
		}
		base.ColorScale.ScaleAlpha(alphaOf(l.Alpha))
		base.GeoM.Scale(scale, scale)

		// A layer whose tile size lands on whole pixels is snapped to them: a hill
		// silhouette drawn at x = 37.4 would otherwise straddle two columns, and
		// the blend makes it crawl as the camera creeps. When a layer is scaled
		// fractionally the tiles themselves are off the grid, so snapping the
		// origins would only add uneven spacing.
		snap := nearlyInt(w) && nearlyInt(h)

		for _, t := range tiles(w, h, viewW, viewH, x0, y0, l.RepeatX, l.RepeatY, snap) {
			opts := *base
			opts.GeoM.Translate(t[0], t[1])
			dst.DrawImage(l.Image, &opts)
		}
	}
}

// tiles is the placement list for one layer: the origins of every copy that can
// touch the screen. It is pure, so the tiling rule is testable without a GPU —
// the draw call it feeds is the only part that needs one.
//
// x0/y0 are the first origin (already one period up-left of the wrap point when
// repeating). snap rounds each origin to the pixel grid.
func tiles(w, h float64, viewW, viewH int, x0, y0 float64, repeatX, repeatY, snap bool) [][2]float64 {
	if w <= 0 || h <= 0 {
		return nil
	}
	var out [][2]float64
	for y := y0; y < float64(viewH); y += h {
		for x := x0; x < float64(viewW); x += w {
			px, py := x, y
			if snap {
				px, py = math.Round(px), math.Round(py)
			}
			out = append(out, [2]float64{px, py})
			if !repeatX {
				break
			}
		}
		if !repeatY {
			break
		}
	}
	return out
}

// nearlyInt reports whether v is on the pixel grid.
func nearlyInt(v float64) bool { return math.Abs(v-math.Round(v)) < 1e-9 }

// alphaOf maps 0 to 1: a zero Alpha means "unset", because the honest default for
// a background layer is visible.
func alphaOf(a float64) float32 {
	if a <= 0 {
		return 1
	}
	if a > 1 {
		return 1
	}
	return float32(a)
}
