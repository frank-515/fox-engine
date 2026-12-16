package headless

// Unwrapper is a world that hands the protocol to another world underneath.
//
// A host adapter is exactly that: it owns the frame loop and the pointer, but
// the demo underneath is the thing that has widgets, a text field or a draw
// order to describe. Without this seam every optional capability (Interactive,
// Dragger, Scroller, Typer, Hierarchical) would have to be re-declared by the
// adapter — statically, whether or not the demo has it — and a sprite-only demo
// behind an adapter would claim to have a UI layer with zero widgets.
//
// With it, a capability is a property of the chain, not of the outermost type:
// the answer stays "no UI layer" for a demo that has no widgets, and a new
// optional interface needs no change in any adapter.
type Unwrapper interface {
	Unwrap() any
}

// As returns the first world in the unwrap chain that has capability T.
//
// The chain is walked a bounded number of links: a host nesting itself is a bug,
// and a loop must not hang a session.
func As[T any](w any) (T, bool) {
	var zero T
	for i := 0; w != nil && i < 8; i++ {
		if v, ok := w.(T); ok {
			return v, true
		}
		u, ok := w.(Unwrapper)
		if !ok {
			break
		}
		w = u.Unwrap()
	}
	return zero, false
}
