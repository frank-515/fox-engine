package game

// The hot reload's contract: a save of the FSM file arrives at the game within a
// fraction of a second, and a half-written file arrives too — it is the game's job
// to refuse it, not the watcher's job to hide it.

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/frank-515/fox-engine/pkg/anim"
)

// R4-5: edit, save, and the new body is in the channel well under half a second.
func TestFSMWatcherDeliversASave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "player.fsm.json")
	if err := os.WriteFile(path, []byte(`{"start":"idle","nodes":[{"name":"idle","clip":"idle"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := watchFSM(path)
	if err != nil {
		t.Skipf("no filesystem watch here: %v", err)
	}
	defer w.Close()

	edited := `{"start":"idle","nodes":[{"name":"idle","clip":"idle"},{"name":"run","clip":"run"}]}`
	start := time.Now()
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	select {
	case r := <-w.Events():
		if r.err != nil {
			t.Fatalf("read after save: %v", r.err)
		}
		if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
			t.Fatalf("save took %v to arrive, want under 500ms", elapsed)
		}
		if string(r.data) != edited {
			t.Fatalf("delivered body = %q, want the edited file", string(r.data))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no reload arrived within 3s of a save")
	}
}

// R4-5: a broken file is delivered, not swallowed, so the game can show the error
// and keep running the last good definition.
func TestFSMWatcherDeliversABrokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "player.fsm.json")
	if err := os.WriteFile(path, []byte(`{"start":"idle","nodes":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := watchFSM(path)
	if err != nil {
		t.Skipf("no filesystem watch here: %v", err)
	}
	defer w.Close()

	if err := os.WriteFile(path, []byte(`{"start": "idle", "nodes": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-w.Events():
		if r.err != nil {
			return // an unreadable file is also a legitimate answer
		}
		if _, err := anim.LoadFSM(r.data); err == nil {
			t.Fatal("a half-written file parsed as valid")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no reload arrived for a broken save")
	}
}

// Close is idempotent: the world's Close and a test defer both call it.
func TestFSMWatcherCloseTwice(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "player.fsm.json")
	if err := os.WriteFile(path, []byte(`{"start":"idle","nodes":[{"name":"idle","clip":"idle"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := watchFSM(path)
	if err != nil {
		t.Skipf("no filesystem watch here: %v", err)
	}
	w.Close()
	w.Close()
}
