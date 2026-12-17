package game

// Simulation for Ember Ring: the player, the fire, four kinds of enemy and the
// five encounters. Everything here is a pure function of (dt, input) — no global
// rand, no time.Now — so a seed plus an input log is the whole game state.

import (
	"image/color"
	"math"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/i18n"
)

// states
const (
	stateTitle = iota
	statePlay
	stateDead
	stateWon
)

// enemy kinds
const (
	kindBug = iota
	kindHound
	kindGuard
	kindBoss
)

// The three verbs, as names rather than as strings. Every read of an action goes
// through these constants, and actions_test asserts each one is bound in the
// table — a rename that misses a reader is then a failing test instead of a
// player whose attack silently does nothing.
const (
	actAttack = "attack"
	actDash   = "dash"
	actFire   = "fire"
	actForm   = "form"
)

// player verbs and their numbers. The feel of the game is these numbers, so they
// live in one block instead of being sprinkled through the update.
const (
	playerSpeed   = 3.3
	playerHP      = 6
	dashSpeed     = 9.0
	dashTime      = 0.16
	dashCool      = 0.42
	dashInvuln    = 0.20
	atkWindup     = 0.10
	atkActive     = 0.13
	atkReach      = 1.85
	atkArc        = 1.45 // radians either side of the facing
	atkDamage     = 3
	atkKnock      = 4.2
	fireCount     = 4
	fireRecharge  = 2.3
	fireLife      = 9.0
	fireRadius    = 2.7
	fireBurn      = 2.4 // hp per second inside the fire
	maxFires      = 12  // live patches of fire; a wall spends three at once
	shotSpeed     = 8.4
	shotTravel    = 0.62
	hurtInvuln    = 0.55
	retryDelay    = 1.25
	bossSnuffCD   = 5.6
	bossSnuffCD2  = 3.9 // phase 2 snuffs faster: the light goes out for good
	ashCD         = 4.4 // gap between phase-2 ash rings
	ashTelegraph  = 0.55
	ashShots      = 12
	ashShotSpeed  = 4.6
	ashShotLife   = 0.95
	bossChargeCD  = 3.4
	bossChargeDur = 0.42
	bossChargeSpd = 6.2

	// Feel, as numbers.
	//
	// bufferWindow is how long a press stays alive after the button went down: a
	// player who swings 40 ms too early, while the last swing is still in its
	// recovery, is pressing at the right moment in their own head and should not
	// be told "no". 0.14s is roughly two frames of perception either side.
	bufferWindow = 0.14
	// lungeDist is the step the fox takes into a swing. Without it a swing is an
	// animation on the spot; with it the attack has a direction you can feel, and
	// stepping out of a swing is a real commitment.
	lungeDist = 0.22
	// mobFade is how long a kill stays on screen while it dissolves. Long enough
	// to read what died, short enough that a crowd never turns into ghosts.
	mobFade = 0.26
)

type player struct {
	pos     core.Vec2
	form    int // which fire the player throws; see fireForms
	face    core.Vec2
	hp      int
	charges int
	chargeT float64
	dashT   float64
	dashCD  float64
	atkT    float64
	atkWind float64
	atkHit  bool
	// Buffered presses: the button is down, the verb is not available yet.
	bufAtk, bufDash, bufFire float64
	// lunge is the distance left of the committed step into the current swing.
	lunge  float64
	invuln float64
	hurtT  float64
}

type fire struct {
	pos  core.Vec2
	life float64
	age  float64
	r    float64 // burn/light radius, in world units
	burn float64 // hp per second at the centre
}

// fireForms is the two shapes a thrown fire can take. Same resource, two verbs:
// the pool is where you stand and fight, the wall is where you refuse to let the
// crowd come from. Order is the file format for replays (form is in the mask), so
// append only.
var fireForms = []struct {
	key  string // i18n key for the HUD chip
	r    float64
	life float64
	burn float64
}{
	{key: i18n.Key("ember.form.pool"), r: fireRadius, life: fireLife, burn: fireBurn},
	// A wall is three short-lived patches at right angles to the throw: wider
	// denial, half the total life, hotter per patch so it still kills.
	{key: i18n.Key("ember.form.wall"), r: 1.5, life: 4.6, burn: fireBurn * 1.45},
}

// brazier is a standing fire the arena owns: the boss can put it out, and it
// relights on its own, so the fight has a floor to fall back to.
type brazier struct {
	pos   core.Vec2
	lit   bool
	relit float64
}

type shot struct {
	pos     core.Vec2
	vel     core.Vec2
	life    float64
	hostile bool
}

type mob struct {
	kind   int
	pos    core.Vec2
	vel    core.Vec2
	hp     int
	maxHP  int
	cool   float64
	stun   float64
	tele   float64
	charge float64
	snuff  float64
	burst  float64
	volley float64 // boss phase 2: countdown to the next ash ring
	phase  int
	dead   bool
	fade   float64 // seconds left of the death dissolve; 0 once it is gone
	flash  float64
	side   float64 // -1 or +1: the way this one circles, so a pack fans out
}

// ring is one expanding ground shock: a fire landing, a hit landing, the boss
// coming down. Drawn as an additive quad lying on the floor, so it costs one
// draw call and no particles.
type ring struct {
	pos       core.Vec2
	life, max float64
	size      float64 // final radius in world units
	col       color.RGBA
}

type spark struct {
	pos  core.Vec2
	vel  core.Vec2
	life float64
	max  float64
	size float64
	col  color.RGBA
	// rise lifts the spark off the floor over its life, in world units. A hit
	// spark stays at knee height; a brazier ember climbs and goes out.
	rise float64
}

// waveDef is one encounter. at is seconds from the start of the run.
type waveDef struct {
	at     float64
	bugs   int
	hounds int
	guards int
	boss   bool
}

var waves = []waveDef{
	{at: 0.5, bugs: 3},
	{at: 32, bugs: 3, hounds: 2},
	{at: 88, hounds: 5},
	{at: 146, guards: 2},
	{at: 205, boss: true},
}

// lightAt is how brightly a point is lit, 0..1. Gameplay reads it: bugs stiffen
// in light, hounds lose their nerve, and the boss prefers the dark.
func (w *World) lightAt(p core.Vec2) float64 {
	best := 0.0
	for _, f := range w.fires {
		if f.life <= 0 {
			continue
		}
		rad := f.r
		if rad <= 0 {
			rad = fireRadius
		}
		d := dist(p, f.pos)
		if d < rad {
			best = math.Max(best, 1-d/rad)
		}
	}
	for _, b := range w.braziers {
		if !b.lit {
			continue
		}
		d := dist(p, b.pos)
		if d < fireRadius*1.1 {
			best = math.Max(best, 1-d/(fireRadius*1.1))
		}
	}
	return best
}

// burnAt is the damage a point takes per second from standing in fire. It is not
// lightAt: a wall is a bright short-lived line, a pool is a big slow burn, and the
// numbers are per form rather than one global multiplier.
func (w *World) burnAt(p core.Vec2) float64 {
	best := 0.0
	for _, f := range w.fires {
		if f.life <= 0 {
			continue
		}
		rad := f.r
		if rad <= 0 {
			rad = fireRadius
		}
		d := dist(p, f.pos)
		if d >= rad {
			continue
		}
		// Only the inner 60% burns at full rate; the rim is light, not damage.
		k := (1 - d/rad) / 0.4
		if k > 1 {
			k = 1
		}
		b := f.burn
		if b <= 0 {
			b = w.tu.fireBurn
		}
		best = math.Max(best, b*k)
	}
	return best
}

func dist(a, b core.Vec2) float64 {
	dx, dy := a.X-b.X, a.Y-b.Y
	return math.Hypot(dx, dy)
}

func sub(a, b core.Vec2) core.Vec2 { return core.Vec2{X: a.X - b.X, Y: a.Y - b.Y} }
func add(a, b core.Vec2) core.Vec2 { return core.Vec2{X: a.X + b.X, Y: a.Y + b.Y} }
func mul(a core.Vec2, s float64) core.Vec2 {
	return core.Vec2{X: a.X * s, Y: a.Y * s}
}
func norm(a core.Vec2) core.Vec2 {
	l := math.Hypot(a.X, a.Y)
	if l < 1e-6 {
		return core.Vec2{X: 0, Y: 1}
	}
	return core.Vec2{X: a.X / l, Y: a.Y / l}
}

// clampArena keeps an actor inside the room it is actually in. The extent lives
// on the arena definition rather than in a constant because phase three has three
// rooms of three sizes, and a fox that can walk through the wall of two of them is
// the kind of bug a single room never shows.
func (w *World) clampArena(p core.Vec2) core.Vec2 {
	half := w.def.half
	if p.X > half {
		p.X = half
	}
	if p.X < -half {
		p.X = -half
	}
	if p.Y > half {
		p.Y = half
	}
	if p.Y < -half {
		p.Y = -half
	}
	return p
}

// lcg is the game's only source of randomness: a 64-bit linear congruential
// generator, seeded per run. math/rand would work too, but a generator this
// small makes "same seed, same run" a property of the source, not of a version.
type lcg struct{ s uint64 }

func newLCG(seed uint64) *lcg { return &lcg{s: seed*6364136223846793005 + 1442695040888963407} }

func (r *lcg) next() uint64 {
	r.s = r.s*6364136223846793005 + 1442695040888963407
	return r.s >> 17
}

func (r *lcg) float() float64 { return float64(r.next()%1_000_000) / 1_000_000 }

func (r *lcg) rangeF(a, b float64) float64 { return a + (b-a)*r.float() }

// intn is rangeF's integer sibling, for picking one of N things.
func (r *lcg) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.next() % uint64(n))
}

// resetRun puts the run back to frame zero: used by Reset and by "retry".
func (w *World) resetRun() {
	// The run's numbers come from the seed's modifiers. Every reader in this file
	// goes through w.tu, so a modifier is one assignment instead of a branch.
	w.tu = tuneFor(w.mods)
	// Footage, not a duel: in movie mode the fox survives the whole cut, so the
	// trailer is the fight and not a death at second nine. Damage still lands.
	if w.opts.Movie != "" {
		w.tu.hp = 999
	}
	w.p = player{
		pos:     core.Vec2{},
		face:    core.Vec2{X: 0, Y: 1},
		hp:      w.tu.hp,
		charges: w.tu.charges,
		form:    w.opts.Form % len(fireForms),
	}
	w.fires = w.fires[:0]
	w.shots = w.shots[:0]
	w.mobs = w.mobs[:0]
	w.sparks = w.sparks[:0]
	w.braziers = w.braziers[:0]
	for _, p := range w.def.braziers {
		w.braziers = append(w.braziers, brazier{pos: p, lit: !w.tu.noLights})
	}
	w.wave = -1
	w.clock = 0
	w.frame = 0
	w.rpDone = false
	w.desyncs = 0
	w.lastDesync = ""
	if w.opts.Record {
		w.startRecording()
	}
	// Auto, capture and bot runs skip the title: a harness should photograph the
	// fight, not a menu. A replay does not skip it — it plays whatever was
	// recorded, and that recording started wherever its player did.
	if w.opts.Auto || w.opts.Deterministic || w.opts.Bot {
		w.state = statePlay
	} else {
		w.state = stateTitle
	}
	w.stateT = 0
	// The camera is about to be teleported to the middle of the room; the
	// sub-pixel remainder belongs to the old one.
	w.sub.Reset()
	w.kills = 0
	w.hitstop = 0
	w.flash = 0
	w.shake = 0
	w.banner = ""
	w.bannerT = 0
	// Residue from the last run is the classic desync: emberT decides when the
	// next cosmetic spark draws from the generator, so leaving it alone makes two
	// runs of the same seed differ by one random number and everything downstream
	// of it (this bit the duel report for an hour).
	w.emberT = 0
	// The look-ahead is camera state, not run state, and it was the one field
	// that survived a reset: replaying the same seed landed the camera a fraction
	// of a unit off, which is a different picture and a different digest.
	w.lead = core.Vec2{}
	w.rings = w.rings[:0]
	w.dark = false
	for k := range w.held {
		w.held[k] = false
	}
	w.prev = map[string]bool{}
	w.rng = newLCG(w.seed)
	if w.state == statePlay {
		w.say(i18n.T("ember.controls"), 4.0)
	}
}

// The rooms and their braziers live in maps.go: a brazier is part of an arena, not
// of the game.

// say raises a banner: the tutorial line, the wave title, the death line.
func (w *World) say(text string, seconds float64) {
	w.banner = text
	w.bannerT = seconds
}

// stepSim advances the world by dt, which the player loop has already scaled by
// hitstop. It returns nothing: the state lives on the World.
func (w *World) stepSim(dt float64) {
	w.clock += dt
	w.bannerT = math.Max(0, w.bannerT-dt)
	w.flash = math.Max(0, w.flash-dt*3)
	w.shake = math.Max(0, w.shake-dt*22)

	if w.state == stateDead {
		w.stateT += dt
		if w.stateT >= retryDelay {
			w.retryWave()
		}
		w.stepSparks(dt)
		w.stepRings(dt)
		return
	}
	if w.state == stateWon {
		w.stateT += dt
		w.stepSparks(dt)
		w.stepRings(dt)
		return
	}

	w.stepLead(dt)
	w.stepPlayer(dt)
	w.stepFires(dt)
	w.stepShots(dt)
	w.stepMobs(dt)
	w.stepSparks(dt)
	w.stepRings(dt)
	w.stepEmbers(dt)
	w.stepWaves()
}

// stepLead eases the camera's look-ahead toward the current facing. Cutting
// straight to the new direction on every turn is the difference between a camera
// and a head snap; a tenth of a second is enough to feel like following.
func (w *World) stepLead(dt float64) {
	want := core.Vec2{X: w.p.face.X * camLead, Y: w.p.face.Y * camLead}
	k := math.Min(1, dt*7.5)
	w.lead = core.Vec2{
		X: w.lead.X + (want.X-w.lead.X)*k,
		Y: w.lead.Y + (want.Y-w.lead.Y)*k,
	}
}

func (w *World) stepPlayer(dt float64) {
	p := &w.p
	p.invuln = math.Max(0, p.invuln-dt)
	p.hurtT = math.Max(0, p.hurtT-dt)
	p.dashCD = math.Max(0, p.dashCD-dt)
	p.dashT = math.Max(0, p.dashT-dt)
	p.atkT = math.Max(0, p.atkT-dt)
	p.atkWind = math.Max(0, p.atkWind-dt)
	p.bufAtk = math.Max(0, p.bufAtk-dt)
	p.bufDash = math.Max(0, p.bufDash-dt)
	p.bufFire = math.Max(0, p.bufFire-dt)

	// Remember the press before asking whether it can happen this frame. A press
	// that arrives during a wind-up or a dash cooldown is not an error, it is
	// early — and dropping it is the single most common "the game ate my input".
	if w.pressed(actAttack) {
		p.bufAtk = bufferWindow
	}
	if w.pressed(actDash) {
		p.bufDash = bufferWindow
	}
	if w.pressed(actFire) {
		p.bufFire = bufferWindow
	}

	// Recharge: one charge at a time, so a player who throws everything is out of
	// light for a while. That is the cost of the double resource.
	if p.charges < w.tu.charges {
		p.chargeT += dt
		if p.chargeT >= w.tu.recharge {
			p.chargeT = 0
			p.charges++
		}
	}

	var move core.Vec2
	if w.down("move.left") {
		move.X--
	}
	if w.down("move.right") {
		move.X++
	}
	// +Z points at the camera, so "up the room" is -Z: the far wall is `wall.n`
	// at z = -half and it is the top of the picture. Getting this backwards is
	// invisible in code and obvious in the hand, which is why the headless input
	// check holds a direction and reads the position back.
	if w.down("move.up") {
		move.Y--
	}
	if w.down("move.down") {
		move.Y++
	}
	if move.X != 0 || move.Y != 0 {
		move = norm(move)
		p.face = move
	}

	if p.dashT > 0 {
		p.pos = w.clampArena(add(p.pos, mul(p.face, dashSpeed*dt)))
	} else if move.X != 0 || move.Y != 0 {
		p.pos = w.clampArena(add(p.pos, mul(move, w.tu.speed*dt)))
	}

	// The committed step of a swing, spent over the first frames of the wind-up.
	// It runs before the movement branch so a swing still carries even if the
	// player lets go of the stick mid-animation.
	if p.lunge > 0 {
		step := math.Min(p.lunge, 3.4*dt)
		p.lunge -= step
		p.pos = w.clampArena(add(p.pos, mul(p.face, step)))
	}

	if p.bufDash > 0 && p.dashCD <= 0 {
		p.bufDash = 0
		p.dashT = dashTime
		p.dashCD = w.tu.dashCool
		p.invuln = dashInvuln
		// A short streak of sparks left behind: the dash is 0.16s, which at this
		// scale is six pixels, so without a trail it reads as a teleport.
		for i := 0; i < 5; i++ {
			back := mul(p.face, -w.rng.rangeF(0.25, 0.95))
			w.sparks = append(w.sparks, spark{
				pos:  add(p.pos, add(back, core.Vec2{X: w.rng.rangeF(-0.18, 0.18), Y: w.rng.rangeF(-0.18, 0.18)})),
				vel:  mul(p.face, -w.rng.rangeF(0.6, 1.8)),
				life: w.rng.rangeF(0.12, 0.26), max: 0.26,
				size: w.rng.rangeF(0.8, 1.4),
				col:  colEmberMid,
			})
		}
	}

	if p.bufAtk > 0 && p.atkT <= 0 && p.atkWind <= 0 {
		p.bufAtk = 0
		p.atkWind = w.tu.windup
		p.atkT = w.tu.windup + atkActive
		p.atkHit = false
		p.lunge = lungeDist
		w.slashAt(p.atkT - atkActive)
	}

	// Swapping form is free and instant: it is a stance, not a resource. The chip
	// in the HUD and the banner are the whole feedback.
	if w.pressed(actForm) {
		p.form = (p.form + 1) % len(fireForms)
		w.say(i18n.T(fireForms[p.form].key), 1.2)
	}

	if p.bufFire > 0 && p.charges > 0 {
		p.bufFire = 0
		p.charges--
		p.chargeT = 0
		dir := p.face
		w.shots = append(w.shots, shot{
			pos:  add(p.pos, mul(dir, 0.7)),
			vel:  mul(dir, shotSpeed),
			life: shotTravel,
		})
	}
}

// slashAt runs the dagger once, at the moment the swing becomes active: an arc
// in front of the player, damage, knockback and the whole hit package.
func (w *World) slashAt(float64) {
	// The swing is one instant, not a sweep: a 0.13s window at this speed is a few
	// pixels of travel, and resolving it once is what keeps it deterministic.
	w.resolveSlash()
}

// resolveSlash hits every mob inside the arc.
func (w *World) resolveSlash() {
	hit := false
	for _, m := range w.mobs {
		if m.dead {
			continue
		}
		d := sub(m.pos, w.p.pos)
		dd := math.Hypot(d.X, d.Y)
		if dd > atkReach+0.6 {
			continue
		}
		dir := norm(d)
		dot := dir.X*w.p.face.X + dir.Y*w.p.face.Y
		if dd > 0.001 && math.Acos(math.Max(-1, math.Min(1, dot))) > atkArc {
			continue
		}
		w.damageMob(m, w.tu.atkDmg, dir, atkKnock)
		// Weight is per victim: a bug is a tap, the boss is a thud. A killing blow
		// gets one extra beat, so a kill reads as an event and not just a number
		// going down. The stop is a max, never a sum — two hits in one frame must
		// not freeze the game twice as long.
		stop, grade := 0.06, 0.8
		switch m.kind {
		case kindHound:
			stop, grade = 0.075, 1.0
		case kindGuard:
			stop, grade = 0.085, 1.2
		case kindBoss:
			stop, grade = 0.11, 1.6
		}
		if m.dead {
			stop += 0.03
			grade += 0.3
		}
		w.hitstop = math.Max(w.hitstop, stop)
		w.shake = math.Max(w.shake, grade)
		hit = true
	}
	if hit {
		w.flash = math.Max(w.flash, 0.25)
	}
}

func (w *World) damageMob(m *mob, n int, dir core.Vec2, knock float64) {
	m.hp -= n
	m.flash = 0.12
	m.vel = add(m.vel, mul(dir, knock))
	if m.hp <= 0 && !m.dead {
		m.dead = true
		// The body stays on screen for mobFade and dissolves; a mob that vanishes
		// on the frame it dies is the cheapest-looking thing a fight can do.
		m.fade = mobFade
		w.kills++
		if m.kind == kindBoss {
			w.state = stateWon
			w.stateT = 0
			w.say("灯灭了，你还站着。", 6)
			w.finishRun("won")
		}
		for i := 0; i < 14; i++ {
			a := w.rng.rangeF(0, math.Pi*2)
			sp := w.rng.rangeF(1.5, 5.5)
			w.sparks = append(w.sparks, spark{
				pos:  m.pos,
				vel:  core.Vec2{X: math.Cos(a) * sp, Y: math.Sin(a) * sp},
				life: w.rng.rangeF(0.25, 0.6),
				max:  0.6,
				size: w.rng.rangeF(0.9, 2.1),
				col:  colEmberMid,
			})
		}
	}
}

func (w *World) stepFires(dt float64) {
	alive := w.fires[:0]
	for _, f := range w.fires {
		f.life -= dt
		f.age += dt
		if f.life > 0 {
			alive = append(alive, f)
		}
	}
	w.fires = alive

	for i := range w.braziers {
		b := &w.braziers[i]
		if !b.lit {
			b.relit -= dt
			if b.relit <= 0 {
				b.lit = true
			}
		}
	}

	// Fire burns. Every mob inside takes damage over time and is slowed; this is
	// the "light is also a weapon" half of the double resource.
	for _, m := range w.mobs {
		if m.dead {
			continue
		}
		if b := w.burnAt(m.pos); b > 0.35 {
			m.stun = math.Max(m.stun, 0.10)
			m.hp -= int(b * dt * 10)
			if m.hp <= 0 && !m.dead {
				m.dead = true
				w.kills++
			}
		}
	}
}

// ignite lays down the fire the hit leaves behind, in the player's current form.
// Every burn in the game starts here, so the two forms differ in one function.
func (w *World) ignite(at, dir core.Vec2) {
	form := fireForms[w.p.form%len(fireForms)]
	if w.p.form == 0 {
		w.fires = append(w.fires, fire{pos: at, life: form.life, r: form.r, burn: form.burn})
	} else {
		// Perpendicular to the throw, three patches touching, so the wall is a
		// single line the player can stand behind rather than three islands.
		perp := core.Vec2{X: -dir.Y, Y: dir.X}
		for _, o := range []float64{-1.4, 0, 1.4} {
			w.fires = append(w.fires, fire{
				pos: add(at, mul(perp, o)), life: form.life, r: form.r, burn: form.burn,
			})
		}
	}
	if len(w.fires) > maxFires {
		w.fires = w.fires[len(w.fires)-maxFires:]
	}
}

func (w *World) stepShots(dt float64) {
	alive := w.shots[:0]
	for _, s := range w.shots {
		s.life -= dt
		s.pos = add(s.pos, mul(s.vel, dt))

		// The mirror guard turns a shot around. It is the one enemy that punishes
		// "throw first, look later".
		if !s.hostile {
			for _, m := range w.mobs {
				if m.dead || m.kind != kindGuard {
					continue
				}
				if dist(m.pos, s.pos) < 1.5 {
					s.vel = mul(s.vel, -0.85)
					s.hostile = true
					w.sparks = append(w.sparks, spark{pos: s.pos, life: 0.2, max: 0.2, size: 2.0, col: colMirror})
					break
				}
			}
		}

		if s.life > 0 && math.Abs(s.pos.X) < w.def.half+0.5 && math.Abs(s.pos.Y) < w.def.half+0.5 {
			alive = append(alive, s)
			continue
		}
		// Landing.
		if s.hostile {
			if dist(s.pos, w.p.pos) < 1.9 {
				w.hurtPlayer(2, norm(sub(w.p.pos, s.pos)))
			}
			continue
		}
		w.ignite(s.pos, norm(s.vel))
		w.addRing(s.pos, 3.4, 0.42, color.RGBA{255, 150, 70, 255})
		for i := 0; i < 8; i++ {
			a := w.rng.rangeF(0, math.Pi*2)
			w.sparks = append(w.sparks, spark{
				pos:  s.pos,
				vel:  core.Vec2{X: math.Cos(a) * 2.2, Y: math.Sin(a) * 2.2},
				life: 0.35, max: 0.35, size: 1.4, col: colEmberMid,
			})
		}
	}
	w.shots = alive
}

func (w *World) stepMobs(dt float64) {
	for _, m := range w.mobs {
		if m.dead {
			// Dead mobs take no part in the simulation, but their dissolve is
			// advanced here so the picture and the state never drift apart.
			m.fade = math.Max(0, m.fade-dt)
			continue
		}
		m.cool = math.Max(0, m.cool-dt)
		m.stun = math.Max(0, m.stun-dt)
		m.flash = math.Max(0, m.flash-dt)
		lit := w.lightAt(m.pos)
		toP := sub(w.p.pos, m.pos)
		d := math.Hypot(toP.X, toP.Y)
		dir := norm(toP)

		// stand is how close a mob wants to be. Without it every enemy ends up
		// inside the player's silhouette and a fight reads as an empty room.
		stand := 1.35
		speed := 0.0
		switch m.kind {
		case kindBug:
			speed = 1.35
			if lit > 0.3 {
				m.stun = math.Max(m.stun, 0.35)
			}
			// The bug's only move: a telegraphed hop. It waits at the edge of
			// your reach, gathers itself, then throws itself at you.
			if m.tele > 0 {
				m.tele -= dt
				speed = 0
				if m.tele <= 0 {
					m.charge = 0.20
					m.vel = mul(dir, 7.4)
				}
			} else if m.charge > 0 {
				m.charge -= dt
				speed = 0
			} else if d < 2.6 && d > 0.9 && m.cool <= 0.05 {
				m.tele = 0.38
			}
		case kindHound:
			stand = 1.5
			speed = 2.55
			if lit > 0.3 {
				speed *= 0.45
			}
			if m.tele > 0 {
				m.tele -= dt
				speed = 0
				if m.tele <= 0 {
					m.charge = 0.30
					m.vel = mul(dir, 9.2)
				}
			} else if m.charge > 0 {
				m.charge -= dt
				speed = 0
			} else if d < 3.4 && d > 1.2 && lit < 0.3 {
				m.tele = 0.45
			}
		case kindGuard:
			stand = 1.6
			speed = 1.25
		case kindBoss:
			stand = 1.8
			speed = 1.05
			if m.phase == 2 {
				speed = 1.35
			}
			m.snuff -= dt
			m.burst -= dt
			m.volley -= dt
			// Phase 2 is the same boss with a second verb: it gathers itself and
			// throws an ash ring — twelve hostile embers outward, no aiming. It is
			// not a damage race, it is a "stop standing in one place" — the one
			// thing a player does when the room goes dark.
			if m.phase == 2 && m.tele > 0 {
				m.tele -= dt
				speed = 0
				if m.tele <= 0 {
					w.ashRing(m.pos)
					m.volley = ashCD
				}
			} else if m.charge > 0 {
				m.charge -= dt
				speed = 0
			} else if m.phase == 2 && m.volley <= 0 {
				m.tele = ashTelegraph
				speed = 0
			} else if m.burst <= 0 {
				m.charge = bossChargeDur
				m.vel = mul(dir, bossChargeSpd)
				m.burst = bossChargeCD
			}
			if m.snuff <= 0 {
				m.snuff = bossSnuffCD
				if m.phase == 1 && m.hp*2 <= m.maxHP {
					m.phase = 2
					w.dark = true
					w.say(i18n.T("ember.snuff"), 3)
					for i := range w.braziers {
						w.braziers[i].lit = false
						w.braziers[i].relit = 999
					}
					m.snuff = bossSnuffCD2
					m.volley = ashTelegraph // the ring is the phase change's second beat
				} else if m.phase == 2 {
					m.snuff = bossSnuffCD2
				}
				w.snuffFires()
			}
		}

		if m.stun <= 0 && speed > 0 && m.charge <= 0 {
			switch {
			case d > stand:
				m.pos = w.clampArena(add(m.pos, mul(dir, speed*dt)))
			case m.kind != kindBoss:
				// Close enough: circle instead of piling into the fox. The fox
				// can then read three shapes around it and pick a gap.
				side := core.Vec2{X: -dir.Y * m.side, Y: dir.X * m.side}
				m.pos = w.clampArena(add(m.pos, mul(side, speed*0.55*dt)))
			}
		}
		// Charge and knockback both live in vel: it decays fast, so a knockback
		// reads as a shove and not as a slide.
		if m.vel.X != 0 || m.vel.Y != 0 {
			m.pos = w.clampArena(add(m.pos, mul(m.vel, dt)))
			m.vel = mul(m.vel, math.Max(0, 1-dt*9))
			if math.Hypot(m.vel.X, m.vel.Y) < 0.2 {
				m.vel = core.Vec2{}
			}
		}

		// Contact. The bug only lands its bite mid-hop, which is why its reach is
		// generous: a whiffed hop should still feel like it nearly got you.
		reach := 0.72
		dmg := 1
		if m.kind == kindBoss {
			reach, dmg = 1.1, 2
		} else if m.kind == kindGuard {
			reach, dmg = 0.85, 2
		}
		if d < reach && m.cool <= 0 {
			m.cool = 0.9
			w.hurtPlayer(dmg, dir)
		}
	}
	w.spread()
}

// ashRing throws twelve hostile embers outward, evenly spaced. Deterministic in
// angle, so the gaps are the same every time: the ring is a puzzle, not a dice
// roll, and a player can learn the gap and run through it.
func (w *World) ashRing(at core.Vec2) {
	for i := 0; i < ashShots; i++ {
		a := float64(i) / float64(ashShots) * math.Pi * 2
		dir := core.Vec2{X: math.Cos(a), Y: math.Sin(a)}
		w.shots = append(w.shots, shot{
			pos:     add(at, mul(dir, 1.1)),
			vel:     mul(dir, ashShotSpeed),
			life:    ashShotLife,
			hostile: true,
		})
	}
	w.addRing(at, 5.0, 0.5, color.RGBA{150, 140, 190, 255})
	w.shake = math.Max(w.shake, 2.2)
	w.flash = math.Max(w.flash, 0.5)
}

// snuffFires is the boss's whole identity: it does not take your health, it takes
// your light.
func (w *World) snuffFires() {
	if len(w.fires) == 0 {
		return
	}
	for _, f := range w.fires {
		for i := 0; i < 6; i++ {
			a := w.rng.rangeF(0, math.Pi*2)
			w.sparks = append(w.sparks, spark{
				pos:  f.pos,
				vel:  core.Vec2{X: math.Cos(a) * 1.4, Y: math.Sin(a) * 1.4},
				life: 0.5, max: 0.5, size: 1.3, col: color.RGBA{90, 84, 110, 255},
			})
		}
	}
	w.fires = w.fires[:0]
	w.shake = math.Max(w.shake, 1.4)
}

func (w *World) hurtPlayer(n int, dir core.Vec2) {
	if w.p.invuln > 0 || w.state != statePlay {
		return
	}
	w.p.hp -= n
	w.p.invuln = hurtInvuln
	w.p.hurtT = 0.25
	w.p.pos = w.clampArena(sub(w.p.pos, mul(dir, 0.35)))
	w.hitstop = 0.09
	w.shake = math.Max(w.shake, 1.6)
	w.flash = 1
	if w.p.hp <= 0 {
		w.p.hp = 0
		w.deaths++
		w.state = stateDead
		w.stateT = 0
		w.say(i18n.T("ember.dead"), 3)
		w.finishRun("dead")
	}
}

// stepEmbers keeps the braziers alive: a slow, deterministic drizzle of sparks
// that climb out of the lit bowls and die in the dark. It is atmosphere, but it
// is also the cheapest possible cue that a brazier is still lit — the light pool
// says "warm here", the embers say "burning".
func (w *World) stepEmbers(dt float64) {
	w.emberT += dt
	const every = 0.11
	for w.emberT >= every {
		w.emberT -= every
		lit := make([]int, 0, len(w.braziers))
		for i, b := range w.braziers {
			if b.lit {
				lit = append(lit, i)
			}
		}
		if len(lit) == 0 {
			return
		}
		b := w.braziers[lit[w.rng.intn(len(lit))]]
		w.sparks = append(w.sparks, spark{
			pos:  core.Vec2{X: b.pos.X + w.rng.rangeF(-0.35, 0.35), Y: b.pos.Y + w.rng.rangeF(-0.2, 0.2)},
			vel:  core.Vec2{X: w.rng.rangeF(-0.25, 0.25), Y: w.rng.rangeF(-0.25, 0.25)},
			life: w.rng.rangeF(0.9, 1.7), max: 1.7, size: w.rng.rangeF(0.7, 1.3),
			col: colEmberMid, rise: w.rng.rangeF(1.6, 2.6),
		})
	}
	// A soak must not grow this list without bound.
	if len(w.sparks) > 240 {
		w.sparks = w.sparks[len(w.sparks)-240:]
	}
}

func (w *World) addRing(p core.Vec2, size, life float64, col color.RGBA) {
	// Bounded: a long soak must not grow a list of dead circles.
	if len(w.rings) >= 12 {
		w.rings = w.rings[1:]
	}
	w.rings = append(w.rings, ring{pos: p, life: life, max: life, size: size, col: col})
}

func (w *World) stepRings(dt float64) {
	alive := w.rings[:0]
	for _, r := range w.rings {
		r.life -= dt
		if r.life <= 0 {
			continue
		}
		alive = append(alive, r)
	}
	w.rings = alive
}

func (w *World) stepSparks(dt float64) {
	alive := w.sparks[:0]
	for _, s := range w.sparks {
		s.life -= dt
		if s.life <= 0 {
			continue
		}
		s.pos = add(s.pos, mul(s.vel, dt))
		s.vel = mul(s.vel, math.Max(0, 1-dt*3.2))
		alive = append(alive, s)
	}
	w.sparks = alive
}

// stepWaves spawns the next encounter when its clock comes up, and chains them so
// a run always knows what it is doing next.
func (w *World) stepWaves() {
	next := w.wave + 1
	if next < len(w.def.waves) && w.clock >= w.def.waves[next].at {
		w.wave = next
		def := w.def.waves[next]
		w.say(waveTitle(next), 2.6)
		for i := 0; i < def.bugs+w.tu.extra; i++ {
			w.spawn(kindBug)
		}
		for i := 0; i < def.hounds+w.tu.extra; i++ {
			w.spawn(kindHound)
		}
		for i := 0; i < def.guards; i++ {
			w.spawn(kindGuard)
		}
		if def.boss {
			w.spawnBoss()
		}
	}
}

// waveTitle is a switch and not a key built from the index, because the i18n gate
// reads sources: a key assembled at run time is a key nobody can prove exists.
func waveTitle(i int) string {
	switch i {
	case 0:
		return i18n.T("ember.wave.1")
	case 1:
		return i18n.T("ember.wave.2")
	case 2:
		return i18n.T("ember.wave.3")
	case 3:
		return i18n.T("ember.wave.4")
	default:
		return i18n.T("ember.wave.5")
	}
}

func (w *World) spawn(kind int) {
	a := w.rng.rangeF(0, math.Pi*2)
	// Spawn at the edge of the room, not at a fixed distance: the Tomb is five and
	// a half units across and the old radius would have put every hound on top of
	// the fox the moment it arrived.
	r := w.rng.rangeF(w.def.half*0.74, w.def.half*0.94)
	pos := w.clampArena(core.Vec2{X: w.p.pos.X + math.Cos(a)*r, Y: w.p.pos.Y + math.Sin(a)*r})
	m := &mob{kind: kind, pos: pos}
	switch kind {
	case kindBug:
		m.hp, m.maxHP = 4+w.tu.mobHP, 4+w.tu.mobHP
	case kindHound:
		m.hp, m.maxHP = 6+w.tu.mobHP, 6+w.tu.mobHP
	case kindGuard:
		m.hp, m.maxHP = 11+w.tu.mobHP, 11+w.tu.mobHP
	}
	m.side = 1
	if len(w.mobs)%2 == 1 {
		m.side = -1
	}
	w.mobs = append(w.mobs, m)
	w.spread()
}

// spread keeps two mobs from occupying the same point. Just enough so three
// bugs around the fox read as three bugs.
func (w *World) spread() {
	for i := range w.mobs {
		a := w.mobs[i]
		if a.dead {
			continue
		}
		for j := i + 1; j < len(w.mobs); j++ {
			b := w.mobs[j]
			if b.dead {
				continue
			}
			d := sub(a.pos, b.pos)
			dist := math.Hypot(d.X, d.Y)
			if dist >= 1.0 {
				continue
			}
			if dist < 0.01 {
				d = core.Vec2{X: 1}
				dist = 1
			}
			push := mul(norm(d), (1.0-dist)*0.5)
			a.pos = w.clampArena(add(a.pos, push))
			b.pos = w.clampArena(sub(b.pos, push))
		}
	}
}

func (w *World) spawnBoss() {
	w.mobs = append(w.mobs, &mob{
		kind:  kindBoss,
		pos:   core.Vec2{X: 0, Y: w.def.half * 0.84},
		hp:    60,
		maxHP: 60,
		phase: 1,
		snuff: bossSnuffCD,
		burst: bossChargeCD,
	})
}

// retryWave restarts the encounter the player died in, with a full player and
// the field cleared. The run's clock does not rewind: the wave's own `at` is
// already past, so nothing respawns twice.
func (w *World) retryWave() {
	w.state = statePlay
	// A retry is a new attempt: it gets its own line in the book, and it can set
	// its own record. Without this the first death of a session is the only one
	// that ever counts.
	w.noted = false
	w.newBest = false
	w.stateT = 0
	w.p.hp = w.tu.hp
	w.p.charges = w.tu.charges
	w.p.invuln = 0.8
	w.fires = w.fires[:0]
	w.shots = w.shots[:0]
	w.sparks = w.sparks[:0]
	for i := range w.braziers {
		w.braziers[i].lit = true
	}
	w.dark = false
	// Clear whatever is left and respawn this wave's cast, so a retry is the same
	// fight and not the leftovers of the last attempt.
	w.mobs = w.mobs[:0]
	if w.wave >= 0 && w.wave < len(w.def.waves) {
		def := w.def.waves[w.wave]
		for i := 0; i < def.bugs+w.tu.extra; i++ {
			w.spawn(kindBug)
		}
		for i := 0; i < def.hounds+w.tu.extra; i++ {
			w.spawn(kindHound)
		}
		for i := 0; i < def.guards; i++ {
			w.spawn(kindGuard)
		}
		if def.boss {
			w.spawnBoss()
		}
	}
	w.say("再来一次。", 1.6)
}
