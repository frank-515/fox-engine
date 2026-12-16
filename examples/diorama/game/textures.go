package game

// Procedural textures for the diorama.
//
// They are generated from constants rather than loaded, for one reason: a
// baseline image has to be reproducible on any machine, and a PNG checked into
// the repository would be one more thing to keep in sync with the mesh UVs.

import (
	"image"
	"image/color"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// groundTexture is a 32x32 stone tile: a dark base, a lighter grid line on two
// edges and a few fixed speckles. Repeating it 15 times across the floor gives
// the eye something to read depth by.
func groundTexture() *gfx3d.Texture {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	base := color.NRGBA{R: 46, G: 42, B: 56, A: 255}
	line := color.NRGBA{R: 64, G: 58, B: 76, A: 255}
	speck := color.NRGBA{R: 54, G: 49, B: 64, A: 255}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			c := base
			if x == 0 || y == 0 {
				c = line
			}
			img.SetNRGBA(x, y, c)
		}
	}
	// A fixed speckle pattern: same pixels on every run, which is what a visual
	// baseline needs.
	for _, p := range [][2]int{{7, 11}, {8, 11}, {21, 5}, {22, 6}, {13, 24}, {14, 24}, {27, 29}} {
		img.SetNRGBA(p[0], p[1], speck)
	}
	return gfx3d.TextureFromImage(img)
}

// crateTexture is a 32x32 wooden side: planks with a seam, a diagonal brace and
// a dark border, so the box reads as a box even when the light is flat.
func crateTexture() *gfx3d.Texture {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	plank := color.NRGBA{R: 150, G: 106, B: 62, A: 255}
	plankDark := color.NRGBA{R: 122, G: 84, B: 48, A: 255}
	edge := color.NRGBA{R: 84, G: 58, B: 34, A: 255}
	brace := color.NRGBA{R: 168, G: 124, B: 74, A: 255}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			c := plank
			// Plank seams every eight pixels, with the odd plank darker.
			if y%8 == 7 {
				c = plankDark
			}
			if (y/8)%2 == 1 {
				c = color.NRGBA{R: 138, G: 96, B: 56, A: 255}
			}
			// Diagonal brace across the face.
			if x >= y-4 && x <= y+2 || x >= size-y-3 && x <= size-y+3 {
				c = brace
			}
			// Border.
			if x < 2 || y < 2 || x >= size-2 || y >= size-2 {
				c = edge
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return gfx3d.TextureFromImage(img)
}

// emberTexture is a 12x12 glow: a hot core fading to nothing, with the alpha
// carrying the shape so the billboard blends into the room.
func emberTexture() *gfx3d.Texture {
	const size = 12
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	centre := float64(size-1) / 2
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) - centre
			dy := float64(y) - centre
			d := (dx*dx + dy*dy) / (centre * centre)
			if d > 1 {
				img.SetNRGBA(x, y, color.NRGBA{})
				continue
			}
			// The core is white-hot and the rim is orange: one ramp, no blend
			// modes to explain later.
			a := uint8((1 - d) * 235)
			r := uint8(255)
			g := uint8(150 + 90*(1-d))
			b := uint8(70 + 120*(1-d)*(1-d))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return gfx3d.TextureFromImage(img)
}
