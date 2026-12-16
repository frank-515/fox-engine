package render

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/shader"
)

// drawShader draws one sprite through a Kage shader instead of DrawImage.
//
// The quad is built from the same GeoM the ordinary path uses — origin, scale,
// flip, rotation, camera, snap — so a shader sprite sits exactly where the plain
// one would. What changes is only how the texels reach the screen.
//
// The source image passed to the shader is the whole texture, and the vertex
// source coordinates are absolute pixels inside it. That is deliberate: with a
// sub-image the device has its own idea of where the origin is, and the first
// shader that samples a neighbouring texel (outline, wave) would read from the
// wrong place on some drivers. Absolute coordinates mean `imageSrc0At(src)`
// addresses the same texel the ordinary blit would have drawn.
func (r *Renderer) drawShader(dst *ebiten.Image, s *Sprite, tex *ebiten.Image, m *ebiten.GeoM, prog *ebiten.Shader) bool {
	b := tex.Bounds()
	sx0, sy0 := float32(b.Min.X), float32(b.Min.Y)
	sx1, sy1 := float32(b.Max.X), float32(b.Max.Y)
	if !s.Src.Empty() {
		src := s.Src.Intersect(b)
		if src.Empty() {
			return false
		}
		sx0, sy0 = float32(src.Min.X), float32(src.Min.Y)
		sx1, sy1 = float32(src.Max.X), float32(src.Max.Y)
	}

	// The quad is the source rectangle's size, anchored at the pivot: exactly the
	// rectangle DrawImage would stamp, so the two paths cover the same pixels.
	w, h := float64(sx1-sx0), float64(sy1-sy0)
	x0, y0 := m.Apply(0, 0)
	x1, y1 := m.Apply(w, 0)
	x2, y2 := m.Apply(0, h)
	x3, y3 := m.Apply(w, h)

	c := s.Color
	vs := []ebiten.Vertex{
		{DstX: float32(x0), DstY: float32(y0), SrcX: sx0, SrcY: sy0, ColorR: c.R(), ColorG: c.G(), ColorB: c.B(), ColorA: c.A()},
		{DstX: float32(x1), DstY: float32(y1), SrcX: sx1, SrcY: sy0, ColorR: c.R(), ColorG: c.G(), ColorB: c.B(), ColorA: c.A()},
		{DstX: float32(x2), DstY: float32(y2), SrcX: sx0, SrcY: sy1, ColorR: c.R(), ColorG: c.G(), ColorB: c.B(), ColorA: c.A()},
		{DstX: float32(x3), DstY: float32(y3), SrcX: sx1, SrcY: sy1, ColorR: c.R(), ColorG: c.G(), ColorB: c.B(), ColorA: c.A()},
	}
	is := []uint16{0, 1, 2, 1, 2, 3}
	op := &ebiten.DrawTrianglesShaderOptions{
		Images:   [4]*ebiten.Image{tex},
		Uniforms: shader.Merged(s.Shader, s.Uniforms),
	}
	dst.DrawTrianglesShader(vs, is, prog, op)
	return true
}
