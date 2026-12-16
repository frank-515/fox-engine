package meminfo

import (
	"strings"
	"testing"
)

func TestReadIsPlausible(t *testing.T) {
	s := Read()
	// A running Go program always has a heap and at least this goroutine.
	if s.HeapAlloc == 0 || s.HeapSys == 0 {
		t.Fatalf("empty heap reading: %+v", s)
	}
	if s.Goroutine < 1 {
		t.Fatalf("goroutines = %d", s.Goroutine)
	}
	if s.NumGC != s.GCCount {
		t.Fatalf("two spellings of the GC count disagree: %d vs %d", s.NumGC, s.GCCount)
	}
}

func TestLinesNameTheNumbers(t *testing.T) {
	s := Snapshot{HeapAlloc: 12 << 20, HeapSys: 20 << 20, HeapObjects: 42000, NumGC: 7, PauseMS: 1.25, StackInuse: 512 << 10, Goroutine: 9}
	lines := s.Lines()
	if len(lines) != 3 {
		t.Fatalf("panel block should be 3 lines, got %d: %v", len(lines), lines)
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"12.0 MB", "20.0 MB", "42k", "gc 7", "1.25 ms", "512 KB", "goroutines 9"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("panel is missing %q:\n%s", want, joined)
		}
	}
	if len(FrozenLines()) != len(lines) {
		t.Fatal("frozen panel must keep the same number of lines, or baselines shift")
	}
}

// The slope is the whole point: a single snapshot cannot tell "warm caches" from
// "leak", and the window is what tells startup allocation apart from a per-frame
// one.
func TestTrendMeasuresTheWindowNotTheStart(t *testing.T) {
	var tr Trend
	// Startup: one big allocation (fonts, atlases).
	tr.Add(Snapshot{Frame: 0, HeapAlloc: 1 << 20})
	tr.Add(Snapshot{Frame: 100, HeapAlloc: 40 << 20})
	// Then a flat 20 KB per 1000 frames while the startup step is still in history.
	for f := 200; f <= 2000; f += 100 {
		tr.Add(Snapshot{Frame: f, HeapAlloc: 40<<20 + uint64(f)*20})
	}
	got := tr.GrowthPerKFrame()
	// 100 frames between samples -> 2 KB per sample -> 20 KB per 1000 frames.
	if got < 19*1024 || got > 21*1024 {
		t.Fatalf("growth = %.0f B/1k frames, want ~20480", got)
	}

	var flat Trend
	for f := 0; f <= 1000; f += 100 {
		flat.Add(Snapshot{Frame: f, HeapAlloc: 8 << 20})
	}
	if g := flat.GrowthPerKFrame(); g != 0 {
		t.Fatalf("flat heap reported growth %.1f", g)
	}
}

func TestTrendWithoutFramesUsesSampleOrder(t *testing.T) {
	var tr Trend
	for i := 0; i < 9; i++ {
		tr.Add(Snapshot{HeapAlloc: uint64(i) * 1000})
	}
	// 9 samples, window 8: 7 intervals of +1000 bytes -> ~142 B per step *1000.
	got := tr.GrowthPerKFrame()
	if got <= 0 {
		t.Fatalf("expected positive growth, got %.1f", got)
	}
	if tr.Samples() > 32 {
		t.Fatalf("trend kept %d samples; it must stay bounded", tr.Samples())
	}
}
