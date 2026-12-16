package feedback

import (
	"image/color"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
)

func TestHitstopFreezesThenReleases(t *testing.T) {
	var h Hitstop
	if s := h.Update(0.016); s != 1 {
		t.Fatalf("idle hitstop returned %v, want 1", s)
	}
	h.Trigger(0.06)
	if !h.Active() {
		t.Fatal("hitstop not active after Trigger")
	}
	if s := h.Update(0.02); s != 0 {
		t.Fatalf("frozen hitstop returned %v, want 0", s)
	}
	if s := h.Update(0.02); s != 0 {
		t.Fatalf("still frozen: %v", s)
	}
	if s := h.Update(0.03); s != 1 {
		t.Fatalf("after the freeze expired: %v, want 1", s)
	}
	if h.Active() {
		t.Fatal("hitstop still active after its time ran out")
	}
}

func TestHitstopTakesTheLongerRemainder(t *testing.T) {
	var h Hitstop
	h.Trigger(0.05)
	h.Update(0.01) // 0.04 left
	h.Trigger(0.02)
	if got := h.Left(); got != 0.04 {
		t.Fatalf("a shorter trigger must not shorten the freeze: left=%v", got)
	}
	h.Trigger(0.09)
	if got := h.Left(); got != 0.09 {
		t.Fatalf("a longer trigger should extend: left=%v", got)
	}
	if h.Total() != 0.09 {
		t.Fatalf("Total = %v, want 0.09", h.Total())
	}
}

func TestHitstopIgnoresNonPositiveDurations(t *testing.T) {
	var h Hitstop
	h.Trigger(0)
	h.Trigger(-1)
	if h.Active() {
		t.Fatal("non-positive durations must not freeze")
	}
}

func TestFlashDecaysToZero(t *testing.T) {
	var f Flash
	f.Trigger(0.1)
	if got := f.Amount(); got != 1 {
		t.Fatalf("Amount at trigger = %v, want 1", got)
	}
	f.Update(0.05)
	if got := f.Amount(); got < 0.49 || got > 0.51 {
		t.Fatalf("Amount at half life = %v, want ~0.5", got)
	}
	f.Update(0.06)
	if f.Active() || f.Amount() != 0 {
		t.Fatalf("flash should be over: active=%v amount=%v", f.Active(), f.Amount())
	}
}

func TestFlashRestartsInsteadOfStacking(t *testing.T) {
	var f Flash
	f.Trigger(0.1)
	f.Update(0.08)
	f.Trigger(0.1)
	if got := f.Amount(); got != 1 {
		t.Fatalf("re-trigger should reset to full: %v", got)
	}
}

func TestNumbersDriftUpAndExpire(t *testing.T) {
	n := NewNumbers()
	n.Add(core.V(10, 10), "-1", color.RGBA{R: 255, A: 255})
	if n.Len() != 1 {
		t.Fatalf("Len = %d, want 1", n.Len())
	}
	n.Update(0.1)
	it := n.Items()[0]
	if it.Pos.Y >= 10 {
		t.Fatalf("label did not rise: %+v", it.Pos)
	}
	if it.Alpha() >= 1 || it.Alpha() <= 0 {
		t.Fatalf("label should be fading, alpha=%v", it.Alpha())
	}
	n.Update(1)
	if n.Len() != 0 {
		t.Fatalf("label outlived its life: %d", n.Len())
	}
}

func TestNumbersIgnoreEmptyText(t *testing.T) {
	n := NewNumbers()
	n.Add(core.V(0, 0), "", color.RGBA{})
	if n.Len() != 0 {
		t.Fatal("empty text must not add a label")
	}
}

func TestNumbersCapDropsTheOldest(t *testing.T) {
	n := NewNumbers()
	for i := 0; i < 40; i++ {
		n.Add(core.V(float64(i), 0), "1", color.RGBA{})
	}
	if n.Len() > 24 {
		t.Fatalf("pool exceeded its cap: %d", n.Len())
	}
	// The oldest positions must be gone, the newest kept.
	if got := n.Items()[n.Len()-1].Pos.X; got != 39 {
		t.Fatalf("newest label missing, last x = %v", got)
	}
}

func TestNumbersStyleOverride(t *testing.T) {
	n := NewNumbers()
	n.SetStyle(1.5, 0)
	n.Add(core.V(0, 0), "9", color.RGBA{})
	if got := n.Items()[0].MaxLife; got != 1.5 {
		t.Fatalf("SetStyle life not applied: %v", got)
	}
	if got := n.Items()[0].Vel.Y; got >= 0 {
		t.Fatalf("a zero rise must not change the default: %v", got)
	}
	n.Clear()
	if n.Len() != 0 {
		t.Fatal("Clear left labels behind")
	}
}
