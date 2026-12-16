package main

import (
	"log"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/frank515/fox-engine/pkg/engine"
	"github.com/frank515/fox-engine/pkg/ui"
)

// menuPriority sits above the HUD (700) and below the developer overlay (900):
// a menu covers the readout, but the debug overlay still draws on top of it so a
// layout bug is visible while you look at the menu that has it.
const menuPriority = 800

// menuModule is the F3 pause screen. It exists to prove the UI layer against the
// engine's own font and audio: three rows, keyboard and mouse both work, and the
// world behind it actually stops.
type menuModule struct {
	g    *game
	hud  *hud
	ui   *ui.UI
	menu *ui.Menu

	// autoOpen is FOX_MENU=1: a capture wants the menu on screen at frame 0,
	// with nobody there to press F3.
	autoOpen bool
}

func newMenuModule(g *game, h *hud) *menuModule {
	return &menuModule{g: g, hud: h, autoOpen: os.Getenv("FOX_MENU") == "1"}
}

func (m *menuModule) Name() string  { return "game.menu" }
func (m *menuModule) Priority() int { return menuPriority }

// Init runs after the HUD's, because modules run in priority order and the menu
// borrows the HUD's face. One font for the readout and the menu: a second face
// would be a second glyph cache and a second thing to reload.
func (m *menuModule) Init(_ *engine.Ctx) error {
	face := m.hud.font.Face()
	if face == nil {
		return nil // no font, no menu: the HUD already logged why
	}
	m.ui = ui.New(ui.Config{Face: face, Width: viewW, Height: viewH})
	m.menu = m.ui.NewMenu("暂停", []ui.Item{
		{Label: "继续", OnPress: m.close},
		{Label: "静音", OnPress: m.toggleMute},
		{Label: "退出", OnPress: m.quit},
	})
	if m.autoOpen {
		m.open()
	}
	log.Printf("menu: ready, F3 toggles it (%d rows)", m.menu.Len())
	return nil
}

func (m *menuModule) open() {
	m.menu.Show()
	m.g.paused = true
}

func (m *menuModule) close() {
	m.menu.Hide()
	m.g.paused = false
}

func (m *menuModule) toggleMute() {
	m.g.au.ToggleMute()
	log.Printf("menu: muted = %v", m.g.au.Muted())
}

func (m *menuModule) quit() {
	// Ebiten has no "ask the loop to stop" call reachable from a widget callback,
	// and the engine already owns Escape as the real quit. So this row does the
	// blunt thing, and says so.
	log.Printf("menu: quit pressed, exiting")
	os.Exit(0)
}

// Update drives the widgets and the keyboard. Move is called on the press edge,
// so holding down does not race down the list.
func (m *menuModule) Update(_ *engine.Ctx) {
	if m.ui == nil {
		return
	}
	// F3 only: the engine already treats Escape as "quit the program", so binding
	// it here too would close the menu and the window in the same frame.
	if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
		if m.menu.Toggle() {
			m.g.paused = true
			log.Printf("menu: paused")
		} else {
			m.g.paused = false
			log.Printf("menu: resumed")
		}
	}
	if !m.menu.Visible() {
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) || inpututil.IsKeyJustPressed(ebiten.KeyS) {
		m.menu.Move(1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) || inpututil.IsKeyJustPressed(ebiten.KeyW) {
		m.menu.Move(-1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		m.menu.Confirm()
	}
	m.ui.Update()
}

func (m *menuModule) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if m.ui == nil || dst == nil {
		return
	}
	if !m.menu.Visible() {
		// Still call Draw so the tree exists for a later screenshot; hidden
		// children cost nothing and the scrim is skipped.
		return
	}
	m.ui.DrawPlain(dst)
}

// menuLine is one line for the capture contract: which menu, if any, is up.
func (m *menuModule) menuLine() string {
	if m.menu == nil || !m.menu.Visible() {
		return "closed"
	}
	return "open " + itoa(m.menu.Selected()) + "/" + itoa(m.menu.Len())
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [4]byte
	i := len(b)
	for v > 0 && i > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}
