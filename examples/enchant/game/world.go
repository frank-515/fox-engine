// Package game is the fourth demo, and the one that answers "can this engine's UI
// carry a real game interface": a floating, draggable window over a live scene,
// an inventory grid you can drag items out of and into, a scrolled bag list, a
// tooltip on every control, three enchant options whose cost is paid from a
// second slot, and a theme you can swap while it runs.
//
// The shape is deliberately the one Minecraft's enchantment table has: two input
// slots on the left, three priced options on the right, a progress bar and a
// level readout underneath. Nothing here is Minecraft-specific code — it is one
// Window, two Slots, three Buttons, one List, one Progress and one Options row,
// all built out of pkg/ui.
//
// Every control is a Node with a name, so the headless protocol can list it,
// click it, drag it and scroll it without the host knowing what a "bag" is.
package game

import (
	"fmt"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/text"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// Logical canvas: the same 480x270 the other demos use, so the pixel font and
// the scale stay honest.
const (
	viewW = 480
	viewH = 270
)

// Options configure the world.
type Options struct {
	// FontPath is the pixel font. Empty is an error, not a silent fallback.
	FontPath string
	// Deterministic feeds the clock a fixed delta so frame N is always the same
	// picture; a capture and a headless run then agree byte for byte.
	Deterministic bool
	// Devices samples the real mouse and keyboard. The window build sets it; a
	// headless host leaves it off.
	Devices bool
	// StartBag and StartSettings open a window at frame 0, so a screenshot of a
	// particular window needs no scripted click first.
	StartBag, StartSettings bool
	// StartTheme picks the opening skin by name ("dark", "light", "ember"); empty
	// means the first preset. A screenshot of each skin then needs no click.
	StartTheme string
}

// enchant is one priced option on the table.
type enchant struct {
	name  string
	level int
	lapis int
	hint  string
}

// the offers, in the order they sit in the window.
var enchants = []enchant{
	{"耐久 III", 3, 1, "耐久：每一级都让工具更慢地掉耐久"},
	{"锋利 IV", 4, 2, "锋利：每一级增加一点近战伤害"},
	{"保护 II", 2, 1, "保护：每一级减少一点受到的伤害"},
}

// bagItems is the scrolled list: a dozen names, enough that the list overflows
// and its scrollbar has something to say.
var bagItems = []string{
	"钻石剑", "青金石", "附魔书", "金苹果", "红石", "火把",
	"圆石", "铁锭", "皮革", "羽毛", "线", "黏液球",
}

var bagHints = map[string]string{
	"钻石剑": "伤害 7 · 耐久 1561",
	"青金石": "附魔的价钱",
	"附魔书": "把附魔存下来",
	"金苹果": "回血，也回饥饿",
}

// World is one running screen, stepped by hand or by Ebiten.
type World struct {
	opts  Options
	eng   *engine.Engine
	face  *text.Font
	scene *ui.Scene

	frames int

	// The two input slots and the hotbar. These are the state; the nodes read it
	// through closures, which is why dragging an item into a slot needs no
	// copy-back step.
	slotItem  *ui.Item
	slotLapis *ui.Item
	hotbar    [5]*ui.Item

	// Progression, so the cost of an option has something to be paid from.
	level     int
	enchanted string
	offer     int

	bagIdx  int
	last    string
	clicks  int
	themes  int
	bagOpen bool
	setOpen bool
	showTip bool

	// pending input edges for the next frame, filled by SetAction.
	pend ui.Input
	// pointer is where the host last put the mouse, in logical pixels.
	pointer image.Point

	// nodes whose text or state refresh() rewrites.
	status   *ui.Node
	progress *ui.Node
	optRows  []*ui.Node
	bagInfo  *ui.Node
	itemSlot *ui.Node
	lapSlot  *ui.Node

	bagWin *ui.Node
	setWin *ui.Node

	actions []string
}

// themeIndex resolves a preset name to its row, falling back to the first.
func themeIndex(name string) int {
	for i, t := range ui.Themes() {
		if t.Name == name {
			return i
		}
	}
	return 0
}

// NewWorld builds the screen and its engine.
func NewWorld(opts Options) (*World, error) {
	if opts.FontPath == "" {
		return nil, fmt.Errorf("enchant: a font path is required")
	}
	font, err := text.LoadFile(opts.FontPath, 12)
	if err != nil {
		return nil, fmt.Errorf("enchant: font: %w", err)
	}

	w := &World{
		opts:     opts,
		face:     font,
		level:    12,
		themes:   0,
		bagOpen:  opts.StartBag,
		setOpen:  opts.StartSettings,
		showTip:  true,
		slotItem: &ui.Item{Name: "钻石剑", Colour: color.RGBA{R: 150, G: 214, B: 232, A: 255}},
		slotLapis: &ui.Item{Name: "青金石", Count: 8,
			Colour: color.RGBA{R: 62, G: 92, B: 200, A: 255}},
		hotbar: [5]*ui.Item{
			{Name: "钻石剑", Colour: color.RGBA{R: 150, G: 214, B: 232, A: 255}},
			{Name: "青金石", Count: 8, Colour: color.RGBA{R: 62, G: 92, B: 200, A: 255}},
			{Name: "附魔书", Colour: color.RGBA{R: 196, G: 160, B: 96, A: 255}},
			{Name: "金苹果", Count: 2, Colour: color.RGBA{R: 232, G: 196, B: 64, A: 255}},
			nil,
		},
		actions: []string{"nav.up", "nav.down", "nav.left", "nav.right",
			"ui.confirm", "bag.toggle", "set.toggle", "theme.next", "ench.go"},
	}
	w.themes = themeIndex(opts.StartTheme)
	w.scene = ui.NewScene(viewW, viewH, ui.ThemeByIndex(w.themes), font.Face(), font.LineHeight())
	w.build()
	w.refresh()

	eng := engine.New(engine.Config{
		Title:         "Fox Engine - Enchant table",
		Width:         viewW,
		Height:        viewH,
		Deterministic: opts.Deterministic,
		// The demo owns Escape: it closes the front window, it does not quit.
		NoQuitKey: true,
	})
	eng.Add(&screenModule{w: w})
	w.eng = eng
	return w, nil
}

// build lays out the whole screen once. Unlike the settings demo this one never
// rebuilds: every control reads the world's state through a closure, so state
// changes are a refresh(), not a new scene. That is what makes a drag survive a
// state change — the node the pointer grabbed is still the node it is holding.
func (w *World) build() {
	s := w.scene

	// ---- top bar ----------------------------------------------------------
	s.Add(&ui.Node{Kind: ui.Panel, Name: "bar", Rect: image.Rect(6, 5, viewW-6, 25), Text: "Fox Engine · 附魔台"})
	s.Add(ui.NewButton("bar.bag", "背包", image.Rect(352, 9, 404, 23), func(*ui.Node) { w.toggleBag() }).
		WithHint("打开或收起背包窗口"))
	s.Add(ui.NewButton("bar.set", "设置", image.Rect(408, 9, 460, 23), func(*ui.Node) { w.toggleSettings() }).
		WithHint("主题、提示与其它设置"))

	// ---- the hotbar -------------------------------------------------------
	for i := 0; i < 5; i++ {
		idx := i
		slot := ui.NewSlot(fmt.Sprintf("bar.%d", i), image.Rect(176+i*24, viewH-40, 196+i*24, viewH-20),
			func(*ui.Node) *ui.Item { return w.hotbar[idx] }, w.dropHandler(fmt.Sprintf("bar.%d", i)))
		slot.Hint = fmt.Sprintf("快捷栏第 %d 格 · 可拖到附魔台", i+1)
		s.Add(slot)
	}

	// ---- the enchanting table window --------------------------------------
	win := &ui.Node{
		Kind: ui.Window, Name: "table", Text: "附魔台",
		Rect: image.Rect(16, 30, 376, 216), Clip: true,
	}
	win.Press = func(*ui.Node) {
		w.last = "附魔台被关掉了"
		w.scene.Say("附魔台已关闭 · 点顶栏「背包」可以再开", 90)
	}
	s.Add(win)

	// Two input slots on the left, the way the table reads: what you enchant, and
	// what you pay with.
	w.itemSlot = ui.NewSlot("table.slot.item", image.Rect(12, 26, 32, 46),
		func(*ui.Node) *ui.Item { return w.slotItem }, w.dropHandler("table.slot.item"))
	w.itemSlot.Hint = "放要附魔的物品：点背包里的名字，或从下面快捷栏拖过来"
	w.lapSlot = ui.NewSlot("table.slot.lapis", image.Rect(12, 52, 32, 72),
		func(*ui.Node) *ui.Item { return w.slotLapis }, w.dropHandler("table.slot.lapis"))
	w.lapSlot.Hint = "放青金石：每次附魔扣 1 到 2 颗"
	win.Add(w.itemSlot, w.lapSlot,
		&ui.Node{Kind: ui.Label, Name: "table.label.item", Text: "物品",
			Rect: image.Rect(36, 28, 80, 44)},
		&ui.Node{Kind: ui.Label, Name: "table.label.lapis", Text: "青金石",
			Rect: image.Rect(36, 54, 80, 70)})

	// Three priced options, the way the table offers them.
	for i := range enchants {
		idx := i
		row := ui.NewButton(fmt.Sprintf("table.opt.%d", i), "", image.Rect(96, 26+i*24, 344, 44+i*24), func(*ui.Node) {
			w.offer = idx
			w.last = "选中 " + enchants[idx].name
			w.refresh()
		})
		row.Hint = enchants[i].hint
		w.optRows = append(w.optRows, row)
		win.Add(row)
	}

	// A progress bar and a readout: what a game shows instead of a log line.
	w.progress = ui.NewProgress("table.progress", image.Rect(12, 100, 344, 106), 0)
	win.Add(w.progress,
		&ui.Node{Kind: ui.Label, Name: "table.cost", Text: "等级进度", Rect: image.Rect(12, 110, 140, 124), Disabled: true},
		&ui.Node{Kind: ui.Separator, Name: "table.rule", Rect: image.Rect(12, 128, 344, 129)})

	w.status = &ui.Node{Kind: ui.Label, Name: "table.status", Text: "", Rect: image.Rect(12, 134, 344, 148)}
	win.Add(w.status)

	win.Add(ui.NewButton("table.go", "附魔", image.Rect(12, 154, 72, 172), func(*ui.Node) { w.enchant(w.offer) }).
		WithHint("支付等级与青金石，给槽里的物品附魔"))
	win.Add(ui.NewButton("table.pick", "换一个", image.Rect(78, 154, 138, 172), func(*ui.Node) {
		w.offer = (w.offer + 1) % len(enchants)
		w.last = "选中 " + enchants[w.offer].name
		w.refresh()
	}).WithHint("在三个附魔之间轮换"))
	win.Add(ui.NewButton("table.reset", "清空", image.Rect(144, 154, 204, 172), func(*ui.Node) {
		w.slotItem, w.slotLapis = nil, nil
		w.offer = 0
		w.refresh()
		w.scene.Say("两个槽都清空了", 60)
	}).WithHint("把两个槽都清空"))

	// ---- the bag window ---------------------------------------------------
	w.bagWin = &ui.Node{Kind: ui.Window, Name: "bag", Text: "背包",
		Rect: image.Rect(252, 92, 470, 248), Clip: true}
	w.bagWin.Press = func(*ui.Node) { w.bagOpen = false }
	s.Add(w.bagWin)

	list := ui.NewList("bag.list", image.Rect(10, 24, 208, 114), bagItems, w.bagIdx)
	list.Hint = "滚轮滚动 · 点一行选中 · 上下键也行"
	list.Changed = func(n *ui.Node) {
		w.bagIdx = n.Index
		w.last = "背包选中 " + bagItems[n.Index]
		w.refresh()
	}
	list.Press = func(n *ui.Node) {
		w.bagIdx = n.Index
		w.refresh()
	}
	w.bagWin.Add(list)

	w.bagInfo = &ui.Node{Kind: ui.Label, Name: "bag.info", Text: "", Rect: image.Rect(10, 118, 208, 132)}
	w.bagWin.Add(w.bagInfo)
	w.bagWin.Add(ui.NewButton("bag.put", "放进附魔槽", image.Rect(10, 136, 116, 154), func(*ui.Node) {
		if w.bagIdx < 0 || w.bagIdx >= len(bagItems) {
			return
		}
		name := bagItems[w.bagIdx]
		w.slotItem = &ui.Item{Name: name}
		w.last = "放入 " + name
		w.refresh()
		w.scene.Say("已放入："+name, 60)
	}).WithHint("把选中的物品放进附魔台的物品槽"))

	// ---- the settings window ---------------------------------------------
	w.setWin = &ui.Node{Kind: ui.Window, Name: "settings", Text: "设置",
		Rect: image.Rect(302, 26, 472, 150), Clip: true}
	w.setWin.Press = func(*ui.Node) { w.setOpen = false }
	s.Add(w.setWin)

	names := make([]string, 0, len(ui.Themes()))
	for _, t := range ui.Themes() {
		names = append(names, t.Name)
	}
	w.setWin.Add(ui.NewOptions("set.theme", "主题", image.Rect(10, 24, 160, 44), names, w.themes, func(n *ui.Node) {
		w.themes = n.Index
		w.scene.Theme = ui.ThemeByIndex(n.Index)
		w.last = "主题 → " + names[n.Index]
		w.refresh()
	}).WithHint("暗色、亮色、炉火，切了立刻生效"))
	w.setWin.Add(ui.NewToggle("set.tip", "显示提示", image.Rect(10, 50, 160, 70), w.showTip, func(n *ui.Node) {
		w.showTip = n.On
		w.scene.Theme.Normalize()
		w.last = "提示 → " + onOff(n.On)
	}))
	w.setWin.Add(&ui.Node{Kind: ui.Label, Name: "set.note", Text: "拖标题栏 · 右上角关",
		Rect: image.Rect(10, 76, 160, 90), Disabled: true})
	w.setWin.Add(ui.NewButton("set.close", "关掉设置", image.Rect(10, 96, 106, 116), func(*ui.Node) {
		w.setOpen = false
		w.refresh()
	}))

	// One row of state the headless host reads back, so a click has a number.
	s.Add(&ui.Node{Kind: ui.Label, Name: "hint", Text: "拖标题栏移动窗口 · 拖物品到槽里 · 滚轮翻背包 · Esc 关闭",
		Rect: image.Rect(8, viewH-16, 400, viewH-2), Disabled: true})

	w.bagWin.Hidden = !w.bagOpen
	w.setWin.Hidden = !w.setOpen
}

// dropHandler routes a drop on a named slot to the world's state.
func (w *World) dropHandler(dst string) func(*ui.Node, *ui.Item, *ui.Node) bool {
	return func(_ *ui.Node, it *ui.Item, src *ui.Node) bool {
		if src == nil || src.Name == dst {
			return false
		}
		from := w.slotOf(src.Name)
		to := w.slotOf(dst)
		if from == nil || to == nil {
			return false
		}
		// Swap rather than clobber: dropping onto a full slot must not delete the
		// item that was there, or a drag becomes a way to lose things.
		*from, *to = *to, it
		w.last = "移动 " + it.Name + " → " + dst
		w.refresh()
		return true
	}
}

// slotOf hands out the variable behind a slot name, so a drop can write it.
func (w *World) slotOf(name string) **ui.Item {
	switch name {
	case "table.slot.item":
		return &w.slotItem
	case "table.slot.lapis":
		return &w.slotLapis
	}
	for i := 0; i < 5; i++ {
		if name == fmt.Sprintf("bar.%d", i) {
			return &w.hotbar[i]
		}
	}
	return nil
}

// refresh rewrites every node whose text or enabled state depends on the world.
// One function, called after any change, so no control can show a stale number.
func (w *World) refresh() {
	for i, row := range w.optRows {
		e := enchants[i]
		row.Text = fmt.Sprintf("%s · %d级 · %d颗", e.name, e.level, e.lapis)
		row.Disabled = !w.canPay(i)
	}
	lapis := 0
	if w.slotLapis != nil {
		lapis = w.slotLapis.Count
	}
	item := "空"
	if w.slotItem != nil {
		item = w.slotItem.Name
		if w.enchanted != "" && w.slotItem.Name == w.enchanted {
			item += "（已附魔）"
		}
	}
	w.status.Text = fmt.Sprintf("物品 %s · 青金石 %d · 等级 %d", item, lapis, w.level)

	w.progress.Value = float64(w.level%10) / 10
	w.progress.Text = ""
	if w.progress.Value < 0.02 {
		w.progress.Value = 0.02
	}

	w.itemSlot.Hint = "物品槽：" + item
	w.lapSlot.Hint = fmt.Sprintf("青金石槽：%d 颗", lapis)

	w.bagInfo.Text = ""
	if w.bagIdx >= 0 && w.bagIdx < len(bagItems) {
		name := bagItems[w.bagIdx]
		hint := bagHints[name]
		if hint == "" {
			hint = "普通材料"
		}
		w.bagInfo.Text = name + "：" + hint
	}

	w.bagWin.Hidden = !w.bagOpen
	w.setWin.Hidden = !w.setOpen

	// The theme row and the toggle write their own state; nothing to do here.
	if w.showTip {
		for i, row := range w.optRows {
			row.Hint = enchants[i].hint
		}
	} else {
		for _, row := range w.optRows {
			row.Hint = ""
		}
	}
}

// canPay reports whether an option is affordable right now.
func (w *World) canPay(i int) bool {
	if i < 0 || i >= len(enchants) || w.slotItem == nil {
		return false
	}
	e := enchants[i]
	if w.level < e.level {
		return false
	}
	if w.slotLapis == nil || w.slotLapis.Count < e.lapis {
		return false
	}
	return true
}

// enchant pays and applies an option.
func (w *World) enchant(i int) {
	if !w.canPay(i) {
		w.last = "附魔失败：等级或青金石不够"
		w.scene.Say("不够：需要等级与青金石", 80)
		return
	}
	e := enchants[i]
	w.level -= e.level
	w.slotLapis.Count -= e.lapis
	if w.slotLapis.Count <= 0 {
		w.slotLapis = nil
	}
	w.enchanted = w.slotItem.Name
	w.itemSlot.Hint = w.slotItem.Name + " · " + e.name
	w.last = "附魔成功：" + e.name
	w.scene.Say("附魔成功："+e.name, 90)
	w.refresh()
}

func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
}

// toggleBag and toggleSettings are the top bar's two jobs.
func (w *World) toggleBag() {
	w.bagOpen = !w.bagOpen
	w.refresh()
}

func (w *World) toggleSettings() {
	w.setOpen = !w.setOpen
	w.refresh()
}

// ---------------------------------------------------------------------------
// input

// Apply feeds one frame of intent into the scene. The window adapter and the
// headless commands both end up here.
func (w *World) Apply(in ui.Input) *ui.Node {
	w.pointer = in.Mouse
	hit := w.scene.Update(in)
	if hit != nil {
		w.clicks++
	}
	return hit
}

// SetAction turns an action name into an input edge for the next frame.
func (w *World) SetAction(name string, down bool) error {
	if !down {
		return nil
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
	case "bag.toggle":
		w.toggleBag()
	case "set.toggle":
		w.toggleSettings()
	case "theme.next":
		w.themes = (w.themes + 1) % len(ui.Themes())
		w.scene.Theme = ui.ThemeByIndex(w.themes)
		w.refresh()
	case "ench.go":
		w.enchant(w.offer)
	default:
		return fmt.Errorf("enchant: unknown action %q", name)
	}
	return nil
}

// Actions lists the accepted names.
func (w *World) Actions() []string { return w.actions }

// ---------------------------------------------------------------------------
// headless.World

// Name identifies the demo in the protocol.
func (w *World) Name() string { return "enchant" }

// Size is the logical canvas.
func (w *World) Size() (int, int) { return viewW, viewH }

// Step advances one frame and draws it.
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
		return steps, fmt.Errorf("enchant: render failed: %w", w.eng.Err())
	}
	w.frames++
	return steps, nil
}

// Frame is the last drawn canvas.
func (w *World) Frame() (*ebiten.Image, error) { return w.eng.Buffer(), nil }

// Sprites is empty: this demo's interface is the widget tree.
func (w *World) Sprites() []headless.Sprite { return nil }

// Snapshot is the state an agent reads after a click.
func (w *World) Snapshot() (any, error) {
	item := ""
	if w.slotItem != nil {
		item = w.slotItem.Name
	}
	lapis := 0
	if w.slotLapis != nil {
		lapis = w.slotLapis.Count
	}
	return map[string]any{
		"item":      item,
		"enchanted": w.enchanted,
		"lapis":     lapis,
		"level":     w.level,
		"offer":     enchants[w.offer].name,
		"bag":       bagItems[w.bagIdx],
		"bagOpen":   w.bagOpen,
		"setOpen":   w.setOpen,
		"theme":     w.scene.Theme.Name,
		"last":      w.last,
		"clicks":    w.clicks,
		"frame":     w.frames,
	}, nil
}

// Reset rebuilds the screen's state, windows included.
func (w *World) Reset() error {
	w.slotItem = &ui.Item{Name: "钻石剑", Colour: color.RGBA{R: 150, G: 214, B: 232, A: 255}}
	w.slotLapis = &ui.Item{Name: "青金石", Count: 8, Colour: color.RGBA{R: 62, G: 92, B: 200, A: 255}}
	w.level, w.enchanted, w.offer = 12, "", 0
	w.bagIdx, w.last, w.clicks = 0, "", 0
	w.bagOpen, w.setOpen = w.opts.StartBag, w.opts.StartSettings
	w.themes = 0
	w.scene.Theme = ui.ThemeByIndex(0)
	w.pend = ui.Input{}
	w.pointer = image.Point{}
	w.itemSlot.Hint = ""
	w.refresh()
	return nil
}

// Close releases the engine's modules.
func (w *World) Close() error { return w.eng.Close() }

// ---------------------------------------------------------------------------
// the UI layer as a protocol surface

// UINodes lists the widgets in draw order, with their tree position.
func (w *World) UINodes() []headless.UINode {
	focused := ""
	if n := w.scene.Focused(); n != nil {
		focused = n.Name
	}
	hovered := w.scene.Hovered()
	out := make([]headless.UINode, 0, 48)
	order := 0
	w.scene.WalkDepth(func(n *ui.Node, abs image.Rectangle, depth int) {
		parent := ""
		if n.Parent != nil {
			parent = n.Parent.Name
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
	return hit.Name, nil
}

// UIHover moves the pointer.
func (w *World) UIHover(x, y float64) error {
	w.pointer = image.Pt(int(x), int(y))
	w.scene.Hover(x, y)
	return nil
}

// UIDrag presses at the first point, moves through two frames and releases at the
// second. Three motion frames are what makes the gesture cross the drag
// threshold, which is the difference between "pick up" and "did not move".
func (w *World) UIDrag(x1, y1, x2, y2 float64) (string, error) {
	from := image.Pt(int(x1), int(y1))
	to := image.Pt(int(x2), int(y2))
	w.Apply(ui.Input{Mouse: from, Pressed: true, Down: true})
	for i := 1; i <= 3; i++ {
		p := image.Pt(
			from.X+(to.X-from.X)*i/4,
			from.Y+(to.Y-from.Y)*i/4)
		w.Apply(ui.Input{Mouse: p, Down: true})
	}
	w.pointer = to
	hit := w.Apply(ui.Input{Mouse: to, Released: true})
	if hit == nil {
		return "", nil
	}
	return hit.Name, nil
}

// UIScroll turns the wheel at a canvas point, one frame.
func (w *World) UIScroll(x, y, dy float64) error {
	w.pointer = image.Pt(int(x), int(y))
	w.Apply(ui.Input{Mouse: w.pointer, Wheel: dy})
	return nil
}

// ---------------------------------------------------------------------------
// engine module

// screenModule draws the backdrop and the widgets, and in a window translates the
// real devices into ui.Input.
type screenModule struct{ w *World }

func (m *screenModule) Name() string  { return "enchant.screen" }
func (m *screenModule) Priority() int { return 0 }

func (m *screenModule) Init(*engine.Ctx) error { return nil }

func (m *screenModule) Update(c *engine.Ctx) {
	if !m.w.opts.Devices {
		return
	}
	mx, my := c.Screen.ToLogical(ebiten.CursorPosition())
	m.w.Apply(ui.ReadInput(image.Pt(mx, my)))
}

func (m *screenModule) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	w := m.w
	// A dim stone room behind the table: two bands and a grid of blocks, all
	// drawn from constants so the frame is identical on every run.
	dst.Fill(color.RGBA{R: 26, G: 24, B: 30, A: 255})
	vector.DrawFilledRect(dst, 0, 0, viewW, 110, color.RGBA{R: 34, G: 32, B: 40, A: 255}, false)
	vector.DrawFilledRect(dst, 0, 0, viewW, 3, w.scene.Theme.Accent, false)
	for y := 0; y < 110; y += 14 {
		for x := 0; x < viewW; x += 22 {
			if (x/22+y/14)%2 == 0 {
				vector.DrawFilledRect(dst, float32(x), float32(y+6), 20, 12,
					color.RGBA{R: 40, G: 37, B: 46, A: 255}, false)
			}
		}
	}
	// The table itself, a low slab the windows sit above.
	vector.DrawFilledRect(dst, 300, 180, 150, 40, color.RGBA{R: 58, G: 44, B: 62, A: 255}, false)
	vector.DrawFilledRect(dst, 306, 174, 138, 8, color.RGBA{R: 82, G: 62, B: 92, A: 255}, false)
	w.scene.Draw(dst)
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
