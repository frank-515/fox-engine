package demohost

import (
	"fmt"
	"os"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/settings"
)

// LoadSettings reads the player's settings file and reports what it had to repair.
//
// It lives here rather than in pkg/settings because the adapter below is the only
// ebiten-aware part: the package itself stays platform-free so a headless host can
// inspect the values without a display.
func LoadSettings() settings.Settings {
	path, err := settings.DefaultPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "settings: no config directory (%v); using defaults\n", err)
		return settings.Default()
	}
	s, notes, err := settings.Load(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "settings: %v; using defaults\n", err)
		return settings.Default()
	}
	for _, n := range notes {
		fmt.Fprintf(os.Stderr, "settings: %s\n", n)
	}
	return s
}

// ApplySettings puts the window part of the settings on the current window.
//
// A deterministic capture ignores them on purpose: a baseline must be the same
// picture on every machine, and "the player runs fullscreen at 4K" is exactly the
// kind of thing that would make frame 200 differ between two runs.
func ApplySettings(s settings.Settings) {
	if os.Getenv("FOX_CAPTURE") != "" || os.Getenv("FOX_HIDDEN") == "1" || os.Getenv("FOX_DET") == "1" {
		return
	}
	s.Apply(window{})
}

// window adapts ebiten's package-level functions to settings.Window.
type window struct{}

func (window) SetFullscreen(on bool)           { ebiten.SetFullscreen(on) }
func (window) SetWindowSize(width, height int) { ebiten.SetWindowSize(width, height) }
func (window) SetVSyncEnabled(on bool)         { ebiten.SetVsyncEnabled(on) }
