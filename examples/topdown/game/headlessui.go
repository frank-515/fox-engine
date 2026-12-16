package game

import (
	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// The shooter used to have no UI layer at all: F3 opened a private menu built out
// of strings, so a tool could neither see it nor press it. Since R1 the pause
// screen is a real widget tree, and these three methods are what turns it into
// headless.Interactive — the `ui`, `click` and `hover` commands in docs/MCP.md.
//
// They report an empty list and "no UI layer" is NOT an error condition here the
// way it is for the UI demos: a shooter with its menu closed really has nothing to
// click, and the protocol already says "empty means nothing on screen".

// UINodes dumps the pause menu's widgets, or nothing while the game is running.
func (w *World) UINodes() []headless.UINode {
	if sc := w.uiScene(); sc != nil {
		return demohost.Nodes(sc)
	}
	return nil
}

// uiScene is the pause screen while it is up, nil while the game runs.
func (w *World) uiScene() *ui.Scene {
	if w.menu == nil || w.menu.Pause == nil || !w.menu.Paused() {
		return nil
	}
	return w.menu.UIScene()
}

// UIClick presses at one canvas point on the pause menu.
func (w *World) UIClick(x, y float64) (string, error) {
	if sc := w.uiScene(); sc == nil {
		return "", nil
	}
	return w.menu.Click(x, y)
}

// UIHover moves the pointer over the pause menu without pressing.
func (w *World) UIHover(x, y float64) error {
	if w.uiScene() == nil {
		return nil
	}
	return w.menu.Hover(x, y)
}
