package ui

// Text editing for a Field: a caret, a selection, and the keys that move them.
//
// Before this file a Field was "append at the end, Backspace deletes the last
// rune" (D-219). That is enough for a chat box and wrong for everything else: a
// name you cannot fix in the middle is a name you retype, and a player on a
// Chinese input method retypes it in a language where every retype costs three
// candidate windows. The model here is the one every text box has — a caret index
// in runes and an anchor for the selection — kept on the Node so a save, a test or
// an inspect dump can read it like any other state.
//
// Runes, not bytes: the caret sits between characters the player can see, so an
// emoji or a 汉字 is one step, and slicing by byte would land inside one.

// editSel reports the selection as a half-open rune range, and whether anything
// is selected at all. Anchor == Caret is "no selection", not "an empty one",
// which keeps Copy from claiming to have done something.
func (n *Node) editSel() (lo, hi int, ok bool) {
	r := []rune(n.Text)
	caret := clampInt(n.Caret, 0, len(r))
	if n.Anchor < 0 {
		return caret, caret, false
	}
	anchor := clampInt(n.Anchor, 0, len(r))
	if anchor == caret {
		return caret, caret, false
	}
	if anchor < caret {
		return anchor, caret, true
	}
	return caret, anchor, true
}

// seedCaret puts the caret at the end the first time a field is focused, so typing
// into a field that was created with text appends instead of prepending. It runs
// once: after that the caret is wherever the player left it, which is what Home
// followed by a click elsewhere and back must preserve.
func (n *Node) seedCaret() {
	n.caretSeeded = true
	n.Caret = len([]rune(n.Text))
	n.Anchor = -1
}

// clampCaret keeps the caret and anchor inside the current text after the text
// changed from outside the editor: a script, a load, a test.
func (n *Node) clampCaret() {
	l := len([]rune(n.Text))
	n.Caret = clampInt(n.Caret, 0, l)
	// A negative anchor means "no selection" and stays negative: clamping it to 0
	// would turn a caret at the end into a selection of the whole field, which is
	// exactly the bug the first version of this file had — typing over text it was
	// supposed to append to.
	if n.Anchor >= 0 {
		n.Anchor = clampInt(n.Anchor, 0, l)
	}
}

// moveCaret walks the caret by d runes. With shift the anchor stays behind and the
// walk selects; without it the selection collapses first, so one arrow after a
// select-all means "the end", not "one character back from the end".
func (n *Node) moveCaret(d int, shift bool) {
	lo, hi, has := n.editSel()
	switch {
	case has && !shift && d > 0:
		n.Caret = hi
	case has && !shift && d < 0:
		n.Caret = lo
	default:
		n.Caret += d
	}
	if !shift {
		n.Anchor = -1
	} else if !has {
		n.Anchor = lo
	}
	n.clampCaret()
}

// caretTo moves the caret to a position: Home, End, and what a click inside the
// text would do.
func (n *Node) caretTo(pos int, shift bool) {
	lo, _, has := n.editSel()
	if shift && !has {
		n.Anchor = lo
	}
	if !shift {
		n.Anchor = -1
	}
	n.Caret = pos
	n.clampCaret()
}

// selectAll selects the whole field and leaves the caret at the end, which is
// where the next character should land when the player types over the selection.
func (n *Node) selectAll() {
	n.Anchor = 0
	n.Caret = len([]rune(n.Text))
}

// selection is the selected text, empty when nothing is selected.
func (n *Node) selection() string {
	lo, hi, ok := n.editSel()
	if !ok {
		return ""
	}
	return string([]rune(n.Text)[lo:hi])
}

// cutSelection removes the selected runes with the same plumbing Backspace uses,
// so there is exactly one place a field gets shorter.
func (n *Node) cutSelection() bool {
	lo, hi, ok := n.editSel()
	if !ok {
		return false
	}
	r := []rune(n.Text)
	n.Text = string(r[:lo]) + string(r[hi:])
	n.Caret = lo
	n.Anchor = -1
	return true
}

// insert puts runes at the caret, replacing the selection and honouring MaxLen.
// It reports whether the text changed, which is what decides whether Changed
// fires: a Copy must not look like an edit to a save system.
func (n *Node) insert(rs []rune) bool {
	if len(rs) == 0 {
		return false
	}
	n.clampCaret()
	n.cutSelection()
	r := []rune(n.Text)
	var keep []rune
	for _, c := range rs {
		if c < ' ' {
			continue // control keys are not text
		}
		if n.MaxLen > 0 && len(r)+len(keep) >= n.MaxLen {
			break
		}
		keep = append(keep, c)
	}
	if len(keep) == 0 {
		return false
	}
	out := make([]rune, 0, len(r)+len(keep))
	out = append(out, r[:n.Caret]...)
	out = append(out, keep...)
	out = append(out, r[n.Caret:]...)
	n.Text = string(out)
	n.Caret += len(keep)
	n.Anchor = -1
	return true
}

// backspace deletes the selection, or the rune before the caret.
func (n *Node) backspace() bool {
	if n.cutSelection() {
		return true
	}
	n.clampCaret()
	if n.Caret == 0 {
		return false
	}
	r := []rune(n.Text)
	n.Text = string(r[:n.Caret-1]) + string(r[n.Caret:])
	n.Caret--
	return true
}

// deleteForward deletes the selection, or the rune after the caret. It is the key
// the field did not have: Delete used to be an alias for Backspace.
func (n *Node) deleteForward() bool {
	if n.cutSelection() {
		return true
	}
	n.clampCaret()
	r := []rune(n.Text)
	if n.Caret >= len(r) {
		return false
	}
	n.Text = string(r[:n.Caret]) + string(r[n.Caret+1:])
	return true
}

// editFocused applies this frame's typing and editing keys to the focused field.
// It is the only place text changes, so the rule "typing goes where the focus is"
// holds for the window, the headless host and a test alike.
func (s *Scene) editFocused(in Input) {
	n := s.Focused()
	if n == nil || n.Kind != Field || n.Disabled {
		return
	}
	before := n.Text
	if !n.caretSeeded {
		n.seedCaret()
	}
	n.clampCaret()

	if in.SelectAll {
		n.selectAll()
	}
	if in.Home {
		n.caretTo(0, in.Shift)
	}
	if in.End {
		n.caretTo(len([]rune(n.Text)), in.Shift)
	}
	if in.KeyLeft {
		n.moveCaret(-1, in.Shift)
	}
	if in.KeyRight {
		n.moveCaret(1, in.Shift)
	}
	if in.Copy {
		if sel := n.selection(); sel != "" {
			s.setClip(sel)
		}
	}
	if in.Cut {
		if sel := n.selection(); sel != "" {
			s.setClip(sel)
			n.cutSelection()
		}
	}
	if in.Paste {
		n.insert([]rune(s.clip()))
	}
	if in.Backspace {
		n.backspace()
	}
	if in.Delete {
		n.deleteForward()
	}
	if len(in.Typed) > 0 {
		n.insert(in.Typed)
	}
	if n.Text != before && n.Changed != nil {
		n.Changed(n)
	}
}

// clip reads the clipboard, preferring the host's real one when it supplied one.
func (s *Scene) clip() string {
	if s.GetClip != nil {
		return s.GetClip()
	}
	return s.Clip
}

func (s *Scene) setClip(v string) {
	s.Clip = v
	if s.SetClip != nil {
		s.SetClip(v)
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
