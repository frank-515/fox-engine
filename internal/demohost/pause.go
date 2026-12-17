// The pause screen every demo shares.
//
// Before this file, Escape meant three different things depending on the demo:
// quit the program (platformer, topdown), do nothing (the three that set
// NoQuitKey), or close a dialog. A player who learned "Escape backs out" in one
// demo lost their run in the next one. This is the one pause screen: Escape opens
// it, Escape closes it, and the exit row asks a second time.
//
// It is an engine.Module rather than a per-demo overlay for the same reason
// demohost exists: five copies of a pause menu is five chances for one of them to
// forget the confirmation.
package demohost

import (
	"errors"
	"image"
	"os"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/i18n"
	foxtext "github.com/frank-515/fox-engine/pkg/text"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// Layer is a screen that can sit on top of a paused game: the settings page and the
// save page are the two that exist. The pause menu forwards to it and comes back
// when it closes, which is what makes "pause → settings → Esc" land on the pause
// menu instead of on the game.
type Layer interface {
	Update(*engine.Ctx)
	Draw(dst *ebiten.Image)
	Closed() bool
}

// PauseOptions is what a demo has to supply. Everything is optional except Quit:
// a row that cannot do anything should not be on the screen.
type PauseOptions struct {
	// Font is the face the menu draws with. A demo that already loaded one passes
	// it; nil loads the shared pixel face from the repo.
	Font *foxtext.Font
	// Theme is the skin. The zero value means "whatever the player's settings say".
	Theme ui.Theme
	// Quit runs when the player confirms exit. Demos pass engine.Quit so that
	// Close still runs — os.Exit from a widget callback skips it and leaks the
	// audio device.
	Quit func()
	// Settings and Save build those pages on demand. Nil hides the row.
	Settings func() Layer
	Save     func() Layer
	// Allow gates the Escape key: "may the pause menu take it this frame?". A demo
	// with a dialog open answers false and keeps its own Escape.
	Allow func() bool
	// OnOpen and OnClose run when the menu appears and disappears, for a demo that
	// wants to stop its own clock or silence a music bed.
	OnOpen  func()
	OnClose func()
	// Input replaces the device adapter. A window leaves it nil and the screen reads
	// the keyboard and mouse; a test hands in frames of intent, because
	// ebiten.CursorPosition cannot be called outside a running game.
	Input func(*engine.Ctx) ui.Input
}

// Pause is the module. Build it in the demo's constructor and add it to the
// engine; nothing else in the demo has to know it exists beyond asking Paused().
type Pause struct {
	opts  PauseOptions
	scene *ui.Scene
	menu  *ui.Menu
	// confirm is the "really quit?" panel, hidden until asked for.
	confirm *ui.Node
	// layers is the stack above the menu: settings, then controls pushed on top of
	// it. A stack and not a single slot, because "pause → settings → controls → Esc"
	// has to land on the settings page and not on the game.
	layers []Layer
	open   bool
	w, h   int
	// lang is the language the current scene was built in. A switch happens on the
	// settings page (a layer), so the menu picks it up the next frame it is the
	// visible thing — rebuilding under an open page would throw that page away.
	lang string
}

// NewPause builds the screen for a w×h logical canvas. It does not need the
// engine: a test can build one and drive it with hand-written input.
func NewPause(w, h int, opts PauseOptions) *Pause {
	p := &Pause{opts: opts, w: w, h: h, lang: i18n.Lang()}
	p.build()
	return p
}

func (p *Pause) build() {
	font := p.opts.Font
	if font == nil {
		font = sharedFont()
	}
	// A zero Theme has no Name: the demo did not care, so the player's chosen skin
	// wins. A demo that passes a theme (uilab) keeps it.
	th := p.opts.Theme
	if th.Name == "" && th.Accent == nil {
		th = themeFor(current.Theme)
	}
	sc := ui.NewScene(p.w, p.h, th, nil, 12)
	if font != nil {
		sc.SetFont(font)
	}
	p.scene = sc

	// Name is English and Label is translated, deliberately: every assertion, every
	// focus target and every tool that walks this menu says "menu.settings", and a
	// language switch must not rename the widget under them.
	rows := []ui.MenuRow{{Name: "continue", Label: i18n.T("pause.continue"), OnPress: p.Close}}
	if p.opts.Settings != nil {
		rows = append(rows, ui.MenuRow{Name: "settings", Label: i18n.T("pause.settings"), OnPress: p.openSettings})
	}
	if p.opts.Save != nil {
		rows = append(rows, ui.MenuRow{Name: "save", Label: i18n.T("pause.save"), OnPress: p.openSave})
	}
	if p.opts.Quit != nil {
		rows = append(rows, ui.MenuRow{Name: "quit", Label: i18n.T("pause.quit"), OnPress: p.askQuit})
	}
	p.menu = ui.NewMenu(sc, i18n.T("pause.title"), rows)

	// The confirmation is a panel of its own, not a second menu: ui.Menu names its
	// rows after their labels, and two menus on one scene would give the scene two
	// nodes called "menu.continue".
	box := image.Rect(p.w/2-110, p.h/2-40, p.w/2+110, p.h/2+40)
	p.confirm = &ui.Node{Kind: ui.Panel, Name: "pause.confirm", Rect: box,
		Text: i18n.T("pause.confirm.title"), Hidden: true}
	p.confirm.Add(&ui.Node{Kind: ui.Label, Name: "pause.confirm.text",
		Rect: image.Rect(12, 26, box.Dx()-12, 44), Text: i18n.T("pause.confirm.body")})
	p.confirm.Add(ui.NewButton("pause.confirm.cancel", i18n.T("pause.confirm.cancel"),
		image.Rect(12, box.Dy()-32, 100, box.Dy()-12), func(*ui.Node) { p.cancelQuit() }))
	p.confirm.Add(ui.NewButton("pause.confirm.yes", i18n.T("pause.confirm.yes"),
		image.Rect(box.Dx()-100, box.Dy()-32, box.Dx()-12, box.Dy()-12), func(*ui.Node) {
			if p.opts.Quit != nil {
				p.opts.Quit()
			}
		}))
	sc.Add(p.confirm)

	sc.SetFocusRing(true)
	sc.OnCancel = func() bool {
		if p.confirm != nil && !p.confirm.Hidden {
			p.cancelQuit()
			return true
		}
		p.Close()
		return true
	}
}

// Name, Priority and Update make Pause a module. Priority 1 puts it before the
// game's own update, so a frame in which Escape is pressed opens the menu and stops
// the world in the same tick instead of one frame later.
func (p *Pause) Name() string  { return "demohost.pause" }
func (p *Pause) Priority() int { return 1 }

// DrawPriority puts the menu above the debug wireframes (900) and below the F3
// overlay (1000). Update order is the opposite problem — it has to run before the
// world so Escape stops the game on the keystroke — which is why the engine has a
// separate draw order at all. Without it the player's own collision box was
// painted on top of "设置".
func (p *Pause) DrawPriority() int { return 950 }

// OnInterface puts the pause screen on the interface layer: it is read, not
// looked at, and a menu that moves by a device pixel whenever the camera does is
// the bug the layer exists to prevent.
func (p *Pause) OnInterface() bool { return true }
func (p *Pause) Paused() bool      { return p.open }
func (p *Pause) Visible() bool     { return p.open }
func (p *Pause) Layer() Layer      { return p.top() }
func (p *Pause) Scene() *ui.Scene  { return p.scene }

// Open shows the menu over a stopped world.
func (p *Pause) Open() {
	if p.open {
		return
	}
	p.open = true
	p.menu.Show()
	if p.opts.OnOpen != nil {
		p.opts.OnOpen()
	}
}

// Close resumes.
func (p *Pause) Close() {
	if !p.open {
		return
	}
	p.open = false
	p.layers = nil
	p.confirm.Hidden = true
	p.menu.Hide()
	if p.opts.OnClose != nil {
		p.opts.OnClose()
	}
}

// Toggle is the F3-style entry point.
func (p *Pause) Toggle() bool {
	if p.open {
		p.Close()
	} else {
		p.Open()
	}
	return p.open
}

// OpenSettings opens the settings page with nobody to press anything: what a
// capture and a tool call need, and the same screen the 设置 row opens.
func (p *Pause) OpenSettings() { p.openSettings() }

func (p *Pause) openSettings() {
	if p.opts.Settings == nil {
		return
	}
	p.push(p.opts.Settings())
}

func (p *Pause) openSave() {
	if p.opts.Save == nil {
		return
	}
	p.push(p.opts.Save())
}

// push puts a page on top. Every layer it hosts learns how to push another one, so
// a page nested deeper than the pause menu can still open a page.
// NewPauseFor is the pause screen a demo gets for free: quit through the engine,
// a settings screen that can open the controls page, and — where the game has a
// save — a save page. The caller still owns the module: it has to be added to the
// engine, and the game has to ask Paused() before it simulates.
func NewPauseFor(eng *engine.Engine, w, h int, allow func() bool, save func() Layer, onBind func(map[string][]string)) *Pause {
	var p *Pause
	p = NewPause(w, h, PauseOptions{
		Quit:  func() { eng.Quit() },
		Allow: allow,
		Save:  save,
		// A closure over p, so the settings page can hand the controls page back to
		// the same stack it was opened from.
		Settings: func() Layer { return OpenSettings(w, h, nil, p.Push, onBind) },
	})
	return p
}

// Push is the exported way in for a page that is not built by the pause stack
// itself: the settings page hands its own Push down to the game, and the game
// hands the controls page back here.
func (p *Pause) Push(l Layer) {
	if l != nil {
		p.push(l)
	}
}

func (p *Pause) push(l Layer) {
	if l == nil {
		return
	}
	if s, ok := l.(interface{ SetPush(func(Layer)) }); ok {
		s.SetPush(p.push)
	}
	p.layers = append(p.layers, l)
	p.menu.Hide()
}

func (p *Pause) top() Layer {
	if len(p.layers) == 0 {
		return nil
	}
	return p.layers[len(p.layers)-1]
}

func (p *Pause) askQuit() {
	p.confirm.Hidden = false
	p.scene.SetModal(p.confirm)
	// Focus lands on "cancel": the safe answer is the one a stray Enter hits.
	p.scene.FocusOn("pause.confirm.cancel")
}

func (p *Pause) cancelQuit() {
	p.confirm.Hidden = true
	p.scene.SetModal(p.menu.Panel())
	p.scene.FocusOn("menu.continue")
}

// Update reads one frame of intent.
//
// The order matters: Escape is consumed to *open* the menu before the scene sees
// it, or the same press that opens the menu would also cancel it — the bug that
// makes a pause screen flash for one frame.
func (p *Pause) Update(c *engine.Ctx) {
	// The player changed the language while a page was open: take it as soon as the
	// menu is the thing on screen again. Labels are the only thing that is rebuilt;
	// which row is focused is remembered by name, so the switch does not move it.
	if lang := i18n.Lang(); lang != p.lang {
		p.lang = lang
		if len(p.layers) == 0 {
			was := p.open
			p.build()
			if was {
				p.menu.Show()
				p.scene.FocusOn("menu.continue")
			}
		}
	}
	if l := p.top(); l != nil {
		l.Update(c)
		if l.Closed() {
			p.layers = p.layers[:len(p.layers)-1]
			if p.top() == nil {
				p.menu.Show()
				p.scene.FocusOn("menu.continue")
			}
		}
		return
	}
	in := readUIInput(c)
	if p.opts.Input != nil {
		in = p.opts.Input(c)
	}
	// Pause opens the screen: Escape, or Start on a pad. B never opens it — a game
	// whose B is a verb would pause on every dash. B still closes, through Cancel
	// below, so a pad-only player can get back out.
	if in.Pause && !p.open {
		if p.opts.Allow == nil || p.opts.Allow() {
			p.Open()
			// One press, one thing: Escape arrives as both Pause and Cancel, and
			// leaving Cancel set lets the scene spend it on the menu it just opened.
			in.Cancel = false
		}
		in.Pause = false
	}
	if in.Cancel && !p.open {
		if p.opts.Allow != nil && !p.opts.Allow() {
			return
		}
		p.Open()
		in.Cancel = false
	}
	if !p.open {
		return
	}
	// Escape is handled here rather than left to the scene's OnCancel. The menu
	// panel is the scene's modal, and Scene.Cancel would spend the press dismissing
	// the modal instead of running the handler — the first Escape would hide the
	// panel and leave an invisible paused game. One press, one level, explicitly:
	// confirmation → nested page → the game.
	if in.Cancel {
		switch {
		case p.confirm != nil && !p.confirm.Hidden:
			p.cancelQuit()
		case len(p.layers) > 0:
			p.layers = p.layers[:len(p.layers)-1]
			if len(p.layers) == 0 {
				p.menu.Show()
				p.scene.FocusOn("menu.continue")
			}
		default:
			p.Close()
		}
		in.Cancel = false
	}
	p.scene.Update(in)
}

// Draw paints the menu or the layer above it.
func (p *Pause) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if dst == nil || !p.open {
		return
	}
	if l := p.top(); l != nil {
		l.Draw(dst)
		return
	}
	p.scene.Draw(dst)
}

// SetInput swaps the device adapter after construction, for a demo that builds
// its pause screen before its own input map exists (or that wants Esc to come
// from a bindable action instead of a hard-coded key).
func (p *Pause) SetInput(f func(*engine.Ctx) ui.Input) { p.opts.Input = f }

// Cursor, when set, is where the pointer is for a caller with no OS cursor to ask:
// a capture and a headless host both know exactly where their pointer is, and a
// menu that read the real mouse would put a hover highlight in a screenshot
// depending on where the person's hand happened to be. nil means "ask Ebiten".
var Cursor func() (image.Point, bool)

// ReadUIInput is readUIInput for demos that wrap it: they add their own bindable
// actions and hand the result back, which keeps one reader of the mouse and the
// keyboard instead of two that can disagree.
func ReadUIInput(c *engine.Ctx) ui.Input { return readUIInput(c) }

// readUIInput is the one place the adapter touches the cursor: the engine's screen
// owns the logical scale, the UI owns the meaning.
func readUIInput(c *engine.Ctx) ui.Input {
	x, y := ebiten.CursorPosition()
	if Cursor != nil {
		if p, ok := Cursor(); ok {
			x, y = p.X, p.Y
		}
	}
	if c != nil && c.Screen != nil {
		x, y = c.Screen.ToLogical(x, y)
	}
	return ui.ReadInput(image.Pt(x, y))
}

// sharedFont loads the repo font once for every screen that has no font of its own.
//
// Font is a repository-relative path, which is right for a binary run from the repo
// root and wrong for `go test ./examples/platformer/game`, whose working directory
// is the package. Rather than make every test set the variable, the loader tries the
// path as given and then walks up a few directories. A scene with a nil face panics
// in the first text.Measure, so "could not find the font" is not a quiet
// degradation here — it is a crash on the frame the page opens.
var (
	fontOnce sync.Once
	fontFace *foxtext.Font
)

func sharedFont() *foxtext.Font {
	fontOnce.Do(func() {
		path := Font
		for i := 0; i < 5 && !fileExists(path); i++ {
			path = "../" + path
		}
		// 12, because the asset is fusion-pixel-*12px*: everything else in the
		// repository loads it at its design size, and 13 mangles every CJK stroke
		// into a doubled rule.
		if f, err := foxtext.LoadFile(path, 12); err == nil {
			fontFace = f
		}
	})
	return fontFace
}

// fileExists is the upward search's probe. Four lines beat pulling in a path helper
// for one call site.
func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// ---------------------------------------------------------------------------
// What the AI operator sees and presses

// UIScene is the widget tree that is on screen right now: the topmost layer
// (settings, save page, controls) or the menu itself when nothing is stacked on
// it. It is the one question a tool has to answer before it can name a control.
func (p *Pause) UIScene() *ui.Scene {
	if l := p.top(); l != nil {
		if ws, ok := l.(interface{ UIScene() *ui.Scene }); ok {
			return ws.UIScene()
		}
	}
	return p.scene
}

// UIScene on the three pages names their scene, so the stack can be walked from
// the outside without the caller type-switching on five types.
func (pg *Page) UIScene() *ui.Scene         { return pg.Scene }
func (sp *SavePage) UIScene() *ui.Scene     { return sp.Scene }
func (cp *ControlsPage) UIScene() *ui.Scene { return cp.Scene }
func (k *KeysPage) UIScene() *ui.Scene      { return k.settingsScene() }

// settingsScene is the scene of the page currently open, nil when none is.
func (k *KeysPage) settingsScene() *ui.Scene {
	if len(k.open) == 0 {
		return nil
	}
	if ws, ok := k.open[len(k.open)-1].(interface{ UIScene() *ui.Scene }); ok {
		return ws.UIScene()
	}
	return nil
}

// Click presses and releases at one canvas point on whatever screen is up: one
// frame with the button down, one with it up, which is what the scene's edge
// detection needs to see. It returns the name of the control that took it, the
// same string a tool reads from the tree.
//
// This is the half the operator was missing. Before it a tool could read "the
// pause menu is open" and had to guess where 设置 was; now it asks for the tree,
// takes that row's rect, and clicks its centre.
func (p *Pause) Click(x, y float64) (hit string, err error) {
	sc := p.UIScene()
	if sc == nil {
		return "", errors.New("demohost: no screen to click")
	}
	pt := image.Pt(int(x), int(y))
	if n := sc.Update(ui.Input{Mouse: pt, Pressed: true, Down: true, Released: true}); n != nil {
		hit = n.Name
	}
	// The click may have changed the stack (设置 pushes a page, 退出 opens the
	// confirmation), so the menu's own view of "am I still open" has to follow now
	// rather than on the next frame: a tool that clicks twice in a row would
	// otherwise aim the second click at the screen the first one closed.
	return hit, nil
}

// Hover moves the pointer without pressing, for "what would I hit".
func (p *Pause) Hover(x, y float64) error {
	if sc := p.UIScene(); sc != nil {
		sc.Hover(x, y)
	}
	return nil
}
