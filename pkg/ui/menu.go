package ui

import (
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	etext "github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Item is one row of a menu.
type Item struct {
	// Label is what the player reads.
	Label string
	// OnPress runs when the row is clicked or confirmed. Nil is allowed: a row
	// with no action is a heading or a disabled-looking entry.
	OnPress func()
}

// menuState is the half of a menu that does not touch widgets, so it can be
// tested without a graphics context. The widget half reads sel to decide which
// row is drawn in the accent colour.
type menuState struct {
	n   int
	sel int
}

// move advances the highlight and wraps at both ends. Wrapping matters: with
// two or three rows, a wrap always reaches every row in one press.
func (s *menuState) move(d int) {
	if s.n == 0 {
		return
	}
	s.sel = (s.sel + d) % s.n
	if s.sel < 0 {
		s.sel += s.n
	}
}

// select clamps an absolute index, so a caller restoring saved state cannot put
// the highlight outside the list.
func (s *menuState) selectAt(i int) {
	if i < 0 {
		i = 0
	}
	if i >= s.n {
		i = s.n - 1
	}
	if i < 0 {
		i = 0
	}
	s.sel = i
}

// Menu is a centred panel of stacked buttons with a keyboard highlight.
//
// It is not a modal window: nothing is blocked, because blocking is the game's
// job. A game that wants a pause menu hides it when the menu opens and stops
// stepping its world; a game that wants an in-game dialogue panel keeps
// stepping. Both use the same widget tree.
type Menu struct {
	ui   *UI
	st   menuState
	face etext.Face
	wrap *widget.Container
	btns []*widget.Button
	open bool
}

// NewMenu builds a menu with a title row and one button per item, and adds it to
// the UI. Item labels are captured; changing them later needs a new menu.
func (u *UI) NewMenu(title string, items []Item) *Menu {
	m := &Menu{
		ui:   u,
		face: u.face,
		st:   menuState{n: len(items)},
	}

	// The wrapper fills the screen so the panel can be centred by an anchor
	// layout, while the panel itself stays as small as its content.
	m.wrap = widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(u.w, u.h),
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionCenter,
				VerticalPosition:   widget.AnchorLayoutPositionCenter,
			}),
		),
	)

	panel := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(6),
			widget.RowLayoutOpts.Padding(widget.NewInsetsSimple(14)),
		)),
		widget.ContainerOpts.BackgroundImage(image.NewBorderedNineSliceColor(
			u.pal.Panel, u.pal.PanelBorder, 1,
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionCenter,
				VerticalPosition:   widget.AnchorLayoutPositionCenter,
			}),
			widget.WidgetOpts.MinSize(150, 0),
		),
	)

	if title != "" {
		panel.AddChild(widget.NewLabel(
			widget.LabelOpts.Text(title, &m.face, &widget.LabelColor{
				Idle: u.pal.Accent,
			}),
			widget.LabelOpts.TextOpts(widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter)),
		))
	}

	for i, it := range items {
		idx, item := i, it
		btn := widget.NewButton(
			widget.ButtonOpts.Image(u.buttonImage()),
			widget.ButtonOpts.Text(item.Label, &m.face, &widget.ButtonTextColor{
				Idle:     u.pal.Text,
				Hover:    u.pal.Accent,
				Pressed:  u.pal.Accent,
				Disabled: u.pal.TextDim,
			}),
			widget.ButtonOpts.TextProcessBBCode(false),
			widget.ButtonOpts.TextPadding(&widget.Insets{Left: 10, Right: 10, Top: 3, Bottom: 3}),
			widget.ButtonOpts.WidgetOpts(
				widget.WidgetOpts.LayoutData(widget.RowLayoutData{
					Stretch: true,
				}),
			),
			widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) {
				m.st.selectAt(idx)
				m.refresh()
				if item.OnPress != nil {
					item.OnPress()
				}
			}),
			widget.ButtonOpts.CursorEnteredHandler(func(*widget.ButtonHoverEventArgs) {
				// The mouse takes over the highlight, so the two input methods
				// never disagree about which row Enter would fire.
				m.st.selectAt(idx)
				m.refresh()
			}),
		)
		m.btns = append(m.btns, btn)
		panel.AddChild(btn)
	}

	m.wrap.AddChild(panel)
	u.root.AddChild(m.wrap)
	m.refresh()
	m.Hide()
	return m
}

// buttonImage is one bordered fill per state; a pixel game does not need
// gradients, and three plain colours are enough to read hover and press.
func (u *UI) buttonImage() *widget.ButtonImage {
	return &widget.ButtonImage{
		Idle:    image.NewBorderedNineSliceColor(u.pal.Panel, u.pal.PanelBorder, 1),
		Hover:   image.NewBorderedNineSliceColor(u.pal.PanelBorder, u.pal.Accent, 1),
		Pressed: image.NewBorderedNineSliceColor(u.pal.Accent, u.pal.Accent, 1),
	}
}

// refresh repaints the highlight: the selected row is accent, the rest default.
func (m *Menu) refresh() {
	for i, b := range m.btns {
		// Text is built on the button's first Validate, which happens on the first
		// Update. Before that there is nothing to recolour, and the idle colour the
		// button was created with is already correct.
		t := b.Text()
		if t == nil {
			continue
		}
		if i == m.st.sel {
			t.SetColor(m.ui.pal.Accent)
		} else {
			t.SetColor(m.ui.pal.Text)
		}
	}
}

// Show makes the menu visible and moves the highlight to the first row, so
// reopening a pause screen always starts at "resume".
func (m *Menu) Show() {
	m.open = true
	m.st.selectAt(0)
	m.refresh()
	m.wrap.GetWidget().SetVisibility(widget.Visibility_Show)
}

// Hide removes the menu from input and drawing. The widgets stay alive, so
// showing it again costs nothing.
func (m *Menu) Hide() {
	m.open = false
	m.wrap.GetWidget().SetVisibility(widget.Visibility_Hide)
}

// Toggle flips the menu and reports the new state.
func (m *Menu) Toggle() bool {
	if m.open {
		m.Hide()
	} else {
		m.Show()
	}
	return m.open
}

// Visible reports whether the menu is currently shown.
func (m *Menu) Visible() bool { return m.open }

// Move shifts the highlight by d rows, wrapping. Games call it once per key
// press, not per frame, or the highlight flies down the list.
func (m *Menu) Move(d int) {
	m.st.move(d)
	m.refresh()
}

// Confirm fires the highlighted row. Safe on an empty menu.
func (m *Menu) Confirm() {
	if m.st.n == 0 {
		return
	}
	m.btns[m.st.sel].Click()
}

// Selected is the highlighted row index, useful for a game that wants to show
// help text for the current entry.
func (m *Menu) Selected() int { return m.st.sel }

// Len is the number of rows.
func (m *Menu) Len() int { return m.st.n }

// Buttons exposes the widget rows, for callers that want to disable or relabel
// one after construction (a "continue" row with no save, say).
func (m *Menu) Buttons() []*widget.Button { return m.btns }
