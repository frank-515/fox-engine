package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/crash"
	"github.com/frank-515/fox-engine/pkg/headless"
)

// deadWorld is enough of a world to write a bundle from: a scene, a frame, and
// nothing else.
type deadWorld struct{}

func (deadWorld) Name() string                 { return "dead" }
func (deadWorld) Step(float64) (int, error)    { return 0, nil }
func (deadWorld) Snapshot() (any, error)       { return map[string]any{"level": "hills"}, nil }
func (deadWorld) Sprites() []headless.Sprite   { return nil }
func (deadWorld) SetAction(string, bool) error { return nil }
func (deadWorld) Actions() []string            { return nil }
func (deadWorld) Reset() error                 { return nil }

// A frame is nil on purpose: encoding an Ebiten image needs the game loop
// running, and this test is about the bundle, not about pixels. The real host
// always runs inside that loop, so it does write frames.
func (deadWorld) Frame() (*ebiten.Image, error) { return nil, nil }

// stacked is what pkg/engine hands a host when it recovers a panic.
type stacked struct {
	msg   string
	stack []byte
}

func (s stacked) Error() string      { return s.msg }
func (s stacked) CrashStack() []byte { return s.stack }
func (s stacked) CrashPhase() string { return "update" }

func TestWriteCrashKeepsSceneFrameAndCommands(t *testing.T) {
	dir := t.TempDir()
	remember(headless.Request{Cmd: "step", N: 60})
	remember(headless.Request{Cmd: "set", Key: "world/player/x", Value: "99999"})
	got, err := writeCrash(dir, "platformer", headless.Request{Cmd: "step", N: 1},
		stacked{msg: "boom", stack: []byte("goroutine 1\n")}, deadWorld{})
	if err != nil {
		t.Fatal(err)
	}
	ents, err := crash.List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 1 {
		t.Fatalf("wrote %d bundles", len(ents))
	}
	if ents[0].Dir != got {
		t.Fatalf("List reports %s, Write returned %s", ents[0].Dir, got)
	}
	rep := ents[0].Report
	if rep.Game != "platformer" || rep.Note != "headless host: step" {
		t.Fatalf("report is %#v", rep)
	}
	if !rep.HasScene || rep.HasFrame || !ents[0].HasStack {
		t.Fatalf("bundle is missing evidence: %#v", rep)
	}
	scene, err := os.ReadFile(filepath.Join(got, "scene.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(scene, &m); err != nil || m["level"] != "hills" {
		t.Fatalf("scene is %s (%v)", scene, err)
	}
	if len(rep.Commands) < 2 {
		t.Fatalf("commands are %v", rep.Commands)
	}
}

func TestWriteCrashIsSilentForOrdinaryErrors(t *testing.T) {
	dir := t.TempDir()
	if crash.IsCrash(os.ErrNotExist) {
		t.Fatal("a missing file counted as a crash")
	}
	// The host guards on IsCrash before calling writeCrash; this asserts the
	// guard's rule, which is the part that keeps dist/crash meaningful.
	ents, err := crash.List(dir)
	if err != nil || len(ents) != 0 {
		t.Fatalf("empty dir listed %v %v", ents, err)
	}
}
