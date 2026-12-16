// Package render draws sprites in a deterministic order: a layer first, then
// y position, then insertion order.
//
// It is deliberately immediate mode. Game code pushes sprites into the renderer
// during the Draw phase; the renderer sorts the whole frame at once and blits
// it. Sorting globally (instead of per module) is what makes two entities from
// different systems overlap correctly, and keeping it immediate means the ECS
// can arrive later without the renderer changing at all.
package render

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
)

// Sprite is a single quad to draw this frame.
//
// The zero value is a fully transparent, untextured quad and is skipped. Set
// Image and Pos at minimum.
type Sprite struct {
	// Name labels the sprite for debugging and frame snapshots. Empty is fine;
	// giving it a name is what lets an AI (or you) read a scene dump and know
	// which sprite is which without decoding image pointers.
	Name string
	// Image is the texture. Drawing many sprites from one image keeps them in
	// a single batch; Ebiten merges consecutive draws that share a texture.
	Image *ebiten.Image
	// Src selects a sub-rectangle of Image, in source pixels. The zero
	// rectangle means the whole image.
	Src image.Rectangle
	// Pos is the world position the sprite is anchored at.
	Pos core.Vec2
	// Origin is the pivot inside the source rectangle, in source pixels. It is
	// subtracted before scaling and rotation, so Origin={w/2,h/2} centres the
	// sprite on Pos.
	Origin core.Vec2
	// Scale multiplies the source size. The zero value means (1, 1).
	Scale core.Vec2
	// Rotation is clockwise in radians around Origin.
	Rotation float64
	// FlipX and FlipY mirror the sprite around Origin.
	FlipX, FlipY bool
	// Color tints the sprite. The zero value is the identity.
	Color ebiten.ColorScale
	// Layer sorts before Y: a lower layer always draws underneath, regardless
	// of position. Use it for ground decals and overhead UI attached to a
	// level, and leave it at 0 for things that should sort by depth.
	Layer int
	// SortY is the depth key inside the layer. For anything that stands on the
	// ground, set it to the bottom edge of the feet: a sprite whose feet are
	// lower on screen is nearer the viewer and draws in front.
	SortY float64
	// Shader names a registered pkg/shader program to draw through. Empty means
	// the ordinary blit, which is also the path taken when the name is unknown or
	// the program fails to compile — a bad effect must not erase the sprite.
	Shader string
	// Uniforms overrides the shader's defaults for this sprite only. Values are
	// the same types shader.Set accepts (see its doc); the renderer normalises
	// them for the device.
	Uniforms map[string]any
}

// size returns the source rectangle in pixels.
func (s *Sprite) size() (w, h float64) {
	src := s.Src
	if src.Empty() {
		if s.Image == nil {
			return 0, 0
		}
		b := s.Image.Bounds()
		return float64(b.Dx()), float64(b.Dy())
	}
	return float64(src.Dx()), float64(src.Dy())
}

// scale returns the effective scale, with the zero value meaning one.
func (s *Sprite) scale() (sx, sy float64) {
	sx, sy = s.Scale.X, s.Scale.Y
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	return sx, sy
}

// Bounds returns the world-space axis-aligned bounding box of the sprite,
// accounting for scale, flip and rotation. The renderer culls with it and the
// debug draw layer visualises it.
func (s *Sprite) Bounds() core.Rect {
	w, h := s.size()
	sx, sy := s.scale()
	if s.FlipX {
		sx = -sx
	}
	if s.FlipY {
		sy = -sy
	}

	ox, oy := s.Origin.X, s.Origin.Y

	if s.Rotation == 0 {
		// Fast path: the quad stays axis aligned. Flip moves the far corner to
		// the other side of the anchor.
		x0, x1 := -ox*sx, (w-ox)*sx
		y0, y1 := -oy*sy, (h-oy)*sy
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		return core.Rect{X: s.Pos.X + x0, Y: s.Pos.Y + y0, W: x1 - x0, H: y1 - y0}
	}

	sin, cos := math.Sincos(s.Rotation)
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, c := range [4][2]float64{{0, 0}, {w, 0}, {0, h}, {w, h}} {
		lx := (c[0] - ox) * sx
		ly := (c[1] - oy) * sy
		x := lx*cos - ly*sin
		y := lx*sin + ly*cos
		minX, minY = math.Min(minX, x), math.Min(minY, y)
		maxX, maxY = math.Max(maxX, x), math.Max(maxY, y)
	}
	return core.Rect{
		X: s.Pos.X + minX, Y: s.Pos.Y + minY,
		W: maxX - minX, H: maxY - minY,
	}
}

// less is the draw-order predicate: layer, then depth, then nothing (the sort
// is stable, so equal keys keep the order the game pushed them in).
func (s *Sprite) less(o *Sprite) bool {
	if s.Layer != o.Layer {
		return s.Layer < o.Layer
	}
	return s.SortY < o.SortY
}

// texture returns the image region to draw.
func (s *Sprite) texture() *ebiten.Image {
	if s.Image == nil {
		return nil
	}
	if s.Src.Empty() {
		return s.Image
	}
	if sub, ok := s.Image.SubImage(s.Src).(*ebiten.Image); ok {
		return sub
	}
	return s.Image
}
