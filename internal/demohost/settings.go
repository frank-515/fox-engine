package demohost

import (
	"fmt"
	"os"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/settings"
	foxtext "github.com/frank-515/fox-engine/pkg/text"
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
	current = s
	return s
}

// ApplySettings puts the window part of the settings on the current window.
//
// A deterministic capture ignores them on purpose: a baseline must be the same
// picture on every machine, and "the player runs fullscreen at 4K" is exactly the
// kind of thing that would make frame 200 differ between two runs.
func ApplySettings(s settings.Settings) {
	current = s
	if captureMode() {
		return
	}
	s.Apply(window{})
}

// current is the settings this process is running with: loaded once at startup,
// updated by the settings page and by F11. It exists so that a flip can save the
// whole file without the caller having to thread a struct through every layer.
var current = settings.Default()

// Live is the settings in force right now.
func Live() settings.Settings { return current }

// OpenSettings is the settings screen every demo opens from its pause menu: live
// values, applied through ApplyAudio, and written to the player's file.
func OpenSettings(w, h int, font *foxtext.Font, push func(Layer), onBindings func(map[string][]string)) *Page {
	p := NewPage(w, h, font, Live(), nil)
	p.Path = SettingsPath()
	p.Push = push
	p.OnBindings = onBindings
	// Rebuild: the 控制 button only exists when there is somewhere to open it, and
	// the constructor ran before Push was known — a button that does nothing is
	// worse than no button.
	p.build(w, h, font)
	return p
}

// SettingsPath is where this machine keeps the player's settings, or "" when there
// is no config directory (a locked-down container, a test).
func SettingsPath() string {
	if p, err := settings.DefaultPath(); err == nil {
		return p
	}
	return ""
}

// SaveSettings writes s to the default path and makes it current.
func SaveSettings(s settings.Settings) error {
	current = s
	if path, err := settings.DefaultPath(); err == nil {
		return settings.Save(path, s)
	}
	return nil
}

// ToggleFullscreen is what F11 does everywhere: flip between windowed and
// fullscreen, apply it now, and write it down so the next run starts there.
//
// A capture refuses. A baseline that changed because someone's finger found F11
// while a tool was running would look like a rendering regression, and the whole
// point of the capture path is that it is the same picture on every machine.
func ToggleFullscreen() {
	if captureMode() {
		return
	}
	s := current
	switch s.Mode {
	case settings.Windowed:
		s.Mode = settings.Fullscreen
	default:
		s.Mode = settings.Windowed
	}
	s.Apply(window{})
	current = s
	_ = SaveSettings(s)
}

// init makes F11 save. pkg/engine only knows how to flip a window; this is the
// layer that knows where the player's preference lives.
func init() { engine.FullscreenToggle = ToggleFullscreen }

// captureMode is the one predicate every "do the real thing" path asks.
func captureMode() bool {
	return os.Getenv("FOX_CAPTURE") != "" || os.Getenv("FOX_HIDDEN") == "1" || os.Getenv("FOX_DET") == "1"
}

// window adapts ebiten's package-level functions to settings.Window.
type window struct{}

func (window) SetFullscreen(on bool)           { ebiten.SetFullscreen(on) }
func (window) SetWindowSize(width, height int) { ebiten.SetWindowSize(width, height) }
func (window) SetVSyncEnabled(on bool)         { ebiten.SetVsyncEnabled(on) }
