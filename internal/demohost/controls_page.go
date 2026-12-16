// The controls screen: one row per action, one button per row, and the next key you
// press becomes the binding.
//
// The reason this exists is not "nice to have". A player with a hand injury, a
// non-QWERTY layout or a controller cannot finish any of these demos without it, and
// "rebind your keys" is the one settings page every commercial game ships.
//
// The rule that makes it honest: what the screen shows is read back from the table
// the game will actually use, and a key that is already taken is *moved*, with the
// move reported — not refused, and not silently duplicated.
package demohost

import (
	"fmt"
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/i18n"
	"github.com/frank-515/fox-engine/pkg/input"
	foxtext "github.com/frank-515/fox-engine/pkg/text"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// actionLabel is what a player reads: a translated line whose key is derived from
// the action name ("move.left" → "action.move.left"). Nothing is listed here, so an
// action added to the table shows up in this page on the same commit — the gate then
// refuses the build until both tables name it, which is exactly the reminder a new
// action needs.
func actionLabel(action string) string {
	key := "action." + action
	if text := i18n.T(key); text != key {
		return text
	}
	// No translation: show the name rather than a blank cell. i18ncheck makes this
	// branch unreachable in a shipped build.
	return action
}

// ControlsPage is the screen.
type ControlsPage struct {
	Scene *ui.Scene

	table    input.Table
	bindings map[string][]string
	labels   map[string]*ui.Node
	status   *ui.Node
	notes    string

	// capturing is the action waiting for a key, empty when nobody is listening.
	capturing string
	// save is called after every change with the whole table, so the file and the
	// screen cannot disagree.
	save func(map[string][]string)

	Push    func(Layer)
	closeen bool
}

// NewControlsPage builds the screen from the table the game is running with.
func NewControlsPage(w, h int, font *foxtext.Font, th ui.Theme, table input.Table, save func(map[string][]string)) *ControlsPage {
	p := &ControlsPage{table: table, bindings: map[string][]string{}, save: save, labels: map[string]*ui.Node{}}
	for a, keys := range table.Keys {
		p.bindings[a] = append([]string(nil), keys...)
	}
	p.build(w, h, font, th)
	return p
}

// SetPush is how the pause stack hands a page the ability to open another one.
func (p *ControlsPage) SetPush(f func(Layer)) { p.Push = f }

// Closed reports that the player is done with the page.
func (p *ControlsPage) Closed() bool { return p.closeen }

// Bindings is the table as edited: what the game should apply.
func (p *ControlsPage) Bindings() map[string][]string { return p.bindings }

// Capturing is the action waiting for a key, for a test to assert on.
func (p *ControlsPage) Capturing() string { return p.capturing }

// Bind assigns a key name to an action, moving it off any other action that had it.
// It is the whole edit operation, and it is public because the capture path and a
// test must not be two implementations of the same rule.
func (p *ControlsPage) Bind(action, key string) error {
	if _, ok := input.ParseKey(key); !ok {
		return fmt.Errorf("controls: %q is not a key", key)
	}
	var moved string
	for a, keys := range p.bindings {
		if a == action {
			continue
		}
		kept := keys[:0]
		for _, k := range keys {
			if k == key {
				moved = a
				continue
			}
			kept = append(kept, k)
		}
		p.bindings[a] = append([]string(nil), kept...)
	}
	// Jump and attack are one key each by convention; movement keeps both hands'
	// worth, so a second key is allowed only where the default had two.
	limit := 1
	if len(p.table.Keys[action]) > 1 {
		limit = 2
	}
	keys := append([]string(nil), p.bindings[action]...)
	if len(keys) >= limit {
		keys = keys[:limit-1]
	}
	p.bindings[action] = append([]string{key}, keys...)

	switch {
	case moved != "":
		p.notes = i18n.T("controls.moved", key, labelOf(moved))
	default:
		p.notes = actionLabel(action) + " → " + key
	}
	if p.save != nil {
		p.save(p.bindings)
	}
	p.refresh()
	return nil
}

func (p *ControlsPage) build(w, h int, font *foxtext.Font, th ui.Theme) {
	sc := ui.NewScene(w, h, th, nil, 12)
	if font != nil {
		sc.SetFont(font)
	}
	p.Scene = sc

	const margin, rowH, labelW = 12, 24, 56
	win := &ui.Node{Kind: ui.Window, Name: "controls.window", Text: i18n.T("controls.title"),
		Rect:  image.Rect(margin, margin, w-margin, h-margin),
		Press: func(*ui.Node) { p.closeen = true }}
	sc.Add(win)

	const left = 10
	cw := win.Rect.Dx() - left*2
	y := 32
	for _, action := range p.table.Actions() {
		a := action
		win.Add(&ui.Node{Kind: ui.Label, Name: "controls." + a + ".label",
			Rect: image.Rect(left, y+3, left+labelW, y+rowH-3), Text: actionLabel(a)})
		l := &ui.Node{Kind: ui.Label, Name: "controls." + a + ".keys",
			Rect: image.Rect(left+labelW, y+3, left+cw-64, y+rowH-3), Text: p.keyLine(a)}
		win.Add(l)
		p.labels[a] = l
		win.Add(ui.NewButton("controls."+a+".edit", i18n.T("controls.edit"),
			image.Rect(left+cw-58, y, left+cw, y+rowH-2), func(*ui.Node) {
				p.capturing = a
				p.notes = i18n.T("controls.listening")
				p.refresh()
			}))
		y += rowH
	}

	p.status = &ui.Node{Kind: ui.Label, Name: "controls.status",
		Rect: image.Rect(left, y+4, left+cw, y+24), Text: p.notes}
	win.Add(p.status)

	sc.OnCancel = func() bool {
		if p.capturing != "" {
			p.capturing = ""
			p.notes = i18n.T("controls.cancelled")
			p.refresh()
			return true
		}
		p.closeen = true
		return true
	}
	sc.SetFocusRing(true)
}

// Update reads one frame. While capturing, the raw key edges are read here rather
// than from the scene: the scene's Input has already translated arrows and Enter
// into navigation, and a player is allowed to bind those.
func (p *ControlsPage) Update(c *engine.Ctx) {
	if p.capturing != "" {
		if keys := inpututil.AppendJustPressedKeys(nil); len(keys) > 0 {
			action := p.capturing
			p.capturing = ""
			if name := input.KeyName(keys[0]); name != "" {
				_ = p.Bind(action, name)
			}
		}
		// The scene still runs so a click on another row works, but its Esc is
		// handled below by OnCancel through the same input.
	}
	p.Scene.Update(readUIInput(c))
}

// Draw paints the page.
func (p *ControlsPage) Draw(dst *ebiten.Image) {
	if p.Scene == nil || dst == nil {
		return
	}
	p.Scene.Draw(dst)
}

func (p *ControlsPage) refresh() {
	for a, l := range p.labels {
		l.Text = p.keyLine(a)
	}
	if p.status != nil {
		p.status.Text = p.notes
	}
}

func (p *ControlsPage) keyLine(action string) string {
	keys := p.bindings[action]
	if len(keys) == 0 {
		return i18n.T("controls.unbound")
	}
	out := keys[0]
	for _, k := range keys[1:] {
		out += " / " + k
	}
	return out
}

func labelOf(a string) string { return actionLabel(a) }
