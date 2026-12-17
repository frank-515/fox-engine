package game

// Balls and the rules that hang off them, which are Smash Hit's rules entire:
// one ball per shot, an arc under gravity, bounces off the hall, shatter glass
// on contact and keep flying; crystals pay balls back and build a streak that
// widens the next shot into a fan; touch a pane you did not break and it costs
// ten; at zero the run ends.

import (
	"math"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

const (
	ballR       = 0.11
	ballSpeed   = 36.0
	ballGrav    = 5.4
	ballRest    = 0.55
	ballLife    = 3.0
	ballCost    = 1
	hitPenalty  = 10
	startBalls  = 25
	maxBalls    = 99
	maxMulti    = 5
	comboStep   = 10
	powerDur    = 6.0
	shieldDur   = 8.0
	blastRadius = 2.3
	slowFactor  = 0.55
)

// coreChain is a pending collapse: when t reaches zero every glass block of
// the tower at z (within coreRadius of pos) shatters at once.
type coreChain struct {
	pos gfx3d.Vec3
	z   float64
	t   float64
}

type ball struct {
	pos, vel, prev gfx3d.Vec3
	age            float64
	dead           bool
	obj            *gfx3d.Object
	ghost, ghost2  *gfx3d.Object // bright mid-trail and a faint long tail
}

// multiball is how many balls the next shot throws: one, plus one for every
// ten crystals in the current streak, up to five.
func (w *World) multiball() int {
	n := 1 + w.combo/comboStep
	if n > maxMulti {
		n = maxMulti
	}
	return n
}

// aimDir turns a point on the logical canvas into a unit direction in world
// space, through the camera that is drawing this frame.
func (w *World) aimDir(px, py float64) gfx3d.Vec3 {
	right, up, fwd := w.cam.Basis()
	aspect := float64(viewW) / float64(viewH)
	th := math.Tan(w.cam.FOV * 0.5)
	dx := (px - viewW*0.5) / (viewW * 0.5) * th * aspect
	dy := (py - viewH*0.5) / (viewH * 0.5) * th
	return fwd.Add(right.Scale(dx)).Sub(up.Scale(dy)).Normalize()
}

// project maps a world point to the logical canvas. ok is false behind the eye.
func (w *World) project(p gfx3d.Vec3) (x, y float64, ok bool) {
	right, up, fwd := w.cam.Basis()
	d := p.Sub(w.cam.Pos)
	z := d.Dot(fwd)
	if z < 0.2 {
		return 0, 0, false
	}
	aspect := float64(viewW) / float64(viewH)
	th := math.Tan(w.cam.FOV * 0.5)
	x = viewW*0.5 + d.Dot(right)/(z*th*aspect)*(viewW*0.5)
	y = viewH*0.5 - d.Dot(up)/(z*th)*(viewH*0.5)
	return x, y, true
}

// shoot fires one volley toward the crosshair (or the tapped point). It always
// costs one ball, however many the fan throws.
func (w *World) shoot() {
	if w.cool > 0 {
		return
	}
	free := w.power == powerInfinite || w.mode == modeZen
	if w.balls < ballCost && !free {
		// Empty hand: a dry pull. No ball, no cooldown, but the reticle and
		// a small tick say the click registered instead of dying silently.
		w.dryT = 1
		if w.recoil < 0.35 {
			w.recoil = 0.35
		}
		w.audioPlay(sndBounce, 0.30)
		return
	}
	n := w.multiball()
	if w.settings.AimAssist > 0 {
		w.applyAimAssist()
	}
	if !free {
		w.balls -= ballCost
	}
	w.cool = 0.17
	w.ballsFired++
	w.recoil = 1
	w.fovKick = math.Min(1.3, w.fovKick+0.55)
	w.audioPlay(sndThrow, 0.55)

	_, _, fwd := w.cam.Basis()
	spread := 15.0 // logical pixels between fan members
	for i := 0; i < n; i++ {
		ax := w.aim.X + (float64(i)-float64(n-1)*0.5)*spread
		dir := w.aimDir(ax, w.aim.Y)
		// The ball leaves along the crosshair ray itself, just in front of the
		// eye, so the reticle tells the truth about where it starts (gravity
		// bends it afterwards, as it should).
		origin := w.cam.Pos.Add(dir.Scale(0.95))
		vel := dir.Scale(ballSpeed).Add(fwd.Scale(1.5)) // a hair faster than the aim vector
		if i == 0 {
			// One short muzzle flare ahead of the lens: the shot has a source.
			w.spawnBurst(origin, 0.16, 0.66, 0.07, colorOf(255, 246, 220, 255))
		}
		w.spawnBall(origin, vel)
	}
	if w.multiball() >= 5 {
		w.unlockAch(achMulti5)
	}
	if w.balls <= 0 && !free {
		// The last ball has left the hand: by the original's rule, that is the end.
		w.gameOver()
	}
}

// applyAimAssist snaps the crosshair onto the closest intact glass within the
// assist radius (18 px small, 38 px large) before a volley leaves.
func (w *World) applyAimAssist() {
	if w.settings.AimAssist <= 0 {
		return
	}
	rad := 18.0
	if w.settings.AimAssist >= 2 {
		rad = 38.0
	}
	bestD := rad
	found := false
	var bx, by float64
	for _, e := range w.lvl.ents {
		if !e.alive || e.kind == entCrystal || e.kind == entPower {
			continue
		}
		if e.z < w.z+1.5 || e.z > w.z+22 {
			continue
		}
		x, y, ok := w.project(gfx3d.V3(pathX(e.z)+e.curOff, e.cy, e.z))
		if !ok {
			continue
		}
		d := math.Hypot(x-w.aim.X, y-w.aim.Y)
		if d < bestD {
			bestD, bx, by, found = d, x, y, true
		}
	}
	if found {
		w.aim.X, w.aim.Y = bx, by
	}
}

func (w *World) spawnBall(origin, vel gfx3d.Vec3) {
	lk := w.look()
	obj := &gfx3d.Object{
		Name: "ball", Billboard: true, Mat: w.arts.ballMats[lk.ball%len(w.arts.ballMats)],
		Scale: gfx3d.V3(0.31, 0.31, 0), Pos: origin,
	}
	ghostCol := colorOf(200, 230, 255, 60)
	ghostSize := 0.42
	switch lk.trail {
	case 1:
		ghostCol = colorOf(255, 214, 130, 72)
		ghostSize = 0.44
	case 2:
		ghostCol = colorOf(170, 240, 255, 55)
		ghostSize = 0.54
	}
	ghost := &gfx3d.Object{
		Name: "ball.ghost", Billboard: true,
		Mat:   gfx3d.Material{Texture: w.arts.glow, Color: ghostCol, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true},
		Scale: gfx3d.V3(ghostSize, ghostSize, 0), Pos: origin,
	}
	tail := ghostCol
	tail.A = ghostCol.A / 2
	ghost2 := &gfx3d.Object{
		Name: "ball.ghost2", Billboard: true,
		Mat:   gfx3d.Material{Texture: w.arts.glow, Color: tail, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true},
		Scale: gfx3d.V3(ghostSize*1.8, ghostSize*1.8, 0), Pos: origin,
	}
	w.ballsInFlight = append(w.ballsInFlight, &ball{pos: origin, vel: vel, prev: origin, obj: obj, ghost: ghost, ghost2: ghost2})
}

func (w *World) updateBalls(dt float64) {
	for _, b := range w.ballsInFlight {
		if b.dead {
			continue
		}
		b.age += dt
		if b.age > ballLife || b.pos.Z < w.z-2 || b.pos.Z > w.z+viewAhead+8 {
			b.dead = true
			continue
		}
		prev := b.pos
		b.prev = prev
		b.vel.Y += ballGrav * dt
		b.pos = prev.Add(b.vel.Scale(dt))

		// Entities first: a ball crossing a sheet at 36 m/s moves ~0.6 m a frame,
		// so the test is swept along z between the two positions, never a point.
		w.ballHitsEntities(b, prev)

		// Then the hall itself: slide back inside and reflect.
		cx := pathX(b.pos.Z)
		if lo := cx - halfW + ballR; b.pos.X < lo {
			b.pos.X = lo
			if b.vel.X < 0 {
				b.vel.X = -b.vel.X * ballRest
				w.ballSpark(b.pos, gfx3d.V3(1, 0, 0))
			}
		}
		if hi := cx + halfW - ballR; b.pos.X > hi {
			b.pos.X = hi
			if b.vel.X > 0 {
				b.vel.X = -b.vel.X * ballRest
				w.ballSpark(b.pos, gfx3d.V3(-1, 0, 0))
			}
		}
		if b.pos.Y > -ballR {
			b.pos.Y = -ballR
			if b.vel.Y > 0 {
				b.vel.Y = -b.vel.Y * ballRest
				w.ballSpark(b.pos, gfx3d.V3(0, -1, 0))
			}
		}
		if top := ceilY + ballR; b.pos.Y < top {
			b.pos.Y = top
			if b.vel.Y < 0 {
				b.vel.Y = -b.vel.Y * ballRest
				w.ballSpark(b.pos, gfx3d.V3(0, 1, 0))
			}
		}
	}
	// Compact dead balls.
	keep := w.ballsInFlight[:0]
	for _, b := range w.ballsInFlight {
		if !b.dead {
			keep = append(keep, b)
		}
	}
	w.ballsInFlight = keep
}

// ballHitsEntities tests the ball's swept segment against every entity whose z
// the segment crosses.
func (w *World) ballHitsEntities(b *ball, prev gfx3d.Vec3) {
	dz := b.pos.Z - prev.Z
	if dz <= 1e-6 {
		return
	}
	for _, e := range w.lvl.ents {
		if !e.alive || e.ghost || e.z < prev.Z-0.1 || e.z > b.pos.Z+0.1 {
			continue
		}
		t := clamp01((e.z - prev.Z) / dz)
		p := prev.Add(b.pos.Sub(prev).Scale(t))
		off := p.X - pathX(e.z)
		if math.Abs(off-e.curOff) > e.w/2+ballR {
			continue
		}
		if p.Y < e.cy-e.h/2-ballR || p.Y > e.cy+e.h/2+ballR {
			continue
		}
		switch {
		case e.kind == entCore && e.hp > 1:
			// The tower's core takes several hits: crack it, slow the ball a
			// touch, and let it fly on. The pop says how many hits are left.
			e.hp--
			w.spawnPop(gfx3d.V3(p.X, e.cy-0.55, e.z), e.hpLabel(), colorOf(255, 226, 150, 255))
			w.spawnBurst(gfx3d.V3(p.X, p.Y, e.z), 0.35, 1.9, 0.18, colorOf(255, 240, 200, 255))
			w.audioPlay(sndShatters[w.rng.Intn(len(sndShatters))], 0.55)
			w.shake = math.Min(1, w.shake+0.08)
			if w.hitstop < 0.018 {
				w.hitstop = 0.018
			}
			b.vel = b.vel.Scale(0.80)
		case e.kind.glass():
			w.shatter(e, p, false)
			if e.kind == entPillar {
				b.vel = b.vel.Scale(0.95) // a rod is barely there
			} else {
				b.vel = b.vel.Scale(0.86)
			}
		case e.kind == entCrystal:
			w.collectCrystal(e, p)
		case e.kind == entPower:
			w.collectPower(e, p)
		}
		// The entity is gone either way; if it was ink, the ball passes on.
	}
}

// hpLabel is what a cracked core shows: the hits it still needs.
func (e *ent) hpLabel() string { return itoa(maxInt(e.hp, 1)) }

// ballSpark is the tiny reward for a bank shot: a few cold specks at the wall.
func (w *World) ballSpark(pos, normal gfx3d.Vec3) {
	col := colorOf(205, 232, 255, 255)
	for i := 0; i < 3; i++ {
		v := normal.Scale(1.2 + w.rng.Float64()*1.6).Add(gfx3d.V3(
			(w.rng.Float64()-0.5)*2.0, (w.rng.Float64()-0.5)*2.0, (w.rng.Float64()-0.5)*2.0))
		w.spawnShard(pos, v, 0.07+w.rng.Float64()*0.07, 0.28+w.rng.Float64()*0.12, col)
	}
	w.audioPlay(sndBounce, 0.22)
}

// shatter breaks a pane or block into shards and marks the hit.
func (w *World) shatter(e *ent, hit gfx3d.Vec3, chained bool) {
	if !e.alive {
		return
	}
	e.alive = false
	w.smashed++
	w.unlockAch(achFirstBreak)
	w.smashMilestones()

	cx := pathX(e.z) + e.curOff
	col := w.zoneGlass()
	n := 15
	loud := 0.8
	switch e.kind {
	case entBlock, entCross, entCore:
		n = 12
	case entMover, entStack, entPendulum:
		n = 16
	case entPillar:
		n = 6
		loud = 0.5
	case entGate:
		n = 26
		loud = 1.0
	case entCoreBlock:
		n = 12
	}
	for i := 0; i < n; i++ {
		// Sample a point on the sheet and blow it away from the hit point.
		px := cx + (w.rng.Float64()-0.5)*e.w
		py := e.cy + (w.rng.Float64()-0.5)*e.h
		p := gfx3d.V3(px, py, e.z)
		d := p.Sub(hit)
		vel := gfx3d.V3(d.X*2.4+(w.rng.Float64()-0.5)*2.2, d.Y*2.2+(w.rng.Float64()-0.5)*2.2-0.4, 1.6+w.rng.Float64()*4.5)
		sz := 0.10 + w.rng.Float64()*0.22
		if e.kind == entBlock || e.kind == entStack || e.kind == entCross || e.kind == entCore || e.kind == entCoreBlock {
			sz *= 0.85
		}
		if e.kind == entPillar {
			sz *= 0.7
		}
		life := 0.55 + w.rng.Float64()*0.45
		w.spawnShard(p, vel, sz, life, col)
	}
	// A few longer "streak" shards thrown back towards the camera so the break
	// flies past the player's face instead of staying in the distance.
	for i := 0; i < 3; i++ {
		px := cx + (float64(i)-1)*e.w*0.28
		py := e.cy + (float64(i)-1)*e.h*0.22
		vel := gfx3d.V3((float64(i)-1)*1.4, -0.6-float64(i)*0.3, -(4.2 + float64(i)*1.7))
		w.spawnShard(gfx3d.V3(px, py, e.z), vel, 0.14+0.04*float64(i), 0.42+0.08*float64(i), colorOf(235, 250, 255, 255))
	}
	flash := colorOf(uint8(minInt(255, int(col.R)+70)), uint8(minInt(255, int(col.G)+40)), 255, 255)
	burst := 0.5
	if e.kind == entGate || e.kind == entCore {
		burst = 0.85
	}
	if e.kind == entPillar {
		burst = 0.34
	}
	w.spawnBurst(gfx3d.V3(cx, e.cy, e.z), burst, burst*6.4, 0.20, flash)
	if !chained {
		w.hitMark = 1
		w.audioPlay(sndShatters[w.rng.Intn(len(sndShatters))], loud)
		// A wide fan (multiball) hits harder: the streak literally adds punch.
		tier := float64(w.multiball() - 1)
		w.shake = math.Min(1, w.shake+0.12+0.03*tier)
		w.whiteFlash = math.Min(0.5, w.whiteFlash+0.05)
		// Hit-stop: a breath of frozen time on the big pieces, a single frame
		// on a plain pane, so every connection has weight without stuttering.
		hs := 0.022
		switch e.kind {
		case entGate, entCore, entStack, entMover, entPendulum:
			hs = 0.050
		case entPillar:
			hs = 0.012
		}
		hs *= 1 + 0.12*tier
		if w.hitstop < hs {
			w.hitstop = hs
		}
	} else {
		w.audioPlay(sndShatters[w.rng.Intn(len(sndShatters))], 0.45)
	}
	// The tower's core: breaking it brings the whole nine-block wall down a
	// heartbeat later.
	if e.kind == entCore {
		w.chains = append(w.chains, coreChain{pos: gfx3d.V3(cx, e.cy, e.z), z: e.z, t: coreDelay})
	}
	// Blast: every other glass close enough goes with it.
	if w.power == powerBlast {
		c := gfx3d.V3(cx, e.cy, e.z)
		for _, o := range w.lvl.ents {
			if o == e || !o.alive || !o.kind.glass() {
				continue
			}
			d := gfx3d.V3(pathX(o.z)+o.curOff, o.cy, o.z).Sub(c)
			if d.Len() < blastRadius {
				w.shatter(o, gfx3d.V3(pathX(o.z)+o.curOff, o.cy, o.z), true)
			}
		}
	}
}

// updateChains ticks the pending tower collapses; each one takes every core
// block still standing in its tower.
func (w *World) updateChains(dt float64) {
	keep := w.chains[:0]
	for _, c := range w.chains {
		c.t -= dt
		if c.t <= 0 {
			for _, o := range w.lvl.ents {
				if !o.alive || o.kind != entCoreBlock {
					continue
				}
				if math.Abs(o.z-c.z) > 0.05 {
					continue
				}
				if math.Abs(pathX(o.z)+o.curOff-c.pos.X) > coreRadius {
					continue
				}
				w.shatter(o, gfx3d.V3(pathX(o.z)+o.curOff, o.cy, o.z), true)
			}
			w.audioPlay(sndShatters[2], 0.7)
			w.shake = math.Min(1, w.shake+0.3)
			w.whiteFlash = math.Min(0.6, w.whiteFlash+0.18)
			if w.hitstop < 0.07 {
				w.hitstop = 0.07
			}
			continue
		}
		keep = append(keep, c)
	}
	w.chains = keep
}

func (w *World) collectCrystal(e *ent, p gfx3d.Vec3) {
	e.alive = false
	w.combo++
	if w.combo > w.bestCombo {
		w.bestCombo = w.combo
	}
	w.comboMilestones()
	w.crystals++
	before := w.balls
	w.balls = minInt(maxBalls, w.balls+e.value)
	if w.balls > before {
		w.ballGainT = 1
	}
	w.hitMark = math.Max(w.hitMark, 0.6)
	gain := e.value
	col := colorOf(150, 235, 255, 255)
	if e.big {
		col = colorOf(255, 240, 200, 255)
	}
	w.spawnPop(gfx3d.V3(p.X, e.cy-0.35, e.z), "+"+itoa(gain), col)
	w.spawnBurst(gfx3d.V3(p.X, e.cy, e.z), 0.4, 2.2, 0.22, col)
	for i := 0; i < 6; i++ {
		v := gfx3d.V3((w.rng.Float64()-0.5)*3.5, (w.rng.Float64()-0.5)*3.5, 1.5+w.rng.Float64()*2.5)
		w.spawnShard(gfx3d.V3(p.X, e.cy, e.z), v, 0.09+w.rng.Float64()*0.10, 0.35+w.rng.Float64()*0.2, col)
	}
	// Each ten in the streak widens the next volley; the chime climbs with it.
	tier := w.combo / comboStep
	if tier > len(sndCrystals)-1 {
		tier = len(sndCrystals) - 1
	}
	w.audioPlay(sndCrystals[tier], 0.7)
	if w.combo%comboStep == 0 {
		w.toast(w.tr("toast.multiball", w.multiball()))
		w.whiteFlash = math.Min(0.8, w.whiteFlash+0.22)
		w.fovKick = math.Min(1.3, w.fovKick+0.7)
		if w.hitstop < 0.05 {
			w.hitstop = 0.05
		}
	}
}

func (w *World) collectPower(e *ent, p gfx3d.Vec3) {
	e.alive = false
	w.power = e.power
	w.powerT = powerDuration(e.power)
	w.hitMark = 1
	col := powerColor(e.power)
	w.spawnPop(gfx3d.V3(p.X, e.cy-0.4, e.z), w.powerName(e.power), col)
	w.spawnBurst(gfx3d.V3(p.X, e.cy, e.z), 0.5, 3.4, 0.30, col)
	w.audioPlay(sndPower, 0.8)
	w.fovKick = math.Min(1.3, w.fovKick+0.9)
	if w.hitstop < 0.04 {
		w.hitstop = 0.04
	}
	w.toast(w.powerName(e.power))
}

// powerDuration is how long a power-up lasts: the shield keeps a little longer
// than the others, because it only pays out when the player makes a mistake.
func powerDuration(p powerKind) float64 {
	if p == powerShield {
		return shieldDur
	}
	return powerDur
}

// collide is what happens when the player meets an unbroken pane: ten balls,
// the streak gone, a jolt through the camera, and the glass finally gives.
// With a shield up the glass breaks, the shield is spent, and nothing is lost;
// in zen mode there is no penalty at all.
func (w *World) collide(e *ent) {
	e.alive = false
	cx := pathX(e.z) + e.curOff
	if w.mode == modeZen {
		w.shatterPassive(e, gfx3d.V3(cx, e.cy, e.z))
		w.invuln = 0.7
		w.hitFlash = 0.25
		w.shake = math.Min(1, w.shake+0.12)
		w.dip = 0.5
		if w.hitstop < 0.03 {
			w.hitstop = 0.03
		}
		w.audioPlay(sndShatters[w.rng.Intn(len(sndShatters))], 0.6)
		return
	}
	if w.power == powerShield {
		w.power = powerNone
		w.powerT = 0
		w.invuln = 0.7
		w.shieldFlash = 1
		w.shake = math.Min(1, w.shake+0.2)
		if w.hitstop < 0.06 {
			w.hitstop = 0.06
		}
		w.spawnBurst(gfx3d.V3(cx, e.cy, e.z), 0.9, 4.6, 0.32, powerColor(powerShield))
		w.spawnPop(gfx3d.V3(cx, e.cy-0.3, e.z), w.powerName(powerShield), powerColor(powerShield))
		w.shatterPassive(e, gfx3d.V3(cx, e.cy, e.z))
		w.unlockAch(achShieldSave)
		w.audioPlay(sndShield, 0.9)
		return
	}
	w.runHits++
	w.combo = 0
	w.invuln = 0.7
	w.hitFlash = 1
	w.shake = 1
	w.dip = 1
	if w.hitstop < 0.09 {
		w.hitstop = 0.09
	}
	w.spawnBurst(gfx3d.V3(cx, e.cy, e.z), 0.8, 4.2, 0.30, colorOf(255, 120, 100, 255))
	for i := 0; i < 16; i++ {
		p := gfx3d.V3(cx+(w.rng.Float64()-0.5)*e.w, e.cy+(w.rng.Float64()-0.5)*e.h, e.z)
		v := gfx3d.V3((w.rng.Float64()-0.5)*5, (w.rng.Float64()-0.5)*5, 2+w.rng.Float64()*5)
		w.spawnShard(p, v, 0.10+w.rng.Float64()*0.22, 0.5+w.rng.Float64()*0.4, colorOf(255, 170, 140, 255))
	}
	if w.power != powerInfinite {
		w.balls -= hitPenalty
		w.spawnPop(gfx3d.V3(cx, e.cy-0.3, e.z), "-"+itoa(hitPenalty), colorOf(255, 120, 110, 255))
	}
	w.audioPlay(sndHit, 0.95)
	if w.balls <= 0 {
		w.balls = 0
		w.gameOver()
	}
}

// shatterPassive breaks a pane the player walked into as if a ball had hit it
// at its centre, without the ball or the blast chain: the cost is handled by
// the caller (shield, zen) and the tower core still collapses.
func (w *World) shatterPassive(e *ent, at gfx3d.Vec3) {
	if !e.alive {
		return
	}
	if e.kind == entCore {
		e.hp = 0
	}
	w.shatter(e, at, false)
}

// shieldActive reports whether a shield is up.
func (w *World) shieldActive() bool { return w.power == powerShield && w.powerT > 0 }
