package game

// Procedural art for the platformer.
//
// The top-down demo loads every pixel from a manifest and a .pak; this one draws
// its own, which is the other half of "the engine is general": a game can be a
// prototype with no asset pipeline at all, and switch to one later without
// changing a line of gameplay code. The shapes are crude on purpose — this exists
// to have frames, layers and a readable silhouette, not to be pretty.

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// palette is the whole look of the game: one sky, one hill, one tree, one ground.
type palette struct {
	Sky, SkyLow color.RGBA
	Hill        color.RGBA
	Tree        color.RGBA
	Ground      color.RGBA
	GroundTop   color.RGBA
	Player      color.RGBA
	PlayerDark  color.RGBA
	Text        color.RGBA
}

// dayPalette is the surface level, cavePalette is the second scene. Two
// palettes, one level builder: the transition between them is what the fade is for.
var (
	dayPalette = palette{
		Sky:        color.RGBA{80, 140, 200, 255},
		SkyLow:     color.RGBA{150, 200, 230, 255},
		Hill:       color.RGBA{70, 110, 120, 255},
		Tree:       color.RGBA{40, 80, 60, 255},
		Ground:     color.RGBA{70, 55, 45, 255},
		GroundTop:  color.RGBA{100, 150, 70, 255},
		Player:     color.RGBA{230, 130, 60, 255},
		PlayerDark: color.RGBA{150, 70, 30, 255},
		Text:       color.RGBA{240, 240, 240, 255},
	}
	cavePalette = palette{
		Sky:        color.RGBA{20, 18, 30, 255},
		SkyLow:     color.RGBA{50, 40, 60, 255},
		Hill:       color.RGBA{40, 35, 55, 255},
		Tree:       color.RGBA{25, 22, 40, 255},
		Ground:     color.RGBA{45, 40, 50, 255},
		GroundTop:  color.RGBA{90, 70, 110, 255},
		Player:     color.RGBA{230, 130, 60, 255},
		PlayerDark: color.RGBA{150, 70, 30, 255},
		Text:       color.RGBA{230, 220, 240, 255},
	}
)

// solid returns a 1x1 white texture. Every rectangle in the game is this texture
// scaled: one texture means every solid-colour draw batches with the others.
func solid() *ebiten.Image {
	img := ebiten.NewImage(1, 1)
	img.Fill(color.White)
	return img
}

// gradient paints a vertical two-colour gradient, the cheapest possible sky.
func gradient(w, h int, top, bottom color.RGBA) *ebiten.Image {
	img := ebiten.NewImage(w, h)
	for y := 0; y < h; y++ {
		t := float64(y) / float64(maxInt(h-1, 1))
		c := color.RGBA{
			R: lerp(top.R, bottom.R, t),
			G: lerp(top.G, bottom.G, t),
			B: lerp(top.B, bottom.B, t),
			A: 255,
		}
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

// hills draws a horizon strip: a row of overlapping silhouettes that tiles
// horizontally, which is what lets a parallax layer repeat.
func hills(w, h int, c color.RGBA, step int, seed int) *ebiten.Image {
	img := ebiten.NewImage(w, h)
	img.Fill(color.RGBA{0, 0, 0, 0})
	for x := 0; x < w; x++ {
		// Two sine terms with different periods: no visible repeat at the tile
		// seam, because the periods divide w exactly.
		t := float64(x) / float64(w)
		base := mathSin(2*3.14159*t*2+float64(seed)) * float64(h) * 0.25
		detail := mathSin(2*3.14159*t*float64(step)+1.7) * float64(h) * 0.12
		top := int(float64(h)*0.45 - base - detail)
		for y := maxInt(top, 0); y < h; y++ {
			img.Set(x, y, c)
		}
	}
	return img
}

// foxStrip draws a four-frame run cycle into one 4x16 texture: the renderer's Src
// rectangle selects a frame, and pkg/anim decides which one. Frame 0 is also the
// idle pose, so a standing fox has a frame to show.
func foxStrip(p palette) *ebiten.Image {
	const frame, frames = 16, 4
	img := ebiten.NewImage(frame*frames, frame)
	body := color.RGBA{p.Player.R, p.Player.G, p.Player.B, 255}
	dark := color.RGBA{p.PlayerDark.R, p.PlayerDark.G, p.PlayerDark.B, 255}
	for f := 0; f < frames; f++ {
		x0 := f * frame
		// Torso.
		fill(img, x0+4, 4, 8, 7, body)
		// Head and ears.
		fill(img, x0+9, 2, 4, 4, body)
		fill(img, x0+9, 1, 1, 2, dark)
		fill(img, x0+12, 1, 1, 2, dark)
		// Tail, one pixel longer on the frames where the legs are together.
		fill(img, x0+2, 6, 2, 2, dark)
		if f == 1 || f == 3 {
			fill(img, x0+1, 5, 1, 2, dark)
		}
		// Legs: two alternating poses across the four frames.
		switch f {
		case 0:
			fill(img, x0+5, 11, 2, 4, dark)
			fill(img, x0+9, 11, 2, 4, dark)
		case 1:
			fill(img, x0+5, 11, 2, 4, dark)
			fill(img, x0+10, 11, 2, 3, dark)
		case 2:
			fill(img, x0+4, 11, 2, 3, dark)
			fill(img, x0+9, 11, 2, 4, dark)
		case 3:
			fill(img, x0+6, 11, 2, 4, dark)
			fill(img, x0+9, 11, 2, 4, dark)
		}
		// Eye.
		img.Set(x0+11, 3, color.RGBA{20, 20, 20, 255})
	}
	return img
}

// fill paints an axis-aligned rectangle inside img, clipped to its bounds.
func fill(img *ebiten.Image, x, y, w, h int, c color.RGBA) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			if xx < 0 || yy < 0 || xx >= img.Bounds().Dx() || yy >= img.Bounds().Dy() {
				continue
			}
			img.Set(xx, yy, c)
		}
	}
}

// animClips builds the two clips the player needs. The frames are cut out of the
// strip, so the clip and the texture cannot disagree about frame size.
func animClips() (idle image.Rectangle, run []image.Rectangle) {
	const size = 16
	idle = image.Rect(0, 0, size, size)
	for i := 0; i < 4; i++ {
		run = append(run, image.Rect(i*size, 0, i*size+size, size))
	}
	return idle, run
}

func lerp(a, b uint8, t float64) uint8 {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return uint8(float64(a) + (float64(b)-float64(a))*t)
}

func mathSin(v float64) float64 {
	// A tiny local sine keeps this file free of a math import that is only used
	// twice; the accuracy needed here is "above zero, below one".
	const (
		pi  = 3.141592653589793
		tau = 2 * pi
	)
	v = v - tau*float64(int(v/tau))
	if v > pi {
		v -= tau
	}
	t := v * v
	return v * (1 - t/6 + t*t/120)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// portrait draws a 40x40 face for the dialogue box: the one piece of art a
// conversation needs to not look like a placeholder. Drawn from the same
// rectangles as everything else, so it changes with the palette and costs no
// asset file.
func portrait(kind string, p palette) *ebiten.Image {
	const n = 40
	img := ebiten.NewImage(n, n)
	bg := color.RGBA{R: 34, G: 32, B: 40, A: 255}
	fill(img, 0, 0, n, n, bg)

	switch kind {
	case "owl":
		body := color.RGBA{R: 126, G: 112, B: 96, A: 255}
		belly := color.RGBA{R: 168, G: 152, B: 128, A: 255}
		eye := color.RGBA{R: 242, G: 216, B: 96, A: 255}
		pupil := color.RGBA{R: 28, G: 24, B: 28, A: 255}
		fill(img, 6, 8, 28, 26, body)    // head
		fill(img, 2, 6, 6, 8, body)      // left tuft
		fill(img, 32, 6, 6, 8, body)     // right tuft
		fill(img, 12, 22, 16, 12, belly) // chest
		fill(img, 11, 13, 8, 8, eye)     // left eye
		fill(img, 21, 13, 8, 8, eye)     // right eye
		fill(img, 14, 16, 3, 3, pupil)
		fill(img, 24, 16, 3, 3, pupil)
		fill(img, 18, 23, 4, 4, eye) // beak
	default:
		fill(img, 8, 10, 24, 22, color.RGBA{R: 122, G: 90, B: 54, A: 255})
	}
	return img
}
