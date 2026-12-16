package game

// Art for Ember Ring: every pixel in this game is drawn here or is a primitive
// out of pkg/gfx3d. No asset pipeline, no download — the look has to come from
// the lighting, the palette and the silhouettes, which is also the only art
// direction a one-person project can actually finish.
//
// The floor and the stone are 64x64 tiles with a bevel and noise; the actors are
// 32x32 cut-outs read from above. A cut-out is a texture with alpha, drawn as a
// billboard with BlendAlpha, so it stands up in the room and still takes the
// light map in the composite.

import (
	"image/color"
	"math"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// palette is the whole game: cold stone, warm fire, and one orange fox.
var (
	colStone     = color.RGBA{50, 46, 56, 255}
	colStoneLit  = color.RGBA{74, 70, 84, 255}
	colGrout     = color.RGBA{22, 21, 27, 255}
	colFloor     = color.RGBA{64, 60, 68, 255}
	colFloorAlt  = color.RGBA{56, 52, 60, 255}
	colEmberCore = color.RGBA{255, 226, 160, 255}
	colEmberMid  = color.RGBA{255, 140, 52, 255}
	colEmberRim  = color.RGBA{190, 58, 18, 255}
	colFox       = color.RGBA{214, 122, 62, 255}
	colFoxDark   = color.RGBA{120, 62, 34, 255}
	colCream     = color.RGBA{242, 228, 206, 255}
	colEye       = color.RGBA{24, 18, 16, 255}
	colAsh       = color.RGBA{52, 48, 52, 255}
	colInk       = color.RGBA{18, 14, 20, 255}
	colAshLight  = color.RGBA{78, 72, 74, 255}
	colMirror    = color.RGBA{150, 176, 196, 255}
	colViolet    = color.RGBA{150, 96, 220, 255}
)

// tex makes an empty texture. Pixels start opaque white, so a draw pass that
// forgets a pixel shows up as a white speck instead of a hole.
func tex(w, h int) *gfx3d.Texture { return gfx3d.NewTexture(w, h) }

// clear paints the whole texture, alpha included.
func clear(t *gfx3d.Texture, c color.RGBA) { t.Fill(c) }

// blend puts c over the pixel at (x,y) with coverage a (0..1).
func blend(t *gfx3d.Texture, x, y int, c color.RGBA, a float64) {
	if a <= 0 {
		return
	}
	if a > 1 {
		a = 1
	}
	if x < 0 || y < 0 || x >= t.W || y >= t.H {
		return
	}
	i := (y*t.W + x) * 4
	sa := a * float64(c.A) / 255
	da := float64(t.Pix[i+3]) / 255
	out := sa + da*(1-sa)
	if out <= 0 {
		return
	}
	for k := 0; k < 3; k++ {
		sc := float64([3]uint8{c.R, c.G, c.B}[k])
		dc := float64(t.Pix[i+k])
		t.Pix[i+k] = uint8(math.Round((sc*sa + dc*da*(1-sa)) / out))
	}
	t.Pix[i+3] = uint8(math.Round(out * 255))
}

// disc is a filled circle with one pixel of feather, which is the only
// antialiasing that matters at 32x32.
func disc(t *gfx3d.Texture, cx, cy, r float64, c color.RGBA) {
	x0, x1 := int(cx-r-1), int(cx+r+1)
	y0, y1 := int(cy-r-1), int(cy+r+1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			blend(t, x, y, c, clamp01(r-d+0.5))
		}
	}
}

// ellipse is disc with two radii: a fox body, a hound's back, a shield.
func ellipse(t *gfx3d.Texture, cx, cy, rx, ry float64, c color.RGBA) {
	x0, x1 := int(cx-rx-1), int(cx+rx+1)
	y0, y1 := int(cy-ry-1), int(cy+ry+1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			dx := (float64(x) + 0.5 - cx) / rx
			dy := (float64(y) + 0.5 - cy) / ry
			d := math.Hypot(dx, dy)
			blend(t, x, y, c, clamp01((1-d)*math.Min(rx, ry)+0.5))
		}
	}
}

// glow is a radial falloff with alpha: everything that emits light in the game
// is one of these, additive.
func glow(t *gfx3d.Texture, cx, cy, r float64, inner color.RGBA, falloff float64) {
	x0, x1 := 0, t.W
	y0, y1 := 0, t.H
	if cx-r > 0 || cy-r > 0 || cx+r < float64(t.W) || cy+r < float64(t.H) {
		x0, x1 = int(cx-r), int(cx+r+1)
		y0, y1 = int(cy-r), int(cy+r+1)
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) / r
			if d >= 1 {
				continue
			}
			a := math.Pow(1-d, falloff)
			c := inner
			c.A = uint8(math.Round(255 * a))
			blend(t, x, y, c, a)
		}
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// floorTexture is slate: 24px tiles, a grout line, a bevel on the top and left
// edges, and a low-amplitude noise so the light map has something to graze.
func floorTexture() *gfx3d.Texture {
	const n = 64
	t := tex(n, n)
	h := uint32(0x9e3779b9)
	rand := func() float64 {
		h = h*1664525 + 1013904223
		return float64(h>>8&0xffff) / 65535
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			c := colFloor
			if (x/32+y/32)%2 == 1 {
				c = colFloorAlt
			}
			// Grout: every 32px, dark and one pixel wide.
			if x%32 == 0 || y%32 == 0 {
				c = colGrout
			}
			// Bevel: light along the top and left of each tile.
			if x%32 == 1 || y%32 == 1 {
				c = mix(c, colStoneLit, 0.35)
			}
			k := 0.86 + 0.28*rand()
			c.R = uint8(float64(c.R) * k)
			c.G = uint8(float64(c.G) * k)
			c.B = uint8(float64(c.B) * k)
			t.Set(x, y, c)
		}
	}
	return t
}

// stoneTexture is the wall: darker, coarser, with a vertical groove so a box
// standing still reads as masonry and not as a colour.
func stoneTexture() *gfx3d.Texture {
	const n = 64
	t := tex(n, n)
	h := uint32(0x51ed2701)
	rand := func() float64 {
		h = h*1664525 + 1013904223
		return float64(h>>8&0xffff) / 65535
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			c := colStone
			if (y/16)%2 == 0 {
				c = mix(c, colStoneLit, 0.18)
			}
			if y%16 == 0 {
				c = mix(c, colGrout, 0.7)
			}
			if x%22 == 0 {
				c = mix(c, colGrout, 0.45)
			}
			k := 0.85 + 0.3*rand()
			c.R = uint8(float64(c.R) * k)
			c.G = uint8(float64(c.G) * k)
			c.B = uint8(float64(c.B) * k)
			t.Set(x, y, c)
		}
	}
	return t
}

// emberTexture is a fire: a white-hot core, an orange body, a red rim. Additive,
// so the black around it contributes nothing.
func emberTexture() *gfx3d.Texture {
	const n = 64
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	c := float64(n) / 2
	glow(t, c, c, c*0.98, colEmberRim, 1.6)
	glow(t, c, c, c*0.70, colEmberMid, 1.4)
	glow(t, c, c, c*0.34, colEmberCore, 1.2)
	return t
}

// foxTexture is the player read from above: a body, a head with two ears, a
// bushy tail with a cream tip, and two dark eyes. The tail is the point — from
// straight above it is the only thing that says "fox".
func foxTexture() *gfx3d.Texture {
	const n = 32
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	// Ink pass first: a dark hull under every shape, so the fox still reads as a
	// silhouette on a lit floor and not as a smear of orange.
	disc(t, 15.5, 27.4, 4.0, colInk)
	ellipse(t, 15.5, 19.4, 7.6, 8.8, colInk)
	disc(t, 15.5, 10.6, 6.6, colInk)
	// Tail: three overlapping discs, tapering into a cream tip.
	disc(t, 15.5, 26.0, 2.6, colFox)
	disc(t, 15.5, 28.2, 2.2, colFoxDark)
	disc(t, 15.5, 29.8, 1.6, colCream)
	// Body and chest.
	ellipse(t, 15.5, 19.0, 6.4, 7.6, colFox)
	ellipse(t, 15.5, 21.0, 3.4, 4.4, mix(colFox, colCream, 0.55))
	// Head, muzzle, ears.
	disc(t, 15.5, 10.6, 5.4, colFox)
	disc(t, 15.5, 12.4, 2.6, colCream)
	disc(t, 10.2, 6.0, 2.9, colInk)
	disc(t, 20.8, 6.0, 2.9, colInk)
	disc(t, 10.6, 6.4, 2.4, colFoxDark)
	disc(t, 20.4, 6.4, 2.4, colFoxDark)
	disc(t, 10.9, 6.8, 1.3, colFox)
	disc(t, 20.1, 6.8, 1.3, colFox)
	// Eyes.
	disc(t, 13.2, 9.6, 1.05, colEye)
	disc(t, 17.8, 9.6, 1.05, colEye)
	return t
}

// bugTexture is the lantern bug: a dark shell with one warm lamp on its back.
// It is the only enemy that is easy to see in the dark, which is why it is first.
func bugTexture() *gfx3d.Texture {
	const n = 32
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		x := 16 + math.Cos(a)*7.8
		y := 17 + math.Sin(a)*7.8
		disc(t, x, y, 1.35, colInk)
		disc(t, x, y, 0.9, colAshLight)
	}
	ellipse(t, 16, 17, 7.2, 6.4, colInk)
	ellipse(t, 16, 17, 6.2, 5.4, colAsh)
	ellipse(t, 16, 15.4, 4.0, 3.2, colAshLight)
	glow(t, 16, 12.0, 6.6, colEmberMid, 1.4)
	disc(t, 16, 12.0, 2.0, colEmberCore)
	return t
}

// houndTexture is the ash hound: a low, split-backed shape with two bright eyes
// and nothing else. In the dark only the eyes exist — that is the encounter.
func houndTexture() *gfx3d.Texture {
	const n = 32
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	ellipse(t, 16, 19.5, 9.2, 5.2, colAsh)
	ellipse(t, 16, 18.0, 6.6, 3.6, colStone)
	// Shoulders raised.
	disc(t, 11.0, 15.6, 3.4, colAshLight)
	disc(t, 21.0, 15.6, 3.4, colAshLight)
	// Head, muzzle.
	ellipse(t, 16, 13.0, 4.4, 3.6, colAshLight)
	disc(t, 16, 11.4, 1.8, colStone)
	// Eyes: the telegraph lives here.
	glow(t, 13.4, 12.4, 3.0, color.RGBA{255, 96, 48, 255}, 1.2)
	glow(t, 18.6, 12.4, 3.0, color.RGBA{255, 96, 48, 255}, 1.2)
	disc(t, 13.4, 12.4, 0.95, colEmberCore)
	disc(t, 18.6, 12.4, 0.95, colEmberCore)
	return t
}

// guardTexture is the mirror guard: a kite shield that reflects fire. The
// reflective face is vertical stripes, so it flickers as it turns.
func guardTexture() *gfx3d.Texture {
	const n = 32
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx := math.Abs(float64(x) + 0.5 - 16)
			dy := math.Abs(float64(y) + 0.5 - 16)
			if dx/8.4+dy/12.0 > 1 {
				continue
			}
			shade := 0.55 + 0.45*math.Sin(float64(x)*0.9)
			c := mix(colStone, colMirror, shade*0.8)
			if dx/8.4+dy/12.0 > 0.86 {
				c = mix(colMirror, color.RGBA{220, 240, 255, 255}, 0.5)
			}
			t.Set(x, y, c)
		}
	}
	// A cold point of light at the boss, so it is readable before it is lit.
	glow(t, 16, 14, 4.0, color.RGBA{140, 190, 235, 255}, 1.6)
	return t
}

// bossTexture is the snuffer: a tall hood with two dim eyes and a long pole with
// a bell on the end. It reads as "person" at a glance, which no other shape does.
func bossTexture() *gfx3d.Texture {
	const n = 48
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	// Cloak.
	for y := 14; y < 46; y++ {
		w := 4.0 + float64(y-14)*0.45
		for x := int(24 - w); x <= int(24+w); x++ {
			k := 0.8 + 0.2*math.Sin(float64(x)*0.5)
			c := mix(colAsh, color.RGBA{28, 24, 34, 255}, k)
			blend(t, x, y, c, 1)
		}
	}
	// Hood.
	disc(t, 24, 15, 8.0, color.RGBA{30, 26, 36, 255})
	disc(t, 24, 16, 5.6, color.RGBA{18, 15, 22, 255})
	glow(t, 20.6, 15.6, 3.2, colViolet, 1.3)
	glow(t, 27.4, 15.6, 3.2, colViolet, 1.3)
	disc(t, 20.6, 15.6, 0.9, color.RGBA{236, 220, 255, 255})
	disc(t, 27.4, 15.6, 0.9, color.RGBA{236, 220, 255, 255})
	// The snuffer: a pole and a bell at the top right.
	for i := 0; i < 16; i++ {
		blend(t, 34+i/2, 30-i, color.RGBA{96, 88, 82, 255}, 1)
	}
	disc(t, 40, 13, 2.8, color.RGBA{70, 64, 60, 255})
	return t
}

// poolTexture is the warm ellipse a fire throws on the floor. It is drawn as a
// flat quad lying on the floor, additive, and it is most of what makes the room
// look lit rather than tinted.
func poolTexture() *gfx3d.Texture {
	const n = 64
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	c := float64(n) / 2
	glow(t, c, c, c*0.98, color.RGBA{255, 132, 48, 255}, 2.2)
	return t
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return color.RGBA{
		R: uint8(float64(a.R)*(1-t) + float64(b.R)*t),
		G: uint8(float64(a.G)*(1-t) + float64(b.G)*t),
		B: uint8(float64(a.B)*(1-t) + float64(b.B)*t),
		A: a.A,
	}
}
