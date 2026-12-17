package render

import (
	"errors"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/shader"
)

// Priority places the renderer after gameplay pushes (which run at low
// priorities) and before HUD, debug drawing and the overlay.
const Priority = 500

// CullPadding is how far outside the view sprites are still drawn. A few pixels
// of slack absorb screen shake and sub-pixel sprite sizes without letting a
// real pop-in through.
const CullPadding = 4.0

// errNoShader is the unknown-name case of the shader lookup.
var errNoShader = errors.New("render: shader not registered")

// Renderer is the sprite renderer module.
//
// Usage: one renderer per game, constructed with the camera, added to the
// engine, and fed with Push from any module whose Draw runs at a lower
// priority. The renderer sorts and blits everything at the end of the frame.
type Renderer struct {
	cam core.Transform
	q   Queue

	// Snap rounds each sprite's final device position to whole pixels when the
	// camera is a plain translation. Without it a smoothly following camera puts
	// every edge on a fractional pixel, and Ebiten's filtering spreads one
	// sprite edge over two columns: a ground tile then shimmers as the camera
	// creeps, and the seam between two tiles opens and closes. Rounding the
	// translation is what makes pixel art sit still.
	//
	// On by default. Turn it off for a camera that rotates, zooms fractionally
	// or projects isometrically, where snapping would make motion stutter
	// instead of smoothing it.
	Snap bool

	// Filter is how a sprite is sampled when it is blitted. Nearest by default —
	// the pixel-art contract — and the single knob a non-pixel game turns to
	// linear, together with Snap = false, so a rotating or fractional-scale
	// sprite has no stair-stepped edges.
	Filter ebiten.Filter

	// TrackLastFrame keeps a plain-data copy of the last frame so tools can
	// inspect what was drawn and what was culled. Off by default: it costs an
	// allocation per frame and no game needs it at runtime.
	TrackLastFrame bool

	// Target, when set, receives the frame instead of dst. It is how a game runs
	// the world through a post-process chain: draw the world into a Target, then
	// composite that target to the screen with render.Chain. Nil means "draw
	// straight to the screen", the path every demo used before R5 took it.
	Target *ebiten.Image

	last []SpriteInfo

	// Queued, Drawn and Culled describe the last frame. They feed the HUD, the
	// debug overlay, and are the numbers the performance budget is measured
	// against. Queued is kept because the queue itself is empty again by the
	// time any later module asks.
	Queued, Drawn, Culled int

	// Shaded counts the sprites that went through a shader this frame, and
	// ShaderFallback the ones that asked for one but were drawn plain. A nonzero
	// fallback is the number that turns "my effect does nothing" into a bug report
	// with a name in it.
	Shaded, ShaderFallback int
}

// New creates a renderer that draws through cam. cam may be nil, in which case
// world space and canvas space are the same (useful for menu screens).
func New(cam core.Transform) *Renderer {
	return &Renderer{cam: cam, Snap: true, Filter: ebiten.FilterNearest}
}

// Name implements engine.Module.
func (r *Renderer) Name() string { return "render.sprite" }

// Priority implements engine.Module.
func (r *Renderer) Priority() int { return Priority }

// Camera returns the transform the renderer draws through.
func (r *Renderer) Camera() core.Transform { return r.cam }

// SetCamera swaps the transform, for a level transition or a cutscene.
func (r *Renderer) SetCamera(cam core.Transform) { r.cam = cam }

// Push queues a sprite for this frame.
func (r *Renderer) Push(s Sprite) { r.q.Push(s) }

// Len returns the number of queued sprites.
func (r *Renderer) Len() int { return r.q.Len() }

// Clear drops everything queued, for a hard scene switch.
func (r *Renderer) Clear() { r.q.Reset() }

// Draw sorts the frame, culls what the camera cannot see and blits the rest.
func (r *Renderer) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if dst == nil {
		return
	}
	if r.Target != nil {
		dst = r.Target
	}
	items := r.q.Sorted()
	r.Queued, r.Drawn, r.Culled, r.Shaded, r.ShaderFallback = len(items), 0, 0, 0, 0
	if r.TrackLastFrame {
		r.last = r.last[:0]
	}

	var camM ebiten.GeoM
	hasCam := r.cam != nil
	if hasCam {
		camM = r.cam.GeoM()
	}
	view := core.Rect{}
	if hasCam {
		view = r.cam.ViewRect().Expand(CullPadding)
	}

	// A sheared camera (isometric, rotated) cannot draw sprites through its
	// matrix without tipping them over. If it offers a projector, ask whether
	// sprites should stand upright instead.
	billboard := false
	var proj core.Projector
	if hasCam {
		if p, ok := r.cam.(core.Projector); ok && p.Billboards() {
			proj, billboard = p, true
		}
	}

	for i := range items {
		s := &items[i]
		tex := s.texture()
		if tex == nil {
			continue
		}
		if hasCam && !s.Bounds().Intersects(view) {
			r.Culled++
			if r.TrackLastFrame {
				r.record(s, screenRectOfWorld(camM, s.Bounds()), true)
			}
			continue
		}

		sx, sy := s.scale()
		if s.FlipX {
			sx = -sx
		}
		if s.FlipY {
			sy = -sy
		}

		op := &ebiten.DrawImageOptions{ColorScale: s.Color, Filter: r.Filter}
		// Anchor at the pivot, mirror/scale, rotate, then move into the world.
		op.GeoM.Translate(-s.Origin.X, -s.Origin.Y)
		op.GeoM.Scale(sx, sy)
		if s.Rotation != 0 {
			op.GeoM.Rotate(s.Rotation)
		}
		if billboard {
			// The camera shears the world (isometric, or rotated). The sprite's
			// position goes through the projection, the sprite itself does not:
			// it is placed upright and scaled by the zoom only.
			op.GeoM.Concat(proj.WorldMatrix(s.Pos))
		} else {
			op.GeoM.Translate(s.Pos.X, s.Pos.Y)
			if hasCam {
				op.GeoM.Concat(camM)
			}
			if r.Snap {
				snapTranslation(&op.GeoM)
			}
		}
		if r.TrackLastFrame {
			// Recorded before the blit, from the very matrix the blit will use.
			r.record(s, screenRectOfTexture(op.GeoM, tex.Bounds()), false)
		}
		if s.Shader != "" {
			if prog, err := compiled(s.Shader); err == nil {
				// The shader path samples the whole texture by absolute
				// coordinates, so it must be handed the whole texture rather than
				// the sub-image the plain path draws.
				if r.drawShader(dst, s, s.Image, &op.GeoM, prog) {
					r.Shaded++
					r.Drawn++
					continue
				}
			}
			// Unknown name, compile error, or a source rect outside the texture:
			// draw it plain and let the counter tell the story.
			r.ShaderFallback++
		}
		dst.DrawImage(tex, op)
		r.Drawn++
	}

	r.q.Reset()
}

// snapTranslation rounds the translation of a matrix whose linear part is the
// identity — a camera that only translates. Anything else (rotation, zoom,
// isometric squash) is left alone: rounding there turns smooth motion into
// judder and cannot fix the seams anyway.
func snapTranslation(m *ebiten.GeoM) {
	ox, oy := m.Apply(0, 0)
	xx, xy := m.Apply(1, 0)
	yx, yy := m.Apply(0, 1)

	const eps = 1e-9
	if math.Abs(xx-ox-1) > eps || math.Abs(xy-oy) > eps ||
		math.Abs(yx-ox) > eps || math.Abs(yy-oy-1) > eps {
		return
	}

	dx, dy := math.Round(ox)-ox, math.Round(oy)-oy
	if dx == 0 && dy == 0 {
		return
	}
	// GeoM methods append on the right, so this shifts the finished point rather
	// than the source: exactly what a pixel correction should do.
	m.Translate(dx, dy)
}

// record appends one sprite to the frame snapshot, in draw order.
func (r *Renderer) record(s *Sprite, screen [4]float64, culled bool) {
	b := s.Bounds()
	r.last = append(r.last, SpriteInfo{
		Name:   s.Name,
		Layer:  s.Layer,
		SortY:  s.SortY,
		Pos:    [2]float64{s.Pos.X, s.Pos.Y},
		Bounds: [4]float64{b.X, b.Y, b.W, b.H},
		Screen: screen,
		Culled: culled,
	})
}

// Snapshot returns the last recorded frame. It is empty unless TrackLastFrame
// was on while the frame was drawn.
func (r *Renderer) Snapshot() []SpriteInfo {
	out := make([]SpriteInfo, len(r.last))
	copy(out, r.last)
	return out
}

// compiled resolves a shader name to a program. A name nobody registered and a
// program that failed to build are the same answer here — draw it plain — which
// is why the renderer only needs "did this work".
func compiled(name string) (*ebiten.Shader, error) {
	sh, ok := shader.Get(name)
	if !ok {
		return nil, errNoShader
	}
	return sh.Program()
}
