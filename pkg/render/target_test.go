package render

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// A target that reallocates on every Resize leaks a screen per resize. Counting
// allocations is the assertion that can fail before the leak is visible in a
// profiler.
func TestTargetResizeOnlyWhenSizeChanges(t *testing.T) {
	tg := NewTarget(64, 32)
	if w, h := tg.Size(); w != 64 || h != 32 {
		t.Fatalf("size %dx%d", w, h)
	}
	base := tg.Allocs()
	for i := 0; i < 10; i++ {
		if tg.Resize(64, 32) {
			t.Fatal("resize to the same size reallocated")
		}
	}
	if got := tg.Allocs(); got != base {
		t.Fatalf("allocs grew on no-op resizes: %d -> %d", base, got)
	}
	if !tg.Resize(128, 64) {
		t.Fatal("resize to a new size did not reallocate")
	}
	if got := tg.Allocs(); got != base+1 {
		t.Fatalf("allocs after a real resize: %d, want %d", got, base+1)
	}
	if b := tg.Image().Bounds(); b.Dx() != 128 || b.Dy() != 64 {
		t.Fatalf("image bounds %v", b)
	}
	// A zero or negative size is clamped, never allocated as zero: an Ebiten
	// image of size 0 is an error, not an empty picture.
	tg.Resize(0, -5)
	if b := tg.Image().Bounds(); b.Dx() != 1 || b.Dy() != 1 {
		t.Fatalf("clamped size %v, want 1x1", b)
	}
}

// A chain in steady state allocates exactly two targets and then never again.
// This is the property that makes a per-frame post-process affordable.
func TestChainSteadyStateAllocations(t *testing.T) {
	src := ebiten.NewImage(40, 30)
	defer src.Deallocate()
	dst := ebiten.NewImage(40, 30)
	defer dst.Deallocate()

	c := Bloom(0.7, 1.5)
	defer c.Release()
	if len(c.Passes) == 0 {
		t.Fatal("Bloom returned an empty chain")
	}
	c.Apply(dst, src, 40, 30)
	first := c.Allocs()
	if first == 0 {
		t.Fatal("first Apply allocated no targets")
	}
	if c.Fails != 0 {
		t.Fatalf("a built-in pass failed: %d", c.Fails)
	}
	for i := 0; i < 5; i++ {
		c.Apply(dst, src, 40, 30)
	}
	if got := c.Allocs(); got != first {
		t.Fatalf("steady-state Apply allocated: %d -> %d after 6 frames", first, got)
	}
}

// A pass whose shader does not exist must not blank the frame: the chain keeps
// the last good image and reports the failure.
func TestChainKeepsGoingAfterABadPass(t *testing.T) {
	src := ebiten.NewImage(8, 8)
	defer src.Deallocate()
	dst := ebiten.NewImage(8, 8)
	defer dst.Deallocate()

	c := &Chain{}
	c.Add(Full("no_such_shader", nil)).Add(Full("vignette", nil))
	defer c.Release()
	c.Apply(dst, src, 8, 8)
	if c.Fails == 0 {
		t.Fatal("a missing shader was not reported")
	}
}
