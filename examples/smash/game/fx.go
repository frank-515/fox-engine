package game

// The payoff layer: what a glass sheet becomes when a steel ball finds it.
// Shards are additive wedge billboards with gravity, drag and a short life; a
// burst is a single expanding glow that marks the hit point; a pop is a line
// of text pinned to a place in the world (+3, 爆裂!) that the HUD projects.

import (
	"image/color"
	"math"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

const (
	maxShards = 340
	maxBursts = 48
	maxPops   = 24
)

type shard struct {
	pos, vel   gfx3d.Vec3
	size, life float64
	max, spin  float64
	obj        *gfx3d.Object
}

type burst struct {
	pos          gfx3d.Vec3
	size0, size1 float64
	life, max    float64
	obj          *gfx3d.Object
}

type pop struct {
	pos  gfx3d.Vec3
	text string
	col  color.RGBA
	life float64
	max  float64
}

func (w *World) spawnShard(pos, vel gfx3d.Vec3, size, life float64, col color.RGBA) {
	if len(w.shards) >= maxShards {
		// Drop the oldest: a shatter should read, not accumulate.
		copy(w.shards, w.shards[1:])
		w.shards = w.shards[:len(w.shards)-1]
	}
	obj := &gfx3d.Object{
		Name: "shard", Billboard: true,
		Mat:   gfx3d.Material{Texture: w.arts.shard, Color: col, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true},
		Scale: gfx3d.V3(size, size, 0),
		Pos:   pos,
	}
	w.shards = append(w.shards, &shard{pos: pos, vel: vel, size: size, life: life, max: life, obj: obj})
}

func (w *World) spawnBurst(pos gfx3d.Vec3, size0, size1, life float64, col color.RGBA) {
	if len(w.bursts) >= maxBursts {
		copy(w.bursts, w.bursts[1:])
		w.bursts = w.bursts[:len(w.bursts)-1]
	}
	obj := &gfx3d.Object{
		Name: "burst", Billboard: true,
		Mat:   gfx3d.Material{Texture: w.arts.glow, Color: col, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true},
		Scale: gfx3d.V3(size0, size0, 0),
		Pos:   pos,
	}
	w.bursts = append(w.bursts, &burst{pos: pos, size0: size0, size1: size1, life: life, max: life, obj: obj})
}

func (w *World) spawnPop(pos gfx3d.Vec3, text string, col color.RGBA) {
	if len(w.pops) >= maxPops {
		copy(w.pops, w.pops[1:])
		w.pops = w.pops[:len(w.pops)-1]
	}
	w.pops = append(w.pops, &pop{pos: pos, text: text, col: col, life: 0.9, max: 0.9})
}

func (w *World) updateFX(dt float64) {
	// Shards: ballistic, slightly buoyant in their spin, fading at the tail.
	keep := w.shards[:0]
	for _, s := range w.shards {
		s.life -= dt
		if s.life <= 0 {
			continue
		}
		s.vel.Y += 5.2 * dt
		s.vel = s.vel.Scale(1 - 1.6*dt)
		s.pos = s.pos.Add(s.vel.Scale(dt))
		k := s.life / s.max
		a := k * k
		c := s.obj.Mat.Color
		c.A = uint8(clamp01(a) * 255)
		s.obj.Mat.Color = c
		sz := s.size * (0.45 + 0.55*k)
		s.obj.Scale = gfx3d.V3(sz, sz, 0)
		s.obj.Pos = s.pos
		keep = append(keep, s)
	}
	w.shards = keep

	keepB := w.bursts[:0]
	for _, b := range w.bursts {
		b.life -= dt
		if b.life <= 0 {
			continue
		}
		k := 1 - b.life/b.max
		sz := b.size0 + (b.size1-b.size0)*math.Sqrt(k)
		a := (1 - k) * (1 - k)
		c := b.obj.Mat.Color
		c.A = uint8(clamp01(a) * 255)
		b.obj.Mat.Color = c
		b.obj.Scale = gfx3d.V3(sz, sz, 0)
		keepB = append(keepB, b)
	}
	w.bursts = keepB

	keepP := w.pops[:0]
	for _, p := range w.pops {
		p.life -= dt
		if p.life <= 0 {
			continue
		}
		p.pos.Y -= dt * 0.55 // text drifts up
		keepP = append(keepP, p)
	}
	w.pops = keepP
}
