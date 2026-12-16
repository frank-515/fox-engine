package render

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/shader"
)

// Target is an offscreen image at a fixed size: the thing a post-process chain
// reads from and writes to.
//
// It owns its image and frees the old one on Resize. That is the whole reason
// this type exists instead of a bare *ebiten.Image: an offscreen target resized
// every frame (a window drag) leaks a full-screen texture per frame if nothing
// deallocates, and on a 4K display that is 33 MB per resize.
type Target struct {
	w, h int
	img  *ebiten.Image
	// allocs counts how many times a device image was created. A chain that
	// reuses its targets reports the same number every frame; a chain that does
	// not reports one per pass per frame, which is the leak made visible.
	allocs int
}

// NewTarget allocates a target at w x h.
func NewTarget(w, h int) *Target {
	t := &Target{}
	t.Resize(w, h)
	return t
}

// Size returns the target's pixel size.
func (t *Target) Size() (int, int) { return t.w, t.h }

// Bounds returns the target's rectangle, origin at zero.
func (t *Target) Bounds() image.Rectangle { return image.Rect(0, 0, t.w, t.h) }

// Image returns the underlying image. It is nil only for a zero-sized target.
func (t *Target) Image() *ebiten.Image { return t.img }

// Allocs reports how many device images this target has created.
func (t *Target) Allocs() int { return t.allocs }

// Resize changes the size, reallocating only when it actually changed. It
// reports whether a new image was created.
func (t *Target) Resize(w, h int) bool {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if t.img != nil && t.w == w && t.h == h {
		return false
	}
	if t.img != nil {
		// Deallocate, not just drop the reference: the device memory is not Go
		// heap and the collector will not reclaim it promptly.
		t.img.Deallocate()
		t.img = nil
	}
	t.w, t.h = w, h
	t.img = ebiten.NewImage(w, h)
	t.allocs++
	return true
}

// Clear resets the target to transparent black.
func (t *Target) Clear() {
	if t.img != nil {
		t.img.Clear()
	}
}

// DrawTo draws the target into dst. A nil op is a plain, unscaled blit.
func (t *Target) DrawTo(dst *ebiten.Image, op *ebiten.DrawImageOptions) {
	if t.img == nil || dst == nil {
		return
	}
	if op == nil {
		op = &ebiten.DrawImageOptions{}
	}
	dst.DrawImage(t.img, op)
}

// Release frees the device image. The target is unusable afterwards until the
// next Resize.
func (t *Target) Release() {
	if t.img != nil {
		t.img.Deallocate()
		t.img = nil
	}
	t.w, t.h = 0, 0
}

// Pass is one full-screen shader pass.
type Pass struct {
	// Shader is a registered name in pkg/shader.
	Shader string
	// Uniforms override that shader's defaults for this pass.
	Uniforms map[string]any
	// Half runs the pass at half the size on both axes. Bloom is the case: a
	// blur at full resolution costs four times the pixels for a difference
	// nobody can see behind the source image.
	Half bool
	// Additive adds the pass's output onto the destination instead of replacing
	// it. The final bloom composite uses it. The zero value is source-over
	// inside the chain, which is what a filter wants.
	Additive bool
}

// Chain is an ordered list of passes over a source image.
//
// It ping-pongs between two internal targets and draws the last result into the
// destination. It does not sort or infer order: the list is the order, because
// "bright → blur → blur → add" is a decision, not something a graph should
// discover.
type Chain struct {
	Passes []Pass

	pool [2]*Target
	// Fails counts passes that could not be drawn (unknown shader, compile
	// error). A chain with a failing pass still produces the previous image,
	// which is better than a black frame.
	Fails int
}

// Add appends a pass and returns the chain, for a literal chain in one
// expression.
func (c *Chain) Add(p Pass) *Chain {
	c.Passes = append(c.Passes, p)
	return c
}

// Allocs reports how many device images the chain's two targets have created.
// A steady state is two; anything growing is a per-frame allocation.
func (c *Chain) Allocs() int { return c.pool[0].Allocs() + c.pool[1].Allocs() }

// Release frees both internal targets.
func (c *Chain) Release() {
	for i := range c.pool {
		if c.pool[i] != nil {
			c.pool[i].Release()
		}
	}
}

// Apply runs the chain over src and draws the result into dst.
//
// src size may differ from w x h; the first pass samples the whole source into
// the pass's output size, which is how a half-resolution first pass is a
// downsample. dst receives the result scaled to w x h, so a caller can chain at
// any internal resolution and still cover the screen.
func (c *Chain) Apply(dst *ebiten.Image, src *ebiten.Image, w, h int) {
	if dst == nil || src == nil || w < 1 || h < 1 {
		return
	}
	c.Fails = 0
	cur := src
	curW, curH := src.Bounds().Dx(), src.Bounds().Dy()

	// ping indexes the target to write into next.
	ping := 0
	for _, p := range c.Passes {
		pw, ph := w, h
		if p.Half {
			pw, ph = maxInt(1, w/2), maxInt(1, h/2)
		}
		if c.pool[ping] == nil {
			c.pool[ping] = NewTarget(pw, ph)
		}
		out := c.pool[ping]
		out.Resize(pw, ph)
		out.Clear()
		blend := ebiten.BlendSourceOver
		if p.Additive {
			blend = BlendAdd
		}
		if !c.pass(out.img, cur, curW, curH, p.Shader, p.Uniforms, blend) {
			c.Fails++
			// Leave `cur` alone: the next pass reads the last good image.
			continue
		}
		cur, curW, curH = out.img, pw, ph
		ping ^= 1
	}

	// Draw the final image to dst. Scale it to the destination so a half-size
	// chain still covers the screen.
	op := &ebiten.DrawImageOptions{}
	if curW != w || curH != h {
		op.GeoM.Scale(float64(w)/float64(curW), float64(h)/float64(curH))
	}
	dst.DrawImage(cur, op)
}

// pass runs one full-screen quad through a shader.
func (c *Chain) pass(dst, src *ebiten.Image, sw, sh int, name string, uniforms map[string]any, blend ebiten.Blend) bool {
	prog0, ok := shader.Get(name)
	if !ok {
		return false
	}
	prog, err := prog0.Program()
	if err != nil {
		return false
	}
	b := dst.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	vs := []ebiten.Vertex{
		{DstX: 0, DstY: 0, SrcX: 0, SrcY: 0, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: w, DstY: 0, SrcX: float32(sw), SrcY: 0, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: 0, DstY: h, SrcX: 0, SrcY: float32(sh), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
		{DstX: w, DstY: h, SrcX: float32(sw), SrcY: float32(sh), ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1},
	}
	is := []uint16{0, 1, 2, 1, 2, 3}
	u := shader.Merged(name, uniforms)
	dst.DrawTrianglesShader(vs, is, prog, &ebiten.DrawTrianglesShaderOptions{
		Images:   [4]*ebiten.Image{src},
		Uniforms: u,
		Blend:    blend,
	})
	return true
}

// BlendAdd is an additive blend: dst = src + dst, alpha included. It is what a
// glow wants, and what Ebiten's default source-over cannot express.
var BlendAdd = ebiten.Blend{
	BlendFactorSourceRGB:        ebiten.BlendFactorOne,
	BlendFactorDestinationRGB:   ebiten.BlendFactorOne,
	BlendOperationRGB:           ebiten.BlendOperationAdd,
	BlendFactorSourceAlpha:      ebiten.BlendFactorOne,
	BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
	BlendOperationAlpha:         ebiten.BlendOperationAdd,
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Bloom is the standard glow chain: threshold, two half-resolution blurs, then
// additive composite back onto the result. It is a function rather than a preset
// struct so a caller can still tweak the numbers.
//
// The composite pass is the only additive one; the first four replace. A chain
// that added all five would multiply by the size of the list.
func Bloom(threshold, radius float32) *Chain {
	c := &Chain{}
	return c.Add(Pass{
		Shader:   "bright",
		Uniforms: map[string]any{"Threshold": threshold},
		Half:     true,
	}).Add(Pass{
		Shader:   "blur",
		Uniforms: map[string]any{"Dir": []float32{1, 0}, "Radius": radius},
		Half:     true,
	}).Add(Pass{
		Shader:   "blur",
		Uniforms: map[string]any{"Dir": []float32{0, 1}, "Radius": radius},
		Half:     true,
	}).Add(Pass{
		Shader:   "blur",
		Uniforms: map[string]any{"Dir": []float32{1, 0}, "Radius": radius},
		Half:     true,
	}).Add(Pass{
		Shader:   "blur",
		Uniforms: map[string]any{"Dir": []float32{0, 1}, "Radius": radius},
		Half:     true,
	})
}

// Full passes are the ones that keep the picture: they take the source and
// return a filtered version of it at the same size. Bloom and friends above are
// half-resolution and cannot be the only pass in a chain.
func Full(name string, uniforms map[string]any) Pass {
	return Pass{Shader: name, Uniforms: uniforms}
}
