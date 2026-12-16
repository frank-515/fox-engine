// Package settings is the player's side of the engine: window mode, resolution,
// vsync, volume, theme and language — read from disk before the first frame, kept
// valid when the file is old or hand-edited, and written back atomically.
//
// Why this exists before a settings screen does: every commercial game has one,
// and the hard part is not the screen, it is the data. A settings file outlives
// the build that wrote it: it is edited by hand, copied between machines, and
// carried across versions. So this package owns the three questions a screen
// cannot answer — what is the default, what does an old file mean, and what do we
// do with a value that cannot be true (a 200-pixel-wide fullscreen window, a
// volume of 4, a theme that no longer exists).
//
// It deliberately depends on nothing from ebiten: Apply takes a Window, so the
// whole thing is testable without a display, and a headless host can inspect the
// values it would have applied.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Version is the layout this build writes. A file with a higher number is refused
// rather than guessed at: a newer build may have added a field whose absence here
// would silently mean "zero".
//
// v2 added the two binding tables. A v1 file has neither, and "missing" has to mean
// "use the game's defaults" rather than "the player unbound everything" — which is
// why both fields are maps whose nil value is meaningful.
const Version = 2

// Mode is how the window is shown.
type Mode string

// The three modes a desktop game ships with. Borderless is separate from
// fullscreen on purpose: macOS fullscreen takes over a Space and animates, which
// is the wrong feel for a quick playtest, while borderless is instant and still
// covers the screen.
const (
	Windowed   Mode = "windowed"
	Borderless Mode = "borderless"
	Fullscreen Mode = "fullscreen"
)

// Modes lists the modes in the order a settings row offers them.
func Modes() []Mode { return []Mode{Windowed, Borderless, Fullscreen} }

// Bounds for the window. The floor is the smallest size the demos still lay out
// at; the ceiling is 4K, because anything larger is a multi-monitor wall and the
// logical canvas is scaled anyway.
const (
	MinWidth  = 640
	MinHeight = 360
	MaxWidth  = 7680
	MaxHeight = 4320
)

// Settings is one player's configuration. Every field has a defensible default, so
// a zero value plus Default() is never a crash.
type Settings struct {
	Version      int     `json:"version"`
	Mode         Mode    `json:"mode"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	VSync        bool    `json:"vsync"`
	MasterVolume float64 `json:"masterVolume"`
	// The three bus faders, beside the master. They are separate because a
	// player's "music is too loud" is a different complaint from "the game is too
	// loud", and a game with one slider can only answer the second one.
	MusicVolume float64 `json:"musicVolume"`
	SfxVolume   float64 `json:"sfxVolume"`
	VoiceVolume float64 `json:"voiceVolume"`
	Muted       bool    `json:"muted"`
	Theme       string  `json:"theme"`
	Locale      string  `json:"locale"`

	// Bindings maps an action name to the keyboard keys that produce it, written
	// as portable names ("A", "Space", "ArrowLeft") rather than key codes: a code
	// is a build artifact, a name is a thing a person can read and edit.
	//
	// Nil means "the game's defaults". That distinction is the whole reason this is
	// a map and not a slice: a v1 file has no keys at all, and reading that as
	// "every action unbound" would ship a game nobody can play.
	Bindings map[string][]string `json:"bindings,omitempty"`
	// PadBindings is the same for gamepad buttons ("A", "B", "LB", "Start").
	PadBindings map[string][]string `json:"padBindings,omitempty"`
}

// Default is what a first run gets. 960×540 doubles the 480×270 pixel canvas at an
// integer scale, which is the only scale that keeps pixel art from shimmering.
func Default() Settings {
	return Settings{
		Version:      Version,
		Mode:         Windowed,
		Width:        960,
		Height:       540,
		VSync:        true,
		MasterVolume: 0.8,
		// The same two levels pkg/audio starts from (music under SFX), and a voice
		// bus at unity: speech is the one thing nobody ever wants quieter than the
		// explosions it is answering.
		MusicVolume: 0.5,
		SfxVolume:   0.8,
		VoiceVolume: 1,
		Theme:       "fox",
		Locale:      "zh",
	}
}

// Window is the part of the platform this package needs. ebiten's package-level
// functions satisfy it through small adapters in whoever owns the window.
type Window interface {
	SetFullscreen(bool)
	SetWindowSize(width, height int)
	SetVSyncEnabled(bool)
}

// Apply puts the settings on a window. Volume, theme and locale are not here:
// they belong to the game, which reads them from the same struct.
func (s Settings) Apply(w Window) {
	switch s.Mode {
	case Fullscreen, Borderless:
		// Borderless is fullscreen with the decorations off; ebiten only exposes
		// the one flag, so both modes answer the same call and the difference is
		// documented rather than faked.
		w.SetFullscreen(true)
	default:
		w.SetFullscreen(false)
	}
	w.SetWindowSize(s.Width, s.Height)
	w.SetVSyncEnabled(s.VSync)
}

// Validate repairs every field that cannot be true and reports what it changed, in
// a sentence a log line or a "settings were reset" toast can show. It never
// returns an error: a file that cannot be believed is still a file to start from.
func (s Settings) Validate() (Settings, []string) {
	var notes []string
	s.Version = Version

	if !validMode(s.Mode) {
		notes = append(notes, fmt.Sprintf("mode %q is not a mode; using %q", s.Mode, Windowed))
		s.Mode = Windowed
	}
	if w := clampEven(s.Width, MinWidth, MaxWidth); w != s.Width {
		notes = append(notes, fmt.Sprintf("width %d is out of range; using %d", s.Width, w))
		s.Width = w
	}
	if h := clampEven(s.Height, MinHeight, MaxHeight); h != s.Height {
		notes = append(notes, fmt.Sprintf("height %d is out of range; using %d", s.Height, h))
		s.Height = h
	}
	if math.IsNaN(s.MasterVolume) || s.MasterVolume < 0 || s.MasterVolume > 1 {
		notes = append(notes, fmt.Sprintf("master volume %v is not 0..1; using 1", s.MasterVolume))
		s.MasterVolume = 1
	}
	for _, f := range []struct {
		name string
		v    *float64
	}{
		{"music", &s.MusicVolume},
		{"sfx", &s.SfxVolume},
		{"voice", &s.VoiceVolume},
	} {
		if math.IsNaN(*f.v) || *f.v < 0 || *f.v > 1 {
			notes = append(notes, fmt.Sprintf("%s volume %v is not 0..1; using 1", f.name, *f.v))
			*f.v = 1
		}
	}
	if s.Theme == "" {
		notes = append(notes, fmt.Sprintf("empty theme; using %q", Default().Theme))
		// An unknown theme is the game's problem, not this file's: the UI falls back
		// to its default and leaves the string alone, so a newer theme name survives
		// a round trip through an older build.
		s.Theme = Default().Theme
	}
	if s.Locale == "" {
		notes = append(notes, fmt.Sprintf("empty locale; using %q", Default().Locale))
		s.Locale = Default().Locale
	}
	if clean, dropped := cleanBindings(s.Bindings); dropped > 0 {
		notes = append(notes, fmt.Sprintf("dropped %d unusable key binding(s)", dropped))
		s.Bindings = clean
	}
	if clean, dropped := cleanBindings(s.PadBindings); dropped > 0 {
		notes = append(notes, fmt.Sprintf("dropped %d unusable pad binding(s)", dropped))
		s.PadBindings = clean
	}
	return s, notes
}

// maxKeysPerAction is one hand's worth. A hand-edited file that lists every key
// for "jump" is a file that will be played with the palm, so the extra ones are
// dropped and reported rather than honoured.
const maxKeysPerAction = 4

// cleanBindings normalises a binding table: empty names go, duplicates go, the
// list is capped. It returns how many entries it removed so a caller can say so.
//
// It does not know which action names are real — that is the game's vocabulary,
// and a settings file is not the place to enforce it. An unknown action survives a
// round trip through an older build, which is the same rule the theme follows.
func cleanBindings(in map[string][]string) (map[string][]string, int) {
	if len(in) == 0 {
		return in, 0
	}
	dropped := 0
	out := make(map[string][]string, len(in))
	for action, keys := range in {
		if action == "" {
			dropped++
			continue
		}
		seen := make(map[string]bool, len(keys))
		kept := make([]string, 0, len(keys))
		for _, k := range keys {
			k = strings.TrimSpace(k)
			if k == "" || seen[k] || len(kept) == maxKeysPerAction {
				dropped++
				continue
			}
			seen[k] = true
			kept = append(kept, k)
		}
		if len(kept) > 0 {
			out[action] = kept
		} else {
			// An action with no keys is an action the player cannot press. Keeping
			// an empty list would look like a binding to every reader of the file,
			// so it is removed and counted.
			dropped++
		}
	}
	if len(out) == 0 {
		return nil, dropped
	}
	return out, dropped
}

func validMode(m Mode) bool {
	for _, want := range Modes() {
		if m == want {
			return true
		}
	}
	return false
}

// clampEven keeps the size in range and to an even number: an odd logical size
// makes a 2× scale land on a half pixel, and that is visible as a seam between
// every pair of tiles.
func clampEven(v, lo, hi int) int {
	if v < lo {
		v = lo
	}
	if v > hi {
		v = hi
	}
	return v - v%2
}

// ErrNewerVersion means the file was written by a build that knows more than this
// one. Guessing would mean silently dropping whatever it added.
var ErrNewerVersion = errors.New("settings: file from a newer build")

// Parse turns raw bytes into settings: migrate, validate, report. The returned
// notes are the repairs, in order, and an empty slice means the file was already
// good.
func Parse(raw []byte) (Settings, []string, error) {
	var probe struct {
		Version *int `json:"version"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return Default(), nil, fmt.Errorf("settings: %w", err)
	}
	switch {
	case probe.Version == nil:
		// No version field: either a file from before this package existed or a
		// hand-written one. Both are read as the legacy layout and upgraded.
		legacy, notes, err := parseLegacy(raw)
		if err != nil {
			return Default(), nil, err
		}
		return legacy, notes, nil
	case *probe.Version > Version:
		return Default(), nil, fmt.Errorf("%w: v%d, this build speaks v%d", ErrNewerVersion, *probe.Version, Version)
	}
	var s Settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return Default(), nil, fmt.Errorf("settings: %w", err)
	}
	// A file written before the bus faders existed has no musicVolume and decodes
	// as 0 — "the player muted the music". Fill from the defaults rather than
	// shipping an upgrade that silences everyone's soundtrack.
	var have struct {
		MusicVolume *float64 `json:"musicVolume"`
		SfxVolume   *float64 `json:"sfxVolume"`
		VoiceVolume *float64 `json:"voiceVolume"`
	}
	_ = json.Unmarshal(raw, &have)
	def := Default()
	if have.MusicVolume == nil {
		s.MusicVolume = def.MusicVolume
	}
	if have.SfxVolume == nil {
		s.SfxVolume = def.SfxVolume
	}
	if have.VoiceVolume == nil {
		s.VoiceVolume = def.VoiceVolume
	}
	s, notes := s.Validate()
	return s, notes, nil
}

// parseLegacy upgrades the layout that existed before this package: a flat object
// with `fullscreen`, `width`, `height`, `volume`, `muted`, `theme`. It is kept
// because real players have that file on disk, and starting them at defaults
// throws away a choice they made.
func parseLegacy(raw []byte) (Settings, []string, error) {
	var old struct {
		Fullscreen *bool    `json:"fullscreen"`
		Width      *int     `json:"width"`
		Height     *int     `json:"height"`
		Volume     *float64 `json:"volume"`
		Muted      *bool    `json:"muted"`
		Theme      *string  `json:"theme"`
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		return Default(), nil, fmt.Errorf("settings: %w", err)
	}
	s := Default()
	var notes []string
	notes = append(notes, "upgraded a pre-version file")
	if old.Fullscreen != nil && *old.Fullscreen {
		// The legacy flag could not express borderless, so it means what it said.
		s.Mode = Fullscreen
	}
	if old.Width != nil {
		s.Width = *old.Width
	}
	if old.Height != nil {
		s.Height = *old.Height
	}
	if old.Volume != nil {
		s.MasterVolume = *old.Volume
	}
	if old.Muted != nil {
		s.Muted = *old.Muted
	}
	if old.Theme != nil {
		s.Theme = *old.Theme
	}
	s, repairs := s.Validate()
	return s, append(notes, repairs...), nil
}

// DefaultPath is where a desktop build keeps the file: the per-user config
// directory, not next to the binary — a game in /Applications cannot write beside
// itself, and a settings file belongs to the person, not to the install.
func DefaultPath() (string, error) {
	// FOX_CONFIG_DIR moves the whole file, for a capture and for a tool: a baseline
	// that depends on whether this machine happens to have a settings file is not a
	// baseline. It is also what makes "run the demo as a new player" a one-liner.
	if dir := strings.TrimSpace(os.Getenv("FOX_CONFIG_DIR")); dir != "" {
		return filepath.Join(dir, "settings.json"), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "fox-engine", "settings.json"), nil
}

// Load reads the file at path. A missing file is not an error: it is a first run,
// which returns the defaults with a note so the caller can decide whether to write
// one.
func Load(path string) (Settings, []string, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), []string{"no settings file; using defaults"}, nil
	}
	if err != nil {
		return Default(), nil, err
	}
	return Parse(raw)
}

// Save writes the file atomically: a temp file in the same directory, then a
// rename. A settings write interrupted by a crash must not leave a half file that
// the next run refuses to read — losing a setting is annoying, losing the file is
// a support ticket.
func Save(path string, s Settings) error {
	s, _ = s.Validate()
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // no-op once the rename succeeded
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Keys lists the field names this build writes, sorted. It exists for the
// settings screen and for the "did a newer build add something" question a
// support log has to answer.
func Keys() []string {
	keys := []string{"height", "locale", "masterVolume", "mode", "musicVolume", "muted",
		"sfxVolume", "theme", "version", "voiceVolume", "vsync", "width"}
	sort.Strings(keys)
	return keys
}
