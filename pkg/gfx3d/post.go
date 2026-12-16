package gfx3d

import "math"

// Post is the full-frame pass applied after the world is drawn: the cheap end of
// a modern pipeline, on the CPU, where the pixels already are.
//
// Everything is off by default and each effect is one number, because a
// post-process chain that cannot be explained in one line per knob is a chain
// nobody dares turn off. Values are read as multipliers: zero means "leave it
// alone" for the additive ones, and one means "unchanged" for the multiplicative
// ones.
type Post struct {
	// Vignette darkens the frame towards the corners, 0..1. It is the cheapest
	// way to make a flat 480x270 scene read as a photograph.
	Vignette float64
	// Bloom adds glow around anything brighter than Threshold, 0..1.
	Bloom float64
	// Threshold is the brightness a pixel needs before it blooms. Zero means 0.7.
	Threshold float64
	// Contrast is a gain around mid-grey: 1 is unchanged, 1.2 punches it up.
	Contrast float64
	// Saturation scales distance from grey: 1 unchanged, 0 greyscale, 1.4 vivid.
	Saturation float64
	// Dither adds an ordered 4x4 bias to hide banding in a gradient. 0..1.
	Dither float64
}

// on reports whether this Post would change a single pixel.
func (p Post) on() bool {
	return p.Vignette > 0 || p.Bloom > 0 || (p.Contrast != 0 && p.Contrast != 1) ||
		(p.Saturation != 0 && p.Saturation != 1) || p.Dither > 0
}

// bloomDiv is how much the glow is downsampled. Four is the smallest factor that
// makes the blur free: at quarter resolution a 3x3 box covers 12 screen pixels,
// which is the width of a glow on a 480 pixel canvas.
const bloomDiv = 4

// apply runs the chain over a straight RGBA buffer in place. Alpha is never
// touched, so a 3D view drawn into a UI panel keeps the transparent margin it
// arrived with.
func (p Post) apply(pix []byte, w, h int) {
	if !p.on() || w <= 0 || h <= 0 {
		return
	}
	scale := p.Contrast
	if scale == 0 {
		scale = 1
	}
	sat := p.Saturation
	if sat == 0 {
		sat = 1
	}
	vig := p.Vignette

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			if pix[i+3] == 0 {
				continue
			}
			r := float64(pix[i]) / 255
			g := float64(pix[i+1]) / 255
			b := float64(pix[i+2]) / 255

			// Vignette first: it is a lighting fact, not a colour grade.
			if vig > 0 {
				dx := (float64(x)+0.5)/float64(w)*2 - 1
				dy := (float64(y)+0.5)/float64(h)*2 - 1
				// Circular falloff, softened so the centre stays untouched.
				d := math.Sqrt(dx*dx+dy*dy) / math.Sqrt2
				k := 1 - vig*math.Pow(d, 2.2)
				if k < 0 {
					k = 0
				}
				r, g, b = r*k, g*k, b*k
			}
			if sat != 1 {
				lum := 0.299*r + 0.587*g + 0.114*b
				r = lum + (r-lum)*sat
				g = lum + (g-lum)*sat
				b = lum + (b-lum)*sat
			}
			if scale != 1 {
				r = (r-0.5)*scale + 0.5
				g = (g-0.5)*scale + 0.5
				b = (b-0.5)*scale + 0.5
			}
			if p.Dither > 0 {
				d := (bayer4[(y&3)*4+(x&3)]/16 - 0.5) * p.Dither / 255
				r, g, b = r+d, g+d, b+d
			}
			pix[i] = uint8(clamp01(r)*255 + 0.5)
			pix[i+1] = uint8(clamp01(g)*255 + 0.5)
			pix[i+2] = uint8(clamp01(b)*255 + 0.5)
		}
	}

	if p.Bloom > 0 {
		p.bloom(pix, w, h)
	}
}

// bayer4 is the ordered dither matrix. Values are 0..15: the pattern a 4x4
// halftone uses, which is why it hides a gradient instead of looking like noise.
var bayer4 = [16]float64{
	0, 8, 2, 10,
	12, 4, 14, 6,
	3, 11, 1, 9,
	15, 7, 13, 5,
}

// bloom adds the bright pass back onto the frame, blurred. Two box blurs are
// enough: a Gaussian nobody will measure, for a quarter of the work.
func (p Post) bloom(pix []byte, w, h int) {
	bw, bh := w/bloomDiv, h/bloomDiv
	if bw < 2 || bh < 2 {
		return
	}
	thr := p.Threshold
	if thr <= 0 {
		thr = 0.7
	}
	small := make([]float64, bw*bh*3)
	for y := 0; y < bh; y++ {
		for x := 0; x < bw; x++ {
			// One source pixel per destination block: the block is averaged by the
			// blur that follows anyway.
			sx := x * bloomDiv
			sy := y * bloomDiv
			i := (sy*w + sx) * 4
			r := float64(pix[i]) / 255
			g := float64(pix[i+1]) / 255
			b := float64(pix[i+2]) / 255
			lum := 0.299*r + 0.587*g + 0.114*b
			if lum <= thr {
				r, g, b = 0, 0, 0
			} else {
				// Scale what is over the threshold, so a bright pixel blooms
				// more than one just over the line.
				k := (lum - thr) / (1 - thr)
				r, g, b = r*k, g*k, b*k
			}
			o := (y*bw + x) * 3
			small[o], small[o+1], small[o+2] = r, g, b
		}
	}
	boxBlur(small, bw, bh)
	boxBlur(small, bw, bh)

	strength := p.Bloom
	for y := 0; y < h; y++ {
		sy := y / bloomDiv
		if sy >= bh {
			sy = bh - 1
		}
		for x := 0; x < w; x++ {
			sx := x / bloomDiv
			if sx >= bw {
				sx = bw - 1
			}
			o := (sy*bw + sx) * 3
			i := (y*w + x) * 4
			if pix[i+3] == 0 {
				continue
			}
			pix[i] = uint8(clamp01(float64(pix[i])/255+small[o]*strength)*255 + 0.5)
			pix[i+1] = uint8(clamp01(float64(pix[i+1])/255+small[o+1]*strength)*255 + 0.5)
			pix[i+2] = uint8(clamp01(float64(pix[i+2])/255+small[o+2]*strength)*255 + 0.5)
		}
	}
}

// boxBlur is a separable 3x3 mean over an RGB buffer, in place.
func boxBlur(buf []float64, w, h int) {
	tmp := make([]float64, len(buf))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			for c := 0; c < 3; c++ {
				sum := 0.0
				n := 0.0
				for dx := -1; dx <= 1; dx++ {
					sx := x + dx
					if sx < 0 || sx >= w {
						continue
					}
					sum += buf[(y*w+sx)*3+c]
					n++
				}
				tmp[(y*w+x)*3+c] = sum / n
			}
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			for c := 0; c < 3; c++ {
				sum := 0.0
				n := 0.0
				for dy := -1; dy <= 1; dy++ {
					sy := y + dy
					if sy < 0 || sy >= h {
						continue
					}
					sum += tmp[(sy*w+x)*3+c]
					n++
				}
				buf[(y*w+x)*3+c] = sum / n
			}
		}
	}
}
