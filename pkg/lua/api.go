package lua

import (
	"sort"

	glua "github.com/yuin/gopher-lua"
)

// hostAPIs is the closed set a module may ask for. Adding one here is a
// deliberate act: it is the whole permission system, and a module that wants
// audio cannot have it until someone writes the function below.
var hostAPIs = map[string]bool{
	"log":  true,
	"warn": true,
	"time": true,
	"rand": true,
	"emit": true,
}

func known(name string) bool { return hostAPIs[name] }

func knownAPIs() []string {
	out := make([]string, 0, len(hostAPIs))
	for n := range hostAPIs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// baseNames is the part of the base library a game module gets. The rest of
// Lua's base library is absent on purpose: dofile/loadfile/load open a door to
// the filesystem, collectgarbage lets a module spend the host's time, and print
// would write to a stdout nobody sees in a bundle.
var baseNames = []string{
	"assert", "error", "ipairs", "next", "pairs", "pcall", "rawequal",
	"rawget", "rawset", "select", "setmetatable", "getmetatable",
	"tonumber", "tostring", "type", "unpack", "xpcall",
}

// libNames are copied per module, so a module that mutates `string` breaks only
// its own copy. Coroutine is included because a module that wants to spread work
// over frames should be able to, without a thread.
var libNames = []string{"string", "math", "table", "coroutine"}

// env builds the environment table for one module: its globals, its libraries,
// its `state`, and only the host functions it declared.
func (r *Runtime) env(m *Module) *glua.LTable {
	L := r.L
	env := L.NewTable()
	for _, n := range baseNames {
		if v := L.GetGlobal(n); v != glua.LNil {
			env.RawSetString(n, v)
		}
	}
	for _, n := range libNames {
		if src, ok := L.GetGlobal(n).(*glua.LTable); ok {
			env.RawSetString(n, copyTable(L, src))
		}
	}
	if m.Spec.Deterministic {
		// A deterministic module gets no entropy: math.random is removed, not
		// ignored, so a call is a visible error instead of a silent desync.
		if mt, ok := env.RawGetString("math").(*glua.LTable); ok {
			mt.RawSetString("random", glua.LNil)
			mt.RawSetString("randomseed", glua.LNil)
		}
	}
	env.RawSetString("print", L.NewFunction(func(L *glua.LState) int {
		r.host.Log("info", L.OptString(1, ""))
		return 0
	}))
	env.RawSetString("state", m.state)
	env.RawSetString("name", glua.LString(m.Name))
	env.RawSetString("fox", r.foxTable(m))
	// `_G` has to mean "this module's globals". Without it, a module that writes
	// `_G.x = 1` would either fail or reach the state's real globals, and both
	// are worse than a private table.
	env.RawSetString("_G", env)
	return env
}

func copyTable(L *glua.LState, src *glua.LTable) *glua.LTable {
	dst := L.NewTable()
	src.ForEach(func(k, v glua.LValue) { dst.RawSet(k, v) })
	return dst
}

// foxTable builds the host table for one module.
func (r *Runtime) foxTable(m *Module) *glua.LTable {
	L := r.L
	t := L.NewTable()
	for _, api := range m.Spec.API {
		switch api {
		case "log":
			t.RawSetString("log", L.NewFunction(func(L *glua.LState) int {
				r.host.Log("info", L.CheckString(1))
				return 0
			}))
		case "warn":
			t.RawSetString("warn", L.NewFunction(func(L *glua.LState) int {
				r.host.Log("warn", L.CheckString(1))
				return 0
			}))
		case "time":
			t.RawSetString("time", L.NewFunction(func(L *glua.LState) int {
				L.Push(glua.LNumber(r.host.Now()))
				return 1
			}))
		case "rand":
			t.RawSetString("rand", L.NewFunction(func(L *glua.LState) int {
				L.Push(glua.LNumber(r.host.Rand()))
				return 1
			}))
		case "emit":
			t.RawSetString("emit", L.NewFunction(func(L *glua.LState) int {
				name := L.CheckString(1)
				args := make([]float64, 0, L.GetTop()-1)
				for i := 2; i <= L.GetTop(); i++ {
					args = append(args, float64(L.CheckNumber(i)))
				}
				if r.host.Emit != nil {
					r.host.Emit(name, args...)
				}
				return 0
			}))
		}
	}
	return t
}
