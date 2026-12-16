package lua

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	glua "github.com/yuin/gopher-lua"
)

// testHost answers from the test, so a module can be asked what it saw without a
// window.
type testHost struct {
	now   float64
	rand  float64
	logs  []string
	emits []string
}

func (h *testHost) host() Host {
	return Host{
		Log:  func(level, msg string) { h.logs = append(h.logs, level+": "+msg) },
		Now:  func() float64 { return h.now },
		Rand: func() float64 { return h.rand },
		Emit: func(name string, args ...float64) { h.emits = append(h.emits, name) },
	}
}

func writeModule(t *testing.T, root, name, spec, src string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if spec != "" {
		if err := os.WriteFile(filepath.Join(dir, "module.json"), []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if src != "" {
		if err := os.WriteFile(filepath.Join(dir, "init.lua"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func newTestRuntime(t *testing.T, budget int) (*Runtime, *testHost) {
	t.Helper()
	h := &testHost{now: 3, rand: 0.5}
	r := New(Options{Host: h.host(), Budget: budget, ErrorLimit: 1})
	t.Cleanup(r.Close)
	return r, h
}

func stateOf(t *testing.T, r *Runtime, name, key string) glua.LValue {
	t.Helper()
	m, ok := r.Module(name)
	if !ok {
		t.Fatalf("module %q not loaded", name)
	}
	return m.state.RawGetString(key)
}

// The sandbox is the product here: a module that can read a file or load one is
// a bug, not a feature.
func TestSandboxHasNoEscapeHatches(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "probe", `{"tick":"none"}`, `
		local function has(n) return type(_G[n]) ~= "nil" end
		state.os = has("os")
		state.io = has("io")
		state.require = has("require")
		state.dofile = has("dofile")
		state.loadfile = has("loadfile")
		state.load = has("load")
		state.loadstring = has("loadstring")
		state.dostring = has("dostring")
		state.debug = has("debug")
		state.collectgarbage = has("collectgarbage")
		state.package = has("package")
		state.module = has("module")
		state.newproxy = has("newproxy")
		state.g = type(_G) == "table"
		state.math = type(math) == "table"
	`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"os", "io", "require", "dofile", "loadfile", "load",
		"loadstring", "dostring", "debug", "collectgarbage", "package", "module", "newproxy"} {
		if v := stateOf(t, r, "probe", k); v != glua.LFalse && v != glua.LNil {
			t.Errorf("%s is reachable from a module (got %v)", k, v)
		}
	}
	for _, k := range []string{"g", "math"} {
		if v := stateOf(t, r, "probe", k); v != glua.LTrue {
			t.Errorf("%s missing from the module environment", k)
		}
	}
}

// Two modules must not be able to talk through globals. This is the property the
// whole package exists for.
func TestModulesCannotSeeEachOther(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "a", `{"tick":"none"}`, `
		leak = 1
		_G.other = 2
		string.format = function() return "broken" end
	`)
	writeModule(t, root, "b", `{"tick":"frame"}`, `
		function update(dt)
			state.leak = leak
			state.other = _G.other
			state.format = string.format("%d", 7)
		end
	`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	r.Update(0)
	if v := stateOf(t, r, "b", "leak"); v != glua.LNil {
		t.Errorf("module b sees module a's global: %v", v)
	}
	if v := stateOf(t, r, "b", "other"); v != glua.LNil {
		t.Errorf("module b sees module a's _G: %v", v)
	}
	if v := stateOf(t, r, "b", "format"); v != glua.LString("7") {
		t.Errorf("module a broke string.format for module b: %v", v)
	}
}

// A module only gets the host functions it declared. Declaring one and using
// another is the difference between a permission system and a suggestion.
func TestAPIWhitelistIsEnforced(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "quiet", `{"tick":"none","api":["log"]}`, `
		state.log = type(fox.log)
		state.warn = type(fox.warn)
		state.rand = type(fox.rand)
		state.emit = type(fox.emit)
	`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	if v := stateOf(t, r, "quiet", "log"); v != glua.LString("function") {
		t.Errorf("declared api missing: %v", v)
	}
	for _, k := range []string{"warn", "rand", "emit"} {
		if v := stateOf(t, r, "quiet", k); v != glua.LString("nil") {
			t.Errorf("undeclared api %s exists: %v", k, v)
		}
	}
}

func TestUnknownAPIIsRefused(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "loud", `{"tick":"none","api":["playMusic"]}`, `state.x = 1`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	m, _ := r.Module("loud")
	if !m.Disabled {
		t.Fatal("module with an unknown api loaded")
	}
	if !strings.Contains(m.Err, "playMusic") || !strings.Contains(m.Err, "known:") {
		t.Errorf("error should name the api and the alternatives: %q", m.Err)
	}
}

func TestBrokenModuleKeepsPlaceSoThePanelCanSayIt(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "typo", `{"tick":"none"}`, `state.x = `)
	writeModule(t, root, "fine", `{"tick":"frame"}`, `function update(dt) state.n = 1 end`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	if len(r.Modules()) != 2 {
		t.Fatalf("a broken module must still take a row: got %d rows", len(r.Modules()))
	}
	m, _ := r.Module("typo")
	if !m.Disabled || m.Err == "" {
		t.Error("broken module is not marked disabled with a reason")
	}
	r.Update(0)
	if v := stateOf(t, r, "fine", "n"); v != glua.LNumber(1) {
		t.Error("one broken module stopped a good one from running")
	}
	if !strings.Contains(strings.Join(r.Lines(), "\n"), "typo") {
		t.Error("panel does not show the broken module")
	}
}

// The budget is an instruction count, so the same script stops at the same
// number every run. If this test ever becomes flaky, the promise that a
// deterministic module behaves the same on two machines is gone.
func TestBudgetIsDeterministic(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "spin", `{"tick":"frame","deterministic":true}`, `
		function update(dt)
			while true do
				state.n = (state.n or 0) + 1
			end
		end
	`)
	var first glua.LValue
	for run := 0; run < 3; run++ {
		r, _ := newTestRuntime(t, 5000)
		if err := r.LoadDir(root); err != nil {
			t.Fatal(err)
		}
		r.Update(0)
		m, _ := r.Module("spin")
		if !m.Disabled {
			t.Fatal("runaway module was not disabled")
		}
		if !strings.Contains(m.Err, "over budget") {
			t.Fatalf("error should name the budget: %q", m.Err)
		}
		n := stateOf(t, r, "spin", "n")
		if first == nil {
			first = n
			continue
		}
		if n != first {
			t.Fatalf("budget is not reproducible: run %d reached %v, first reached %v", run, n, first)
		}
	}
}

func TestDeepRecursionIsAnErrorNotACrash(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "deep", `{"tick":"frame"}`, `
		local function f(n) return f(n + 1) + 1 end
		function update(dt) f(1) end
	`)
	r, _ := newTestRuntime(t, 100000)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	r.Update(0)
	m, _ := r.Module("deep")
	if !m.Disabled {
		t.Fatal("infinite recursion did not disable the module")
	}
}

func TestDeterministicModuleHasNoMathRandom(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "det", `{"tick":"none","deterministic":true,"api":["rand"]}`, `
		state.random = type(math.random)
		state.seed = type(math.randomseed)
		state.foxrand = type(fox.rand)
	`)
	writeModule(t, root, "loose", `{"tick":"none"}`, `state.random = type(math.random)`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	if v := stateOf(t, r, "det", "random"); v != glua.LString("nil") {
		t.Errorf("deterministic module kept math.random: %v", v)
	}
	if v := stateOf(t, r, "det", "foxrand"); v != glua.LString("function") {
		t.Errorf("deterministic module lost the injected rand: %v", v)
	}
	if v := stateOf(t, r, "loose", "random"); v != glua.LString("function") {
		t.Errorf("a non-deterministic module lost math.random: %v", v)
	}
}

func TestEmitReachesTheHost(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "spawner", `{"tick":"frame","api":["emit","rand","time"]}`, `
		function update(dt)
			fox.emit("crate", 3)
			state.r = fox.rand()
			state.t = fox.time()
			print("hello")
		end
	`)
	r, h := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	r.Update(0)
	if len(h.emits) != 1 || h.emits[0] != "crate" {
		t.Fatalf("emit did not reach the host: %v", h.emits)
	}
	if v := stateOf(t, r, "spawner", "r"); v != glua.LNumber(0.5) {
		t.Errorf("fox.rand should come from the host (seeded), got %v", v)
	}
	if v := stateOf(t, r, "spawner", "t"); v != glua.LNumber(3) {
		t.Errorf("fox.time should be the game clock, got %v", v)
	}
	if len(h.logs) != 1 || !strings.Contains(h.logs[0], "hello") {
		t.Errorf("print should reach the host log: %v", h.logs)
	}
}

func TestReloadKeepsWorkingCodeOnSyntaxError(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "hot", `{"tick":"frame"}`, `
		function update(dt) state.n = (state.n or 0) + 1 end
	`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	r.Update(0)
	r.Update(0)

	path := filepath.Join(root, "hot", "init.lua")
	if err := os.WriteFile(path, []byte("function update(dt) state.n = "), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.Reload("hot"); err == nil {
		t.Fatal("a syntax error was reported as success")
	}
	if v := stateOf(t, r, "hot", "n"); v != glua.LNumber(2) {
		t.Fatalf("state must survive a failed reload, got %v", v)
	}

	if err := os.WriteFile(path, []byte(`function update(dt) state.n = (state.n or 0) + 10 end`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.Reload("hot"); err != nil {
		t.Fatal(err)
	}
	r.Update(0)
	if v := stateOf(t, r, "hot", "n"); v != glua.LNumber(12) {
		t.Fatalf("reload did not install the new update: got %v", v)
	}
}

func TestStartRunsOnceAndStatePersists(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "init", `{"tick":"frame"}`, `
		function start() state.starts = (state.starts or 0) + 1 end
		function update(dt) state.ticks = (state.ticks or 0) + 1 end
	`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	r.Update(0)
	if v := stateOf(t, r, "init", "starts"); v != glua.LNumber(1) {
		t.Errorf("start should run once on load, got %v", v)
	}
	if v := stateOf(t, r, "init", "ticks"); v != glua.LNumber(1) {
		t.Errorf("update did not run, got %v", v)
	}
}

func TestMissingSpecIsRefused(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "bare", "", `function update(dt) end`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	m, _ := r.Module("bare")
	if !m.Disabled || !strings.Contains(m.Err, "module.json") {
		t.Errorf("module without module.json should be refused: %v", m.Err)
	}
}

func TestUnknownSpecFieldIsRefused(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "odd", `{"tick":"frame","render":true}`, `function update(dt) end`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	m, _ := r.Module("odd")
	if !m.Disabled {
		t.Error("an unknown field in module.json should be refused, not ignored")
	}
}

func TestTickNoneNeedsNoUpdate(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "passive", `{"tick":"none"}`, `state.ready = true`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	m, _ := r.Module("passive")
	if m.Disabled {
		t.Fatalf("a none-tick module should load: %s", m.Err)
	}
	r.Update(0)
	if m.Calls != 0 {
		t.Errorf("a none-tick module must not be called by Update, got %d calls", m.Calls)
	}
}

func TestSecondModulesAreNotCalledEveryFrame(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, "clock", `{"tick":"second"}`, `function update(dt) state.n = (state.n or 0) + 1 end`)
	r, _ := newTestRuntime(t, 0)
	if err := r.LoadDir(root); err != nil {
		t.Fatal(err)
	}
	r.Update(0)
	m, _ := r.Module("clock")
	if m.Calls != 0 {
		t.Fatalf("second-tick module ran on a frame: %d", m.Calls)
	}
	r.EachSecond(1)
	if m.Calls != 1 {
		t.Fatalf("second-tick module did not run on a second: %d", m.Calls)
	}
}

func BenchmarkTick(b *testing.B) {
	root := b.TempDir()
	dir := filepath.Join(root, "bench")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		b.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"tick":"frame","api":["rand","emit"]}`), 0o644)
	os.WriteFile(filepath.Join(dir, "init.lua"), []byte(`
		function update(dt)
			state.t = (state.t or 0) + dt
			if state.t > 1 then state.t = 0; fox.emit("tick", 1) end
		end
	`), 0o644)
	h := &testHost{}
	r := New(Options{Host: h.host()})
	defer r.Close()
	if err := r.LoadDir(root); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Update(1.0 / 60)
	}
}

// BenchmarkRunaway answers "what does an instruction cost", which is the number
// DefaultBudget is made of. Each iteration spends a full budget and is stopped
// by it, so ns/op divided by the budget is the cost of one instruction.
func BenchmarkRunaway(b *testing.B) {
	root := b.TempDir()
	dir := filepath.Join(root, "spin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		b.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "module.json"), []byte(`{"tick":"frame"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "init.lua"), []byte(`
		function update(dt)
			local n = 0
			while true do n = n + 1 end
		end
	`), 0o644)
	th := &testHost{}
	r := New(Options{Host: th.host(), Budget: 100000, ErrorLimit: 1 << 30})
	defer r.Close()
	if err := r.LoadDir(root); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Update(1.0 / 60)
	}
}
