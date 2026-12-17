package game

// Fire, cheaply.
//
// The old brazier was a painted blob scaled by two sines: the silhouette
// breathed, but nothing inside it moved, so it read as a lava lamp — the fire
// "looking fake" was not a colour problem.
//
// What real-looking fire needs is three things, and all three are cheap:
//
//  1. a heat field that advects upward and cools (this is the DOOM fire idea:
//     one array of temperatures, each cell pulls from the cell above with a
//     random sideways nudge and loses a little heat per step);
//  2. a black-body ramp, so the palette comes from the temperature rather than
//     from an artist picking five oranges;
//  3. two layers per flame at different scales, because a single sheet of noise
//     has one silhouette and a fire has an inner core and an outer tongue.
//
// Twenty-eight by forty cells per brazier, six braziers, sixty times a second:
// six thousand cells a frame, which is nothing next to the rasteriser.
//
// Determinism: every random draw is a hash of (cell, frame), never the game's
// RNG. A flame must not move the checksum, or a replay of the same seed would
// diverge because a fire flickered — and the fire is decoration, not gameplay.

import (
	"image/color"
	"math"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// fireCells is one brazier's heat grid: row 0 is the coal bed, the last row is
// the tip of the flame.
const (
	fireW = 28
	fireH = 42
)

type fireField struct {
	heat []float32
	tex  *gfx3d.Texture
	// glow is how brightly the field is burning this frame, 0..1. The light a
	// fire casts and the fire itself should be the same event: reading the glow
	// off the heat field means a flare in the flame is a flare in the room.
	glow float64
}

func newFireField() *fireField {
	f := &fireField{
		heat: make([]float32, fireW*fireH),
		tex:  gfx3d.NewTexture(fireW, fireH),
	}
	// Start already burning: a brazier that has to "light up" over two seconds
	// would spend the first second of every run looking broken.
	for i := range f.heat {
		f.heat[i] = float32(0.5 + 0.5*hashf(fireW*fireH, i, 0))
	}
	f.paint(0)
	return f
}

// step advances the heat field one frame and repaints the texture. frame is the
// game's frame counter: the whole animation is a function of it.
func (f *fireField) step(frame int64, intensity float64) {
	// 1. Cool. The bed is spared: it is the fuel, and a fire whose source cools
	// is a fire going out.
	for y := 2; y < fireH; y++ {
		for x := 0; x < fireW; x++ {
			i := y*fireW + x
			// Cooling is the whole game: too much and the flame dies three rows
			// above the coals (a bright bar), too little and it fills the whole
			// sheet like a wall of fire. This is tuned so the visible heat reaches
			// about four fifths of the grid.
			c := 0.0018 + 0.0068*hashf(i, int(frame), 1)
			if v := f.heat[i] - float32(c); v > 0 {
				f.heat[i] = v
			} else {
				f.heat[i] = 0
			}
		}
	}

	// 2. Advect up with diffusion, from the top down so each row reads the row
	// below it before that row is overwritten... except that is the wrong
	// direction: heat rises, so row y pulls from row y-1. Walk from the top down
	// and every source row is still the previous frame's.
	// Sway is a lean, not a shear: a tenth of a pixel per row adds up to a few
	// pixels over the height of the flame, which reads as a draught. A whole pixel
	// per row adds up to the flame walking off the side of its own card.
	sway := math.Sin(float64(frame)*0.055) * 0.16
	for y := fireH - 1; y >= 1; y-- {
		for x := 0; x < fireW; x++ {
			src := y - 1
			// A nudge sideways, larger higher up: this is what makes a flame
			// tongue wander instead of rising like a curtain.
			nudge := int(math.Round((hashf(x, int(frame), y) - 0.5) * (0.4 + 2.6*float64(y)/fireH)))
			nudge += int(math.Round(sway * float64(y) / fireH * 3))
			sx := x + nudge
			if sx < 0 {
				sx = 0
			}
			if sx >= fireW {
				sx = fireW - 1
			}
			v := f.heat[src*fireW+sx]
			// Diffusion: a little of the two neighbours, so the field is not a
			// set of independent columns.
			if sx > 0 {
				v = v*0.72 + f.heat[src*fireW+sx-1]*0.14
			} else {
				v *= 0.86
			}
			if sx < fireW-1 {
				v += f.heat[src*fireW+sx+1] * 0.14
			} else {
				v += f.heat[src*fireW+sx] * 0.14
			}
			// Silhouette. Heat advecting on a rectangle fills a rectangle; a flame
			// is a tongue, so the field is masked to a wedge that is wide at the
			// coals and narrow at the tip. This one multiply is what turns a
			// glowing card into something with the shape of fire.
			t := float64(y) / float64(fireH-1)
			// A parabola-ish taper, not a straight cone: a flame is fat a fifth
			// of the way up and only narrows near the tip. A linear wedge reads
			// as a traffic cone with a fire texture on it.
			half := (float64(fireW) / 2) * (1.05 - 0.52*math.Pow(t, 1.35))
			d := math.Abs(float64(x) - float64(fireW-1)/2)
			if q := d / half; q >= 1 {
				v = 0
			} else {
				v *= float32(1 - 0.52*q*q)
			}
			// The tip also fades with height: heat that reaches the top of the
			// grid must not paint a hard edge there.
			if t > 0.72 {
				v *= float32(1 - (t-0.72)/0.28*0.94)
			}
			f.heat[y*fireW+x] = v * 0.998
		}
	}

	// 3. Feed the bed. Two rows of near-maximum heat with a per-cell wobble, so
	// the bottom of the flame is ragged rather than a straight line.
	for y := 0; y < 2; y++ {
		for x := 0; x < fireW; x++ {
			// Taper the bed at the edges: a brazier's coals are a mound.
			// The bed is a mound of coals, not a strip: without this taper the
			// bottom row is a full-width white line, and a full-width white line
			// under a flame looks like a glowing shelf.
			edge := 1 - math.Pow(math.Abs(float64(x)-float64(fireW-1)/2)/(float64(fireW)/2), 1.8)*0.92
			v := float32((0.86 + 0.14*hashf(x, int(frame), y)) * edge)
			f.heat[y*fireW+x] = v
		}
	}

	// 4. A spark now and then: a single hot cell two or three rows up, which
	// drifts off and dies in the next second. Two per frame at most.
	if hashf(int(frame), 7, 3) < 0.55 {
		x := int(hashf(int(frame), 11, 4) * fireW)
		y := 2 + int(hashf(int(frame), 13, 5)*3)
		f.heat[y*fireW+x] = 1
	}

	f.paint(intensity)

	var sum float32
	for _, v := range f.heat {
		sum += v
	}
	mean := float64(sum) / float64(len(f.heat))
	// 0.10..0.30 is the range a healthy brazier lives in; outside it the glow
	// floors and ceilings so the room does not strobe.
	f.glow = clamp01((mean - 0.10) / 0.20)
	if f.glow > 1 {
		f.glow = 1
	}
}

// paint maps heat to a black-body colour and writes the texture.
func (f *fireField) paint(intensity float64) {
	if intensity <= 0 {
		intensity = 1
	}
	for y := 0; y < fireH; y++ {
		// Row 0 of the grid is the bottom of the fire, row 0 of the image is the
		// top, so the image is written upside down on purpose.
		py := fireH - 1 - y
		for x := 0; x < fireW; x++ {
			h := f.heat[y*fireW+x]
			c := fireRamp(h)
			// The tips fade out instead of ending on a hard edge: alpha is what
			// an additive blend multiplies by.
			// The coal bed is fuel, not picture: it exists to feed the field, and
			// drawn as-is it is a bright horizontal line exactly as wide as the
			// card — a glowing shelf under the flame. Fading the bottom eighth
			// makes the fire start just above the bowl's rim, which is where a
			// brazier's flame actually starts.
			a := math.Pow(float64(h), 0.8) * intensity * clamp01((float64(h)-0.02)/0.22)
			i := (py*fireW + x) * 4
			f.tex.Pix[i+0] = byte(clamp01(float64(c.R)/255*a) * 255)
			f.tex.Pix[i+1] = byte(clamp01(float64(c.G)/255*a) * 255)
			f.tex.Pix[i+2] = byte(clamp01(float64(c.B)/255*a) * 255)
			f.tex.Pix[i+3] = 255
		}
	}
	f.tex.InvalidateMips()
}

// fireRamp is a black-body approximation: dark red coals, orange body, yellow
// upper, white-hot core. Five stops, interpolated, which is enough for a 28px
// wide flame and cheap enough to call per texel.
func fireRamp(h float32) color.RGBA {
	t := float64(h)
	if t <= 0 {
		return color.RGBA{}
	}
	if t > 1 {
		t = 1
	}
	type stop struct {
		at      float64
		r, g, b float64
	}
	stops := [...]stop{
		{0.00, 24, 4, 2},
		{0.22, 120, 16, 4},
		{0.48, 226, 74, 12},
		{0.70, 255, 146, 36},
		{0.86, 255, 208, 110},
		{1.00, 255, 246, 214},
	}
	for i := 1; i < len(stops); i++ {
		if t > stops[i].at {
			continue
		}
		k := (t - stops[i-1].at) / (stops[i].at - stops[i-1].at)
		mixf := func(a, b float64) uint8 { return uint8(a + (b-a)*k + 0.5) }
		return color.RGBA{
			R: mixf(stops[i-1].r, stops[i].r),
			G: mixf(stops[i-1].g, stops[i].g),
			B: mixf(stops[i-1].b, stops[i].b),
			A: 255,
		}
	}
	return color.RGBA{255, 246, 214, 255}
}

// hashf is a cheap deterministic 0..1 hash of a few integers. Not a good hash:
// the only requirements are "same inputs, same output" and "neighbouring cells
// do not move together", which is what keeps the fire from looking like a grid.
func hashf(a, b, c int) float64 {
	h := uint64(a)*0x9e3779b97f4a7c15 ^ uint64(b)*0xc2b2ae3d27d4eb4f ^ uint64(c)*0x165667b19e3779f9
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	return float64(h>>11) / float64(1<<53)
}
