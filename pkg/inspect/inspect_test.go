package inspect

import (
	"strings"
	"testing"
)

// scene is a tiny world: enough shape to exercise every kind, a range, a
// read-only field and an action.
type scene struct {
	x, y float64
	on   bool
	name string

	teleports int
}

func newScene() (*Registry, *scene) {
	s := &scene{x: 12, y: -4, on: true, name: "hills"}
	r := New("test")

	player := r.Object("world/player", "the fox")
	player.Num("x", "logical pixels", func() float64 { return s.x }, func(v float64) { s.x = v }, 0, 1600)
	player.Num("y", "", func() float64 { return s.y }, func(v float64) { s.y = v }, 0, 270)
	player.Flag("grounded", "", func() bool { return s.on }, func(b bool) { s.on = b })
	player.Num("frame", "read-only", func() float64 { return 7 }, nil, 0, 0)

	camera := r.Object("world/camera", "")
	camera.Num("zoom", "", func() float64 { return 1 }, func(v float64) {}, 0.5, 4)

	anim := r.Object("world/anim", "")
	anim.Text("clip", "", func() string { return s.name }, nil)
	anim.Act("teleport", "jump the player", func(arg string) (any, error) {
		s.teleports++
		return s.teleports, nil
	})
	return r, s
}

func TestGetReturnsLiveValues(t *testing.T) {
	r, s := newScene()
	v, err := r.Get("world/player/x")
	if err != nil {
		t.Fatal(err)
	}
	if v != 12.0 {
		t.Fatalf("x = %v, want 12", v)
	}
	s.x = 99 // the field is a closure, not a snapshot
	if v, _ := r.Get("world/player/x"); v != 99.0 {
		t.Fatalf("after mutation x = %v, want 99", v)
	}
}

func TestSetWritesAndReturnsTheStoredValue(t *testing.T) {
	r, s := newScene()
	v, err := r.Set("world/player/x", "120.5")
	if err != nil {
		t.Fatal(err)
	}
	if v != 120.5 || s.x != 120.5 {
		t.Fatalf("stored %v / scene %v, want 120.5", v, s.x)
	}
}

func TestSetRejectsATypoInsteadOfWritingZero(t *testing.T) {
	r, s := newScene()
	_, err := r.Set("world/player/x", "abc")
	if err == nil {
		t.Fatal("a non-number was accepted")
	}
	if !strings.Contains(err.Error(), "not a number") || !strings.Contains(err.Error(), "world/player/x") {
		t.Fatalf("error should name the path and the type: %v", err)
	}
	if s.x != 12 {
		t.Fatalf("a failed set changed the value: %v", s.x)
	}
}

func TestSetRejectsOutOfRangeAndNamesTheBounds(t *testing.T) {
	r, s := newScene()
	_, err := r.Set("world/player/x", "5000")
	if err == nil {
		t.Fatal("an out-of-range value was accepted")
	}
	if !strings.Contains(err.Error(), "outside [0, 1600]") {
		t.Fatalf("bounds missing from %q", err)
	}
	if s.x != 12 {
		t.Fatalf("a rejected set changed the value: %v", s.x)
	}
}

func TestReadOnlyFieldRefusesTheWrite(t *testing.T) {
	r, _ := newScene()
	_, err := r.Set("world/player/frame", "8")
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only field: %v", err)
	}
}

func TestUnknownPathListsWhatExists(t *testing.T) {
	r, _ := newScene()
	_, err := r.Get("world/player/z")
	if err == nil {
		t.Fatal("unknown field was accepted")
	}
	if !strings.Contains(err.Error(), "has no field") || !strings.Contains(err.Error(), "x, y") {
		t.Fatalf("error should list the real fields: %v", err)
	}

	_, err = r.Get("world")
	if err == nil || !strings.Contains(err.Error(), "not an object/field path") {
		t.Fatalf("bare object path: %v", err)
	}
}

func TestUndoRestoresThePreviousValueInOrder(t *testing.T) {
	r, s := newScene()
	if _, err := r.Set("world/player/x", "100"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Set("world/player/x", "200"); err != nil {
		t.Fatal(err)
	}
	if r.UndoDepth() != 2 {
		t.Fatalf("undo depth = %d, want 2", r.UndoDepth())
	}
	path, ok, err := r.Undo()
	if err != nil || !ok || path != "world/player/x" {
		t.Fatalf("undo = %q %v %v", path, ok, err)
	}
	if s.x != 100 {
		t.Fatalf("after one undo x = %v, want 100", s.x)
	}
	if _, ok, _ := r.Undo(); !ok || s.x != 12 {
		t.Fatalf("after two undos x = %v, want 12", s.x)
	}
	if _, ok, _ := r.Undo(); ok {
		t.Fatal("undo reported a value with an empty stack")
	}
}

func TestCallPassesTheArgumentAndRuns(t *testing.T) {
	r, s := newScene()
	v, err := r.Call("world/anim", "teleport", "120")
	if err != nil {
		t.Fatal(err)
	}
	if v != 1 || s.teleports != 1 {
		t.Fatalf("teleport result %v, calls %d", v, s.teleports)
	}
}

func TestCallOnAnUnknownActionListsTheRealOnes(t *testing.T) {
	r, _ := newScene()
	_, err := r.Call("world/anim", "dance", "")
	if err == nil || !strings.Contains(err.Error(), "teleport") {
		t.Fatalf("unknown action: %v", err)
	}
	_, err = r.Call("world/nope", "x", "")
	if err == nil || !strings.Contains(err.Error(), "no object") {
		t.Fatalf("unknown object: %v", err)
	}
}

func TestTreeIsInDeclarationOrderWithValues(t *testing.T) {
	r, _ := newScene()
	raw := r.Tree()
	objs, ok := raw.([]ObjectInfo)
	if !ok {
		t.Fatalf("Tree returned %T", raw)
	}
	if len(objs) != 3 || objs[0].Path != "world/player" {
		t.Fatalf("order = %v", objs)
	}
	if len(objs[0].Fields) != 4 || objs[0].Fields[0].Name != "x" || objs[0].Fields[0].Value != 12.0 {
		t.Fatalf("fields = %v", objs[0].Fields)
	}
	if objs[0].Fields[3].ReadOnly != true {
		t.Error("frame should be read-only")
	}
	if len(objs[2].Actions) != 1 || objs[2].Actions[0].Name != "teleport" {
		t.Fatalf("actions = %v", objs[2].Actions)
	}
}

func TestPathsAreSortedAndComplete(t *testing.T) {
	r, _ := newScene()
	got := r.Paths()
	want := []string{
		"world/anim/clip", "world/camera/zoom",
		"world/player/frame", "world/player/grounded", "world/player/x", "world/player/y",
	}
	if len(got) != len(want) {
		t.Fatalf("paths = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("paths = %v, want %v", got, want)
		}
	}
}

func TestBoolParsingAcceptsWhatPeoplesType(t *testing.T) {
	r, s := newScene()
	for _, in := range []string{"false", "0", "off", "no", "FALSE"} {
		if _, err := r.Set("world/player/grounded", in); err != nil {
			t.Fatalf("%q rejected: %v", in, err)
		}
		if s.on {
			t.Fatalf("%q set the flag to true", in)
		}
	}
	if _, err := r.Set("world/player/grounded", "true"); err != nil || !s.on {
		t.Fatalf("true: %v / %v", err, s.on)
	}
}

func TestZeroRangeMeansUnbounded(t *testing.T) {
	s := 0.0
	r := New("t")
	r.Object("o", "").Num("v", "", func() float64 { return s }, func(v float64) { s = v }, 0, 0)
	if _, err := r.Set("o/v", "-999"); err != nil {
		t.Fatalf("unbounded field rejected a value: %v", err)
	}
}
