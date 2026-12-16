package dialogue

// The dialogue runner's contract: typewriter by rune, filtered choices, load-time
// errors that name the broken link, and a save that remembers scenes rather than
// characters.

import (
	"strings"
	"testing"

	"github.com/frank-515/fox-engine/pkg/script"
)

func testBook(t *testing.T) *Book {
	t.Helper()
	b, err := NewBook(
		Script{ID: "gate", Start: "open", Nodes: []Node{
			{ID: "open", Speaker: "狐狸", Text: "门是锁着的。", Next: "ask"},
			{ID: "ask", Speaker: "狐狸", Text: "要去找钥匙吗？", Choices: []Choice{
				{Text: "去找", Next: "yes"},
				{Text: "算了", Next: "no"},
				{Text: "（有钥匙时才有）", Next: "yes", When: &script.Cond{Flag: "hasKey"}},
			}},
			{ID: "yes", Text: "往北走。", Set: []script.Action{{Do: script.DoSet, Flag: "quest"}}},
			{ID: "no", Text: "那就先歇着。"},
		}},
	)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestStartOpensTheFirstNodeAndRevealsNothing(t *testing.T) {
	r := NewRunner(testBook(t), script.NewEnv(), nil)
	if err := r.Start("gate"); err != nil {
		t.Fatal(err)
	}
	if !r.Open() || r.NodeID() != "open" {
		t.Fatalf("open=%v node=%q, want open/open", r.Open(), r.NodeID())
	}
	if r.Text() != "" {
		t.Errorf("text = %q, want empty before any Reveal", r.Text())
	}
	if got := strings.Join(r.Seen(), ","); got != "gate" {
		t.Errorf("Seen = %q, want gate", got)
	}
}

// The typewriter counts runes: three Chinese characters are three steps, not nine
// bytes, and never half a character.
func TestTypewriterRevealsWholeRunes(t *testing.T) {
	r := NewRunner(testBook(t), script.NewEnv(), nil)
	r.SetCPS(10) // ten runes per second
	r.Start("gate")
	r.Reveal(0.1) // one rune
	if got := r.Text(); len([]rune(got)) != 1 {
		t.Fatalf("text = %q (%d runes), want 1", got, len([]rune(got)))
	}
	if !r.Typing() {
		t.Error("still typing after one rune of a longer line")
	}
	// A dt that would land mid-rune still yields whole runes.
	r.Reveal(0.05)
	if n := len([]rune(r.Text())); n != 1 && n != 2 {
		t.Errorf("revealed %d runes, want 1 or 2", n)
	}
	r.Skip()
	if r.Typing() || r.Text() != r.FullText() {
		t.Error("Skip did not show the whole node")
	}
}

func TestAdvanceFinishesTheLineThenMovesOn(t *testing.T) {
	r := NewRunner(testBook(t), script.NewEnv(), nil)
	r.Start("gate")
	r.Reveal(0.01) // barely started
	if err := r.Advance(); err != nil {
		t.Fatal(err)
	}
	if r.NodeID() != "open" || r.Typing() {
		t.Fatalf("first advance should finish the line: node=%q typing=%v", r.NodeID(), r.Typing())
	}
	if err := r.Advance(); err != nil {
		t.Fatal(err)
	}
	if r.NodeID() != "ask" {
		t.Fatalf("second advance should move to ask, got %q", r.NodeID())
	}
}

func TestChoicesAreFilteredBeforeNumbering(t *testing.T) {
	env := script.NewEnv()
	r := NewRunner(testBook(t), env, nil)
	r.Skip()
	r.Start("gate")
	r.Skip()
	r.Advance() // open -> ask
	r.Skip()
	cs := r.Choices() // without the key: two
	if len(cs) != 2 {
		t.Fatalf("choices = %+v, want 2 without the key", cs)
	}
	if cs[0].Text != "去找" || cs[1].Text != "算了" {
		t.Errorf("choice order changed: %+v", cs)
	}
	env.SetFlag("hasKey", true)
	if got := len(r.Choices()); got != 3 {
		t.Errorf("with the key: %d choices, want 3", got)
	}
}

func TestAdvanceWithAChoicePendingIsAnError(t *testing.T) {
	r := NewRunner(testBook(t), script.NewEnv(), nil)
	r.Start("gate")
	r.Skip()
	r.Advance() // open -> ask
	r.Skip()
	err := r.Advance()
	if err == nil || !strings.Contains(err.Error(), "waiting on a choice") {
		t.Fatalf("err = %v, want a waiting-on-choice error", err)
	}
}

func TestChooseFollowsTheBranchAndRunsItsSet(t *testing.T) {
	env := script.NewEnv()
	r := NewRunner(testBook(t), env, nil)
	r.Start("gate")
	r.Skip()
	r.Advance() // -> ask
	r.Skip()
	if err := r.Choose(0); err != nil { // 去找 -> yes
		t.Fatal(err)
	}
	if r.NodeID() != "yes" {
		t.Fatalf("node = %q, want yes", r.NodeID())
	}
	if !env.Flag("quest") {
		t.Error("the destination node's Set action did not run")
	}
	// yes has no Next: advancing closes the conversation.
	r.Skip()
	if err := r.Advance(); err != nil {
		t.Fatal(err)
	}
	if r.Open() {
		t.Error("the conversation stayed open at a node with no Next")
	}
}

func TestChooseOutOfRangeIsAnError(t *testing.T) {
	r := NewRunner(testBook(t), script.NewEnv(), nil)
	r.Start("gate")
	r.Skip()
	r.Advance()
	r.Skip()
	if err := r.Choose(9); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("err = %v, want out-of-range", err)
	}
	if err := r.Choose(-1); err == nil {
		t.Fatal("a negative index was accepted")
	}
}

// Choosing is not advancing: an index means the same thing whether the line has
// finished typing or not, because a frame timer must never change what a number
// selects.
func TestChooseDuringTypingStillChooses(t *testing.T) {
	r := NewRunner(testBook(t), script.NewEnv(), nil)
	r.Start("gate")
	r.Skip()
	r.Advance() // -> ask, typing
	if !r.Typing() {
		t.Fatal("expected the ask node to still be typing")
	}
	if err := r.Choose(0); err != nil {
		t.Fatal(err)
	}
	if r.NodeID() != "yes" {
		t.Fatalf("node = %q, want yes", r.NodeID())
	}
}

func TestSubstituteVarsAndLeavesUnknownAlone(t *testing.T) {
	env := script.NewEnv()
	env.SetText("player", "小狐狸")
	env.SetVar("coins", 7)
	env.SetFlag("hasKey", true)
	got := substitute("你好 {player}，你有 {coins} 枚，钥匙 {hasKey}，未知 {nope}", env)
	want := "你好 小狐狸，你有 7 枚，钥匙 yes，未知 {nope}"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNodeWithAFailingConditionIsSkipped(t *testing.T) {
	env := script.NewEnv()
	b, err := NewBook(Script{ID: "s", Start: "a", Nodes: []Node{
		{ID: "a", Text: "a", Next: "b"},
		{ID: "b", Text: "b", When: &script.Cond{Flag: "never"}, Next: "c"},
		{ID: "c", Text: "c"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	r := NewRunner(b, env, nil)
	r.Start("s")
	r.Skip()
	r.Advance() // a -> b fails its condition -> c
	if r.NodeID() != "c" {
		t.Fatalf("node = %q, want c (b skipped)", r.NodeID())
	}
}

func TestLoadRejectsDanglingLinks(t *testing.T) {
	_, err := LoadBook([]byte(`{"scripts":[{"id":"s","nodes":[{"id":"a","text":"x","next":"nowhere"}]}]}`))
	if err == nil || !strings.Contains(err.Error(), `goes to "nowhere"`) {
		t.Fatalf("err = %v, want a dangling-link error", err)
	}
	_, err = LoadBook([]byte(`{"scripts":[{"id":"s","start":"missing","nodes":[{"id":"a","text":"x"}]}]}`))
	if err == nil || !strings.Contains(err.Error(), "starts at") {
		t.Fatalf("err = %v, want a bad-start error", err)
	}
	_, err = LoadBook([]byte(`{"scripts":[{"id":"s","nodes":[{"id":"a","text":"x"},{"id":"a","text":"y"}]}]}`))
	if err == nil || !strings.Contains(err.Error(), "duplicate node") {
		t.Fatalf("err = %v, want a duplicate-node error", err)
	}
	_, err = LoadBook([]byte(`{"scripts":[{"id":"s","nodes":[{"id":"a","text":"x","colour":"red"}]}]}`))
	if err == nil {
		t.Fatal("an unknown field was accepted")
	}
}

func TestLoadSaveRoundTrip(t *testing.T) {
	raw := []byte(`{"scripts":[{"id":"s","start":"a","nodes":[
	  {"id":"a","speaker":"npc","text":"hi","choices":[{"text":"bye","next":"b"}]},
	  {"id":"b","text":"ok"}]}]}`)
	b, err := LoadBook(raw)
	if err != nil {
		t.Fatal(err)
	}
	back, err := SaveBook(b)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := LoadBook(back)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	sc, _ := b2.Script("s")
	if sc.Start != "a" || len(sc.Nodes) != 2 || len(sc.Nodes[0].Choices) != 1 {
		t.Fatalf("round trip lost data: %+v", sc)
	}
}

func TestSeenSurvivesAReplayViaMarkSeen(t *testing.T) {
	r := NewRunner(testBook(t), script.NewEnv(), nil)
	r.Start("gate")
	r.Close()
	ids := r.Seen()

	r2 := NewRunner(testBook(t), script.NewEnv(), nil)
	r2.MarkSeen(ids)
	if got := strings.Join(r2.Seen(), ","); got != "gate" {
		t.Errorf("Seen after MarkSeen = %q", got)
	}
}

func TestAdvanceBeforeStartIsHarmless(t *testing.T) {
	r := NewRunner(testBook(t), script.NewEnv(), nil)
	if err := r.Advance(); err != nil {
		t.Errorf("Advance with nothing open: %v", err)
	}
	if err := r.Choose(0); err == nil {
		t.Error("Choose with nothing open was accepted")
	}
}
