package light

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// NormalTile builds a tiling normal map: square tiles with a bevelled rim, so a
// flat floor lit by a point light gains the ridges a real floor would show. It is
// procedural rather than a shipped asset because the demo needs no art, and
// because a generated map is the only kind whose edges can be proved to line up.
//
// size is the tile in pixels, depth the strength of the bevel (0 is flat, 6 reads
// as a plank floor, 20 as cobbles). The result covers w×h, wrapping every size
// pixels; it is independent of screen scale, like every map here.
func NormalTile(w, h, size int, depth float64) *ebiten.Image {
	w, h, size, depth = normalParams(w, h, size, depth)
	img := ebiten.NewImage(w, h)
	img.WritePixels(NormalPixels(w, h, size, depth))
	return img
}

// NormalPixels is NormalTile as bytes, so the tiling can be proved without
// reading an image back — which is unreliable outside a real window (D-352).
func NormalPixels(w, h, size int, depth float64) []byte {
	w, h, size, depth = normalParams(w, h, size, depth)
	inv := 1 / float64(size)
	height := func(x, y int) float64 {
		u := float64(mod(x, size)) * inv
		v := float64(mod(y, size)) * inv
		d := math.Min(math.Min(u, 1-u), math.Min(v, 1-v))
		return smoothstep(0, 0.22, d)
	}
	buf := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx := (height(x+1, y) - height(x-1, y)) * 0.5 * depth
			dy := (height(x, y+1) - height(x, y-1)) * 0.5 * depth
			nx, ny, nz := -dx, -dy, 1.0
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			i := (y*w + x) * 4
			buf[i+0] = encodeUnit(nx / l)
			buf[i+1] = encodeUnit(ny / l)
			buf[i+2] = encodeUnit(nz / l)
			buf[i+3] = 255
		}
	}
	return buf
}

// normalParams clamps the arguments once for both entry points.
func normalParams(w, h, size int, depth float64) (int, int, int, float64) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if size < 2 {
		size = 2
	}
	if depth < 0 {
		depth = 0
	}
	return w, h, size, depth
}

// encodeUnit maps -1..1 onto 0..255 the way every normal map in the world does.
func encodeUnit(v float64) byte {
	if v < -1 {
		v = -1
	}
	if v > 1 {
		v = 1
	}
	return byte(math.Round(v*127.5 + 127.5))
}

func mod(x, n int) int {
	m := x % n
	if m < 0 {
		m += n
	}
	return m
}

func smoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		return 0
	}
	t := (x - edge0) / (edge1 - edge0)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return t * t * (3 - 2*t)
}
