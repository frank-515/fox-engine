package netgame

import (
	"errors"

	"github.com/frank-515/fox-engine/pkg/lockstep"
)

// relay is the host's star hub: it carries the host's own session on one side and
// every guest connection on the other.
//
// lockstep.Transport is point to point by design — a session knows about players,
// not about sockets. An N-player match therefore needs exactly one piece of extra
// machinery: whoever holds all the connections (the host) copies each incoming
// frame to the other connections. That is this type, and it is deliberately dumb:
// no buffering, no reordering, no filtering. The session above it already decides
// what a frame means.
type relay struct {
	peers []*lockstep.TCP
}

// Send delivers a frame to every guest.
//
// A guest whose backlog is full is skipped rather than blocking the tick: the
// session's protocol tolerates loss because each frame repeats the last few
// commands, so a dropped copy costs a rollback and not a desync. ErrBacklog is
// therefore not an error here — returning it would turn "one guest is briefly
// slower than the wire" into "the match dies", which is the opposite of what the
// redundancy is for. Every other error is returned so a dead connection surfaces.
func (r *relay) Send(f lockstep.Frame) error {
	var first error
	for _, p := range r.peers {
		err := p.Send(f)
		if err == nil || errors.Is(err, lockstep.ErrBacklog) {
			continue
		}
		if first == nil {
			first = err
		}
	}
	return first
}

// TryRecv polls the guests in order and returns the first frame it finds. A frame
// that came from one guest is forwarded to the others before it is returned, so
// guests hear each other through the host.
func (r *relay) TryRecv() (lockstep.Frame, bool, error) {
	for i, p := range r.peers {
		f, ok, err := p.TryRecv()
		if err != nil {
			return f, false, err
		}
		if !ok {
			continue
		}
		for j, q := range r.peers {
			if j == i {
				continue
			}
			// Best effort: a full backlog drops this copy, and the redundancy in
			// the session's frames repairs it a tick later.
			if err := q.Send(f); err != nil && !errors.Is(err, lockstep.ErrBacklog) {
				return f, false, err
			}
		}
		return f, true, nil
	}
	return lockstep.Frame{}, false, nil
}

// Close closes every guest connection.
func (r *relay) Close() error {
	var first error
	for _, p := range r.peers {
		if err := p.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}
