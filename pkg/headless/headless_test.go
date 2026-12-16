package headless

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// fake is a world with no graphics: it exercises the protocol, not Ebiten.
type fake struct {
	frames int
	steps  int
	down   map[string]bool
	panics bool
	resets int
	// downAtStep records, per frame, whether "jump" was down when the world was
	// stepped: the only way to prove a tap is visible to a polling input map.
	downAtStep []bool
}

func newFake() *fake { return &fake{down: map[string]bool{}} }

// frameFake is the fake plus a frame structure: a world that implements the
// optional Hierarchical half. The plain fake deliberately does not, so the
// "cannot describe its draw order" path stays covered.
type frameFake struct {
	*fake
	hier *Hierarchy
}

func newFrameFake() *frameFake { return &frameFake{fake: newFake()} }

func (f *frameFake) Hierarchy() (Hierarchy, error) {
	if f.hier == nil {
		return Hierarchy{}, errors.New("frameFake: no hierarchy set")
	}
	return *f.hier, nil
}

func (f *fake) Name() string { return "fake" }
func (f *fake) Step(float64) (int, error) {
	if f.panics {
		panic("world exploded")
	}
	f.frames++
	f.steps++
	f.downAtStep = append(f.downAtStep, f.down["jump"])
	return 1, nil
}
func (f *fake) Snapshot() (any, error) {
	return map[string]any{"frames": f.frames, "down": f.down}, nil
}
func (f *fake) Sprites() []Sprite {
	out := make([]Sprite, f.frames)
	for i := range out {
		out[i] = Sprite{Name: "s", Layer: i}
	}
	return out
}
func (f *fake) Size() (int, int) { return 64, 32 }

func (f *fake) Frame() (*ebiten.Image, error) { return nil, errors.New("no frame") }
func (f *fake) SetAction(name string, down bool) error {
	if name == "" {
		return errors.New("empty action")
	}
	f.down[name] = down
	return nil
}
func (f *fake) Actions() []string { return []string{"jump", "left", "right"} }
func (f *fake) Reset() error      { f.frames, f.steps, f.resets = 0, 0, f.resets+1; return nil }
func (f *fake) FrameNumber() int  { return f.frames }
func (f *fake) TotalSteps() int   { return f.steps }

// call runs one command through a fresh session and returns the reply.
//
// A session is stateful (a queued tap survives until the next step), so a test
// that mixes press and step uses one session for both; this one-shot helper is
// for commands that stand alone.
func call(t *testing.T, w World, req Request) Reply {
	t.Helper()
	return callIn(t, &Session{World: w}, req)
}

func callIn(t *testing.T, s *Session, req Request) Reply {
	t.Helper()
	rep, quit := s.handle(req)
	if quit {
		t.Fatalf("%s: unexpected quit", req.Cmd)
	}
	return rep
}

func TestStepRunsFramesAndReportsTotals(t *testing.T) {
	w := newFake()
	rep := call(t, w, Request{Cmd: "step", N: 7})
	if !rep.OK {
		t.Fatalf("step failed: %s", rep.Error)
	}
	if rep.Ran != 7 || rep.Frame != 7 || rep.Steps != 7 {
		t.Fatalf("expected 7 ran/frame/steps, got %d/%d/%d", rep.Ran, rep.Frame, rep.Steps)
	}
	if w.frames != 7 {
		t.Fatalf("world must advance 7 frames, got %d", w.frames)
	}
}

func TestStepDefaultsToOneFrame(t *testing.T) {
	w := newFake()
	rep := call(t, w, Request{Cmd: "step"})
	if !rep.OK || rep.Ran != 1 {
		t.Fatalf("bare step must run one frame, got %+v", rep)
	}
}

func TestStepRespectsMaxStep(t *testing.T) {
	w := newFake()
	s := &Session{World: w, MaxStep: 5}
	rep, _ := s.handle(Request{Cmd: "step", N: 6})
	if rep.OK || !strings.Contains(rep.Error, "MaxStep") {
		t.Fatalf("expected a MaxStep refusal, got %+v", rep)
	}
	if w.frames != 0 {
		t.Fatalf("a refused step must not advance the world, got %d frames", w.frames)
	}
}

func TestInputNeedsDown(t *testing.T) {
	w := newFake()
	rep := call(t, w, Request{Cmd: "input", Action: "jump"})
	if rep.OK || !strings.Contains(rep.Error, "down") {
		t.Fatalf("expected a down complaint, got %+v", rep)
	}
}

// A tap must own a frame: down and up between two samples is invisible to a
// polling input map, and "press jump" would silently do nothing.
func TestPressIsVisibleToTheNextStepOnly(t *testing.T) {
	w := newFake()
	s := &Session{World: w}
	callIn(t, s, Request{Cmd: "press", Action: "jump"})
	if w.down["jump"] {
		t.Fatal("a queued tap must not read as down before the step")
	}

	rep := callIn(t, s, Request{Cmd: "step", N: 3})
	if !rep.OK || rep.Ran != 3 {
		t.Fatalf("step failed: %+v", rep)
	}
	want := []bool{true, false, false}
	if len(w.downAtStep) != len(want) {
		t.Fatalf("expected %d frames, got %d", len(want), len(w.downAtStep))
	}
	for i, want := range want {
		if w.downAtStep[i] != want {
			t.Fatalf("frame %d: jump down = %v, want %v", i+1, w.downAtStep[i], want)
		}
	}
	if w.down["jump"] {
		t.Fatal("the tap must be released after its frame")
	}
}

func TestPressNeedsAnAction(t *testing.T) {
	rep := call(t, newFake(), Request{Cmd: "press"})
	if rep.OK {
		t.Fatal("press without an action must fail")
	}
}

func TestHoldPressesStepsAndReleases(t *testing.T) {
	w := newFake()
	rep := call(t, w, Request{Cmd: "hold", Action: "jump", N: 4})
	if !rep.OK || rep.Ran != 4 {
		t.Fatalf("hold failed: %+v", rep)
	}
	if w.down["jump"] {
		t.Fatal("hold must release the action afterwards, or the key sticks")
	}
}

func TestStateAndSpritesCarryTheWorld(t *testing.T) {
	w := newFake()
	call(t, w, Request{Cmd: "step", N: 3})

	state := call(t, w, Request{Cmd: "state"})
	if !state.OK || state.State == nil {
		t.Fatalf("state must return a snapshot: %+v", state)
	}

	all := call(t, w, Request{Cmd: "sprites"})
	if !all.OK || all.Count != 3 || len(all.Sprites) != 3 {
		t.Fatalf("expected 3 sprites, got %+v", all)
	}
	cut := call(t, w, Request{Cmd: "sprites", Limit: 2})
	if len(cut.Sprites) != 2 || cut.Count != 3 {
		t.Fatalf("limit must truncate but keep the real count, got %d of %d", len(cut.Sprites), cut.Count)
	}
}

func TestResetGoesBackToTheStart(t *testing.T) {
	w := newFake()
	call(t, w, Request{Cmd: "step", N: 5})
	rep := call(t, w, Request{Cmd: "reset"})
	if !rep.OK || rep.Frame != 0 {
		t.Fatalf("reset failed: %+v", rep)
	}
	if w.resets != 1 || w.frames != 0 {
		t.Fatalf("reset must reuse the world's own path, got %d resets / %d frames", w.resets, w.frames)
	}
}

func TestUnknownCommandSuggestsHello(t *testing.T) {
	rep := call(t, newFake(), Request{Cmd: "explode"})
	if rep.OK || !strings.Contains(rep.Error, "hello") {
		t.Fatalf("expected an unknown-command error pointing at hello, got %+v", rep)
	}
}

func TestFrameWithoutGraphicsFailsCleanly(t *testing.T) {
	rep := call(t, newFake(), Request{Cmd: "frame", Path: t.TempDir()})
	if rep.OK || !strings.Contains(rep.Error, "no frame") {
		t.Fatalf("expected the world's frame error, got %+v", rep)
	}
}

func TestPanicBecomesAFailedCommand(t *testing.T) {
	w := newFake()
	w.panics = true
	rep := call(t, w, Request{Cmd: "step"})
	if rep.OK || !strings.Contains(rep.Error, "panic") {
		t.Fatalf("a world panic must be reported, not raised, got %+v", rep)
	}
}

// The host must survive a garbage line: a harness that dies on a typo is worse
// than no harness.
func TestServeSkipsBadLinesAndStopsOnQuit(t *testing.T) {
	w := newFake()
	in := strings.NewReader("not json\n{\"id\":1,\"cmd\":\"step\",\"n\":2}\n{\"id\":2,\"cmd\":\"quit\"}\n{\"id\":3,\"cmd\":\"step\"}\n")
	var out strings.Builder
	if err := (&Session{World: w}).Serve(in, &out); err != nil {
		t.Fatalf("serve: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 replies (bad, step, quit), got %d: %v", len(lines), lines)
	}
	if !strings.Contains(lines[0], "bad request") {
		t.Fatalf("first reply must report the bad line: %s", lines[0])
	}
	if !strings.Contains(lines[1], `"ran":2`) {
		t.Fatalf("second reply must report the step: %s", lines[1])
	}
	if w.frames != 2 {
		t.Fatalf("quit must stop the loop before the trailing step, got %d frames", w.frames)
	}
}

// Client and Session over a pipe: the MCP server is a Client and the game host
// is a Session, so this is the real path minus the process boundary.
func TestClientRoundTripOverPipes(t *testing.T) {
	reqR, reqW := io.Pipe()
	repR, repW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- (&Session{World: newFake()}).Serve(reqR, repW) }()

	c := NewClient(repR, reqW)
	hello, err := c.Call(Request{Cmd: "hello"})
	if err != nil {
		t.Fatalf("hello: %v", err)
	}
	if !hello.OK || hello.Game != "fake" || len(hello.Actions) != 3 || len(hello.Commands) != len(Commands) {
		t.Fatalf("hello must describe the world: %+v", hello)
	}
	step, err := c.Call(Request{Cmd: "step", N: 3})
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if step.Ran != 3 || step.Frame != 3 {
		t.Fatalf("expected frame 3 after three steps, got %+v", step)
	}
	if _, err := c.Call(Request{Cmd: "quit"}); err != nil {
		t.Fatalf("quit: %v", err)
	}
	repW.Close()
	if err := <-done; err != nil {
		t.Fatalf("serve should end cleanly on quit, got %v", err)
	}
}
