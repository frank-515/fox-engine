// The settings screen: the one page a player has to be able to finish without a
// manual, and the last mile of the settings work (D-314..D-317 landed the data
// layer and nothing to point at).
//
// It lives in demohost, not in pkg/settings or pkg/ui: the data package must stay
// display-free, and the widget package must not learn what a "window mode" is. This
// is the adapter where the two meet, which is the same shape the repo already uses
// for ebiten itself.
//
// The closed loop it closes: change a value → it takes effect on this window → it
// is written to disk → a restart reads it back. Every change saves immediately.
// A "save" button would be the one thing a player forgets, and a settings file that
// silently did not get written is the bug this screen exists to make impossible.
package demohost

import (
	"fmt"
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/i18n"
	"github.com/frank-515/fox-engine/pkg/input"
	"github.com/frank-515/fox-engine/pkg/settings"
	foxtext "github.com/frank-515/fox-engine/pkg/text"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// The names a theme is stored under. They are stable strings, not indices: an
// index in a settings file would silently point at a different skin the moment a
// theme is inserted before it.
var themeNames = []string{"fox", "light", "ember"}

// Page is the settings screen with no window of its own: a ui.Scene and the state
// behind it. A host feeds it a frame of input and draws it; a test does the same
// without a display.
type Page struct {
	Scene *ui.Scene
	S     settings.Settings
	// Path is where commits are written. Empty means "do not persist", which is
	// what a capture and a test want.
	Path string
	// Push opens a nested page (the controls screen) above this one. nil disables
	// the 控制 button, which is what a test that only cares about the window rows
	// wants.
	Push func(Layer)
	// OnBindings is told the new table whenever the player rebinds a key, so a
	// running game applies it without a restart.
	OnBindings func(map[string][]string)

	apply   func(settings.Settings)
	w, h    int
	font    *foxtext.Font
	theme   ui.Theme
	status  *ui.Node
	note    string
	saveErr error
	closeen bool
}

// Sizes a settings row offers. 960×540 is the engine's own canvas doubled; the
// rest are the 16:9 steps a desktop actually has.
var sizeOptions = []image.Point{
	{1280, 720}, {1600, 900}, {1920, 1080}, {2560, 1440}, {3840, 2160},
}

// NewPage builds the screen for a logical canvas, starting from s.
//
// apply is called after every committed change with the new settings; the host
// puts the window and the mixer where they belong (pkg/ui cannot, and pkg/settings
// only knows the window). nil means "window settings only".
func NewPage(w, h int, font *foxtext.Font, s settings.Settings, apply func(settings.Settings)) *Page {
	p := &Page{S: s, apply: apply}
	p.build(w, h, font)
	return p
}

// Closed reports whether the screen asked to go away. The host drops its pointer
// and shows whatever was underneath.
func (p *Page) Closed() bool { return p.closeen }

// Close asks the screen to go away, for a host that has its own Esc handling.
func (p *Page) Close() { p.closeen = true }

// Update feeds one frame of intent. It makes Page a Layer, so the pause menu can
// push it on top of a stopped game without knowing what a settings row is.
func (p *Page) Update(c *engine.Ctx) {
	if p.Scene == nil {
		return
	}
	p.Scene.Update(readUIInput(c))
}

// Draw paints the page.
func (p *Page) Draw(dst *ebiten.Image) {
	if p.Scene == nil || dst == nil {
		return
	}
	p.Scene.Draw(dst)
}

// build lays the whole page out for the current theme. It is called again when the
// theme changes, because the theme is a parameter of the scene and not a colour
// swap: rebuilding is cheaper to reason about than mutating every node.
func (p *Page) build(w, h int, font *foxtext.Font) {
	p.w, p.h, p.font = w, h, font
	p.theme = themeFor(p.S.Theme)
	sc := ui.NewScene(w, h, p.theme, nil, 12)
	if font != nil {
		sc.SetFont(font)
	}
	p.Scene = sc

	const margin, labelW = 24, 96
	// Seven rows, one button strip and one status line have to fit the window they
	// are given, and the window is whatever the demo runs at: 480x270 in the
	// shooter, 660x420 in the launcher. A fixed 30+6 pitch was laid out for the
	// second and pushed 主题, the language row and both buttons past the bottom edge
	// of the first — the page looked cut off, and the language row (the whole point
	// of R2) could not be reached at all. The pitch now follows the height.
	const rows, top, bottom = 7, 26, 62
	win := &ui.Node{
		Kind: ui.Window, Name: "settings.window",
		Rect: image.Rect(margin, margin-8, w-margin, h-16),
		Text: i18n.T("settings.title"),
		// A window closes through its own hook: the ✕ in the title bar and the Esc
		// key both go through closeWindow, so the page learns about it the same way
		// from either one. Without this, Esc hid the frame and left the page object
		// alive, which looks exactly like the screen being frozen.
		Press: func(*ui.Node) { p.closeen = true },
	}
	sc.Add(win)

	// Child coordinates are relative to the window, not the canvas: the window is
	// the parent, and adding its origin again would push every row off its frame.
	const left = 16
	x := left
	cw := win.Rect.Dx() - left - 16
	y := top
	// One row's pitch: the height left after the title, the buttons and the status
	// line, split seven ways, clamped so that a 480-wide page still has legible
	// rows and a 660-wide one does not grow a gap nobody asked for.
	pitch := (win.Rect.Dy() - top - bottom) / rows
	if pitch > 36 {
		pitch = 36
	}
	if pitch < 18 {
		pitch = 18
	}
	rowH, gap := pitch-6, 6
	if rowH < 15 {
		rowH, gap = 15, pitch-15
	}

	row := func(name, label string) *ui.Node {
		l := &ui.Node{Kind: ui.Label, Name: name + ".label",
			Rect: image.Rect(x, y+4, x+labelW, y+rowH-4), Text: label}
		win.Add(l)
		c := &ui.Node{Rect: image.Rect(x+labelW, y, x+cw, y+rowH)}
		win.Add(c)
		y += rowH + gap
		return c
	}

	// Window mode.
	mode := row("settings.mode", i18n.T("settings.mode"))
	mode.Kind, mode.Name = ui.Options, "settings.mode"
	mode.Items = []string{
		i18n.T("settings.mode.window"), i18n.T("settings.mode.borderless"), i18n.T("settings.mode.fullscreen"),
	}
	mode.Index = modeIndex(p.S.Mode)
	mode.Changed = func(n *ui.Node) {
		p.S.Mode = settings.Modes()[n.Index]
		p.commit()
	}

	// Resolution. The current size is spliced into the list when it is not one of
	// the offered ones, so the row never lies about a hand-edited 1000×700.
	size := row("settings.size", i18n.T("settings.size"))
	size.Kind, size.Name = ui.Options, "settings.size"
	size.Items, size.Index = sizeItems(p.S.Width, p.S.Height)
	size.Changed = func(n *ui.Node) {
		pt := sizeOptions[0]
		if i, ok := parseSize(size.Items[n.Index]); ok {
			pt = i
		}
		p.S.Width, p.S.Height = pt.X, pt.Y
		p.commit()
	}

	// VSync.
	vs := row("settings.vsync", i18n.T("settings.vsync"))
	vs.Kind, vs.Name = ui.Toggle, "settings.vsync"
	vs.On = p.S.VSync
	vs.Changed = func(n *ui.Node) {
		p.S.VSync = n.On
		p.commit()
	}

	// Volume, 0..100 with a 5% step: a slider that moves 1% per arrow is nine
	// presses to cross a room, and nobody hears 1%.
	vol := row("settings.volume", i18n.T("settings.volume"))
	vol.Kind, vol.Name = ui.Slider, "settings.volume"
	vol.Value = p.S.MasterVolume
	vol.StepSize = 0.05
	vol.Format = func(v float64) string { return fmt.Sprintf("%.0f%%", v*100) }
	vol.Changed = func(n *ui.Node) {
		p.S.MasterVolume = n.Value
		p.commit()
	}

	// Mute.
	mute := row("settings.muted", i18n.T("settings.muted"))
	mute.Kind, mute.Name = ui.Toggle, "settings.muted"
	mute.On = p.S.Muted
	mute.Changed = func(n *ui.Node) {
		p.S.Muted = n.On
		p.commit()
	}

	// Theme. Switching rebuilds this page in the new skin, which is the visible
	// proof that the value is real and not a string nobody reads.
	th := row("settings.theme", i18n.T("settings.theme"))
	th.Kind, th.Name = ui.Options, "settings.theme"
	th.Items = []string{
		i18n.T("settings.theme.dark"), i18n.T("settings.theme.light"), i18n.T("settings.theme.ember"),
	}
	th.Index = themeIndex(p.S.Theme)
	th.Changed = func(n *ui.Node) {
		p.S.Theme = themeNames[n.Index]
		p.commit()
		// Rebuild in the new skin. The old nodes are dropped with the old scene, so
		// the host has to keep using p.Scene rather than caching a node pointer.
		p.build(w, h, font)
	}

	// Language. This row is the feature: changing it switches every string on every
	// page through i18n, rebuilds this screen in the new language, and writes the
	// choice to disk, all before the next frame is drawn.
	loc := row("settings.locale", i18n.T("settings.locale"))
	loc.Kind, loc.Name = ui.Options, "settings.locale"
	codes := i18n.Langs()
	for _, code := range codes {
		// Each language names itself: a player who cannot read the current language
		// still has to be able to find their own.
		loc.Items = append(loc.Items, i18n.NativeName(code))
		if code == p.S.Locale {
			loc.Index = len(loc.Items) - 1
		}
	}
	loc.Changed = func(n *ui.Node) {
		p.S.Locale = codes[n.Index]
		p.commit()
		p.build(w, h, font)
	}

	// Buttons. Widths adapt to the canvas: the settings page is used on 480-wide
	// demos and on the 660-wide launcher, and three fixed 110px buttons overflow
	// the first one.
	by := y + 8
	bw, bgap := 100, 8
	if cw < 3*bw+2*bgap {
		bw = (cw - 2*bgap) / 3
	}
	bx := x
	button := func(name, label string, act func()) {
		win.Add(ui.NewButton(name, label, image.Rect(bx, by, bx+bw, by+28), func(*ui.Node) { act() }))
		bx += bw + bgap
	}
	button("settings.reset", i18n.T("settings.reset"), func() {
		p.S = settings.Default()
		p.applyAndSave()
		p.build(w, h, font)
	})
	if p.Push != nil {
		button("settings.controls", i18n.T("settings.controls"), func() {
			p.Push(NewControlsPage(p.w, p.h, p.font, p.theme,
				input.DefaultTable().With(p.S.Bindings), p.bindControls))
		})
	}
	button("settings.close", i18n.T("settings.close"), func() { p.closeen = true })

	p.status = &ui.Node{Kind: ui.Label, Name: "settings.status",
		Rect: image.Rect(x, by+34, x+cw, by+52), Text: p.statusLine()}
	win.Add(p.status)

	// Keys, written on the screen. A settings page that only works if you already
	// know Tab is a settings page for the person who wrote it; this line is the
	// cheapest manual there is. It is the first thing to go when the window is too
	// short to hold it without covering the status line — the keys still work.
	if h >= 360 {
		win.Add(&ui.Node{Kind: ui.Label, Name: "settings.keys",
			Rect: image.Rect(x, by+52, x+cw, by+72),
			Text: i18n.T("settings.keys")})
	}

	sc.OnCancel = func() bool {
		p.closeen = true
		return true
	}
	sc.FocusOn("settings.mode")
	sc.SetFocusRing(true)
}

// SetPush is how the pause stack hands a page the ability to open another one.
func (p *Page) SetPush(f func(Layer)) {
	if p.Push == nil && f != nil && p.w > 0 {
		p.Push = f
		p.build(p.w, p.h, p.font)
		return
	}
	p.Push = f
}

// bindControls stores a rebind and tells the running game, in that order: the file
// and the live map must not be able to disagree after the player closes the screen.
func (p *Page) bindControls(tbl map[string][]string) {
	p.S.Bindings = tbl
	p.commit()
	if p.OnBindings != nil {
		p.OnBindings(tbl)
	}
}

// commit validates, applies and saves — in that order, so a value that got repaired
// on the way in is the value that lands on the window and on disk.
func (p *Page) commit() {
	p.applyAndSave()
	if p.status != nil {
		p.status.Text = p.statusLine()
	}
}

func (p *Page) applyAndSave() {
	s, notes := p.S.Validate()
	p.S = s
	if len(notes) > 0 {
		p.note = notes[0]
	} else {
		p.note = ""
	}
	if p.apply != nil {
		p.apply(s)
	} else {
		ApplySettings(s)
	}
	if p.Path != "" {
		p.saveErr = settings.Save(p.Path, s)
	}
	// The mixer is the one consumer of these values that is not the window, and it
	// has to hear about a change on the same frame the row moved.
	ApplyAudio(s)
}

// statusLine is what the player needs to know: whether it stuck, and where.
func (p *Page) statusLine() string {
	switch {
	case p.saveErr != nil:
		return i18n.T("settings.status.failed", p.saveErr.Error())
	case p.Path == "":
		return i18n.T("settings.status.applied")
	case p.note != "":
		// The note is one short word ("applied", "muted"); the path is not, and on a
		// 480-wide page it ran off the edge of the window and covered the frame.
		return i18n.T("settings.status.note", p.note)
	default:
		return i18n.T("settings.status.saved")
	}
}

func modeIndex(m settings.Mode) int {
	for i, v := range settings.Modes() {
		if v == m {
			return i
		}
	}
	return 0
}

func themeIndex(name string) int {
	for i, v := range themeNames {
		if v == name {
			return i
		}
	}
	return 0
}

// themeFor maps a stored name onto a skin, falling back to the default: an unknown
// name from a newer build must not blank the screen.
// ThemeFor is the name-to-theme mapping, exported for the demos: a save screen or a
// pause screen built outside this package must look like the settings screen.
func ThemeFor(name string) ui.Theme { return themeFor(name) }

func themeFor(name string) ui.Theme {
	switch name {
	case "light":
		return ui.ThemeLight()
	case "ember":
		return ui.ThemeEmber()
	default:
		return ui.ThemeDark()
	}
}

// sizeItems is the resolution row: the offered sizes, plus the current one if it is
// not among them.
func sizeItems(w, h int) ([]string, int) {
	var items []string
	at := 0
	for i, pt := range sizeOptions {
		items = append(items, fmt.Sprintf("%d×%d", pt.X, pt.Y))
		if pt.X == w && pt.Y == h {
			at = i
		}
	}
	for _, pt := range sizeOptions {
		if pt.X == w && pt.Y == h {
			return items, at
		}
	}
	items = append(items, fmt.Sprintf("%d×%d", w, h))
	return items, len(items) - 1
}

// parseSize reads "1280×720" back into a point. A row is a label and the label is
// the value, so the row and the window can never disagree.
func parseSize(s string) (image.Point, bool) {
	var pt image.Point
	var err error
	if _, err = fmt.Sscanf(s, "%d×%d", &pt.X, &pt.Y); err != nil {
		_, err = fmt.Sscanf(s, "%dx%d", &pt.X, &pt.Y)
	}
	return pt, err == nil
}
