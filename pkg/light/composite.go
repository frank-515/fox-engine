package light

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/shader"
)

// Composite multiplies a scene by a light map, with ambient as the floor. It
// paints into dst, which must not be the scene image: the composite reads the
// scene while it writes, and reading and writing the same pixels in one
// DrawTrianglesShader is undefined (D-372). Two targets and one blit is the
// whole cost of that rule.
//
// ambient is the brightness a pixel keeps with no light in reach — 0.18 reads as
// "night, still legible", 0.0 as "a torch in a cave". It is a floor added to the
// light map rather than a blend against the unlit scene, so two lights can
// overlap and still not exceed white.
func Composite(dst, scene, lmap *ebiten.Image, ambient float32) error {
	if dst == nil || scene == nil || lmap == nil {
		return ErrNilImage
	}
	prog0, ok := shader.Get("multiply")
	if !ok {
		return ErrNoShader
	}
	prog, err := prog0.Program()
	if err != nil {
		return err
	}
	if ambient < 0 {
		ambient = 0
	}
	if ambient > 1 {
		ambient = 1
	}
	b := dst.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	u := shader.Merged("multiply", map[string]any{"Ambient": ambient})
	dst.DrawTrianglesShader(quad(w, h), []uint16{0, 1, 2, 1, 2, 3}, prog, &ebiten.DrawTrianglesShaderOptions{
		Images:   [4]*ebiten.Image{scene, lmap},
		Uniforms: u,
	})
	return nil
}
