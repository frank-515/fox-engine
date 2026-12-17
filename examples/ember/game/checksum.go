package game

// The state checksum: one number that says "this world".
//
// A replay is worth nothing without it. Recording inputs proves the file is small;
// recording a hash every second proves the file is *the same run* on someone
// else's machine, and points at the second things went wrong instead of leaving
// you with "it desynced somewhere".
//
// What goes in: everything the simulation branches on — the clocks, the player,
// the random generator's own state, every enemy's timers, the fires, the shots,
// the braziers, the wave index, the kill count. What stays out: anything purely
// cosmetic that cannot feed back (draw buffers, slot positions, particle arrays
// that are spawned from state but never read by it).
//
// The hash is FNV-1a over little-endian bit patterns. Not a security hash: it
// only has to disagree when the worlds disagree, and it has to be the same on
// macOS and Linux, which rules out anything involving pointers.

import (
	"encoding/binary"
	"hash/fnv"
	"math"

	"github.com/frank-515/fox-engine/pkg/core"
)

// Checksum hashes the simulated state.
func (w *World) Checksum() uint64 {
	h := fnv.New64a()
	var b [8]byte
	u := func(v uint64) {
		binary.LittleEndian.PutUint64(b[:], v)
		h.Write(b[:])
	}
	i := func(v int) { u(uint64(int64(v))) }
	f := func(v float64) { u(math.Float64bits(v)) }
	vec := func(v core.Vec2) { f(v.X); f(v.Y) }

	i(w.state)
	f(w.clock)
	f(w.stateT)
	i(w.wave)
	i(w.kills)
	f(w.hitstop)
	f(w.emberT)
	f(w.bannerT)
	i(len(w.banner))
	if w.rng != nil {
		u(w.rng.s)
	}

	p := w.p
	vec(p.pos)
	vec(p.face)
	i(p.hp)
	i(p.charges)
	i(p.form)
	f(p.chargeT)
	f(p.dashT)
	f(p.dashCD)
	f(p.atkT)
	f(p.atkWind)
	f(p.bufAtk)
	f(p.bufDash)
	f(p.bufFire)
	f(p.lunge)
	if p.atkHit {
		u(1)
	} else {
		u(0)
	}
	f(p.invuln)
	f(p.hurtT)

	i(len(w.mobs))
	for _, m := range w.mobs {
		i(m.kind)
		vec(m.pos)
		vec(m.vel)
		i(m.hp)
		i(m.maxHP)
		f(m.cool)
		f(m.stun)
		f(m.tele)
		f(m.charge)
		f(m.snuff)
		f(m.burst)
		i(m.phase)
		i(boolInt(m.dead))
		f(m.flash)
		f(m.side)
	}
	i(len(w.fires))
	for _, fr := range w.fires {
		vec(fr.pos)
		f(fr.life)
		f(fr.age)
	}
	i(len(w.shots))
	for _, s := range w.shots {
		vec(s.pos)
		vec(s.vel)
		f(s.life)
		i(boolInt(s.hostile))
	}
	i(len(w.braziers))
	for _, br := range w.braziers {
		vec(br.pos)
		i(boolInt(br.lit))
		f(br.relit)
	}
	return h.Sum64()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
