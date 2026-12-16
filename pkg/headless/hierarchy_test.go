package headless

import (
	"strings"
	"testing"
)

func TestNodePoint(t *testing.T) {
	n := Node{Screen: [4]float64{10, 20, 30, 40}}
	cases := []struct {
		x, y float64
		want bool
	}{
		{10, 20, true},  // top-left corner is inside
		{40, 60, true},  // bottom-right corner is inside
		{25, 40, true},  // middle
		{9, 40, false},  // one pixel left
		{25, 61, false}, // one pixel below
	}
	for _, c := range cases {
		if got := n.Point(c.x, c.y); got != c.want {
			t.Errorf("Point(%v, %v) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

func TestGroupLayersSortsAndCounts(t *testing.T) {
	nodes := []Node{
		{Name: "sky", Layer: 400},
		{Name: "hill", Layer: 400, Culled: true},
		{Name: "tile", Layer: 10},
		{Name: "", Layer: 10}, // unnamed: counted, not listed
		{Name: "wire", Layer: 900},
	}
	layers := GroupLayers(nodes)
	if len(layers) != 3 {
		t.Fatalf("expected 3 layers, got %d: %+v", len(layers), layers)
	}
	wantOrder := []int{10, 400, 900}
	for i, want := range wantOrder {
		if layers[i].Layer != want {
			t.Fatalf("layer %d is %d, want %d (layers must read bottom to top)", i, layers[i].Layer, want)
		}
	}
	if layers[1].Sprites != 2 || layers[1].Drawn != 1 || layers[1].Culled != 1 {
		t.Fatalf("layer 400 counted wrong: %+v", layers[1])
	}
	if got := strings.Join(layers[1].Names, ","); got != "sky,hill" {
		t.Fatalf("layer 400 names = %q, want \"sky,hill\"", got)
	}
	if len(layers[0].Names) != 1 {
		t.Fatalf("unnamed nodes must not add empty names: %+v", layers[0])
	}
}

// worldWithHierarchy is the fake plus a frame structure.
func worldWithHierarchy() (*frameFake, []Node) {
	nodes := []Node{
		{Order: 0, Name: "bg", Layer: 400, Screen: [4]float64{0, 0, 480, 270}},
		{Order: 1, Name: "crate", Layer: 10, Screen: [4]float64{100, 100, 32, 32}},
		{Order: 2, Name: "fox", Layer: 10, Screen: [4]float64{110, 90, 16, 16}},
		{Order: 3, Name: "far", Layer: 10, Screen: [4]float64{900, 100, 16, 16}, Culled: true},
	}
	return newFrameFake(), nodes
}

func TestHierarchyReportsLayersAndNodes(t *testing.T) {
	w, nodes := worldWithHierarchy()
	w.hier = &Hierarchy{Nodes: nodes, Sprites: len(nodes), Drawn: 3, Culled: 1, Frame: 7}

	rep := call(t, w, Request{Cmd: "hierarchy"})
	if !rep.OK {
		t.Fatalf("hierarchy failed: %s", rep.Error)
	}
	if rep.Hierarchy == nil {
		t.Fatal("reply carries no hierarchy")
	}
	if len(rep.Hierarchy.Nodes) != 4 || rep.Count != 4 {
		t.Fatalf("expected 4 nodes, got %d (count %d)", len(rep.Hierarchy.Nodes), rep.Count)
	}
	if len(rep.Hierarchy.Layers) != 2 {
		t.Fatalf("expected 2 layers, got %+v", rep.Hierarchy.Layers)
	}
	if rep.Hierarchy.Layers[0].Layer != 10 {
		t.Fatalf("layers must be bottom-up, got %+v", rep.Hierarchy.Layers)
	}
}

func TestHierarchyWithoutSupportIsAnError(t *testing.T) {
	rep := call(t, newFake(), Request{Cmd: "hierarchy"})
	if rep.OK {
		t.Fatal("a world that cannot describe its draw order must refuse, not invent one")
	}
	if !strings.Contains(rep.Error, "cannot describe") {
		t.Fatalf("error should say why: %q", rep.Error)
	}
}

func TestPickReturnsTopmostFirstAndSkipsCulled(t *testing.T) {
	w, nodes := worldWithHierarchy()
	w.hier = &Hierarchy{Nodes: nodes}

	// (112, 100) is inside the bg, the crate and the fox; the fox was painted last.
	rep := call(t, w, Request{Cmd: "pick", X: 112, Y: 100})
	if !rep.OK {
		t.Fatalf("pick failed: %s", rep.Error)
	}
	var names []string
	for _, n := range rep.Hits {
		names = append(names, n.Name)
	}
	if got := strings.Join(names, ","); got != "fox,crate,bg" {
		t.Fatalf("hits = %q, want \"fox,crate,bg\"", got)
	}
	if rep.Count != 3 {
		t.Fatalf("count = %d, want 3", rep.Count)
	}

	// The culled node would cover (900, 100) but was never drawn.
	rep = call(t, w, Request{Cmd: "pick", X: 905, Y: 105})
	if len(rep.Hits) != 0 {
		t.Fatalf("a culled node must not be pickable, got %+v", rep.Hits)
	}
}

func TestPickLimitTruncatesButCountStaysWhole(t *testing.T) {
	w, nodes := worldWithHierarchy()
	w.hier = &Hierarchy{Nodes: nodes}

	rep := call(t, w, Request{Cmd: "pick", X: 112, Y: 100, Limit: 1})
	if len(rep.Hits) != 1 || rep.Hits[0].Name != "fox" {
		t.Fatalf("limit 1 should return the topmost only, got %+v", rep.Hits)
	}
	if rep.Count != 3 {
		t.Fatalf("count must report the full hit count, got %d", rep.Count)
	}
}

func TestRunScriptAdvancesAndPresses(t *testing.T) {
	w := newFake()
	s := &Session{World: w}

	ran, err := s.runScript([]Request{
		{Cmd: "step", N: 3},
		{Cmd: "press", Action: "jump"},
		{Cmd: "step", N: 2},
		{Cmd: "hold", Action: "fire", N: 2},
	})
	if err != nil {
		t.Fatalf("script failed: %v", err)
	}
	if ran != 7 {
		t.Fatalf("ran = %d fixed steps, want 7", ran)
	}
	if w.frames != 7 {
		t.Fatalf("world saw %d frames, want 7", w.frames)
	}
	// Frame 4 is the tap (1-based: frames 1-3 plain, 4 tap, 5 plain, 6-7 hold).
	want := []bool{false, false, false, true, false, false, false}
	if len(w.downAtStep) != len(want) {
		t.Fatalf("recorded %d frames, want %d", len(w.downAtStep), len(want))
	}
	for i, want := range want {
		if w.downAtStep[i] != want && i == 3 { // only "jump" is recorded per frame
			t.Fatalf("frame %d: jump down = %v, want %v", i+1, w.downAtStep[i], want)
		}
	}
	if w.down["fire"] {
		t.Fatal("hold must release the action when it finishes")
	}
}

func TestRunScriptRejectsUnsafeVerbs(t *testing.T) {
	s := &Session{World: newFake()}
	if _, err := s.runScript([]Request{{Cmd: "quit"}}); err == nil {
		t.Fatal("a script must not be able to quit the host")
	}
	if _, err := s.runScript([]Request{{Cmd: "frame"}}); err == nil {
		t.Fatal("a script must not write frames; shot does that once, at the end")
	}
}

func TestClipValidate(t *testing.T) {
	c := Clip{X: 10, Y: 10, W: 40, H: 40}
	if err := c.Validate(480, 270); err != nil {
		t.Fatalf("a valid clip was rejected: %v", err)
	}
	if c.Scale != 1 {
		t.Fatalf("zero scale must default to 1, got %d", c.Scale)
	}
	for _, bad := range []Clip{
		{W: 0, H: 10},
		{X: -1, W: 10, H: 10},
		{X: 470, W: 20, H: 10},
		{Y: 260, W: 10, H: 20},
		{W: 10, H: 10, Scale: MaxClipScale + 1},
	} {
		if err := bad.Validate(480, 270); err == nil {
			t.Fatalf("clip %+v should have been rejected", bad)
		}
	}
}

func TestCropMagnifiesNearestNeighbour(t *testing.T) {
	src := newTestImage(4, 4)
	copy := crop(src, Clip{X: 1, Y: 1, W: 2, H: 2, Scale: 3})
	if b := copy.Bounds(); b.Dx() != 6 || b.Dy() != 6 {
		t.Fatalf("cropped size %dx%d, want 6x6", b.Dx(), b.Dy())
	}
	// Every 3x3 block must be one source pixel, not a blend.
	for y := 0; y < 6; y++ {
		for x := 0; x < 6; x++ {
			want := src.RGBAAt(1+x/3, 1+y/3)
			if got := copy.RGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}
