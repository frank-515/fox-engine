package lua

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	glua "github.com/yuin/gopher-lua"
)

// Spec is module.json. Every field is required to be understood: an unknown
// tick value is an error, not a default, because a module that silently never
// runs is worse than one that refuses to load.
type Spec struct {
	// API is the whitelist of host functions this module may call. Anything not
	// listed is never created in its environment.
	API []string `json:"api"`
	// Tick is "frame" (default), "second" or "none". "none" means the module
	// only reacts to emits and is never called from the loop.
	Tick string `json:"tick"`
	// Deterministic declares that the module uses only APIs whose result is the
	// same on every machine. The runtime refuses math.random and the wall clock
	// for such a module (see api.go).
	Deterministic bool `json:"deterministic"`
}

// Module is one loaded module. Its fields are read by the F3 panel, which is why
// they are exported.
type Module struct {
	Name  string
	Dir   string
	Spec  Spec
	Path  string // init.lua
	Calls int
	// LastMS is how long the last call took, for the panel.
	LastMS float64
	// Disabled is set when the module raised one time too many or overran its
	// budget. A disabled module is never called again; it is not removed, so the
	// panel can still say why.
	Disabled bool
	Err      string

	update *glua.LFunction
	env    *glua.LTable
	state  *glua.LTable // survives a reload; the module owns it
	fails  int
	r      *Runtime
}

// Loaded reports whether the module ran at least one successful call.
func (m *Module) Loaded() bool { return m.update != nil && !m.Disabled }

// LoadDir loads every subdirectory of dir that contains a module.json.
//
// A broken module is loaded as a disabled one with the error attached, instead
// of failing the whole directory: one bad module must not stop the game from
// starting, and the panel has to be able to say "waves: syntax error line 4".
func (r *Runtime) LoadDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("lua: modules: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		m, err := r.loadOne(name, filepath.Join(dir, name))
		if err != nil {
			// Keep a disabled placeholder so a typo in a folder name is visible
			// where a player's F3 panel is, not only in a log nobody reads.
			m = &Module{Name: name, Dir: filepath.Join(dir, name), Disabled: true, Err: err.Error(), r: r}
		}
		r.mods = append(r.mods, m)
		r.byName[name] = m
	}
	return nil
}

func (r *Runtime) loadOne(name, dir string) (*Module, error) {
	specPath := filepath.Join(dir, "module.json")
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return nil, fmt.Errorf("lua: %s: module.json is required (it is the api whitelist): %w", name, err)
	}
	var spec Spec
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return nil, fmt.Errorf("lua: %s: module.json: %w", name, err)
	}
	switch spec.Tick {
	case "":
		spec.Tick = "frame"
	case "frame", "second", "none":
	default:
		return nil, fmt.Errorf("lua: %s: tick %q is not frame, second or none", name, spec.Tick)
	}
	for _, api := range spec.API {
		if !known(api) {
			return nil, fmt.Errorf("lua: %s: api %q does not exist (known: %s)", name, api, strings.Join(knownAPIs(), ", "))
		}
	}

	m := &Module{
		Name: name,
		Dir:  dir,
		Spec: spec,
		Path: filepath.Join(dir, "init.lua"),
		r:    r,
		state: func() *glua.LTable {
			t := r.L.NewTable()
			return t
		}(),
	}
	src, err := os.ReadFile(m.Path)
	if err != nil {
		return nil, fmt.Errorf("lua: %s: %w", name, err)
	}
	if err := r.build(m, src); err != nil {
		return nil, fmt.Errorf("lua: %s: %w", name, err)
	}
	return m, nil
}

// build compiles and (re)installs a module's chunk. On a reload failure the
// caller keeps the previous function, which is the same rule as an FSM JSON
// reload: a bad file never removes working behaviour.
func (r *Runtime) build(m *Module, src []byte) error {
	fn, err := r.L.Load(strings.NewReader(string(src)), m.Path)
	if err != nil {
		return err
	}
	env := r.env(m)
	r.L.SetFEnv(fn, env)
	if err := r.call(fn); err != nil {
		return err
	}
	up, ok := env.RawGetString("update").(*glua.LFunction)
	if !ok {
		if m.Spec.Tick != "none" {
			return errors.New("init.lua defines no update(dt)")
		}
		up = nil
	}
	if start, ok := env.RawGetString("start").(*glua.LFunction); ok {
		// start runs on first load and after every successful reload: the
		// environment is new, so anything it set up in Lua is gone. The injected
		// `state` table is the one thing that survives, by design.
		if err := r.call(start); err != nil {
			return err
		}
	}
	m.update = up
	m.env = env
	m.Disabled = false
	m.Err = ""
	m.fails = 0
	return nil
}

// Reload recompiles one module from disk. A syntax error leaves the old update
// function in place and returns the error.
func (r *Runtime) Reload(name string) error {
	m, ok := r.byName[name]
	if !ok {
		return ErrNoModule
	}
	src, err := os.ReadFile(m.Path)
	if err != nil {
		m.Err = err.Error()
		return err
	}
	if err := r.build(m, src); err != nil {
		m.Err = err.Error()
		r.record(fmt.Errorf("%s: %w", name, err))
		return err
	}
	return nil
}

// reloadChanged polls mtimes and reloads what changed. Polling, not fsnotify:
// two files every second is cheaper than a watcher goroutine, and a module is
// reloaded by a human pressing save, not by a build.
func (r *Runtime) reloadChanged(stamps map[string]int64) {
	for _, m := range r.mods {
		st, err := os.Stat(m.Path)
		if err != nil {
			continue
		}
		mod := st.ModTime().UnixNano()
		if prev, ok := stamps[m.Path]; ok && prev != mod {
			_ = r.Reload(m.Name)
		}
		stamps[m.Path] = mod
	}
}

// Update calls every frame module. dt is seconds; modules see the game's clock,
// not the wall clock, so a paused game pauses its scripts.
func (r *Runtime) Update(dt float64) {
	for _, m := range r.mods {
		if m.Disabled || m.update == nil || m.Spec.Tick != "frame" {
			continue
		}
		r.tick(m, dt)
	}
}

// EachSecond calls modules whose tick is "second". Kept separate from Update so
// the game decides when a second has passed (its clock may be paused).
func (r *Runtime) EachSecond(dt float64) {
	for _, m := range r.mods {
		if m.Disabled || m.update == nil || m.Spec.Tick != "second" {
			continue
		}
		r.tick(m, dt)
	}
}

func (r *Runtime) tick(m *Module, dt float64) {
	start := r.host.Now()
	err := r.call(m.update, glua.LNumber(dt))
	m.LastMS = (r.host.Now() - start) * 1000
	m.Calls++
	if err == nil {
		m.fails = 0
		return
	}
	m.fails++
	m.Err = err.Error()
	r.record(fmt.Errorf("%s: %w", m.Name, err))
	if m.fails >= r.limit {
		m.Disabled = true
	}
}

// Modules returns every module in load order, for the panel and for tests.
func (r *Runtime) Modules() []*Module { return r.mods }

// Module looks one up by name.
func (r *Runtime) Module(name string) (*Module, bool) {
	m, ok := r.byName[name]
	return m, ok
}

// Infos is the panel's view: one line per module, no pointers.
func (r *Runtime) Infos() []Info {
	out := make([]Info, 0, len(r.mods))
	for _, m := range r.mods {
		out = append(out, Info{
			Name: m.Name, Tick: m.Spec.Tick, Calls: m.Calls,
			LastMS: m.LastMS, Disabled: m.Disabled, Err: m.Err,
			API: strings.Join(m.Spec.API, ","),
		})
	}
	return out
}

// Info is one row of the F3 panel.
type Info struct {
	Name     string
	Tick     string
	Calls    int
	LastMS   float64
	Disabled bool
	Err      string
	API      string
}

// Lines renders the panel section: one line per module, plus an error tail.
func (r *Runtime) Lines() []string {
	infos := r.Infos()
	lines := []string{fmt.Sprintf("modules %d  stack %d", len(infos), r.L.GetTop())}
	for _, in := range infos {
		state := "ok"
		if in.Disabled {
			state = "off"
		}
		line := fmt.Sprintf("%-8s %-6s %-3s calls %-6d %5.2fms  api %s",
			in.Name, in.Tick, state, in.Calls, in.LastMS, in.API)
		if in.Err != "" {
			line += "  ! " + in.Err
		}
		lines = append(lines, line)
	}
	if errs := r.Errors(); len(errs) > 0 {
		lines = append(lines, fmt.Sprintf("errors %d  last %s", len(errs), errs[len(errs)-1]))
	}
	return lines
}
