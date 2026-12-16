package trigger

import (
	"strings"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/script"
)

// recorder collects the game-owned actions a run produced.
type recorder struct {
	seen []string
	env  *script.Env
}

func (r *recorder) Do(a script.Action) error {
	r.seen = append(r.seen, a.Do+":"+a.Text)
	if a.Do == script.DoSay && r.env != nil {
		r.env.SetFlag("told:"+a.Text, true)
	}
	return nil
}

func zone(id string, x, y, w, h float64) Zone {
	return Zone{ID: id, Bounds: core.R(x, y, w, h)}
}

func TestEnterFiresOnceAndStayingDoesNotRefire(t *testing.T) {
	rec := &recorder{}
	z := zone("rug", 0, 0, 10, 10)
	z.Then = []script.Action{{Do: script.DoSet, Flag: "rug"}}
	r, err := New(script.NewEnv(), []Zone{z}, rec)
	if err != nil {
		t.Fatal(err)
	}

	outside := core.R(100, 100, 4, 4)
	inside := core.R(2, 2, 4, 4)

	if rep := r.Step(outside); len(rep.Fired) != 0 {
		t.Fatalf("fired while outside: %+v", rep.Fired)
	}
	if rep := r.Step(inside); len(rep.Fired) != 1 || rep.Fired[0].Zone != "rug" {
		t.Fatalf("first entry did not fire: %+v", rep)
	}
	if !r.Env().Flag("rug") {
		t.Error("the engine-owned set action did not run")
	}
	// Staying inside is not news.
	if rep := r.Step(inside); len(rep.Fired) != 0 {
		t.Fatalf("fired again while staying: %+v", rep.Fired)
	}
	// Leaving and coming back is a new entry: without Once, it fires again.
	r.Step(outside)
	if rep := r.Step(inside); len(rep.Fired) != 1 {
		t.Fatalf("second entry did not fire: %+v", rep)
	}
	if got := strings.Join(r.Inside(), ","); got != "rug" {
		t.Errorf("Inside = %q, want rug", got)
	}
}

func TestOnceFiresOnlyTheFirstTime(t *testing.T) {
	z := zone("door", 0, 0, 10, 10)
	z.Once = true
	r, _ := New(script.NewEnv(), []Zone{z}, nil)

	in, out := core.R(1, 1, 2, 2), core.R(50, 50, 2, 2)
	if rep := r.Step(in); len(rep.Fired) != 1 {
		t.Fatal("first entry did not fire")
	}
	r.Step(out)
	if rep := r.Step(in); len(rep.Fired) != 0 {
		t.Fatalf("a once zone fired twice: %+v", rep.Fired)
	}
	if got := strings.Join(r.FiredZone(), ","); got != "door" {
		t.Errorf("FiredZone = %q, want door", got)
	}
}

func TestConditionGatesTheZone(t *testing.T) {
	env := script.NewEnv()
	z := zone("gate", 0, 0, 10, 10)
	z.When = &script.Cond{Flag: "hasKey"}
	r, _ := New(env, []Zone{z}, nil)

	in := core.R(1, 1, 2, 2)
	if rep := r.Step(in); len(rep.Fired) != 0 {
		t.Fatal("fired without the key")
	}
	env.SetFlag("hasKey", true)
	// Still inside, so no new edge: the condition is checked on entry only.
	if rep := r.Step(in); len(rep.Fired) != 0 {
		t.Fatal("re-fired without a new entry")
	}
	r.Step(core.R(50, 50, 2, 2))
	if rep := r.Step(in); len(rep.Fired) != 1 {
		t.Fatal("did not fire once the condition held and the player re-entered")
	}
}

// The order of a frame's firings must not depend on how the zones were listed:
// a level editor that re-sorts its file must not change the game.
func TestZonesFireInIDOrderRegardlessOfDeclaration(t *testing.T) {
	zeta := zone("zeta", 0, 0, 100, 100)
	alpha := zone("alpha", 0, 0, 100, 100)
	mid := zone("mid", 0, 0, 100, 100)
	var order []string
	for _, z := range []*Zone{&zeta, &alpha, &mid} {
		z.Then = []script.Action{{Do: script.DoSay, Text: z.ID}}
	}
	r, err := New(script.NewEnv(), []Zone{zeta, alpha, mid}, script.HandlerFunc(
		func(a script.Action) error { order = append(order, a.Text); return nil }))
	if err != nil {
		t.Fatal(err)
	}
	r.Step(core.R(1, 1, 2, 2))
	if strings.Join(order, ",") != "alpha,mid,zeta" {
		t.Fatalf("fired %v, want id order", order)
	}
}

func TestDuplicateIDsAndEmptyRectsAreRejected(t *testing.T) {
	_, err := New(script.NewEnv(), []Zone{
		zone("a", 0, 0, 10, 10),
		zone("a", 20, 0, 10, 10),
		zone("b", 0, 0, 0, 0),
	}, nil)
	if err == nil {
		t.Fatal("bad table accepted")
	}
	msg := err.Error()
	for _, want := range []string{`duplicate zone id "a"`, `zone "b" has an empty rect`} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not mention %q", msg, want)
		}
	}
}

func TestActionsRunInOrderAndAHandlerErrorIsNamed(t *testing.T) {
	z := zone("booth", 0, 0, 10, 10)
	z.Then = []script.Action{{Do: script.DoSfx, Text: "ding"}, {Do: script.DoSay, Text: "hello"}}
	rec := &recorder{}
	r, _ := New(script.NewEnv(), []Zone{z}, rec)
	r.Step(core.R(1, 1, 2, 2))
	if strings.Join(rec.seen, ",") != "sfx:ding,say:hello" {
		t.Fatalf("handler saw %v", rec.seen)
	}

	z2 := zone("broken", 0, 0, 10, 10)
	z2.Then = []script.Action{{Do: script.DoSay, Text: "x"}}
	r2, _ := New(script.NewEnv(), []Zone{z2}, script.HandlerFunc(func(script.Action) error {
		return errBoom
	}))
	rep := r2.Step(core.R(1, 1, 2, 2))
	if len(rep.Errors) != 1 || !strings.Contains(rep.Errors[0], "zone broken") {
		t.Fatalf("errors = %v, want one naming the zone", rep.Errors)
	}
}

var errBoom = &boomError{}

type boomError struct{}

func (*boomError) Error() string { return "boom" }

func TestLoadRejectsUnknownFieldsAndBadJSON(t *testing.T) {
	if _, err := Load([]byte(`{"zones":[{"id":"a","rect":[0,0,1,1],"then":[],"colour":"red"}]}`)); err == nil {
		t.Error("an unknown field was accepted")
	}
	if _, err := Load([]byte(`{"zones":`)); err == nil {
		t.Error("broken JSON was accepted")
	}
	if _, err := Load([]byte(`{"zones":[{"rect":[0,0,1,1],"then":[]}]}`)); err == nil {
		t.Error("a zone without an id was accepted")
	}
}

func TestLoadSaveRoundTrip(t *testing.T) {
	data := []byte(`{"zones":[{"id":"gate","rect":[640,120,32,80],"once":true,
	  "when":{"flag":"hasKey"},
	  "then":[{"do":"say","text":"gate_open"},{"do":"set","flag":"gateOpen"}]}]}`)
	zones, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(zones) != 1 || zones[0].ID != "gate" || !zones[0].Once {
		t.Fatalf("decoded %+v", zones)
	}
	if zones[0].Bounds.X != 640 || zones[0].Bounds.W != 32 {
		t.Errorf("rect = %+v", zones[0].Bounds)
	}
	back, err := Save(zones)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Load(back)
	if err != nil {
		t.Fatalf("re-load: %v", err)
	}
	if len(again) != 1 || again[0].When == nil || len(again[0].Then) != 2 {
		t.Fatalf("round trip lost data: %+v", again)
	}
}

func TestForgetClearsEdgesButKeepsFlags(t *testing.T) {
	env := script.NewEnv()
	z := zone("a", 0, 0, 10, 10)
	z.Then = []script.Action{{Do: script.DoSet, Flag: "done"}}
	r, _ := New(env, []Zone{z}, nil)
	in := core.R(1, 1, 2, 2)
	r.Step(in)
	r.Forget()
	if len(r.Inside()) != 0 || len(r.FiredZone()) != 0 {
		t.Error("Forget left state behind")
	}
	if !env.Flag("done") {
		t.Error("Forget cleared the level's flags, which are its memory")
	}
	if rep := r.Step(in); len(rep.Fired) != 1 {
		t.Error("after Forget the zone did not fire again")
	}
}
