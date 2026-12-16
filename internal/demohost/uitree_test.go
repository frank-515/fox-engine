package demohost

import "testing"

// TestUITreeShowsThePauseMenuWithRects: the snapshot used to say "ui: open" and
// nothing else, so a tool asked to press 设置 had to guess a pixel. The tree is the
// same nodes the frame is drawn from, with absolute rects.
func TestUITreeShowsThePauseMenuWithRects(t *testing.T) {
	p := newTestPause(t, PauseOptions{Quit: func() {}})
	p.Open()

	nodes := UITree(p.Scene())
	if len(nodes) == 0 {
		t.Fatal("an open menu dumps as an empty tree")
	}
	byName := map[string]UINode{}
	for _, n := range nodes {
		byName[n.Name] = n
	}
	panel, ok := byName["menu.panel"]
	if !ok {
		t.Fatalf("no menu.panel in %v", names(nodes))
	}
	if panel.Text != "暂停" {
		t.Fatalf("panel title: got %q", panel.Text)
	}
	// Absolute and inside the 480×270 canvas: the panel is parented to nothing, so
	// its rect is the canvas rect it is drawn at. x, y, w, h.
	if r := panel.Rect; r[0] < 0 || r[1] < 0 || r[0]+r[2] > 480 || r[1]+r[3] > 270 {
		t.Fatalf("panel rect %v is off the canvas", r)
	}
	row, ok := byName["menu.continue"]
	if !ok {
		t.Fatalf("no rows in %v", names(nodes))
	}
	if !row.Focus {
		t.Fatal("a freshly opened menu does not focus its first row")
	}
	if !row.Focusable || row.Kind != "button" {
		t.Fatalf("row is %s focusable=%v, want a focusable button", row.Kind, row.Focusable)
	}
	// The child rect must sit inside its panel: a rect outside means the walker
	// forgot the parent offset, and a click aimed at it would land on the game.
	if row.Rect[0] < panel.Rect[0] || row.Rect[0]+row.Rect[2] > panel.Rect[0]+panel.Rect[2] ||
		row.Rect[1] < panel.Rect[1] || row.Rect[1]+row.Rect[3] > panel.Rect[1]+panel.Rect[3] {
		t.Fatalf("row rect %v is outside panel %v", row.Rect, panel.Rect)
	}
	// The confirmation is built but hidden, and a hidden subtree is not in the
	// tree: this dump answers "what can be clicked now", and nothing in the
	// confirmation can be. Once it is shown it has to appear, or a tool could never
	// press its 取消.
	if _, ok := byName["pause.confirm"]; ok {
		t.Fatal("the hidden confirmation is in the tree")
	}
	p.askQuit()
	shown := map[string]UINode{}
	for _, n := range UITree(p.Scene()) {
		shown[n.Name] = n
	}
	if _, ok := shown["pause.confirm"]; !ok {
		t.Fatalf("a shown confirmation is missing from %v", names(UITree(p.Scene())))
	}
	if c := shown["pause.confirm.yes"]; c.Rect[0] == 0 && c.Rect[2] == 0 {
		t.Fatal("the confirm button has no rect")
	}
}

// TestUITreeOfNilScene is the demo-without-UI case: an empty slice, not a panic.
func TestUITreeOfNilScene(t *testing.T) {
	if got := UITree(nil); len(got) != 0 {
		t.Fatalf("nil scene dumped %d nodes", len(got))
	}
}

func names(nodes []UINode) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Name
	}
	return out
}
