package vm

import (
	"fmt"
	"math"
)

// Limits. These are not tuning knobs: they are the reason a bad script is a
// message rather than a hung game.
const (
	// MaxStack is the deepest expression a program may evaluate. 64 is far more
	// than any hand-written level script needs and far less than enough to hide
	// a stack bug.
	MaxStack = 64
	// DefaultFuel is how many instructions one Run may execute. At 60 Hz this is
	// a third of a millisecond of budget on any machine this engine targets.
	DefaultFuel = 20000
)

// Host is one function a script can call: the only door out of the VM.
//
// It takes the arguments the script passed and returns one value. An error
// stops the script with the host's name and the source line attached, which is
// the difference between "the door would not open" and "call 3 failed".
type Host func(args []Value) (Value, error)

// Status is why Run came back.
type Status uint8

const (
	// Yielded means the script handed the frame back and can be resumed.
	Yielded Status = iota
	// Halted means the script reached its end (or returned).
	Halted
	// OutOfFuel means the script used its whole budget; it is not done and will
	// continue on the next Run. A script that never yields therefore still gives
	// the frame back.
	OutOfFuel
	// Failed means the script raised an error and stopped for good.
	Failed
)

// String names the status.
func (s Status) String() string {
	switch s {
	case Yielded:
		return "yielded"
	case Halted:
		return "halted"
	case OutOfFuel:
		return "out-of-fuel"
	case Failed:
		return "failed"
	}
	return fmt.Sprintf("status(%d)", uint8(s))
}

// Options is how a machine is built: what it can see, and how much it may run.
type Options struct {
	// Globals seeds the world the script starts in. Names the program does not
	// declare are still readable and writable: a level script reading `hp` is
	// reading the game's variable, not a copy of it.
	Globals map[string]Value
	// Hosts is the script's whole vocabulary of side effects.
	Hosts map[string]Host
	// Fuel overrides DefaultFuel for one Run. Zero means the default.
	Fuel int
	// Trace, when set, is called before every instruction. It is the debugger:
	// the disassembly says what the program is, the trace says where it is.
	Trace func(pc int, in Instr, stack []Value)
}

// Machine is one running script. It owns its stack and program counter, and
// reads and writes the globals it was handed.
type Machine struct {
	prog    *Prog
	stack   []Value
	globals map[string]Value
	hosts   map[string]Host
	fuel    int
	pc      int
	steps   int
	done    bool
	err     error
	trace   func(pc int, in Instr, stack []Value)
}

// New compiles nothing: it takes a program that is already built (from Compile
// or from disk) and checks that it is runnable against the hosts it is given.
func New(p *Prog, o Options) (*Machine, error) {
	if p == nil {
		return nil, fmt.Errorf("vm: nil program")
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	hosts := make(map[string]Host, len(p.Hosts))
	for _, name := range p.Hosts {
		h, ok := o.Hosts[name]
		if !ok {
			return nil, fmt.Errorf("vm: program calls %q, which the host does not provide", name)
		}
		hosts[name] = h
	}
	globals := make(map[string]Value, len(o.Globals)+8)
	for k, v := range o.Globals {
		globals[k] = v
	}
	fuel := o.Fuel
	if fuel <= 0 {
		fuel = DefaultFuel
	}
	return &Machine{
		prog:    p,
		stack:   make([]Value, 0, 16),
		globals: globals,
		hosts:   hosts,
		fuel:    fuel,
		trace:   o.Trace,
	}, nil
}

// Run executes until the script yields, halts, fails or spends its fuel.
//
// Calling Run after Halted is harmless: it returns Halted again with the same
// result, so a scheduler does not need a flag of its own.
func (m *Machine) Run() Status {
	if m.err != nil {
		return Failed
	}
	if m.done {
		return Halted
	}
	spent := 0
	for spent < m.fuel {
		if m.pc < 0 || m.pc >= len(m.prog.Code) {
			m.fail(fmt.Errorf("program counter left the program at %d", m.pc))
			return Failed
		}
		in := m.prog.Code[m.pc]
		if m.trace != nil {
			m.trace(m.pc, in, m.stack)
		}
		m.pc++
		m.steps++
		spent++

		status, stop := m.exec(in)
		if stop {
			return status
		}
	}
	return OutOfFuel
}

// exec runs one instruction and reports whether the caller should stop.
func (m *Machine) exec(in Instr) (Status, bool) {
	switch in.Op {
	case OpNop:
		return 0, false
	case OpConst:
		m.push(m.prog.Consts[in.A])
	case OpGlobal:
		m.push(m.globals[m.prog.Globals[in.A]])
	case OpDeclare:
		name := m.prog.Globals[in.A]
		if _, ok := m.globals[name]; ok {
			m.fail(fmt.Errorf("`%s` is already declared", name))
			return Failed, true
		}
		m.globals[name] = Value{}
	case OpStore:
		name := m.prog.Globals[in.A]
		v, ok := m.peek()
		if !ok {
			m.fail(fmt.Errorf("store `%s` with an empty stack", name))
			return Failed, true
		}
		m.globals[name] = v
	case OpDrop:
		if _, ok := m.pop(); !ok {
			m.fail(fmt.Errorf("drop with an empty stack"))
			return Failed, true
		}
	case OpDup:
		v, ok := m.peek()
		if !ok {
			m.fail(fmt.Errorf("dup with an empty stack"))
			return Failed, true
		}
		m.push(v)
	case OpAdd, OpSub, OpMul, OpDiv, OpMod:
		if !m.arith(in.Op) {
			return Failed, true
		}
	case OpNeg:
		v, ok := m.pop()
		if !ok {
			m.fail(fmt.Errorf("neg with an empty stack"))
			return Failed, true
		}
		n, err := v.num()
		if err != nil {
			m.fail(err)
			return Failed, true
		}
		m.push(Number(-n))
	case OpNot:
		v, ok := m.pop()
		if !ok {
			m.fail(fmt.Errorf("not with an empty stack"))
			return Failed, true
		}
		b, err := v.truthy()
		if err != nil {
			m.fail(err)
			return Failed, true
		}
		m.push(Boolean(!b))
	case OpEq, OpNe:
		b, a, ok := m.two()
		if !ok {
			return Failed, true
		}
		eq := equal(a, b)
		if in.Op == OpNe {
			eq = !eq
		}
		m.push(Boolean(eq))
	case OpLt, OpLe, OpGt, OpGe:
		b, a, ok := m.two()
		if !ok {
			return Failed, true
		}
		c, err := order(a, b)
		if err != nil {
			m.fail(err)
			return Failed, true
		}
		var r bool
		switch in.Op {
		case OpLt:
			r = c < 0
		case OpLe:
			r = c <= 0
		case OpGt:
			r = c > 0
		default:
			r = c >= 0
		}
		m.push(Boolean(r))
	case OpJump:
		m.pc = int(in.A)
	case OpJumpFalse, OpJumpTrue:
		v, ok := m.pop()
		if !ok {
			m.fail(fmt.Errorf("branch with an empty stack"))
			return Failed, true
		}
		cond, err := v.truthy()
		if err != nil {
			m.fail(err)
			return Failed, true
		}
		if cond == (in.Op == OpJumpTrue) {
			m.pc = int(in.A)
		}
	case OpCall:
		if !m.call(in) {
			return Failed, true
		}
	case OpReturn, OpHalt:
		m.done = true
		return Halted, true
	case OpYield:
		return Yielded, true
	default:
		m.fail(fmt.Errorf("unknown op %s at %d", in.Op, m.pc-1))
		return Failed, true
	}
	return 0, false
}

// arith pops two values and pushes the result of one binary operator.
func (m *Machine) arith(op Op) bool {
	b, a, ok := m.two()
	if !ok {
		return false
	}
	//
	// `+` is the one overloaded operator: two strings concatenate. Everything
	// else is numbers only, because "what does string minus number mean" has no
	// answer worth writing down.
	if op == OpAdd && a.Kind == Str && b.Kind == Str {
		m.push(Text(a.S + b.S))
		return true
	}
	x, err := a.num()
	if err != nil {
		m.fail(err)
		return false
	}
	y, err := b.num()
	if err != nil {
		m.fail(err)
		return false
	}
	switch op {
	case OpAdd:
		m.push(Number(x + y))
	case OpSub:
		m.push(Number(x - y))
	case OpMul:
		m.push(Number(x * y))
	case OpDiv:
		if y == 0 {
			m.fail(fmt.Errorf("division by zero"))
			return false
		}
		m.push(Number(x / y))
	default:
		if y == 0 {
			m.fail(fmt.Errorf("modulo by zero"))
			return false
		}
		m.push(Number(floatMod(x, y)))
	}
	return true
}

// floatMod is the remainder with the sign of the divisor, which is what every
// language a level author has met does: -7 % 3 is 2, not -1.
func floatMod(x, y float64) float64 {
	r := math.Mod(x, y)
	if r != 0 && (r < 0) != (y < 0) {
		r += y
	}
	return r
}

// call invokes a host: it takes its arguments off the stack and pushes exactly
// one result, so the stack effect is known without knowing the host.
func (m *Machine) call(in Instr) bool {
	n := int(in.B)
	args := make([]Value, n)
	for i := n - 1; i >= 0; i-- {
		v, ok := m.pop()
		if !ok {
			m.fail(fmt.Errorf("call %s with %d args missing", m.prog.Hosts[in.A], n-i))
			return false
		}
		args[i] = v
	}
	name := m.prog.Hosts[in.A]
	out, err := m.hosts[name](args)
	if err != nil {
		m.failAt(name, err)
		return false
	}
	m.push(out)
	return true
}

// fail records an error with the instruction it happened on.
func (m *Machine) fail(err error) {
	pc := m.pc - 1
	if pc >= 0 && pc < len(m.prog.Code) && m.prog.Code[pc].Line > 0 {
		err = fmt.Errorf("line %d: %w", m.prog.Code[pc].Line, err)
	}
	m.err = err
	m.done = true
}

// failAt records a host error with the host name attached.
func (m *Machine) failAt(host string, err error) {
	m.fail(fmt.Errorf("%s: %w", host, err))
}

func (m *Machine) push(v Value) {
	if len(m.stack) >= MaxStack {
		m.fail(fmt.Errorf("stack overflow (%d values)", len(m.stack)))
		return
	}
	m.stack = append(m.stack, v)
}

func (m *Machine) pop() (Value, bool) {
	if len(m.stack) == 0 {
		return Value{}, false
	}
	v := m.stack[len(m.stack)-1]
	m.stack = m.stack[:len(m.stack)-1]
	return v, true
}

func (m *Machine) peek() (Value, bool) {
	if len(m.stack) == 0 {
		return Value{}, false
	}
	return m.stack[len(m.stack)-1], true
}

// two pops b then a, which is the order every binary operator reads in.
func (m *Machine) two() (b, a Value, ok bool) {
	b, ok = m.pop()
	if !ok {
		m.fail(fmt.Errorf("operator with an empty stack"))
		return b, a, false
	}
	a, ok = m.pop()
	if !ok {
		m.fail(fmt.Errorf("operator with one value on the stack"))
		return b, a, false
	}
	return b, a, true
}

// Done reports whether the script can never make progress again.
func (m *Machine) Done() bool { return m.done }

// Err returns the error that stopped the script, or nil.
func (m *Machine) Err() error { return m.err }

// Steps is how many instructions have run, across every Run so far.
func (m *Machine) Steps() int { return m.steps }

// PC is the next instruction to run.
func (m *Machine) PC() int { return m.pc }

// Depth is how many values are on the stack, which is what a debug view shows.
func (m *Machine) Depth() int { return len(m.stack) }

// Global reads a variable by name. It is how the game inspects a script.
func (m *Machine) Global(name string) Value { return m.globals[name] }

// SetGlobal writes a variable, which is how the game hands the script new input
// between frames.
func (m *Machine) SetGlobal(name string, v Value) { m.globals[name] = v }

// Globals returns a copy of the script's variables, sorted by name by the caller
// if it wants an order: the map itself is deliberately not the contract.
func (m *Machine) Globals() map[string]Value {
	out := make(map[string]Value, len(m.globals))
	for k, v := range m.globals {
		out[k] = v
	}
	return out
}
