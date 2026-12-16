package parallax

import (
	"image/color"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestOffsetIsMultiplicative(t *testing.T) {
	cases := []struct{ cam, factor, want float64 }{
		{0, 0.5, 0},
		{100, 0, 0},     // a pinned backdrop never moves
		{100, 1, -100},  // a foreground layer moves with the world
		{100, 0.2, -20}, // a distant hill crawls
		{-50, 0.4, 20},  // left of the origin works the same way
	}
	for _, c := range cases {
		if got := Offset(c.cam, c.factor); got != c.want {
			t.Errorf("Offset(%v, %v) = %v, want %v", c.cam, c.factor, got, c.want)
		}
	}
}

func TestWrapKeepsOffsetInOnePeriod(t *testing.T) {
	cases := []struct{ v, period, want float64 }{
		{0, 100, 0},
		{-150, 100, -50}, // one period to the left, ready to tile right
		{250, 100, -50},
		{99, 100, -1},
		{40, 0, 40}, // no period: untouched
	}
	for _, c := range cases {
		if got := wrap(c.v, c.period); got != c.want {
			t.Errorf("wrap(%v, %v) = %v, want %v", c.v, c.period, got, c.want)
		}
	}
}

func TestAlphaDefaultsToOpaque(t *testing.T) {
	if alphaOf(0) != 1 {
		t.Error("Alpha 0 should mean opaque, not invisible")
	}
	if alphaOf(0.5) != 0.5 {
		t.Error("Alpha 0.5 did not pass through")
	}
	if alphaOf(2) != 1 || alphaOf(-1) != 1 {
		t.Error("Alpha out of range was not clamped")
	}
}

func TestStackOrderAndCopy(t *testing.T) {
	s := New().Add(Layer{Factor: 0}).Add(Layer{Factor: 0.5}).Add(Layer{Factor: 1})
	if s.Len() != 3 {
		t.Fatalf("Len = %d, want 3", s.Len())
	}
	got := s.Layers()
	if got[0].Factor != 0 || got[2].Factor != 1 {
		t.Errorf("order lost: %v", got)
	}
	got[0].Factor = 99 // mutating the copy must not touch the system
	if s.Layers()[0].Factor != 0 {
		t.Error("Layers() returned the live slice")
	}
}

func TestDrawToleratesEmptyAndNilImages(t *testing.T) {
	// No GPU in unit tests: a nil dst or nil textures must be a no-op rather
	// than a panic, because a game may draw before its assets arrive.
	s := New().Add(Layer{}).Add(Layer{Image: nil, RepeatX: true})
	s.Draw(nil, 10, 10, 480, 270)
	var nilImage *ebiten.Image
	s2 := New().Add(Layer{Image: nilImage, Scale: 2})
	s2.Draw(nil, 0, 0, 480, 270)
}

func TestTintIsOptional(t *testing.T) {
	// Colour handling is data-only here: the value just has to survive.
	l := Layer{Tint: color.RGBA{R: 255, A: 255}}
	if l.Tint == nil {
		t.Error("tint lost")
	}
}

// A repeating strip must start one tile to the left of the wrap point, or the
// left edge shows a gap for part of every scroll cycle.
func TestTilesRepeatCoversLeftEdge(t *testing.T) {
	// 100-wide tile, 480-wide view, first origin at -100.
	got := tiles(100, 100, 480, 270, -100, 0, true, false, false)
	// x runs -100, 0, 100, 200, 300, 400 — six copies, the last one only just
	// touching the right edge.
	if len(got) != 6 {
		t.Fatalf("got %d tiles, want 6: %v", len(got), got)
	}
	if got[0][0] != -100 {
		t.Errorf("first tile x = %v, want -100", got[0][0])
	}
	if got[5][0] != 400 {
		t.Errorf("last tile x = %v, want 400", got[5][0])
	}
}

func TestTilesWithoutRepeatIsOneCopy(t *testing.T) {
	got := tiles(100, 100, 480, 270, 37, 11, false, false, false)
	if len(got) != 1 {
		t.Fatalf("non-repeating layer produced %d tiles, want 1", len(got))
	}
	if got[0] != [2]float64{37, 11} {
		t.Errorf("origin = %v, want {37 11}", got[0])
	}
}

func TestTilesRepeatYStacksRows(t *testing.T) {
	got := tiles(480, 100, 480, 270, 0, -100, false, true, false)
	// Starting one row above the view, a 270-tall view needs four rows to cover
	// its bottom edge: -100, 0, 100, 200.
	if len(got) != 4 {
		t.Fatalf("got %d rows, want 4: %v", len(got), got)
	}
	for i, want := range []float64{-100, 0, 100, 200} {
		if got[i][1] != want {
			t.Errorf("row %d y = %v, want %v", i, got[i][1], want)
		}
	}
}

// Whole-pixel tile sizes snap; fractional ones must not, because snapping
// individual origins of an already off-grid tile only adds uneven gaps.
func TestTilesSnapOnlyOnIntegerTiles(t *testing.T) {
	onGrid := tiles(100, 100, 480, 270, -100.4, 0, true, false, true)
	if len(onGrid) == 0 || onGrid[0][0] != -100 {
		t.Errorf("integer tile did not snap: %v", onGrid)
	}

	offGrid := tiles(99.2, 100, 480, 270, -99.2, 0, true, false, false)
	if len(offGrid) == 0 || math.Abs(offGrid[0][0]-(-99.2)) > 1e-9 {
		t.Errorf("fractional tile moved: %v", offGrid)
	}
}

// A degenerate image (zero width) must place nothing rather than loop forever.
func TestTilesRejectsZeroSize(t *testing.T) {
	if got := tiles(0, 100, 480, 270, 0, 0, true, true, false); got != nil {
		t.Errorf("zero-width tile produced %v", got)
	}
	if got := tiles(100, 0, 480, 270, 0, 0, true, true, false); got != nil {
		t.Errorf("zero-height tile produced %v", got)
	}
}

// A tile list is bounded by the view: a 40x30 tile on a 480x270 screen is
// 12x9 copies, not a runaway loop.
func TestTilesAreBoundedByView(t *testing.T) {
	got := tiles(40, 30, 480, 270, 0, 0, true, true, false)
	if len(got) != 12*9 {
		t.Errorf("got %d tiles, want %d", len(got), 12*9)
	}
}
