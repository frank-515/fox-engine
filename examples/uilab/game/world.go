// Package game is the third demo: a UI-heavy screen that exists to prove the
// engine's widget layer is usable for real interfaces, not just for a pause
// menu.
//
// What it puts on screen, all of it driven by the same pkg/ui.Scene:
//
//	tabs        三页（音频 / 图像 / 按键），每页一个滚动区
//	sliders     主音量 / 音乐 / 音效，鼠标拖动与左右键都能调
//	toggles     屏幕震动 / 像素对齐 / 垂直同步
//	options     分辨率 / 语言 / 主题色
//	modal       点"重置"弹出确认框，确认框打开时下层点不穿
//	toast       操作反馈，几帧后自己消失
//	tooltip     悬停提示，画在页脚
//
// Nothing here reads the mouse from Ebiten: the window adapter builds a ui.Input
// and calls Apply, and the headless host builds one from a request line. One
// implementation of "what did this click hit" serves the player, a test and an
// agent.
package game

import (
	"fmt"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/text"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// Logical canvas. 480x270 keeps the pixel scale honest and still fits a settings
// screen with three tabs.
const (
	viewW = 480
	viewH = 270
)

// Options configure a world.
type Options struct {
	// FontPath is the pixel font. Empty means the demo cannot draw text at all,
	// so it is an error rather than a silent fallback.
	FontPath string
	// Deterministic feeds the clock a fixed delta, so frame N is always the same
	// picture.
	Deterministic bool
	// Devices samples the real mouse and keyboard every frame. The window build
	// sets it; a headless host leaves it off, because there is no cursor there and
	// Ebiten would report 0,0 with no button, fighting the pointer the protocol set.
	Devices bool
	// StartTab starts on a page other than 音频, so a screenshot of the video or
	// key page does not need a scripted click first.
	StartTab int
	// StartModal opens with the confirm dialog up, for the same reason.
	StartModal bool
}

// World is one running screen, stepped by hand or by Ebiten.
type World struct {
	opts  Options
	eng   *engine.Engine
	face  *text.Font
	scene *ui.Scene

	frames int
	theme  ui.Theme

	// The settings this screen edits. A real game would load them from pkg/save;
	// the point here is that every control writes somewhere visible.
	master, music, sfx        float64
	shake, pixel, vsync       bool
	resIdx, langIdx, themeIdx int

	// tabs is the active page; the scene rebuilds its rows when it changes.
	tab int
	// modal is true while the confirm dialog is up.
	modal bool
	// last is the most recent action, shown in the status line so a headless
	// click has something to prove.
	last   string
	clicks int

	// chat is the fourth page: a wrapped log, an input field, a long contact list
	// and a bag grid. The first two are what a dialog needs, the last two are what
	// a 200-row inventory needs.
	chat    []chatMsg
	input   string
	contact int
	bagSel  int
	// pending input edges for the next frame, filled by SetAction.
	pend ui.Input
	// pointer is where the host last put the mouse, in logical pixels.
	pointer image.Point

	actions []string
}

var tabNames = []string{"音频", "图像", "按键", "聊天"}
var resNames = []string{"480x270", "960x540", "1440x810"}
var langNames = []string{"简体中文", "English", "日本語"}

// Theme names stay inside the subset font: 琥珀 and 莓 are not in it, and a
// missing glyph draws as a hollow box.
var themeNames = []string{"金色", "青色", "粉红"}

// theme colours per option, so the 主题色 row changes the picture.
var themeAccents = []color.RGBA{
	{R: 240, G: 186, B: 96, A: 255},
	{R: 126, G: 208, B: 160, A: 255},
	{R: 236, G: 130, B: 160, A: 255},
}

// NewWorld builds the screen and its engine.
func NewWorld(opts Options) (*World, error) {
	if opts.FontPath == "" {
		return nil, fmt.Errorf("uilab: a font path is required")
	}
	face, err := text.LoadFile(opts.FontPath, 12)
	if err != nil {
		return nil, fmt.Errorf("uilab: font: %w", err)
	}

	w := &World{
		opts:     opts,
		face:     face,
		master:   0.8,
		music:    0.6,
		sfx:      0.9,
		shake:    true,
		pixel:    true,
		resIdx:   1,
		langIdx:  0,
		themeIdx: 0,
		tab:      opts.StartTab,
		modal:    opts.StartModal,
		actions:  []string{"nav.up", "nav.down", "nav.left", "nav.right", "ui.confirm", "ui.cancel", "tab.next", "chat.send"},
		chat:     seedChat(),
		input:    "今晚八点，老地方？",
	}

	w.theme = ui.ThemeDark()
	w.theme.Accent = themeAccents[0]
	w.scene = ui.NewScene(viewW, viewH, w.theme, face.Face(), face.LineHeight())
	w.build()
	// Keyboard focus starts on the active tab, not always on the first one, and
	// on the safe button when a dialog is already up.
	if w.modal {
		w.scene.FocusOn("confirm.no")
	} else if w.tab >= 0 && w.tab < len(tabNames) {
		w.scene.FocusOn("tab." + tabNames[w.tab])
	}

	eng := engine.New(engine.Config{
		Title:         "Fox Engine - UI lab",
		Width:         viewW,
		Height:        viewH,
		Deterministic: opts.Deterministic,
		// The demo owns Escape: it closes the dialog, it does not quit the app.
		NoQuitKey: true,
	})
	eng.Add(&screenModule{w: w})
	w.eng = eng
	return w, nil
}

// build (re)lays the scene for the current tab and modal state.
func (w *World) build() {
	s := ui.NewScene(viewW, viewH, w.scene.Theme, w.scene.Face, w.scene.Line)
	s.SetFont(w.face)
	s.Toast = w.scene.Toast

	// Header.
	s.Add(&ui.Node{Kind: ui.Panel, Name: "header", Rect: image.Rect(8, 6, viewW-8, 26), Text: "Fox Engine · UI 实验室"})

	// Tabs as three buttons in the header, the active one disabled-looking but
	// still clickable (a real tab bar keeps the current tab pressable).
	tw := 64
	for i, name := range tabNames {
		x := 12 + i*(tw+4)
		idx := i
		s.Add(&ui.Node{
			Kind: ui.Button, Name: "tab." + name, Text: name,
			Rect: image.Rect(x, 30, x+tw, 48),
			Hint: "切到「" + name + "」",
			Press: func(*ui.Node) {
				w.tab = idx
				w.last = "切换页签：" + tabNames[idx]
				w.rebuild()
			},
		})
	}

	// Body panel: one page of rows.
	body := image.Rect(8, 52, viewW-8, viewH-58)
	s.Add(&ui.Node{Kind: ui.Panel, Name: "body", Rect: body})

	switch w.tab {
	case 0:
		w.pageAudio(s, body)
	case 1:
		w.pageVideo(s, body)
	case 2:
		w.pageKeys(s, body)
	case 3:
		w.pageChat(s, body)
	}

	// Footer: status + actions.
	s.Add(&ui.Node{Kind: ui.Label, Name: "status", Text: w.statusText(), Rect: image.Rect(10, viewH-54, 270, viewH-42)})
	s.Add(&ui.Node{Kind: ui.Label, Name: "hint", Text: "上下键选择 · 左右键调整 · Enter 确认 · 鼠标可点", Rect: image.Rect(10, viewH-18, 400, viewH-6), Disabled: true})

	buttons := []struct {
		name, label string
		press       func(*ui.Node)
	}{
		{"apply", "应用", func(*ui.Node) {
			w.last = "已应用：" + w.summary()
			s.Say("设置已保存", 90)
		}},
		{"reset", "重置", func(*ui.Node) {
			w.openConfirm()
		}},
		{"close", "关闭", func(*ui.Node) {
			w.last = "关闭（demo 里只是记一笔）"
			s.Say("关闭被按下", 90)
		}},
	}
	// A row of buttons, right-aligned, 56x16 with an 8px gap: the footer has
	// room for three and the labels to their left.
	for i, b := range buttons {
		x := viewW - 8 - (len(buttons)-i)*64 + 8
		y := viewH - 40
		s.Add(&ui.Node{Kind: ui.Button, Name: b.name, Text: b.label, Rect: image.Rect(x, y, x+56, y+16), Press: b.press, Hint: b.label})
	}

	if w.modal {
		s.SetModal(w.confirm(s))
	}

	// The scene is rebuilt from scratch on every tab change, theme change and
	// dialog open, so this assignment is what makes the new rows live. Forgetting
	// it is silent: the nodes go into a scene nobody draws.
	w.scene = s
}

// confirm appends the modal group. The scene's modal marker is set to the index
// the dialog starts at, which is what makes the panel behind it unclickable.
func (w *World) confirm(s *ui.Scene) *ui.Node {
	box := image.Rect(120, 96, viewW-120, 176)
	panel := &ui.Node{Kind: ui.Panel, Name: "confirm.panel", Rect: box, Text: "确认"}
	s.Add(panel)
	// The rows are children of the panel, not siblings: the modal marker is a
	// subtree, so a button added next to the panel would be outside it and dead.
	s.AddTo(panel,
		&ui.Node{Kind: ui.Label, Name: "confirm.text", Text: "重置会丢掉当前所有设置？",
			Rect: image.Rect(10, 26, box.Dx()-10, 42)},
		&ui.Node{Kind: ui.Button, Name: "confirm.yes", Text: "确认重置",
			Rect: image.Rect(12, box.Dy()-24, 108, box.Dy()-8), Press: func(*ui.Node) {
				w.resetSettings()
				w.closeConfirm()
				w.last = "已重置为默认值"
			}},
		&ui.Node{Kind: ui.Button, Name: "confirm.no", Text: "取消",
			Rect: image.Rect(box.Dx()-72, box.Dy()-24, box.Dx()-12, box.Dy()-8), Press: func(*ui.Node) {
				w.closeConfirm()
				w.last = "取消重置"
			}},
	)
	return panel
}

func (w *World) pageAudio(s *ui.Scene, body image.Rectangle) {
	rows := []*ui.Node{
		{Kind: ui.Label, Name: "audio.title", Text: "音量", Rect: image.Rect(body.Min.X+10, body.Min.Y+6, body.Max.X-10, body.Min.Y+20)},
		{Kind: ui.Slider, Name: "master", Text: "主音量", Value: w.master, StepSize: 0.05, Hint: "0% 到 100%",
			Rect:    image.Rect(body.Min.X+10, body.Min.Y+22, body.Min.X+220, body.Min.Y+38),
			Changed: func(n *ui.Node) { w.master = n.Value }},
		{Kind: ui.Slider, Name: "music", Text: "音乐", Value: w.music, StepSize: 0.05,
			Rect:    image.Rect(body.Min.X+10, body.Min.Y+42, body.Min.X+220, body.Min.Y+58),
			Changed: func(n *ui.Node) { w.music = n.Value }},
		{Kind: ui.Slider, Name: "sfx", Text: "音效", Value: w.sfx, StepSize: 0.05,
			Rect:    image.Rect(body.Min.X+10, body.Min.Y+62, body.Min.X+220, body.Min.Y+78),
			Changed: func(n *ui.Node) { w.sfx = n.Value }},
		{Kind: ui.Toggle, Name: "mute.music", Text: "静音音乐", On: w.music == 0,
			Rect: image.Rect(body.Min.X+10, body.Min.Y+86, body.Min.X+220, body.Min.Y+104),
			Changed: func(n *ui.Node) {
				if n.On {
					w.music = 0
				} else if w.music == 0 {
					w.music = 0.6
				}
			}},
	}
	s.Add(rows...)
	// A live readout, so a headless click can be checked against a number.
	s.Add(&ui.Node{Kind: ui.Label, Name: "audio.report", Text: w.audioSummary(), Rect: image.Rect(body.Min.X+240, body.Min.Y+22, body.Max.X-10, body.Min.Y+38), Disabled: true})
	// One label per line: s.text draws a single run, it does not wrap or break.
	s.Add(&ui.Node{Kind: ui.Label, Name: "audio.note", Text: "拖动滑块或用左右键", Rect: image.Rect(body.Min.X+240, body.Min.Y+44, body.Max.X-10, body.Min.Y+60), Disabled: true})
	s.Add(&ui.Node{Kind: ui.Label, Name: "audio.note2", Text: "改完按右下角应用", Rect: image.Rect(body.Min.X+240, body.Min.Y+62, body.Max.X-10, body.Min.Y+78), Disabled: true})
}

func (w *World) pageVideo(s *ui.Scene, body image.Rectangle) {
	s.Add(&ui.Node{Kind: ui.Label, Name: "video.title", Text: "画面", Rect: image.Rect(body.Min.X+10, body.Min.Y+6, body.Max.X-10, body.Min.Y+20)})
	s.Add(&ui.Node{Kind: ui.Options, Name: "resolution", Text: "分辨率", Items: resNames, Index: w.resIdx,
		Rect:    image.Rect(body.Min.X+10, body.Min.Y+22, body.Min.X+230, body.Min.Y+38),
		Hint:    "窗口越大，整数缩放的档位越高",
		Changed: func(n *ui.Node) { w.resIdx = n.Index; w.last = "分辨率 → " + resNames[n.Index] }})
	s.Add(&ui.Node{Kind: ui.Options, Name: "language", Text: "语言", Items: langNames, Index: w.langIdx,
		Rect:    image.Rect(body.Min.X+10, body.Min.Y+42, body.Min.X+230, body.Min.Y+58),
		Changed: func(n *ui.Node) { w.langIdx = n.Index; w.last = "语言 → " + langNames[n.Index] }})
	s.Add(&ui.Node{Kind: ui.Options, Name: "theme", Text: "主题色", Items: themeNames, Index: w.themeIdx,
		Rect: image.Rect(body.Min.X+10, body.Min.Y+62, body.Min.X+230, body.Min.Y+78),
		Changed: func(n *ui.Node) {
			w.themeIdx = n.Index
			w.theme.Accent = themeAccents[n.Index]
			w.scene.Theme.Accent = themeAccents[n.Index]
			w.last = "主题色 → " + themeNames[n.Index]
			w.rebuild()
		}})
	s.Add(&ui.Node{Kind: ui.Toggle, Name: "shake", Text: "屏幕震动", On: w.shake,
		Rect:    image.Rect(body.Min.X+10, body.Min.Y+86, body.Min.X+230, body.Min.Y+104),
		Changed: func(n *ui.Node) { w.shake = n.On }})
	s.Add(&ui.Node{Kind: ui.Toggle, Name: "pixel", Text: "像素对齐", On: w.pixel,
		Rect:    image.Rect(body.Min.X+10, body.Min.Y+106, body.Min.X+230, body.Min.Y+124),
		Changed: func(n *ui.Node) { w.pixel = n.On }})
	s.Add(&ui.Node{Kind: ui.Toggle, Name: "vsync", Text: "垂直同步", On: w.vsync,
		Rect:    image.Rect(body.Min.X+10, body.Min.Y+126, body.Min.X+230, body.Min.Y+144),
		Changed: func(n *ui.Node) { w.vsync = n.On }})

	// A swatch that follows the theme, drawn as a node so it is part of the
	// scene (and therefore of the hierarchy dump).
	s.Add(&ui.Node{Kind: ui.Panel, Name: "swatch", Rect: image.Rect(body.Min.X+250, body.Min.Y+22, body.Min.X+330, body.Min.Y+70), Text: "预览"})
	s.Add(&ui.Node{Kind: ui.Label, Name: "swatch.note", Text: "主题色会影响高亮与细边", Rect: image.Rect(body.Min.X+250, body.Min.Y+76, body.Max.X-10, body.Min.Y+92), Disabled: true})
}

func (w *World) pageKeys(s *ui.Scene, body image.Rectangle) {
	s.Add(&ui.Node{Kind: ui.Label, Name: "keys.title", Text: "按键（只读展示，演示列表行也能被拾取）", Rect: image.Rect(body.Min.X+10, body.Min.Y+6, body.Max.X-10, body.Min.Y+20)})
	rows := []string{
		"W A S D / 方向键   移动",
		"空格              开火",
		"F3                暂停菜单",
		"F5                强制重载素材",
		"W / S 或方向键     上下移动焦点",
		"Enter             确认当前控件",
	}
	for i, r := range rows {
		y := body.Min.Y + 24 + i*18
		s.Add(&ui.Node{Kind: ui.Label, Name: fmt.Sprintf("key.%d", i), Text: r, Rect: image.Rect(body.Min.X+12, y, body.Max.X-10, y+16)})
	}
}

func (w *World) statusText() string {
	if w.last == "" {
		return "等待操作…"
	}
	return fmt.Sprintf("%s（点击 %d 次）", w.last, w.clicks)
}

// audioSummary is the short readout next to the sliders: a headless click can
// be checked against these numbers.
func (w *World) audioSummary() string {
	return fmt.Sprintf("主 %.0f%% / 乐 %.0f%% / 效 %.0f%%", w.master*100, w.music*100, w.sfx*100)
}

func (w *World) summary() string {
	return fmt.Sprintf("主 %.0f%% · 乐 %.0f%% · 效 %.0f%% · %s · %s",
		w.master*100, w.music*100, w.sfx*100, resNames[w.resIdx], langNames[w.langIdx])
}

func (w *World) openConfirm() {
	w.modal = true
	w.rebuild()
	// Focus the safe button: a destructive default is a bug in a dialog.
	if w.scene.FocusOn("confirm.no") {
		w.last = "重置需要确认"
	}
}

func (w *World) closeConfirm() {
	w.modal = false
	w.rebuild()
}

func (w *World) resetSettings() {
	w.master, w.music, w.sfx = 0.8, 0.6, 0.9
	w.shake, w.pixel, w.vsync = true, true, false
	w.resIdx, w.langIdx, w.themeIdx = 1, 0, 0
	w.theme.Accent = themeAccents[0]
	w.scene.Theme.Accent = themeAccents[0]
	w.rebuild()
}

// rebuild re-lays the scene while keeping the toast and the pointer, because a
// rebuild happens on a click and losing the hover under the cursor is jarring.
func (w *World) rebuild() {
	toast := w.scene.Toast
	focus := w.focusedName()
	w.build()
	if focus != "" {
		w.scene.FocusOn(focus)
	}
	if toast != "" {
		w.scene.Say(toast, 60)
	}
	w.scene.Hover(float64(w.pointer.X), float64(w.pointer.Y))
}

// ---------------------------------------------------------------------------
// input

// Apply feeds one frame of intent into the scene. The window adapter and the
// headless commands both end up here.
func (w *World) Apply(in ui.Input) *ui.Node {
	w.pointer = in.Mouse
	// Enter in the chat page sends: the field owns typing, the page owns sending,
	// and the two meet here rather than inside pkg/ui, which knows nothing about
	// chat.
	if in.Activate && w.tab == 3 && w.focusedName() == "chat.input" {
		w.sendChat()
		in.Activate = false
	}
	hit := w.scene.Update(in)
	if hit != nil {
		w.clicks++
		if w.last == "" {
			w.last = "点击 " + hit.Name
		}
	}
	return hit
}

// SetAction turns an action name into an input edge for the next frame.
func (w *World) SetAction(name string, down bool) error {
	if !down {
		return nil // edges are consumed as they arrive; releasing does nothing
	}
	switch name {
	case "nav.up":
		w.pend.KeyUp = true
	case "nav.down":
		w.pend.KeyDown = true
	case "nav.left":
		w.pend.KeyLeft = true
	case "nav.right":
		w.pend.KeyRight = true
	case "ui.confirm":
		w.pend.Activate = true
	case "ui.cancel":
		if w.modal {
			w.closeConfirm()
		}
	case "tab.next":
		w.tab = (w.tab + 1) % len(tabNames)
		w.rebuild()
	case "chat.send":
		if w.tab != 3 {
			return fmt.Errorf("uilab: chat.send only works on the 聊天 page")
		}
		w.sendChat()
	default:
		return fmt.Errorf("uilab: unknown action %q", name)
	}
	return nil
}

// UIType feeds text into the focused field on the next step. The window adapter
// gets the same characters from ebiten.AppendInputChars; a test or an agent gets
// them from here, and both end up in ui.Input.Typed.
func (w *World) UIType(s string) error {
	w.pend.Typed = append(w.pend.Typed, []rune(s)...)
	return nil
}

// Actions lists the accepted names.
func (w *World) Actions() []string { return w.actions }

// ---------------------------------------------------------------------------
// headless.World

// Name identifies the demo in the protocol.
func (w *World) Name() string { return "uilab" }

// Size is the logical canvas.
func (w *World) Size() (int, int) { return viewW, viewH }

// Step advances one frame and draws it: the headless host has no Ebiten loop of
// its own, so a step that skipped drawing would leave Frame() one frame behind.
func (w *World) Step(dt float64) (int, error) {
	in := w.pend
	in.Mouse = w.pointer
	w.pend = ui.Input{}
	w.Apply(in)

	steps, err := w.eng.Step(dt)
	if err != nil {
		return steps, err
	}
	if w.eng.Render() == nil {
		return steps, fmt.Errorf("uilab: render failed: %w", w.eng.Err())
	}
	w.frames++
	return steps, nil
}

// Frame is the last drawn canvas.
func (w *World) Frame() (*ebiten.Image, error) { return w.eng.Buffer(), nil }

// Sprites is empty on purpose: this demo draws widgets, not sprites. The UI
// commands are the interface, which is exactly the split the engine promises.
func (w *World) Sprites() []headless.Sprite { return nil }

// Snapshot is the state an agent reads after a click.
func (w *World) Snapshot() (any, error) {
	return map[string]any{
		"tab":     tabNames[w.tab],
		"modal":   w.modal,
		"master":  w.master,
		"music":   w.music,
		"sfx":     w.sfx,
		"shake":   w.shake,
		"pixel":   w.pixel,
		"vsync":   w.vsync,
		"res":     resNames[w.resIdx],
		"lang":    langNames[w.langIdx],
		"theme":   themeNames[w.themeIdx],
		"last":    w.last,
		"clicks":  w.clicks,
		"frame":   w.frames,
		"focused": w.focusedName(),
		"msgs":    len(w.chat),
		"input":   w.input,
		"contact": w.contact,
		"bag":     w.bagSel,
	}, nil
}

// Reset rebuilds the whole screen, defaults included.
func (w *World) Reset() error {
	w.tab, w.modal = 0, false
	w.last, w.clicks = "", 0
	w.chat, w.input, w.contact, w.bagSel = seedChat(), "今晚八点，老地方？", 0, 0
	w.pend = ui.Input{}
	w.pointer = image.Point{}
	w.resetSettings()
	return nil
}

// Close releases the engine's modules.
func (w *World) Close() error { return w.eng.Close() }

// ---------------------------------------------------------------------------
// the UI layer as a protocol surface

// UINodes lists the widgets in draw order.
func (w *World) UINodes() []headless.UINode {
	focused := w.focusedName()
	hovered := w.scene.Hovered()
	out := make([]headless.UINode, 0, 32)
	order := 0
	parent := ""
	w.scene.WalkDepth(func(n *ui.Node, abs image.Rectangle, depth int) {
		if n.Parent != nil {
			parent = n.Parent.Name
		} else {
			parent = ""
		}
		out = append(out, headless.UINode{
			Order:     order,
			Name:      n.Name,
			Kind:      string(n.Kind),
			Parent:    parent,
			Depth:     depth,
			Rect:      [4]float64{float64(abs.Min.X), float64(abs.Min.Y), float64(abs.Dx()), float64(abs.Dy())},
			Text:      n.Text,
			Value:     n.Summary(),
			Scroll:    int(n.Scroll),
			Focused:   n.Name == focused && focused != "",
			Hovered:   n == hovered,
			Enabled:   !n.Disabled,
			Focusable: n.Focusable(),
		})
		order++
	})
	return out
}

// UIClick presses at a canvas point.
func (w *World) UIClick(x, y float64) (string, error) {
	w.pointer = image.Pt(int(x), int(y))
	hit := w.Apply(ui.Input{Mouse: w.pointer, Pressed: true, Down: true, Released: true})
	if hit == nil {
		return "", nil
	}
	if w.last == "" {
		w.last = "点击 " + hit.Name
	}
	return hit.Name, nil
}

// UIHover moves the pointer.
func (w *World) UIHover(x, y float64) error {
	w.pointer = image.Pt(int(x), int(y))
	w.scene.Hover(x, y)
	return nil
}

// UIDrag presses, moves through three frames and releases, so the gesture crosses
// the drag threshold. Two points and no motion frames would read as a click.
func (w *World) UIDrag(x1, y1, x2, y2 float64) (string, error) {
	from := image.Pt(int(x1), int(y1))
	to := image.Pt(int(x2), int(y2))
	w.Apply(ui.Input{Mouse: from, Pressed: true, Down: true})
	for i := 1; i <= 3; i++ {
		w.Apply(ui.Input{Mouse: image.Pt(
			from.X+(to.X-from.X)*i/4,
			from.Y+(to.Y-from.Y)*i/4), Down: true})
	}
	w.pointer = to
	hit := w.Apply(ui.Input{Mouse: to, Released: true})
	if hit == nil {
		return "", nil
	}
	return hit.Name, nil
}

// UIScroll turns the wheel at a canvas point, one frame. Positive dy scrolls a
// list down, which is the direction a mouse reports for wheel-away.
func (w *World) UIScroll(x, y, dy float64) error {
	w.pointer = image.Pt(int(x), int(y))
	w.Apply(ui.Input{Mouse: w.pointer, Wheel: dy})
	return nil
}

func (w *World) focusedName() string {
	if n := w.scene.Focused(); n != nil {
		return n.Name
	}
	return ""
}

// ---------------------------------------------------------------------------
// engine module

// screenModule draws the scene and, in a window, translates real devices into
// ui.Input. It reads Ebiten only in Update, which the headless host never calls
// with a device attached.
type screenModule struct{ w *World }

func (m *screenModule) Name() string  { return "uilab.screen" }
func (m *screenModule) Priority() int { return 0 }

func (m *screenModule) Init(*engine.Ctx) error { return nil }

func (m *screenModule) Update(c *engine.Ctx) {
	if !m.w.opts.Devices {
		return
	}
	mx, my := c.Screen.ToLogical(ebiten.CursorPosition())
	in := ui.Input{
		Mouse:    image.Pt(mx, my),
		Down:     ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft),
		Pressed:  inpututilIsJustPressed(),
		Released: inpututilIsJustReleased(),
		KeyUp:    keyJustPressed(ebiten.KeyUp) || keyJustPressed(ebiten.KeyW),
		KeyDown:  keyJustPressed(ebiten.KeyDown) || keyJustPressed(ebiten.KeyS),
		KeyLeft:  keyJustPressed(ebiten.KeyLeft) || keyJustPressed(ebiten.KeyA),
		KeyRight: keyJustPressed(ebiten.KeyRight) || keyJustPressed(ebiten.KeyD),
		Activate: keyJustPressed(ebiten.KeyEnter) || keyJustPressed(ebiten.KeySpace),
	}
	m.w.Apply(in)
}

// The three device questions the module asks, in one place: Ebiten's input
// helpers on one side, plain booleans on the other.
func keyJustPressed(k ebiten.Key) bool { return inpututil.IsKeyJustPressed(k) }

func inpututilIsJustPressed() bool {
	return inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
}

func inpututilIsJustReleased() bool {
	return inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft)
}

func (m *screenModule) Draw(c *engine.Ctx, dst *ebiten.Image) {
	// A flat two-tone backdrop, so the panels have something to sit on and the
	// frame is not mostly transparent.
	dst.Fill(color.RGBA{R: 22, G: 21, B: 26, A: 255})
	vector.DrawFilledRect(dst, 0, 0, viewW, 4, m.w.scene.Theme.Accent, false)
	m.w.scene.Draw(dst)
	_ = c
}

// Add registers extra engine modules, the way the other demos take a capture hook.
func (w *World) Add(modules ...engine.Module) { w.eng.Add(modules...) }

// Run opens the window and blocks. The window build sets Options.Devices.
func (w *World) Run() error { return w.eng.Run() }

// snapshotMap is Snapshot without the interface wrapper, for the capture hook.
func (w *World) snapshotMap() map[string]any {
	s, _ := w.Snapshot()
	m, _ := s.(map[string]any)
	return m
}

// ---------------------------------------------------------------------------
// the fourth page: a chat window

// chatMsg is one line of the log. Sender is drawn in the accent colour, Body in
// the normal one, and the two wrap as a single paragraph.
type chatMsg struct {
	Sender string
	Body   string
	Mine   bool
}

// seedChat is the log the page opens with: short lines, a long one that has to
// wrap three times, and one with a missing glyph so the tofu path is visible on
// purpose. A demo that only shows the happy path is a demo that hides the bug.
func seedChat() []chatMsg {
	return []chatMsg{
		{"系统", "欢迎回到狐狸邮箱。这里是一条会自动换行的系统消息。", false},
		{"臭包", "今晚八点，老地方？我把引擎的 UI 层又改了一版，窗口、列表、槽位都能点了。", false},
		{"小狐狸", "行。不过先说好，别再动我的 MacBook。", true},
		{"臭包", "……我只是在 Mac mini 上跑构建。真的。", false},
		{"系统", "这条消息故意很长，用来验证换行：狐狸在雪地里走了很久，脚下的雪发出细碎的声响，远处的灯一盏一盏亮起来，像是有人在数着什么。", false},
		{"小狐狸", "这句里有字库缺的字：龘靐齉。它们会画成空心方块，而不是悄悄消失。", true},
	}
}

// pageChat lays out the chat page. Every rectangle comes from the layout helpers,
// not from a hand-written constant: the log takes the space the header and the
// input row leave, and the two side panels are anchored to the body's right edge.
func (w *World) pageChat(s *ui.Scene, body image.Rectangle) {
	pane := body.Inset(6)
	// The log window is two thirds wide, the side column the rest.
	split := pane.Min.X + (pane.Dx()*2)/3 - 4

	logBox := image.Rect(pane.Min.X, pane.Min.Y, split, pane.Max.Y)
	sideBox := image.Rect(split+8, pane.Min.Y, pane.Max.X, pane.Max.Y)

	// Window frames.
	s.Add(&ui.Node{Kind: ui.Window, Name: "chat.win", Rect: logBox, Text: "狐狸邮箱"})
	inner := ui.ThemeDark().Inset(logBox).Sub(logBox.Min)
	// Inside the window: title bar, log, input row. VBox hands out the bands so a
	// taller input row moves the log's bottom edge instead of overlapping it.
	flow := ui.VBox(inner.Inset(2), 3)
	flow.Next(12) // the title bar the chrome draws
	logArea := flow.Rest()
	// Reserve the input row at the bottom of what is left.
	inputH := 18
	logArea.Max.Y -= inputH + 4
	row := image.Rect(logArea.Min.X, logArea.Max.Y+4, logArea.Max.X, logArea.Max.Y+4+inputH)

	// The log: one List of wrapped rows, each with a coloured sender.
	items := make([]string, len(w.chat))
	spans := make([][]text.Span, len(w.chat))
	for i, m := range w.chat {
		items[i] = m.Sender + "：" + m.Body
		name := w.theme.Accent
		if m.Mine {
			name = w.theme.TextDim
		}
		spans[i] = []text.Span{
			text.Styled(m.Sender+"：", name),
			text.Styled(m.Body, w.theme.Text),
		}
	}
	log := ui.NewList("chat.log", logArea, items, len(items)-1)
	// Row height is the font's line box plus a gap: the glyphs fill the line box,
	// so using it raw makes two rows' descenders touch.
	lineH := w.face.LineHeight() + 4
	log.Rows = ui.NewRows(items, w.face, float64(logArea.Dx()-16), lineH)
	log.ItemSpans = spans
	// Start at the newest message: total height minus the viewport, clamped, is
	// what "scrolled to the bottom" means for a pixel-scrolled list.
	if over := log.Rows.Total() - float64(logArea.Dy()); over > 0 {
		log.Scroll = over
	}
	s.AddTo(s.Find("chat.win"), log)

	// Input row: a field that grows to fill the row minus the send button.
	sendW := 44
	field := &ui.Node{Kind: ui.Field, Name: "chat.input", Rect: image.Rect(row.Min.X, row.Min.Y, row.Max.X-sendW-4, row.Max.Y),
		Text: w.input, MaxLen: 60, Hint: "说点什么…",
		Changed: func(n *ui.Node) { w.input = n.Text }}
	s.AddTo(s.Find("chat.win"), field)
	s.AddTo(s.Find("chat.win"), &ui.Node{
		Kind: ui.Button, Name: "chat.send", Text: "发送",
		Rect: image.Rect(row.Max.X-sendW, row.Min.Y, row.Max.X, row.Max.Y),
		Hint: "Enter 也能发送", Press: func(*ui.Node) { w.sendChat() },
	})

	// Side column: contacts on top (three fifths), bag below. The split is one
	// number; the two windows and everything inside them follow.
	splitY := sideBox.Min.Y + sideBox.Dy()*3/5
	contacts := image.Rect(sideBox.Min.X, sideBox.Min.Y, sideBox.Max.X, splitY-4)
	bag := image.Rect(sideBox.Min.X, splitY, sideBox.Max.X, sideBox.Max.Y)

	s.Add(&ui.Node{Kind: ui.Window, Name: "chat.contacts", Rect: contacts, Text: "联系人 200"})
	cw := ui.ThemeDark().Inset(contacts).Sub(contacts.Min)
	cw.Min.Y += 12
	cItems := make([]string, 200)
	for i := range cItems {
		cItems[i] = fmt.Sprintf("狐狸的朋友 %03d", i+1)
	}
	cl := ui.NewList("chat.contacts.list", cw.Inset(2), cItems, w.contact)
	cl.Changed = func(n *ui.Node) { w.contact = n.Index }
	s.AddTo(s.Find("chat.contacts"), cl)

	s.Add(&ui.Node{Kind: ui.Window, Name: "chat.bag", Rect: bag, Text: "背包 24×9"})
	bw := ui.ThemeDark().Inset(bag).Sub(bag.Min)
	bw.Min.Y += 12
	grid := &ui.Node{Kind: ui.Grid, Name: "chat.bag.grid", Rect: bw.Inset(2),
		Cols: 9, CellW: 14, CellH: 14, Count: 24 * 9,
		Index: w.bagSel,
		DrawCell: func(dst *ebiten.Image, r image.Rectangle, idx int) {
			fill := w.theme.PanelRaised
			if idx == w.bagSel {
				fill = w.theme.Accent
			}
			vector.DrawFilledRect(dst, float32(r.Min.X)+1, float32(r.Min.Y)+1, float32(r.Dx())-2, float32(r.Dy())-2, fill, false)
			vector.StrokeRect(dst, float32(r.Min.X)+0.5, float32(r.Min.Y)+0.5, float32(r.Dx())-1, float32(r.Dy())-1, 1, w.theme.PanelBorder, false)
		},
		PressCell: func(idx int) { w.bagSel = idx; w.last = fmt.Sprintf("背包格 %d", idx+1) },
	}
	s.AddTo(s.Find("chat.bag"), grid)

}

// sendChat appends what is in the field (or the seeded text when it is empty) to
// the log, then rebuilds so the new row is measured and the view jumps to it.
func (w *World) sendChat() {
	body := w.input
	if body == "" {
		body = "（空消息）"
	}
	w.chat = append(w.chat, chatMsg{Sender: "小狐狸", Body: body, Mine: true})
	if len(w.chat) > 60 {
		w.chat = w.chat[len(w.chat)-60:]
	}
	w.input = ""
	w.last = "已发送：" + body
	w.rebuild()
	w.scene.FocusOn("chat.input")
}
