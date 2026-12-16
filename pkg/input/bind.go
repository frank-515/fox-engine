// Bindings by name: the bridge between a settings file and the action map.
//
// A settings file cannot store an ebiten.Key: the number is an implementation
// detail that changes with the backend, and a person editing the file by hand
// cannot read it. It stores "Space" and "ArrowLeft". This file is the one place
// that knows how to turn those back into keys, so the settings package stays free
// of the display layer and the game keeps asking for actions.
package input

import (
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

// Table is a portable binding table: action name to the key names and gamepad
// button names that produce it.
type Table struct {
	Keys    map[string][]string
	Buttons map[string][]string
}

// DefaultTable is the vocabulary the settings screen offers and the fallback when
// a file has no opinion. Every action a demo binds is here, so a player who never
// opens the screen still gets a game they can rebind later.
//
// Movement is bound twice on purpose (WASD and arrows): it is the one pair of
// bindings every player expects to work without being told.
func DefaultTable() Table {
	return Table{
		Keys: map[string][]string{
			"move.left":  {"A", "ArrowLeft"},
			"move.right": {"D", "ArrowRight"},
			"move.up":    {"W", "ArrowUp"},
			"move.down":  {"S", "ArrowDown"},
			"jump":       {"Space"},
			"attack":     {"J"},
			"interact":   {"E"},
			"inventory":  {"Tab"},
		},
		Buttons: map[string][]string{
			"move.left":  {"Left"},
			"move.right": {"Right"},
			"move.up":    {"Up"},
			"move.down":  {"Down"},
			"jump":       {"A"},
			"attack":     {"X"},
			"interact":   {"Y"},
			"inventory":  {"Back"},
		},
	}
}

// With overlays overrides onto t. A nil or empty override keeps the default, and
// an override that names only some actions leaves the rest alone — which is what
// makes "the player rebound jump" and "the file was written by an older build"
// the same code path.
func (t Table) With(overrides map[string][]string) Table {
	if len(overrides) == 0 {
		return t
	}
	out := Table{Keys: map[string][]string{}, Buttons: map[string][]string{}}
	for a, k := range t.Keys {
		out.Keys[a] = k
	}
	for a, b := range t.Buttons {
		out.Buttons[a] = b
	}
	for a, k := range overrides {
		if len(k) == 0 {
			continue
		}
		out.Keys[a] = k
	}
	return out
}

// Actions lists the actions in the table, sorted, so a settings screen has a
// stable order that does not depend on map iteration.
func (t Table) Actions() []string {
	seen := map[string]bool{}
	for a := range t.Keys {
		seen[a] = true
	}
	for a := range t.Buttons {
		seen[a] = true
	}
	out := make([]string, 0, len(seen))
	for a := range seen {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// KeyName is the portable name of a key. Undefined keys report "" rather than a
// number, because a name nobody can type is a binding nobody can edit.
func KeyName(k ebiten.Key) string {
	name := k.String()
	if name == "Unknown" {
		return ""
	}
	return name
}

// ParseKey is the inverse of KeyName, case-insensitively: "space", "Space" and
// "SPACE" all mean the same key.
func ParseKey(name string) (ebiten.Key, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, false
	}
	if k, ok := keyByName[strings.ToLower(name)]; ok {
		return k, true
	}
	return 0, false
}

// keyByName is built once from the library's own names, so a name this package
// accepts is exactly a name ebiten can print. Hand-writing the table would let the
// two drift the first time a key is added.
var keyByName = func() map[string]ebiten.Key {
	m := make(map[string]ebiten.Key, 200)
	for k := ebiten.Key(0); k <= ebiten.Key(200); k++ {
		if name := KeyName(k); name != "" {
			m[strings.ToLower(name)] = k
		}
	}
	return m
}()

// padNames is the standard gamepad layout, in the order SDL reports it. A pad
// that reports a different layout still produces these indices; remapping those is
// the device database's job, not ours.
var padNames = []string{"A", "B", "X", "Y", "LB", "RB", "LT", "RT", "Back", "Start", "LStick", "RStick", "Up", "Down", "Left", "Right"}

// ButtonName is the portable name of a gamepad button.
func ButtonName(b ebiten.GamepadButton) string {
	i := int(b)
	if i < 0 || i >= len(padNames) {
		return ""
	}
	return padNames[i]
}

// ParseButton is the inverse of ButtonName.
func ParseButton(name string) (ebiten.GamepadButton, bool) {
	name = strings.TrimSpace(name)
	for i, n := range padNames {
		if strings.EqualFold(n, name) {
			return ebiten.GamepadButton(i), true
		}
	}
	return 0, false
}

// ApplyTable replaces the binding of every action in t and leaves the map's other
// actions alone. Replacing rather than adding is the point: a player who moves
// "jump" from Space to J expects Space to stop jumping in the same frame.
//
// It returns the names it could not understand, in the form "action:Name", so a
// settings screen can say "Jumpp" is not a key instead of silently dropping it.
func (m *Map) ApplyTable(t Table) []string {
	var unknown []string
	for action, keys := range t.Keys {
		a := Action(action)
		b := &binding{}
		for _, name := range keys {
			k, ok := ParseKey(name)
			if !ok {
				unknown = append(unknown, action+":"+name)
				continue
			}
			b.keys = append(b.keys, k)
		}
		m.bindings[a] = b
	}
	for action, buttons := range t.Buttons {
		a := Action(action)
		b, ok := m.bindings[a]
		if !ok {
			b = &binding{}
			m.bindings[a] = b
		}
		for _, name := range buttons {
			btn, ok := ParseButton(name)
			if !ok {
				unknown = append(unknown, action+":"+name)
				continue
			}
			b.buttons = append(b.buttons, btn)
		}
	}
	sort.Strings(unknown)
	return unknown
}

// Table reports the map's current bindings in portable form. It exists so the
// settings file can be written back from what the game actually uses instead of
// from what the screen thinks it set.
func (m *Map) Table() Table {
	out := Table{Keys: map[string][]string{}, Buttons: map[string][]string{}}
	for a, b := range m.bindings {
		for _, k := range b.keys {
			if name := KeyName(k); name != "" {
				out.Keys[string(a)] = append(out.Keys[string(a)], name)
			}
		}
		for _, btn := range b.buttons {
			if name := ButtonName(btn); name != "" {
				out.Buttons[string(a)] = append(out.Buttons[string(a)], name)
			}
		}
	}
	return out
}
