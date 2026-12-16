package headless

import (
	"image"
	"image/color"
)

// newTestImage returns a w×h image whose pixels are all distinct, so a crop that
// reads the wrong source pixel cannot look right by luck.
func newTestImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 16), G: uint8(y * 16), B: uint8((x + y) * 8), A: 255})
		}
	}
	return img
}
