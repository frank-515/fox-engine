package vm

import (
	"fmt"
	"strconv"
	"strings"
)

// SyntaxError is a compile-time error with the source line that caused it.
//
// A line number is not a nicety in a level script: the author is a designer
// editing 200 lines of triggers, and "unexpected }" without a line is a search
// problem, not a message.
type SyntaxError struct {
	Line int
	Msg  string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
}

// tokenKind is what the lexer produces.
type tokenKind uint8

const (
	tEOF tokenKind = iota
	tIdent
	tNumber
	tString
	tPunct
)

type token struct {
	kind tokenKind
	text string
	num  float64
	line int
}

// lex turns source into tokens: numbers, identifiers, double-quoted strings and
// one- or two-character punctuation. Comments run to the end of the line.
func lex(src string) ([]token, error) {
	var out []token
	line := 1
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c >= '0' && c <= '9' || (c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9'):
			start := i
			for i < len(src) && (src[i] >= '0' && src[i] <= '9' || src[i] == '.') {
				i++
			}
			f, err := strconv.ParseFloat(src[start:i], 64)
			if err != nil {
				return nil, &SyntaxError{Line: line, Msg: fmt.Sprintf("bad number %q", src[start:i])}
			}
			out = append(out, token{kind: tNumber, num: f, text: src[start:i], line: line})
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_':
			start := i
			for i < len(src) && (src[i] >= 'a' && src[i] <= 'z' || src[i] >= 'A' && src[i] <= 'Z' || src[i] >= '0' && src[i] <= '9' || src[i] == '_') {
				i++
			}
			out = append(out, token{kind: tIdent, text: src[start:i], line: line})
		case c == '"':
			startLine := line
			i++
			var b strings.Builder
			for i < len(src) && src[i] != '"' {
				if src[i] == '\\' && i+1 < len(src) {
					i++
					switch src[i] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					case '\\', '"':
						b.WriteByte(src[i])
					default:
						return nil, &SyntaxError{Line: line, Msg: fmt.Sprintf("unknown escape \\%c", src[i])}
					}
					i++
					continue
				}
				if src[i] == '\n' {
					line++
				}
				b.WriteByte(src[i])
				i++
			}
			if i >= len(src) {
				return nil, &SyntaxError{Line: startLine, Msg: "unterminated string"}
			}
			i++
			out = append(out, token{kind: tString, text: b.String(), line: startLine})
		default:
			// Two-character operators first, so <= is never read as < then =.
			two := ""
			if i+1 < len(src) {
				two = src[i : i+2]
			}
			switch two {
			case "==", "!=", "<=", ">=", "&&", "||":
				out = append(out, token{kind: tPunct, text: two, line: line})
				i += 2
				continue
			}
			switch c {
			case '(', ')', '{', '}', ',', ';', '+', '-', '*', '/', '%', '<', '>', '=', '!':
				out = append(out, token{kind: tPunct, text: string(c), line: line})
				i++
			default:
				return nil, &SyntaxError{Line: line, Msg: fmt.Sprintf("unexpected character %q", string(c))}
			}
		}
	}
	out = append(out, token{kind: tEOF, line: line})
	return out, nil
}

// parser is a recursive-descent parser that emits code as it goes: there is no
// tree, because a level script is small enough that the bytecode is the truth.
type parser struct {
	toks    []token
	pos     int
	prog    *Prog
	globals map[string]int32
	hosts   map[string]int32
}

// Compile turns source text into a program, or returns a *SyntaxError.
//
// The host table is passed in, not discovered: the compiler has to know how many
// arguments each host takes to emit a correct call, and a script calling a
// function nobody provides should fail at build time, not at frame 3000.
func Compile(src string, hosts map[string]int) (*Prog, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{
		toks:    toks,
		prog:    &Prog{},
		globals: map[string]int32{},
		hosts:   map[string]int32{},
	}
	// Hosts are interned in a fixed order (the order of the map's keys) so two
	// compiles of the same source with the same hosts give identical programs.
	for _, name := range sortedKeys(hosts) {
		p.hosts[name] = int32(len(p.prog.Hosts))
		p.prog.Hosts = append(p.prog.Hosts, name)
		p.prog.Args = append(p.prog.Args, hosts[name])
	}
	for p.cur().kind != tEOF {
		if err := p.stmt(); err != nil {
			return nil, err
		}
	}
	p.emit(Instr{Op: OpHalt, Line: p.cur().line})
	return p.prog, nil
}

// sortedKeys is the one place map order is allowed to matter, and it is
// removed here: the program's table order must be a function of its inputs.
func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func (p *parser) cur() token  { return p.toks[p.pos] }
func (p *parser) next() token { t := p.toks[p.pos]; p.pos++; return t }

func (p *parser) at(text string) bool {
	t := p.cur()
	return t.kind == tPunct && t.text == text
}

func (p *parser) atIdent(text string) bool {
	t := p.cur()
	return t.kind == tIdent && t.text == text
}

func (p *parser) want(text string) error {
	if !p.at(text) {
		return &SyntaxError{Line: p.cur().line, Msg: fmt.Sprintf("expected %q, got %q", text, p.cur().text)}
	}
	p.pos++
	return nil
}

func (p *parser) emit(in Instr) int32 {
	p.prog.Code = append(p.prog.Code, in)
	return int32(len(p.prog.Code) - 1)
}

func (p *parser) global(name string) int32 {
	if idx, ok := p.globals[name]; ok {
		return idx
	}
	idx := int32(len(p.prog.Globals))
	p.prog.Globals = append(p.prog.Globals, name)
	p.globals[name] = idx
	return idx
}

// stmt parses one statement.
func (p *parser) stmt() error {
	t := p.cur()
	switch {
	case t.kind == tIdent && t.text == "let":
		return p.letStmt()
	case t.kind == tIdent && t.text == "if":
		return p.ifStmt()
	case t.kind == tIdent && t.text == "while":
		return p.whileStmt()
	case t.kind == tIdent && t.text == "yield":
		p.pos++
		p.emit(Instr{Op: OpYield, Line: t.line})
		return p.want(";")
	case t.kind == tIdent && t.text == "return":
		p.pos++
		p.emit(Instr{Op: OpReturn, Line: t.line})
		return p.want(";")
	case t.kind == tIdent:
		return p.identStmt()
	}
	return &SyntaxError{Line: t.line, Msg: fmt.Sprintf("unexpected %q", t.text)}
}

// letStmt is `let x = expr;`.
func (p *parser) letStmt() error {
	line := p.next().line
	name := p.cur()
	if name.kind != tIdent {
		return &SyntaxError{Line: name.line, Msg: "expected a name after `let`"}
	}
	p.pos++
	if err := p.want("="); err != nil {
		return err
	}
	p.emit(Instr{Op: OpDeclare, A: p.global(name.text), Line: line})
	if err := p.expr(); err != nil {
		return err
	}
	p.emit(Instr{Op: OpStore, A: p.global(name.text), Line: line})
	p.emit(Instr{Op: OpDrop, Line: line})
	return p.want(";")
}

// identStmt is either `x = expr;` or a bare host call `name(args);`.
func (p *parser) identStmt() error {
	line := p.cur().line
	name := p.next().text
	if p.at("(") {
		if err := p.call(name, line); err != nil {
			return err
		}
		p.emit(Instr{Op: OpDrop, Line: line})
		return p.want(";")
	}
	if err := p.want("="); err != nil {
		return err
	}
	if err := p.expr(); err != nil {
		return err
	}
	p.emit(Instr{Op: OpStore, A: p.global(name), Line: line})
	p.emit(Instr{Op: OpDrop, Line: line})
	return p.want(";")
}

// ifStmt is `if (cond) {..} else {..}`, and `else if` is allowed by recursion.
func (p *parser) ifStmt() error {
	line := p.next().line
	if err := p.want("("); err != nil {
		return err
	}
	if err := p.expr(); err != nil {
		return err
	}
	if err := p.want(")"); err != nil {
		return err
	}
	jumpElse := p.emit(Instr{Op: OpJumpFalse, Line: line})
	if err := p.block(); err != nil {
		return err
	}
	if p.atIdent("else") {
		p.pos++
		jumpEnd := p.emit(Instr{Op: OpJump, Line: line})
		p.patch(jumpElse, int32(len(p.prog.Code)))
		if p.atIdent("if") {
			if err := p.ifStmt(); err != nil {
				return err
			}
		} else if err := p.block(); err != nil {
			return err
		}
		p.patch(jumpEnd, int32(len(p.prog.Code)))
		return nil
	}
	p.patch(jumpElse, int32(len(p.prog.Code)))
	return nil
}

// whileStmt is `while (cond) {..}`. Condition first, so a loop that is false at
// the top never runs — the boring semantics are the right ones.
func (p *parser) whileStmt() error {
	line := p.next().line
	start := int32(len(p.prog.Code))
	if err := p.want("("); err != nil {
		return err
	}
	if err := p.expr(); err != nil {
		return err
	}
	if err := p.want(")"); err != nil {
		return err
	}
	jumpEnd := p.emit(Instr{Op: OpJumpFalse, Line: line})
	if err := p.block(); err != nil {
		return err
	}
	p.emit(Instr{Op: OpJump, A: start, Line: line})
	p.patch(jumpEnd, int32(len(p.prog.Code)))
	return nil
}

func (p *parser) block() error {
	if err := p.want("{"); err != nil {
		return err
	}
	for !p.at("}") {
		if p.cur().kind == tEOF {
			return &SyntaxError{Line: p.cur().line, Msg: "unclosed block"}
		}
		if err := p.stmt(); err != nil {
			return err
		}
	}
	p.pos++
	return nil
}

// patch fills in a jump target once the destination is known.
func (p *parser) patch(at, target int32) {
	p.prog.Code[at].A = target
}

// expr parses the whole precedence ladder from the loosest binding down.
func (p *parser) expr() error { return p.orExpr() }

func (p *parser) orExpr() error {
	if err := p.andExpr(); err != nil {
		return err
	}
	var toTrue []int32
	for p.at("||") {
		line := p.next().line
		// Short circuit: the left value is on the stack, and a true one ends the
		// expression. Every such jump is patched to the single `true` at the end.
		toTrue = append(toTrue, p.emit(Instr{Op: OpJumpTrue, Line: line}))
		if err := p.andExpr(); err != nil {
			return err
		}
	}
	if len(toTrue) == 0 {
		return nil
	}
	line := p.cur().line
	p.emit(Instr{Op: OpConst, A: p.constIndex(Boolean(false)), Line: line})
	end := p.emit(Instr{Op: OpJump, Line: line})
	trueAt := int32(len(p.prog.Code))
	p.emit(Instr{Op: OpConst, A: p.constIndex(Boolean(true)), Line: line})
	for _, at := range toTrue {
		p.patch(at, trueAt)
	}
	p.patch(end, int32(len(p.prog.Code)))
	return nil
}

func (p *parser) andExpr() error {
	if err := p.eqExpr(); err != nil {
		return err
	}
	var toFalse []int32
	for p.at("&&") {
		line := p.next().line
		toFalse = append(toFalse, p.emit(Instr{Op: OpJumpFalse, Line: line}))
		if err := p.eqExpr(); err != nil {
			return err
		}
	}
	if len(toFalse) == 0 {
		return nil
	}
	line := p.cur().line
	p.emit(Instr{Op: OpConst, A: p.constIndex(Boolean(true)), Line: line})
	end := p.emit(Instr{Op: OpJump, Line: line})
	falseAt := int32(len(p.prog.Code))
	p.emit(Instr{Op: OpConst, A: p.constIndex(Boolean(false)), Line: line})
	for _, at := range toFalse {
		p.patch(at, falseAt)
	}
	p.patch(end, int32(len(p.prog.Code)))
	return nil
}

func (p *parser) eqExpr() error {
	if err := p.relExpr(); err != nil {
		return err
	}
	for p.at("==") || p.at("!=") {
		t := p.next()
		if err := p.relExpr(); err != nil {
			return err
		}
		op := OpEq
		if t.text == "!=" {
			op = OpNe
		}
		p.emit(Instr{Op: op, Line: t.line})
	}
	return nil
}

func (p *parser) relExpr() error {
	if err := p.addExpr(); err != nil {
		return err
	}
	for p.at("<") || p.at("<=") || p.at(">") || p.at(">=") {
		t := p.next()
		if err := p.addExpr(); err != nil {
			return err
		}
		op := OpLt
		switch t.text {
		case "<=":
			op = OpLe
		case ">":
			op = OpGt
		case ">=":
			op = OpGe
		}
		p.emit(Instr{Op: op, Line: t.line})
	}
	return nil
}

func (p *parser) addExpr() error {
	if err := p.mulExpr(); err != nil {
		return err
	}
	for p.at("+") || p.at("-") {
		t := p.next()
		if err := p.mulExpr(); err != nil {
			return err
		}
		op := OpAdd
		if t.text == "-" {
			op = OpSub
		}
		p.emit(Instr{Op: op, Line: t.line})
	}
	return nil
}

func (p *parser) mulExpr() error {
	if err := p.unary(); err != nil {
		return err
	}
	for p.at("*") || p.at("/") || p.at("%") {
		t := p.next()
		if err := p.unary(); err != nil {
			return err
		}
		op := OpMul
		switch t.text {
		case "/":
			op = OpDiv
		case "%":
			op = OpMod
		}
		p.emit(Instr{Op: op, Line: t.line})
	}
	return nil
}

func (p *parser) unary() error {
	if p.at("-") || p.at("!") {
		t := p.next()
		if err := p.unary(); err != nil {
			return err
		}
		op := OpNeg
		if t.text == "!" {
			op = OpNot
		}
		p.emit(Instr{Op: op, Line: t.line})
		return nil
	}
	return p.primary()
}

func (p *parser) primary() error {
	t := p.cur()
	switch t.kind {
	case tNumber:
		p.pos++
		p.emit(Instr{Op: OpConst, A: p.constIndex(Number(t.num)), Line: t.line})
		return nil
	case tString:
		p.pos++
		p.emit(Instr{Op: OpConst, A: p.constIndex(Text(t.text)), Line: t.line})
		return nil
	case tIdent:
		p.pos++
		switch t.text {
		case "true":
			p.emit(Instr{Op: OpConst, A: p.constIndex(Boolean(true)), Line: t.line})
			return nil
		case "false":
			p.emit(Instr{Op: OpConst, A: p.constIndex(Boolean(false)), Line: t.line})
			return nil
		}
		if p.at("(") {
			return p.call(t.text, t.line)
		}
		p.emit(Instr{Op: OpGlobal, A: p.global(t.text), Line: t.line})
		return nil
	case tPunct:
		if t.text == "(" {
			p.pos++
			if err := p.expr(); err != nil {
				return err
			}
			return p.want(")")
		}
	}
	return &SyntaxError{Line: t.line, Msg: fmt.Sprintf("unexpected %q in an expression", t.text)}
}

// call emits a host call and checks the arity against the host table.
func (p *parser) call(name string, line int) error {
	idx, ok := p.hosts[name]
	if !ok {
		return &SyntaxError{Line: line, Msg: fmt.Sprintf("no host function named %q", name)}
	}
	if err := p.want("("); err != nil {
		return err
	}
	n := 0
	for !p.at(")") {
		if n > 0 {
			if err := p.want(","); err != nil {
				return err
			}
		}
		if err := p.expr(); err != nil {
			return err
		}
		n++
	}
	p.pos++
	if want := int(p.prog.Args[idx]); n != want {
		return &SyntaxError{Line: line, Msg: fmt.Sprintf("%s takes %d arguments, %d given", name, want, n)}
	}
	p.emit(Instr{Op: OpCall, A: idx, B: int32(n), Line: line})
	return nil
}

// constIndex interns a constant so the same literal is stored once. It compares
// by value, so two `1`s are one entry.
func (p *parser) constIndex(v Value) int32 {
	for i, c := range p.prog.Consts {
		if c.Kind == v.Kind {
			switch v.Kind {
			case Num:
				if c.N == v.N {
					return int32(i)
				}
			case Bool:
				if c.B == v.B {
					return int32(i)
				}
			default:
				if c.S == v.S {
					return int32(i)
				}
			}
		}
	}
	p.prog.Consts = append(p.prog.Consts, v)
	return int32(len(p.prog.Consts) - 1)
}
