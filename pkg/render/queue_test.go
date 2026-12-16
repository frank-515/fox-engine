package render

import (
	"image"
	"math"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
)

// rect builds a source rectangle for the tests. Sprites are sized from Src when
// no image is set, which lets the draw-order and bounds tests run without a GPU.
func rect(w, h int) image.Rectangle { return image.Rect(0, 0, w, h) }

func TestQueueSortsByLayerThenY(t *testing.T) {
	q := &Queue{}
	// Pushed in a scrambled order on purpose; sortY values are the "feet" of
	// each object, so a bigger value must come later.
	q.Push(Sprite{Pos: core.V(0, 0), Layer: 0, SortY: 30})
	q.Push(Sprite{Pos: core.V(0, 0), Layer: -1, SortY: 99}) // ground decal
	q.Push(Sprite{Pos: core.V(0, 0), Layer: 0, SortY: 10})
	q.Push(Sprite{Pos: core.V(0, 0), Layer: 1, SortY: -50}) // overhead

	got := q.Sorted()
	want := []float64{99, 10, 30, -50}
	if len(got) != len(want) {
		t.Fatalf("got %d sprites, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].SortY != want[i] {
			t.Fatalf("draw order = %v, want %v", sortYs(got), want)
		}
	}
}

func TestQueueIsStableForEqualKeys(t *testing.T) {
	q := &Queue{}
	for i := 0; i < 50; i++ {
		q.Push(Sprite{SortY: 5, Pos: core.V(float64(i), 0)})
	}
	got := q.Sorted()
	for i := range got {
		if got[i].Pos.X != float64(i) {
			t.Fatalf("equal keys swapped at %d: %v", i, got[i].Pos.X)
		}
	}
}

func TestQueueResetKeepsCapacityAndClears(t *testing.T) {
	q := &Queue{}
	for i := 0; i < 10; i++ {
		q.Push(Sprite{SortY: float64(i)})
	}
	capBefore := cap(q.items)
	q.Reset()
	if q.Len() != 0 {
		t.Fatalf("Len after Reset = %d, want 0", q.Len())
	}
	if cap(q.items) != capBefore {
		t.Fatalf("Reset dropped the backing array: cap %d -> %d", capBefore, cap(q.items))
	}
}

func TestBoundsUsesOriginAndScale(t *testing.T) {
	s := Sprite{
		// No image: size comes from Src so the test needs no GPU.
		Src:    rect(16, 16),
		Pos:    core.V(100, 50),
		Origin: core.V(8, 16), // feet centre
		Scale:  core.V(2, 2),
	}
	got := s.Bounds()
	want := core.R(100-16, 50-32, 32, 32)
	if got != want {
		t.Fatalf("Bounds = %+v, want %+v", got, want)
	}
}

func TestBoundsHandlesFlip(t *testing.T) {
	s := Sprite{Src: rect(10, 10), Pos: core.V(0, 0), FlipX: true, FlipY: true}
	got := s.Bounds()
	want := core.R(-10, -10, 10, 10)
	if got != want {
		t.Fatalf("flipped Bounds = %+v, want %+v", got, want)
	}
}

func TestBoundsWrapsRotatedSprite(t *testing.T) {
	// A 10x10 quad rotated by 45 degrees covers a 14.14x14.14 box.
	s := Sprite{
		Src:      rect(10, 10),
		Pos:      core.V(0, 0),
		Origin:   core.V(5, 5),
		Rotation: math.Pi / 4,
	}
	got := s.Bounds()
	side := 10 * math.Sqrt2
	if math.Abs(got.W-side) > 1e-6 || math.Abs(got.H-side) > 1e-6 {
		t.Fatalf("rotated Bounds = %+v, want side %v", got, side)
	}
	if math.Abs(got.Center().X) > 1e-6 || math.Abs(got.Center().Y) > 1e-6 {
		t.Fatalf("rotation must keep the centre at the anchor, got %+v", got.Center())
	}
}

func TestSpriteWithoutImageIsSkipped(t *testing.T) {
	var s Sprite
	if s.texture() != nil {
		t.Fatal("a sprite with no image must have no texture")
	}
}

func sortYs(s []Sprite) []float64 {
	out := make([]float64, len(s))
	for i := range s {
		out[i] = s[i].SortY
	}
	return out
}

// TestSceneSortsFoxBetweenNearAndFarCrates locks in the demo's depth rule at
// the data level: the crate whose feet are lower on screen draws in front of
// the fox, the one whose feet are higher draws behind it, whatever order the
// game happened to push them in.
func TestSceneSortsFoxBetweenNearAndFarCrates(t *testing.T) {
	const foxY = 200.0

	q := &Queue{}
	// Pushed in game order: every crate, then the fox.
	q.Push(Sprite{Src: rect(12, 12), Pos: core.V(452, foxY-8), SortY: foxY - 8 + 12})   // behind
	q.Push(Sprite{Src: rect(12, 12), Pos: core.V(452, foxY+10), SortY: foxY + 10 + 12}) // in front
	q.Push(Sprite{Src: rect(16, 16), Pos: core.V(450, foxY), SortY: foxY + 16})         // the fox

	want := []float64{foxY + 4, foxY + 16, foxY + 22}
	got := q.Sorted()
	if len(got) != len(want) {
		t.Fatalf("got %d sprites, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].SortY != want[i] {
			t.Fatalf("draw order = %v, want %v", sortYs(got), want)
		}
	}
}

// BenchmarkQueueSort1300 measures the worst case the performance budget allows:
// 300 entities plus 1000 bullets in a single frame, all pushed then sorted.
func BenchmarkQueueSort1300(b *testing.B) {
	const n = 1300
	q := &Queue{}
	for i := 0; i < n; i++ {
		q.Push(Sprite{SortY: float64((i * 7919) % n)}) // shuffled on purpose
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q.items = q.items[:n]
		q.unsorted = true
		q.Sorted()
	}
}
