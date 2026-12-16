package gfx3d

// Textures are CPU images.
//
// The rasteriser samples them itself, so the GPU never sees a texture: one image
// per frame is uploaded (the finished frame buffer) and every texel it sampled
// came from these bytes. That removes three old failure modes at once — a
// baseline that depends on the driver's filtering, a read-back that is not
// allowed outside the game loop, and a texture that only exists as a VRAM handle
// so a test cannot look at it.

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"sync"
)

// Texture is RGBA, straight alpha, row-major: W*H*4 bytes.
type Texture struct {
	W, H int
	Pix  []byte
}

// NewTexture returns an opaque white texture, the neutral sample.
func NewTexture(w, h int) *Texture {
	if w <= 0 || h <= 0 {
		w, h = 1, 1
	}
	t := &Texture{W: w, H: h, Pix: make([]byte, w*h*4)}
	for i := 0; i < len(t.Pix); i += 4 {
		t.Pix[i], t.Pix[i+1], t.Pix[i+2], t.Pix[i+3] = 255, 255, 255, 255
	}
	return t
}

// TextureFromImage converts anything the standard library can decode.
func TextureFromImage(src image.Image) *Texture {
	b := src.Bounds()
	t := NewTexture(b.Dx(), b.Dy())
	// draw.Draw normalises every image type to RGBA in one pass, which is the
	// only way to handle premultiplied sources (NRGBA, RGBA64, YCbCr) in one
	// place.
	rgba := image.NewRGBA(image.Rect(0, 0, t.W, t.H))
	draw.Draw(rgba, rgba.Bounds(), src, b.Min, draw.Src)
	copy(t.Pix, rgba.Pix)
	return t
}

// LoadTexture reads a PNG or JPEG from disk.
func LoadTexture(path string) (*Texture, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		if _, seekErr := f.Seek(0, 0); seekErr != nil {
			return nil, err
		}
		img, err = jpeg.Decode(f)
		if err != nil {
			return nil, err
		}
	}
	return TextureFromImage(img), nil
}

// Set writes one texel, for procedural textures. Out-of-range writes are
// ignored: a generator that walks past the edge is a bug, not a crash.
func (t *Texture) Set(x, y int, c color.RGBA) {
	if t == nil || x < 0 || y < 0 || x >= t.W || y >= t.H {
		return
	}
	i := (y*t.W + x) * 4
	t.Pix[i], t.Pix[i+1], t.Pix[i+2], t.Pix[i+3] = c.R, c.G, c.B, c.A
}

// Fill paints the whole texture one colour.
func (t *Texture) Fill(c color.RGBA) {
	for y := 0; y < t.H; y++ {
		for x := 0; x < t.W; x++ {
			t.Set(x, y, c)
		}
	}
}

// at samples with repeating coordinates: a ground plane tiles its texture, and
// wrapping must not reach into a neighbouring frame of an atlas (which is why an
// atlas slice is not a texture).
func (t *Texture) at(u, v float64) (r, g, b, a float64) {
	if t == nil || t.W <= 0 || t.H <= 0 {
		return 1, 1, 1, 1
	}
	x := int(math.Floor(u * float64(t.W)))
	y := int(math.Floor(v * float64(t.H)))
	x %= t.W
	y %= t.H
	if x < 0 {
		x += t.W
	}
	if y < 0 {
		y += t.H
	}
	i := (y*t.W + x) * 4
	return float64(t.Pix[i]) / 255, float64(t.Pix[i+1]) / 255, float64(t.Pix[i+2]) / 255, float64(t.Pix[i+3]) / 255
}

var (
	whiteTexOnce sync.Once
	whiteTexture *Texture
)

// White returns the 1x1 texture an untextured material samples.
//
// Solid colour is then just a white texture multiplied by the material colour,
// which is why there is one sampling path instead of two.
func White() *Texture {
	whiteTexOnce.Do(func() { whiteTexture = NewTexture(1, 1) })
	return whiteTexture
}
