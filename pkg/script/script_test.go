package script

// Conditions, actions and the timeline: the vocabulary's own tests. Everything
// here is pure, so a "level" can be evaluated in a microsecond.

import (
	"errors"
	"strings"
	"testing"
)

func TestFlagsAndVarsDefaultToZero(t *testing.T) {
	var zero Env // the zero value must be usable
	if zero.Flag("seen") {
		t.Error("an unset flag read as true")
	}
	if zero.Var("hp") != 0 {
		t.Error("an unset var read as non-zero")
	}
	zero.SetFlag("seen", true)
	zero.AddVar("hp", 3)
	if !zero.Flag("seen") || zero.Var("hp") != 3 {
		t.Error("write-then-read failed on the zero value")
	}
}

func TestFlagsAreSortedForDumps(t *testing.T) {
	e := NewEnv()
	e.SetFlag("z", true)
	e.SetFlag("a", true)
	e.SetFlag("off", false)
	got := strings.Join(e.Flags(), ",")
	if got != "a,z" {
		t.Errorf("Flags = %q, want %q (sorted, true only)", got, "a,z")
	}
}

func TestCondNilIsTrue(t *testing.T) {
	var c *Cond
	if !c.True(NewEnv()) {
		t.Fatal("a nil condition must be true, so 'no condition' needs no special case")
	}
}

func TestCondFlagVarNotAll(t *testing.T) {
	e := NewEnv()
	e.SetFlag("key", true)
	e.SetVar("coins", 7)

	cases := []struct {
		name string
		c    *Cond
		want bool
	}{
		{"flag set", &Cond{Flag: "key"}, true},
		{"flag unset", &Cond{Flag: "door"}, false},
		{"var >", &Cond{Var: &Cmp{Var: "coins", Op: ">", Value: 5}}, true},
		{"var >=", &Cond{Var: &Cmp{Var: "coins", Op: ">=", Value: 7}}, true},
		{"var ==", &Cond{Var: &Cmp{Var: "coins", Op: "==", Value: 7}}, true},
		{"var !=", &Cond{Var: &Cmp{Var: "coins", Op: "!=", Value: 7}}, false},
		{"not", &Cond{Not: &Cond{Flag: "door"}}, true},
		{"all", &Cond{All: []Cond{{Flag: "key"}, {Var: &Cmp{Var: "coins", Op: ">", Value: 6}}}}, true},
		{"all with a false", &Cond{All: []Cond{{Flag: "key"}, {Flag: "door"}}}, false},
	}
	for _, c := range cases {
		if got := c.c.True(e); got != c.want {
			t.Errorf("%s: True = %v, want %v", c.name, got, c.want)
		}
	}
}

// A typo in an operator must be an error, not a condition that silently never
// holds — a trigger that never fires is the bug that costs an evening.
func TestUnknownOperatorIsAnError(t *testing.T) {
	_, err := (&Cond{Var: &Cmp{Var: "hp", Op: "=>", Value: 1}}).Eval(NewEnv())
	if err == nil || !strings.Contains(err.Error(), "unknown comparison") {
		t.Fatalf("err = %v, want an unknown-comparison error", err)
	}
}

func TestEngineOwnedActions(t *testing.T) {
	e := NewEnv()
	seq := []Action{
		{Do: DoSet, Flag: "gateOpen"},
		{Do: DoAdd, Var: "coins", Num: 2},
		{Do: DoAdd, Var: "coins", Num: 3},
		{Do: DoSetVar, Var: "hp", Num: 10},
		{Do: DoUnset, Flag: "gateOpen"},
	}
	for _, a := range seq {
		owned, err := a.Apply(e)
		if err != nil {
			t.Fatalf("%s: %v", a.Do, err)
		}
		if !owned {
			t.Fatalf("%s was not engine-owned", a.Do)
		}
	}
	if e.Flag("gateOpen") {
		t.Error("unset did not clear the flag")
	}
	if e.Var("coins") != 5 || e.Var("hp") != 10 {
		t.Errorf("coins=%v hp=%v, want 5 and 10", e.Var("coins"), e.Var("hp"))
	}
}

func TestUnknownActionIsAnError(t *testing.T) {
	if _, err := (Action{Do: "explode"}).Apply(NewEnv()); err == nil {
		t.Fatal("an unknown action was accepted")
	}
}

func TestGameActionsGoToTheHandler(t *testing.T) {
	var seen []string
	h := HandlerFunc(func(a Action) error {
		seen = append(seen, a.Do+":"+a.Text)
		return nil
	})
	err := ApplyAll(NewEnv(), []Action{
		{Do: DoSet, Flag: "x"},
		{Do: DoSay, Text: "intro"},
		{Do: DoSfx, Text: "door"},
	}, h)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, ",") != "say:intro,sfx:door" {
		t.Fatalf("handler saw %v", seen)
	}
}

func TestHandlerErrorNamesTheActionIndex(t *testing.T) {
	h := HandlerFunc(func(Action) error { return errors.New("no such script") })
	err := ApplyAll(NewEnv(), []Action{{Do: DoSet, Flag: "a"}, {Do: DoSay, Text: "intro"}}, h)
	if err == nil || !strings.Contains(err.Error(), "action 1 (say)") {
		t.Fatalf("err = %v, want the index and the action", err)
	}
}

func TestActionValidateCatchesMissingFields(t *testing.T) {
	bad := []Action{
		{Do: DoSet},
		{Do: DoAdd},
		{Do: DoSay},
		{Do: DoSpawn, Text: "spark"},
		{Do: DoGoto},
		{Do: "unknown"},
	}
	for i, a := range bad {
		if err := a.Validate("x"); err == nil {
			t.Errorf("case %d (%s) passed validation", i, a.Do)
		}
	}
	good := []Action{
		{Do: DoSet, Flag: "f"}, {Do: DoAdd, Var: "v", Num: 1},
		{Do: DoSay, Text: "s"}, {Do: DoSpawn, Text: "p", At: []float64{1, 2}},
		{Do: DoGoto, Text: "cave"}, {Do: DoSfx, Text: "s"}, {Do: DoShake},
	}
	for i, a := range good {
		if err := a.Validate("x"); err != nil {
			t.Errorf("case %d (%s): %v", i, a.Do, err)
		}
	}
}

func TestTimelineRunsStepsInOrderAfterTheirDelays(t *testing.T) {
	tl, err := NewTimeline([]Step{
		{After: 0, Then: []Action{{Do: DoSfx, Text: "thud"}}},
		{After: 0.5, Then: []Action{{Do: DoShake}}},
		{After: 0.5, Then: []Action{{Do: DoSay, Text: "gate"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	h := HandlerFunc(func(a Action) error {
		seen = append(seen, a.Do)
		return nil
	})
	env := NewEnv()
	// One tick at t=0: only the zero-delay step.
	if err := tl.Update(0, env, h); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, ",") != "sfx" {
		t.Fatalf("after t=0: %v", seen)
	}
	// Half a second later: both 0.5 steps, in declaration order, in one call.
	if err := tl.Update(0.5, env, h); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, ",") != "sfx,shake,say" {
		t.Fatalf("after t=0.5: %v", seen)
	}
	if !tl.Done() {
		t.Error("timeline not done after its last step")
	}
	// A done timeline runs nothing more.
	if err := tl.Update(10, env, h); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 3 {
		t.Errorf("a done timeline ran again: %v", seen)
	}
}

func TestTimelineRejectsNegativeDelay(t *testing.T) {
	if _, err := NewTimeline([]Step{{After: -1}}); err == nil {
		t.Fatal("negative delay accepted")
	}
}

func TestTimelineApplyErrorsAreNamed(t *testing.T) {
	tl, _ := NewTimeline([]Step{{Then: []Action{{Do: DoSay, Text: "x"}}}})
	err := tl.Update(0, NewEnv(), HandlerFunc(func(Action) error { return errors.New("boom") }))
	if err == nil || !strings.Contains(err.Error(), "timeline step 0") {
		t.Fatalf("err = %v, want the step named", err)
	}
}

func TestTimelineResetRewinds(t *testing.T) {
	tl, _ := NewTimeline([]Step{{Then: []Action{{Do: DoSet, Flag: "a"}}}})
	tl.Update(0, NewEnv(), nil)
	if !tl.Done() {
		t.Fatal("not done")
	}
	tl.Reset()
	if tl.Done() || tl.Index() != 0 {
		t.Error("Reset did not rewind")
	}
}
