package netgame

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/frank-515/fox-engine/pkg/lockstep"
)

// Lobby frame kinds. They ride the session's framing (length prefix + JSON) and
// are consumed before a Session exists, so a session never sees one.
const (
	kindJoin    = "join"
	kindWelcome = "welcome"
	kindDeny    = "deny"
	kindReady   = "ready"
	kindStart   = "start"
)

// DefaultTimeout bounds every lobby handshake step. A peer that connects and says
// nothing must not hold a room open, which is the difference between a lobby and
// a hang.
const DefaultTimeout = 10 * time.Second

// ErrRoomFull is returned to a peer that joins when the seats are taken.
var ErrRoomFull = errors.New("netgame: the room is full")

// ErrBadRoom is the answer to a wrong code. The code is six characters, so a
// stranger on a LAN who guesses is not the threat model; a typo is.
var ErrBadRoom = errors.New("netgame: wrong room code")

// newCode is six uppercase hex characters: short enough to read out loud, long
// enough that a typo lands on a closed door rather than on someone else's room.
func newCode() (string, error) {
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return strings.ToUpper(fmt.Sprintf("%02x%02x%02x", b[0], b[1], b[2])), nil
}

// Room is the host's side of a lobby: it listens, seats guests in order, and hands
// out one Match per seat once everybody says ready.
//
// The host is player 0 and always present; guests fill 1..players-1. That order is
// the one thing the code has to get right: every peer must compute the same slot
// for the same person, or commands are attributed to the wrong ship and the match
// desyncs on its first tick. Slots are therefore handed out by the room, under a
// lock, and every peer learns its own from the welcome frame.
//
// The listener runs in its own goroutine for the room's whole life, so a peer that
// arrives after the room is full still gets an answer instead of a timeout.
type Room struct {
	ln      net.Listener
	code    string
	players int

	mu       sync.Mutex
	guests   []*guest
	announce bool
	closed   bool
	started  bool

	full chan struct{} // closed when the last seat is taken
	done chan struct{} // closed by Close
}

type guest struct {
	conn net.Conn
	slot uint8
}

// Host opens a room for players peers (including the host) and starts listening.
//
// addr may be empty, which listens on 127.0.0.1:0: good for a test, and fine for a
// LAN game that shows Addr() and Code() to the person at the keyboard.
func Host(addr string, players int) (*Room, error) {
	if players < 2 || players > MaxPlayers {
		return nil, fmt.Errorf("netgame: a room holds 2..%d players, not %d", MaxPlayers, players)
	}
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	code, err := newCode()
	if err != nil {
		ln.Close()
		return nil, err
	}
	r := &Room{ln: ln, code: code, players: players, full: make(chan struct{}), done: make(chan struct{})}
	go r.serve()
	return r, nil
}

// serve accepts connections until the room closes. Each connection is handled in
// its own goroutine: a peer that connects and then says nothing must not stop the
// next one from joining.
func (r *Room) serve() {
	for {
		conn, err := r.ln.Accept()
		if err != nil {
			return
		}
		go r.seat(conn)
	}
}

// seat runs the join handshake and, if there is room, gives the guest its slot.
//
// The welcome frame is written before the guest is added, and both happen under
// the room lock: otherwise a host that starts the moment the last seat fills could
// wrap the same connection in a session while the welcome is still in flight, and
// the guest would read the session's hello where it expected a slot.
func (r *Room) seat(conn net.Conn) {
	_ = conn.SetReadDeadline(time.Now().Add(DefaultTimeout))
	f, err := lockstep.ReadFrame(conn)
	if err != nil {
		conn.Close()
		return
	}
	// deny answers and hangs up: a refusal is information, a dropped connection is
	// a mystery for whoever is holding the mouse.
	deny := func(why string) {
		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_ = lockstep.WriteFrame(conn, lockstep.Frame{Kind: kindDeny, Why: why, Version: lockstep.ProtocolVersion})
		conn.Close()
	}
	if f.Kind != kindJoin {
		deny("expected join")
		return
	}
	if f.Version != lockstep.ProtocolVersion {
		deny("protocol version")
		return
	}
	if !strings.EqualFold(f.Room, r.code) {
		deny("room code")
		return
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		conn.Close()
		return
	}
	if len(r.guests) >= r.players-1 {
		r.mu.Unlock()
		deny("room full")
		return
	}
	slot := uint8(len(r.guests) + 1)
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if err := lockstep.WriteFrame(conn, lockstep.Frame{
		Kind:    kindWelcome,
		Player:  slot,
		Players: r.players,
		Version: lockstep.ProtocolVersion,
	}); err != nil {
		r.mu.Unlock()
		conn.Close()
		return
	}
	_ = conn.SetDeadline(time.Time{})
	r.guests = append(r.guests, &guest{conn: conn, slot: slot})
	if len(r.guests) == r.players-1 && !r.announce {
		r.announce = true
		close(r.full)
	}
	r.mu.Unlock()
}

// Addr is the address guests dial.
func (r *Room) Addr() string { return r.ln.Addr().String() }

// Code is the room code guests must repeat.
func (r *Room) Code() string { return r.code }

// Players is how many seats there are, host included.
func (r *Room) Players() int { return r.players }

// Seated is how many guests have joined so far, the host not counted.
func (r *Room) Seated() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.guests)
}

// Accept waits until every guest seat is taken. A refusal happens in the listener
// goroutine and does not end the wait: the room keeps its door open for the guest
// that does belong here.
func (r *Room) Accept(timeout time.Duration) error {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-r.full:
		return nil
	case <-r.done:
		return errors.New("netgame: room closed before everyone joined")
	case <-timer.C:
		return fmt.Errorf("netgame: %d of %d guests joined before the deadline", r.Seated(), r.players-1)
	}
}

// WaitReady blocks until every guest says ready, then tells everybody to start.
//
// The host does not send its own ready: it is ready by definition, since it is the
// one waiting. A guest that never answers holds the barrier, which is the correct
// behaviour for a lobby with a start button and no countdown.
func (r *Room) WaitReady(timeout time.Duration) error {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	r.mu.Lock()
	guests := append([]*guest(nil), r.guests...)
	r.mu.Unlock()
	if len(guests) != r.players-1 {
		return fmt.Errorf("netgame: WaitReady with %d of %d guests seated", len(guests), r.players-1)
	}
	deadline := time.Now().Add(timeout)
	for _, g := range guests {
		left := time.Until(deadline)
		if left <= 0 {
			return fmt.Errorf("netgame: ready barrier timed out at slot %d", g.slot)
		}
		_ = g.conn.SetReadDeadline(time.Now().Add(left))
		f, err := lockstep.ReadFrame(g.conn)
		if err != nil {
			return fmt.Errorf("netgame: waiting for slot %d to be ready: %w", g.slot, err)
		}
		if f.Kind != kindReady {
			return fmt.Errorf("netgame: slot %d sent %q, expected ready", g.slot, f.Kind)
		}
		_ = g.conn.SetReadDeadline(time.Time{})
	}
	for _, g := range guests {
		if err := lockstep.WriteFrame(g.conn, lockstep.Frame{Kind: kindStart, Version: lockstep.ProtocolVersion}); err != nil {
			return err
		}
	}
	r.mu.Lock()
	r.started = true
	r.mu.Unlock()
	return nil
}

// Session builds the host's match: slot 0, with a relay that forwards every
// guest's commands to the other guests.
//
// lockstep's transport is point to point, so an N-player match is a star: the host
// reads each guest and re-sends what it read to the others. That doubles
// guest-to-guest latency, which is the price of not needing a second server.
func (r *Room) Session(cfg lockstep.Config) (*Match, error) {
	r.mu.Lock()
	started := r.started
	guests := append([]*guest(nil), r.guests...)
	r.mu.Unlock()
	if !started {
		return nil, errors.New("netgame: Session before WaitReady")
	}
	cfg.Players = r.players
	cfg.Local = 0
	hub := &relay{}
	for _, g := range guests {
		hub.peers = append(hub.peers, lockstep.NewTCP(g.conn))
	}
	return NewMatch(cfg, hub, NewArena(r.players))
}

// Close closes the listener and every guest connection. It is safe to call twice
// and safe to call while peers are still trying to join.
func (r *Room) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	guests := append([]*guest(nil), r.guests...)
	close(r.done)
	r.mu.Unlock()
	for _, g := range guests {
		g.conn.Close()
	}
	return r.ln.Close()
}

// Client is a guest's side of a lobby.
type Client struct {
	conn    net.Conn
	slot    uint8
	players int
	started bool
}

// Join dials a host, presents the code, and returns the seat it was given.
func Join(addr, code string, timeout time.Duration) (*Client, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := lockstep.WriteFrame(conn, lockstep.Frame{
		Kind:    kindJoin,
		Room:    code,
		Version: lockstep.ProtocolVersion,
	}); err != nil {
		conn.Close()
		return nil, err
	}
	f, err := lockstep.ReadFrame(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	switch f.Kind {
	case kindDeny:
		conn.Close()
		return nil, fmt.Errorf("netgame: refused: %s", f.Why)
	case kindWelcome:
	default:
		conn.Close()
		return nil, fmt.Errorf("netgame: host answered %q", f.Kind)
	}
	if f.Player == 0 || f.Player >= uint8(f.Players) {
		conn.Close()
		return nil, fmt.Errorf("netgame: host gave slot %d of %d", f.Player, f.Players)
	}
	_ = conn.SetDeadline(time.Time{})
	return &Client{conn: conn, slot: f.Player, players: f.Players}, nil
}

// Slot is this peer's player index, 1..players-1.
func (c *Client) Slot() uint8 { return c.slot }

// Players is how many peers the match has.
func (c *Client) Players() int { return c.players }

// Ready says "start when everyone is", then waits for the host's start.
func (c *Client) Ready(timeout time.Duration) error {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if err := lockstep.WriteFrame(c.conn, lockstep.Frame{Kind: kindReady}); err != nil {
		return err
	}
	_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
	f, err := lockstep.ReadFrame(c.conn)
	if err != nil {
		return err
	}
	if f.Kind != kindStart {
		return fmt.Errorf("netgame: expected start, got %q", f.Kind)
	}
	_ = c.conn.SetReadDeadline(time.Time{})
	c.started = true
	return nil
}

// Session builds this guest's match: its own slot, one transport (to the host).
func (c *Client) Session(cfg lockstep.Config) (*Match, error) {
	if !c.started {
		return nil, errors.New("netgame: Session before Ready")
	}
	cfg.Players = c.players
	cfg.Local = c.slot
	return NewMatch(cfg, lockstep.NewTCP(c.conn), NewArena(c.players))
}

// Close drops the connection.
func (c *Client) Close() error { return c.conn.Close() }
