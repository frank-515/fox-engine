package vm

import (
	"strings"
	"testing"
)

// run compiles and runs a script to completion with a fresh machine.
func run(t *testing.T, src string, hosts map[string]Host, globals map[string]Value) *Machine {
	t.Helper()
	arities := map[string]int{}
	for name, h := range hosts {
		arity := hostArity(name)
		_ = h
		arities[name] = arity
	}
	p, err := Compile(src, arities)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	m, err := New(p, Options{Globals: globals, Hosts: hosts})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	m.Run()
	if err := m.Err(); err != nil {
		t.Fatalf("run: %v", err)
	}
	return m
}

// hostArity is the arity table the tests share: every host in the tests takes
// the number of arguments its name says it does.
func hostArity(name string) int {
	switch name {
	case "log", "spawn":
		return 1
	case "add":
		return 2
	case "tick":
		return 0
	}
	return 0
}

func num(t *testing.T, m *Machine, name string) float64 {
	t.Helper()
	v := m.Global(name)
	if v.Kind != Num {
		t.Fatalf("%s is %s, want a number", name, v.typeName())
	}
	return v.N
}

func TestArithmeticAndPrecedence(t *testing.T) {
	m := run(t, `
let a = 1 + 2 * 3;
let b = (1 + 2) * 3;
let c = 10 / 4;
let d = 7 % 3;
let e = -a + 1;
let s = "fox" + "!" + "?";
`, nil, nil)

	if got := num(t, m, "a"); got != 7 {
		t.Errorf("a = %v, want 7 (multiplication binds tighter)", got)
	}
	if got := num(t, m, "b"); got != 9 {
		t.Errorf("b = %v, want 9", got)
	}
	if got := num(t, m, "c"); got != 2.5 {
		t.Errorf("c = %v, want 2.5 (division is real, not integer)", got)
	}
	if got := num(t, m, "d"); got != 1 {
		t.Errorf("d = %v, want 1", got)
	}
	if got := num(t, m, "e"); got != -6 {
		t.Errorf("e = %v, want -6", got)
	}
	if got := m.Global("s").S; got != "fox!?" {
		t.Errorf("s = %q, want fox!?", got)
	}
}

func TestConditionsAndBranches(t *testing.T) {
	m := run(t, `
let hp = 2;
let out = 0;
if (hp > 1) { out = 10; } else { out = 20; }
if (hp >= 3) { out = out + 100; } else if (hp == 2) { out = out + 1; } else { out = out + 1000; }
let t = true && !false;
let f = false || false;
`, nil, nil)

	if got := num(t, m, "out"); got != 11 {
		t.Errorf("out = %v, want 11 (else-if chain)", got)
	}
	if got := m.Global("t"); got.Kind != Bool || !got.B {
		t.Errorf("t = %v, want true", got)
	}
	if got := m.Global("f"); got.Kind != Bool || got.B {
		t.Errorf("f = %v, want false", got)
	}
}

func TestShortCircuit(t *testing.T) {
	calls := 0
	hosts := map[string]Host{
		"tick": func(args []Value) (Value, error) {
			calls++
			return Number(0), nil
		},
	}
	// The third clause must not run: `false && ...` is false without asking.
	run(t, `
let x = false && (tick() == 0);
let y = true || (tick() == 0);
`, hosts, nil)
	if calls != 0 {
		t.Fatalf("short circuit ran the right-hand side %d times, want 0", calls)
	}
}

func TestWhileAndYield(t *testing.T) {
	// A cutscene that counts to five over five frames: one increment per Run.
	hosts := map[string]Host{}
	_ = hosts
	p, err := Compile(`
let n = 0;
while (n < 5) { n = n + 1; yield; }
let done = true;
`, map[string]int{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	m, err := New(p, Options{})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	runs := 0
	for !m.Done() && runs < 20 {
		status := m.Run()
		runs++
		if status == Failed {
			t.Fatalf("run: %v", m.Err())
		}
	}
	if runs != 6 {
		t.Fatalf("script took %d runs, want 6 (five increments, then the tail)", runs)
	}
	if got := num(t, m, "n"); got != 5 {
		t.Fatalf("n = %v, want 5", got)
	}
	if got := m.Global("done"); !got.B {
		t.Fatalf("done = %v, want true", got)
	}
}

func TestHostCalls(t *testing.T) {
	var seen []Value
	hosts := map[string]Host{
		"log": func(args []Value) (Value, error) {
			seen = append(seen, args[0])
			return Value{}, nil
		},
		"add": func(args []Value) (Value, error) {
			a, _ := args[0].num()
			b, _ := args[1].num()
			return Number(a + b), nil
		},
	}
	m := run(t, `
let hp = 3;
log("start");
hp = add(hp, 4);
log(hp);
`, hosts, nil)

	if len(seen) != 2 {
		t.Fatalf("host saw %d calls, want 2", len(seen))
	}
	if seen[0].S != "start" {
		t.Errorf("first log = %v, want \"start\"", seen[0])
	}
	if seen[1].N != 7 {
		t.Errorf("second log = %v, want 7", seen[1])
	}
	if got := num(t, m, "hp"); got != 7 {
		t.Errorf("hp = %v, want 7", got)
	}
}

func TestGlobalsAreSharedWithTheGame(t *testing.T) {
	// The game seeds a variable, the script reads and writes it, the game reads
	// it back: that is the whole contract between a level and its script.
	p, err := Compile(`hp = hp - 1;`, map[string]int{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	m, err := New(p, Options{Globals: map[string]Value{"hp": Number(3)}})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	m.Run()
	if got := num(t, m, "hp"); got != 2 {
		t.Fatalf("hp = %v, want 2", got)
	}
	m.SetGlobal("hp", Number(9))
	if got := m.Global("hp"); got.N != 9 {
		t.Fatalf("the game's write did not land: %v", got)
	}
}

func TestRuntimeErrorsCarryTheLine(t *testing.T) {
	arities := map[string]int{}
	p, err := Compile("let a = 1;\nlet b = a / 0;\n", arities)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	m, err := New(p, Options{})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if status := m.Run(); status != Failed {
		t.Fatalf("status = %v, want failed", status)
	}
	if msg := m.Err().Error(); !strings.Contains(msg, "line 2") || !strings.Contains(msg, "division by zero") {
		t.Fatalf("error = %q, want the line and the reason", msg)
	}
}

func TestTypeErrorsAreNotSilent(t *testing.T) {
	p, err := Compile("if (1) { let x = 1; }", map[string]int{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	m, err := New(p, Options{})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	m.Run()
	if m.Err() == nil || !strings.Contains(m.Err().Error(), "condition must be a boolean") {
		t.Fatalf("a number as a condition must fail, got %v", m.Err())
	}
}

func TestUndeclaredReadsAsZeroAndRedeclareFails(t *testing.T) {
	m := run(t, `let z = nothing_here + 1;`, nil, nil)
	if got := num(t, m, "z"); got != 1 {
		t.Fatalf("z = %v, want 1", got)
	}

	p, err := Compile("let a = 1; let a = 2;", map[string]int{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	m2, err := New(p, Options{})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	m2.Run()
	if m2.Err() == nil || !strings.Contains(m2.Err().Error(), "already declared") {
		t.Fatalf("a second `let` of the same name must fail, got %v", m2.Err())
	}
}

func TestEndlessLoopGivesTheFrameBack(t *testing.T) {
	// The reason fuel exists: `while (true) {}` must cost one frame, not the
	// process.
	p, err := Compile("let n = 0; while (true) { n = n + 1; }", map[string]int{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	m, err := New(p, Options{Fuel: 500})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if status := m.Run(); status != OutOfFuel {
		t.Fatalf("status = %v, want out-of-fuel", status)
	}
	if m.Done() {
		t.Fatal("out of fuel is not the end of the script")
	}
	if m.Steps() != 500 {
		t.Fatalf("ran %d steps, want exactly 500", m.Steps())
	}
	if got := num(t, m, "n"); got == 0 {
		t.Fatal("the loop body never ran")
	}
}

func TestCompileErrorsNameTheLine(t *testing.T) {
	cases := []struct{ src, want string }{
		{"let a = 1\n", "expected \";\""},
		{"let = 2;", "expected a name"},
		{"if (true) { ", "unclosed block"},
		{"let a = \"oops;", "unterminated string"},
		{"let a = nope(1);", "no host function"},
	}
	for _, c := range cases {
		_, err := Compile(c.src, map[string]int{})
		if err == nil {
			t.Errorf("%q compiled, want an error", c.src)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q gave %q, want %q", c.src, err.Error(), c.want)
		}
		if _, ok := err.(*SyntaxError); !ok {
			t.Errorf("%q gave %T, want *SyntaxError", c.src, err)
		}
	}
}

func TestArityIsCheckedAtCompileTime(t *testing.T) {
	_, err := Compile(`log("a", "b");`, map[string]int{"log": 1})
	if err == nil || !strings.Contains(err.Error(), "takes 1 arguments, 2 given") {
		t.Fatalf("err = %v, want an arity error", err)
	}
}

func TestNewRejectsAMissingHost(t *testing.T) {
	p, err := Compile(`log("x");`, map[string]int{"log": 1})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if _, err := New(p, Options{}); err == nil || !strings.Contains(err.Error(), "does not provide") {
		t.Fatalf("err = %v, want a missing-host error", err)
	}
}

func TestValidateRejectsHandBuiltJunk(t *testing.T) {
	cases := []struct {
		name string
		p    *Prog
		want string
	}{
		{"empty", &Prog{}, "empty program"},
		{"bad jump", &Prog{Code: []Instr{{Op: OpJump, A: 99}}}, "jump to 99"},
		{"bad const", &Prog{Code: []Instr{{Op: OpConst, A: 0}}}, "const 0 out of 0"},
		{"stack underflow", &Prog{Code: []Instr{{Op: OpAdd}}}, "needs two values"},
		{"arity mismatch", &Prog{Code: []Instr{{Op: OpCall, A: 0, B: 2}}, Hosts: []string{"f"}, Args: []int{1}}, "takes 1 args"},
	}
	for _, c := range cases {
		err := c.p.Validate()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestCompileIsDeterministic(t *testing.T) {
	src := `let a = 1 + 2; log("x"); if (a > 2) { a = a - 1; }`
	hosts := map[string]int{"log": 1}
	one, err := Compile(src, hosts)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	two, err := Compile(src, hosts)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if one.Disasm() != two.Disasm() {
		t.Fatal("two compiles of the same source differ:\n" + one.Disasm() + "\n---\n" + two.Disasm())
	}
	if len(one.Consts) != len(two.Consts) || len(one.Globals) != len(two.Globals) {
		t.Fatal("constant or global interning is not deterministic")
	}
}

func TestTraceSeesEveryStep(t *testing.T) {
	p, err := Compile("let a = 1 + 1;", map[string]int{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	seen := 0
	m, err := New(p, Options{Trace: func(pc int, in Instr, stack []Value) {
		seen++
		if pc < 0 || pc >= len(p.Code) {
			t.Fatalf("trace got pc %d outside the program", pc)
		}
	}})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	m.Run()
	if seen != m.Steps() {
		t.Fatalf("trace saw %d steps, machine counted %d", seen, m.Steps())
	}
}

func TestDisasmMentionsSourceLines(t *testing.T) {
	p, err := Compile("let a = 1;\nlet b = a + 1;", map[string]int{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	d := p.Disasm()
	if !strings.Contains(d, "L2") || !strings.Contains(d, "add") {
		t.Fatalf("disassembly is not useful:\n%s", d)
	}
}
