package settings

import (
	"path/filepath"
	"testing"
)

// A v1 file is the file every player who ran P28 has on disk. It has no bindings,
// and the only acceptable reading of that is "use the game's defaults": reading it
// as "nothing is bound" would produce a game that starts and cannot be played.
func TestV1FileGainsDefaultsNotSilence(t *testing.T) {
	raw := []byte(`{"version":1,"mode":"windowed","width":1280,"height":720,
		"vsync":true,"masterVolume":0.4,"muted":false,"theme":"fox","locale":"zh"}`)
	s, _, err := Parse(raw)
	if err != nil {
		t.Fatalf("a v1 file was refused: %v", err)
	}
	if s.Bindings != nil || s.PadBindings != nil {
		t.Fatalf("v1 file produced bindings %v / %v, want nil (meaning defaults)", s.Bindings, s.PadBindings)
	}
	if s.MasterVolume != 0.4 || s.Width != 1280 {
		t.Fatalf("values were lost in the upgrade: %+v", s)
	}
	if s.Version != Version {
		t.Fatalf("version = %d after Parse, want %d", s.Version, Version)
	}
}

func TestBindingsSurviveARoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	want := Default()
	want.Bindings = map[string][]string{"jump": {"Space", "W"}, "attack": {"J"}}
	want.PadBindings = map[string][]string{"jump": {"A"}}
	if err := Save(path, want); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, notes, err := Load(path)
	if err != nil || len(notes) != 0 {
		t.Fatalf("load: %v %v", err, notes)
	}
	if len(got.Bindings) != 2 || got.Bindings["jump"][1] != "W" || got.PadBindings["jump"][0] != "A" {
		t.Fatalf("bindings changed in the round trip: %+v / %+v", got.Bindings, got.PadBindings)
	}
}

// A hand-edited table is the normal case, not the exotic one: blank names,
// duplicates and a key list long enough to be a palm all get repaired, and the
// repair is reported rather than silently applied.
func TestBindingsAreCleaned(t *testing.T) {
	s := Default()
	s.Bindings = map[string][]string{
		"jump":   {"Space", " Space ", "", "Space", "A", "B", "C"},
		"":       {"X"},
		"attack": {},
	}
	got, notes := s.Validate()
	if len(notes) == 0 {
		t.Fatal("garbage bindings were accepted without a note")
	}
	jump := got.Bindings["jump"]
	if len(jump) != maxKeysPerAction {
		t.Fatalf("jump kept %v, want %d entries", jump, maxKeysPerAction)
	}
	if jump[0] != "Space" || jump[1] != "A" {
		t.Fatalf("jump = %v, want the trimmed, de-duplicated head", jump)
	}
	if _, ok := got.Bindings[""]; ok {
		t.Fatal("an empty action name survived")
	}
	if _, ok := got.Bindings["attack"]; ok {
		t.Fatal("an action with no keys survived; unbound means absent, not empty")
	}
}

// Unbinding on purpose is a choice the file has to be able to express, and it is
// not the same thing as an absent key: an empty slice for an action means "this
// action has no key", which the cleaner turns into an absence and the game then
// falls back on... nothing. The test pins the rule so the fallback stays the game's
// decision and not a surprise.
func TestEmptyActionIsDroppedNotRebound(t *testing.T) {
	s := Default()
	s.Bindings = map[string][]string{"jump": {}}
	got, _ := s.Validate()
	if _, ok := got.Bindings["jump"]; ok {
		t.Fatal("an explicitly empty action came back bound")
	}
}
