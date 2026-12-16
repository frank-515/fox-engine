package game

// The world's post-process step: the shooter draws into an offscreen target,
// that target goes through a small chain (a radial field-of-view mask centred on
// the fox, then a light vignette), and the result is what the player sees.
//
// Before R5 the renderer drew straight to the screen, so a full-screen effect had
// nowhere to live. The split is the point of this file: world → target → chain →
// screen. The HUD and the menu still draw to the screen afterwards, because a
// vignette over the score is a bug, not a mood.

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/render"
)

// postPriority puts the composite right after the sprite renderer (500) and well
// before the HUD (700).
const postPriority = render.Priority + 1

type postModule struct {
	g      *game
	target *render.Target
	chain  *render.Chain
	w, h   int

	// Vision is the field-of-view mask. Off means the chain is still there but
	// empty, so the picture is the pre-R5 picture byte for byte — that is what
	// lets the old baseline stay green (D-368).
	Vision bool

	// Frames counts composites, for the F3 panel.
	Frames int
}

// newPost builds the chain. Radius and Softness are in halves of the longer
// side of the canvas (the unit the radial shader uses): 0.85 keeps roughly the
// middle two thirds of a 16:9 screen readable.
func newPost(g *game, w, h int, vision bool) *postModule {
	p := &postModule{
		g:      g,
		target: render.NewTarget(w, h),
		w:      w, h: h,
		Vision: vision,
		chain:  &render.Chain{},
	}
	if vision {
		// UV centre and height-relative radii: the same mask at any device scale
		// (see the radial shader's comment).
		p.chain.Add(render.Full("radial", map[string]any{
			"Center": []float32{0, 0}, "Radius": 0.85, "Softness": 0.35, "Floor": 0.45,
		}))
		p.chain.Add(render.Full("vignette", map[string]any{
			"Strength": 0.30, "Radius": 0.48,
		}))
	}
	return p
}

// Name implements engine.Module.
func (p *postModule) Name() string { return "topdown.post" }

// Priority implements engine.Module.
func (p *postModule) Priority() int { return postPriority }

// Update recentres the mask on the fox. It runs after the game's own Update
// (priority 10), so the position it reads is this frame's.
//
// Note the signature: engine.Updater is `Update(*Ctx)` with no error, and a
// method that returns one is silently not an Updater — the engine keeps drawing
// and never calls it. That cost an hour of staring at a mask that never moved.
func (p *postModule) Update(*engine.Ctx) {
	if !p.Vision || p.g == nil || p.g.player == nil {
		return
	}
	pos := p.g.drawPos()
	mid := p.g.cam.WorldToScreen(core.V(pos.X+foxSize/2, pos.Y+foxSize/2))
	// Offset from the canvas centre in half-longest-side units, the unit the
	// shader's own p uses. The camera lags the fox by a pixel or two, and a mask
	// that does not follow that lag reads as the light source detaching.
	w, h := float64(p.w), float64(p.h)
	long := w
	if h > long {
		long = h
	}
	off := []float32{float32((mid.X - w/2) / long * 2), float32((mid.Y - h/2) / long * 2)}
	for i := range p.chain.Passes {
		if p.chain.Passes[i].Shader == "radial" {
			p.chain.Passes[i].Uniforms["Center"] = off
		}
	}
}

// Draw composites the target to the screen.
func (p *postModule) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if dst == nil {
		return
	}
	p.target.Resize(p.w, p.h)
	p.chain.Apply(dst, p.target.Image(), p.w, p.h)
	p.Frames++
}

// Image is where the world must be drawn. The game asks for it every frame
// rather than caching it: a resize replaces the image.
func (p *postModule) Image() *ebiten.Image { return p.target.Image() }

// Lines is the F3 block: what the chain did, and whether anything failed. A
// silent post-process that draws nothing is the worst kind of graphics bug, so
// the failure count is on screen where the person writing the shader is looking.
func (p *postModule) Lines() []string {
	mode := "off"
	if p.Vision {
		mode = "vision"
	}
	s := fmt.Sprintf("post %s  passes %d  frames %d  fails %d", mode, len(p.chain.Passes), p.Frames, p.chain.Fails)
	return []string{s}
}
