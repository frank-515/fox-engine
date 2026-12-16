package game

import (
	"github.com/frank-515/fox-engine/internal/demohost"
)

// Priority is inherited from demohost.Pause: 1 for update (Escape stops the world
// in the same tick) and DrawPriority 950 for drawing (above the HUD at 700 and the
// wireframes at 900, below the F3 overlay at 1000). It used to set 800 and draw
// under the player's own collision box.
//
// menuModule used to be a hand-rolled pause screen — its own Scene, its own
// keyboard handling, its own os.Exit. Since R1 it is the shared pause screen in
// internal/demohost, wrapped so the capture contract can still ask "is a menu up".
//
// The old one is gone on purpose. Two pause implementations in one repository
// meant two places to add a row to, and the old one quit with os.Exit, which skips
// the engine's Close and leaves the audio device open.
type menuModule struct {
	*demohost.Pause
	g *game
}

func newMenuModule(g *game, autoOpen, autoSettings bool) *menuModule {
	m := &menuModule{g: g}
	// The shooter has no save file (a run is a run), so no 存读档 row; everything
	// else is the shared screen.
	m.Pause = demohost.NewPauseFor(g.engine(), viewW, viewH, nil, nil, g.applyBindings)
	// FOX_MENU=1: a capture wants the menu on screen at frame 0, with nobody there
	// to press Esc.
	if autoOpen || autoSettings {
		m.Open()
	}
	// FOX_SETTINGS=1 goes one layer deeper: the menu plus the settings page, which
	// is the picture an English baseline needs (FOX_LOCALE=en picks the language).
	if autoSettings && m.Pause != nil {
		m.Pause.OpenSettings()
	}
	return m
}

func (m *menuModule) Name() string { return "game.menu" }

// menuLine is one line for the capture contract: which menu, if any, is up.
func (m *menuModule) menuLine() string {
	if m.Pause == nil || !m.Pause.Paused() {
		return "closed"
	}
	return "open"
}
