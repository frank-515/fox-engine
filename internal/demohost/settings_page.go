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

	apply   func(settings.Settings)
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

// build lays the whole page out for the current theme. It is called again when the
// theme changes, because the theme is a parameter of the scene and not a colour
// swap: rebuilding is cheaper to reason about than mutating every node.
func (p *Page) build(w, h int, font *foxtext.Font) {
	sc := ui.NewScene(w, h, themeFor(p.S.Theme), nil, 12)
	if font != nil {
		sc.SetFont(font)
	}
	p.Scene = sc

	const margin, rowH, labelW, gap = 24, 30, 96, 6
	win := &ui.Node{
		Kind: ui.Window, Name: "settings.window",
		Rect: image.Rect(margin, margin-8, w-margin, h-16),
		Text: "设置",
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
	y := 46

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
	mode := row("settings.mode", "窗口模式")
	mode.Kind, mode.Name = ui.Options, "settings.mode"
	mode.Items = []string{"窗口", "无边框", "全屏"}
	mode.Index = modeIndex(p.S.Mode)
	mode.Changed = func(n *ui.Node) {
		p.S.Mode = settings.Modes()[n.Index]
		p.commit()
	}

	// Resolution. The current size is spliced into the list when it is not one of
	// the offered ones, so the row never lies about a hand-edited 1000×700.
	size := row("settings.size", "分辨率")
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
	vs := row("settings.vsync", "垂直同步")
	vs.Kind, vs.Name = ui.Toggle, "settings.vsync"
	vs.On = p.S.VSync
	vs.Changed = func(n *ui.Node) {
		p.S.VSync = n.On
		p.commit()
	}

	// Volume, 0..100 with a 5% step: a slider that moves 1% per arrow is nine
	// presses to cross a room, and nobody hears 1%.
	vol := row("settings.volume", "音量")
	vol.Kind, vol.Name = ui.Slider, "settings.volume"
	vol.Value = p.S.MasterVolume
	vol.StepSize = 0.05
	vol.Format = func(v float64) string { return fmt.Sprintf("%.0f%%", v*100) }
	vol.Changed = func(n *ui.Node) {
		p.S.MasterVolume = n.Value
		p.commit()
	}

	// Mute.
	mute := row("settings.muted", "静音")
	mute.Kind, mute.Name = ui.Toggle, "settings.muted"
	mute.On = p.S.Muted
	mute.Changed = func(n *ui.Node) {
		p.S.Muted = n.On
		p.commit()
	}

	// Theme. Switching rebuilds this page in the new skin, which is the visible
	// proof that the value is real and not a string nobody reads.
	th := row("settings.theme", "主题")
	th.Kind, th.Name = ui.Options, "settings.theme"
	th.Items = []string{"深色", "浅色", "余烬"}
	th.Index = themeIndex(p.S.Theme)
	th.Changed = func(n *ui.Node) {
		p.S.Theme = themeNames[n.Index]
		p.commit()
		// Rebuild in the new skin. The old nodes are dropped with the old scene, so
		// the host has to keep using p.Scene rather than caching a node pointer.
		p.build(w, h, font)
	}

	// Language. Stored and shown; nothing in the engine localises text yet, and the
	// label says so instead of pretending.
	loc := row("settings.locale", "语言")
	loc.Kind, loc.Name = ui.Options, "settings.locale"
	loc.Items = []string{"中文", "English"}
	loc.Index = 0
	if p.S.Locale == "en" {
		loc.Index = 1
	}
	loc.Changed = func(n *ui.Node) {
		p.S.Locale = []string{"zh", "en"}[n.Index]
		p.commit()
	}

	// Buttons.
	by := y + 8
	win.Add(&ui.Node{Kind: ui.Button, Name: "settings.reset",
		Rect: image.Rect(x, by, x+110, by+28), Text: "恢复默认",
		Press: func(*ui.Node) {
			p.S = settings.Default()
			p.applyAndSave()
			p.build(w, h, font)
		}})
	win.Add(&ui.Node{Kind: ui.Button, Name: "settings.close",
		Rect: image.Rect(x+120, by, x+230, by+28), Text: "关闭",
		Press: func(*ui.Node) { p.closeen = true }})

	p.status = &ui.Node{Kind: ui.Label, Name: "settings.status",
		Rect: image.Rect(x, by+38, x+cw, by+58), Text: p.statusLine()}
	win.Add(p.status)

	// Keys, written on the screen. A settings page that only works if you already
	// know Tab is a settings page for the person who wrote it; this line is the
	// cheapest manual there is.
	win.Add(&ui.Node{Kind: ui.Label, Name: "settings.keys",
		Rect: image.Rect(x, by+58, x+cw, by+78),
		Text: "方向键 换行 · Tab 换控件 · 左右 调整 · Enter 确认 · Esc 关闭"})

	sc.OnCancel = func() bool {
		p.closeen = true
		return true
	}
	sc.FocusOn("settings.mode")
	sc.SetFocusRing(true)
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
}

// statusLine is what the player needs to know: whether it stuck, and where.
func (p *Page) statusLine() string {
	switch {
	case p.saveErr != nil:
		return "保存失败：" + p.saveErr.Error()
	case p.Path == "":
		return "已生效（不落盘）"
	case p.note != "":
		return "已保存 · " + p.Path + " · " + p.note
	default:
		return "已保存 · " + p.Path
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
