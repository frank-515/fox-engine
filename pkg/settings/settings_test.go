package settings

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDefaultPassesValidation(t *testing.T) {
	s, notes := Default().Validate()
	if len(notes) != 0 {
		t.Fatalf("the defaults needed repairs: %v", notes)
	}
	if s.Version != Version {
		t.Fatalf("version = %d", s.Version)
	}
	if s.Width%2 != 0 || s.Height%2 != 0 {
		t.Fatalf("default size %dx%d is odd", s.Width, s.Height)
	}
	// A default is only useful if it can be turned into a window.
	f := &fakeWindow{}
	s.Apply(f)
	if f.fullscreen || f.w != s.Width || f.h != s.Height || !f.vsync {
		t.Fatalf("apply on defaults made %+v", f)
	}
}

func TestValidateRepairsImpossibleValues(t *testing.T) {
	bad := Settings{
		Mode:         "picture-in-picture",
		Width:        10,
		Height:       99999,
		MasterVolume: 4,
		Theme:        "",
		Locale:       "",
	}
	got, notes := bad.Validate()
	if got.Mode != Windowed {
		t.Fatalf("mode = %q", got.Mode)
	}
	if got.Width != MinWidth || got.Height != MaxHeight-1 && got.Height != MaxHeight {
		t.Fatalf("size = %dx%d, want %d..%d", got.Width, got.Height, MinWidth, MaxHeight)
	}
	if got.Width%2 != 0 || got.Height%2 != 0 {
		t.Fatalf("repaired size %dx%d is odd", got.Width, got.Height)
	}
	if got.MasterVolume != 1 {
		t.Fatalf("volume = %v", got.MasterVolume)
	}
	if got.Theme == "" || got.Locale == "" {
		t.Fatalf("empty theme/locale survived: %q %q", got.Theme, got.Locale)
	}
	if len(notes) < 5 {
		t.Fatalf("five fields were repaired but only %d notes: %v", len(notes), notes)
	}

	// NaN is the one value that compares false to everything, so it needs its own
	// check: a NaN volume would make every later comparison wrong.
	nan := Settings{MasterVolume: math.NaN()}
	if v, _ := nan.Validate(); v.MasterVolume != 1 {
		t.Fatalf("NaN volume became %v", v.MasterVolume)
	}
}

func TestClampEvenKeepsSizesEven(t *testing.T) {
	cases := []struct{ in, want int }{
		{960, 960},
		{961, 960},
		{10, MinWidth},
		{MaxWidth + 1000, MaxWidth},
	}
	for _, c := range cases {
		if got := clampEven(c.in, MinWidth, MaxWidth); got != c.want {
			t.Fatalf("clampEven(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseLegacyFileUpgrades(t *testing.T) {
	raw := []byte(`{"fullscreen": true, "width": 1281, "height": 721, "volume": 0.25, "muted": true, "theme": "dusk"}`)
	s, notes, err := Parse(raw)
	if err != nil {
		t.Fatalf("legacy file: %v", err)
	}
	if s.Version != Version {
		t.Fatalf("version = %d after upgrade", s.Version)
	}
	if s.Mode != Fullscreen {
		t.Fatalf("fullscreen flag became %q", s.Mode)
	}
	// The legacy file had odd numbers; a 2x scale on 1281 would land on half pixels.
	if s.Width != 1280 || s.Height != 720 {
		t.Fatalf("size = %dx%d, want 1280x720", s.Width, s.Height)
	}
	if s.MasterVolume != 0.25 || !s.Muted || s.Theme != "dusk" {
		t.Fatalf("legacy values lost: %+v", s)
	}
	if len(notes) == 0 || !strings.Contains(strings.Join(notes, "; "), "pre-version") {
		t.Fatalf("the upgrade was not reported: %v", notes)
	}
}

func TestParseRefusesNewerVersion(t *testing.T) {
	raw := []byte(`{"version": 99, "mode": "windowed"}`)
	if _, _, err := Parse(raw); !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("a v99 file was accepted: %v", err)
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	for _, raw := range []string{``, `{`, `[1,2,3]`, `"settings"`} {
		if _, _, err := Parse([]byte(raw)); err == nil {
			t.Fatalf("%q was accepted", raw)
		}
	}
}

func TestSaveLoadRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "settings.json")
	want := Default()
	want.Mode = Borderless
	want.Width, want.Height = 1280, 720
	want.MasterVolume = 0.35
	want.Theme = "dusk"
	if err := Save(path, want); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, notes, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(notes) != 0 {
		t.Fatalf("a file this build wrote needed repairs: %v", notes)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip changed the settings:\n got %+v\nwant %+v", got, want)
	}
	// No temp file left behind: a crash between write and rename is the only case
	// that should ever leave one, and it must not accumulate.
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".settings-") {
			t.Fatalf("left a temp file behind: %s", e.Name())
		}
	}
}

func TestLoadMissingFileIsFirstRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s, notes, err := Load(path)
	if err != nil {
		t.Fatalf("a missing file was an error: %v", err)
	}
	if !reflect.DeepEqual(s, Default()) {
		t.Fatalf("first run did not get defaults: %+v", s)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "first") && !strings.Contains(notes[0], "no settings") {
		t.Fatalf("first run note = %v", notes)
	}
}

func TestApplyCallsTheWindowWithTheMode(t *testing.T) {
	for _, c := range []struct {
		mode       Mode
		fullscreen bool
	}{
		{Windowed, false},
		{Borderless, true},
		{Fullscreen, true},
	} {
		f := &fakeWindow{}
		s := Default()
		s.Mode = c.mode
		s.VSync = false
		s.Apply(f)
		if f.fullscreen != c.fullscreen {
			t.Fatalf("mode %q set fullscreen=%v", c.mode, f.fullscreen)
		}
		if f.vsync {
			t.Fatalf("mode %q ignored vsync=false", c.mode)
		}
	}
}

// TestKeysMatchesWhatIsWritten keeps the settings screen honest: Keys() is what it
// draws, and it must be exactly the fields the file holds, no more and no less.
func TestKeysMatchesWhatIsWritten(t *testing.T) {
	raw, err := json.Marshal(Default())
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	want := Keys()
	if len(m) != len(want) {
		t.Fatalf("file has %d keys, Keys() lists %d", len(m), len(want))
	}
	for _, k := range want {
		if _, ok := m[k]; !ok {
			t.Fatalf("Keys() lists %q but the file does not write it", k)
		}
	}
}

type fakeWindow struct {
	fullscreen bool
	w, h       int
	vsync      bool
}

func (f *fakeWindow) SetFullscreen(on bool)   { f.fullscreen = on }
func (f *fakeWindow) SetWindowSize(w, h int)  { f.w, f.h = w, h }
func (f *fakeWindow) SetVSyncEnabled(on bool) { f.vsync = on }
