package game

// The feel pass, pinned. These two tests exist because both bugs are invisible in
// a capture and both are the kind a player reports as "the game ate my input" or
// "the enemy disappeared".

import (
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// testWorld is the smallest World stepPlayer will run on: a room for the clamp, a
// generator for the sparks, and an action map. No engine, no window.
func testWorld() *World {
	return &World{
		def:      arenaFor(0),
		rng:      newLCG(7),
		tu:       defaultTune(),
		held:     map[string]bool{},
		prev:     map[string]bool{},
		p:        player{face: core.Vec2{X: 1}},
		arenaIdx: 0,
	}
}

// A press that lands while the previous swing is still recovering must not be
// dropped: it is early, not wrong. Before the buffer, this was the single most
// common way a combo attempt failed silently.
func TestPressDuringRecoveryStillSwings(t *testing.T) {
	w := testWorld()
	w.p.atkT = 0.10 // still recovering: 0.10s is inside the 0.14s window
	w.held[actAttack] = true
	w.stepPlayer(1.0 / 60.0)
	if w.p.atkWind > 0 {
		t.Fatal("attack started during recovery")
	}
	// The player lets go immediately — a tap, not a hold.
	w.held[actAttack] = false
	w.prev[actAttack] = false

	for i := 0; i < 12 && w.p.atkWind <= 0; i++ {
		w.stepPlayer(1.0 / 60.0)
	}
	if w.p.atkWind <= 0 {
		t.Fatal("a press buffered 0.10s before the opening was dropped")
	}
}

// The buffer has to expire: a press held for a whole second must not fire the
// moment the cooldown ends two seconds later.
func TestBufferExpires(t *testing.T) {
	w := testWorld()
	w.p.dashCD = 1.0
	w.held[actDash] = true
	w.stepPlayer(1.0 / 60.0)
	w.held[actDash] = false
	for i := 0; i < 30; i++ { // half a second: longer than bufferWindow
		w.stepPlayer(1.0 / 60.0)
	}
	if w.p.dashT > 0 {
		t.Fatal("a buffered dash stayed alive past its window")
	}
}

// A kill leaves a body: dead is a state the renderer reads for mobFade seconds,
// and then it is gone. If fade never counted down, every corpse would stay on
// screen forever; if it were not set, the mob would vanish on the killing frame.
func TestKillLeavesABodyToDissolve(t *testing.T) {
	w := testWorld()
	m := &mob{kind: kindBug, hp: 1, maxHP: 3, pos: core.Vec2{X: 1}}
	w.mobs = []*mob{m}
	w.damageMob(m, 3, core.Vec2{X: 1}, 0)
	if !m.dead {
		t.Fatal("the mob survived a lethal hit")
	}
	if m.fade != mobFade {
		t.Fatalf("fade %v, want %v", m.fade, mobFade)
	}
	w.stepMobs(mobFade * 0.5)
	if m.fade <= 0 || m.fade >= mobFade {
		t.Fatalf("fade did not advance: %v", m.fade)
	}
	w.stepMobs(mobFade)
	if m.fade != 0 {
		t.Fatalf("fade stuck at %v", m.fade)
	}
}

// Two props in this game's own art pass were invisible geometry: pillars scaled
// by -1 on Y (under the floor) and floor decals culled by their winding. Nothing
// logged, and each cost a capture-and-stare round. The room is built by code, so
// the renderer can be asked the question directly.
func TestEveryRoomDrawsEveryProp(t *testing.T) {
	for i := range arenas {
		w := &World{
			def:      arenaFor(i),
			rng:      newLCG(7),
			tu:       defaultTune(),
			held:     map[string]bool{},
			prev:     map[string]bool{},
			arenaIdx: i,
		}
		// buildRoom reads the per-room heat fields: one fire per brazier.
		w.flames = make([]*fireField, len(w.def.braziers))
		for k := range w.flames {
			w.flames[k] = newFireField()
		}
		w.buildRoom()
		half := w.def.wallHalf + 1.2
		// The box is the room: x/z out to the walls, up to the ceiling, and down to
		// the floor plane at y=0 (+Y is down, so the ceiling is the small number).
		got := w.hall.Audit(gfx3d.V3(-half, -6, -half), gfx3d.V3(half, 0, half))
		if len(got) > 0 {
			t.Fatalf("arena %d has props that can never be seen: %v", i, got)
		}
	}
}
