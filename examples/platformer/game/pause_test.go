package game

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// TestPlatformerHasTheSharedPauseScreen is the wiring test R1 needed: the module
// exists, it is closed on frame zero, and while it is open the world stops.
func TestPlatformerHasTheSharedPauseScreen(t *testing.T) {
	w := NewWorld(WorldOptions{NoSave: true, Deterministic: true})
	defer w.Close()

	if w.g.pause == nil {
		t.Fatal("the world was built without a pause screen")
	}
	if w.g.pause.Paused() {
		t.Fatal("the pause screen is up on frame zero")
	}

	step := func(n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			if _, err := w.Advance(1.0 / 60); err != nil {
				t.Fatal(err)
			}
		}
	}

	// Walk right: the fox moves.
	w.keys.Set(ebiten.KeyD, true)
	step(40)
	w.keys.Set(ebiten.KeyD, false)
	moved := w.g.space.Body(w.g.player).X
	if moved <= w.g.cur.spawn.X {
		t.Fatalf("the fox did not move: x = %v", moved)
	}

	// Pause, hold right, step: the fox must not move a pixel.
	w.g.pause.Open()
	w.keys.Set(ebiten.KeyD, true)
	step(40)
	w.keys.Set(ebiten.KeyD, false)
	frozen := w.g.space.Body(w.g.player).X
	if frozen != moved {
		t.Fatalf("the fox moved while paused: %v → %v", moved, frozen)
	}

	// Resume and step: it moves again. A pause that cannot be undone is a freeze.
	w.g.pause.Close()
	w.keys.Set(ebiten.KeyD, true)
	step(40)
	w.keys.Set(ebiten.KeyD, false)
	if now := w.g.space.Body(w.g.player).X; now <= frozen {
		t.Fatalf("the fox did not resume: %v → %v", frozen, now)
	}
}
