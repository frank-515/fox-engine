// The picker: one window that lists every demo and starts the one you choose.
//
// It exists because the alternative — remembering five `go run` lines, or
// double-clicking five separate .command files — puts the repository's shape on
// the person instead of on the tool. `fox` with no arguments opens this, so the
// answer to "how do I start something" is one double-click and one Enter.
//
// The window is always shown. FOX_HIDDEN exists for captures and CI, and when it
// is set this prints which window it is suppressing instead of going quiet:
// "it opened no window" and "it opened one behind your terminal" must not look
// the same from the outside.
package main

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/internal/demos"
	"github.com/frank-515/fox-engine/pkg/i18n"
	"github.com/frank-515/fox-engine/pkg/text"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// menuSize is the window's logical canvas: a title, a list, and a help line.
const (
	menuW = 660
	menuH = 420

	rowTop = 108 // y of the first row
	rowGap = 8
	rowH   = 46
	rowPad = 26
	// listBottom is where the list has to stop so the help line keeps its room.
	// The sixth demo is what made this a constant instead of an assumption: the
	// list scrolls now, and a seventh demo cannot push a row under the help text.
	listBottom = menuH - 40
)

// visibleRows is how many rows fit between the title and the help line.
func visibleRows() int { return (listBottom - rowTop) / (rowH + rowGap) }

// menuModel is the picker with no pixels in it: rows in, one row index out.
//
// Splitting it from the window is the same reason the rest of the repo splits
// worlds from hosts — a cursor that wraps, a hit test that maps a click to a row
// and "Enter means the row under the cursor, not the hovered one" are decisions
// worth a test, and none of them need a window to be true.
type menuModel struct {
	rows   []demos.Demo
	cursor int
	// scroll is the first visible row. The cursor is always inside the viewport,
	// so the list scrolls under a fixed cursor rather than growing past the window.
	scroll int
	picked string
	quit   bool
}

func newMenuModel(rows []demos.Demo) *menuModel { return &menuModel{rows: rows} }

// Move walks the cursor, wrapping. With five rows, wrapping is two lines and it
// means ↑ from the first row lands on the last, which is what every menu does.
func (m *menuModel) Move(d int) {
	if len(m.rows) == 0 {
		return
	}
	m.cursor = (m.cursor + d%len(m.rows) + len(m.rows)) % len(m.rows)
	m.scrollIntoView()
}

// scrollIntoView moves the viewport the least it can to hold the cursor.
func (m *menuModel) scrollIntoView() {
	vis := visibleRows()
	if vis < 1 {
		vis = 1
	}
	if m.cursor < m.scroll {
		m.scroll = m.cursor
	}
	if m.cursor >= m.scroll+vis {
		m.scroll = m.cursor - vis + 1
	}
	if maxScroll := len(m.rows) - vis; m.scroll > maxScroll {
		m.scroll = maxScroll
	}
	if m.scroll < 0 {
		m.scroll = 0
	}
}

// Choose records the row under the cursor as the answer and asks the window to
// close. It returns the demo's name, or "" when there is nothing to start.
func (m *menuModel) Choose() string {
	if len(m.rows) == 0 {
		return ""
	}
	m.picked = m.rows[m.cursor].Name
	return m.picked
}

// RowAt maps a point in logical pixels to a row index, or -1. A point outside the
// list — the title, the help line — is never a row, and neither is a point over
// the part of a scrolled list that is clipped away.
func (m *menuModel) RowAt(x, y int) int {
	if y < rowTop || y >= listBottom {
		return -1
	}
	for i := range m.rows {
		if image.Pt(x, y).In(rowScreen(i, m.scroll)) {
			return i
		}
	}
	return -1
}

// rowRect is where row i is drawn. One function for drawing and hit testing, so
// a click cannot land on a different row than the one under the mouse.
func rowRect(i int) image.Rectangle {
	y := rowTop + i*(rowH+rowGap)
	return image.Rect(rowPad, y, menuW-rowPad, y+rowH)
}

// rowScreen is where row i is drawn once the list is scrolled: the same rectangle
// the model hit-tests against, which is what keeps a click on the row it looks
// like.
func rowScreen(i, scroll int) image.Rectangle {
	return rowRect(i).Sub(image.Pt(0, scroll*(rowH+rowGap)))
}

// menuGame is the window around the model.
type menuGame struct {
	model *menuModel
	theme ui.Theme
	small *text.Font
	big   *text.Font
	// page is the settings screen while it is open. The picker underneath stays
	// as it was: closing the page returns to the same list, same cursor.
	page *demohost.Page
}

func (g *menuGame) Update() error {
	in := ui.ReadInput(image.Pt(ebiten.CursorPosition()))

	if g.page != nil {
		g.page.Scene.Update(in)
		if g.page.Closed() {
			g.page = nil
		}
		return nil
	}
	// F10 is the settings screen, F11 the fullscreen flip every player tries
	// first. Both are one key, both work from the very first window, and neither
	// needs the list to be on a particular row.
	if inpututil.IsKeyJustPressed(ebiten.KeyF10) {
		g.page = demohost.NewPage(menuW, menuH, g.small, demohost.Live(), nil)
		g.page.Path = demohost.SettingsPath()
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		demohost.ToggleFullscreen()
		return nil
	}

	switch {
	case in.KeyUp:
		g.model.Move(-1)
	case in.KeyDown:
		g.model.Move(1)
	case in.Activate:
		g.model.Choose()
		return ebiten.Termination
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		g.model.quit = true
		return ebiten.Termination
	}
	// Digits jump straight to a row: 1..9 is fewer keystrokes than arrows when
	// the list is short, and it costs one loop.
	for i := 0; i < len(g.model.rows) && i < 9; i++ {
		if inpututil.IsKeyJustPressed(ebiten.Key1 + ebiten.Key(i)) {
			g.model.cursor = i
			g.model.scrollIntoView()
			g.model.Choose()
			return ebiten.Termination
		}
	}
	if in.Pressed {
		if i := g.model.RowAt(in.Mouse.X, in.Mouse.Y); i >= 0 {
			g.model.cursor = i
			g.model.scrollIntoView()
			g.model.Choose()
			return ebiten.Termination
		}
	}
	if i := g.model.RowAt(in.Mouse.X, in.Mouse.Y); i >= 0 {
		g.model.cursor = i
	}
	return nil
}

func (g *menuGame) Draw(screen *ebiten.Image) {
	t := g.theme
	if g.page != nil {
		vector.DrawFilledRect(screen, 0, 0, menuW, menuH, t.Panel, false)
		g.page.Scene.Draw(screen)
		return
	}
	vector.DrawFilledRect(screen, 0, 0, menuW, menuH, t.Panel, false)
	g.big.Draw(screen, "FOX ENGINE", 26, 34, t.Accent)
	g.big.Draw(screen, i18n.T("fox.menu.title"), 26, 58, t.Text)

	for i, d := range g.model.rows {
		r := rowScreen(i, g.model.scroll)
		if r.Max.Y <= rowTop || r.Min.Y >= listBottom {
			continue
		}
		bg := color.Color(t.PanelRaised)
		if i == g.model.cursor {
			bg = t.Accent
		}
		vector.DrawFilledRect(screen, float32(r.Min.X), float32(r.Min.Y),
			float32(r.Dx()), float32(r.Dy()), bg, false)
		if i == g.model.cursor {
			// Selected rows invert: the accent is the background, so the text has
			// to be the panel colour to stay readable on every skin.
			g.small.Draw(screen, d.Name, float64(r.Min.X+12), float64(r.Min.Y+14), t.Panel)
			g.small.Draw(screen, d.Summary, float64(r.Min.X+150), float64(r.Min.Y+14), t.Panel)
			continue
		}
		g.small.Draw(screen, d.Name, float64(r.Min.X+12), float64(r.Min.Y+14), t.Accent)
		g.small.Draw(screen, d.Summary, float64(r.Min.X+150), float64(r.Min.Y+14), t.TextDim)
	}
	// Scroll affordance: a tick above or below says the list continues, so a
	// sixth demo never looks like a missing one.
	if g.model.scroll > 0 {
		vector.DrawFilledRect(screen, menuW/2-12, rowTop-6, 24, 2, t.TextDim, false)
	}
	if g.model.scroll+visibleRows() < len(g.model.rows) {
		vector.DrawFilledRect(screen, menuW/2-12, listBottom-2, 24, 2, t.TextDim, false)
	}
	g.small.Draw(screen, i18n.T("fox.menu.keys"), 26, menuH-28, t.TextDim)
}

func (g *menuGame) Layout(_, _ int) (int, int) { return menuW, menuH }

// runMenu opens the picker, then starts whatever was chosen as its own process.
//
// The demo runs as a child, not in this process: Ebiten owns one window per
// process, and the child gets its own loop, its own window and its own crash
// bundle. This one closes first so the two windows never fight for the front.
func runMenu() error {
	rows := demos.All()
	if len(rows) == 0 {
		return errors.New("the demo table is empty — nothing to start")
	}
	small, err := text.LoadFile(demohost.Font, 13)
	if err != nil {
		return fmt.Errorf("font: %w", err)
	}
	big, err := text.LoadFile(demohost.Font, 20)
	if err != nil {
		return fmt.Errorf("font: %w", err)
	}
	if demohost.EnvBool("FOX_HIDDEN", false) || demohost.Asked() {
		fmt.Fprintln(os.Stderr, "fox: FOX_HIDDEN/FOX_CAPTURE is set — the picker window will be invisible")
	}

	model := newMenuModel(rows)
	g := &menuGame{model: model, theme: ui.ThemeDark(), small: small, big: big}
	ebiten.SetWindowTitle("Fox Engine — demos")
	ebiten.SetWindowSize(menuW, menuH)
	// The picker is the first window a player sees, so the player's preferences
	// apply here: fullscreen already at the menu is what a console does, and it is
	// the one place where applying them costs nothing (no baseline is captured).
	demohost.ApplySettings(demohost.LoadSettings())
	if err := ebiten.RunGame(g); err != nil && !errors.Is(err, ebiten.Termination) {
		return err
	}
	if model.picked == "" {
		return nil
	}
	fmt.Fprintf(os.Stderr, "fox: starting %s in a window (hidden window only with FOX_HIDDEN=1)\n", model.picked)
	return runDemo(model.picked, nil)
}
