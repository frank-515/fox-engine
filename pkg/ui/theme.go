package ui

import "image/color"

// Theme is the whole visual vocabulary of the UI layer, as data.
//
// Before v0.14 the layer had a Palette (seven colours) plus measurements buried
// in widget code, and every screen that wanted a different look edited the
// Palette in place — which is why the demo's "theme colour" row had to rebuild
// the scene to take effect. A Theme is the same idea done once: colours and the
// few pixel measurements widgets need live in one value, widgets read nothing
// else, and a skin is a value a game can swap (or keep two of, light and dark).
//
// Tokens are named by role, not by colour, so a light theme is possible at all:
// "Panel" is the surface, "PanelRaised" is a surface on top of a surface, "Slot"
// is the inside of an inventory cell.
type Theme struct {
	// Name is what a settings row shows and what a save file stores.
	Name string

	// Text is the idle label colour, TextDim the secondary one.
	Text, TextDim color.Color
	// Accent marks selection, focus and anything the player can act on.
	Accent color.Color

	// Panel is a plain surface, PanelRaised one drawn on top of another panel,
	// PanelHover the body of a hovered row.
	Panel, PanelRaised, PanelHover color.Color
	// PanelBorder is the one-pixel frame around any surface.
	PanelBorder color.Color
	// RowAlt is the alternating stripe of a list.
	RowAlt color.Color

	// WindowBar is the title bar of a floating window, WindowBarIdle the same bar
	// when the window is not the front one.
	WindowBar, WindowBarIdle color.Color

	// Slot, SlotBorder and SlotHover dress an inventory cell.
	Slot, SlotBorder, SlotHover color.Color

	// Scrim dims the game behind a modal, Shadow is the drop shadow of a window,
	// Tooltip is the body of a hover tip.
	Scrim, Shadow, Tooltip color.Color

	// Measurements, in logical pixels. RowHeight is one list row, TitleHeight the
	// draggable bar of a window, SlotSize one inventory cell, Pad the inner margin
	// of a panel and Spacing the gap between stacked rows.
	RowHeight, TitleHeight, SlotSize, Pad, Spacing int
}

// ThemeDark is the default: dark surfaces, warm text, amber accent. It reads on
// top of a busy 480x270 scene, which is what most of the demos are.
func ThemeDark() Theme {
	return Theme{
		Name:          "dark",
		Text:          color.RGBA{R: 232, G: 226, B: 214, A: 255},
		TextDim:       color.RGBA{R: 138, G: 132, B: 124, A: 255},
		Accent:        color.RGBA{R: 240, G: 186, B: 96, A: 255},
		Panel:         color.RGBA{R: 32, G: 30, B: 34, A: 240},
		PanelRaised:   color.RGBA{R: 44, G: 41, B: 47, A: 245},
		PanelHover:    color.RGBA{R: 66, G: 58, B: 50, A: 245},
		PanelBorder:   color.RGBA{R: 96, G: 88, B: 78, A: 255},
		RowAlt:        color.RGBA{R: 38, G: 35, B: 41, A: 240},
		WindowBar:     color.RGBA{R: 74, G: 66, B: 60, A: 255},
		WindowBarIdle: color.RGBA{R: 52, G: 47, B: 44, A: 255},
		Slot:          color.RGBA{R: 22, G: 20, B: 24, A: 255},
		SlotBorder:    color.RGBA{R: 88, G: 80, B: 70, A: 255},
		SlotHover:     color.RGBA{R: 120, G: 108, B: 92, A: 255},
		Scrim:         color.RGBA{R: 8, G: 8, B: 10, A: 160},
		Shadow:        color.RGBA{R: 0, G: 0, B: 0, A: 110},
		Tooltip:       color.RGBA{R: 24, G: 22, B: 28, A: 250},

		RowHeight:   18,
		TitleHeight: 14,
		SlotSize:    18,
		Pad:         8,
		Spacing:     6,
	}
}

// ThemeLight is the paper theme: cream surfaces, dark text, a bronze accent. It
// exists to prove that nothing in the widget code assumes dark pixels.
func ThemeLight() Theme {
	return Theme{
		Name:          "light",
		Text:          color.RGBA{R: 42, G: 38, B: 32, A: 255},
		TextDim:       color.RGBA{R: 110, G: 102, B: 92, A: 255},
		Accent:        color.RGBA{R: 168, G: 110, B: 26, A: 255},
		Panel:         color.RGBA{R: 242, G: 237, B: 227, A: 250},
		PanelRaised:   color.RGBA{R: 251, G: 247, B: 239, A: 252},
		PanelHover:    color.RGBA{R: 226, G: 217, B: 200, A: 252},
		PanelBorder:   color.RGBA{R: 184, G: 174, B: 156, A: 255},
		RowAlt:        color.RGBA{R: 234, G: 228, B: 216, A: 250},
		WindowBar:     color.RGBA{R: 214, G: 202, B: 182, A: 255},
		WindowBarIdle: color.RGBA{R: 226, G: 216, B: 198, A: 255},
		Slot:          color.RGBA{R: 232, G: 223, B: 204, A: 255},
		SlotBorder:    color.RGBA{R: 192, G: 180, B: 156, A: 255},
		SlotHover:     color.RGBA{R: 208, G: 194, B: 166, A: 255},
		Scrim:         color.RGBA{R: 40, G: 32, B: 20, A: 120},
		Shadow:        color.RGBA{R: 96, G: 84, B: 64, A: 70},
		Tooltip:       color.RGBA{R: 251, G: 247, B: 239, A: 253},

		RowHeight:   18,
		TitleHeight: 14,
		SlotSize:    18,
		Pad:         8,
		Spacing:     6,
	}
}

// ThemeEmber is the enchant-table skin: violet surfaces, copper accent. It is a
// third preset rather than a set of overrides so a game can list all three in a
// settings row without knowing which fields differ.
func ThemeEmber() Theme {
	return Theme{
		Name:          "ember",
		Text:          color.RGBA{R: 240, G: 228, B: 210, A: 255},
		TextDim:       color.RGBA{R: 154, G: 138, B: 120, A: 255},
		Accent:        color.RGBA{R: 224, G: 160, B: 64, A: 255},
		Panel:         color.RGBA{R: 42, G: 34, B: 48, A: 245},
		PanelRaised:   color.RGBA{R: 51, G: 42, B: 56, A: 248},
		PanelHover:    color.RGBA{R: 74, G: 58, B: 84, A: 248},
		PanelBorder:   color.RGBA{R: 106, G: 90, B: 112, A: 255},
		RowAlt:        color.RGBA{R: 46, G: 38, B: 54, A: 245},
		WindowBar:     color.RGBA{R: 74, G: 58, B: 82, A: 255},
		WindowBarIdle: color.RGBA{R: 58, G: 46, B: 66, A: 255},
		Slot:          color.RGBA{R: 32, G: 26, B: 38, A: 255},
		SlotBorder:    color.RGBA{R: 90, G: 74, B: 96, A: 255},
		SlotHover:     color.RGBA{R: 128, G: 104, B: 132, A: 255},
		Scrim:         color.RGBA{R: 10, G: 8, B: 16, A: 170},
		Shadow:        color.RGBA{R: 0, G: 0, B: 0, A: 120},
		Tooltip:       color.RGBA{R: 42, G: 34, B: 48, A: 253},

		RowHeight:   18,
		TitleHeight: 14,
		SlotSize:    18,
		Pad:         8,
		Spacing:     6,
	}
}

// Themes lists the presets in the order a settings row should offer them.
func Themes() []Theme { return []Theme{ThemeDark(), ThemeLight(), ThemeEmber()} }

// ThemeByIndex is the presets row's lookup, clamped so a save file from a newer
// build cannot index past the end.
func ThemeByIndex(i int) Theme {
	list := Themes()
	if i < 0 {
		i = 0
	}
	if i >= len(list) {
		i = len(list) - 1
	}
	return list[i]
}

// Normalize fills every zero field from ThemeDark, so a caller can pass a Theme
// with three colours set and get sane measurements instead of zero-height rows.
func (t Theme) Normalize() Theme {
	d := ThemeDark()
	if t.Text == nil {
		t.Text = d.Text
	}
	if t.TextDim == nil {
		t.TextDim = d.TextDim
	}
	if t.Accent == nil {
		t.Accent = d.Accent
	}
	if t.Panel == nil {
		t.Panel = d.Panel
	}
	if t.PanelRaised == nil {
		t.PanelRaised = d.PanelRaised
	}
	if t.PanelHover == nil {
		t.PanelHover = d.PanelHover
	}
	if t.PanelBorder == nil {
		t.PanelBorder = d.PanelBorder
	}
	if t.RowAlt == nil {
		t.RowAlt = d.RowAlt
	}
	if t.WindowBar == nil {
		t.WindowBar = d.WindowBar
	}
	if t.WindowBarIdle == nil {
		t.WindowBarIdle = d.WindowBarIdle
	}
	if t.Slot == nil {
		t.Slot = d.Slot
	}
	if t.SlotBorder == nil {
		t.SlotBorder = d.SlotBorder
	}
	if t.SlotHover == nil {
		t.SlotHover = d.SlotHover
	}
	if t.Scrim == nil {
		t.Scrim = d.Scrim
	}
	if t.Shadow == nil {
		t.Shadow = d.Shadow
	}
	if t.Tooltip == nil {
		t.Tooltip = d.Tooltip
	}
	if t.RowHeight <= 0 {
		t.RowHeight = d.RowHeight
	}
	if t.TitleHeight <= 0 {
		t.TitleHeight = d.TitleHeight
	}
	if t.SlotSize <= 0 {
		t.SlotSize = d.SlotSize
	}
	if t.Pad <= 0 {
		t.Pad = d.Pad
	}
	if t.Spacing <= 0 {
		t.Spacing = d.Spacing
	}
	return t
}

// WithAccent returns the theme with a different accent, for the settings row that
// only changes the highlight colour.
func (t Theme) WithAccent(c color.Color) Theme {
	t.Accent = c
	return t
}
