package game

// Frame-time budget: what a frame actually costs, and what the worst of them cost.
//
// Averages lie about games. A demo that holds 60 fps for a minute and then drops
// four frames in a row when a wave spawns feels broken, and its mean frame time
// is a number that says everything is fine. So this sampler keeps every frame and
// reports percentiles, and the number the acceptance criteria quote is p99.
//
// It times one thing: the work this game does in a frame — update, light map,
// soft-rasterised room, post pass, HUD. Ebiten's own pass (the final blit to the
// window, vsync wait) is outside the measurement, because it is not ours to fix
// and it is dominated by the display, not by the game.

import (
	"fmt"
	"os"
	"sort"
	"time"
)

// perfCap is how many frames are kept. Two thousand is thirty seconds at 60 Hz:
// long enough that a whole wave's spike is inside the window, and it is a fixed
// 16 KB of floats, which is not a thing to be clever about.
const perfCap = 2000

// perf is the frame sampler. The zero value is off, so a build that never asks
// for numbers pays one bool check per frame.
type perf struct {
	on      bool
	samples []time.Duration
	next    int
	frames  int
}

// perfOn reports whether the caller asked for numbers: FOX_PERF=1.
func perfOn() bool {
	v := os.Getenv("FOX_PERF")
	return v == "1" || v == "true"
}

// mark records one frame's cost.
func (p *perf) mark(d time.Duration) {
	if !p.on {
		return
	}
	p.frames++
	if len(p.samples) < perfCap {
		p.samples = append(p.samples, d)
		return
	}
	p.samples[p.next] = d
	p.next = (p.next + 1) % perfCap
}

// report is the summary: frames, p50, p95, p99 and the worst frame seen. It is
// printed on exit and read by the acceptance run, so the format is stable:
// one line, key=value pairs in milliseconds.
func (p *perf) report() string {
	if !p.on || len(p.samples) == 0 {
		return ""
	}
	s := append([]time.Duration(nil), p.samples...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	pick := func(q float64) float64 {
		i := int(q * float64(len(s)-1))
		return float64(s[i].Microseconds()) / 1000
	}
	return fmt.Sprintf("ember perf: frames=%d window=%d p50=%.2fms p95=%.2fms p99=%.2fms max=%.2fms",
		p.frames, len(s), pick(0.50), pick(0.95), pick(0.99),
		float64(s[len(s)-1].Microseconds())/1000)
}
