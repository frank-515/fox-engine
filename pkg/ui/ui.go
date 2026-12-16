// Package ui wraps ebitenui: one root container, one theme built from the game's
// own font, and a menu helper for the screens every game needs (pause, settings,
// game over).
//
// Why a wrapper at all: ebitenui is a widget toolkit, not an engine UI layer.
// It has no opinion about logical resolution, about who owns the theme, or about
// how a modal should pause the world. This package answers those three questions
// once, and keeps the rest of the engine free of widget code.
//
// Layering: this package imports Ebiten and ebitenui only. It does not import
// pkg/text, so the caller passes a text/v2 face; that keeps the dependency
// graph flat and lets a game use its own font loading.
package ui

import (
	"image"
	"image/color"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	etext "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Config describes a UI tree. Width and Height are the logical pixels of the
// screen the UI is drawn into, not the window size: ebitenui lays widgets out in
// the coordinates of the image it is handed.
type Config struct {
	// Face is the font every widget uses. Required.
	Face etext.Face
	// Width and Height of the logical screen.
	Width, Height int
	// Palette defaults to DefaultPalette when zero.
	Palette Palette
}

// UI owns the root container, the theme and the optional scrim.
type UI struct {
	ui    *ebitenui.UI
	root  *widget.Container
	theme *widget.Theme
	pal   Palette
	w, h  int

	face etext.Face

	// visible hides the whole tree and its scrim without tearing it down, which
	// is what a pause screen wants: the menu keeps its focus position.
	visible bool
	// scrim is a 1x1 white pixel, stretched under the widgets when a menu is
	// open. Drawing a rect with vector would work too, but a stretched image
	// batches with everything else.
	scrim *ebiten.Image
}

// New builds the widget tree. It creates Ebiten images, so call it from inside
// the game, not from an init function.
func New(cfg Config) *UI {
	pal := cfg.Palette
	if pal.Text == nil {
		pal = DefaultPalette()
	}
	w, h := cfg.Width, cfg.Height
	if w <= 0 {
		w = 480
	}
	if h <= 0 {
		h = 270
	}

	root := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(w, h),
		),
	)

	theme := newTheme(cfg.Face, pal)
	u := &UI{
		ui: &ebitenui.UI{
			Container:    root,
			PrimaryTheme: theme,
		},
		root:    root,
		face:    cfg.Face,
		theme:   theme,
		pal:     pal,
		w:       w,
		h:       h,
		visible: true,
	}

	// A 1x1 white pixel; the scrim is drawn by scaling it, so one image covers
	// every resolution.
	u.scrim = ebiten.NewImage(1, 1)
	u.scrim.Fill(color.White)
	return u
}

// Root is the container to add widgets to. Layout is an anchor layout, so a
// widget added here can be centred, stretched or pinned to an edge.
func (u *UI) Root() *widget.Container { return u.root }

// EbitenUI exposes the wrapped object for the widget types this package does not
// wrap (windows, tab books, tooltips). Escape hatch, not the main door.
func (u *UI) EbitenUI() *ebitenui.UI { return u.ui }

// Theme is the theme handed to every widget.
func (u *UI) Theme() *widget.Theme { return u.theme }

// Palette is the colours this UI was built with.
func (u *UI) Palette() Palette { return u.pal }

// Size reports the logical size the UI lays out against.
func (u *UI) Size() (int, int) { return u.w, u.h }

// SetVisible shows or hides the whole tree.
func (u *UI) SetVisible(v bool) { u.visible = v }

// Visible reports whether the tree is drawn and receives input.
func (u *UI) Visible() bool { return u.visible }

// Update runs widget input and animation. Call it from the update phase, even
// when the UI is hidden: hiding is a draw decision, and a hidden menu must still
// finish a fade or release a captured pointer.
func (u *UI) Update() { u.ui.Update() }

// Draw paints the scrim (when opacity is above zero) and then the widget tree.
// opacity scales the scrim alpha, which is how a menu fades in over the game.
func (u *UI) Draw(screen *ebiten.Image, opacity float64) {
	if !u.visible {
		return
	}
	if opacity > 0 {
		base := color.RGBAModel.Convert(u.pal.Scrim).(color.RGBA)
		base.A = uint8(float64(base.A) * opacity)
		scrim := base
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(float64(screen.Bounds().Dx()), float64(screen.Bounds().Dy()))
		op.ColorScale.ScaleWithColor(scrim)
		screen.DrawImage(u.scrim, op)
	}
	u.ui.Draw(screen)
}

// DrawPlain paints the tree with an opaque scrim in one call, the usual case.
func (u *UI) DrawPlain(screen *ebiten.Image) { u.Draw(screen, 1) }

// HasFocus reports whether any widget holds keyboard focus, which a game uses to
// decide whether WASD should move the player or the highlight.
func (u *UI) HasFocus() bool { return u.ui.HasFocus() }

// DebugRect draws the layout bounds of every widget, for when a panel refuses to
// line up and guessing is slower than looking.
func (u *UI) DebugRect(screen *ebiten.Image) {
	var walk func(c widget.Containerer)
	walk = func(c widget.Containerer) {
		r := c.GetWidget().Rect
		vector.StrokeRect(screen, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), 1, color.RGBA{R: 255, A: 255}, false)
		for _, ch := range c.Children() {
			if cc, ok := ch.(widget.Containerer); ok {
				walk(cc)
			}
		}
	}
	walk(u.root)
}

// Bounds is the layout rectangle the root occupies, for callers that need to
// clip or hit-test the whole UI.
func (u *UI) Bounds() image.Rectangle { return u.root.GetWidget().Rect }
