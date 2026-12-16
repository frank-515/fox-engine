package game

// The world's post-process step: the shooter draws into an offscreen target,
// that target goes through a small chain (a radial field-of-view mask centred on
// the fox, then a light vignette), and the result is what the player sees.
//
// R6 put the 2D lighting here rather than in the renderer: the lamp is a light
// map multiplied over the finished world, before the chain, and the HUD is drawn
// after the composite so the score is never dimmed by the dark.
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
	"github.com/frank-515/fox-engine/pkg/light"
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

	// Lights multiplies the world by a light map with a lamp on the fox. Off
	// means no composite at all, so the same old baseline stays green (D-376).
	Lights bool

	// Ambient is the brightness the world keeps away from any lamp.
	Ambient float32

	// lit is the third image in the pipeline: world → lit → chain → screen. The
	// composite cannot read and write the same image, and the chain must be able
	// to take the lit picture as its source.
	lit  *render.Target
	lmap *light.Map

	// Frames counts composites, for the F3 panel.
	Frames int
	// LightFails counts composites that could not get a program. A lit picture
	// that silently stops being lit is the bug this number exists to catch.
	LightFails int
}

// newPost builds the chain. Radius and Softness are in halves of the longer
// side of the canvas (the unit the radial shader uses): 0.85 keeps roughly the
// middle two thirds of a 16:9 screen readable.
func newPost(g *game, w, h int, vision, lights bool) *postModule {
	p := &postModule{
		g:      g,
		target: render.NewTarget(w, h),
		w:      w, h: h,
		Vision:  vision,
		Lights:  lights,
		Ambient: 0.50,
		chain:   &render.Chain{},
	}
	if lights {
		// Half resolution: a falloff has no detail worth full size, and the map is
		// one texture sampled per pixel by the composite either way (D-373).
		p.lit = render.NewTarget(w, h)
		p.lmap = light.NewMap(maxInt(1, w/2), maxInt(1, h/2), w, h)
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
	if p.g == nil || p.g.player == nil {
		return
	}
	pos := p.g.drawPos()
	mid := p.g.cam.WorldToScreen(core.V(pos.X+foxSize/2, pos.Y+foxSize/2))
	if p.Lights && p.lmap != nil {
		p.lamp(mid)
	}
	if !p.Vision {
		return
	}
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

// lamp queues this frame's lights and paints the map. The warm light rides the
// fox, which is what makes the shooter read as a torch and not as a fog; the cold
// fill is fixed at a screen corner so the map has two colours in it and an
// obvious place to look when it is wrong.
func (p *postModule) lamp(mid core.Vec2) {
	p.lmap.Clear()
	p.lmap.Add(light.Light{
		Kind: light.Point, X: mid.X, Y: mid.Y, Radius: 112, Intensity: 1.35,
		Color: [3]float32{1, 0.78, 0.50},
	})
	p.lmap.Add(light.Light{
		Kind: light.Point, X: 56, Y: 34, Radius: 110, Intensity: 0.95,
		Color: [3]float32{0.38, 0.55, 1.0},
	})
	if err := p.lmap.Draw(); err != nil {
		p.LightFails++
	}
}

// Draw composites the target to the screen.
func (p *postModule) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if dst == nil {
		return
	}
	p.target.Resize(p.w, p.h)
	src := p.target.Image()
	if p.Lights && p.lmap != nil && p.lit != nil {
		p.lit.Resize(p.w, p.h)
		if err := light.Composite(p.lit.Image(), src, p.lmap.Image(), p.Ambient); err == nil {
			src = p.lit.Image()
		} else {
			p.LightFails++
		}
	}
	p.chain.Apply(dst, src, p.w, p.h)
	p.Frames++
}

// LightLines is the F3 light block: how many lights, how long the pass took, and
// whether any of it failed. The cost is the submission time of the pass, which is
// the number that moves when someone adds a light too many.
func (p *postModule) LightLines() []string {
	mode := "off"
	if p.Lights {
		mode = "on"
	}
	if p.lmap == nil {
		return []string{fmt.Sprintf("light %s", mode)}
	}
	mw, mh := p.lmap.Size()
	return []string{fmt.Sprintf("light %s  map %dx%d  ambient %.2f", mode, mw, mh, p.Ambient),
		fmt.Sprintf("lights %d  drawn %d  cost %s  fails %d", p.lmap.Count(), p.lmap.Drawn(), p.lmap.Cost(), p.LightFails+p.lmap.Fails())}
}

// Close frees the light images. The targets are cheap to drop with the world, but
// the map owns an image per resize and the demos rebuild worlds.
func (p *postModule) Close() {
	if p.lmap != nil {
		p.lmap.Release()
	}
	if p.lit != nil {
		p.lit.Release()
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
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
