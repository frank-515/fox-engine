package particles

import (
	"image/color"
	"math"
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
)

func TestBurstSpawnsTheRequestedCount(t *testing.T) {
	s := New(1)
	s.Burst(Emitter{Count: 12, Pos: core.V(10, 20), Speed: [2]float64{10, 10}, Life: [2]float64{1, 1}, Size: [2]float64{2, 2}})
	if s.Len() != 12 {
		t.Fatalf("live = %d, want 12", s.Len())
	}
	if s.Spawned() != 12 {
		t.Fatalf("spawned counter = %d, want 12", s.Spawned())
	}
	for _, p := range s.Particles() {
		if p.Pos != core.V(10, 20) {
			t.Fatalf("particle spawned away from the emitter: %+v", p.Pos)
		}
		if p.Size != 2 || p.MaxLife != 1 || p.Life != 1 {
			t.Fatalf("ranges with min==max must be exact: %+v", p)
		}
	}
}

func TestZeroCountDoesNothing(t *testing.T) {
	s := New(1)
	s.Burst(Emitter{Count: 0})
	if s.Len() != 0 || s.Spawned() != 0 {
		t.Fatal("a zero-count burst must be a no-op")
	}
}

func TestParticlesDieAndAreRetired(t *testing.T) {
	s := New(1)
	s.Burst(Emitter{Count: 5, Life: [2]float64{0.1, 0.1}, Speed: [2]float64{0, 0}})
	s.Update(0.05)
	if s.Len() != 5 {
		t.Fatalf("after half a life: %d live, want 5", s.Len())
	}
	s.Update(0.06)
	if s.Len() != 0 {
		t.Fatalf("after a full life: %d live, want 0", s.Len())
	}
}

func TestGravityPullsParticlesDown(t *testing.T) {
	s := New(1)
	s.Burst(Emitter{Count: 1, Speed: [2]float64{0, 0}, Life: [2]float64{5, 5}, Gravity: 100})
	s.Update(0.1)
	p := s.Particles()[0]
	if p.Vel.Y != 10 {
		t.Fatalf("velocity.y after 0.1s at gravity 100 = %v, want 10", p.Vel.Y)
	}
	if p.Pos.Y <= 0 {
		t.Fatalf("particle did not move down: %+v", p.Pos)
	}
}

func TestDragIsFrameRateIndependent(t *testing.T) {
	run := func(steps int, dt float64) float64 {
		s := New(1)
		s.Burst(Emitter{Count: 1, Speed: [2]float64{100, 100}, Angle: [2]float64{0, 0},
			Life: [2]float64{10, 10}, Drag: 2})
		for i := 0; i < steps; i++ {
			s.Update(dt)
		}
		return s.Particles()[0].Vel.X
	}
	coarse := run(10, 0.1) // 1 second in 10 steps
	fine := run(100, 0.01)
	if math.Abs(coarse-fine) > 0.01 {
		t.Fatalf("drag differs with step rate: %.4f vs %.4f", coarse, fine)
	}
}

func TestDeterminism(t *testing.T) {
	mk := func() []Particle {
		s := New(42)
		s.Burst(Emitter{Count: 20, Speed: [2]float64{5, 50}, Angle: [2]float64{0, math.Pi},
			Life: [2]float64{0.2, 0.9}, Size: [2]float64{1, 3}})
		for i := 0; i < 5; i++ {
			s.Update(0.02)
		}
		return append([]Particle(nil), s.Particles()...)
	}
	a, b := mk(), mk()
	if len(a) != len(b) {
		t.Fatalf("lengths differ: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("particle %d differs between two runs with the same seed:\n%+v\n%+v", i, a[i], b[i])
		}
	}
}

func TestCapDropsTheOldest(t *testing.T) {
	s := New(1)
	s.SetCap(4)
	for i := 0; i < 3; i++ {
		s.Burst(Emitter{Count: 4, Speed: [2]float64{0, 0}, Life: [2]float64{9, 9}})
	}
	if s.Len() != 4 {
		t.Fatalf("live = %d, want the cap 4", s.Len())
	}
	if s.Dropped() != 8 {
		t.Fatalf("dropped = %d, want 8", s.Dropped())
	}
}

func TestAlphaFadesAndIsClamped(t *testing.T) {
	p := Particle{Life: 0.5, MaxLife: 1}
	if got := p.Alpha(); got != 0.5 {
		t.Fatalf("Alpha = %v, want 0.5", got)
	}
	p.Life = 2
	if got := p.Alpha(); got != 1 {
		t.Fatalf("Alpha above max = %v, want 1", got)
	}
	p.Life = -1
	if got := p.Alpha(); got != 0 {
		t.Fatalf("Alpha below zero = %v, want 0", got)
	}
	if (Particle{}).Alpha() != 0 {
		t.Fatal("a zero particle must have zero alpha")
	}
}

func TestColoursCycleThroughThePalette(t *testing.T) {
	s := New(7)
	pal := []color.RGBA{{R: 255}, {G: 255}, {B: 255}}
	s.Burst(Emitter{Count: 30, Colors: pal, Life: [2]float64{1, 1}})
	seen := map[color.RGBA]bool{}
	for _, p := range s.Particles() {
		seen[p.Color] = true
	}
	if len(seen) < 2 {
		t.Fatalf("expected several colours from the palette, got %v", seen)
	}
}

func TestDefaultColourWhenPaletteIsEmpty(t *testing.T) {
	s := New(1)
	s.Burst(Emitter{Count: 1, Life: [2]float64{1, 1}})
	if c := s.Particles()[0].Color; c.A != 255 {
		t.Fatalf("default colour must be opaque, got %+v", c)
	}
}

func TestClearEmptiesButKeepsCounters(t *testing.T) {
	s := New(1)
	s.Burst(Emitter{Count: 3, Life: [2]float64{1, 1}})
	s.Clear()
	if s.Len() != 0 {
		t.Fatal("Clear left particles behind")
	}
	if s.Spawned() != 3 {
		t.Fatal("Clear must not reset the lifetime counter")
	}
}
