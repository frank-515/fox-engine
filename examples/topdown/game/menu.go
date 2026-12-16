package game

import (
	"image"
	"log"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// menuPriority sits above the HUD (700) and below the developer overlay (900):
// a menu covers the readout, but the debug overlay still draws on top of it so a
// layout bug is visible while you look at the menu that has it.
const menuPriority = 800

// menuModule is the F3 pause screen. It exists to prove the UI layer against the
// engine's own font and audio: three rows, keyboard and mouse both work, and the
// world behind it actually stops.
//
// Since v0.14 the menu is built out of the same Nodes a settings page uses, so
// the headless protocol can click it by name — the row is not a private widget
// type any more.
type menuModule struct {
	g     *game
	hud   *hud
	scene *ui.Scene
	menu  *ui.Menu

	// autoOpen is FOX_MENU=1: a capture wants the menu on screen at frame 0,
	// with nobody there to press F3.
	autoOpen bool
}

func newMenuModule(g *game, hud *hud, autoOpen bool) *menuModule {
	return &menuModule{g: g, hud: hud, autoOpen: autoOpen}
}

func (m *menuModule) Name() string  { return "game.menu" }
func (m *menuModule) Priority() int { return menuPriority }

// Init runs after the HUD's, because modules run in priority order and the menu
// borrows the HUD's face. One font for the readout and the menu: a second face
// would be a second glyph cache and a second thing to reload.
func (m *menuModule) Init(_ *engine.Ctx) error {
	font := m.hud.font
	if font == nil || font.Face() == nil {
		return nil // no font, no menu: the HUD already logged why
	}
	m.scene = ui.NewScene(viewW, viewH, ui.ThemeDark(), font.Face(), font.LineHeight())
	m.menu = ui.NewMenu(m.scene, "暂停", []ui.MenuRow{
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

// Update drives the menu. The keyboard highlight is moved on the press edge, so
// holding down does not race down the list, and the pointer goes through the same
// ui.Input a headless click would produce.
func (m *menuModule) Update(c *engine.Ctx) {
	if m.scene == nil {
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

	mx, my := c.Screen.ToLogical(ebiten.CursorPosition())
	in := ui.ReadInput(image.Pt(mx, my))
	// The keyboard half is already handled above; feeding the same edges twice
	// would move the highlight two rows per press.
	in.KeyUp, in.KeyDown, in.KeyLeft, in.KeyRight, in.Activate = false, false, false, false, false
	m.scene.Update(in)
	if !m.menu.Visible() {
		m.g.paused = false
	}
}

func (m *menuModule) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if m.scene == nil || dst == nil || !m.menu.Visible() {
		return
	}
	m.scene.Draw(dst)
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
