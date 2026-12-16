package vm

import (
	"fmt"
	"math"
	"strconv"
)

// Kind is what a Value holds. Three kinds is the whole type system: a script
// that needs a struct wants a host function, not a language feature.
type Kind uint8

const (
	// Num is the only number: float64, so arithmetic matches the rest of the
	// engine and never surprises an author with integer division.
	Num Kind = iota
	// Bool is a condition, and a condition only.
	Bool
	// Str is text for the log and for host calls, not a container.
	Str
)

// Value is a script value. A tagged struct rather than an interface: it costs
// 32 bytes, never allocates for numbers, and the zero value is the number 0,
// which is what an unset global reads as.
type Value struct {
	Kind Kind
	N    float64
	B    bool
	S    string
}

// Number returns a numeric value.
func Number(f float64) Value { return Value{Kind: Num, N: f} }

// Boolean returns a boolean value.
func Boolean(b bool) Value { return Value{Kind: Bool, B: b} }

// Text returns a text value.
func Text(s string) Value { return Value{Kind: Str, S: s} }

// String renders a value the way the disassembler and error messages want it.
func (v Value) String() string {
	switch v.Kind {
	case Bool:
		if v.B {
			return "true"
		}
		return "false"
	case Str:
		return strconv.Quote(v.S)
	default:
		if v.N == math.Trunc(v.N) && math.Abs(v.N) < 1e15 {
			return strconv.FormatInt(int64(v.N), 10)
		}
		return strconv.FormatFloat(v.N, 'g', -1, 64)
	}
}

// truthy is what a condition asks of a value. Only a boolean is a condition:
// letting 0 be false and 1 be true is how "if (count)" starts meaning two
// different things in two files.
func (v Value) truthy() (bool, error) {
	if v.Kind != Bool {
		return false, fmt.Errorf("condition must be a boolean, got %s", v.typeName())
	}
	return v.B, nil
}

// typeName is what an error message should call this value.
func (v Value) typeName() string {
	switch v.Kind {
	case Bool:
		return "bool"
	case Str:
		return "string"
	default:
		return "number"
	}
}

// num returns the value as a number or an error naming what it is.
func (v Value) num() (float64, error) {
	if v.Kind != Num {
		return 0, fmt.Errorf("number expected, got %s", v.typeName())
	}
	return v.N, nil
}

// equal compares two values for ==. A number never equals a string: comparing
// across kinds is false rather than an error, because `x == ""` is a question a
// script is allowed to ask.
func equal(a, b Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case Bool:
		return a.B == b.B
	case Str:
		return a.S == b.S
	default:
		return a.N == b.N
	}
}

// order compares two numbers or two strings for <, <=, > and >=. Numbers and
// text have an order; booleans do not, and saying so beats false < true.
func order(a, b Value) (int, error) {
	if a.Kind != b.Kind {
		return 0, fmt.Errorf("cannot order %s against %s", a.typeName(), b.typeName())
	}
	switch a.Kind {
	case Num:
		switch {
		case a.N < b.N:
			return -1, nil
		case a.N > b.N:
			return 1, nil
		}
		return 0, nil
	case Str:
		switch {
		case a.S < b.S:
			return -1, nil
		case a.S > b.S:
			return 1, nil
		}
		return 0, nil
	default:
		return 0, fmt.Errorf("bool has no order")
	}
}
