package game

// Phase 4 polish tests: feel feedback (dry click, muzzle flare, reticle hit
// marker, streak shards, combo-scaled punch) and the richer corridor dressing.

import (
	"testing"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

func TestDryClickFeedback(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.balls = 0
	w.cool = 0
	w.dryT = 0
	fired := w.ballsFired
	w.shoot()
	if w.dryT != 1 {
		t.Fatalf("dry click: dryT = %v, want 1", w.dryT)
	}
	if w.ballsFired != fired || len(w.ballsInFlight) != 0 {
		t.Fatalf("dry click must not fire: fired %d->%d, in flight %d", fired, w.ballsFired, len(w.ballsInFlight))
	}
	if w.cool != 0 {
		t.Fatalf("dry click must not start the cooldown, cool = %v", w.cool)
	}
	if w.state != stateRun {
		t.Fatalf("dry click changed state to %v", w.state)
	}
}

func TestMuzzleFlashAndHitMarker(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.balls = 25
	w.cool = 0
	w.ballsInFlight = w.ballsInFlight[:0]
	w.bursts = w.bursts[:0]
	w.shoot()
	if len(w.ballsInFlight) != 1 {
		t.Fatalf("balls in flight = %d, want 1", len(w.ballsInFlight))
	}
	if len(w.bursts) != 1 {
		t.Fatalf("muzzle flash bursts = %d, want 1", len(w.bursts))
	}
	if w.hitMark != 0 {
		t.Fatalf("shooting alone must not flash the hit marker, got %v", w.hitMark)
	}

	// A fresh break lights the marker, adds shards (including the new
	// toward-camera streaks) and starts hit-stop.
	w.shards = w.shards[:0]
	w.hitstop = 0
	z := w.z + 6
	e := &ent{kind: entPane, alive: true, w: 2.0, h: 1.2, cy: -1.2, z: z}
	w.shatter(e, gfx3d.V3(pathX(z), e.cy, z), false)
	if w.hitMark != 1 {
		t.Fatalf("hitMark = %v, want 1 after a fresh break", w.hitMark)
	}
	toward := 0
	for _, s := range w.shards {
		if s.vel.Z < 0 {
			toward++
		}
	}
	if toward < 3 {
		t.Fatalf("toward-camera streak shards = %d, want at least 3", toward)
	}
	if len(w.shards) < 15 {
		t.Fatalf("shards = %d, want the normal burst plus streaks", len(w.shards))
	}
}

func TestComboScalesBreakPunch(t *testing.T) {
	punch := func(combo int) float64 {
		w := newTestWorld(t, 1)
		w.startRun(0)
		w.combo = combo
		w.hitstop = 0
		w.shake = 0
		z := w.z + 6
		e := &ent{kind: entPane, alive: true, w: 2.0, h: 1.2, cy: -1.2, z: z}
		w.shatter(e, gfx3d.V3(pathX(z), e.cy, z), false)
		return w.hitstop
	}
	low, high := punch(0), punch(40) // 1-ball vs 5-ball fan
	if !(high > low*1.3) {
		t.Fatalf("hit-stop did not grow with the fan: combo 0 = %.4f, combo 40 = %.4f", low, high)
	}
}

func TestChunkDecorations(t *testing.T) {
	w := newTestWorld(t, 1)
	ch := buildChunk(0, &w.arts, 0)
	counts := map[string]int{}
	for _, o := range ch.objs {
		counts[o.Name]++
	}
	want := map[string]int{
		"chunk.beam":   2,
		"chunk.railL":  1,
		"chunk.railR":  1,
		"chunk.inlayL": 1,
		"chunk.inlayR": 1,
		"chunk.halo":   4,
		"chunk.sconce": 4,
	}
	for name, n := range want {
		if counts[name] != n {
			t.Errorf("%s: %d objects, want %d", name, counts[name], n)
		}
	}
}

func TestPostSpeedGrade(t *testing.T) {
	w := newTestWorld(t, 1)
	w.startRun(0)
	w.speed = 2.0
	w.syncScene()
	slow := w.hall.Post
	w.speed = runSpeed
	w.syncScene()
	fast := w.hall.Post
	if !(fast.Bloom > slow.Bloom && fast.Vignette > slow.Vignette && fast.Saturation > slow.Saturation) {
		t.Fatalf("speed grade did not rise with speed: slow=%+v fast=%+v", slow, fast)
	}
	if fast.Bloom-slow.Bloom > 0.2 {
		t.Fatalf("speed grade too strong: bloom jumped %.2f", fast.Bloom-slow.Bloom)
	}
}
