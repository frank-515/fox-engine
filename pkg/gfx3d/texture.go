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
//
// A texture also carries its mip chain: half-size copies down to 1x1, built the
// first time something asks for a level above zero. Without them a 128px floor
// tile sampled once per pixel at the far end of the room turns into noise that
// crawls when the camera moves — the classic aliasing a mip chain exists to stop.
type Texture struct {
	W, H int
	Pix  []byte

	// levels[0] is level 1 (half size); level 0 is Pix itself and is not copied.
	levels []level
	built  bool
	stale  bool
}

// level is one mip level above zero.
type level struct {
	w, h int
	pix  []byte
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

// at samples level zero with repeating coordinates: a ground plane tiles its
// texture, and wrapping must not reach into a neighbouring frame of an atlas
// (which is why an atlas slice is not a texture).
//
// Nearest, point-sampled: level zero is the pixel-art layer, and a 32px sprite
// scaled up has to stay sharp or the whole look goes soft.
func (t *Texture) at(u, v float64) (r, g, b, a float64) { return t.atLod(u, v, 0, false) }

// blank is the sample a nil texture answers: opaque white, the neutral multiply.
func blank() (r, g, b, a float64) { return 1, 1, 1, 1 }

// atLod samples the texture at a mip level.
//
// lod is in levels, not texels: 0 is the full image, 1 is half size, and a
// fractional lod picks the level below and leaves the blend to the bilinear
// weights inside it. Trilinear (blending two levels) costs four more fetches per
// pixel and removes banding that, on a 480x270 canvas, is a row of pixels wide
// and invisible next to the light being computed anyway.
//
// smooth asks for bilinear at level zero as well, which is what a procedural
// glow wants (a 32px fire upscaled to 60px is a smooth blob, not a staircase)
// and what a pixel-art sprite does not (D-413).
func (t *Texture) atLod(u, v, lod float64, smooth bool) (r, g, b, a float64) {
	if t == nil || t.W <= 0 || t.H <= 0 {
		return blank()
	}
	w, h, pix := t.W, t.H, t.Pix
	if lod >= 0.5 {
		if !t.built || t.stale {
			t.buildLevels()
		}
		if n := int(lod + 0.5); n > 0 && len(t.levels) > 0 {
			if n > len(t.levels) {
				n = len(t.levels)
			}
			lv := t.levels[n-1]
			w, h, pix = lv.w, lv.h, lv.pix
			smooth = true
		}
	}
	if !smooth {
		i := (wrap(int(math.Floor(v*float64(h))), h)*w + wrap(int(math.Floor(u*float64(w))), w)) * 4
		return float64(pix[i]) / 255, float64(pix[i+1]) / 255, float64(pix[i+2]) / 255, float64(pix[i+3]) / 255
	}
	return bilerp(pix, w, h, u, v)
}

// bilerp samples a level bilinearly, wrapping at the edges.
//
// Filtering happens in premultiplied space. In straight alpha, the transparent
// black outside a cut-out sprite averages into its edge and every character gets
// a dark fringe the moment it is minified.
func bilerp(pix []byte, w, h int, u, v float64) (r, g, b, a float64) {
	fx := u*float64(w) - 0.5
	fy := v*float64(h) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	var pr, pg, pb, pa float64
	for dy := 0; dy < 2; dy++ {
		wy := ty
		if dy == 0 {
			wy = 1 - ty
		}
		yy := wrap(y0+dy, h)
		for dx := 0; dx < 2; dx++ {
			wx := tx
			if dx == 0 {
				wx = 1 - tx
			}
			xx := wrap(x0+dx, w)
			i := (yy*w + xx) * 4
			wa := float64(pix[i+3]) / 255 * wx * wy
			pr += float64(pix[i+0]) / 255 * wa
			pg += float64(pix[i+1]) / 255 * wa
			pb += float64(pix[i+2]) / 255 * wa
			pa += wa
		}
	}
	if pa <= 1e-6 {
		return 0, 0, 0, 0
	}
	return pr / pa, pg / pa, pb / pa, pa
}

// wrap is the repeating index: negative inputs come back positive.
func wrap(i, n int) int {
	i %= n
	if i < 0 {
		i += n
	}
	return i
}

// InvalidateMips marks the chain stale, for a texture whose pixels a game rewrites
// per frame (an animated fire). The next sample at lod > 0 rebuilds it.
func (t *Texture) InvalidateMips() {
	if t == nil {
		return
	}
	t.stale = true
}

// Levels is how many levels the chain has, level zero included. A 32x32 texture
// answers 6 (32, 16, 8, 4, 2, 1).
func (t *Texture) Levels() int {
	if t == nil {
		return 1
	}
	if !t.built || t.stale {
		t.buildLevels()
	}
	return len(t.levels) + 1
}

// buildLevels halves the image until it is 1x1, averaging 2x2 blocks in
// premultiplied space with wrapping at the edges: a tiling texture whose mip
// chain sampled black outside the frame would show a dark seam at every repeat.
func (t *Texture) buildLevels() {
	t.levels = t.levels[:0]
	w, h, pix := t.W, t.H, t.Pix
	for w > 1 || h > 1 {
		nw, nh := w/2, h/2
		if nw < 1 {
			nw = 1
		}
		if nh < 1 {
			nh = 1
		}
		out := make([]byte, nw*nh*4)
		for y := 0; y < nh; y++ {
			for x := 0; x < nw; x++ {
				var pr, pg, pb, pa float64
				for dy := 0; dy < 2; dy++ {
					for dx := 0; dx < 2; dx++ {
						sx := wrap(x*2+dx, w)
						sy := wrap(y*2+dy, h)
						i := (sy*w + sx) * 4
						wa := float64(pix[i+3]) / 255
						pr += float64(pix[i+0]) / 255 * wa
						pg += float64(pix[i+1]) / 255 * wa
						pb += float64(pix[i+2]) / 255 * wa
						pa += wa
					}
				}
				pr /= 4
				pg /= 4
				pb /= 4
				pa /= 4
				o := (y*nw + x) * 4
				if pa > 1e-6 {
					out[o+0] = byte(clamp01(pr/pa)*255 + 0.5)
					out[o+1] = byte(clamp01(pg/pa)*255 + 0.5)
					out[o+2] = byte(clamp01(pb/pa)*255 + 0.5)
				}
				out[o+3] = byte(clamp01(pa)*255 + 0.5)
			}
		}
		t.levels = append(t.levels, level{w: nw, h: nh, pix: out})
		w, h, pix = nw, nh, out
	}
	t.built = true
	t.stale = false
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
