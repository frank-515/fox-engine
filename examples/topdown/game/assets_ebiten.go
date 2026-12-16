package game

import (
	"fmt"
	"image"
	"image/draw"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/assets"
)

// ebitenBackend is the game's implementation of the engine's asset backend: it
// turns decoded images into textures the renderer can draw. pkg/assets stays free
// of Ebiten precisely so that this file can be the only place GPU objects appear.
type ebitenBackend struct{}

func (ebitenBackend) NewTexture(src image.Image) (assets.Texture, error) {
	return &ebitenTexture{img: ebiten.NewImageFromImage(src)}, nil
}

type ebitenTexture struct {
	img *ebiten.Image
}

// SetPixels keeps the same *ebiten.Image, which is what makes hot reload
// invisible to the game: every sprite already holds this pointer, so new pixels
// show up without rebuilding a single entity.
func (t *ebitenTexture) SetPixels(src image.Image) error {
	cur := t.img.Bounds()
	b := src.Bounds()
	if cur.Dx() != b.Dx() || cur.Dy() != b.Dy() {
		// A size change would invalidate pivots and collision boxes, so it is
		// refused with an explanation instead of silently cropping.
		return fmt.Errorf("size changed %dx%d -> %dx%d; resize needs a restart",
			cur.Dx(), cur.Dy(), b.Dx(), b.Dy())
	}
	t.img.WritePixels(toRGBA(src).Pix)
	return nil
}

func (t *ebitenTexture) Bounds() image.Rectangle { return t.img.Bounds() }

// Native lets the demo reach the *ebiten.Image it must pass to render.Sprite.
func (t *ebitenTexture) Native() any { return t.img }

// toRGBA returns an RGBA copy with a tight stride, which WritePixels requires.
func toRGBA(src image.Image) *image.RGBA {
	b := src.Bounds()
	if rgba, ok := src.(*image.RGBA); ok && b.Min == (image.Point{}) && rgba.Stride == 4*b.Dx() {
		return rgba
	}
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}
