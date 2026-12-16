package lockstep

import (
	"bufio"
	"encoding/binary"
	"errors"
	"net"
	"time"
)

// ErrClosed is what a transport says after Close, so a session can stop instead
// of retrying forever.
var ErrClosed = errors.New("lockstep: transport closed")

// TCP is a Transport over a stream socket.
//
// It is deliberately dumb: one length-prefixed frame each way, no retransmit
// logic of its own (TCP has that), no reconnection. Reconnecting means starting a
// new session, because a peer that missed ticks cannot be patched up — the state
// it needs is the state it already diverged from.
//
// Reads and writes are each owned by their own goroutine. The obvious
// single-threaded version — "set a zero read deadline and try" — does not work:
// Go fails a read whose deadline is already in the past even when bytes are
// waiting in the buffer, so the socket is never drained and both peers end up
// blocked writing to each other. One blocking reader plus a queue, one writer
// plus a queue, is the version that runs.
type TCP struct {
	conn   net.Conn
	r      *bufio.Reader
	in     chan Frame
	out    chan Frame
	done   chan struct{}
	readEr chan error
	closed bool
}

// Backlog is how many frames may wait in either direction. At 60 ticks a second
// with small input frames this is several seconds of slack, far more than a
// healthy link ever needs.
const Backlog = 256

// ErrBacklog means the peer is not draining and the queue is full.
var ErrBacklog = errors.New("lockstep: send queue full, peer is not reading")

// NewTCP wraps an accepted or dialled connection. The caller owns the listener
// and any TLS; this only speaks frames.
func NewTCP(conn net.Conn) *TCP {
	t := &TCP{
		conn:   conn,
		r:      bufio.NewReaderSize(conn, 64*1024),
		in:     make(chan Frame, Backlog),
		out:    make(chan Frame, Backlog),
		done:   make(chan struct{}),
		readEr: make(chan error, 1),
	}
	go t.writeLoop()
	go t.readLoop()
	return t
}

// writeLoop is the only writer on the socket, which is also what keeps frames
// from interleaving. Send never blocks on a socket write: a lockstep session
// writes and reads from one goroutine, so a blocking send deadlocks the pair the
// first time both sides have something to say.
func (t *TCP) writeLoop() {
	for {
		select {
		case f := <-t.out:
			if err := WriteFrame(t.conn, f); err != nil {
				return
			}
		case <-t.done:
			return
		}
	}
}

// readLoop is the only reader. Peek does not consume, so a body that has not
// fully arrived costs another blocking read instead of half a frame eaten off
// the stream.
func (t *TCP) readLoop() {
	for {
		head, err := t.r.Peek(4)
		if err != nil {
			t.readEr <- err
			return
		}
		n := binary.BigEndian.Uint32(head)
		if n == 0 || n > MaxFrame {
			t.readEr <- ErrFrameTooLarge
			return
		}
		buf, err := t.r.Peek(4 + int(n))
		if err != nil {
			t.readEr <- err
			return
		}
		var f Frame
		if err := unmarshalFrame(buf[4:], &f); err != nil {
			t.readEr <- err
			return
		}
		if _, err := t.r.Discard(4 + int(n)); err != nil {
			t.readEr <- err
			return
		}
		select {
		case t.in <- f:
		case <-t.done:
			return
		}
	}
}

// Listen accepts one peer on addr and returns the wrapped connection. It is the
// one-liner a host needs; a game that wants several peers calls net.Listen
// itself and wraps each connection.
func Listen(addr string) (*TCP, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	conn, err := ln.Accept()
	if err != nil {
		return nil, err
	}
	return NewTCP(conn), nil
}

// Dial connects to a listening peer.
func Dial(addr string, timeout time.Duration) (*TCP, error) {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	return NewTCP(conn), nil
}

// Addr is the local address, for a log line that says which port the host got.
func (t *TCP) Addr() string { return t.conn.LocalAddr().String() }

// Send queues a frame; a full queue is an error the caller can see, not a hang.
func (t *TCP) Send(f Frame) error {
	if t.closed {
		return ErrClosed
	}
	select {
	case t.out <- f:
		return nil
	default:
		return ErrBacklog
	}
}

// TryRecv returns a frame if one has arrived, and nothing otherwise.
func (t *TCP) TryRecv() (Frame, bool, error) {
	select {
	case f := <-t.in:
		return f, true, nil
	default:
	}
	select {
	case err := <-t.readEr:
		return Frame{}, false, err
	default:
	}
	if t.closed {
		return Frame{}, false, ErrClosed
	}
	return Frame{}, false, nil
}

// Close shuts the socket down. Frames still queued are dropped: a session that
// closed has nothing left to say.
func (t *TCP) Close() error {
	if t.closed {
		return nil
	}
	t.closed = true
	close(t.done)
	return t.conn.Close()
}
