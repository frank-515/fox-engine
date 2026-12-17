package game

// The bot: a player made of rules, used by the duel mode.
//
// It exists for two reasons. First, balance: a person can play a fight twice an
// hour, a bot plays the same seed two hundred times, and "the boss kills 40% of
// runs" is a number you can only get the second way. Second, proof: because the
// bot goes through the same input map as a human, its runs are ordinary replays,
// and replaying one is a test of determinism that no unit test can fake.
//
// The rules are deliberately shallow. A bot that dodges perfectly would tell us
// nothing about a fight meant for people; this one keeps its distance, dashes away
// from a telegraph, swings when it is in reach and throws fire at a crowd.

import (
	"github.com/frank-515/fox-engine/pkg/core"
)

// botBrain is the bot's memory between frames. Everything in here is a decision
// timer, not game state: the world does not read it, so a replay of a bot run
// only needs the masks the bot produced.
type botBrain struct {
	t      float64
	strafe float64 // -1 or +1, which way it circles
	flip   float64 // seconds until it changes its mind about circling
	combo  float64 // seconds until the next attack press
	// rng is the bot's own generator. It must not be the world's: a bot that
	// draws from w.rng makes a recorded run unreplayable, because the playback
	// feeds masks instead of thinking and would never make those draws. That is
	// a desync at tick one, and it is exactly the kind of bug this phase exists
	// to catch.
	rng *lcg
}

// botThink fills the action map for one frame.
func (w *World) botThink(b *botBrain, dt float64) {
	if b.rng == nil {
		b.rng = newLCG(w.seed ^ 0xb07b07)
	}
	b.t += dt
	b.flip -= dt
	if b.flip <= 0 {
		// Change direction on the game's own generator, so the whole run — bot
		// included — is a function of the seed.
		if b.rng.intn(2) == 0 {
			b.strafe = -1
		} else {
			b.strafe = 1
		}
		b.flip = 0.9 + b.rng.rangeF(0, 1.2)
	}

	// Target: the closest live enemy. The boss is not special-cased; it is simply
	// the only thing left at the end.
	var target *mob
	best := 1e9
	live := 0
	for _, m := range w.mobs {
		if m.dead {
			continue
		}
		live++
		if d := dist(m.pos, w.p.pos); d < best {
			best, target = d, m
		}
	}

	var move core.Vec2
	attack, dash, fire := false, false, false

	if target == nil {
		// Nothing to fight: drift toward the middle so the next wave is not a
		// corner ambush.
		d := sub(core.Vec2{}, w.p.pos)
		if dist(w.p.pos, core.Vec2{}) > 1.2 {
			move = norm(d)
		}
	} else {
		toMe := norm(sub(w.p.pos, target.pos))
		side := core.Vec2{X: -toMe.Y, Y: toMe.X}

		// Retreat beats aggression when the next hit would kill: a bot that dies
		// at 1 hp to a bug it could have walked away from measures nothing.
		if w.p.hp <= 2 && best < 3.2 {
			move = add(toMe, mul(side, b.strafe*0.55))
		} else if best > 1.45 {
			move = add(norm(sub(target.pos, w.p.pos)), mul(side, b.strafe*0.35))
		} else {
			// In reach: keep facing it and let the swing land.
			move = mul(norm(sub(target.pos, w.p.pos)), 0.25)
		}

		// A charge or a pounce telegraph is the one thing worth spending a dash on.
		for _, m := range w.mobs {
			if m.dead {
				continue
			}
			if m.tele > 0 || m.charge > 0 {
				if d := dist(m.pos, w.p.pos); d < 2.6 && w.p.dashCD <= 0 {
					// Dash across the line of attack, not away from it: backing
					// straight up is what the telegraph is aimed at.
					move = norm(add(side, mul(norm(sub(w.p.pos, m.pos)), 0.25)))
					dash = true
					break
				}
			}
		}

		if best < 1.75 && w.p.atkT <= 0 {
			attack = true
		}

		// Fire: a crowd is worth a charge, and so is anything you cannot reach.
		if w.p.charges > 0 && best > 2.2 && best < 7.0 {
			if live >= 2 || w.lightAt(w.p.pos) < 0.15 {
				fire = true
				move = norm(sub(target.pos, w.p.pos))
			}
		}
	}

	w.held["move.left"] = move.X < -0.30
	w.held["move.right"] = move.X > 0.30
	w.held["move.up"] = move.Y > 0.30
	w.held["move.down"] = move.Y < -0.30

	// Presses are edges: hold for a few frames, then let go, or the map stays
	// "held" and the edge never comes again.
	b.combo -= dt
	if b.combo <= 0 && (attack || dash || fire) {
		b.combo = 0.10
	}
	pulse := b.combo > 0.06
	w.held[actAttack] = attack && pulse
	w.held[actDash] = dash && pulse
	w.held[actFire] = fire && pulse
}
