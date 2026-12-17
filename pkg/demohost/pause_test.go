package demohost

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// frame is one hand-written frame of intent. Pass nil for "nothing pressed".
func frame(in ui.Input) func(*engine.Ctx) ui.Input {
	return func(*engine.Ctx) ui.Input { return in }
}

func newTestPause(t *testing.T, opts PauseOptions) *Pause {
	t.Helper()
	if opts.Input == nil {
		opts.Input = frame(ui.Input{})
	}
	// The demos' 480×270 canvas: the smallest one a page has to fit on.
	return NewPause(480, 270, opts)
}

func TestPauseOpensOnCancelAndResumesOnCancel(t *testing.T) {
	p := newTestPause(t, PauseOptions{Quit: func() {}})
	if p.Paused() {
		t.Fatal("a fresh pause screen is up")
	}
	// Escape opens it: this is the whole point of the change — Esc means "stop",
	// not "quit the program".
	p.Update(nil)
	esc := ui.Input{Cancel: true, Pause: true}
	p.opts.Input = frame(esc)
	p.Update(nil)
	if !p.Paused() {
		t.Fatal("Esc did not open the pause screen")
	}
	// A second Esc closes it: the scene's OnCancel pops back to the game.
	p.Update(nil)
	if p.Paused() {
		t.Fatal("Esc did not close the pause screen")
	}
}

func TestPauseHonoursAllow(t *testing.T) {
	p := newTestPause(t, PauseOptions{Quit: func() {}, Allow: func() bool { return false }})
	p.opts.Input = frame(ui.Input{Cancel: true, Pause: true})
	p.Update(nil)
	if p.Paused() {
		t.Fatal("Allow said no and the menu opened anyway")
	}
}

func TestPauseQuitAsksBeforeItQuits(t *testing.T) {
	quits := 0
	p := newTestPause(t, PauseOptions{Quit: func() { quits++ }})
	p.Open()

	if !p.scene.FocusOn("menu.quit") {
		t.Fatal("no quit row")
	}
	p.scene.Activate()
	if quits != 0 {
		t.Fatal("quit on the first press: no confirmation")
	}
	if p.confirm.Hidden {
		t.Fatal("quit did not raise the confirmation panel")
	}
	// Cancel is the default focus, so one Escape backs out without quitting.
	p.opts.Input = frame(ui.Input{Cancel: true, Pause: true})
	p.Update(nil)
	if !p.confirm.Hidden || quits != 0 || !p.Paused() {
		t.Fatalf("cancel: hidden=%v quits=%d paused=%v", p.confirm.Hidden, quits, p.Paused())
	}
	// The second press, on 退出 this time, is the real one.
	if !p.scene.FocusOn("menu.quit") {
		t.Fatal("lost the 退出 row")
	}
	p.scene.Activate()
	if !p.scene.FocusOn("pause.confirm.yes") {
		t.Fatal("no confirm button")
	}
	p.scene.Activate()
	if quits != 1 {
		t.Fatalf("quits = %d, want 1", quits)
	}
}

// fakeLayer stands in for the settings page: it closes when the test says so.
type fakeLayer struct{ closed, updated bool }

func (f *fakeLayer) Update(*engine.Ctx)     { f.updated = true }
func (f *fakeLayer) Draw(dst *ebiten.Image) { _ = dst }
func (f *fakeLayer) Closed() bool           { return f.closed }
func (f *fakeLayer) SetPush(func(Layer))    {}

func TestPauseLayerStackReturnsToTheMenu(t *testing.T) {
	layer := &fakeLayer{}
	p := newTestPause(t, PauseOptions{Quit: func() {}, Settings: func() Layer { return layer }})
	p.Open()
	if !p.scene.FocusOn("menu.settings") {
		t.Fatal("no settings row")
	}
	p.scene.Activate()
	if p.Layer() == nil {
		t.Fatal("settings layer was not pushed")
	}
	// While a layer is up the menu is hidden and the layer gets the frame.
	p.Update(nil)
	if !layer.updated {
		t.Fatal("layer did not get the frame")
	}
	layer.closed = true
	p.Update(nil)
	if p.Layer() != nil {
		t.Fatal("closed layer stayed on the stack")
	}
	if !p.Paused() {
		t.Fatal("closing a layer must not resume the game")
	}
	if p.menu.Visible() != true {
		t.Fatal("menu did not come back under the closed layer")
	}
}

func TestPauseRowsFollowTheHooks(t *testing.T) {
	bare := newTestPause(t, PauseOptions{})
	bare.Open()
	if bare.scene.Find("menu.quit") != nil {
		t.Fatal("a pause screen with no Quit offered an exit row")
	}
	if bare.scene.Find("menu.settings") != nil || bare.scene.Find("menu.save") != nil {
		t.Fatal("rows appeared without their hooks")
	}
	full := newTestPause(t, PauseOptions{
		Quit:     func() {},
		Settings: func() Layer { return &fakeLayer{} },
		Save:     func() Layer { return &fakeLayer{} },
	})
	full.Open()
	for _, name := range []string{"menu.continue", "menu.settings", "menu.save", "menu.quit"} {
		if full.scene.Find(name) == nil {
			t.Fatalf("missing row %q", name)
		}
	}
}
