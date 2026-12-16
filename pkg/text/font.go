// Package text loads a TrueType or OpenType font once and draws strings with a
// top-left anchor, optional alignment and per-line spacing.
//
// It wraps Ebiten's text/v2 shaper, so glyph rasterisation and the glyph cache
// come from the engine: Chinese, Japanese and Korean text work as soon as the
// font covers them, and repeated strings cost nothing after the first frame.
// The point of this package is a smaller, game-shaped API (measure, draw at x/y)
// that every module can use without carrying layout code around.
package text

import (
	"bytes"
	"fmt"
	"image/color"
	"io"
	"io/fs"
	"os"
	"sync/atomic"

	gtfont "github.com/go-text/typesetting/font"
	"github.com/hajimehoshi/ebiten/v2"
	etext "github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Align is the horizontal alignment of a block of text around the x anchor.
type Align int

const (
	// Left puts the anchor at the left edge (the default).
	Left Align = iota
	// Center puts the anchor in the middle.
	Center
	// Right puts the anchor at the right edge.
	Right
)

// Font is a sized face ready to draw.
//
// Size is the pixel size; for pixel fonts use the design size (12 for Fusion
// Pixel 12px) so glyphs land on whole pixels. LineSpacing is the baseline
// distance and already includes the font's recommended line gap.
type Font struct {
	Size        float64
	LineSpacing float64

	// id keys the per-font caches (rune advances, wrapped layouts). Two fonts cut
	// from the same source at the same size are separate entries; that only
	// wastes a few kilobytes and never returns a wrong width.
	id int

	face etext.Face
	// sources are the parsed faces behind face, in priority order. They answer
	// "does this font have that glyph", which the drawing API cannot.
	sources []*gtfont.Face
}

// nextFontID hands out cache keys.
var nextFontID atomic.Int64

// Face returns the underlying text/v2 face. Widget toolkits (ebitenui) and any
// code that draws with Ebiten's own text package need this; it keeps the two
// worlds on one font so the HUD and a menu never look like different games.
func (f *Font) Face() etext.Face {
	if f == nil || f.face == nil {
		return nil
	}
	return f.face
}

// LoadFile reads a font from disk and sizes it.
func LoadFile(path string, size float64) (*Font, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadBytes(data, size)
}

// LoadFS reads a font from an embedded or virtual filesystem, which is how the
// demo ships its font inside the binary.
func LoadFS(fsys fs.FS, name string, size float64) (*Font, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	return LoadBytes(data, size)
}

// LoadReader reads a font from any reader.
func LoadReader(r io.Reader, size float64) (*Font, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return LoadBytes(data, size)
}

// LoadBytes parses font data and returns a sized font.
func LoadBytes(data []byte, size float64) (*Font, error) {
	if size <= 0 {
		return nil, fmt.Errorf("text: size must be positive, got %v", size)
	}
	src, err := etext.NewGoTextFaceSource(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("text: parse font: %w", err)
	}
	face := &etext.GoTextFace{Source: src, Size: size}
	parsed, perr := gtfont.ParseTTF(bytes.NewReader(data))

	f := &Font{Size: size, id: int(nextFontID.Add(1)), face: face}
	if perr == nil {
		f.sources = []*gtfont.Face{parsed}
	}
	if m := face.Metrics(); m.HAscent+m.HDescent > 0 {
		f.LineSpacing = m.HAscent + m.HDescent + m.HLineGap
	} else {
		f.LineSpacing = size * 1.25
	}
	return f, nil
}

// Measure returns the width of the longest line and the total height of the
// block, both in pixels, for the current LineSpacing.
func (f *Font) Measure(s string) (w, h float64) {
	if f == nil || s == "" {
		return 0, 0
	}
	return etext.Measure(s, f.face, f.LineSpacing)
}

// LineHeight returns the height of a single line including the line gap.
func (f *Font) LineHeight() float64 {
	if f == nil {
		return 0
	}
	return f.LineSpacing
}

// Draw renders s with its top-left corner at (x, y).
//
// Newlines in s start a new line one LineSpacing below the previous baseline.
// Glyphs are rasterised at the font size and cached; do not scale the result,
// pick the right size instead.
func (f *Font) Draw(dst *ebiten.Image, s string, x, y float64, clr color.Color) {
	f.DrawAlign(dst, s, x, y, Left, clr)
}

// DrawAlign renders s aligned around the x anchor.
func (f *Font) DrawAlign(dst *ebiten.Image, s string, x, y float64, align Align, clr color.Color) {
	if f == nil || dst == nil || s == "" {
		return
	}
	op := &etext.DrawOptions{}
	op.LineSpacing = f.LineSpacing
	switch align {
	case Center:
		op.PrimaryAlign = etext.AlignCenter
	case Right:
		op.PrimaryAlign = etext.AlignEnd
	}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(clr)
	etext.Draw(dst, s, f.face, op)
}

// DrawCentered renders s horizontally centred on cx.
func (f *Font) DrawCentered(dst *ebiten.Image, s string, cx, y float64, clr color.Color) {
	f.DrawAlign(dst, s, cx, y, Center, clr)
}

// DrawBlock draws s wrapped at width with its top-left corner at (x, y) and
// returns the height it used.
//
// Align moves each line inside the block, not the block itself: Center centres
// every line in [x, x+width], Right puts its right edge at x+width.
func (f *Font) DrawBlock(dst *ebiten.Image, s string, x, y, width float64, align Align, clr color.Color) float64 {
	if f == nil || dst == nil || s == "" {
		return 0
	}
	for i, ln := range f.Wrap(s, width) {
		ly := y + float64(i)*f.LineSpacing
		switch align {
		case Center:
			f.DrawCentered(dst, ln, x+width/2, ly, clr)
		case Right:
			f.DrawAlign(dst, ln, x+width, ly, Right, clr)
		default:
			f.Draw(dst, ln, x, ly, clr)
		}
	}
	return f.BlockHeight(s, width)
}
