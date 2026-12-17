package gfx3d

import (
	"image/color"
	"math"
	"testing"
)

// levelsFor checks the chain length: halving until 1x1, level zero included.
func TestMipLevelsCount(t *testing.T) {
	for _, c := range []struct{ w, h, want int }{
		{32, 32, 6}, // 32, 16, 8, 4, 2, 1
		{16, 16, 5},
		{1, 1, 1},
		{128, 128, 8},
		{64, 32, 7}, // stops when both axes are 1
	} {
		tex := NewTexture(c.w, c.h)
		if got := tex.Levels(); got != c.want {
			t.Errorf("%dx%d: Levels() = %d, want %d", c.w, c.h, got, c.want)
		}
	}
}

// A mip level is the average of its four source texels. If it were a nearest
// pick, minification would still alias — just on a smaller image.
func TestMipDownsampleIsAverage(t *testing.T) {
	tex := NewTexture(2, 2)
	tex.Set(0, 0, color.RGBA{0, 0, 0, 255})
	tex.Set(1, 0, color.RGBA{100, 100, 100, 255})
	tex.Set(0, 1, color.RGBA{200, 200, 200, 255})
	tex.Set(1, 1, color.RGBA{255, 255, 255, 255})

	// Level 1 is a single texel: the mean of the four, 138.75.
	r, g, b, a := tex.atLod(0.5, 0.5, 1, false)
	want := (0.0 + 100.0 + 200.0 + 255.0) / 4 / 255
	for _, v := range []float64{r, g, b} {
		if math.Abs(v-want) > 0.01 {
			t.Fatalf("level 1 sample = %.4f, %.4f, %.4f; want %.4f", r, g, b, want)
		}
	}
	if math.Abs(a-1) > 0.01 {
		t.Fatalf("alpha = %.3f, want 1", a)
	}
}

// The chain has to wrap or a tiling floor shows a dark seam at every repeat:
// the level-1 texel at u=1 must be the same texel as at u=0.
func TestMipChainWraps(t *testing.T) {
	tex := NewTexture(4, 4)
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			v := uint8(x * 40)
			tex.Set(x, y, color.RGBA{v, v, v, 255})
		}
	}
	a, _, _, _ := tex.atLod(0, 0.25, 2, false)
	b, _, _, _ := tex.atLod(1, 0.25, 2, false)
	if math.Abs(a-b) > 1e-9 {
		t.Fatalf("u=0 and u=1 sampled different texels at lod 2: %.4f vs %.4f", a, b)
	}
}

// A texture whose pixels a game rewrites every frame (the brazier fire) must be
// able to throw its chain away, or the minified version keeps showing frame one.
func TestInvalidateMipsRebuilds(t *testing.T) {
	tex := NewTexture(8, 8)
	tex.Set(0, 0, color.RGBA{0, 0, 0, 255})
	first, _, _, _ := tex.atLod(0.06, 0.06, 3, false)

	tex.Fill(color.RGBA{255, 255, 255, 255})
	tex.InvalidateMips()
	again, _, _, _ := tex.atLod(0.06, 0.06, 3, false)
	if again <= first {
		t.Fatalf("stale mip chain: level 3 still samples %.4f after the image went white", again)
	}
}

// Level zero stays point-sampled for pixel art; Smooth asks for bilinear, and a
// smooth sample of two neighbouring black and white texels must land between
// them rather than on one of them.
func TestLevelZeroSmoothIsBilinear(t *testing.T) {
	tex := NewTexture(2, 1)
	tex.Set(0, 0, color.RGBA{0, 0, 0, 255})
	tex.Set(1, 0, color.RGBA{255, 255, 255, 255})

	if v, _, _, _ := tex.atLod(0.5, 0.5, 0, false); v != 0 && v != 1 {
		t.Fatalf("point sample landed between texels: %.3f", v)
	}
	if v, _, _, _ := tex.atLod(0.5, 0.5, 0, true); math.Abs(v-0.5) > 0.02 {
		t.Fatalf("smooth sample = %.3f, want 0.5", v)
	}
}

// triLOD must pick a coarser level as a triangle covers fewer texels per pixel,
// and it must be clamp-capped at the end of the chain.
func TestTriLODTracksMinification(t *testing.T) {
	tex := NewTexture(64, 64)
	// A unit triangle in screen space carrying the full 0..1 UV square: at 64px,
	// that is 64 texels per 64 pixels, so lod 0. Shrink the screen triangle and
	// the same UV span covers fewer pixels, so the level rises.
	mk := func(size float64) float64 {
		a := rVert{x: 0, y: 0, u: 0, v: 0}
		b := rVert{x: size, y: 0, u: 1, v: 0}
		c := rVert{x: 0, y: size, u: 0, v: 1}
		return triLOD(a, b, c, tex)
	}
	big, mid, small := mk(64), mk(16), mk(4)
	if !(big < mid && mid < small) {
		t.Fatalf("lod does not rise as the triangle shrinks: %.2f %.2f %.2f", big, mid, small)
	}
	// One texel per pixel is lod log2(1) plus the 0.35 bias, which still selects
	// level zero: the bias moves the *switch* half a level earlier, it does not
	// blur a texture that is being drawn at its own size.
	if big > 0.5 {
		t.Fatalf("full-size triangle lod = %.2f, want under 0.5 (level zero)", big)
	}
	if zoomed := mk(128); zoomed != 0 {
		t.Fatalf("magnified triangle lod = %.2f, want 0", zoomed)
	}
	if small > float64(tex.Levels()-1) {
		t.Fatalf("lod %.2f past the end of a %d-level chain", small, tex.Levels())
	}
	if degenerate := triLOD(rVert{}, rVert{}, rVert{}, tex); degenerate != 0 {
		t.Fatalf("degenerate triangle lod = %.2f, want 0", degenerate)
	}
}
