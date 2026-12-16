package input

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// The whole point of storing names instead of codes: a file written by hand can
// name a key, and the map agrees with the file about what it means.
func TestApplyTableBindsByItsName(t *testing.T) {
	m := NewWithSource(newFake())
	bad := m.ApplyTable(Table{Keys: map[string][]string{"jump": {"Space", "J"}}})
	if len(bad) != 0 {
		t.Fatalf("ApplyTable rejected names it should know: %v", bad)
	}
	b, ok := m.bindings["jump"]
	if !ok {
		t.Fatal("jump is not bound at all")
	}
	if len(b.keys) != 2 || b.keys[0] != ebiten.KeySpace || b.keys[1] != ebiten.KeyJ {
		t.Fatalf("jump = %v, want Space and J", b.keys)
	}
}

// Rebinding replaces: Space must stop jumping the moment J takes over, otherwise
// the old key keeps working and the player calls it a bug.
func TestApplyTableReplacesInsteadOfAppending(t *testing.T) {
	m := NewWithSource(newFake())
	m.Bind("jump", ebiten.KeySpace)
	m.ApplyTable(Table{Keys: map[string][]string{"jump": {"J"}}})
	b := m.bindings["jump"]
	if len(b.keys) != 1 || b.keys[0] != ebiten.KeyJ {
		t.Fatalf("jump = %v, want only J", b.keys)
	}
}

// A typo in the file is reported, not swallowed: "Jumpp" is exactly the failure a
// player would otherwise report as "my key does nothing".
func TestApplyTableReportsUnknownNames(t *testing.T) {
	m := NewWithSource(newFake())
	bad := m.ApplyTable(Table{
		Keys:    map[string][]string{"jump": {"Jumpp"}},
		Buttons: map[string][]string{"attack": {"Trigger"}},
	})
	if len(bad) != 2 {
		t.Fatalf("unknown names = %v, want two", bad)
	}
	if bad[0] != "attack:Trigger" || bad[1] != "jump:Jumpp" {
		t.Fatalf("unknown names = %v, want attack:Trigger and jump:Jumpp", bad)
	}
}

func TestDefaultTableNamesRealKeys(t *testing.T) {
	m := NewWithSource(newFake())
	if bad := m.ApplyTable(DefaultTable()); len(bad) != 0 {
		t.Fatalf("the default table names things that are not keys: %v", bad)
	}
	for _, a := range DefaultTable().Actions() {
		b := m.bindings[Action(a)]
		if b == nil || (len(b.keys) == 0 && len(b.buttons) == 0) {
			t.Fatalf("action %q has no binding after applying the defaults", a)
		}
	}
}

// Round trip: what the map holds is what the file will get.
func TestTableRoundTrips(t *testing.T) {
	m := NewWithSource(newFake())
	m.ApplyTable(DefaultTable())
	got := m.Table()
	if len(got.Keys["move.left"]) != 2 || got.Keys["move.left"][0] != "A" {
		t.Fatalf("move.left came back as %v", got.Keys["move.left"])
	}
	if len(got.Buttons["jump"]) != 1 || got.Buttons["jump"][0] != "A" {
		t.Fatalf("jump buttons came back as %v", got.Buttons["jump"])
	}
}

// With() is how a file's overrides meet the defaults: the padded name wins, the
// rest survive.
func TestWithKeepsDefaultsForUntouchedActions(t *testing.T) {
	tbl := DefaultTable().With(map[string][]string{"jump": {"K"}})
	if got := tbl.Keys["jump"]; len(got) != 1 || got[0] != "K" {
		t.Fatalf("jump = %v, want K", got)
	}
	if got := tbl.Keys["attack"]; len(got) != 1 || got[0] != "J" {
		t.Fatalf("attack = %v, want the default J", got)
	}
	// The default table must not be mutated by With.
	if got := DefaultTable().Keys["jump"]; got[0] != "Space" {
		t.Fatalf("With mutated the default table: jump = %v", got)
	}
}

func TestParseKeyIsCaseInsensitive(t *testing.T) {
	for _, name := range []string{"space", "Space", " SPACE "} {
		k, ok := ParseKey(name)
		if !ok || k != ebiten.KeySpace {
			t.Fatalf("ParseKey(%q) = %v, %v", name, k, ok)
		}
	}
	if _, ok := ParseKey("NotAKey"); ok {
		t.Fatal("ParseKey accepted nonsense")
	}
}

func TestButtonNames(t *testing.T) {
	for name, want := range map[string]ebiten.GamepadButton{
		"A": ebiten.GamepadButton0, "X": ebiten.GamepadButton2,
		"Start": ebiten.GamepadButton9, "Down": ebiten.GamepadButton13,
	} {
		got, ok := ParseButton(name)
		if !ok || got != want {
			t.Fatalf("ParseButton(%q) = %v, %v; want %v", name, got, ok, want)
		}
		if back := ButtonName(want); back != name {
			t.Fatalf("ButtonName(%v) = %q, want %q", want, back, name)
		}
	}
	if _, ok := ParseButton("Trigger"); ok {
		t.Fatal("ParseButton accepted a name no pad reports")
	}
}
