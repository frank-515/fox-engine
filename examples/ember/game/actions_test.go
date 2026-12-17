package game

import (
	"testing"

	"github.com/frank-515/fox-engine/pkg/input"
)

// The bug this pins: the three verbs were renamed from "act.attack" to "attack"
// everywhere except three reads in the simulation. Nothing failed — the capture
// harness drives the same map by name, so the auto-play frames still fought —
// but a human pressing J did nothing at all. A rename that misses a reader is
// silent by construction; the only defence is that the names are constants and
// that every reader is enumerated here.
func TestEveryVerbIsBound(t *testing.T) {
	table := emberTable()
	for _, a := range []string{actAttack, actDash, actFire, actForm} {
		if len(table.Keys[a]) == 0 {
			t.Errorf("action %q is read by the simulation but has no key bound", a)
		}
		if len(table.Buttons[a]) == 0 {
			t.Errorf("action %q is read by the simulation but has no pad button bound", a)
		}
	}
}

// The title gate accepts "start", which is not a table action: a rebindable row
// for it would leak into every other demo's controls page. It must therefore be
// synthesised from the verbs, and those have to exist.
func TestTitleGateOpensOnAVerb(t *testing.T) {
	table := emberTable()
	if len(table.Keys[actAttack]) == 0 || len(table.Keys[actFire]) == 0 {
		t.Fatal("the title opens on attack or fire; both must stay bound")
	}
}

// SetAction is the headless protocol's entry point and the only place a name
// crosses the boundary as a string. It must accept exactly the actions the game
// advertises, and refuse anything else loudly.
func TestSetActionNamesMatchTheVerbs(t *testing.T) {
	w := &World{held: map[string]bool{}, actions: []string{
		"move.up", "move.down", "move.left", "move.right", actAttack, actDash, actFire, actForm,
	}}
	if err := w.SetAction(actAttack, true); err != nil {
		t.Fatalf("attack should be accepted: %v", err)
	}
	if !w.held[actAttack] {
		t.Fatal("SetAction did not set the held flag")
	}
	if err := w.SetAction("act.attack", true); err == nil {
		t.Fatal("the old name must be refused, not silently ignored")
	}
}

// The arena builds its table from the shared one and then overrides. Two things
// follow, and both have bitten before: the override has to land (a rename of the
// shared row would leave the arena on the old binding), and every action the
// game advertises has to exist in the table it installs.
func TestOverridesLandOnTheSharedTable(t *testing.T) {
	def := input.DefaultTable()
	mine := emberTable()

	// The shared table binds "attack" to J and X; the arena adds Z and B as
	// alternates. If the override stopped applying, the arena would still fight
	// — on the wrong buttons, which is worse than not fighting.
	if len(mine.Keys[actAttack]) <= len(def.Keys[actAttack]) {
		t.Fatalf("attack keys %v did not grow past the shared %v", mine.Keys[actAttack], def.Keys[actAttack])
	}
	for _, a := range []string{"move.up", "move.down", "move.left", "move.right", actAttack, actDash, actFire, actForm} {
		if _, ok := mine.Keys[a]; !ok {
			t.Fatalf("action %q is advertised but missing from the installed table", a)
		}
	}
}
