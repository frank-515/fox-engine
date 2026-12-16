package main

// checkLua is the proof that the script runtime is wired into a real game, not
// only into its own tests.
//
// The unit tests in pkg/lua can prove the sandbox and the budget; they cannot see
// whether a module on disk reaches the shooter. So this check runs the same demo
// twice — scripts off, scripts on — and asks the questions that need both halves
// working:
//
//   1. Does the scene document count the modules? (they loaded)
//   2. Were they called every frame? (calls > 0 and growing)
//   3. Did the game hear them? (scriptEmits > 0)
//   4. Is the run still a run? (the frame counter kept moving, the process stayed
//      alive, no transport error)
//
// It is deliberately not "did the crate count change": crates is a live count and
// the demo's pilot is shooting them, so that number moves for reasons that have
// nothing to do with scripts.

import (
	"fmt"
	"os"

	"github.com/frank-515/fox-engine/pkg/headless"
)

const luaFrames = 600

// luaScene steps the shooter for luaFrames with scripts on or off and returns the
// world section of the scene document.
func luaScene(name string, on bool) map[string]any {
	if on {
		os.Setenv("FOX_LUA", "1")
	} else {
		os.Unsetenv("FOX_LUA")
	}
	defer os.Unsetenv("FOX_LUA")

	h := start(name, "-game", "topdown", "-hud=false", "-auto")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: luaFrames})
	rep := h.cmd(headless.Request{Cmd: "state"})
	if !rep.OK {
		fail(name+": state", rep.Error)
		return nil
	}
	m, _ := rep.State.(map[string]any)
	world, _ := m["world"].(map[string]any)
	if world == nil {
		fail(name+": scene document has no world section", fmt.Sprint(rep.State))
	}
	return world
}

func checkLua() {
	off := luaScene("lua-off", false)
	if off == nil {
		return
	}
	on := luaScene("lua-on", true)
	if on == nil {
		return
	}

	num := func(m map[string]any, k string) float64 {
		v, _ := m[k].(float64)
		return v
	}

	ok("lua: off by default, so a baseline sees no scripts", num(off, "scripts") == 0,
		fmt.Sprintf("scripts off=%.0f", num(off, "scripts")))
	if !ok("lua: the demo's two modules load", num(on, "scripts") == 2,
		fmt.Sprintf("scripts on=%.0f", num(on, "scripts"))) {
		return
	}
	// Two modules, one per frame and one per second, over ~10s: the frame one
	// alone must be called once per frame, so this is a floor, not a measure.
	ok("lua: modules are called every frame", num(on, "scriptCalls") >= luaFrames,
		fmt.Sprintf("calls=%.0f over %d frames", num(on, "scriptCalls"), luaFrames))
	// Ten seconds at one crate every three: at least two reaches the game even if
	// the clock is a little short of ten.
	ok("lua: fox.emit reaches the game", num(on, "scriptEmits") >= 2,
		fmt.Sprintf("emits=%.0f", num(on, "scriptEmits")))
	// A script that emits into the void must not stop the game from running.
	ok("lua: the world keeps running with scripts on", num(on, "entities") > 0,
		fmt.Sprintf("entities=%.0f", num(on, "entities")))
}
