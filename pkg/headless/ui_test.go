package headless

import (
	"errors"
	"strings"
	"testing"
)

// uiFake is the frameFake plus a widget list: the optional Interactive half.
// It answers from a fixed layout and records what it was asked to do, so the
// protocol can be checked without a renderer.
type uiFake struct {
	*fake
	nodes []UINode
	// clicked records the last point, hovered the last hover point.
	clicked, hovered [2]float64
	// hit is what UIClick reports; empty means "nothing under the pointer".
	hit string
	// err, when set, is returned by every UI method.
	err error
	// hover is set once UIHover has been called; UINodes then marks the widget
	// under that point, the way a real scene does after its hover update.
	hover bool
}

func newUIFake() *uiFake { return &uiFake{fake: newFake()} }

func (f *uiFake) UINodes() []UINode {
	if f.err != nil {
		return nil
	}
	out := make([]UINode, len(f.nodes))
	copy(out, f.nodes)
	if f.hover {
		for i := range out {
			if out[i].Point(f.hovered[0], f.hovered[1]) {
				// Topmost wins: keep scanning, the later node overwrites.
				for j := range out {
					out[j].Hovered = false
				}
				out[i].Hovered = true
			}
		}
	}
	return out
}

func (f *uiFake) UIClick(x, y float64) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.clicked = [2]float64{x, y}
	return f.hit, nil
}

func (f *uiFake) UIHover(x, y float64) error {
	if f.err != nil {
		return f.err
	}
	f.hovered = [2]float64{x, y}
	f.hover = true
	return nil
}

func uiNodesFixture() []UINode {
	return []UINode{
		{Order: 0, Name: "panel", Kind: "panel", Rect: [4]float64{0, 0, 480, 270}, Enabled: true},
		{Order: 1, Name: "apply", Kind: "button", Rect: [4]float64{10, 10, 60, 16}, Text: "应用", Enabled: true, Focusable: true},
		{Order: 2, Name: "vol", Kind: "slider", Rect: [4]float64{10, 40, 120, 16}, Value: "80%", Enabled: true, Focusable: true, Focused: true},
	}
}

func TestUINodePoint(t *testing.T) {
	n := UINode{Rect: [4]float64{10, 20, 30, 40}}
	for _, c := range []struct {
		x, y float64
		want bool
	}{
		{10, 20, true}, {39, 59, true}, {40, 60, true}, {9, 20, false}, {10, 19, false}, {41, 20, false},
	} {
		if got := n.Point(c.x, c.y); got != c.want {
			t.Errorf("Point(%v,%v) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

func TestUIWithoutSupportIsAnError(t *testing.T) {
	rep := call(t, newFake(), Request{Cmd: "ui"})
	if rep.OK {
		t.Fatal("a world with no widgets must refuse, not invent an empty screen")
	}
	if !strings.Contains(rep.Error, "no UI layer") {
		t.Fatalf("error should say why: %q", rep.Error)
	}
}

func TestUIReportsWidgetsInDrawOrder(t *testing.T) {
	w := newUIFake()
	w.nodes = uiNodesFixture()

	rep := call(t, w, Request{Cmd: "ui"})
	if !rep.OK {
		t.Fatalf("ui failed: %s", rep.Error)
	}
	if rep.Count != 3 || len(rep.UI) != 3 {
		t.Fatalf("count=%d nodes=%d, want 3/3", rep.Count, len(rep.UI))
	}
	if rep.UI[2].Name != "vol" {
		t.Fatalf("last node is %q, want the topmost widget vol", rep.UI[2].Name)
	}
	if rep.Focused != "vol" {
		t.Fatalf("focused = %q, want vol", rep.Focused)
	}
}

func TestUILimitTruncatesButCountStaysWhole(t *testing.T) {
	w := newUIFake()
	w.nodes = uiNodesFixture()

	rep := call(t, w, Request{Cmd: "ui", Limit: 2})
	if !rep.OK {
		t.Fatalf("ui failed: %s", rep.Error)
	}
	if len(rep.UI) != 2 {
		t.Fatalf("limit 2 returned %d nodes", len(rep.UI))
	}
	if rep.Count != 3 {
		t.Fatalf("count should stay the whole list, got %d", rep.Count)
	}
}

func TestClickReportsTheWidgetAndStepsAFrame(t *testing.T) {
	w := newUIFake()
	w.nodes = uiNodesFixture()
	w.hit = "apply"

	rep := call(t, w, Request{Cmd: "click", X: 20, Y: 18})
	if !rep.OK {
		t.Fatalf("click failed: %s", rep.Error)
	}
	if rep.Hit != "apply" {
		t.Fatalf("hit = %q, want apply", rep.Hit)
	}
	if w.clicked != [2]float64{20, 18} {
		t.Fatalf("the world saw the click at %v", w.clicked)
	}
	if w.frames != 1 {
		t.Fatalf("a click must step one frame, world saw %d", w.frames)
	}
}

func TestClickCarriesTheWidgetValue(t *testing.T) {
	w := newUIFake()
	w.nodes = uiNodesFixture()
	w.hit = "vol"

	rep := call(t, w, Request{Cmd: "click", X: 20, Y: 48})
	if rep.HitValue != "80%" {
		t.Fatalf("hitValue = %q, want the slider's current value 80%%", rep.HitValue)
	}
	if rep.Focused != "vol" {
		t.Fatalf("focused = %q, want vol", rep.Focused)
	}
}

func TestClickOnNothingIsStillOK(t *testing.T) {
	w := newUIFake()
	w.nodes = uiNodesFixture()
	w.hit = ""

	rep := call(t, w, Request{Cmd: "click", X: 400, Y: 200})
	if !rep.OK {
		t.Fatalf("clicking empty space is not an error: %s", rep.Error)
	}
	if rep.Hit != "" || rep.HitValue != "" {
		t.Fatalf("empty click reported hit=%q value=%q", rep.Hit, rep.HitValue)
	}
	if w.frames != 1 {
		t.Fatal("even an empty click steps the frame it was delivered in")
	}
}

func TestClickErrorBecomesAFailedCommand(t *testing.T) {
	w := newUIFake()
	w.err = errors.New("scene is mid-rebuild")

	rep := call(t, w, Request{Cmd: "click", X: 1, Y: 2})
	if rep.OK {
		t.Fatal("a failing click must not report success")
	}
	if !strings.Contains(rep.Error, "mid-rebuild") {
		t.Fatalf("error lost the cause: %q", rep.Error)
	}
}

func TestHoverMovesThePointerAndStepsOnce(t *testing.T) {
	w := newUIFake()
	w.nodes = uiNodesFixture()

	rep := call(t, w, Request{Cmd: "hover", X: 30, Y: 50})
	if !rep.OK {
		t.Fatalf("hover failed: %s", rep.Error)
	}
	if w.hovered != [2]float64{30, 50} {
		t.Fatalf("the world saw the hover at %v", w.hovered)
	}
	if w.frames != 1 {
		t.Fatalf("hover steps one frame so the highlight is in the picture, world saw %d", w.frames)
	}
	// hover reports the widget under the pointer in Hit, the same field pick and
	// click use: one name for "what is there".
	if rep.Hit != "vol" {
		t.Fatalf("hover hit = %q, want the widget under the pointer (vol)", rep.Hit)
	}
}

func TestWidgetValueOfAnUnknownNameIsEmpty(t *testing.T) {
	s := &Session{World: func() *uiFake { f := newUIFake(); f.nodes = uiNodesFixture(); return f }()}
	if v := s.widgetValue(""); v != "" {
		t.Fatalf("empty name returned %q", v)
	}
	if v := s.widgetValue("nope"); v != "" {
		t.Fatalf("unknown name returned %q", v)
	}
	if v := s.widgetValue("apply"); v != "" {
		t.Fatalf("a button has no value, got %q", v)
	}
	if v := s.widgetValue("vol"); v != "80%" {
		t.Fatalf("vol = %q, want 80%%", v)
	}
}

func TestRunScriptClicksAndHovers(t *testing.T) {
	w := newUIFake()
	w.nodes = uiNodesFixture()
	w.hit = "apply"

	s := &Session{World: w}
	steps, err := s.runScript([]Request{
		{Cmd: "hover", X: 20, Y: 18},
		{Cmd: "click", X: 20, Y: 18},
		{Cmd: "step", N: 2},
	})
	if err != nil {
		t.Fatalf("script failed: %v", err)
	}
	if steps != 3 {
		t.Fatalf("steps = %d, want 3 (click 1 + step 2)", steps)
	}
	if w.hovered != [2]float64{20, 18} {
		t.Fatalf("hover in a script landed at %v", w.hovered)
	}
	if w.clicked != [2]float64{20, 18} {
		t.Fatalf("click in a script landed at %v", w.clicked)
	}
}

func TestRunScriptRejectsAnUnknownVerbByNamingTheAllowedOnes(t *testing.T) {
	s := &Session{World: newUIFake()}
	_, err := s.runScript([]Request{{Cmd: "teleport"}})
	if err == nil {
		t.Fatal("an unknown verb must be refused")
	}
	if !strings.Contains(err.Error(), "click") || !strings.Contains(err.Error(), "hover") {
		t.Fatalf("the error should list what is allowed: %v", err)
	}
}
