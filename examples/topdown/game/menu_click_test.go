package game

import (
	"testing"

	"github.com/frank-515/fox-engine/pkg/headless"
)

// TestMenuIsClickableByANameWalkingTool is the operator's whole path: open the
// menu, ask for the widget tree, find 设置 by name, click the centre of its rect,
// and land on the settings page. No pixel is guessed anywhere in this test — which
// is the point. Before `uiNodes` the only way to press a row was to hard-code a
// coordinate and hope the layout never moved.
func TestMenuIsClickableByANameWalkingTool(t *testing.T) {
	w := newTestWorld(t)
	defer w.Close()
	if _, err := w.Advance(0); err != nil { // the first frame builds the modules
		t.Fatalf("step: %v", err)
	}
	w.menu.Open()

	nodes := w.UINodes()
	var target [4]float64
	found := false
	for _, n := range nodes {
		if n.Name == "menu.settings" {
			target, found = n.Rect, true
		}
	}
	if !found {
		t.Fatalf("no menu.settings row in %d nodes", len(nodes))
	}
	// headless.UINode.Rect is x, y, width, height — not two corners.
	cx := target[0] + target[2]/2
	cy := target[1] + target[3]/2
	hit, err := w.UIClick(cx, cy)
	if err != nil {
		t.Fatalf("click: %v", err)
	}
	if hit != "menu.settings" {
		t.Fatalf("a click at the centre of 设置 hit %q", hit)
	}

	// The settings page is now on top: the tree has to have changed with it, and
	// the game has to still be paused behind it. The page opens on its display tab,
	// so the witness is the window and the first row rather than a slider — the
	// faders live one tab to the right.
	up := false
	for _, n := range w.UINodes() {
		if n.Name == "settings.tab" {
			up = true
		}
	}
	hasMode := false
	for _, n := range w.UINodes() {
		if n.Name == "settings.mode" {
			hasMode = true
		}
	}
	if !up || !hasMode {
		t.Fatalf("clicking 设置 did not put the settings page up: %v", names(w.UINodes()))
	}
	if !w.menu.Paused() {
		t.Fatal("opening settings dropped the pause")
	}
}

// names is the widget list as names, for a failure message that fits on a line.
func names(nodes []headless.UINode) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Name
	}
	return out
}
