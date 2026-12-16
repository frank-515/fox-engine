package main

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// fillCircle draws a filled disc. Ebiten has no circle primitive for images, so
// the demo uses the vector package: it is exact enough at these sizes and it keeps
// the demo free of an art pipeline on purpose — the point of the program is the
// network, not the pixels.
func fillCircle(dst *ebiten.Image, x, y, r float64, c color.Color) {
	vector.DrawFilledCircle(dst, float32(x), float32(y), float32(r), c, true)
}

// drawBorder draws the arena walls: four lines, which is the entire "level".
func drawBorder(dst *ebiten.Image, x, y, w, h float64) {
	const t = 2
	vector.DrawFilledRect(dst, float32(x), float32(y), float32(w), t, colWall, true)
	vector.DrawFilledRect(dst, float32(x), float32(y+h-t), float32(w), t, colWall, true)
	vector.DrawFilledRect(dst, float32(x), float32(y), t, float32(h), colWall, true)
	vector.DrawFilledRect(dst, float32(x+w-t), float32(y), t, float32(h), colWall, true)
}

// shipColour gives each slot a colour that survives being printed in a terminal
// and read out on a call: four hues, then a repeat with a lighter tint.
func shipColour(p int) color.Color {
	palette := []color.Color{
		rgba(0xf2, 0x8c, 0x28), // host: fox orange
		rgba(0x5a, 0xc8, 0xfa), // guest 1
		rgba(0xa0, 0xe0, 0x60), // guest 2
		rgba(0xf0, 0x70, 0xa0), // guest 3
	}
	return palette[p%len(palette)]
}

func rgba(r, g, b uint8) color.Color {
	return color.RGBA{R: r, G: g, B: b, A: 0xff}
}
