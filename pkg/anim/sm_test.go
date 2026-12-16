package anim

// The state machine's contract, stated as tests: what a transition waits for,
// which arrow wins when two are ready, what a trigger does after it fires, and
// what a blend tree does at the middle of a triangle.
//
// The tests are written against the behaviour a person can see on screen — "the
// fox is running two frames after speed crosses the threshold" — rather than
// against the fields, so a rewrite of the internals that keeps the behaviour keeps
// the tests.

import (
	"encoding/json"
	"image"
	"testing"
)

// testSet is three clips of four frames each: enough to tell a frame number apart.
func fsmSet() *Set {
	s := NewSet()
	for _, name := range []string{"idle", "run", "jump", "fall", "hurt", "walk", "sprint"} {
		var frames []image.Rectangle
		for i := 0; i < 4; i++ {
			frames = append(frames, image.Rect(i*16, 0, i*16+16, 16))
		}
		s.Add(Clip{Name: name, Frames: frames, FPS: 12, Loop: true})
	}
	// hurt is one-shot so an exit time has something to finish.
	s.Add(Clip{Name: "hurt1", Frames: []image.Rectangle{image.Rect(0, 0, 16, 16)}, FPS: 4})
	return s
}

// locomotion is the smallest machine that has the shape of the real one: two
// ground states and the arrow between them.
func locomotion() *FSM {
	return &FSM{
		Start: "idle",
		Params: []ParamDef{
			{Name: "speed", Kind: "float"},
			{Name: "hurt", Kind: "trigger"},
		},
		Nodes: []NodeDef{
			{Name: "idle", Clip: "idle"},
			{Name: "run", Clip: "run"},
			{Name: "hurt", Clip: "hurt1"},
		},
		Transitions: []TransitionSpec{
			{From: "*", To: "hurt", When: []Cond{{Param: "hurt"}}, Interrupt: true},
			{From: "hurt", To: "idle", ExitTime: 0.5},
			{From: "idle", To: "run", When: []Cond{{Param: "speed", Op: ">", Value: 0.1}}},
			{From: "run", To: "idle", When: []Cond{{Param: "speed", Op: "<=", Value: 0.1}}},
		},
	}
}

func newTestMachine(t *testing.T, f *FSM) *Machine {
	t.Helper()
	m, err := NewMachine(fsmSet(), f)
	if err != nil {
		t.Fatalf("NewMachine: %v", err)
	}
	return m
}

// R4-1: a parameter crossing the threshold switches on the next update, not the
// same one.
func TestMachineSwitchesOnParameterChange(t *testing.T) {
	m := newTestMachine(t, locomotion())
	if got := m.State(); got != "idle" {
		t.Fatalf("start state = %q, want idle", got)
	}
	if err := m.SetFloat("speed", 120); err != nil {
		t.Fatal(err)
	}
	m.Update(1.0 / 60)
	if got := m.State(); got != "run" {
		t.Fatalf("after speed=120 and one tick, state = %q, want run", got)
	}
	if err := m.SetFloat("speed", 0); err != nil {
		t.Fatal(err)
	}
	m.Update(1.0 / 60)
	if got := m.State(); got != "idle" {
		t.Fatalf("after speed=0 and one tick, state = %q, want idle", got)
	}
}

// R4-1: an exit time holds the source state until its clip has played far enough.
func TestMachineWaitsForExitTime(t *testing.T) {
	f := &FSM{
		Start:  "a",
		Nodes:  []NodeDef{{Name: "a", Clip: "run"}, {Name: "b", Clip: "idle"}},
		Params: nil,
		// run is 4 frames at 12 fps = 0.333s; 0.9 of it is 0.30s.
		Transitions: []TransitionSpec{{From: "a", To: "b", ExitTime: 0.9}},
	}
	m := newTestMachine(t, f)
	m.Update(0.1)
	if got := m.State(); got != "a" {
		t.Fatalf("after 0.1s state = %q, want a (exit time not reached)", got)
	}
	// The clip loops, so its own clock wraps; the machine's progress check uses
	// the position inside the clip, which is what an exit time means.
	for i := 0; i < 40 && m.State() == "a"; i++ {
		m.Update(0.01)
	}
	if got := m.State(); got != "b" {
		t.Fatalf("after 0.4s+ state = %q, want b", got)
	}
}

// R4-1: Interrupt ignores the exit time. Death does not wait for the walk cycle.
func TestMachineInterruptSkipsExitTime(t *testing.T) {
	f := &FSM{
		Start: "a",
		Params: []ParamDef{
			{Name: "die", Kind: "trigger"},
		},
		Nodes: []NodeDef{{Name: "a", Clip: "run"}, {Name: "b", Clip: "idle"}},
		Transitions: []TransitionSpec{
			{From: "*", To: "b", When: []Cond{{Param: "die"}}, ExitTime: 0.99, Interrupt: true},
		},
	}
	m := newTestMachine(t, f)
	if err := m.Fire("die"); err != nil {
		t.Fatal(err)
	}
	m.Update(1.0 / 60)
	if got := m.State(); got != "b" {
		t.Fatalf("interrupt transition did not fire: state = %q", got)
	}
}

// R4-2: two arrows ready in one tick take the one written first.
func TestMachineTakesFirstReadyTransition(t *testing.T) {
	f := &FSM{
		Start: "idle",
		Params: []ParamDef{
			{Name: "speed", Kind: "float"},
		},
		Nodes: []NodeDef{
			{Name: "idle", Clip: "idle"},
			{Name: "run", Clip: "run"},
			{Name: "walk", Clip: "walk"},
		},
		Transitions: []TransitionSpec{
			{From: "idle", To: "walk", When: []Cond{{Param: "speed", Op: ">", Value: 0}}},
			{From: "idle", To: "run", When: []Cond{{Param: "speed", Op: ">", Value: 0}}},
		},
	}
	m := newTestMachine(t, f)
	if err := m.SetFloat("speed", 5); err != nil {
		t.Fatal(err)
	}
	m.Update(1.0 / 60)
	if got := m.State(); got != "walk" {
		t.Fatalf("state = %q, want walk (the first arrow in the list)", got)
	}
}

// R4-2: a trigger is spent by the arrow that used it.
func TestTriggerIsConsumedOnce(t *testing.T) {
	m := newTestMachine(t, locomotion())
	p := m.Params()
	if err := m.Fire("hurt"); err != nil {
		t.Fatal(err)
	}
	if !p.Pending("hurt") {
		t.Fatal("trigger not pending after Fire")
	}
	m.Update(1.0 / 60)
	if got := m.State(); got != "hurt" {
		t.Fatalf("state = %q, want hurt", got)
	}
	if p.Pending("hurt") {
		t.Fatal("trigger still pending after the transition used it")
	}
	// The machine leaves hurt when its one-frame clip has played, and must not
	// bounce straight back in: the trigger is gone.
	for i := 0; i < 120; i++ {
		m.Update(1.0 / 30)
		if m.State() == "hurt" && i > 2 {
			t.Fatalf("re-entered hurt at step %d with no new trigger", i)
		}
	}
	if got := m.State(); got != "idle" {
		t.Fatalf("state = %q after the flinch, want idle", got)
	}
}

// R4-2: a trigger that a losing transition tested survives for the winner.
//
// This is the ordering bug the design is built around: evaluating conditions must
// not mutate them, or the second arrow on "hurt" would never see it.
func TestLosingTransitionDoesNotEatTheTrigger(t *testing.T) {
	f := &FSM{
		Start: "idle",
		Params: []ParamDef{
			{Name: "hurt", Kind: "trigger"},
			{Name: "armed", Kind: "bool"},
		},
		Nodes: []NodeDef{
			{Name: "idle", Clip: "idle"},
			{Name: "hurt", Clip: "hurt1"},
		},
		Transitions: []TransitionSpec{
			// Wants hurt AND armed; armed is false, so this loses.
			{From: "*", To: "idle", When: []Cond{{Param: "hurt"}, {Param: "armed"}}, Interrupt: true},
			// Wants only hurt, and must still find it set.
			{From: "*", To: "hurt", When: []Cond{{Param: "hurt"}}, Interrupt: true},
		},
	}
	m := newTestMachine(t, f)
	if err := m.Fire("hurt"); err != nil {
		t.Fatal(err)
	}
	m.Update(1.0 / 60)
	if got := m.State(); got != "hurt" {
		t.Fatalf("state = %q, want hurt (the losing arrow ate the trigger?)", got)
	}
}

// R4-3: a transition with a duration mixes two states, and the weights sum to 1.
func TestFadeProducesTwoWeightedSamples(t *testing.T) {
	f := &FSM{
		Start:  "idle",
		Params: []ParamDef{{Name: "speed", Kind: "float"}},
		Nodes:  []NodeDef{{Name: "idle", Clip: "idle"}, {Name: "run", Clip: "run"}},
		Transitions: []TransitionSpec{
			{From: "idle", To: "run", When: []Cond{{Param: "speed", Op: ">", Value: 0}}, Duration: 0.2},
		},
	}
	m := newTestMachine(t, f)
	if err := m.SetFloat("speed", 1); err != nil {
		t.Fatal(err)
	}
	m.Update(0.01) // takes the arrow, fade starts
	m.Update(0.05) // a quarter of the way through
	sm := m.Sample()
	if len(sm) != 2 {
		t.Fatalf("during a fade Sample returned %d samples, want 2: %+v", len(sm), sm)
	}
	if !m.Fading() {
		t.Fatal("Fading false during the fade")
	}
	total := 0.0
	for _, s := range sm {
		total += s.Weight
	}
	if total < 0.99 || total > 1.01 {
		t.Fatalf("weights sum to %v, want 1", total)
	}
	if p := m.FadeProgress(); p <= 0 || p >= 1 {
		t.Fatalf("FadeProgress = %v, want strictly between 0 and 1", p)
	}
	// After the fade only the incoming state is drawn.
	m.Update(0.3)
	if m.Fading() {
		t.Fatal("still fading after the duration elapsed")
	}
	if sm := m.Sample(); len(sm) != 1 || sm[0].Clip != "run" {
		t.Fatalf("after the fade Sample = %+v, want only run", sm)
	}
}

// R4-1: an event on a frame fires once, and a clip switched away from does not
// fire its events afterwards.
func TestEventsFireOnceAcrossTransitions(t *testing.T) {
	set := NewSet()
	run := Clip{Name: "run", Frames: []image.Rectangle{{}, {}, {}, {}}, FPS: 12, Loop: true}
	run.At(1, "step")
	set.Add(run)
	set.Add(Clip{Name: "idle", Frames: []image.Rectangle{{}}, FPS: 4, Loop: true})

	f := &FSM{
		Start:  "run",
		Params: []ParamDef{{Name: "stop", Kind: "bool"}},
		Nodes:  []NodeDef{{Name: "run", Clip: "run"}, {Name: "idle", Clip: "idle"}},
		Transitions: []TransitionSpec{
			{From: "run", To: "idle", When: []Cond{{Param: "stop"}}, Duration: 0.1},
		},
	}
	m, err := NewMachine(set, f)
	if err != nil {
		t.Fatal(err)
	}
	// One full cycle at 12fps is 0.333s; step in 1/60ths and count steps.
	steps := 0
	for i := 0; i < 21; i++ { // 0.35s
		for _, ev := range m.Update(1.0 / 60) {
			if ev.Name == "step" {
				steps++
			}
		}
	}
	if steps != 1 {
		t.Fatalf("one kinematic cycle fired %d step events, want 1", steps)
	}
	// Leave the clip and keep stepping: the running clip is faded out and must be
	// silent from then on.
	if err := m.SetBool("stop", true); err != nil {
		t.Fatal(err)
	}
	m.Update(1.0 / 60)
	after := 0
	for i := 0; i < 60; i++ {
		for _, ev := range m.Update(1.0 / 60) {
			if ev.Name == "step" {
				after++
			}
		}
	}
	if after != 0 {
		t.Fatalf("%d step events fired after switching away from run", after)
	}
}

// R4-5: a definition loads from JSON, and a broken one is refused with a message
// that names the problem.
func TestLoadFSMRejectsBadFiles(t *testing.T) {
	good := `{"start":"idle","nodes":[{"name":"idle","clip":"idle"}],"transitions":[]}`
	if _, err := LoadFSM([]byte(good)); err != nil {
		t.Fatalf("LoadFSM(good) = %v", err)
	}
	cases := map[string]string{
		"unknown field": `{"start":"idle","nodes":[{"name":"idle","clip":"idle"}],"extra":1}`,
		"no start":      `{"nodes":[{"name":"idle","clip":"idle"}]}`,
		"bad target":    `{"start":"idle","nodes":[{"name":"idle","clip":"idle"}],"transitions":[{"to":"gone"}]}`,
		"bad param":     `{"start":"idle","nodes":[{"name":"idle","clip":"idle"}],"transitions":[{"to":"idle","when":[{"param":"nope","op":">","value":1}]}]}`,
		"float no op":   `{"start":"idle","params":[{"name":"s","kind":"float"}],"nodes":[{"name":"idle","clip":"idle"}],"transitions":[{"to":"idle","when":[{"param":"s"}]}]}`,
	}
	for name, body := range cases {
		if _, err := LoadFSM([]byte(body)); err == nil {
			t.Errorf("%s: LoadFSM accepted it", name)
		}
	}
}

// R4-5: Reload keeps the running state when it still exists and carries values
// across; a bad definition changes nothing.
func TestReloadKeepsStateAndRefusesBadInput(t *testing.T) {
	m := newTestMachine(t, locomotion())
	if err := m.SetFloat("speed", 500); err != nil {
		t.Fatal(err)
	}
	m.Update(1.0 / 60)
	if got := m.State(); got != "run" {
		t.Fatalf("state = %q, want run", got)
	}

	// A new definition that still has "run" but adds a node.
	f := locomotion()
	f.Nodes = append(f.Nodes, NodeDef{Name: "sprint", Clip: "sprint"})
	if err := m.Reload(f); err != nil {
		t.Fatalf("Reload = %v", err)
	}
	if got := m.State(); got != "run" {
		t.Fatalf("after reload state = %q, want run (kept)", got)
	}
	if v, _ := m.Params().Float("speed"); v != 500 {
		t.Fatalf("speed after reload = %v, want 500 (carried across)", v)
	}
	if len(m.NodeNames()) != 4 {
		t.Fatalf("nodes after reload = %v, want 4", m.NodeNames())
	}

	// A definition that drops the running state falls back to its start.
	f2 := &FSM{
		Start:  "idle",
		Params: f.Params,
		Nodes:  []NodeDef{{Name: "idle", Clip: "idle"}},
	}
	if err := m.Reload(f2); err != nil {
		t.Fatalf("Reload = %v", err)
	}
	if got := m.State(); got != "idle" {
		t.Fatalf("after dropping run, state = %q, want idle (the new start)", got)
	}

	// A broken definition is refused and the machine keeps running.
	before := m.State()
	bad := &FSM{Start: "nope", Nodes: []NodeDef{{Name: "idle", Clip: "idle"}}}
	if err := m.Reload(bad); err == nil {
		t.Fatal("Reload accepted a definition whose start node does not exist")
	}
	if got := m.State(); got != before {
		t.Fatalf("state changed to %q after a refused reload", got)
	}
}

// A definition whose node names a clip the set does not have is the one error
// Validate cannot see; NewMachine must refuse it rather than play nothing.
func TestMachineRefusesMissingClip(t *testing.T) {
	f := locomotion()
	f.Nodes = append(f.Nodes, NodeDef{Name: "ghost", Clip: "no-such-clip"})
	if _, err := NewMachine(fsmSet(), f); err == nil {
		t.Fatal("NewMachine accepted a node whose clip is not in the set")
	}
}

// SetAny is the text-protocol write path: one string per value, typed by the
// parameter's declared kind.
func TestSetAnyTypesByDeclaration(t *testing.T) {
	p := NewParams()
	for _, d := range []struct {
		name string
		kind ParamKind
	}{{"f", ParamFloat}, {"b", ParamBool}, {"t", ParamTrigger}} {
		if err := p.Declare(d.name, d.kind); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.SetAny("f", "12.5"); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Float("f"); v != 12.5 {
		t.Fatalf("f = %v", v)
	}
	if err := p.SetAny("b", "true"); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Bool("b"); !v {
		t.Fatal("b = false, want true")
	}
	if err := p.SetAny("t", "fire"); err != nil {
		t.Fatal(err)
	}
	if !p.Consume("t") {
		t.Fatal("trigger not consumed after fire")
	}
	if err := p.SetAny("f", "abc"); err == nil {
		t.Fatal("a float accepted \"abc\"")
	}
	if err := p.SetAny("missing", "1"); err == nil {
		t.Fatal("an undeclared parameter was accepted")
	}
}

// Snapshot is what the headless reply and the MCP tool read: it must answer the
// four questions a caller has (state, params, sprites, recent arrows) without the
// caller knowing the machine's internals.
func TestSnapshotReportsStateAndArrows(t *testing.T) {
	m := newTestMachine(t, locomotion())
	if err := m.SetFloat("speed", 9); err != nil {
		t.Fatal(err)
	}
	m.Update(1.0 / 60)
	s := m.Snapshot()
	if s.State != "run" {
		t.Fatalf("snapshot state = %q", s.State)
	}
	if len(s.Params) != 2 {
		t.Fatalf("snapshot params = %+v, want 2", s.Params)
	}
	if len(s.Arrows) != 4 {
		t.Fatalf("snapshot arrows = %d, want 4", len(s.Arrows))
	}
	if len(s.History) != 1 || s.History[0].From != "idle" || s.History[0].To != "run" {
		t.Fatalf("history = %+v, want one idle->run", s.History)
	}
	if len(s.Samples) != 1 || s.Samples[0].Clip != "run" {
		t.Fatalf("samples = %+v, want one run", s.Samples)
	}
	// The snapshot must survive the wire it is sent on.
	if _, err := json.Marshal(s); err != nil {
		t.Fatalf("snapshot does not marshal: %v", err)
	}
}
