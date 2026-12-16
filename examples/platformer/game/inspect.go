package game

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/inspect"
	"github.com/frank-515/fox-engine/pkg/physics"
)

// Inspect declares the platformer's live state for tools.
//
// The fields are closures over the running game, so a read is always the current
// value and a write lands in the same structs gameplay uses — there is no copy to
// fall out of sync. What is declared is deliberately small and honest: position
// and velocity (the things no screenshot shows), the animation clip the fox is in,
// which level is loaded, and the counters the save file holds.
func (g *game) Inspect() *inspect.Registry {
	if g.reg != nil {
		return g.reg
	}
	r := inspect.New("platformer")
	body := func() *physics.Body { return g.space.Body(g.player) }

	w := r.Object("world", "the run: level, clears, frame")
	w.Text("level", "loaded level name; set it to load a level", func() string { return g.cur.name },
		func(v string) { g.enterLevel(v) })
	w.Num("clears", "levels finished this session", func() float64 { return float64(g.clears) }, nil, 0, 0)
	w.Num("frames", "frames drawn since start", func() float64 { return float64(g.frames) }, nil, 0, 0)
	w.Act("restart", "reload the current level and put the fox at its spawn", func(string) (any, error) {
		g.enterLevel(g.cur.name)
		return g.cur.name, nil
	})
	w.Act("goto", "load the named level (arg: level name)", func(arg string) (any, error) {
		if arg == "" {
			return nil, fmt.Errorf("goto needs a level name")
		}
		g.enterLevel(arg)
		return g.cur.name, nil
	})

	p := r.Object("world/player", "the fox: position, velocity, contact")
	p.Num("x", "canvas x in pixels", func() float64 {
		if b := body(); b != nil {
			return b.X
		}
		return 0
	}, func(v float64) {
		if b := body(); b != nil {
			b.X = v
		}
	}, 0, viewW)
	p.Num("y", "canvas y in pixels; 0 is the top", func() float64 {
		if b := body(); b != nil {
			return b.Y
		}
		return 0
	}, func(v float64) {
		if b := body(); b != nil {
			b.Y = v
		}
	}, 0, viewH)
	p.Num("vx", "horizontal velocity in pixels per second", func() float64 {
		if b := body(); b != nil {
			return b.Vel.X
		}
		return 0
	}, func(v float64) {
		if b := body(); b != nil {
			b.Vel.X = v
		}
	}, -600, 600)
	p.Num("vy", "vertical velocity in pixels per second; positive falls", func() float64 {
		if b := body(); b != nil {
			return b.Vel.Y
		}
		return 0
	}, func(v float64) {
		if b := body(); b != nil {
			b.Vel.Y = v
		}
	}, -900, 900)
	p.Flag("ground", "standing on something this frame", func() bool { return g.ground }, nil)
	p.Num("facing", "1 faces right, -1 faces left", func() float64 { return g.facing }, nil, -1, 1)
	p.Act("teleport", `move the fox (arg: "x,y")`, func(arg string) (any, error) {
		parts := strings.Split(arg, ",")
		if len(parts) != 2 {
			return nil, fmt.Errorf(`teleport needs "x,y", got %q`, arg)
		}
		x, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		y, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf(`teleport needs two numbers in "x,y", got %q`, arg)
		}
		b := body()
		if b == nil {
			return nil, fmt.Errorf("no player body")
		}
		b.X, b.Y = x, y
		b.Vel = core.Vec2{}
		return []float64{x, y}, nil
	})
	p.Act("respawn", "put the fox at the level spawn without touching the death count", func(string) (any, error) {
		b := body()
		if b == nil {
			return nil, fmt.Errorf("no player body")
		}
		b.X, b.Y = g.cur.spawn.X, g.cur.spawn.Y
		b.Vel = core.Vec2{}
		return []float64{b.X, b.Y}, nil
	})
	p.Act("die", "run the real death path: respawn and count it", func(string) (any, error) {
		g.die()
		return g.save.Deaths, nil
	})

	a := r.Object("world/anim", "the animation the fox is playing")
	a.Text("clip", "current clip name (idle, run, jump, fall, hurt)", func() string { return g.machine.Clip() }, nil)
	a.Num("frame", "frame inside the clip", func() float64 { return float64(g.machine.Index()) }, nil, 0, 0)
	a.Text("state", "state machine node", func() string { return g.machine.State() }, nil)

	s := r.Object("world/save", "what persists between runs")
	s.Text("level", "saved level name", func() string { return g.save.Level }, nil)
	s.Num("clearsTotal", "levels finished across runs", func() float64 { return float64(g.save.ClearsTotal) }, nil, 0, 0)
	s.Num("deaths", "deaths across runs", func() float64 { return float64(g.save.Deaths) }, nil, 0, 0)
	s.Num("best", "furthest x reached", func() float64 { return g.save.Best }, nil, 0, 0)
	s.Text("path", "save file path (empty when running headless without one)", func() string { return g.savePath }, nil)

	g.reg = r
	return r
}
