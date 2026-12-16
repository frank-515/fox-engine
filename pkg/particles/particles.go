// Package particles is a small, deterministic particle system for impact
// feedback: bursts of squares that fly out, slow down and fade.
//
// It knows nothing about images, the renderer or Ebiten. A particle is a
// position, a velocity, a lifetime and a colour, which means the whole system is
// testable without a window and a game can draw the particles however it likes
// (rectangles, sprites from a sheet, a shader).
//
// Layering rule (enforced by internal/archtest): this package may import
// pkg/core and nothing else from the module.
package particles

import (
	"image/color"
	"math"
	"math/rand"

	"github.com/frank-515/fox-engine/pkg/core"
)

// Particle is one live square. MaxLife is kept so a renderer can fade by
// Life/MaxLife without the system having to track a start time.
type Particle struct {
	Pos     core.Vec2
	Vel     core.Vec2
	Life    float64
	MaxLife float64
	Size    float64
	Color   color.RGBA
	// Gravity and Drag are copied from the emitter at spawn time, so one burst
	// can fall faster than another without two systems.
	Gravity float64
	Drag    float64
}

// Alpha returns the fade factor in [0,1]: 1 when spawned, 0 when about to die.
func (p Particle) Alpha() float64 {
	if p.MaxLife <= 0 {
		return 0
	}
	a := p.Life / p.MaxLife
	if a < 0 {
		return 0
	}
	if a > 1 {
		return 1
	}
	return a
}

// Emitter describes one burst. Every range is inclusive [min, max]; a zero range
// means "exactly that value".
type Emitter struct {
	Count  int
	Pos    core.Vec2
	Speed  [2]float64 // pixels per second
	Angle  [2]float64 // radians, 0 = +x
	Life   [2]float64 // seconds
	Size   [2]float64 // pixels, drawn as squares
	Colors []color.RGBA
	// Gravity pulls particles down; Drag multiplies velocity per second
	// (0.9 means "lose 10% of speed per second" — not per frame, so the look
	// does not change with the step rate).
	Gravity float64
	Drag    float64
}

// DefaultCap bounds the live particle count. A cap is not about memory (a
// particle is 64 bytes); it is about the draw call budget: at 3000 squares the
// fill rate starts to matter on an integrated GPU.
const DefaultCap = 2048

// System owns the live particles and the RNG that spawns them.
//
// The zero value is not usable; call New. Two systems created with the same seed
// and fed the same bursts produce identical particles, which is what makes an
// effect reproducible in a screenshot.
type System struct {
	ps      []Particle
	rng     *rand.Rand
	cap     int
	gravity float64
	drag    float64
	spawned int
	dropped int
}

// New returns a system seeded for determinism.
func New(seed int64) *System {
	return &System{
		rng: rand.New(rand.NewSource(seed)),
		cap: DefaultCap,
	}
}

// SetCap changes the live particle limit. Values below 1 are ignored.
func (s *System) SetCap(n int) {
	if n > 0 {
		s.cap = n
	}
}

// SetWorld sets the physics shared by every emitter. An emitter's own Gravity
// and Drag override these while it spawns, which lets a spark burst fall faster
// than a smoke puff without two systems.
func (s *System) SetWorld(gravity, drag float64) {
	s.gravity, s.drag = gravity, drag
}

// Burst spawns one emitter's worth of particles.
func (s *System) Burst(e Emitter) {
	if e.Count <= 0 {
		return
	}
	grav, drag := s.gravity, s.drag
	if e.Gravity != 0 {
		grav = e.Gravity
	}
	if e.Drag != 0 {
		drag = e.Drag
	}

	for i := 0; i < e.Count; i++ {
		if len(s.ps) >= s.cap {
			s.dropped++
			// Dropping the oldest keeps the newest impact visible; dropping the
			// newest would make a busy frame look like the effect stopped.
			s.ps = append(s.ps[:0], s.ps[1:]...)
		}
		p := Particle{
			Pos:     e.Pos,
			Vel:     s.velocity(e),
			MaxLife: s.between(e.Life, 0.45),
			Size:    s.between(e.Size, 2),
			Color:   s.pick(e.Colors),
			Gravity: grav,
			Drag:    drag,
		}
		p.Life = p.MaxLife
		s.ps = append(s.ps, p)
		s.spawned++
	}
}

// Update advances every particle by dt and retires the dead ones.
func (s *System) Update(dt float64) {
	if dt <= 0 {
		return
	}
	alive := s.ps[:0]
	for _, p := range s.ps {
		p.Life -= dt
		if p.Life <= 0 {
			continue
		}
		p.Vel.Y += p.Gravity * dt
		if p.Drag > 0 {
			// Exponential decay is frame-rate independent; a per-frame multiply
			// would make a 30fps and a 120fps run look different.
			k := math.Exp(-p.Drag * dt)
			p.Vel.X *= k
			p.Vel.Y *= k
		}
		p.Pos = p.Pos.Add(p.Vel.Mul(dt))
		alive = append(alive, p)
	}
	s.ps = alive
}

// Particles returns the live particles for drawing. The slice is owned by the
// system and is only valid until the next Burst or Update.
func (s *System) Particles() []Particle { return s.ps }

// Len is the live count.
func (s *System) Len() int { return len(s.ps) }

// Spawned and Dropped are counters for the debug overlay: a large Dropped number
// means the cap is too low for the effect, not that the frame is slow.
func (s *System) Spawned() int { return s.spawned }
func (s *System) Dropped() int { return s.dropped }

// Clear removes every particle, e.g. when a level is released.
func (s *System) Clear() { s.ps = s.ps[:0] }

// velocity samples speed and angle into a vector.
func (s *System) velocity(e Emitter) core.Vec2 {
	speed := s.between(e.Speed, 40)
	angle := s.between(e.Angle, 0)
	return core.V(math.Cos(angle), math.Sin(angle)).Mul(speed)
}

// between samples the range, or returns def when the range is empty.
func (s *System) between(r [2]float64, def float64) float64 {
	lo, hi := r[0], r[1]
	if lo == 0 && hi == 0 {
		return def
	}
	if hi < lo {
		lo, hi = hi, lo
	}
	if lo == hi {
		return lo
	}
	return lo + s.rng.Float64()*(hi-lo)
}

// pick chooses a colour; no colours means a warm spark, which reads as "hit"
// against almost any background.
func (s *System) pick(cl []color.RGBA) color.RGBA {
	if len(cl) == 0 {
		return color.RGBA{R: 255, G: 214, B: 120, A: 255}
	}
	return cl[s.rng.Intn(len(cl))]
}
