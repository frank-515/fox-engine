package game

// Art for Splinter: five zone palettes cut from three CC0 ambientCG marble
// textures, and everything a marble cannot buy — glass, crystal, the metal ball,
// shards, light strips, glows — generated at startup. The repository carries
// six PNGs and the code paints the rest, so the look is reproducible on any
// checkout and the credits fit in one paragraph (assets/CREDITS.md).

import (
	"image/color"
	"math"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// zoneStyle is the look of one stretch of corridor. A zone changes more than a
// tint: the marble, the light that fills the hall, the glass, and the accent
// the lamps throw. That is the art direction's whole answer to the original's
// single grey tube — every checkpoint is a room you have not seen before.
type zoneStyle struct {
	name    string
	latin   string
	sky     color.RGBA // the far end of the hall, and the window background
	glass   color.RGBA
	glow    color.RGBA // accent: light strip, lamps, crystal halo
	wall    color.RGBA
	floor   color.RGBA
	trim    color.RGBA
	ambient float64
	hemi    float64
	tex     int // 0 marble, 1 sand, 2 slate
}

var zoneStyles = []zoneStyle{
	{
		name: "象牙前厅", latin: "IVORY ATRIUM",
		sky:     color.RGBA{14, 18, 28, 255},
		glass:   color.RGBA{112, 206, 255, 255},
		glow:    color.RGBA{255, 198, 116, 255},
		wall:    color.RGBA{200, 192, 178, 255},
		floor:   color.RGBA{172, 160, 142, 255},
		trim:    color.RGBA{188, 140, 74, 255},
		ambient: 0.22, hemi: 0.55, tex: 0,
	},
	{
		name: "金沙长廊", latin: "AMBER GALLERY",
		sky:     color.RGBA{30, 14, 8, 255},
		glass:   color.RGBA{112, 240, 226, 255},
		glow:    color.RGBA{255, 150, 70, 255},
		wall:    color.RGBA{255, 206, 150, 255},
		floor:   color.RGBA{255, 162, 98, 255},
		trim:    color.RGBA{152, 80, 38, 255},
		ambient: 0.24, hemi: 0.50, tex: 1,
	},
	{
		name: "青玉温室", latin: "JADE CONSERVATORY",
		sky:     color.RGBA{6, 24, 22, 255},
		glass:   color.RGBA{150, 255, 200, 255},
		glow:    color.RGBA{90, 255, 176, 255},
		wall:    color.RGBA{122, 192, 162, 255},
		floor:   color.RGBA{92, 152, 132, 255},
		trim:    color.RGBA{214, 236, 190, 255},
		ambient: 0.24, hemi: 0.55, tex: 0,
	},
	{
		name: "暮光紫晶", latin: "VIOLET VAULT",
		sky:     color.RGBA{12, 8, 28, 255},
		glass:   color.RGBA{216, 152, 255, 255},
		glow:    color.RGBA{166, 122, 255, 255},
		wall:    color.RGBA{236, 216, 255, 255},
		floor:   color.RGBA{162, 142, 232, 255},
		trim:    color.RGBA{212, 174, 255, 255},
		ambient: 0.30, hemi: 0.35, tex: 2,
	},
	{
		name: "熔金回廊", latin: "GILDED HALL",
		sky:     color.RGBA{26, 16, 6, 255},
		glass:   color.RGBA{255, 222, 152, 255},
		glow:    color.RGBA{255, 188, 82, 255},
		wall:    color.RGBA{255, 216, 142, 255},
		floor:   color.RGBA{196, 124, 62, 255},
		trim:    color.RGBA{255, 204, 96, 255},
		ambient: 0.23, hemi: 0.50, tex: 1,
	},
}

// artSet is every texture the game can draw, plus the materials resolved for
// each zone. Nothing here touches the GPU until Draw; the textures are plain
// byte grids until gfx3d samples them.
type artSet struct {
	tex [3]*gfx3d.Texture
	nrm [3]*gfx3d.Texture

	glass *gfx3d.Texture
	facet *gfx3d.Texture
	ball  *gfx3d.Texture
	shard *gfx3d.Texture
	glow  *gfx3d.Texture
	orb   *gfx3d.Texture
	strip *gfx3d.Texture
	mats  [5]zoneMats
	// shared across zones: the ball, the shard and the halo of a crystal.
	ballMat  gfx3d.Material
	ballMats [4]gfx3d.Material // 0 steel, 1 gold, 2 rose, 3 cyan (medal unlocks)
	shardMat gfx3d.Material
	orbMat   gfx3d.Material
	glowMat  gfx3d.Material
	dustMat  gfx3d.Material
	loaded   bool
}

// zoneMats is one zone's resolved materials: a wall, floor, ceiling, trim,
// glass, frame and light strip, all derived from the same marble so the room
// reads as one carved block.
type zoneMats struct {
	floor, wall, ceil, trim gfx3d.Material
	glass, frame, strip     gfx3d.Material
	crystal, halo           gfx3d.Material
	glassDark               gfx3d.Material
	// atmosphere: wall sconces and pendants, the pool of light under the
	// ceiling strip, and the soft glow that closes the far end of the hall.
	lamp, floorGlow, portal gfx3d.Material
	inlay                   gfx3d.Material // glowing brass line set into the floor
}

func (a *artSet) load(dir string) {
	load := func(name string, fallback color.RGBA) *gfx3d.Texture {
		t, err := gfx3d.LoadTexture(dir + "/tex/" + name)
		if err != nil {
			t = gfx3d.NewTexture(4, 4)
			t.Fill(fallback)
			t.InvalidateMips()
		}
		return t
	}
	flatN := color.RGBA{128, 128, 255, 255}
	a.tex[0] = load("marble.png", color.RGBA{230, 226, 218, 255})
	a.nrm[0] = load("marble_n.png", flatN)
	a.tex[1] = load("sand.png", color.RGBA{212, 190, 170, 255})
	a.nrm[1] = load("sand_n.png", flatN)
	a.tex[2] = load("slate.png", color.RGBA{54, 52, 58, 255})
	a.nrm[2] = load("slate_n.png", flatN)

	a.glass = glassTex()
	a.facet = facetTex()
	a.ball = ballTex()
	a.shard = shardTex()
	a.glow = radialTex(32, color.RGBA{255, 255, 255, 255}, color.RGBA{255, 255, 255, 0})
	a.orb = orbTex(32)
	a.strip = stripTex()

	for i, z := range zoneStyles {
		a.mats[i] = a.zoneMats(z)
	}
	a.ballMat = gfx3d.Material{Texture: a.ball, Smooth: true, Unlit: true}
	a.ballMats[0] = a.ballMat
	tints := [4][3]float64{{1, 1, 1}, {1.22, 1.0, 0.60}, {1.22, 0.78, 0.90}, {0.68, 0.98, 1.22}}
	for k := 1; k < 4; k++ {
		tint := tints[k]
		a.ballMats[k] = gfx3d.Material{Texture: ballTexTint(tint[0], tint[1], tint[2]), Smooth: true, Unlit: true}
	}
	a.shardMat = gfx3d.Material{Texture: a.shard, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true}
	a.glowMat = gfx3d.Material{Texture: a.glow, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true}
	a.orbMat = gfx3d.Material{Texture: a.orb, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true}
	a.dustMat = gfx3d.Material{Texture: a.glow, Color: color.RGBA{132, 120, 100, 255}, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true}
	a.loaded = true
}

// zoneMats resolves one zone's palette into gfx3d materials.
func (a *artSet) zoneMats(z zoneStyle) zoneMats {
	t, n := a.tex[z.tex], a.nrm[z.tex]
	lit := func(c color.RGBA, strength float64) gfx3d.Material {
		return gfx3d.Material{
			Texture: t, Color: c, NormalMap: n, NormalStrength: strength, Smooth: true,
		}
	}
	// The ceiling takes a shade off the wall colour: a room is darker overhead,
	// and the same flat tint reading twice made the two planes one.
	ceil := mulColor(z.wall, 0.62)
	// Frame metal: polished brass cut from the trim marble, a shade brighter and
	// warmer than the pilasters so every sheet sits in a lit metal setting.
	frame := mixColor(mulColor(z.trim, 0.92), color.RGBA{255, 232, 176, 255}, 0.22)
	frame.A = 255
	return zoneMats{
		floor: lit(z.floor, 0.55),
		wall:  lit(z.wall, 0.45),
		ceil:  lit(ceil, 0.30),
		trim:  lit(z.trim, 0.20),
		glass: gfx3d.Material{
			Texture: a.glass, Color: z.glass, Blend: gfx3d.BlendAlpha,
			DoubleSided: true, Smooth: true, Unlit: true,
		},
		glassDark: gfx3d.Material{
			Texture: a.glass, Color: mulColor(z.glass, 0.72), Blend: gfx3d.BlendAlpha,
			DoubleSided: true, Smooth: true, Unlit: true,
		},
		frame: gfx3d.Material{
			Texture: t, Color: frame, NormalMap: n, NormalStrength: 0.30, Smooth: true,
		},
		strip: gfx3d.Material{
			Texture: a.strip, Color: z.glow, Blend: gfx3d.BlendAdd,
			DoubleSided: true, Smooth: true, Unlit: true,
		},
		crystal: gfx3d.Material{
			Texture: a.facet, Color: mixColor(z.glass, color.RGBA{255, 255, 255, 255}, 0.45),
			DoubleSided: true, Smooth: true,
		},
		halo: gfx3d.Material{
			Texture: a.glow, Color: z.glass, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true,
		},
		lamp: gfx3d.Material{
			Texture: a.glow, Color: mixColor(z.glow, color.RGBA{255, 255, 255, 255}, 0.12),
			Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true,
		},
		floorGlow: gfx3d.Material{
			Texture: a.strip, Color: mulColor(z.glow, 0.14),
			Blend: gfx3d.BlendAdd, DoubleSided: true, Smooth: true, Unlit: true,
		},
		inlay: gfx3d.Material{
			Texture: a.strip, Color: mulColor(z.glow, 0.55),
			Blend: gfx3d.BlendAdd, DoubleSided: true, Smooth: true, Unlit: true,
		},
		portal: gfx3d.Material{
			Texture: a.glow, Color: mulColor(z.glow, 0.34),
			Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true,
		},
	}
}

func mulColor(c color.RGBA, k float64) color.RGBA {
	return color.RGBA{
		uint8(clamp01(float64(c.R)/255*k) * 255),
		uint8(clamp01(float64(c.G)/255*k) * 255),
		uint8(clamp01(float64(c.B)/255*k) * 255),
		c.A,
	}
}

func mixColor(a, b color.RGBA, t float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
}

// glassTex is the pane itself: a crystal-clear sheet with a hard bright rim, a
// softer inner bevel, two diagonal sheen sweeps and a corner glint. Unlit and
// tinted per zone: the rim and bevel are what make a pane read against a
// bright marble wall, and the clear centre is what keeps it glass.
func glassTex() *gfx3d.Texture {
	const n = 64
	t := gfx3d.NewTexture(n, n)
	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) / n
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) / n
			// Base film: thin and clear, a little heavier towards the floor.
			a := 0.15 + 0.11*v
			edge := math.Min(math.Min(u, 1-u), math.Min(v, 1-v))
			// Hard outer rim plus an inner bevel: the double line of a cut edge.
			rim := math.Exp(-math.Pow(edge/0.030, 2))
			bevel := math.Exp(-math.Pow((edge-0.088)/0.028, 2)) * 0.40
			// Diagonal specular sweeps: one narrow bright, one wide faint.
			s := u*0.58 + v*0.82
			sheen := math.Exp(-math.Pow((s-0.34)/0.028, 2))*0.62 +
				math.Exp(-math.Pow((s-0.66)/0.055, 2))*0.30 +
				math.Exp(-math.Pow((s-0.50)/0.20, 2))*0.10
			// Corner glint, where light pools in the pane.
			glint := math.Exp(-(math.Pow((u-0.84)/0.09, 2) + math.Pow((v-0.82)/0.12, 2))) * 0.38
			// Faint central seam: the sheet reads as a pair of panes, not one wash.
			seam := math.Exp(-math.Pow((u-0.5)/0.008, 2)) * 0.14
			a += rim*0.92 + bevel + sheen*0.88 + glint + seam
			if a > 0.96 {
				a = 0.96
			}
			hi := clamp01(rim*1.0 + bevel*0.7 + sheen*1.05 + glint*1.2)
			r := 0.64 + 0.36*hi
			g := 0.85 + 0.15*hi
			b := 1.0
			t.Set(x, y, color.RGBA{
				R: uint8(clamp01(r) * 255), G: uint8(clamp01(g) * 255), B: uint8(clamp01(b) * 255),
				A: uint8(clamp01(a) * 255),
			})
		}
	}
	t.InvalidateMips()
	return t
}

// facetTex is the crystal's surface: bright at the crown, deeper at the foot,
// with one diagonal cut of light so an octahedron reads as cut glass when lit.
func facetTex() *gfx3d.Texture {
	const n = 16
	t := gfx3d.NewTexture(n, n)
	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) / n
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) / n
			k := 1.0 - 0.42*v
			k += math.Exp(-math.Pow((u*0.7+v*0.7-0.55)/0.10, 2)) * 0.35
			k = clamp01(k)
			t.Set(x, y, color.RGBA{uint8(k * 255), uint8(k * 255), uint8(k * 255), 255})
		}
	}
	t.InvalidateMips()
	return t
}

// ballTex is the steel ball: a shaded sphere with the key light at the upper
// left and a cool rim at the bottom right. Painted into the texture because a
// billboard is lit like a card, and a ball must not be.
func ballTex() *gfx3d.Texture { return ballTexTint(1, 1, 1) }

// ballTexTint paints the steel ball with per-channel gains, the way a different
// alloy would read under the same light.
func ballTexTint(rk, gk, bk float64) *gfx3d.Texture {
	const n = 32
	t := gfx3d.NewTexture(n, n)
	lx, ly, lz := -0.45, -0.55, 0.70
	ll := math.Sqrt(lx*lx + ly*ly + lz*lz)
	lx, ly, lz = lx/ll, ly/ll, lz/ll
	for y := 0; y < n; y++ {
		dy := (float64(y)+0.5)/n*2 - 1
		for x := 0; x < n; x++ {
			dx := (float64(x)+0.5)/n*2 - 1
			d := math.Sqrt(dx*dx + dy*dy)
			if d > 1.0 {
				t.Set(x, y, color.RGBA{0, 0, 0, 0})
				continue
			}
			nz := math.Sqrt(math.Max(0, 1-d*d))
			diff := math.Max(0, dx*lx+dy*ly+nz*lz)
			// Blinn-ish specular from the same direction, plus a tight glint.
			hx, hy, hz := lx, ly, lz+1
			hl := math.Sqrt(hx*hx + hy*hy + hz*hz)
			ndh := math.Max(0, (dx*hx+dy*hy+nz*hz)/hl)
			spec := math.Pow(ndh, 42)*1.25 + math.Pow(ndh, 9)*0.18
			rim := math.Pow(1-nz, 2.4) * 0.55
			base := 0.20 + 0.62*diff
			r := base*0.84 + spec + rim*0.35
			g := base*0.90 + spec + rim*0.62
			b := base*0.98 + spec + rim*0.95
			// A soft outline keeps the ball visible against the bright zones.
			a := clamp01((1 - d) / 0.10)
			t.Set(x, y, color.RGBA{
				R: uint8(clamp01(r*rk) * 255), G: uint8(clamp01(g*gk) * 255), B: uint8(clamp01(b*bk) * 255),
				A: uint8(a * 255),
			})
		}
	}
	t.InvalidateMips()
	return t
}

// shardTex is one sliver of broken glass: a bright wedge, drawn additively so
// alpha is really "how much light this sliver catches".
func shardTex() *gfx3d.Texture {
	const n = 16
	t := gfx3d.NewTexture(n, n)
	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) / n // 0 top .. 1 bottom
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) / n
			// Triangle: apex at top centre, base along the bottom.
			half := 0.46 * v
			d := math.Abs(u - 0.5)
			a := 0.0
			if d < half {
				k := 1 - d/math.Max(half, 1e-6)
				a = 0.30 + 0.70*k
				a *= 0.55 + 0.45*(1-v)
				// Bright leading edge.
				if half-d < 0.06 || v > 0.9 {
					a = math.Min(1, a+0.35)
				}
			}
			t.Set(x, y, color.RGBA{
				R: uint8(clamp01(a) * 235), G: uint8(clamp01(a) * 248), B: uint8(clamp01(a) * 255),
				A: uint8(clamp01(a) * 255),
			})
		}
	}
	t.InvalidateMips()
	return t
}

// radialTex is a soft disc: a glow, a halo, a lamp bloom.
func radialTex(n int, core, edge color.RGBA) *gfx3d.Texture {
	t := gfx3d.NewTexture(n, n)
	for y := 0; y < n; y++ {
		dy := (float64(y)+0.5)/float64(n)*2 - 1
		for x := 0; x < n; x++ {
			dx := (float64(x)+0.5)/float64(n)*2 - 1
			d := math.Sqrt(dx*dx + dy*dy)
			a := math.Exp(-d * d * 3.6)
			if d > 0.98 {
				a = 0
			}
			t.Set(x, y, color.RGBA{
				R: uint8(clamp01(float64(core.R)/255*a) * 255),
				G: uint8(clamp01(float64(core.G)/255*a) * 255),
				B: uint8(clamp01(float64(core.B)/255*a) * 255),
				A: uint8(clamp01(a) * 255),
			})
		}
	}
	t.InvalidateMips()
	return t
}

// orbTex is a power-up: a bright core inside a thin ring, so it reads as "shoot
// this" rather than "another crystal".
func orbTex(n int) *gfx3d.Texture {
	t := gfx3d.NewTexture(n, n)
	for y := 0; y < n; y++ {
		dy := (float64(y)+0.5)/float64(n)*2 - 1
		for x := 0; x < n; x++ {
			dx := (float64(x)+0.5)/float64(n)*2 - 1
			d := math.Sqrt(dx*dx + dy*dy)
			core := math.Exp(-d * d * 14)
			ring := math.Exp(-math.Pow((d-0.66)/0.08, 2)) * 0.85
			a := clamp01(core + ring)
			if d > 0.97 {
				a = 0
			}
			t.Set(x, y, color.RGBA{255, 255, 255, uint8(a * 255)})
		}
	}
	t.InvalidateMips()
	return t
}

// stripTex is the ceiling light: a bright band down the middle of the quad,
// fading to nothing at its edges. Tiled along the corridor, it is the single
// strongest perspective cue in the game.
func stripTex() *gfx3d.Texture {
	const w, h = 8, 8
	t := gfx3d.NewTexture(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / w
			a := math.Exp(-math.Pow((u-0.5)/0.24, 2))
			a = clamp01(a * 0.95)
			t.Set(x, y, color.RGBA{255, 255, 255, uint8(a * 255)})
		}
	}
	t.InvalidateMips()
	return t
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

func lerp(a, b, t float64) float64 { return a + (b-a)*t }
