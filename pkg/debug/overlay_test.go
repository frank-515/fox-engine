package debug

import (
	"strings"
	"testing"

	"github.com/frank-515/fox-engine/pkg/engine"
)

// A frozen panel must not carry a clock: the same call twice gives the same text
// on any machine, which is what makes an F3 screenshot a usable baseline.
func TestFrozenTimingsAreStable(t *testing.T) {
	o := New()
	o.Frozen = true
	o.last = &engine.FrameStats{FPS: 59.4, FixedMS: 0.04, UpdateMS: 1.25, DrawMS: 3.75}
	first := o.Dump()

	o.last = &engine.FrameStats{FPS: 12.0, FixedMS: 8.00, UpdateMS: 9.00, DrawMS: 11.0}
	second := o.Dump()

	if strings.Join(first, "\n") != strings.Join(second, "\n") {
		t.Fatalf("frozen panel changed with the clock:\n%s\n---\n%s",
			strings.Join(first, "\n"), strings.Join(second, "\n"))
	}
	// The shape is kept: seven timing lines, and the timing words still there.
	if len(first) != 7 {
		t.Fatalf("expected 7 timing lines, got %d: %v", len(first), first)
	}
	for _, want := range []string{"FPS", "fixed", "update", "draw", "present", "alpha"} {
		if !strings.Contains(strings.Join(first, "\n"), want) {
			t.Errorf("frozen panel lost the %q line: %v", want, first)
		}
	}
	if strings.Contains(strings.Join(first, "\n"), "3.75") {
		t.Errorf("frozen panel still prints a measurement: %v", first)
	}
}

// Unfrozen is the normal case: the panel shows this frame's numbers.
func TestUnfrozenTimingsPrintTheFrame(t *testing.T) {
	o := New()
	o.last = &engine.FrameStats{FPS: 61.0, FixedMS: 0.02, UpdateMS: 0.5, DrawMS: 2.0}
	got := strings.Join(o.Dump(), "\n")
	for _, want := range []string{"61.0", "2.00"} {
		if !strings.Contains(got, want) {
			t.Errorf("live panel missing %q:\n%s", want, got)
		}
	}
}
