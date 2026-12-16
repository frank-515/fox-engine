// Package feedback holds the three cheap tricks that make a hit feel like a
// hit: a hitstop (the world freezes for a few frames), a flash (the victim goes
// white), and floating damage numbers.
//
// Everything here is pure state driven by a delta time; nothing knows about
// Ebiten, the camera or the event bus. A game asks these types for numbers and
// draws whatever it wants with them.
//
// Layering rule (enforced by internal/archtest): this package may import
// pkg/core and nothing else from the module.
package feedback

import (
	"image/color"

	"github.com/frank-515/fox-engine/pkg/core"
)

// Hitstop freezes simulated time for a moment on impact.
//
// It returns a time scale, not a boolean: 0 while frozen, 1 otherwise, and the
// caller writes it into the clock before the next Tick. The timer must run on
// real (unscaled) time, or the freeze would never end — a clock scaled by zero
// never advances.
type Hitstop struct {
	left  float64
	total float64
}

// Trigger starts (or extends) a freeze. Overlapping triggers take the longer
// remainder instead of adding up: two bullets in the same frame should feel like
// one impact, not a double-length stall.
func (h *Hitstop) Trigger(seconds float64) {
	if seconds <= 0 {
		return
	}
	if seconds > h.left {
		h.left = seconds
		h.total = seconds
	}
}

// Update advances the timer with real time and returns the scale to apply.
func (h *Hitstop) Update(realDelta float64) float64 {
	if h.left <= 0 {
		return 1
	}
	h.left -= realDelta
	if h.left <= 0 {
		h.left = 0
		return 1
	}
	return 0
}

// Active reports whether the world is currently frozen.
func (h *Hitstop) Active() bool { return h.left > 0 }

// Left is the remaining freeze in seconds; Total is what was requested. A debug
// overlay shows the pair so a stall that never ends is visible.
func (h *Hitstop) Left() float64  { return h.left }
func (h *Hitstop) Total() float64 { return h.total }

// Flash is a short white overlay on one thing that was hit.
type Flash struct {
	left  float64
	total float64
}

// Trigger starts a flash. A second trigger restarts it rather than stacking:
// flash strength is a colour, and two halves of white are still white.
func (f *Flash) Trigger(seconds float64) {
	if seconds <= 0 {
		return
	}
	f.left, f.total = seconds, seconds
}

// Update advances the timer.
func (f *Flash) Update(dt float64) {
	if f.left <= 0 {
		return
	}
	f.left -= dt
	if f.left < 0 {
		f.left = 0
	}
}

// Amount is 1 at the trigger instant and 0 when the flash ends. Renderers use it
// to blend towards white.
func (f *Flash) Amount() float64 {
	if f.left <= 0 || f.total <= 0 {
		return 0
	}
	return f.left / f.total
}

// Active reports whether anything is left to draw.
func (f *Flash) Active() bool { return f.left > 0 }

// Number is one floating damage label.
type Number struct {
	Pos     core.Vec2
	Text    string
	Life    float64
	MaxLife float64
	Color   color.RGBA
	Vel     core.Vec2 // upward drift, in world pixels per second
}

// Alpha fades the label out over its life.
func (n Number) Alpha() float64 {
	if n.MaxLife <= 0 || n.Life <= 0 {
		return 0
	}
	a := n.Life / n.MaxLife
	if a > 1 {
		return 1
	}
	return a
}

// Numbers is the pool of floating labels. The defaults (0.7s life, 26px/s up)
// are tuned for a 480x270 canvas: long enough to read a two-digit number, short
// enough that a busy fight does not turn into a wall of text.
type Numbers struct {
	items []Number
	life  float64
	rise  float64
	cap   int
}

// NewNumbers returns a pool with the default feel.
func NewNumbers() *Numbers {
	return &Numbers{life: 0.7, rise: 26, cap: 24}
}

// SetStyle overrides the lifetime and rise speed.
func (n *Numbers) SetStyle(life, rise float64) {
	if life > 0 {
		n.life = life
	}
	if rise != 0 {
		n.rise = rise
	}
}

// Add places a label. When the pool is full the oldest one is dropped, for the
// same reason particles drop the oldest: the newest hit is the one being read.
func (n *Numbers) Add(pos core.Vec2, text string, c color.RGBA) {
	if text == "" {
		return
	}
	if n.cap > 0 && len(n.items) >= n.cap {
		n.items = append(n.items[:0], n.items[1:]...)
	}
	n.items = append(n.items, Number{
		Pos: pos, Text: text, Life: n.life, MaxLife: n.life,
		Color: c, Vel: core.V(0, -n.rise),
	})
}

// Update drifts and retires the labels.
func (n *Numbers) Update(dt float64) {
	if dt <= 0 || len(n.items) == 0 {
		return
	}
	alive := n.items[:0]
	for _, it := range n.items {
		it.Life -= dt
		if it.Life <= 0 {
			continue
		}
		it.Pos = it.Pos.Add(it.Vel.Mul(dt))
		alive = append(alive, it)
	}
	n.items = alive
}

// Items returns the live labels for drawing; the slice is owned by the pool.
func (n *Numbers) Items() []Number { return n.items }

// Len is the live label count.
func (n *Numbers) Len() int { return len(n.items) }

// Clear removes every label.
func (n *Numbers) Clear() { n.items = n.items[:0] }
