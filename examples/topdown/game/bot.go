package game

// A bot that plays the demo by itself, so "the game still works" can be tested
// instead of eyeballed.
//
// The capture path proves what one frame looks like. It cannot see a regression
// where input is dead, bullets never spawn, the player slides through a wall, or
// a position turns into NaN: all of those still render a perfectly plausible
// frame. FOX_PLAYTEST drives the world through a scripted route, records what
// happened, and exits through pkg/playtest's report, which internal/playtest then
// judges. The bot is deliberately dumb — a fixed route, no reaction to the world —
// because a test that adapts to the game cannot be compared against yesterday's
// run.

import (
	"encoding/json"
	"log"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/physics"
	"github.com/frank-515/fox-engine/pkg/playtest"
)

// botRoute is the scripted walk: eight directions in turn, each held for a while,
// so the run crosses the level's walls, corners and the crate field instead of
// going in one line.
var botRoute = []core.Vec2{
	{X: 1, Y: 0},
	{X: 1, Y: 0.5},
	{X: 0, Y: 1},
	{X: -0.5, Y: 1},
	{X: -1, Y: 0},
	{X: -1, Y: -0.5},
	{X: 0, Y: -1},
	{X: 0.5, Y: -1},
}

const (
	botStepFrames = 45 // frames per route leg: 0.75s at 60Hz
	botFireEvery  = 9  // fire one shot roughly every 150ms
)

// bot is the self-playing driver's state and its report in progress.
type bot struct {
	dir        string // where to write playtest.json
	limit      int    // frames before reporting and exiting
	frame      int
	prev       core.Vec2 // player position last frame, for distance and "stuck"
	distance   float64
	shots      int
	stuck      int
	peakEnt    int
	peakCont   int
	worstStep  float64 // seconds
	nonFinite  int
	outOfWorld int
	started    time.Time
	done       bool
}

// newBot reads FOX_PLAYTEST and builds a bot, or returns nil when the feature is
// off. FOX_PLAYTEST_FRAMES overrides the run length.
func newBot() *bot {
	dir := envString("FOX_PLAYTEST", "")
	if dir == "" {
		return nil
	}
	limit := 900 // 15 seconds of game time: long enough to cross the level twice
	if v := envString("FOX_PLAYTEST_FRAMES", ""); v != "" {
		var n int
		for _, r := range v {
			if r < '0' || r > '9' {
				n = 0
				break
			}
			n = n*10 + int(r-'0')
		}
		if n > 0 {
			limit = n
		}
	}
	log.Printf("playtest: bot driving for %d frames, report to %s", limit, dir)
	return &bot{dir: dir, limit: limit, started: time.Now()}
}

// input is the intent the bot wants this frame. It replaces the keyboard rather
// than faking keys, so the run exercises the same code path a player does.
func (b *bot) input(frame int) (core.Vec2, bool) {
	leg := (frame / botStepFrames) % len(botRoute)
	return botRoute[leg], frame%botFireEvery == 0
}

// after records what the frame did. Call it once per fixed step, at the end.
func (b *bot) after(g *game, step time.Duration) {
	if b.done {
		return
	}
	b.frame++

	// Distance is summed per frame, not taken as displacement: a bot that walks
	// in a circle is moving, and a bot that is stuck against a wall is not.
	p := g.playerPos()
	if b.frame > 1 {
		d := math.Hypot(p.X-b.prev.X, p.Y-b.prev.Y)
		b.distance += d
		if d < 0.01 {
			b.stuck++
		} else {
			b.stuck = 0
		}
	}
	b.prev = p

	if g.space.Len() > b.peakEnt {
		b.peakEnt = g.space.Len()
	}
	if g.contacts > b.peakCont {
		b.peakCont = g.contacts
	}
	if s := step.Seconds(); s > b.worstStep {
		b.worstStep = s
	}

	// A single NaN poisons culling and physics silently: check every body, every
	// step, so the first bad frame is the one that is reported.
	g.space.Each(func(_ physics.BodyID, body *physics.Body) {
		if !finite(body.X) || !finite(body.Y) || !finite(body.Vel.X) || !finite(body.Vel.Y) {
			b.nonFinite++
		}
		if body.X < -1 || body.Y < -1 || body.X > float64(worldW)+1 || body.Y > float64(worldH)+1 {
			b.outOfWorld++
		}
	})

	if b.frame >= b.limit {
		b.report(g)
	}
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// report writes playtest.json and exits. Exiting is the point: a self-playing run
// has to end by itself for a Makefile or an agent to be able to call it.
func (b *bot) report(g *game) {
	b.done = true
	elapsed := time.Since(b.started).Seconds()
	rep := playtest.Report{
		Frames:          b.frame,
		Duration:        float64(b.frame) / 60,
		FramesPerSecond: float64(b.frame) / math.Max(elapsed, 1e-9),
		Distance:        b.distance,
		Shots:           b.shots,
		Bullets:         g.bulletsN,
		DamageDealt:     g.damageDealt,
		Broken:          g.broken,
		// The fox cannot die in this demo; g.deaths counts props knocked down.
		Deaths:       0,
		PeakEntities: b.peakEnt,
		PeakContacts: b.peakCont,
		WorstStepMs:  b.worstStep * 1000,
		NonFinite:    b.nonFinite,
		OutOfWorld:   b.outOfWorld,
		Stuck:        b.stuck,
		Scene:        "level",
		Build:        envString("FOX_BUILD", "dev"),
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		log.Fatalf("playtest: encode: %v", err)
	}
	if err := os.MkdirAll(b.dir, 0o755); err != nil {
		log.Fatalf("playtest: %v", err)
	}
	path := filepath.Join(b.dir, "playtest.json")
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		log.Fatalf("playtest: %v", err)
	}
	log.Printf("playtest: %d frames, %.0f units walked, %d shots, %d broken, %d entities peak -> %s",
		rep.Frames, rep.Distance, rep.Shots, rep.Broken, rep.PeakEntities, path)
	os.Exit(0)
}
