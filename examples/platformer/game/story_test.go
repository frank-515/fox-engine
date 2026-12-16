package game

// The content this game ships, checked without a window.
//
// These tests read the same embedded bytes the game reads. A typo in
// content/dialogue.json is a startup error (fine), but a story that loads and is
// unwalkable is worse: the owl asks a question whose answer goes nowhere, the key
// flag nobody sets, the wind that fires twice. So the graph is walked here, by the
// same runner the player drives, and every zone is fired by a probe rectangle.

import (
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/dialogue"
	"github.com/frank-515/fox-engine/pkg/script"
	"github.com/frank-515/fox-engine/pkg/trigger"
)

// storyEnv is the environment a fresh save gives the story, minus the file.
func storyEnv() *script.Env {
	env := script.NewEnv()
	env.SetText("player", "小狐狸")
	return env
}

// notes collects what handlers would have done, so a test can read the side
// effects of a zone or a dialogue instead of trusting that they happened.
type notes struct{ said, shook, spawned []string }

func (n *notes) handler() script.Handler {
	return script.HandlerFunc(func(a script.Action) error {
		switch a.Do {
		case script.DoSay, script.DoSfx:
			n.said = append(n.said, a.Text)
		case script.DoShake:
			n.shook = append(n.shook, "shake")
		case script.DoSpawn:
			n.spawned = append(n.spawned, a.Text)
		}
		return nil
	})
}

func loadBook(t *testing.T) *dialogue.Book {
	t.Helper()
	book, err := dialogue.LoadBook(dialogueJSON)
	if err != nil {
		t.Fatalf("content/dialogue.json does not load: %v", err)
	}
	return book
}

func TestDialogueContentLoads(t *testing.T) {
	book := loadBook(t)
	for _, id := range []string{"sign", "owl", "door", "cave_mouth"} {
		if _, ok := book.Script(id); !ok {
			t.Fatalf("script %q is missing from content/dialogue.json", id)
		}
	}
}

// Every script must end: walking "always take the first choice, else advance"
// has to close the conversation within a bounded number of keypresses. A loop is
// not a failure of the engine, it is a failure of this content, and it would be a
// player pressing E forever.
func TestEveryScriptTerminates(t *testing.T) {
	book := loadBook(t)
	for _, id := range book.IDs() {
		r := dialogue.NewRunner(book, storyEnv(), nil)
		if err := r.Start(id); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		steps := 0
		for r.Open() {
			r.Skip() // the typewriter is a timer, not a branch
			if r.AtChoice() {
				if err := r.Choose(0); err != nil {
					t.Fatalf("%s: choose: %v", id, err)
				}
			} else if err := r.Advance(); err != nil {
				t.Fatalf("%s: advance: %v", id, err)
			}
			if steps++; steps > 32 {
				t.Fatalf("%s does not close after 32 keypresses: a conversation with no end", id)
			}
		}
	}
}

// The owl's third option only exists once the key is in hand: that is the whole
// point of script conditions reaching dialogue, so it is asserted from both sides.
func TestOwlOffersTheKeyBranchOnlyWithTheKey(t *testing.T) {
	book := loadBook(t)

	walk := func(env *script.Env) []string {
		r := dialogue.NewRunner(book, env, nil)
		if err := r.Start("owl"); err != nil {
			t.Fatal(err)
		}
		r.Skip()
		if err := r.Advance(); err != nil { // hi -> ask
			t.Fatal(err)
		}
		r.Skip()
		if !r.AtChoice() {
			t.Fatalf("the owl's second line should ask something, node=%q", r.NodeID())
		}
		var labels []string
		for _, c := range r.Choices() {
			labels = append(labels, c.Text)
		}
		return labels
	}

	without := walk(storyEnv())
	if len(without) != 2 {
		t.Fatalf("without the key the owl offers %d options, want 2: %v", len(without), without)
	}
	with := storyEnv()
	with.SetFlag("hasKey", true)
	if got := walk(with); len(got) != 3 {
		t.Fatalf("with the key the owl offers %d options, want 3: %v", len(got), got)
	}
}

// The saved "seen" list is what makes a second visit differ; it must survive the
// round trip through the book the game loads.
func TestSeenSurvivesTheLoadedBook(t *testing.T) {
	r := dialogue.NewRunner(loadBook(t), storyEnv(), nil)
	r.MarkSeen([]string{"sign/hi"})
	if got := r.Seen(); len(got) != 1 || got[0] != "sign/hi" {
		t.Fatalf("seen = %v, want [sign/hi] — a node marked seen is what a second visit reads", got)
	}
	// And it comes back sorted, so a save file does not churn when the map does.
	r.MarkSeen([]string{"owl/hi"})
	if got := r.Seen(); len(got) != 2 || got[0] != "owl/hi" || got[1] != "sign/hi" {
		t.Fatalf("seen = %v, want [owl/hi sign/hi]", got)
	}
}

func loadZones(t *testing.T) *trigger.Runner {
	t.Helper()
	zones, err := trigger.Load(zonesJSON)
	if err != nil {
		t.Fatalf("content/zones.json does not load: %v", err)
	}
	n := &notes{}
	r, err := trigger.New(storyEnv(), zones, n.handler())
	if err != nil {
		t.Fatalf("content/zones.json does not build: %v", err)
	}
	return r
}

// A once-zone is once per run, and the restart path is Forget — the same runner
// the level switch uses — not a new runner. That distinction is the one a player
// notices: the wind howls when you come back, and not while you stand in it.
func TestWindZoneFiresOnceAndAgainAfterForget(t *testing.T) {
	r := loadZones(t)
	in := core.R(560, 140, 90, 130) // exactly the wind zone

	// A Report is "what happened this step"; FiredZone is the set of zones that
	// have ever fired. A test that reads the set to ask "did it fire again?" would
	// pass on a step where nothing happened, so both are used for their meaning.
	if rep := r.Step(in); !hasZone(rep, "hills_wind") {
		t.Fatal("standing in the wind zone did not fire it")
	}
	if rep := r.Step(in); hasZone(rep, "hills_wind") {
		t.Fatal("a once zone fired twice while the player stood still")
	}
	// Leaving and coming back must not re-fire it either: the flag is forever.
	r.Step(core.R(0, 0, 1, 1))
	if rep := r.Step(in); hasZone(rep, "hills_wind") {
		t.Fatal("a once zone fired again after the player left and came back")
	}
	r.Forget()
	if rep := r.Step(in); !hasZone(rep, "hills_wind") {
		t.Fatal("after Forget the wind zone should fire again for a new level")
	}
}

func hasZone(rep trigger.Report, id string) bool {
	for _, f := range rep.Fired {
		if f.Zone == id {
			return true
		}
	}
	return false
}

// The cave's greeting is conditional: it only speaks to a player who has not met
// the owl. Both branches are content, so both are tested.
func TestCaveGreetingDependsOnTheOwl(t *testing.T) {
	cave := core.R(180, 160, 160, 110) // the cave_dark zone, in cave coordinates
	for _, met := range []bool{false, true} {
		env := storyEnv()
		env.SetFlag("metOwl", met)
		zones, err := trigger.Load(zonesJSON)
		if err != nil {
			t.Fatal(err)
		}
		n := &notes{}
		r, err := trigger.New(env, zones, n.handler())
		if err != nil {
			t.Fatal(err)
		}
		rep := r.Step(cave)
		if len(rep.Errors) != 0 {
			t.Fatalf("metOwl=%v: %v", met, rep.Errors)
		}
		// Ask about this zone by name: the hills' platform zone overlaps the same
		// pixels and speaks too, so "something was said" proves nothing.
		if got := hasZone(rep, "cave_dark"); got == met {
			t.Fatalf("cave_dark fired=%v with metOwl=%v; it should be the opposite", got, met)
		}
	}
}
