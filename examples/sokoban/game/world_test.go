package game

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/frank-515/fox-engine/internal/demohost"
)

func testWorld(t *testing.T, opts Options) *World {
	t.Helper()
	if opts.FontPath == "" {
		opts.FontPath = filepath.Join("..", "..", "..", demohost.Font)
	}
	opts.Deterministic = true
	opts.NoAudio = true
	w, err := NewWorld(opts)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w
}

func stepN(t *testing.T, w *World, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if _, err := w.Advance(1.0 / 60); err != nil {
			t.Fatalf("Advance: %v", err)
		}
	}
}

// tap presses an action for one frame, releases it, and gives the game a frame
// to breathe — the same press/edge/release rhythm a real keyboard makes.
func tap(t *testing.T, w *World, action string) {
	t.Helper()
	if err := w.SetAction(action, true); err != nil {
		t.Fatalf("SetAction(%q): %v", action, err)
	}
	stepN(t, w, 1)
	if err := w.SetAction(action, false); err != nil {
		t.Fatalf("SetAction(%q, false): %v", action, err)
	}
	stepN(t, w, 1)
}

func snap(t *testing.T, w *World) SnapshotDoc {
	t.Helper()
	anyDoc, err := w.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	return anyDoc.(SnapshotDoc)
}

// TestLevelOneWalkPushSolve plays room 1 the intended way: three steps around
// the crate, one push onto the rug, then Enter after the clear card settles.
func TestLevelOneWalkPushSolve(t *testing.T) {
	w := testWorld(t, Options{NoSave: true, StartLevel: 1})
	if d := snap(t, w); d.Level != 1 || len(d.Boxes) != 1 || d.Steps != 0 || d.Solved || d.CanUndo {
		t.Fatalf("fresh room 1 = %+v", d)
	}

	for _, a := range []string{"move.left", "move.left", "move.up"} {
		tap(t, w, a)
	}
	d := snap(t, w)
	if d.Steps != 3 || d.Pushes != 0 || d.Player != [2]int{2, 2} || d.Facing != "up" {
		t.Fatalf("after walk = %+v", d)
	}
	if d.Solved {
		t.Fatal("solved before the push")
	}

	tap(t, w, "move.right")
	d = snap(t, w)
	if !d.Solved || d.Pushes != 1 || d.Steps != 4 || d.OnGoal != 1 || d.Best != 4 {
		t.Fatalf("after push = %+v", d)
	}
	if d.Player != [2]int{3, 2} || len(d.Boxes) != 1 || d.Boxes[0] != [2]int{4, 2} {
		t.Fatalf("positions after push = %+v", d)
	}

	// A key mashed on the frame of victory must not skip the card.
	tap(t, w, "confirm")
	if d := snap(t, w); d.Level != 1 {
		t.Fatalf("Enter skipped the clear card: level %d", d.Level)
	}
	stepN(t, w, 30) // > clearDelay at 60 Hz
	tap(t, w, "confirm")
	if d := snap(t, w); d.Level != 2 || d.LevelName != Levels[1].Name || d.Steps != 0 || d.Solved {
		t.Fatalf("after confirm = %+v", d)
	}
}

func TestUndoRestoresEverything(t *testing.T) {
	w := testWorld(t, Options{NoSave: true, StartLevel: 1})
	for _, a := range []string{"move.left", "move.left", "move.up", "move.right"} {
		tap(t, w, a)
	}
	if d := snap(t, w); !d.Solved || d.Steps != 4 {
		t.Fatalf("expected a clear, got %+v", d)
	}
	tap(t, w, "undo")
	d := snap(t, w)
	if d.Solved || d.Steps != 3 || d.Pushes != 0 || d.Player != [2]int{2, 2} || d.OnGoal != 0 {
		t.Fatalf("after undo = %+v", d)
	}
	if d.Best != 4 {
		t.Fatalf("undo erased the best: %d", d.Best)
	}
	// Undo back to the start empties the history.
	for i := 0; i < 3; i++ {
		tap(t, w, "undo")
	}
	d = snap(t, w)
	if d.Steps != 0 || d.CanUndo || d.Player != [2]int{4, 3} {
		t.Fatalf("after undoing everything = %+v", d)
	}
	tap(t, w, "undo") // nothing left: must not crash or go negative
	if d := snap(t, w); d.Steps != 0 {
		t.Fatalf("extra undo changed steps: %+v", d)
	}
}

func TestWallsAndStuckCratesRefuse(t *testing.T) {
	w := testWorld(t, Options{NoSave: true, StartLevel: 1})
	for i := 0; i < 3; i++ {
		tap(t, w, "move.left") // x 4 -> 3 -> 2 -> 1
	}
	tap(t, w, "move.left") // (0,3) is wall
	d := snap(t, w)
	if d.Player != [2]int{1, 3} || d.Steps != 3 || d.Facing != "left" {
		t.Fatalf("wall did not stop the fox cleanly: %+v", d)
	}
	if d.Last != "是一堵墙" {
		t.Fatalf("last = %q", d.Last)
	}

	// A crate with a wall behind it must not move, and neither does the fox.
	b, err := ParseLevel(Level{Rows: []string{"#######", "#  .  #", "#$@   #", "#######"}})
	if err != nil {
		t.Fatal(err)
	}
	w2 := testWorld(t, Options{NoSave: true, StartLevel: 1})
	w2.boards = append(w2.boards, b)
	w2.best = append(w2.best, 0)
	w2.enterLevel(len(w2.boards)-1, false)
	tap(t, w2, "move.left")
	d = snap(t, w2)
	if d.Steps != 0 || d.Pushes != 0 || d.Player != [2]int{2, 2} || d.Facing != "left" || d.Last != "箱子推不动" {
		t.Fatalf("blocked crate = %+v", d)
	}
}

func TestRestartKeepsBest(t *testing.T) {
	w := testWorld(t, Options{NoSave: true, StartLevel: 1})
	for _, a := range []string{"move.left", "move.left", "move.up", "move.right"} {
		tap(t, w, a)
	}
	stepN(t, w, 30)
	tap(t, w, "confirm") // to room 2
	if d := snap(t, w); d.Level != 2 {
		t.Fatalf("not in room 2: %+v", d)
	}
	tap(t, w, "move.left")
	tap(t, w, "restart")
	d := snap(t, w)
	if d.Steps != 0 || d.Player != [2]int{4, 3} || d.Level != 2 || d.CanUndo {
		t.Fatalf("after restart = %+v", d)
	}
	if w.best[0] != 4 {
		t.Fatalf("restart touched room 1's best: %d", w.best[0])
	}
}

func TestLevelSelectClampsAndRejects(t *testing.T) {
	if _, err := NewWorld(Options{FontPath: filepath.Join("..", "..", "..", demohost.Font), StartLevel: 99, NoSave: true, NoAudio: true}); err == nil {
		t.Fatal("NewWorld accepted a level that does not exist")
	}
	w := testWorld(t, Options{NoSave: true, StartLevel: len(Levels)})
	if d := snap(t, w); d.Level != len(Levels) || d.LevelName != Levels[len(Levels)-1].Name {
		t.Fatalf("last room = %+v", d)
	}
}

// TestProgressRoundTrip solves room 1 with saving on and checks a fresh world
// picks the run back up from the disk file.
func TestProgressRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)

	w := testWorld(t, Options{StartLevel: 1})
	if w.savePath == "" {
		t.Fatal("saving enabled but no save path")
	}
	for _, a := range []string{"move.left", "move.left", "move.up", "move.right"} {
		tap(t, w, a)
	}
	if d := snap(t, w); !d.Solved || d.Best != 4 {
		t.Fatalf("not solved: %+v", d)
	}
	stepN(t, w, 30)
	tap(t, w, "confirm") // move on to room 2 with current=1
	_ = w.Close()

	w2 := testWorld(t, Options{})
	d := snap(t, w2)
	if d.Level != 2 {
		t.Fatalf("fresh world opened room %d, want the saved room 2", d.Level)
	}
	// Best for room 1 was saved even though we are now in room 2.
	if w2.best[0] != 4 {
		t.Fatalf("saved best for room 1 = %d, want 4", w2.best[0])
	}
}

func TestSnapshotKeysMatchFields(t *testing.T) {
	doc := SnapshotDoc{}
	got := map[string]bool{}
	rv := reflect.ValueOf(doc)
	for i := 0; i < rv.NumField(); i++ {
		tag := rv.Type().Field(i).Tag.Get("json")
		if tag == "" {
			tag = rv.Type().Field(i).Name
		}
		got[tag] = true
	}
	if len(SnapshotKeys) != len(got) {
		t.Fatalf("SnapshotKeys has %d entries, struct has %d json fields", len(SnapshotKeys), len(got))
	}
	for _, k := range SnapshotKeys {
		if !got[k] {
			t.Errorf("SnapshotKeys lists %q, which is not a json field", k)
		}
	}
}

func TestFoxMapsAre24x24(t *testing.T) {
	for name, m := range map[string]foxMap{"down": foxDownSrc, "up": foxUpSrc, "left": foxLeftSrc} {
		if len(m) != tile {
			t.Errorf("%s fox has %d rows, want %d", name, len(m), tile)
		}
		for y, row := range m {
			if len(row) != tile {
				t.Errorf("%s fox row %d has %d columns, want %d", name, y, len(row), tile)
			}
			for x := 0; x < len(row); x++ {
				if _, ok := foxPalette[row[x]]; !ok && row[x] != '.' {
					t.Errorf("%s fox row %d col %d: unknown palette char %q", name, y, x, row[x])
				}
			}
		}
	}
}
