// Package lua runs game modules written in Lua, each in its own environment.
//
// The contract is deliberately small, because the point is not "a scripting
// language" — it is "two modules cannot reach each other, and a broken one does
// not take the game down":
//
//   - Every module gets its own environment table. Module A's globals do not
//     exist for module B, and no module can see the state's real globals.
//   - A module reaches the engine only through the functions listed in its
//     module.json. An api list of ["log"] means the audio function was never
//     created, not "created and then checked".
//   - Not opened at all: os, io, package/require, debug, dofile, loadfile,
//     load/loadstring, collectgarbage. A module therefore cannot read a file,
//     spawn a process, or write outside its own tables.
//   - Every call has an instruction budget. A module that loops forever is
//     stopped mid-instruction and disabled; the frame it was called from
//     continues.
//
// The budget counts instructions, not milliseconds, because the engine promises
// that the same input gives the same picture on two machines — and "it ran out
// of time on the slower one" is exactly the kind of difference that turns a
// lockstep match into a desync. gopher-lua has no debug hook and no exposed
// instruction counter (checked against v1.1.2), but its VM asks the context for
// Done() once per instruction, so a Context that closes its channel after N
// calls *is* an instruction counter. The trick is the whole reason this package
// can promise reproducibility; recorded as D-380.
package lua

import (
	"errors"
	"fmt"
	"time"

	glua "github.com/yuin/gopher-lua"
)

// DefaultBudget is how many VM instructions one entry point may run before the
// runtime stops it.
//
// Calibrated, not guessed: BenchmarkRunaway measures 6.6 ns per instruction for a
// tight numeric loop on an M4, so 100k is about 0.7 ms of pure VM — under a tenth
// of a 60 Hz frame. A real module costs more per instruction (tables, strings,
// host calls), which is why the default sits at the cheap-loop number rather than
// at the frame number.
const DefaultBudget = 100000

// CallDepth is how many nested Lua calls a module may have before the state
// raises "stack overflow". gopher-lua's default is 256 frames of call frames,
// each of which is a Go frame underneath, so the number is both the language's
// recursion limit and the engine's protection against a Go stack overflow (which
// cannot be recovered and would kill the process).
//
// Do not confuse this with LState.SetMx. That one sets a *memory* ceiling in
// megabytes and answers it by printing "out of memory" to stdout and calling
// os.Exit(3) from a watchdog goroutine — a landmine in a game that is already
// holding textures (D-381). It is not called here, on purpose.
const CallDepth = 128

// Host is what the runtime can offer a module. A module only receives the
// entries named in its api list; the zero value means "nothing".
type Host struct {
	// Log receives one line at level "info" or "warn".
	Log func(level, msg string)
	// Now is seconds since the world started. Nil means the runtime's own clock.
	Now func() float64
	// Rand is [0,1). Nil means a fixed-seed generator, so an unconfigured
	// module is still reproducible.
	Rand func() float64
	// Emit is a module asking the game to do something by name. The game decides
	// what a name means; an unknown name is not an error (a level script should
	// be able to emit into a newer game). Args are numbers only: a script that
	// wants to pass a table passes an index into its own `state`.
	Emit func(name string, args ...float64)
}

// Options configure a Runtime. The zero value is usable.
type Options struct {
	Host Host
	// Budget is instructions per call. Zero means DefaultBudget.
	Budget int
	// ErrorLimit is how many failed calls a module gets before it is disabled.
	// Zero means one: a script that raises is a script that is not running, and
	// keeping it alive to fail sixty times a second helps nobody.
	ErrorLimit int
}

// Runtime owns one Lua state and every module loaded into it.
//
// Not safe for concurrent use: it is called from the game loop, on one
// goroutine, which is the same rule as the rest of the engine's update path.
type Runtime struct {
	L      *glua.LState
	host   Host
	budget int
	limit  int

	mods   []*Module
	byName map[string]*Module
	start  time.Time
	errs   []string
}

// New builds a state with the selected libraries opened.
//
// The libraries are opened into the state's globals and then copied per module;
// a module that does `string.rep = nil` breaks its own copy and nobody else's.
func New(opts Options) *Runtime {
	L := glua.NewState(glua.Options{
		SkipOpenLibs:        true,
		MinimizeStackMemory: true,
		CallStackSize:       CallDepth,
	})
	glua.OpenBase(L)
	glua.OpenMath(L)
	glua.OpenString(L)
	glua.OpenTable(L)
	glua.OpenCoroutine(L)

	budget := opts.Budget
	if budget <= 0 {
		budget = DefaultBudget
	}
	limit := opts.ErrorLimit
	if limit <= 0 {
		limit = 1
	}
	host := opts.Host
	if host.Rand == nil {
		host.Rand = seededRand(1)
	}
	r := &Runtime{
		L:      L,
		host:   host,
		budget: budget,
		limit:  limit,
		byName: map[string]*Module{},
		start:  time.Now(),
	}
	if r.host.Now == nil {
		// The clock belongs to the runtime only when the caller did not supply
		// one; a game whose time pauses with the pause menu must pass its own in.
		r.host.Now = func() float64 { return time.Since(r.start).Seconds() }
	}
	return r
}

// seededRand is a small deterministic generator (xorshift64*). Not for anything
// that needs statistical quality; for "which corner does the crate appear in"
// it is exactly right, and it repeats across runs.
func seededRand(seed uint64) func() float64 {
	x := seed
	return func() float64 {
		x ^= x >> 12
		x ^= x << 25
		x ^= x >> 27
		return float64((x*2685821657736338717)>>11) / float64(1<<53)
	}
}

// Close frees the state.
func (r *Runtime) Close() {
	if r.L != nil {
		r.L.Close()
		r.L = nil
	}
}

// Errors returns every runtime error seen so far, oldest first. The F3 panel
// shows the tail; the headless check asserts on the count.
func (r *Runtime) Errors() []string { return append([]string(nil), r.errs...) }

func (r *Runtime) record(err error) {
	line := err.Error()
	r.errs = append(r.errs, line)
	if len(r.errs) > 32 {
		r.errs = r.errs[len(r.errs)-32:]
	}
}

// stepBudget is a context.Context whose Done() channel closes after a fixed
// number of calls. gopher-lua's VM asks for Done() once per instruction, so this
// counts instructions without the library having to expose a counter.
type stepBudget struct {
	hit   int
	ch    chan struct{}
	spent bool
}

func newStepBudget(n int) *stepBudget {
	if n <= 0 {
		n = DefaultBudget
	}
	return &stepBudget{hit: n, ch: make(chan struct{})}
}

func (b *stepBudget) Deadline() (time.Time, bool) { return time.Time{}, false }
func (b *stepBudget) Value(any) any               { return nil }

func (b *stepBudget) Done() <-chan struct{} {
	b.hit--
	if b.hit <= 0 && !b.spent {
		b.spent = true
		close(b.ch)
	}
	return b.ch
}

// Err is what the VM turns into a Lua error via RaiseError, so its text is what
// the F3 panel shows. It names the budget, not "timeout", because the number is
// the thing a module author can act on.
func (b *stepBudget) Err() error {
	if !b.spent {
		return nil
	}
	return budgetError(b.hit)
}

// budgetError prints the number of instructions a call was allowed.
type budgetError int

func (e budgetError) Error() string {
	return fmt.Sprintf("lua: over budget (%d instructions)", int(e))
}

// call runs one Lua function under an instruction budget.
//
// The budget is per call, not per frame: a module that is expensive every frame
// must be expensive against the same bar every frame, or "it worked yesterday"
// turns into a mystery nobody can debug at 2am.
func (r *Runtime) call(fn *glua.LFunction, args ...glua.LValue) (err error) {
	r.L.SetContext(newStepBudget(r.budget))
	defer r.L.RemoveContext()

	defer func() {
		if rec := recover(); rec != nil {
			// gopher-lua raises a Go panic for a few internal limits (stack
			// overflow, string too long). Recovering keeps the rule "a module
			// cannot kill the process" true for those too.
			err = fmt.Errorf("lua: %v", rec)
		}
	}()
	return r.L.CallByParam(glua.P{Fn: fn, NRet: 0, Protect: true}, args...)
}

// ErrNoModule is returned when a name is not loaded.
var ErrNoModule = errors.New("lua: no such module")
