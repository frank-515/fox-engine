package game

import "testing"

// TestTopdownPausesWithTheSharedScreen: F3 used to be a private menu with its own
// os.Exit; R1 made it the shared pause screen and moved it to Escape. This test
// holds the two promises that matter: the module is there, and the field stops.
func TestTopdownPausesWithTheSharedScreen(t *testing.T) {
	w := newTestWorld(t)
	defer w.Close()

	if w.menu == nil || w.menu.Pause == nil {
		t.Fatal("the shooter was built without a pause screen")
	}
	if w.menu.Paused() {
		t.Fatal("the pause screen is up on frame zero")
	}
	if got := w.menu.menuLine(); got != "closed" {
		t.Fatalf("menu line = %q, want closed", got)
	}

	step := func(n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			if _, err := w.Advance(1.0 / 60); err != nil {
				t.Fatal(err)
			}
		}
	}

	step(10)
	before := w.g.playerPos()

	w.menu.Open()
	if got := w.menu.menuLine(); got != "open" {
		t.Fatalf("menu line = %q, want open", got)
	}
	step(30)
	if after := w.g.playerPos(); after != before {
		t.Fatalf("the player moved while paused: %v → %v", before, after)
	}
}
