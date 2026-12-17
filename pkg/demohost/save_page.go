// The save screen: four rows, three buttons each, and a status line that says what
// just happened.
//
// It is a screen and not a debug key because a save the player cannot see is a save
// they do not trust: "did it work?" is answered here, on the same frame, in words.
// Slot 0 is the autosave and is read-only by construction — its buttons are 读取 and
// 删除 only, so "I overwrote my checkpoint" cannot happen by clicking.
package demohost

import (
	"fmt"
	"image"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/i18n"
	"github.com/frank-515/fox-engine/pkg/save"
	"github.com/frank-515/fox-engine/pkg/settings"
	foxtext "github.com/frank-515/fox-engine/pkg/text"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// SlotStore is the part of save.Slotted this screen uses. It is an interface so a
// test can watch the calls without touching a filesystem, and so a future cloud
// store has somewhere to plug in.
type SlotStore interface {
	List() []save.SlotInfo
	Save(i int, m save.Meta, v any) error
	Load(i int, v any) (save.Meta, error)
	Delete(i int) error
}

// SaveHooks is the game's side of the screen: how to snapshot itself, how to make
// an empty snapshot to load into, and how to put one back.
type SaveHooks struct {
	// Capture returns the value to store. Called once per save.
	Capture func() (any, error)
	// New returns a fresh, empty value of the same type, to load into.
	New func() any
	// Restore applies a loaded value to the running game.
	Restore func(any) error
	// Scene and Play label the snapshot for the rows; nil is fine.
	Scene func() string
	Play  func() float64
	// After is told what happened, for a toast or a log line.
	After func(string)
}

// SavePage is one instance of the screen.
type SavePage struct {
	Scene *ui.Scene
	Store SlotStore

	hooks  SaveHooks
	slots  []save.SlotInfo
	labels map[int]*ui.Node
	// btns is each slot's buttons by kind, so a write can re-enable the 读取 and
	// 删除 buttons of a slot that was empty when the page was built. Without this
	// a player saves to slot 2 and the page still refuses to load it until closed
	// and reopened — the exact "did it work?" doubt the screen exists to answer.
	btns    map[int]map[string]*ui.Node
	status  *ui.Node
	closeen bool
	note    string
}

// NewSavePage builds the screen for a w×h canvas.
func NewSavePage(w, h int, font *foxtext.Font, th ui.Theme, store SlotStore, hooks SaveHooks) *SavePage {
	p := &SavePage{Store: store, hooks: hooks,
		labels: map[int]*ui.Node{}, btns: map[int]map[string]*ui.Node{}}
	p.build(w, h, font, th)
	return p
}

// Closed reports that the player is done.
func (p *SavePage) Closed() bool { return p.closeen }

// Close asks the page to go away.
func (p *SavePage) Close() { p.closeen = true }

// Update feeds one frame of intent; it makes the page a Layer.
func (p *SavePage) Update(c *engine.Ctx) {
	if p.Scene == nil {
		return
	}
	p.Scene.Update(readUIInput(c))
}

// Draw paints the page.
func (p *SavePage) Draw(dst *ebiten.Image) {
	if p.Scene == nil || dst == nil {
		return
	}
	p.Scene.Draw(dst)
}

func (p *SavePage) build(w, h int, font *foxtext.Font, th ui.Theme) {
	sc := ui.NewScene(w, h, th, nil, 12)
	if font != nil {
		sc.SetFont(font)
	}
	p.Scene = sc

	const margin, rowH, gap = 12, 40, 4
	win := &ui.Node{Kind: ui.Window, Name: "save.window", Text: i18n.T("save.title"),
		Rect:  image.Rect(margin, margin, w-margin, h-margin),
		Press: func(*ui.Node) { p.closeen = true },
	}
	sc.Add(win)

	p.slots = p.Store.List()
	const left, labelH = 10, 34
	cw := win.Rect.Dx() - left*2
	y := 34

	for _, sl := range p.slots {
		idx := sl.Index
		name := i18n.T("save.slot", idx)
		if idx == save.Auto {
			name = i18n.T("save.auto")
		}
		row := &ui.Node{Kind: ui.Panel, Name: fmt.Sprintf("save.row.%d", idx),
			Rect: image.Rect(left, y, left+cw, y+rowH)}
		win.Add(row)

		label := &ui.Node{Kind: ui.Label, Name: fmt.Sprintf("save.slot.%d", idx),
			Rect: image.Rect(6, 4, cw-150, 4+20), Text: slotLine(name, sl)}
		row.Add(label)
		p.labels[idx] = label

		// Buttons: 保存 (not on the autosave), 读取, 删除. Right-aligned, 44 wide.
		bx := cw - 6
		add := func(kind string, label string, act func()) {
			bx -= 46
			b := ui.NewButton(fmt.Sprintf("save.%d.%s", idx, kind), label,
				image.Rect(bx, 4, bx+42, rowH-4), func(*ui.Node) { act(); p.refresh() })
			if !sl.Exists {
				b.Disabled = kind != "write"
			}
			if idx == save.Auto && kind == "write" {
				b.Disabled = true
			}
			row.Add(b)
			if p.btns[idx] == nil {
				p.btns[idx] = map[string]*ui.Node{}
			}
			p.btns[idx][kind] = b
		}
		add("delete", i18n.T("save.button.delete"), func() { p.delete(idx) })
		add("load", i18n.T("save.button.load"), func() { p.load(idx) })
		if idx != save.Auto {
			add("write", i18n.T("save.button.write"), func() { p.write(idx) })
		}
		y += rowH + gap
	}

	p.status = &ui.Node{Kind: ui.Label, Name: "save.status",
		Rect: image.Rect(left, y+2, left+cw, y+22), Text: p.statusLine()}
	win.Add(p.status)
	win.Add(&ui.Node{Kind: ui.Label, Name: "save.keys",
		Rect: image.Rect(left, y+22, left+cw, y+42),
		Text: i18n.T("save.keys")})

	sc.OnCancel = func() bool {
		p.closeen = true
		return true
	}
	sc.FocusOn("save.slot.1")
	sc.SetFocusRing(true)
}

// refresh redraws the row texts after an action, because a save that succeeded and
// still reads "空" is worse than no feedback at all.
func (p *SavePage) refresh() {
	p.slots = p.Store.List()
	for _, sl := range p.slots {
		name := i18n.T("save.slot", sl.Index)
		if sl.Index == save.Auto {
			name = i18n.T("save.auto")
		}
		if l, ok := p.labels[sl.Index]; ok {
			l.Text = slotLine(name, sl)
		}
		for kind, b := range p.btns[sl.Index] {
			if kind == "write" {
				continue
			}
			b.Disabled = !sl.Exists
		}
	}
	if p.status != nil {
		p.status.Text = p.statusLine()
	}
}

func (p *SavePage) write(i int) {
	if p.hooks.Capture == nil {
		p.note = i18n.T("save.note.noContent")
		return
	}
	v, err := p.hooks.Capture()
	if err != nil {
		p.note = i18n.T("save.note.writeFailed", err.Error())
		return
	}
	m := save.Meta{When: time.Now()}
	if p.hooks.Scene != nil {
		m.Scene = p.hooks.Scene()
	}
	if p.hooks.Play != nil {
		m.Play = p.hooks.Play()
	}
	if err := p.Store.Save(i, m, v); err != nil {
		p.note = i18n.T("save.note.writeFailed", err.Error())
		return
	}
	p.note = i18n.T("save.note.wrote", i)
	p.report(p.note)
}

func (p *SavePage) load(i int) {
	if p.hooks.New == nil || p.hooks.Restore == nil {
		p.note = i18n.T("save.note.noLoad")
		return
	}
	dst := p.hooks.New()
	if _, err := p.Store.Load(i, dst); err != nil {
		p.note = i18n.T("save.note.loadFailed", err.Error())
		return
	}
	if err := p.hooks.Restore(dst); err != nil {
		p.note = i18n.T("save.note.loadFailed", err.Error())
		return
	}
	p.note = i18n.T("save.note.loaded", i)
	p.report(p.note)
	p.closeen = true
}

func (p *SavePage) delete(i int) {
	if err := p.Store.Delete(i); err != nil {
		p.note = i18n.T("save.note.deleteFailed", err.Error())
		return
	}
	p.note = i18n.T("save.note.deleted", i)
	p.report(p.note)
}

func (p *SavePage) report(msg string) {
	if p.hooks.After != nil {
		p.hooks.After(msg)
	}
}

func (p *SavePage) statusLine() string {
	if p.note == "" {
		return i18n.T("save.hint.auto")
	}
	return p.note
}

// slotLine is what a row says: the slot's name, then either its contents or "空".
func slotLine(name string, sl save.SlotInfo) string {
	if !sl.Exists {
		return name + " · " + i18n.T("save.empty")
	}
	when := sl.Meta.When.Local().Format("01-02 15:04")
	line := name + " · " + when
	if sl.Meta.Scene != "" {
		line += " · " + sl.Meta.Scene
	}
	if sl.Meta.Play > 0 {
		line += " · " + i18n.T("save.minutes", int(sl.Meta.Play/60))
	}
	return line
}

// themeFromSettings is the skin a page uses when the host did not name one.
func themeFromSettings(s settings.Settings) ui.Theme { return themeFor(s.Theme) }
