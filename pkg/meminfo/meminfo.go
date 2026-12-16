// Package meminfo answers "how much memory is this game using, and is it
// growing?" without a profiler attached.
//
// The reason it exists: an engine that runs at 60 Hz for four hours is a memory
// story, not a speed story. A steady 60 fps with a heap climbing 200 KB/s ends
// in a swap storm at hour two, and the frame time looks fine right up to the
// moment it does not. The numbers here are what the F3 panel and `make soak`
// both read, so "it looked fine in the overlay" and "the soak passed" are the
// same measurement rather than two opinions.
package meminfo

import (
	"fmt"
	"runtime"
)

// Snapshot is one reading. All sizes are bytes; the names match runtime.MemStats
// on purpose so a reader who knows the stdlib does not have to learn a second
// vocabulary.
type Snapshot struct {
	// HeapAlloc is what live objects hold. This is the number a leak grows.
	HeapAlloc uint64 `json:"heapAlloc"`
	// HeapSys is what the runtime has taken from the OS (including free spans).
	HeapSys uint64 `json:"heapSys"`
	// HeapInuse is spans in use; HeapSys-HeapInuse is memory the GC has returned
	// to the allocator but not to the OS.
	HeapInuse uint64 `json:"heapInuse"`
	// HeapObjects is the live object count — a leak shows here before the bytes
	// get big enough to notice.
	HeapObjects uint64 `json:"heapObjects"`
	// StackInuse is goroutine stacks; it grows with goroutine count, not with a
	// leak of heap objects.
	StackInuse uint64 `json:"stackInuse"`
	// Sys is everything the runtime holds, heap or not (stacks, GC metadata,
	// off-heap allocations).
	Sys uint64 `json:"sys"`
	// NumGC and GCCount are the completed collections (NumGC is the stdlib name;
	// GCCount is kept for readability in JSON).
	NumGC     uint32  `json:"numGC"`
	GCCount   uint32  `json:"gcCount"`
	PauseMS   float64 `json:"pauseMs"`
	Goroutine int     `json:"goroutines"`
	// Frame is filled by the caller that knows which frame this was, so a soak
	// log can be read without counting lines.
	Frame int `json:"frame,omitempty"`
}

// Read takes a snapshot. It calls runtime.ReadMemStats, which stops the world for
// a few microseconds: fine for a debug panel or a soak sample, not for every
// frame of a shipping build — the panel samples on an interval instead (see
// pkg/debug).
func Read() Snapshot {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	var last float64
	if m.NumGC > 0 {
		last = float64(m.PauseNs[(m.NumGC+255)%256]) / 1e6
	}
	return Snapshot{
		HeapAlloc:   m.HeapAlloc,
		HeapSys:     m.HeapSys,
		HeapInuse:   m.HeapInuse,
		HeapObjects: m.HeapObjects,
		StackInuse:  m.StackInuse,
		Sys:         m.Sys,
		NumGC:       m.NumGC,
		GCCount:     m.NumGC,
		PauseMS:     last,
		Goroutine:   runtime.NumGoroutine(),
	}
}

// MB is the readable form. Bytes are exact and unreadable; a panel has room for
// three significant digits.
func MB(b uint64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(b)/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}

// Lines is the panel block: three lines, fixed width, no allocation surprises
// beyond the formatting itself.
func (s Snapshot) Lines() []string {
	return []string{
		fmt.Sprintf("heap %s   sys %s", MB(s.HeapAlloc), MB(s.HeapSys)),
		fmt.Sprintf("obj %dk   gc %d   pause %.2f ms", s.HeapObjects/1000, s.NumGC, s.PauseMS),
		fmt.Sprintf("stack %s   goroutines %d", MB(s.StackInuse), s.Goroutine),
	}
}

// FrozenLines is what the panel shows when a run must be reproducible: same
// three lines, no numbers. A baseline screenshot that encodes this machine's heap
// would fail on any other machine for no reason.
func FrozenLines() []string {
	return []string{
		"heap --   sys --",
		"obj --   gc --   pause -- ms",
		"stack --   goroutines --",
	}
}

// Trend is a series of samples with a growth rate. It answers the one question a
// single snapshot cannot: is this getting worse?
//
// The slope is computed over the last window rather than from the first sample,
// because startup allocates (fonts, atlases, the audio decoder's buffers) and that
// step would otherwise be read as a leak forever.
type Trend struct {
	// Window is how many recent samples the slope uses. Zero means 8.
	Window  int
	samples []sample
}

type sample struct {
	frame int
	heap  uint64
	objs  uint64
}

// Add records a reading. frame is the game frame the reading belongs to (0 is
// accepted: the slope then falls back to sample order).
func (t *Trend) Add(s Snapshot) {
	t.samples = append(t.samples, sample{frame: s.Frame, heap: s.HeapAlloc, objs: s.HeapObjects})
	if n := t.cap(); len(t.samples) > n*4 {
		// Keep memory bounded: a soak of 100k frames must not itself be a leak.
		t.samples = append([]sample(nil), t.samples[len(t.samples)-n:]...)
	}
}

func (t *Trend) cap() int {
	if t.Window <= 0 {
		return 8
	}
	return t.Window
}

// GrowthPerKFrame is bytes per 1000 frames over the window; negative means the
// heap shrank (a GC ran, or a cache was dropped), which is not a failure.
func (t *Trend) GrowthPerKFrame() float64 {
	n := t.cap()
	if len(t.samples) < 2 {
		return 0
	}
	win := t.samples
	if len(win) > n {
		win = win[len(win)-n:]
	}
	first, last := win[0], win[len(win)-1]
	df := float64(last.frame - first.frame)
	if df <= 0 {
		// No frame numbers given: treat one sample as one unit of time. The number
		// is then "per 1000 samples", which a caller that always passes frames
		// never sees.
		df = float64(len(win) - 1)
	}
	if df == 0 {
		return 0
	}
	dh := float64(last.heap) - float64(first.heap)
	return dh / df * 1000
}

// ObjectsPerKFrame is the same slope in live objects. A leak that recycles small
// objects can hide in bytes (an allocator reuses freed spans) but not here.
func (t *Trend) ObjectsPerKFrame() float64 {
	n := t.cap()
	if len(t.samples) < 2 {
		return 0
	}
	win := t.samples
	if len(win) > n {
		win = win[len(win)-n:]
	}
	first, last := win[0], win[len(win)-1]
	df := float64(last.frame - first.frame)
	if df <= 0 {
		df = float64(len(win) - 1)
	}
	if df == 0 {
		return 0
	}
	return (float64(last.objs) - float64(first.objs)) / df * 1000
}

// Samples is how many readings the trend holds.
func (t *Trend) Samples() int { return len(t.samples) }

// String is the one-line verdict a soak log prints.
func (t *Trend) String() string {
	return fmt.Sprintf("heap %+.0f KB/1k frames, objects %+.0f/1k frames over %d samples",
		t.GrowthPerKFrame()/1024, t.ObjectsPerKFrame(), t.Samples())
}
