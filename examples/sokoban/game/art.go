package game

// Procedural art for 狐狸推箱子.
//
// Like the platformer demo, this game ships zero asset files: every pixel is
// generated here at boot from a warm little palette. That keeps the demo
// runnable from a bare checkout and makes the whole look one file to tweak.
//
// The sprites are painted into a plain Go pixel buffer (pix) and only uploaded
// as ebiten images at the end (render.ImageFromPixels): an ebiten.Image can be
// written before the loop starts but never read back, while a Go buffer can be
// inspected and mirrored freely. Tiles are painted by pixel loops (so a rounded
// corner or a scalloped rug is exact), and the fox is a 24x24 character map
// written out as text so its silhouette can be read and edited like ASCII art.

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/pkg/render"
)

// palette is the whole mood: cream paper, honey wood, terracotta brick and a
// marmalade fox.
var (
	colBGTop     = color.RGBA{0xFA, 0xF1, 0xE3, 0xFF}
	colBGBottom  = color.RGBA{0xF1, 0xDB, 0xBE, 0xFF}
	colSun       = color.RGBA{0xFF, 0xE7, 0xC2, 0x66}
	colCloud     = color.RGBA{0xFF, 0xFB, 0xF2, 0xCC}
	colInk       = color.RGBA{0x5C, 0x3E, 0x2E, 0xFF}
	colInkSoft   = color.RGBA{0x97, 0x76, 0x60, 0xFF}
	colPanel     = color.RGBA{0xFF, 0xF9, 0xEF, 0xF2}
	colPanelLine = color.RGBA{0xE8, 0xCD, 0xAD, 0xFF}
	colPanelShad = color.RGBA{0xD8, 0xB9, 0x97, 0x99}
	colAccent    = color.RGBA{0xE8, 0x87, 0x55, 0xFF}
	colGold      = color.RGBA{0xF6, 0xC4, 0x53, 0xFF}
	colHeart     = color.RGBA{0xF0, 0x8F, 0x8F, 0xFF}

	colFloorA = color.RGBA{0xF0, 0xDA, 0xB6, 0xFF}
	colFloorB = color.RGBA{0xEA, 0xD0, 0xA9, 0xFF}
	colPlank  = color.RGBA{0xDC, 0xBE, 0x95, 0xFF}
	colPetal  = color.RGBA{0xFF, 0xF4, 0xE2, 0xFF}

	colWall      = color.RGBA{0xDD, 0xA8, 0x86, 0xFF}
	colWallLight = color.RGBA{0xEF, 0xC4, 0xA4, 0xFF}
	colWallDark  = color.RGBA{0xC0, 0x8B, 0x6B, 0xFF}
	colMortar    = color.RGBA{0xB1, 0x7E, 0x62, 0xFF}

	colRugOuter = color.RGBA{0xF3, 0xA6, 0x7D, 0xFF}
	colRugMid   = color.RGBA{0xFF, 0xD6, 0xB2, 0xFF}
	colRugDot   = color.RGBA{0xFF, 0xEC, 0xD4, 0xFF}

	colCrate     = color.RGBA{0xC9, 0x8F, 0x5A, 0xFF}
	colCrateLite = color.RGBA{0xDF, 0xAE, 0x7C, 0xFF}
	colCrateDark = color.RGBA{0x8B, 0x5A, 0x39, 0xFF}
	colCrateLine = color.RGBA{0xA9, 0x71, 0x44, 0xFF}
	colBow       = color.RGBA{0xF2, 0x8B, 0x9B, 0xFF}
	colBowDark   = color.RGBA{0xD2, 0x69, 0x7C, 0xFF}
	colGlow      = color.RGBA{0xFF, 0xE3, 0x9C, 0xFF}

	colShadow0 = color.RGBA{0x5C, 0x3E, 0x2E, 0x28}
)

// foxPalette maps the letters of the character maps below to colours.
var foxPalette = map[byte]color.RGBA{
	'o': {0xE8, 0x8A, 0x42, 255}, // marmalade coat
	'd': {0xCB, 0x6D, 0x2E, 255}, // shadow / outline
	'c': {0xFF, 0xEA, 0xCF, 255}, // cream muzzle and belly
	'k': {0x4E, 0x30, 0x21, 255}, // eyes and nose
	'w': {0xFF, 0xFF, 0xFF, 255}, // eye shine
	'p': {0xF6, 0xB3, 0xA8, 255}, // cheek blush
	't': {0xFF, 0xE0, 0xB8, 255}, // tail tip
}

// foxMap is a 24x24 character map. '.' is transparent. Every row is exactly 24
// runes; TestSpriteSheet checks that, so a miscounted row fails the build rather
// than drawing a fox with a missing ear.
type foxMap []string

func (m foxMap) image() *ebiten.Image { return m.draw(false) }

// mirrored paints the map flipped left-to-right. Doing the flip while painting
// (rather than reading pixels back from a finished ebiten.Image) keeps every
// sprite buildable before the game loop starts, which is where NewWorld runs.
func (m foxMap) mirrored() *ebiten.Image { return m.draw(true) }

func (m foxMap) draw(flip bool) *ebiten.Image {
	p := newPix(tile, tile)
	for y, row := range m {
		for x, ch := range []byte(row) {
			if c, ok := foxPalette[ch]; ok {
				px := x
				if flip {
					px = tile - 1 - x
				}
				p.set(px, y, c)
			}
		}
	}
	return p.image()
}

// The fox facing the camera (down). 24 columns, 24 rows.
var foxDownSrc = foxMap{
	"........................",
	".....dd..........dd.....",
	"....oooo........oooo....",
	"...ooooo........ooooo...",
	"...oopoo........oopoo...",
	"..oooooooooooooooooooo..",
	"..oooooooooooooooooooo..",
	"..oooooooooooooooooooo..",
	"..ooooowkoooooooowkoooo.",
	"..oooookkkooooookkkoooo.",
	"..ooopoooccccccccooopoo.",
	"..ooooocccckkccccoooooo.",
	"..oooooooccddcccooooooo.",
	"...oooooccccddddccoooooo",
	"....ooooooccccddddooooo.",
	".....ooccccccddddccoo...",
	".....oooooooooooooooo...",
	".....oooccccccccoooo....",
	".....oooccccccccoooo....",
	".....oooccccccccoooo....",
	".....oooccccccccoooo....",
	"......dddd....dddd......",
	"........................",
	"........................",
}

// The fox seen from behind (up): the same head with ears and no face.
var foxUpSrc = foxMap{
	"........................",
	".....dd..........dd.....",
	"....oooo........oooo....",
	"...ooooo........ooooo...",
	"...oopoo........oopoo...",
	"..oooooooooooooooooooo..",
	"..oooooooooooooooooooo..",
	"..oooooooooooooooooooo..",
	"..oooooooooooooooooooo..",
	"..oooooooooooooooooooo..",
	"..oooooooooooooooooooo..",
	"..oooooooooooooooooooo..",
	"..oooooooooooooooooooo..",
	"...oooooooooooooooooo...",
	"....oooooooooooooooo....",
	".....oooooooooooooo.....",
	".....oooooooooooooooo...",
	".....oooccccccccoooo....",
	".....oooccccccccoooo....",
	".....oooccccccccoooo....",
	".....oooccccccccoooo....",
	"......dddd....dddd......",
	"........................",
	"........................",
}

// The fox in profile (left). The right-facing frames are this map mirrored, so
// the two profiles can never drift apart.
var foxLeftSrc = foxMap{
	"........................",
	"........dd..............",
	".......oooo.............",
	"......ooooo.............",
	"......oopoo.............",
	".....ooooooo............",
	"....ooooooooo...........",
	"...ooooooooooo..........",
	"...owkoooooooo..........",
	"...okkkooooooo..........",
	"..cccccooooooo....tt....",
	".ccccccooopoooo..tto....",
	".cckkccoooopooo..tto....",
	"..ccddcoooooooo..ooooo..",
	"...ccccoooooooooooooooo.",
	"....cccoooooooooooooooo.",
	".....cccooooooooooooooo.",
	".....cccoooooooooooooo..",
	".....cccooooooooooooo...",
	".....cccoooooooooooo....",
	".....cccooooooooooo.....",
	"......dddd...ddddd......",
	"........................",
	"........................",
}

// art holds every generated texture. Built once per world; nothing here changes
// at runtime, so a frame is pure arithmetic over these images.
type art struct {
	floor  [4]*ebiten.Image // four variations cycled by cell hash
	wall   [2]*ebiten.Image
	rug    *ebiten.Image
	crate  *ebiten.Image
	boxed  *ebiten.Image // a crate that reached its rug
	fox    [4]*ebiten.Image
	heart  *ebiten.Image
	spark  *ebiten.Image
	shadow *ebiten.Image
}

// Direction indices for the fox sprite and facing.
const (
	dirDown = iota
	dirUp
	dirLeft
	dirRight
)

func newArt() *art {
	a := &art{
		rug:    rugTile(),
		crate:  crateTile(false),
		boxed:  crateTile(true),
		heart:  heartSprite(),
		spark:  sparkSprite(),
		shadow: shadowSprite(),
	}
	for i := 0; i < 4; i++ {
		a.floor[i] = floorTile(i)
	}
	a.wall[0] = wallTile(0)
	a.wall[1] = wallTile(1)
	down := foxDownSrc.image()
	up := foxUpSrc.image()
	left := foxLeftSrc.image()
	a.fox[dirDown] = down
	a.fox[dirUp] = up
	a.fox[dirLeft] = left
	a.fox[dirRight] = foxLeftSrc.mirrored()
	return a
}

// pix is a plain Go pixel buffer. Sprites are painted here and uploaded as one
// ebiten image at the end: the buffer is readable and writable at any time,
// including before the game loop starts, which an ebiten.Image is not.
type pix struct {
	w, h int
	px   []color.RGBA
}

func newPix(w, h int) *pix { return &pix{w: w, h: h, px: make([]color.RGBA, w*h)} }

// set paints one pixel, ignoring points outside the buffer.
func (p *pix) set(x, y int, c color.RGBA) {
	if x < 0 || y < 0 || x >= p.w || y >= p.h {
		return
	}
	p.px[y*p.w+x] = c
}

// fill paints a rectangle of pixels, clipped to the buffer.
func (p *pix) fill(x, y, w, h int, c color.RGBA) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			p.set(xx, yy, c)
		}
	}
}

func (p *pix) image() *ebiten.Image { return render.ImageFromPixels(p.w, p.h, p.px) }

// floorTile paints one 24x24 honey-coloured plank tile. The four variants share
// a palette and differ only in where the seams and the odd little flower fall,
// which is enough that a floor does not read as a repeating stamp.
func floorTile(variant int) *ebiten.Image {
	p := newPix(tile, tile)
	base := colFloorA
	if variant%2 == 1 {
		base = colFloorB
	}
	p.fill(0, 0, tile, tile, base)
	// Two plank seams per tile, offset per variant so neighbours stagger.
	seams := []int{7, 15}
	if variant == 1 || variant == 3 {
		seams = []int{11, 19}
	}
	for _, y := range seams {
		p.fill(0, y, tile, 1, colPlank)
	}
	// One vertical butt joint per plank row, also staggered.
	jx := []int{6, 17, 11, 3}[variant%4]
	p.fill(jx, 0, 1, seams[0], colPlank)
	p.fill((jx+9)%tile, seams[0]+1, 1, seams[1]-seams[0]-1, colPlank)
	p.fill((jx+17)%tile, seams[1]+1, 1, tile-seams[1]-1, colPlank)
	if variant == 2 || variant == 3 {
		// A tiny daisy in the corner: five cream petals around a gold heart.
		cx, cy := 18, 4
		if variant == 2 {
			cx, cy = 4, 19
		}
		petals := [][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}, {1, -1}}
		for _, pt := range petals {
			p.set(cx+pt[0], cy+pt[1], colPetal)
		}
		p.set(cx, cy, colGold)
	}
	// A one-pixel warm sheen along the top-left gives the wood some softness.
	p.set(0, 0, color.RGBA{base.R + 6, base.G + 6, base.B + 6, 255})
	return p.image()
}

// wallTile paints a warm crumbly biscuit-brick wall: three courses of bricks,
// running bond, with a lit top edge and a shaded bottom edge.
func wallTile(variant int) *ebiten.Image {
	p := newPix(tile, tile)
	p.fill(0, 0, tile, tile, colWall)
	// Horizontal mortar every 8 px.
	for _, y := range []int{7, 15, 23} {
		p.fill(0, y, tile, 1, colMortar)
	}
	// Vertical joints, offset by half a brick on alternate courses.
	for course := 0; course < 3; course++ {
		y0 := course * 8
		joints := []int{11}
		if (course+course+variant)%2 == 0 {
			joints = []int{5, 17}
		}
		for _, x := range joints {
			p.fill(x, y0, 1, 7, colMortar)
		}
		// Top highlight and bottom shade give each course a little roundness.
		p.fill(0, y0, tile, 1, colWallLight)
		p.fill(0, y0+6, tile, 1, colWallDark)
	}
	// A few light catch pixels, one per brick, deterministic per variant.
	for i := 0; i < 3; i++ {
		x := (variant*7 + i*11) % (tile - 4)
		p.set(x+2, i*8+2, colWallLight)
	}
	return p.image()
}

// rugTile paints the target: a round scalloped rug in coral and cream, with a
// gold button in the middle. A box on a rug is the goal, so the rug has to read
// as "this is a happy place for a crate" from across the room.
func rugTile() *ebiten.Image {
	p := newPix(tile, tile)
	cx, cy := 11.5, 11.5
	for y := 0; y < tile; y++ {
		for x := 0; x < tile; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			d2 := dx*dx + dy*dy
			switch {
			case d2 <= 11.2*11.2:
				// Scalloped rim: every eighth of the circle a cream dot sits on
				// the edge, so the rug reads as woven rather than a flat disc.
				ang := math.Atan2(dy, dx)
				seg := int((ang + 3.14159265) / (3.14159265 / 8))
				if d2 > 8.4*8.4 && d2 <= 11.2*11.2 && seg%2 == 0 {
					p.set(x, y, colRugDot)
				} else {
					p.set(x, y, colRugOuter)
				}
			case d2 <= 8.4*8.4:
				p.set(x, y, colRugMid)
			case d2 <= 3.2*3.2:
				p.set(x, y, colGold)
			}
		}
	}
	// A tiny highlight on the gold button.
	p.set(11, 10, color.RGBA{0xFF, 0xE2, 0x9C, 255})
	return p.image()
}

// crateTile paints the wooden crate. The plain version is a little box with
// planks and corner nails; the done version gets a pink bow on top and a pale
// glow rim, because a crate that reached its rug deserves a small celebration.
func crateTile(done bool) *ebiten.Image {
	p := newPix(tile, tile)
	base := colCrate
	if done {
		base = color.RGBA{0xD4, 0x9C, 0x66, 255}
	}
	// Soft drop shadow under the box.
	p.fill(4, 21, 16, 2, colShadow0)
	// Body 16x16 with clipped corners, so the crate reads as soft rather than
	// pixel-sharp.
	for y := 4; y < 20; y++ {
		for x := 4; x < 20; x++ {
			corner := (x == 4 || x == 19) && (y == 4 || y == 19)
			if corner {
				continue
			}
			c := base
			switch {
			case y == 4 || x == 4:
				c = colCrateLite // lit top-left edge
			case y == 19 || x == 19:
				c = colCrateDark // shaded bottom-right edge
			}
			p.set(x, y, c)
		}
	}
	// Horizontal plank lines and a lit centre board.
	for _, y := range []int{9, 14} {
		p.fill(5, y, 14, 1, colCrateLine)
	}
	p.fill(5, 5, 14, 1, colCrateLite)
	// Corner nails.
	for _, pt := range [][2]int{{6, 6}, {17, 6}, {6, 17}, {17, 17}} {
		p.set(pt[0], pt[1], colCrateDark)
	}
	// A little heart stamped on the front plank.
	heart := [][2]int{{0, 0}, {1, 0}, {3, 0}, {4, 0}, {0, 1}, {1, 1}, {2, 1}, {3, 1}, {4, 1}, {1, 2}, {2, 2}, {3, 2}, {2, 3}}
	for _, pt := range heart {
		p.set(9+pt[0], 9+pt[1], colHeart)
	}
	img := p.image()
	if done {
		// Glow rim around the crate: one pale ring outside the shadow.
		ring := color.RGBA{0xFF, 0xE6, 0xA6, 0xCC}
		vector.StrokeRect(img, 2.5, 2.5, 19, 19, 1.2, ring, false)
		// Pink bow on the lid: two loops and a knot.
		for x := 0; x < 6; x++ {
			for y := 0; y < 4; y++ {
				if x+y < 2 || (5-x)+y < 2 {
					continue
				}
				p.set(5+x, 1+y, colBow)
				p.set(13+x, 1+y, colBow)
			}
		}
		p.fill(11, 2, 2, 3, colBowDark)
	}
	return img
}

// shadowSprite is the soft oval under the fox: a 16x6 ellipse of translucent
// warm brown, so the fox looks planted on the floor instead of pasted on it.
func shadowSprite() *ebiten.Image {
	p := newPix(16, 6)
	for y := 0; y < 6; y++ {
		for x := 0; x < 16; x++ {
			dx := (float64(x) + 0.5 - 8) / 8
			dy := (float64(y) + 0.5 - 3) / 3
			d := dx*dx + dy*dy
			if d >= 1 {
				continue
			}
			p.set(x, y, color.RGBA{0x5C, 0x3E, 0x2E, uint8(70 * (1 - d))})
		}
	}
	return p.image()
}

// heartSprite is a tiny 7x6 heart for the clear celebration.
func heartSprite() *ebiten.Image {
	p := newPix(7, 6)
	shape := [][2]int{{1, 0}, {2, 0}, {4, 0}, {5, 0}, {0, 1}, {1, 1}, {2, 1}, {3, 1}, {4, 1}, {5, 1}, {6, 1},
		{0, 2}, {1, 2}, {2, 2}, {3, 2}, {4, 2}, {5, 2}, {6, 2}, {1, 3}, {2, 3}, {3, 3}, {4, 3}, {5, 3}, {2, 4}, {3, 4}, {4, 4}, {3, 5}}
	for _, pt := range shape {
		p.set(pt[0], pt[1], colHeart)
	}
	p.set(1, 1, color.RGBA{0xFF, 0xD6, 0xD6, 255})
	return p.image()
}

// sparkSprite is a four-point sparkle for dust puffs and rug dings.
func sparkSprite() *ebiten.Image {
	p := newPix(7, 7)
	c := color.RGBA{0xFF, 0xF1, 0xC9, 255}
	for i := 0; i < 7; i++ {
		p.set(3, i, c)
		p.set(i, 3, c)
	}
	p.set(3, 3, color.RGBA{0xFF, 0xFF, 0xFF, 255})
	p.set(2, 3, c)
	p.set(4, 3, c)
	p.set(3, 2, c)
	p.set(3, 4, c)
	return p.image()
}
