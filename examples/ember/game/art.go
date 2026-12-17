package game

// Art for Ember Ring: every pixel in this game is drawn here or is a primitive
// out of pkg/gfx3d. No asset pipeline, no download — the look has to come from
// the lighting, the palette and the silhouettes, which is also the only art
// direction a one-person project can actually finish.
//
// Three rules hold the picture together:
//
//   - Everything solid gets an ink hull. A sprite with no dark edge disappears
//     the moment it leaves a light, and this room is mostly unlit.
//   - Light is drawn twice: once warm in the 3D pass (so stone has a direction)
//     and once as a soft pool on the floor (so a fire has a size).
//   - Nothing is pure grey. Stone leans violet, shadow leans blue, fire leans
//     red-orange at the rim and white in the core.

import (
	"image/color"
	"math"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// palette is the whole game: cold stone, warm fire, and one orange fox.
var (
	colStone     = color.RGBA{50, 46, 60, 255}
	colStoneLit  = color.RGBA{82, 76, 96, 255}
	colGrout     = color.RGBA{20, 19, 26, 255}
	colFloor     = color.RGBA{66, 61, 74, 255}
	colFloorAlt  = color.RGBA{58, 54, 66, 255}
	colEmberCore = color.RGBA{255, 234, 178, 255}
	colEmberMid  = color.RGBA{255, 146, 54, 255}
	colEmberRim  = color.RGBA{178, 52, 16, 255}
	colFox       = color.RGBA{220, 126, 62, 255}
	colFoxLight  = color.RGBA{244, 168, 96, 255}
	colFoxDark   = color.RGBA{118, 60, 32, 255}
	colCream     = color.RGBA{246, 232, 210, 255}
	colEye       = color.RGBA{26, 18, 16, 255}
	colAsh       = color.RGBA{48, 44, 52, 255}
	colInk       = color.RGBA{14, 11, 17, 255}
	colAshLight  = color.RGBA{84, 77, 84, 255}
	colMirror    = color.RGBA{158, 186, 208, 255}
	colMirrorLit = color.RGBA{228, 242, 255, 255}
	colViolet    = color.RGBA{150, 96, 220, 255}
	colSteel     = color.RGBA{196, 202, 214, 255}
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

// disc is a filled circle with one pixel of feather.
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

// wedge is a tapering blade: an ear, a spear tip, a kite shield's point.
func wedge(t *gfx3d.Texture, cx, cy, rx, ry, lean float64, c color.RGBA) {
	for y := int(cy - ry); y <= int(cy+ry); y++ {
		k := (float64(y) - (cy - ry)) / (2 * ry)
		half := rx * (1 - k)
		mid := cx + lean*(k-0.5)
		for x := int(mid - half - 2); x <= int(mid+half+2); x++ {
			d := math.Abs(float64(x) + 0.5 - mid)
			blend(t, x, y, c, clamp01(half-d+0.5))
		}
	}
}

// line draws a thick line: legs, a pole, a spear.
func line(t *gfx3d.Texture, x0, y0, x1, y1, width float64, c color.RGBA) {
	n := int(math.Hypot(x1-x0, y1-y0))*2 + 1
	for i := 0; i <= n; i++ {
		k := float64(i) / float64(n)
		disc(t, x0+(x1-x0)*k, y0+(y1-y0)*k, width/2, c)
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

// dim scales a texture's alpha, which is how an additive quad is made quieter
// without changing its colour: the pool under a fire is the same orange as the
// fire, just less of it.
func dim(t *gfx3d.Texture, k float64) {
	for i := 3; i < len(t.Pix); i += 4 {
		t.Pix[i] = uint8(float64(t.Pix[i]) * k)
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

// shade multiplies a colour: noise, bevels, a dent in a stone.
func shade(c color.RGBA, k float64) color.RGBA {
	f := func(v uint8) uint8 {
		x := float64(v) * k
		if x > 255 {
			x = 255
		}
		if x < 0 {
			x = 0
		}
		return uint8(math.Round(x))
	}
	return color.RGBA{f(c.R), f(c.G), f(c.B), c.A}
}

// floorTexture is slate: 32px tiles, a bevel on the top and left edges, a grout
// line, wear in the middle of each tile and a few hairline cracks. The tile is
// 128 so a 19-unit floor repeats only a handful of times and the eye stops
// finding the grid.
func floorTexture() *gfx3d.Texture {
	const n = 128
	t := tex(n, n)
	h := uint32(0x9e3779b9)
	rand := func() float64 {
		h = h*1664525 + 1013904223
		return float64(h>>8&0xffff) / 65535
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			c := shade(colFloor, 0.82)
			// A two-tone checker at half contrast: at one stone per metre the
			// alternation reads as a floor, and a full-contrast one reads as a
			// chessboard.
			if (x/32+y/32)%2 == 1 {
				c = shade(mix(colFloor, colFloorAlt, 0.55), 0.82)
			}
			switch {
			case x%32 == 1 || y%32 == 1:
				c = mix(c, colStoneLit, 0.24)
			case x%32 == 2 || y%32 == 2:
				c = mix(c, colStoneLit, 0.14)
			case x%32 == 30 || y%32 == 30:
				c = mix(c, colGrout, 0.45)
			}
			if x%32 == 0 || y%32 == 0 {
				c = mix(colGrout, colFloor, 0.18)
			}
			// Wear: a soft blotch per tile, so a tile is not a flat rectangle.
			wx, wy := float64(x%32)-16, float64(y%32)-16
			c = mix(c, colStoneLit, math.Exp(-(wx*wx+wy*wy)/220)*0.16)
			t.Set(x, y, shade(c, 0.88+0.24*rand()))
		}
	}
	// Cracks: a handful of short, nearly straight lines that ignore the grid.
	for i := 0; i < 5; i++ {
		x := 8 + rand()*float64(n-16)
		y := 8 + rand()*float64(n-16)
		a := rand() * math.Pi
		for s := 0; s < 10; s++ {
			x += math.Cos(a) * 1.7
			y += math.Sin(a) * 1.7
			a += (rand() - 0.5) * 0.5
			blend(t, int(x), int(y), colGrout, 0.35)
		}
	}
	return t
}

// stoneTexture is the wall: courses of masonry with mortar, a lit bevel above
// every course and a few chips, in the same violet cast as the floor so the two
// read as one material.
func stoneTexture() *gfx3d.Texture {
	const n = 128
	t := tex(n, n)
	h := uint32(0x51ed2701)
	rand := func() float64 {
		h = h*1664525 + 1013904223
		return float64(h>>8&0xffff) / 65535
	}
	const course = 24
	for y := 0; y < n; y++ {
		row := y / course
		offset := 0
		if row%2 == 1 {
			offset = 28
		}
		for x := 0; x < n; x++ {
			c := colStone
			if row%3 == 0 {
				c = mix(c, colStoneLit, 0.14)
			}
			if y%course <= 1 {
				c = mix(c, colGrout, 0.85)
			}
			if (x+offset)%56 == 0 {
				c = mix(c, colGrout, 0.7)
			}
			if y%course == 2 {
				c = mix(c, colStoneLit, 0.28)
			}
			if rand() < 0.02 {
				c = mix(c, colGrout, 0.5)
			}
			t.Set(x, y, shade(c, 0.9+0.22*rand()))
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

// foxTexture is the player, seen from a high three-quarter camera: the head at
// the top, the body below it, the tail curled out to one side where it can be
// read against the floor. Ink hull, fox body, cream chest and muzzle, two eyes
// with a catchlight, and one warm rim from the room's key light.
func foxTexture() *gfx3d.Texture {
	const n = 64
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})

	// Ink hull.
	ellipse(t, 32, 47, 17, 14, colInk)
	disc(t, 32, 24, 15, colInk)
	ellipse(t, 51, 49, 9, 11, colInk)
	wedge(t, 21, 12, 7, 11, 0.3, colInk)
	wedge(t, 43, 12, 7, 11, -0.3, colInk)

	// Tail: tapering discs and a cream tip, leaning right.
	disc(t, 50, 52, 7, colFoxDark)
	disc(t, 52, 47, 6, colFox)
	disc(t, 53, 41, 4.6, colFox)
	disc(t, 53.5, 37, 3.2, colCream)

	// Body and chest.
	ellipse(t, 32, 46, 14.5, 12, colFox)
	ellipse(t, 32, 50, 7.5, 7, colCream)
	ellipse(t, 28, 44, 7, 7, colFoxLight)

	// Head, cheeks, muzzle.
	disc(t, 32, 24, 13, colFox)
	disc(t, 27, 21, 7, colFoxLight)
	ellipse(t, 32, 30, 7.5, 5.6, colCream)
	disc(t, 32, 26.5, 2.0, colEye)

	// Ears: dark outside, warm inside.
	wedge(t, 21, 13, 6.2, 10, 0.25, colFoxDark)
	wedge(t, 43, 13, 6.2, 10, -0.25, colFoxDark)
	wedge(t, 21.5, 14.5, 3.4, 6.5, 0.25, colFox)
	wedge(t, 42.5, 14.5, 3.4, 6.5, -0.25, colFox)

	// Eyes, with a spark of catchlight each.
	ellipse(t, 26.5, 22, 2.4, 1.9, colEye)
	ellipse(t, 37.5, 22, 2.4, 1.9, colEye)
	blend(t, 26, 21, colCream, 0.9)
	blend(t, 37, 21, colCream, 0.9)

	// Toes.
	for _, dx := range []float64{-6, -2, 2, 6} {
		disc(t, 32+dx, 58, 1.8, colCream)
	}
	return t
}

// bugTexture is the lantern bug: a low shell with one warm lamp on its back and
// six legs. It is the only enemy that is easy to see in the dark, which is why it
// is first — the lamp is its health bar before you learn to read health bars.
func bugTexture() *gfx3d.Texture {
	const n = 64
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})

	for _, s := range []float64{-1, 1} {
		line(t, 32+s*8, 30, 32+s*20, 24, 2.6, colInk)
		line(t, 32+s*9, 36, 32+s*22, 34, 2.6, colInk)
		line(t, 32+s*8, 42, 32+s*19, 47, 2.6, colInk)
	}
	line(t, 30, 22, 25, 12, 1.8, colInk)
	line(t, 34, 22, 39, 12, 1.8, colInk)

	ellipse(t, 32, 38, 17, 14, colInk)
	ellipse(t, 32, 38, 15.5, 12.5, colAsh)
	ellipse(t, 32, 41, 12, 8.5, colAshLight)
	line(t, 18, 36, 46, 36, 1.6, colInk)

	disc(t, 32, 28, 7.5, colInk)
	glow(t, 32, 27, 12, colEmberMid, 1.3)
	disc(t, 32, 27, 4.4, colEmberMid)
	disc(t, 32, 26, 2.6, colEmberCore)
	blend(t, 31, 25, color.RGBA{255, 255, 240, 255}, 1)
	return t
}

// houndTexture is the ash hound: a long low body, four legs, a split back, and
// two eyes that are the only thing you see when it is out of the light.
func houndTexture() *gfx3d.Texture {
	const n = 64
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})

	for _, x := range []float64{20, 27, 38, 45} {
		line(t, x, 42, x-1.5, 55, 3.2, colInk)
	}
	ellipse(t, 32, 38, 20, 11, colInk)
	ellipse(t, 32, 38, 18, 9, colAsh)
	ellipse(t, 33, 34, 15, 4.6, colAshLight)
	line(t, 18, 33, 46, 33, 1.4, colInk)
	for _, x := range []float64{24, 31, 38} {
		line(t, x, 34, x-1, 43, 1.0, shade(colAsh, 0.6))
	}
	ellipse(t, 48, 42, 9, 7, colInk)
	ellipse(t, 48, 42, 7.6, 5.6, colAsh)
	line(t, 52, 47, 58, 49, 1.8, colInk)
	glow(t, 46, 40, 4.5, colEmberMid, 1.5)
	disc(t, 45.5, 40, 1.7, colEmberCore)
	disc(t, 51, 40, 1.7, colEmberCore)
	return t
}

// guardTexture is the mirror guard: a kite shield carried in front, a spear
// behind it, a helmet barely visible over the rim. The shield is the read — it is
// the one shape in the game that answers fire with fire.
func guardTexture() *gfx3d.Texture {
	const n = 64
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})

	// Spear, behind.
	line(t, 47, 54, 56, 16, 2.4, colInk)
	line(t, 47, 54, 56, 16, 1.3, shade(colSteel, 0.7))
	wedge(t, 57, 12, 3.4, 7, -0.2, colSteel)

	// Body, mostly hidden.
	ellipse(t, 32, 40, 12, 15, colInk)
	ellipse(t, 32, 40, 10, 13, color.RGBA{70, 66, 86, 255})

	// Helmet.
	disc(t, 32, 20, 9, colInk)
	disc(t, 32, 20, 7.4, color.RGBA{92, 90, 112, 255})
	line(t, 25, 21, 39, 21, 2.0, colInk)

	// Shield: ink hull, mirror face, two sheen strokes, a cold rim.
	ellipse(t, 32, 40, 17, 20, colInk)
	ellipse(t, 32, 40, 15, 18, colMirror)
	ellipse(t, 30, 36, 9, 11, mix(colMirror, colMirrorLit, 0.7))
	line(t, 22, 50, 40, 28, 2.2, colMirrorLit)
	line(t, 26, 54, 44, 32, 1.2, colMirrorLit)
	for i := 0; i < 40; i++ {
		a := float64(i) / 40 * math.Pi * 2
		blend(t, int(32+math.Cos(a)*15.2), int(40+math.Sin(a)*18.2), colMirrorLit, 0.55)
	}
	// Hot seam: "aim elsewhere" at a glance.
	line(t, 32, 26, 32, 54, 1.6, colEmberMid)
	return t
}

// bossTexture is the Snuffer: a tall hood, two dim eyes inside it, and a pole
// with a snuffer cup. It is drawn bigger than anything else and the only warm
// thing about it is the two eyes.
func bossTexture() *gfx3d.Texture {
	const n = 64
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})

	// Pole with a cup.
	line(t, 52, 62, 55, 10, 3.0, colInk)
	line(t, 52, 62, 55, 10, 1.8, color.RGBA{64, 58, 70, 255})
	ellipse(t, 55, 8, 6, 3.4, colInk)
	ellipse(t, 55, 8, 5, 2.4, color.RGBA{70, 62, 66, 255})

	// Cloak.
	ellipse(t, 30, 40, 20, 23, colInk)
	ellipse(t, 30, 40, 18, 21, color.RGBA{36, 30, 46, 255})
	ellipse(t, 30, 30, 15, 14, color.RGBA{46, 38, 58, 255})
	// Torn hem.
	for x := 12; x < 50; x++ {
		h := 0.6 + 0.4*math.Sin(float64(x)*0.7)
		blend(t, x, int(58-h*3), colInk, 0.8)
	}

	// Hood opening and eyes.
	ellipse(t, 30, 24, 10, 12, colInk)
	ellipse(t, 30, 24, 8, 10, color.RGBA{12, 9, 16, 255})
	glow(t, 27, 22, 5.5, colViolet, 1.5)
	glow(t, 34, 22, 5.5, colViolet, 1.5)
	disc(t, 27, 22, 2.2, color.RGBA{214, 170, 255, 255})
	disc(t, 34, 22, 2.2, color.RGBA{214, 170, 255, 255})
	// Cold fold on the hood's edge.
	for i := 0; i < 22; i++ {
		a := -0.4 + float64(i)/22*1.6
		blend(t, int(30+math.Cos(a)*18.5), int(40+math.Sin(a)*21.5), color.RGBA{120, 104, 150, 255}, 0.5)
	}
	return t
}

// poolTexture is the warm ellipse a fire throws on the floor: a flat additive
// quad, and most of what makes the room look lit rather than tinted.
func poolTexture() *gfx3d.Texture {
	const n = 128
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	c := float64(n) / 2
	glow(t, c, c, c*0.98, color.RGBA{255, 128, 44, 255}, 2.6)
	glow(t, c, c, c*0.55, color.RGBA{255, 158, 74, 255}, 2.0)
	// Additive on a 480x270 canvas clips to white in a heartbeat: the pool is
	// atmosphere, not a lamp, so it ships at 55% of the brightness it was drawn at.
	dim(t, 0.42)
	return t
}

// slashTexture is the dagger's arc: a crescent, bright on the leading edge and
// gone at the tips, drawn additive for the active window only.
func slashTexture() *gfx3d.Texture {
	const n = 128
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	cx, cy := float64(n)/2, float64(n)/2
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			r := math.Hypot(dx, dy)
			const band = 10.0
			if r < cx-band || r > cx {
				continue
			}
			ang := math.Atan2(-dy, dx)
			if ang < 0.30 || ang > math.Pi-0.30 {
				continue
			}
			tip := math.Min((ang-0.30)/0.45, (math.Pi-0.30-ang)/0.45)
			edge := 1 - math.Abs(r-(cx-band*0.5))/(band*0.6)
			a := clamp01(edge) * clamp01(tip)
			c := mix(color.RGBA{255, 228, 190, 255}, color.RGBA{255, 138, 58, 255}, 1-a)
			c.A = uint8(math.Round(255 * a))
			blend(t, x, y, c, a)
		}
	}
	return t
}

// ringTexture is an impact: a thin expanding circle, used when a fire lands and
// when a dagger connects with something that does not die.
func ringTexture() *gfx3d.Texture {
	const n = 96
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	cx, cy := float64(n)/2, float64(n)/2
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			r := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			d := math.Abs(r - cx*0.82)
			if d > 3.2 {
				continue
			}
			a := math.Pow(1-d/3.2, 1.4)
			blend(t, x, y, color.RGBA{255, 226, 170, uint8(math.Round(255 * a))}, a)
		}
	}
	return t
}

// scorchTexture is the burnt patch a fire leaves on the flagstones: soot in the
// middle, a hotter rim, and a lobed edge so twelve of them never tile into a
// circle pattern. It is drawn with alpha blending and a dark colour, which is
// the only way this pipeline can darken what is already on the floor — an
// additive quad can only add light.
func scorchTexture() *gfx3d.Texture {
	const n = 96
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	c := float64(n) / 2
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx := (float64(x) + 0.5 - c) / c
			// Slightly wider than tall: the camera looks down at an angle, so a
			// round patch on the floor is an ellipse in the picture.
			dy := (float64(y) + 0.5 - c) / c * 1.08
			r := math.Hypot(dx, dy)
			if r > 1 {
				continue
			}
			ang := math.Atan2(dy, dx)
			edge := 0.82 + 0.13*math.Sin(ang*5+1.2) + 0.05*math.Sin(ang*9)
			a := clamp01((edge - r) / 0.42)
			if a <= 0 {
				continue
			}
			a = math.Pow(a, 1.6) * 0.9
			soot := mix(color.RGBA{14, 10, 9, 255}, color.RGBA{62, 26, 12, 255}, clamp01(r/edge))
			// The rim is where the brand is still warm; it fades before the soot.
			blend(t, x, y, soot, a)
		}
	}
	return t
}

// hash2 is a deterministic value hash: the same texture on every machine, which
// matters because a capture compares pictures.
func hash2(x, y int, seed uint32) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + seed*2246822519
	h = (h ^ (h >> 13)) * 1274126177
	h ^= h >> 16
	return float64(h) / 4294967295.0
}

// valueNoise is smooth noise on a unit lattice: the raw material for anything
// that has to look grown rather than drawn.
func valueNoise(x, y float64, seed uint32) float64 {
	xi, yi := int(math.Floor(x)), int(math.Floor(y))
	fx, fy := x-float64(xi), y-float64(yi)
	ux := fx * fx * (3 - 2*fx)
	uy := fy * fy * (3 - 2*fy)
	a := hash2(xi, yi, seed)
	b := hash2(xi+1, yi, seed)
	c := hash2(xi, yi+1, seed)
	d := hash2(xi+1, yi+1, seed)
	return (a*(1-ux)+b*ux)*(1-uy) + (c*(1-ux)+d*ux)*uy
}

// grimeTexture is the dirt on the flagstones.
//
// It exists because nineteen metres of one tiling texture, repeated 4.75 times,
// reads as wallpaper: the eye finds the tile grid in a second and after that the
// floor is a pattern sliding under the fox, which is exactly what a "background"
// looks like when it is only a bitmap. One low-frequency layer of soot at a
// different scale breaks the grid, and it costs one alpha quad.
func grimeTexture() *gfx3d.Texture {
	const n = 160
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx := float64(x) / n * 3
			fy := float64(y) / n * 3
			v := valueNoise(fx, fy, 7)*0.5 + valueNoise(fx*2.1, fy*2.1, 11)*0.3 +
				valueNoise(fx*4.3, fy*4.3, 23)*0.2
			// Wipe the centre of the arena a little cleaner than the corners: the
			// fight happens there, and a floor that is evenly filthy everywhere is
			// another regular pattern.
			dx := float64(x)/n - 0.5
			dy := float64(y)/n - 0.5
			mid := clamp01((math.Hypot(dx, dy) - 0.18) / 0.42)
			a := clamp01((v-0.42)*2.2) * 0.62 * (0.35 + 0.65*mid)
			if a <= 0.002 {
				continue
			}
			c := mix(color.RGBA{18, 13, 11, 255}, color.RGBA{52, 30, 18, 255}, clamp01(v*1.1))
			blend(t, x, y, c, a)
		}
	}
	return t
}

// emblemTexture is the ring cut into the middle of the arena: the room is called
// the Ember Ring, and until now that name was only in the menu.
//
// Drawn in bands so it reads at 480x270: a thick outer ring, twelve ticks, four
// long spokes and a small centre mark. Anything finer disappears at this
// resolution, which is why it is not a logo.
func emblemTexture() *gfx3d.Texture {
	const n = 256
	t := tex(n, n)
	clear(t, color.RGBA{0, 0, 0, 0})
	c := float64(n) / 2
	warm := color.RGBA{206, 122, 62, 255}
	dimWarm := color.RGBA{150, 84, 44, 255}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx := (float64(x) + 0.5 - c) / c
			// The camera looks down at an angle, so a circle on the floor is an
			// ellipse in the picture. Squash it here and it comes out round.
			dy := (float64(y) + 0.5 - c) / c * 1.06
			r := math.Hypot(dx, dy)
			if r > 1 {
				continue
			}
			ang := math.Atan2(dy, dx)
			a := 0.0
			col := warm
			// Outer ring.
			if d := math.Abs(r - 0.86); d < 0.035 {
				a = 0.62 * clamp01((0.035-d)/0.012)
			}
			// Inner hairline.
			if d := math.Abs(r - 0.70); d < 0.009 {
				a = math.Max(a, 0.40*clamp01((0.009-d)/0.004))
			}
			// Twelve ticks between the two rings.
			if r > 0.70 && r < 0.86 {
				tick := math.Abs(math.Sin(ang * 6)) // twelve, both sides of the axis
				if tick < 0.10 {
					a = math.Max(a, 0.46*clamp01((0.10-tick)/0.04))
					col = dimWarm
				}
			}
			// Four long spokes out to the edge, on the diagonals so they never line
			// up with the tile grid.
			if r > 0.10 && r < 0.66 {
				spoke := math.Abs(math.Sin(ang*2 + math.Pi/4))
				if spoke < 0.030 {
					a = math.Max(a, 0.34*clamp01((0.030-spoke)/0.012))
					col = dimWarm
				}
			}
			// The centre mark.
			if d := math.Abs(r - 0.11); d < 0.018 {
				a = math.Max(a, 0.5*clamp01((0.018-d)/0.008))
			}
			if a > 0.004 {
				blend(t, x, y, col, a)
			}
		}
	}
	return t
}
