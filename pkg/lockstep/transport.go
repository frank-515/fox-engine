package lockstep

// Transport is the seam between the session and whatever carries the bytes.
//
// Two methods, both non-blocking-ish: Send, and TryRecv which reports "nothing
// right now" as (zero, false, nil) instead of blocking. A session that owns the
// tick loop must never block on a socket — blocking there is how one slow peer
// turns into a frozen game for everyone, and it is also what makes the whole
// thing untestable without a clock.
type Transport interface {
	Send(f Frame) error
	TryRecv() (Frame, bool, error)
	Close() error
}

// InProc is a Transport that talks to another InProc through a queue, with
// optional delay and loss. It is the test rig: latency, jitter and dropped
// packets without a network, and without sleeping, so a 600-tick two-player run
// finishes in milliseconds.
type InProc struct {
	peer   *InProc
	delay  int
	drop   func(sent int) bool
	sent   int
	got    int
	queue  []queued
	closed bool
}

type queued struct {
	due int
	f   Frame
}

// InProcOption configures one end of a pair.
type InProcOption func(*InProc)

// WithDelay delivers every frame after n TryRecv calls, which is n ticks when a
// session polls once per tick. Zero is a perfect link.
func WithDelay(n int) InProcOption { return func(p *InProc) { p.delay = n } }

// WithDrop drops the frames for which drop returns true, given the send index.
// A dropped frame is gone forever: that is what a dropped datagram is, and a
// session that hides it behind a retransmit would be testing a different link.
func WithDrop(drop func(sent int) bool) InProcOption {
	return func(p *InProc) { p.drop = drop }
}

// NewPair returns both ends of a link. Options apply to each end separately, so
// an asymmetric link (one peer on hotel wifi) is one option each.
func NewPair(a, b []InProcOption) (*InProc, *InProc) {
	x, y := &InProc{}, &InProc{}
	x.peer, y.peer = y, x
	for _, o := range a {
		o(x)
	}
	for _, o := range b {
		o(y)
	}
	return x, y
}

func (p *InProc) Send(f Frame) error {
	if p.closed {
		return ErrClosed
	}
	p.sent++
	if p.drop != nil && p.drop(p.sent) {
		return nil
	}
	// The frame lands in the peer's queue, due after the peer has polled delay
	// times. Delay counts on the receiver's clock because that is the clock that
	// decides when the frame can be used.
	p.peer.queue = append(p.peer.queue, queued{due: p.peer.got + p.delay, f: f})
	return nil
}

func (p *InProc) TryRecv() (Frame, bool, error) {
	if p.closed {
		return Frame{}, false, ErrClosed
	}
	p.got++
	if len(p.queue) == 0 || p.queue[0].due > p.got {
		return Frame{}, false, nil
	}
	f := p.queue[0].f
	p.queue = p.queue[1:]
	return f, true, nil
}

func (p *InProc) Close() error {
	p.closed = true
	return nil
}

// Pending is how many frames are still in flight towards this end. Tests use it
// to prove a quiet link really is quiet.
func (p *InProc) Pending() int { return len(p.queue) }
