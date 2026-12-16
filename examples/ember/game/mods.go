package game

// Modifiers ("词条"): three per run, picked from the seed.
//
// A modifier is a small, named change to the numbers the fight is made of. It is
// not a difficulty setting: two runs at the same seed with different modifiers
// are different fights, and the point of a daily seed is that everyone argues
// about the same one.
//
// Every modifier goes through tune, never by writing to the world directly. That
// is what makes "what does this run look like" a value the title screen can print
// before a single frame is simulated, and what keeps the list reviewable: eight
// numbers, no side effects.

import (
	"strings"

	"github.com/frank-515/fox-engine/pkg/i18n"
)

// tune is the numbers a run is played with. The consts in sim.go are the
// defaults; a modifier changes a copy, and the simulation reads only the copy.
type tune struct {
	hp       int
	speed    float64
	dashCool float64
	atkDmg   int
	windup   float64
	charges  int
	recharge float64
	fireBurn float64
	mobHP    int     // added to every spawned enemy's hp
	extra    int     // extra enemies per wave
	lightR   float64 // the player's own 2D light radius, in logical pixels
	noLights bool    // braziers start out
}

func defaultTune() tune {
	return tune{
		hp:       playerHP,
		speed:    playerSpeed,
		dashCool: dashCool,
		atkDmg:   atkDamage,
		windup:   atkWindup,
		charges:  fireCount,
		recharge: fireRecharge,
		fireBurn: fireBurn,
		lightR:   80,
	}
}

// mod is one modifier: an id for the file, an i18n key for the screen, the
// conflict group that stops two edits to the same number from stacking, and the
// edit itself.
type mod struct {
	id     string
	name   string // i18n key
	group  string // modifiers in the same group never appear together
	apply  func(*tune)
	detail func() string
}

// modPool is every modifier the game knows. Order is stable: the picker indexes
// into it, so appending is safe and reordering changes every past replay's
// meaning — do not reorder, append.
func modPool() []mod {
	return []mod{
		{id: "thin", name: i18n.Key("ember.mod.thin"), group: "hp", apply: func(t *tune) { t.hp = 4 }},
		{id: "iron", name: i18n.Key("ember.mod.iron"), group: "hp", apply: func(t *tune) { t.hp = 8; t.speed = 2.9 }},
		{id: "heavy", name: i18n.Key("ember.mod.heavy"), group: "blade", apply: func(t *tune) {
			t.atkDmg = 4
			t.windup = 0.16
			t.dashCool = 0.55
		}},
		{id: "swift", name: i18n.Key("ember.mod.swift"), group: "blade", apply: func(t *tune) { t.dashCool = 0.26 }},
		{id: "longfire", name: i18n.Key("ember.mod.longfire"), group: "fire", apply: func(t *tune) {
			t.charges = 6
			t.recharge = 2.75
		}},
		{id: "cinder", name: i18n.Key("ember.mod.cinder"), group: "fire", apply: func(t *tune) {
			t.charges = 3
			t.fireBurn = 3.3
		}},
		{id: "swarm", name: i18n.Key("ember.mod.swarm"), group: "crowd", apply: func(t *tune) {
			t.extra = 1
			t.mobHP = -1
		}},
		{id: "dusk", name: i18n.Key("ember.mod.dusk"), group: "light", apply: func(t *tune) {
			t.noLights = true
			t.lightR = 58
		}},
	}
}

// pickMods picks count modifiers from the seed, skipping a candidate whose group
// is already taken. Deterministic for a seed; the same eight options in any order
// of arrival would be a different game, so this loop is the definition.
func pickMods(seed uint64, count int) []mod {
	pool := modPool()
	r := newLCG(seed ^ 0x9e3779b97f4a7c15)
	order := make([]int, len(pool))
	for i := range order {
		order[i] = i
	}
	// Fisher–Yates with the game's own generator: no global rand, no version drift.
	for i := len(order) - 1; i > 0; i-- {
		j := r.intn(i + 1)
		order[i], order[j] = order[j], order[i]
	}
	used := map[string]bool{}
	out := make([]mod, 0, count)
	for _, i := range order {
		m := pool[i]
		if used[m.group] {
			continue
		}
		used[m.group] = true
		out = append(out, m)
		if len(out) == count {
			break
		}
	}
	return out
}

// tuneFor folds a modifier list onto the defaults.
func tuneFor(mods []mod) tune {
	t := defaultTune()
	for _, m := range mods {
		if m.apply != nil {
			m.apply(&t)
		}
	}
	return t
}

// modIDs is what goes into a replay file and what a playback re-reads. Ids, not
// indexes: the pool may grow, and an index would silently mean a different
// modifier after an append.
func modIDs(mods []mod) string {
	ids := make([]string, 0, len(mods))
	for _, m := range mods {
		ids = append(ids, m.id)
	}
	return strings.Join(ids, ",")
}

// modsByID resolves a stored id list. An unknown id is skipped and reported: a
// replay from a newer build plays with the modifiers this build understands
// rather than refusing to open.
func modsByID(ids string) (mods []mod, unknown []string) {
	if ids == "" {
		return nil, nil
	}
	pool := modPool()
	for _, id := range strings.Split(ids, ",") {
		found := false
		for _, m := range pool {
			if m.id == id {
				mods = append(mods, m)
				found = true
				break
			}
		}
		if !found {
			unknown = append(unknown, id)
		}
	}
	return mods, unknown
}

// modLine is the modifier list as one sentence, for the title and the death
// screen. Empty when a run has no modifiers (a replay of a mode that had none).
func modLine(mods []mod) string {
	name := i18n.T("ember.mod.label")
	parts := make([]string, 0, len(mods))
	for _, m := range mods {
		parts = append(parts, i18n.T(m.name))
	}
	if len(parts) == 0 {
		return ""
	}
	return name + strings.Join(parts, " · ")
}

// DailySeed is the seed for a date, exported for a host's flags and tools.
func DailySeed(date string) uint64 { return dailySeed(date) }

// ModSummary is the modifier line for a run, for a host that prints it. Empty
// when the run has no modifiers.
func ModSummary(mods []mod) string { return modLine(mods) }

// dailySeed turns a date string ("2006-01-02") into the seed everyone shares.
// FNV-1a: not cryptographic, just well spread, and stable across builds — the
// whole point is that tomorrow's seed is the same on your machine and mine.
func dailySeed(date string) uint64 {
	const (
		offset = 1469598103934665603
		prime  = 1099511628211
	)
	h := uint64(offset)
	for i := 0; i < len(date); i++ {
		h ^= uint64(date[i])
		h *= prime
	}
	return h
}
