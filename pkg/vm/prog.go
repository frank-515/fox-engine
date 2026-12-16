package vm

import (
	"fmt"
	"strings"
)

// Op is one instruction. The set is closed on purpose: adding an op is a change
// to what every script can mean, so it needs a decision, not a Tuesday.
type Op uint8

const (
	// OpNop does nothing; the compiler emits it where a line needs an anchor.
	OpNop Op = iota
	// OpConst pushes Consts[A].
	OpConst
	// OpGlobal pushes the value of Globals[A].
	OpGlobal
	// OpStore sets Globals[A] to the top of the stack, and leaves it there.
	OpStore
	// OpDeclare declares Globals[A] in this frame's scope (a `let`).
	OpDeclare
	// OpDrop throws away the top of the stack.
	OpDrop
	// OpDup pushes a copy of the top of the stack.
	OpDup

	// Arithmetic: they pop b then a and push the result.
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpMod
	OpNeg
	OpNot

	// Comparison: they pop b then a and push a boolean.
	OpEq
	OpNe
	OpLt
	OpLe
	OpGt
	OpGe

	// OpJump sets the pc to A.
	OpJump
	// OpJumpFalse pops a condition and jumps to A when it is false.
	OpJumpFalse
	// OpJumpTrue pops a condition and jumps to A when it is true.
	OpJumpTrue

	// OpCall calls Hosts[A] with B arguments and pushes its result, if any.
	OpCall
	// OpReturn ends the script.
	OpReturn
	// OpYield hands the frame back; the next Run continues after it.
	OpYield
	// OpHalt is what the compiler puts at the end: the script ran out.
	OpHalt
)

// opNames is the disassembler's table. A missing entry prints the number, which
// is ugly but never lies.
var opNames = [...]string{
	OpNop:       "nop",
	OpConst:     "const",
	OpGlobal:    "global",
	OpStore:     "store",
	OpDeclare:   "declare",
	OpDrop:      "drop",
	OpDup:       "dup",
	OpAdd:       "add",
	OpSub:       "sub",
	OpMul:       "mul",
	OpDiv:       "div",
	OpMod:       "mod",
	OpNeg:       "neg",
	OpNot:       "not",
	OpEq:        "eq",
	OpNe:        "ne",
	OpLt:        "lt",
	OpLe:        "le",
	OpGt:        "gt",
	OpGe:        "ge",
	OpJump:      "jump",
	OpJumpFalse: "jumpfalse",
	OpJumpTrue:  "jumptrue",
	OpCall:      "call",
	OpReturn:    "return",
	OpYield:     "yield",
	OpHalt:      "halt",
}

// String names the op, or reports the number when the table has no entry.
func (o Op) String() string {
	if int(o) < len(opNames) && opNames[o] != "" {
		return opNames[o]
	}
	return fmt.Sprintf("op(%d)", uint8(o))
}

// Instr is one instruction: an op, two integer operands and a line number.
//
// The line is not for the machine; it is for the person who gets "expected a
// number, got string" three frames into a cutscene.
type Instr struct {
	Op Op
	A  int32
	B  int32
	// Line is 1-based, 0 when the instruction came from somewhere other than
	// source text.
	Line int
}

// Prog is a compiled script: code plus the two tables the code indexes.
//
// Consts, Globals and Hosts are slices, not maps, so a program's meaning cannot
// depend on iteration order.
type Prog struct {
	Code    []Instr
	Consts  []Value
	Globals []string
	Hosts   []string
	// Args is how many arguments each host takes, parallel to Hosts. A mismatch
	// is a compile-time error, not a surprise at 3am.
	Args []int
}

// Validate is the check every Prog goes through before it runs: jumps land
// inside the code, tables are indexed in range, the stack cannot underflow.
//
// It exists because a Prog can be built by hand or loaded from disk; "the
// compiler would never do that" is exactly the assumption that turns a data file
// into a panic.
func (p *Prog) Validate() error {
	if len(p.Code) == 0 {
		return fmt.Errorf("vm: empty program")
	}
	if len(p.Args) != len(p.Hosts) {
		return fmt.Errorf("vm: %d hosts but %d arities", len(p.Hosts), len(p.Args))
	}
	depth, maxDepth := 0, 0
	for pc, in := range p.Code {
		// Depth is tracked on the fall-through path only; jumps are checked for
		// landing inside the code, which is what a corrupt table can violate.
		switch in.Op {
		case OpConst:
			if int(in.A) >= len(p.Consts) {
				return fmt.Errorf("vm: pc %d: const %d out of %d", pc, in.A, len(p.Consts))
			}
			depth++
		case OpGlobal, OpDeclare:
			if int(in.A) >= len(p.Globals) {
				return fmt.Errorf("vm: pc %d: global %d out of %d", pc, in.A, len(p.Globals))
			}
			if in.Op == OpGlobal {
				depth++
			}
		case OpStore:
			if int(in.A) >= len(p.Globals) {
				return fmt.Errorf("vm: pc %d: global %d out of %d", pc, in.A, len(p.Globals))
			}
			if depth < 1 {
				return fmt.Errorf("vm: pc %d: store with an empty stack", pc)
			}
		case OpCall:
			if int(in.A) >= len(p.Hosts) {
				return fmt.Errorf("vm: pc %d: host %d out of %d", pc, in.A, len(p.Hosts))
			}
			if int(in.B) != p.Args[in.A] {
				return fmt.Errorf("vm: pc %d: %s takes %d args, called with %d", pc, p.Hosts[in.A], p.Args[in.A], in.B)
			}
			if depth < int(in.B) {
				return fmt.Errorf("vm: pc %d: call with %d values on the stack", pc, depth)
			}
			depth -= int(in.B)
			depth++ // the result slot; a host with no result pushes null-ish zero
		case OpAdd, OpSub, OpMul, OpDiv, OpMod, OpEq, OpNe, OpLt, OpLe, OpGt, OpGe:
			if depth < 2 {
				return fmt.Errorf("vm: pc %d: %s needs two values", pc, in.Op)
			}
			depth--
		case OpNeg, OpNot:
			if depth < 1 {
				return fmt.Errorf("vm: pc %d: %s needs a value", pc, in.Op)
			}
		case OpDrop:
			if depth < 1 {
				return fmt.Errorf("vm: pc %d: drop with an empty stack", pc)
			}
			depth--
		case OpDup:
			if depth < 1 {
				return fmt.Errorf("vm: pc %d: dup with an empty stack", pc)
			}
			depth++
		case OpJump:
			if in.A < 0 || int(in.A) >= len(p.Code) {
				return fmt.Errorf("vm: pc %d: jump to %d", pc, in.A)
			}
		case OpJumpFalse, OpJumpTrue:
			if in.A < 0 || int(in.A) >= len(p.Code) {
				return fmt.Errorf("vm: pc %d: jump to %d", pc, in.A)
			}
			if depth < 1 {
				return fmt.Errorf("vm: pc %d: branch with an empty stack", pc)
			}
			depth--
		}
		if depth > maxDepth {
			maxDepth = depth
		}
	}
	if maxDepth > MaxStack {
		return fmt.Errorf("vm: program needs %d stack slots, limit is %d", maxDepth, MaxStack)
	}
	return nil
}

// Disasm renders the program one instruction per line, with its source line.
func (p *Prog) Disasm() string {
	var b strings.Builder
	for pc, in := range p.Code {
		fmt.Fprintf(&b, "%4d", pc)
		if in.Line > 0 {
			fmt.Fprintf(&b, " L%-3d", in.Line)
		} else {
			b.WriteString("     ")
		}
		fmt.Fprintf(&b, " %-10s", in.Op)
		switch in.Op {
		case OpConst:
			fmt.Fprintf(&b, " %d ; %s", in.A, p.Consts[in.A].String())
		case OpGlobal, OpStore, OpDeclare:
			fmt.Fprintf(&b, " %d ; %s", in.A, p.Globals[in.A])
		case OpCall:
			fmt.Fprintf(&b, " %d ; %s(%d)", in.A, p.Hosts[in.A], in.B)
		case OpJump, OpJumpFalse, OpJumpTrue:
			fmt.Fprintf(&b, " %d", in.A)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
