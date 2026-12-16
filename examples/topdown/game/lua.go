package game

import (
	"log"
	"math"
	"math/rand"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/lua"
)

// luaModule drives the script runtime from the engine loop.
//
// It exists to prove the package in a real frame, not in a test: a module on disk
// can spawn a crate in the running game, and the F3 panel shows it doing it. The
// day a game wants two runtimes (a level one and a UI one) this type is what gets
// instantiated twice.
type luaModule struct {
	r   *lua.Runtime
	g   *game
	now float64
	sec float64
	// src is the generator behind fox.rand. Seeded like the level's own, so a
	// deterministic capture of a scripted frame repeats.
	src *rand.Rand
	// emits counts host calls made by scripts, so "the module ran" is provable
	// from a scene document instead of inferred from pixels.
	emits int
}

func (m *luaModule) Name() string  { return "lua" }
func (m *luaModule) Priority() int { return 40 }

func (m *luaModule) Update(c *engine.Ctx) {
	// The clock a module sees is the game's clock, so pausing the pause menu
	// pauses the scripts too. Host.Now reads this field rather than the wall
	// clock for exactly that reason.
	m.now = c.Clock.Elapsed
	m.publish()
	dt := c.Clock.DeltaTime
	m.r.Update(dt)
	m.sec += dt
	if m.sec >= 1 {
		m.sec -= 1
		m.r.EachSecond(1)
	}
}

// newLuaModule builds the runtime and hands it the handful of things a module is
// allowed to do in this game.
//
// The emit table is the entire game API for scripts. It is short on purpose: a
// script that could reach into the ECS directly would be a second engine, and
// there is already one.
func newLuaModule(g *game, dir string) (*luaModule, error) {
	m := &luaModule{g: g, src: rand.New(rand.NewSource(7))}
	r := lua.New(lua.Options{Host: lua.Host{
		Log: func(level, msg string) {
			log.Printf("lua %s: %s", level, msg)
		},
		Now:  func() float64 { return m.now },
		Rand: func() float64 { return m.src.Float64() },
		Emit: func(name string, args ...float64) { m.emit(name, args) },
	}})
	if err := r.LoadDir(dir); err != nil {
		r.Close()
		return nil, err
	}
	m.r = r
	return m, nil
}

// emit is the game half of `fox.emit(name, ...)`. An unknown name is logged, not
// fatal: a module written for a newer build should be able to run on an older one.
func (m *luaModule) emit(name string, args []float64) {
	m.emits++
	switch name {
	case "crate":
		m.g.spawnCrate(m.spot(args))
	case "moss":
		m.g.spawnMoss(m.spot(args))
	default:
		log.Printf("lua: emit %q: this game has no such event", name)
	}
}

// spot turns a script's numbers into a position inside the play field, clamped so
// a bug in a script cannot spawn a crate in the void where nobody can reach it.
func (m *luaModule) spot(args []float64) core.Vec2 {
	x := worldW / 2
	y := worldH / 2
	if len(args) > 0 {
		x = args[0]
	}
	if len(args) > 1 {
		y = args[1]
	}
	const margin = 16
	x = math.Max(margin, math.Min(worldW-margin, x))
	y = math.Max(margin, math.Min(worldH-margin, y))
	return core.V(x, y)
}

// publish mirrors the runtime's counters into the game, where the scene dumper
// can see them.
func (m *luaModule) publish() {
	if m.g == nil || m.r == nil {
		return
	}
	calls := 0
	mods := 0
	for _, in := range m.r.Infos() {
		mods++
		calls += in.Calls
	}
	m.g.scriptModules = mods
	m.g.scriptCalls = calls
	m.g.scriptEmits = m.emits
}

// Lines is the F3 section: one row per module, plus the runtime's error tail.
func (m *luaModule) Lines() []string {
	if m == nil || m.r == nil {
		return []string{"script runtime off"}
	}
	return m.r.Lines()
}

// close frees the Lua state.
func (m *luaModule) close() {
	if m != nil && m.r != nil {
		m.r.Close()
	}
}
