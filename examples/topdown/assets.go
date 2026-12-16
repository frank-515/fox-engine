package main

import (
	_ "embed"

	"github.com/frank515/fox-engine/pkg/text"
)

// The font travels inside the binary. Phase 4 replaces this with the packed
// asset pipeline; until then an embedded file means the demo runs from any
// working directory with no extra steps.
//
//go:embed assets/fonts/fusion-pixel-12px.ttf
var fontData []byte

// textSize is the design size of the pixel font. Fusion Pixel is drawn on a
// 12px grid, so any other size would blur the pixels.
const textSize = 12

func loadFont() (*text.Font, error) {
	return text.LoadBytes(fontData, textSize)
}
