package game

// The bot is the demo player used by captures, soak runs and `-auto`: it aims
// at the nearest glass that is in (or is about to sweep into) the player's
// column, otherwise at the nearest crystal or power-up, otherwise at any glass
// worth breaking. It leads every shot for gravity, for a sliding or swinging
// pane's motion, and for a gate's clock; it fires once the crosshair sits on
// the aim point. It reads only game state, so a bot run is also the cheapest
// end-to-end test of the rules.

import (
	"math"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// moverOffAt is where a sliding or swinging pane will be `t` seconds from now.
func moverOffAt(e *ent, t float64) float64 {
	return e.off + e.amp*math.Sin(e.phase+e.freq*t)
}

// sweepers are the glass pieces whose column changes over time.
func sweeper(e *ent) bool { return e.kind == entMover || e.kind == entPendulum }

func (w *World) botThink(dt float64) {
	if w.state != stateRun {
		return
	}
	var target *ent
	bestZ := math.Inf(1)
	panic := false // a pane inside a couple of seconds: shoot even with a sloppy aim

	// 1) Anything that will be in the player's column by the time the player
	// gets there. A sweeper is checked at arrival ± a beat, because it can
	// sweep into the lane while the player is busy elsewhere; a gate is a
	// threat only if its clock says closed when the player reaches it.
	for _, e := range w.lvl.ents {
		if !e.alive || !e.kind.glass() || e.ghost {
			continue
		}
		dz := e.z - w.z
		if dz < 0.7 || dz > 34 || dz >= bestZ {
			continue
		}
		if e.cy-e.h/2 >= playerBotY || e.cy+e.h/2 <= playerTopY {
			continue
		}
		tP := dz / math.Max(w.speed, 3.5)
		if e.kind == entGate {
			closed := false
			for _, k := range []float64{-0.18, 0, 0.18} {
				if !gateGhostAt(e, tP+k) {
					closed = true
				}
			}
			if closed && dz < bestZ {
				bestZ, target = dz, e
			}
			continue
		}
		if !sweeper(e) {
			if e.overlapsPlayerCol() && dz < bestZ {
				bestZ, target = dz, e
			}
			continue
		}
		hits := false
		for _, k := range []float64{-0.22, 0, 0.22} {
			if math.Abs(moverOffAt(e, tP+k)) < playerHalf+e.w/2 {
				hits = true
			}
		}
		if hits && dz < bestZ {
			bestZ, target = dz, e
		}
	}
	if target != nil && bestZ < math.Max(w.speed, 3.5)*1.6 {
		panic = true
	}

	// 2) Crystals and power-ups within reach.
	if target == nil {
		bestZ = math.Inf(1)
		for _, e := range w.lvl.ents {
			if !e.alive || (e.kind != entCrystal && e.kind != entPower) {
				continue
			}
			dz := e.z - w.z
			if dz < 1.6 || dz > 28 || dz >= bestZ {
				continue
			}
			bestZ, target = dz, e
		}
	}
	// 3) Any glass ahead that is worth a ball: not a gate that will be open on
	// arrival (it would waste the shot), not a ghost.
	if target == nil {
		bestZ = math.Inf(1)
		for _, e := range w.lvl.ents {
			if !e.alive || !e.kind.glass() || e.ghost {
				continue
			}
			dz := e.z - w.z
			if dz < 2.0 || dz > 20 || dz >= bestZ {
				continue
			}
			if e.kind == entGate {
				tP := dz / math.Max(w.speed, 3.5)
				if gateGhostAt(e, tP-0.2) && gateGhostAt(e, tP) && gateGhostAt(e, tP+0.2) {
					continue
				}
			}
			bestZ, target = dz, e
		}
	}
	if target == nil {
		w.aim.X += (viewW*0.5 - w.aim.X) * math.Min(1, dt*5)
		w.aim.Y += (viewH*0.5 - w.aim.Y) * math.Min(1, dt*5)
		return
	}

	dz := target.z - w.z
	// Where the pane will be when the ball arrives, not where it is now.
	tB := math.Max(dz-0.95, 0.5) / ballSpeed
	off := target.curOff
	if sweeper(target) {
		off = moverOffAt(target, tB)
	}
	tx := pathX(target.z) + off
	ty := target.cy
	// Gravity lead: over the flight the ball drops half a g t^2, so aim that
	// much higher (world +Y is down).
	ty -= 0.5 * ballGrav * tB * tB
	sx, sy, ok := w.project(gfx3d.V3(tx, ty, target.z))
	if !ok {
		return
	}
	k := math.Min(1, dt*20)
	w.aim.X += (sx - w.aim.X) * k
	w.aim.Y += (sy - w.aim.Y) * k
	w.aim.X = clampF(w.aim.X, 4, viewW-4)
	w.aim.Y = clampF(w.aim.Y, 4, viewH-4)

	tol := 4.5
	if panic {
		tol = 9.0
	}
	// One ball at a time per target: a ball needs tB (+ margin) to arrive, and
	// a second one thrown at the same pane is a ball wasted.
	if w.botTarget == target {
		if w.t-w.botShotT < tB+0.30 || !target.alive {
			return
		}
	}
	if w.cool <= 0 && math.Abs(sx-w.aim.X) < tol && math.Abs(sy-w.aim.Y) < tol && dz < 26 {
		w.pressed["fire"] = true
		w.botTarget = target
		w.botShotT = w.t
	}
}
