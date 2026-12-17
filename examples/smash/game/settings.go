package game

// Splinter's own settings document (settings.json). The window half is handed
// to pkg/settings for validation and (in the window build) application; the
// game half covers controls, accessibility and language. Bindings use
// pkg/input's portable key/button names so the file is editable by hand.

import (
	"path/filepath"
	"strings"

	"github.com/frank-515/fox-engine/pkg/input"
	"github.com/frank-515/fox-engine/pkg/save"
	"github.com/frank-515/fox-engine/pkg/settings"
)

// gameSettings is everything a player can change. Zero value is not valid on
// its own: defaultSettings() then normalize() is the only way in.
type gameSettings struct {
	// Display (validated/applied through pkg/settings).
	Mode        settings.Mode `json:"mode"`
	Width       int           `json:"width"`
	Height      int           `json:"height"`
	VSync       bool          `json:"vsync"`
	FPSLimit    int           `json:"fps_limit"`    // 60, 120, or 0 for uncapped (240 TPS ceiling)
	RenderScale int           `json:"render_scale"` // 50, 75, 100 percent (gfx3d Sample)

	// Sound.
	MasterVol int  `json:"master_vol"` // 0..100
	MusicVol  int  `json:"music_vol"`  // 0..100
	SfxVol    int  `json:"sfx_vol"`    // 0..100
	Muted     bool `json:"muted"`

	// Controls.
	Sensitivity int                 `json:"sensitivity"` // 10..100, aim speed (keys, sticks)
	InvertY     bool                `json:"invert_y"`
	PadDeadzone int                 `json:"pad_deadzone"` // 5..50 percent
	Bindings    map[string][]string `json:"bindings,omitempty"`
	PadBindings map[string][]string `json:"pad_bindings,omitempty"`

	// Accessibility.
	Shake     int  `json:"shake"`      // 0..100 percent of camera shake
	Flash     int  `json:"flash"`      // 0..100 percent of flash / speed lines
	AimAssist int  `json:"aim_assist"` // 0 off, 1 small, 2 large
	AutoFire  bool `json:"auto_fire"`
	SlowMode  bool `json:"slow_mode"` // 0.8x run speed

	// Language and units.
	Lang  string `json:"lang"`  // one of supportedLangs
	Units string `json:"units"` // "m" or "ft"
}

// actionOrder is the fixed order of rebindable actions (also the settings row
// order on the Controls tab).
var actionOrder = []string{
	"move.left", "move.right", "move.up", "move.down",
	"fire", "confirm", "back", "retry", "continue", "pause",
}

func defaultBindings() map[string][]string {
	return map[string][]string{
		"move.left":  {"A", "ArrowLeft"},
		"move.right": {"D", "ArrowRight"},
		"move.up":    {"W", "ArrowUp"},
		"move.down":  {"S", "ArrowDown"},
		"fire":       {"Space"},
		"confirm":    {"Enter"},
		"back":       {"Escape"},
		"retry":      {"R"},
		"continue":   {"C"},
		"pause":      {"P"},
	}
}

func defaultPadBindings() map[string][]string {
	return map[string][]string{
		"move.left":  {"Left"},
		"move.right": {"Right"},
		"move.up":    {"Up"},
		"move.down":  {"Down"},
		"fire":       {"A", "RT"},
		"confirm":    {"A"},
		"back":       {"B"},
		"retry":      {"X"},
		"continue":   {"Y"},
		"pause":      {"Start"},
	}
}

var (
	fpsChoices     = []int{60, 120, 0}
	scaleChoices   = []int{50, 75, 100}
	resChoices     = [][2]int{{960, 540}, {1280, 720}, {1600, 900}, {1920, 1080}, {2560, 1440}}
	unitsChoices   = []string{"m", "ft"}
	assistChoices  = []int{0, 1, 2}
	langChoices    = supportedLangs()
	settingsFields = 1 // codec version
)

func defaultSettings() gameSettings {
	return gameSettings{
		Mode:        settings.Windowed,
		Width:       1280,
		Height:      720,
		VSync:       true,
		FPSLimit:    60,
		RenderScale: 100,
		MasterVol:   80,
		MusicVol:    50,
		SfxVol:      80,
		Sensitivity: 50,
		PadDeadzone: 20,
		Bindings:    defaultBindings(),
		PadBindings: defaultPadBindings(),
		Shake:       100,
		Flash:       100,
		AimAssist:   0,
		Lang:        "zh",
		Units:       "m",
	}
}

// settingsCodec versions settings.json. Version 0 is the identity step for a
// bare (hand-written) object with no envelope.
var settingsCodec = save.Codec{
	Version: settingsFields,
	Migrations: map[int]save.Migration{
		0: func(raw []byte) ([]byte, error) { return raw, nil },
	},
}

func (s *gameSettings) normalize() {
	// Window half: let pkg/settings repair impossible modes/sizes/vsync.
	if s.Mode != settings.Windowed && s.Mode != settings.Borderless && s.Mode != settings.Fullscreen {
		s.Mode = settings.Windowed
	}
	core := settings.Settings{
		Mode: s.Mode, Width: s.Width, Height: s.Height, VSync: s.VSync,
		MasterVolume: float64(s.MasterVol) / 100, MusicVolume: float64(s.MusicVol) / 100,
		SfxVolume: float64(s.SfxVol) / 100, Muted: s.Muted, Locale: s.Lang,
	}
	core, _ = core.Validate()
	s.Mode, s.Width, s.Height, s.VSync = core.Mode, core.Width, core.Height, core.VSync

	if !containsInt(fpsChoices, s.FPSLimit) {
		s.FPSLimit = 60
	}
	if !containsInt(scaleChoices, s.RenderScale) {
		s.RenderScale = 100
	}
	s.MasterVol = clampInt(s.MasterVol, 0, 100)
	s.MusicVol = clampInt(s.MusicVol, 0, 100)
	s.SfxVol = clampInt(s.SfxVol, 0, 100)
	s.Sensitivity = clampInt(s.Sensitivity, 10, 100)
	s.PadDeadzone = clampInt(s.PadDeadzone, 5, 50)
	s.Shake = clampInt(s.Shake, 0, 100)
	s.Flash = clampInt(s.Flash, 0, 100)
	if !containsInt(assistChoices, s.AimAssist) {
		s.AimAssist = 0
	}
	if l := normalizeLang(s.Lang); l != "" {
		s.Lang = l
	} else {
		s.Lang = "zh"
	}
	if s.Units != "m" && s.Units != "ft" {
		s.Units = "m"
	}
	// Bindings: each action must keep at least one valid keyboard key; unknown
	// or unparsable names are dropped. Unknown actions are dropped too.
	def := defaultBindings()
	clean := map[string][]string{}
	for _, a := range actionOrder {
		var out []string
		for _, name := range s.Bindings[a] {
			if k, ok := input.ParseKey(name); ok {
				n := input.KeyName(k)
				if n != "" && !containsStr(out, n) {
					out = append(out, n)
				}
			}
		}
		if len(out) == 0 {
			out = append(out, def[a]...)
		}
		clean[a] = out
	}
	s.Bindings = clean
	pdef := defaultPadBindings()
	pclean := map[string][]string{}
	for _, a := range actionOrder {
		var out []string
		for _, name := range s.PadBindings[a] {
			if b, ok := input.ParseButton(name); ok {
				n := input.ButtonName(b)
				if n != "" && !containsStr(out, n) && len(out) < 2 {
					out = append(out, n)
				}
			}
		}
		if len(out) == 0 {
			out = append(out, pdef[a]...)
		}
		pclean[a] = out
	}
	s.PadBindings = pclean
}

// table exposes the bindings in pkg/input's portable Table form.
func (s *gameSettings) table() input.Table {
	return input.Table{Keys: s.Bindings, Buttons: s.PadBindings}
}

// coreSettings maps the window/volume half into pkg/settings.Settings so the
// same validation and Apply path every demo uses is the one used here.
func (s *gameSettings) coreSettings() settings.Settings {
	c := settings.Default()
	c.Mode = s.Mode
	c.Width, c.Height = s.Width, s.Height
	c.VSync = s.VSync
	c.MasterVolume = float64(s.MasterVol) / 100
	c.MusicVolume = float64(s.MusicVol) / 100
	c.SfxVolume = float64(s.SfxVol) / 100
	c.Muted = s.Muted
	c.Locale = s.Lang
	return c
}

// settingsDirFile returns the settings.json path.
func settingsPath() string {
	dir, err := save.Dir("splinter")
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "settings.json")
}

// loadSettingsFile reads settings.json; a missing or damaged file falls back to
// defaults and, when an old progress.json carries the three legacy controls
// (music, sfx, shake), adopts them so upgrades keep the player's choices.
func loadSettingsFile(path string, legacy *progress) (gameSettings, bool) {
	s := defaultSettings()
	if path == "" {
		s.normalize()
		return s, false
	}
	recovered, err := loadWithRecovery(path, settingsCodec, &s)
	if err != nil {
		// Fresh install or unreadable file: start from defaults and import the
		// legacy progress settings once.
		if legacy != nil {
			if legacy.MusicVol > 0 {
				s.MusicVol = clampInt(legacy.MusicVol, 0, 100)
			}
			if legacy.SfxVol > 0 {
				s.SfxVol = clampInt(legacy.SfxVol, 0, 100)
			}
			if legacy.ShakeOff {
				s.Shake = 0
			}
		}
		s.normalize()
		return s, false
	}
	s.normalize()
	return s, recovered
}

// saveSettingsFile writes settings.json through the backup codec.
func saveSettingsFile(path string, s *gameSettings) error {
	if path == "" {
		return nil
	}
	s.normalize()
	return saveWithBackup(path, settingsCodec, *s)
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func containsStr(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// langNames returns the language row labels in native form.
func langNames() []string {
	return []string{"简体中文", "繁體中文", "English", "日本語", "한국어", "Français", "Deutsch", "Español", "Português (Brasil)", "Русский"}
}

// normalizeLang maps any common locale spelling onto one of the ten supported
// codes; unknown values become "en" when they look non-Chinese and stay "zh".
func normalizeLang(code string) string {
	c := strings.ToLower(strings.TrimSpace(code))
	c = strings.ReplaceAll(c, "_", "-")
	switch {
	case c == "zh" || c == "zh-cn" || c == "zh-hans" || c == "zh-sg" || strings.HasPrefix(c, "zh-hans"):
		return "zh"
	case c == "zh-tw" || c == "zh-hk" || c == "zh-mo" || c == "zh-hant" || strings.HasPrefix(c, "zh-hant"):
		return "zh-Hant"
	case c == "en" || strings.HasPrefix(c, "en-"):
		return "en"
	case c == "ja" || strings.HasPrefix(c, "ja-"):
		return "ja"
	case c == "ko" || strings.HasPrefix(c, "ko-"):
		return "ko"
	case c == "fr" || strings.HasPrefix(c, "fr-"):
		return "fr"
	case c == "de" || strings.HasPrefix(c, "de-"):
		return "de"
	case c == "es" || strings.HasPrefix(c, "es-"):
		return "es"
	case c == "pt" || strings.HasPrefix(c, "pt-"):
		return "pt"
	case c == "ru" || strings.HasPrefix(c, "ru-"):
		return "ru"
	}
	return ""
}
