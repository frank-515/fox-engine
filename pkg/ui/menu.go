package ui

import "image"

// Menu is the screen every game needs: a centred stack of rows with a keyboard
// highlight, over a dimmed scene.
//
// It used to be built on ebitenui and therefore had its own private input path —
// a test could not press "Continue". v0.14 rebuilds it out of the same Nodes a
// settings page uses, so a menu is scriptable for free: `click` on a row works,
// `ui` lists it, `focus` names it.
type Menu struct {
	scene *Scene
	panel *Node
	rows  []*Node
	st    menuState
	open  bool
}

// MenuRow is one line of a menu.
type MenuRow struct {
	// Label is what the player reads.
	Label string
	// Name is the stable suffix of this row's widget name ("menu."+Name). A menu
	// that can be switched to another language must not be named after its text:
	// focused names, headless assertions and the player's muscle memory all point
	// at "menu.continue", and a translated label would rename it. Empty falls back
	// to Label, which is what a one-language demo wants.
	Name string
	// OnPress runs when the row is clicked or confirmed. Nil is allowed: a row
	// with no action is a heading or a disabled-looking entry.
	OnPress func()
}

// menuState is the half of a menu that does not touch nodes, so it can be tested
// on its own: which row is highlighted and how many there are.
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

// selectAt clamps an absolute index, so a caller restoring saved state cannot put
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

// NewMenu builds a menu and adds it to the scene as a modal panel. The panel is
// added last, which is what makes its scrim cover the screen behind it.
func NewMenu(sc *Scene, title string, rows []MenuRow) *Menu {
	m := &Menu{scene: sc, st: menuState{n: len(rows)}}
	th := sc.Theme

	// Rows are sized from the font, not from a number picked when the font was
	// half this size. A 12px CJK face has no spare pixel: a 16px row left the
	// glyphs touching both borders, and the focus ring (two pixels outside the
	// row) then read as a second ruling line through the label — the pause menu
	// looked like doubled text. Eight pixels of breathing room is one ring plus
	// two rows of margin on each side.
	rowH := int(sc.Line) + 8
	// Width follows the longest label so a longer row (or a translation) widens
	// the panel instead of clipping. 28 is the ring and the hint arrow's room.
	w := 156
	for _, r := range rows {
		if need := sc.measure(r.Label) + th.Pad*2 + 28; need > w {
			w = need
		}
	}
	h := th.Pad*2 + len(rows)*(rowH+th.Spacing) - th.Spacing
	if title != "" {
		h += int(sc.Line) + th.Spacing
	}
	x := (sc.w - w) / 2
	y := (sc.h - h) / 2

	m.panel = &Node{Kind: Panel, Name: "menu.panel", Text: title, Rect: image.Rect(x, y, x+w, y+h)}
	cy := th.Pad
	if title != "" {
		cy += int(sc.Line) + th.Spacing
	}
	for i, r := range rows {
		idx, row := i, r
		name := row.Name
		if name == "" {
			name = row.Label
		}
		btn := NewButton("menu."+name, row.Label, image.Rect(th.Pad, cy, w-th.Pad, cy+rowH), func(*Node) {
			m.st.selectAt(idx)
			m.refresh()
			if row.OnPress != nil {
				row.OnPress()
			}
		})
		m.rows = append(m.rows, btn)
		m.panel.Add(btn)
		cy += rowH + th.Spacing
	}

	sc.Add(m.panel)
	m.Hide()
	return m
}

// refresh repaints the highlight by moving the keyboard focus, which is what the
// draw pass reads: one source of truth for "which row is lit".
func (m *Menu) refresh() {
	if len(m.rows) == 0 {
		return
	}
	m.scene.focus = m.rows[m.st.sel]
}

// Show makes the menu visible, modal and focused on the first row, so reopening a
// pause screen always starts at "resume".
func (m *Menu) Show() {
	m.open = true
	m.panel.Hidden = false
	m.scene.SetModal(m.panel)
	m.st.selectAt(0)
	m.refresh()
}

// Hide removes the menu from input and drawing and clears the modal. The nodes
// stay alive, so showing it again costs nothing.
func (m *Menu) Hide() {
	m.open = false
	m.panel.Hidden = true
	if m.scene.Modal() == m.panel {
		m.scene.SetModal(nil)
	}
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

// Move shifts the highlight by d rows, wrapping. Games call it once per key press,
// not per frame, or the highlight flies down the list.
func (m *Menu) Move(d int) {
	m.st.move(d)
	m.refresh()
}

// Confirm fires the highlighted row. Safe on an empty menu.
func (m *Menu) Confirm() {
	if m.st.n == 0 {
		return
	}
	m.refresh()
	m.scene.Activate()
}

// Selected is the highlighted row index, useful for a game that wants to show
// help text for the current entry.
func (m *Menu) Selected() int { return m.st.sel }

// Len is the number of rows.
func (m *Menu) Len() int { return m.st.n }

// Panel is the menu's surface, for a game that wants to change its title or hide
// a row after construction.
func (m *Menu) Panel() *Node { return m.panel }

// Rows exposes the row nodes, so a caller can relabel or disable one later (a
// "continue" row with no save, say).
func (m *Menu) Rows() []*Node { return m.rows }
