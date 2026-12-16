package engine

import "fmt"

// PanicError is a panic caught inside a frame, turned into an error the host can
// report instead of a dead process.
//
// It carries the stack because the error text alone ("index out of range") does
// not say where, and by the time a host prints it the goroutine is gone. Phase
// and Frame say which half of the frame was running and on which tick.
type PanicError struct {
	Phase string // "step" or "draw"
	Frame int    // total fixed steps when it happened
	Value any    // what panic() was given
	Stack []byte
}

func (p *PanicError) Error() string {
	return fmt.Sprintf("engine: panic during %s (frame %d): %v", p.Phase, p.Frame, p.Value)
}

// CrashStack and CrashPhase let a reporter read the details without importing
// this package: pkg/crash asserts a two-method interface, so the dependency
// stays one-way and engine stays a leaf.
func (p *PanicError) CrashStack() []byte { return p.Stack }
func (p *PanicError) CrashPhase() string { return p.Phase }
