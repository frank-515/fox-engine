package render

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// The R5 budget: one full-screen pass on a 480x270 target, and the six-pass
// bloom that a light-weight demo actually runs. These measure command
// submission, not GPU time — Ebiten queues the work and returns — so the number
// to watch is not the nanoseconds but the ratio between one pass and six: if a
// chain starts costing more than its pass count, something is reallocating per
// frame, and that is the bug a benchmark catches before a profiler does.
func benchFrame(b *testing.B, chain *Chain) {
	src := ebiten.NewImage(480, 270)
	dst := ebiten.NewImage(480, 270)
	defer src.Deallocate()
	defer dst.Deallocate()
	// One warm-up apply: the first pass compiles its Kage program, and a
	// compile is a hundred times the cost of a frame. Timing it would make the
	// result a measurement of the compiler.
	chain.Apply(dst, src, 480, 270)
	chain.Fails = 0
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chain.Apply(dst, src, 480, 270)
	}
	b.StopTimer()
	if chain.Fails > 0 {
		b.Fatalf("%d passes failed: the benchmark measured a fallback", chain.Fails)
	}
}

func BenchmarkChainOnePass(b *testing.B) {
	chain := &Chain{}
	chain.Add(Full("vignette", nil))
	benchFrame(b, chain)
}

func BenchmarkChainBloom(b *testing.B) {
	benchFrame(b, Bloom(0.72, 2))
}

// A resize that does not change the size must not touch the driver. This is the
// path a game takes every frame (it asks for its own size), so it is worth a
// benchmark of its own next to the allocation assertion in the test.
func BenchmarkTargetResizeSameSize(b *testing.B) {
	tg := NewTarget(480, 270)
	defer tg.Release()
	for i := 0; i < b.N; i++ {
		tg.Resize(480, 270)
	}
}
