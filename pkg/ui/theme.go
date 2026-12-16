package ui

import (
	"image/color"

	"github.com/ebitenui/ebitenui/themes"
	"github.com/ebitenui/ebitenui/widget"
	etext "github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Palette is the handful of colours the theme is built from. A game that wants
// its own look passes its own; the defaults are dark, warm and readable on top
// of a busy 480x270 scene.
type Palette struct {
	// Text is the idle label colour.
	Text color.Color
	// TextDim is used for disabled or secondary labels.
	TextDim color.Color
	// Accent marks the highlighted menu row.
	Accent color.Color
	// Panel is the body colour of a panel or button.
	Panel color.Color
	// PanelBorder is the one-pixel frame around them.
	PanelBorder color.Color
	// PanelHover is the body colour of a hovered or focused row, a touch lighter
	// than Panel so the highlight reads without a border.
	PanelHover color.Color
	// Scrim dims the game behind an open menu; the alpha is what matters.
	Scrim color.Color
}

// DefaultPalette is a dark theme with an amber accent, which reads well against
// the demo's blue-grey ground.
func DefaultPalette() Palette {
	return Palette{
		Text:        color.RGBA{R: 232, G: 226, B: 214, A: 255},
		TextDim:     color.RGBA{R: 138, G: 132, B: 124, A: 255},
		Accent:      color.RGBA{R: 240, G: 186, B: 96, A: 255},
		Panel:       color.RGBA{R: 32, G: 30, B: 34, A: 235},
		PanelBorder: color.RGBA{R: 96, G: 88, B: 78, A: 255},
		PanelHover:  color.RGBA{R: 54, G: 48, B: 44, A: 240},
		Scrim:       color.RGBA{R: 8, G: 8, B: 10, A: 160},
	}
}

// newTheme starts from ebitenui's basic dark theme, so every widget a game
// reaches for later is already styled, then swaps in the game's face. The
// alternative — building all fourteen param structs by hand — is a few hundred
// lines of nine-slice data that nobody wants to maintain.
func newTheme(face etext.Face, p Palette) *widget.Theme {
	th := themes.GetBasicDarkTheme()

	th.DefaultFace = &face
	th.DefaultTextColor = p.Text
	if th.ButtonTheme != nil {
		th.ButtonTheme.TextFace = &face
		if th.ButtonTheme.TextColor != nil {
			th.ButtonTheme.TextColor.Idle = p.Text
			th.ButtonTheme.TextColor.Hover = p.Accent
			th.ButtonTheme.TextColor.Pressed = p.Accent
			th.ButtonTheme.TextColor.Disabled = p.TextDim
		}
	}
	if th.LabelTheme != nil {
		th.LabelTheme.Face = &face
		if th.LabelTheme.Color != nil {
			th.LabelTheme.Color.Idle = p.Text
			th.LabelTheme.Color.Disabled = p.TextDim
		}
	}
	if th.TextTheme != nil {
		th.TextTheme.Face = &face
		th.TextTheme.Color = p.Text
	}
	if th.TextInputTheme != nil {
		th.TextInputTheme.Face = &face
	}
	if th.TextAreaTheme != nil {
		th.TextAreaTheme.Face = &face
	}
	return th
}
