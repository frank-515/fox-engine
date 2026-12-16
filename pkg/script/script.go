// Package script is the vocabulary a level's data speaks: flags, variables,
// conditions and actions — and nothing that executes them.
//
// The alternative is a small interpreter ("if hp < 3 then spawn"), and that road
// ends with a language nobody has a debugger for. What 2D levels actually ask
// for is four things: "is this flag set", "is this counter above N", "set it",
// "do this game thing". Those fit in a struct, survive JSON, and can be tested
// without a window, so that is the whole package.
//
// Layering: this package imports pkg/core and nothing else. trigger and dialogue
// both depend on it, and on nothing of each other.
package script

import (
	"fmt"
	"sort"
	"strings"
)

// Env is the state conditions read and the engine-owned actions write: named
// booleans (flags) and named numbers (vars).
//
// Both are maps on purpose — a level author names things at authoring time, not
// at compile time — but every read goes through a method so the zero value stays
// usable and a nil map cannot panic on write.
type Env struct {
	flags map[string]bool
	vars  map[string]float64
	texts map[string]string
}

// NewEnv returns an empty environment.
func NewEnv() *Env {
	return &Env{flags: map[string]bool{}, vars: map[string]float64{}, texts: map[string]string{}}
}

// Flag reads a flag; an unset flag is false.
func (e *Env) Flag(name string) bool {
	if e == nil || e.flags == nil {
		return false
	}
	return e.flags[name]
}

// SetFlag writes a flag.
func (e *Env) SetFlag(name string, v bool) {
	if e == nil || name == "" {
		return
	}
	if e.flags == nil {
		e.flags = map[string]bool{}
	}
	e.flags[name] = v
}

// Var reads a variable; an unset variable is 0.
func (e *Env) Var(name string) float64 {
	if e == nil || e.vars == nil {
		return 0
	}
	return e.vars[name]
}

// SetVar writes a variable.
func (e *Env) SetVar(name string, v float64) {
	if e == nil || name == "" {
		return
	}
	if e.vars == nil {
		e.vars = map[string]float64{}
	}
	e.vars[name] = v
}

// Text reads a string variable, used by dialogue for names ("the fox", "you").
func (e *Env) Text(name string) string {
	if e == nil || e.texts == nil {
		return ""
	}
	return e.texts[name]
}

// SetText writes a string variable.
func (e *Env) SetText(name, v string) {
	if e == nil || name == "" {
		return
	}
	if e.texts == nil {
		e.texts = map[string]string{}
	}
	e.texts[name] = v
}

// Texts returns a copy, for a save file or a dump.
func (e *Env) Texts() map[string]string {
	out := map[string]string{}
	if e == nil {
		return out
	}
	for k, v := range e.texts {
		out[k] = v
	}
	return out
}

// AddVar adds to a variable, which is the "counter++" case.
func (e *Env) AddVar(name string, d float64) { e.SetVar(name, e.Var(name)+d) }

// Flags returns a copy, sorted by name: a scene dump must not depend on map
// iteration order.
func (e *Env) Flags() []string {
	if e == nil {
		return nil
	}
	out := make([]string, 0, len(e.flags))
	for k, v := range e.flags {
		if v {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// Vars returns a copy of the variables.
func (e *Env) Vars() map[string]float64 {
	out := map[string]float64{}
	if e == nil {
		return out
	}
	for k, v := range e.vars {
		out[k] = v
	}
	return out
}

// Cmp is a numeric comparison: Var op Value.
type Cmp struct {
	Var   string  `json:"var"`
	Op    string  `json:"op"` // "==", "!=", ">", ">=", "<", "<="
	Value float64 `json:"value"`
}

// eval reports the comparison's truth, and an error for an unknown operator,
// which is a typo the author needs told about rather than a silent false.
func (c Cmp) eval(env *Env) (bool, error) {
	v := env.Var(c.Var)
	switch c.Op {
	case "==", "":
		return v == c.Value, nil
	case "!=":
		return v != c.Value, nil
	case ">":
		return v > c.Value, nil
	case ">=":
		return v >= c.Value, nil
	case "<":
		return v < c.Value, nil
	case "<=":
		return v <= c.Value, nil
	default:
		return false, fmt.Errorf("script: unknown comparison %q on %q", c.Op, c.Var)
	}
}

// Cond is one condition. The zero value is true, so "no condition" needs no
// special case at the call site.
//
// The shape is a small tree rather than an expression string: it survives
// encoding/json, it cannot be half-parsed, and its errors can name the field.
type Cond struct {
	Flag string `json:"flag,omitempty"`
	Var  *Cmp   `json:"var,omitempty"`
	Not  *Cond  `json:"not,omitempty"`
	All  []Cond `json:"all,omitempty"`
}

// True evaluates the condition against env.
func (c *Cond) True(env *Env) bool {
	ok, err := c.Eval(env)
	return err == nil && ok
}

// Eval is True with the error kept: an unknown comparator is a data bug, and a
// trigger that silently never fires is the worst kind of bug.
func (c *Cond) Eval(env *Env) (bool, error) {
	if c == nil {
		return true, nil
	}
	if c.Flag != "" && !env.Flag(c.Flag) {
		return false, nil
	}
	if c.Var != nil {
		ok, err := c.Var.eval(env)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	if c.Not != nil {
		ok, err := c.Not.Eval(env)
		if err != nil {
			return false, err
		}
		if ok {
			return false, nil
		}
	}
	for i := range c.All {
		ok, err := c.All[i].Eval(env)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

// Validate checks the parts of a condition that can be wrong without running it.
func (c *Cond) Validate(path string) error {
	if c == nil {
		return nil
	}
	if c.Var != nil {
		if c.Var.Var == "" {
			return fmt.Errorf("script: %s.var has no name", path)
		}
		switch c.Var.Op {
		case "", "==", "!=", ">", ">=", "<", "<=":
		default:
			return fmt.Errorf("script: %s.var has unknown comparison %q", path, c.Var.Op)
		}
	}
	if err := c.Not.Validate(path + ".not"); err != nil {
		return err
	}
	for i := range c.All {
		if err := c.All[i].Validate(fmt.Sprintf("%s.all[%d]", path, i)); err != nil {
			return err
		}
	}
	return nil
}

// The actions the engine itself can perform. Everything else ("say", "spawn",
// "goto", "sfx", "shake") is the game's, and reaches it through a Handler.
const (
	DoSet    = "set" // flag := true
	DoUnset  = "unset"
	DoAdd    = "add"    // var += num
	DoSetVar = "setvar" // var := num
	DoSay    = "say"
	DoSpawn  = "spawn"
	DoGoto   = "goto"
	DoSfx    = "sfx"
	DoShake  = "shake"
)

// Action is one thing to do. Fields are shared across kinds the way JSON needs
// them to be; which ones matter is decided by Do.
type Action struct {
	Do   string    `json:"do"`
	Flag string    `json:"flag,omitempty"`
	Var  string    `json:"var,omitempty"`
	Num  float64   `json:"num,omitempty"`
	Text string    `json:"text,omitempty"`
	At   []float64 `json:"at,omitempty"`
}

// EngineOwned reports whether the engine applies this action itself (no game
// callback needed). It is what keeps a trigger usable without a Handler.
func (a Action) EngineOwned() bool {
	switch a.Do {
	case DoSet, DoUnset, DoAdd, DoSetVar:
		return true
	}
	return false
}

// Apply performs an engine-owned action. A game-owned action returns false and is
// left to the Handler; an unknown Do is an error so a typo cannot pass silently.
func (a Action) Apply(env *Env) (bool, error) {
	switch a.Do {
	case DoSet:
		if a.Flag == "" {
			return true, fmt.Errorf("script: set needs a flag")
		}
		env.SetFlag(a.Flag, true)
	case DoUnset:
		if a.Flag == "" {
			return true, fmt.Errorf("script: unset needs a flag")
		}
		env.SetFlag(a.Flag, false)
	case DoAdd:
		if a.Var == "" {
			return true, fmt.Errorf("script: add needs a var")
		}
		env.AddVar(a.Var, a.Num)
	case DoSetVar:
		if a.Var == "" {
			return true, fmt.Errorf("script: setvar needs a var")
		}
		env.SetVar(a.Var, a.Num)
	case DoSay, DoSpawn, DoGoto, DoSfx, DoShake:
		return false, nil
	default:
		return false, fmt.Errorf("script: unknown action %q", a.Do)
	}
	return true, nil
}

// Validate checks an action's shape.
func (a Action) Validate(path string) error {
	switch a.Do {
	case DoSet, DoUnset:
		if a.Flag == "" {
			return fmt.Errorf("script: %s.%s has no flag", path, a.Do)
		}
	case DoAdd, DoSetVar:
		if a.Var == "" {
			return fmt.Errorf("script: %s.%s has no var", path, a.Do)
		}
	case DoSay, DoGoto:
		if a.Text == "" {
			return fmt.Errorf("script: %s.%s has no text", path, a.Do)
		}
	case DoSpawn:
		if a.Text == "" {
			return fmt.Errorf("script: %s.spawn has no prefab", path)
		}
		if len(a.At) != 2 {
			return fmt.Errorf("script: %s.spawn needs at:[x,y]", path)
		}
	case DoSfx:
		if a.Text == "" {
			return fmt.Errorf("script: %s.sfx has no name", path)
		}
	case DoShake:
	default:
		return fmt.Errorf("script: %s has unknown action %q", path, a.Do)
	}
	return nil
}

// ApplyAll runs the engine-owned actions in order and hands the rest to h. It
// stops at the first error and names the action index.
func ApplyAll(env *Env, actions []Action, h Handler) error {
	for i, a := range actions {
		owned, err := a.Apply(env)
		if err != nil {
			return fmt.Errorf("action %d: %w", i, err)
		}
		if owned {
			continue
		}
		if h == nil {
			return fmt.Errorf("action %d (%s): no handler", i, a.Do)
		}
		if err := h.Do(a); err != nil {
			return fmt.Errorf("action %d (%s): %w", i, a.Do, err)
		}
	}
	return nil
}

// Handler is the game's half of an action. The engine owns flag/var bookkeeping;
// everything that touches the world arrives here, with the action intact, so a
// game can add a new Do without the engine learning about it.
type Handler interface {
	Do(a Action) error
}

// HandlerFunc adapts a function, for tests and for one-off wiring.
type HandlerFunc func(a Action) error

// Do implements Handler.
func (f HandlerFunc) Do(a Action) error { return f(a) }

// SortedIDs is a helper for stable iteration over a name -> thing map: triggers
// and dialogue nodes both need "always the same order".
func SortedIDs[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// JoinErrors renders several validation errors as one, sorted, so the message is
// the same on every run.
func JoinErrors(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	lines := make([]string, len(errs))
	for i, e := range errs {
		lines[i] = e.Error()
	}
	sort.Strings(lines)
	return fmt.Errorf("%s", strings.Join(lines, "\n"))
}
