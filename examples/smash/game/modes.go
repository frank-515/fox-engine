package game

// The four ways to play. Campaign is the authored 40-level run; Endless is the
// original's open corridor with checkpoints and a distance record; Daily is
// Endless with a date-derived seed and one rule twist, the same for everyone
// all day; Zen takes the fail state out entirely.

import (
	"hash/fnv"
	"time"
)

type gameMode uint8

const (
	modeCampaign gameMode = iota
	modeEndless
	modeDaily
	modeZen
)

func (m gameMode) String() string {
	switch m {
	case modeCampaign:
		return "campaign"
	case modeEndless:
		return "endless"
	case modeDaily:
		return "daily"
	case modeZen:
		return "zen"
	}
	return "?"
}

func (m gameMode) label() string {
	switch m {
	case modeCampaign:
		return "战役"
	case modeEndless:
		return "无尽模式"
	case modeDaily:
		return "每日挑战"
	case modeZen:
		return "禅模式"
	}
	return "?"
}

// dailyMod is the single rule twist a day's challenge carries.
type dailyMod struct {
	Idx        int // which localized name/desc pair (daily.<idx>.name/desc)
	Name       string
	Desc       string
	StartBalls int
	SpeedMul   float64
	Powers     []powerKind
}

// dailyMods is indexed by seed%4. Every power set still hands out at least two
// different orbs per run, so no day is unplayable.
var dailyMods = []dailyMod{
	{Idx: 0, Name: "紧手", Desc: "开局只有 15 颗球", StartBalls: 15, SpeedMul: 1.0, Powers: []powerKind{powerSlow, powerInfinite, powerBlast, powerShield}},
	{Idx: 1, Name: "疾行", Desc: "行进速度 +15%", StartBalls: startBalls, SpeedMul: 1.15, Powers: []powerKind{powerSlow, powerInfinite, powerBlast, powerShield}},
	{Idx: 2, Name: "无缓时", Desc: "今天不会出现缓时道具", StartBalls: startBalls, SpeedMul: 1.0, Powers: []powerKind{powerInfinite, powerBlast, powerShield}},
	{Idx: 3, Name: "贫球", Desc: "开局只有 12 颗球，省着用", StartBalls: 12, SpeedMul: 1.0, Powers: []powerKind{powerSlow, powerInfinite, powerBlast, powerShield}},
}

func dailyKeyNow() string { return time.Now().Format("20060102") }

// dailyFor derives everything about a day's challenge from its key (YYYYMMDD):
// the corridor seed, the look (one of the five chapters), and the rule twist.
func dailyFor(key string) (seed uint64, style int, mod dailyMod) {
	h := fnv.New64a()
	_, _ = h.Write([]byte("splinter-daily-" + key))
	seed = h.Sum64()
	if seed == 0 {
		seed = 1
	}
	style = int((seed >> 16) % uint64(len(zoneStyles)))
	mod = dailyMods[int(seed%uint64(len(dailyMods)))]
	return seed, style, mod
}
