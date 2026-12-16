package lockstep

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Frame is one message on the wire. One struct for every kind, because the
// protocol has four messages and a tagged union with four types would cost more
// than it explains.
//
// JSON is the encoding on purpose: a net log you can read with `cat` is worth
// more during development than the bytes it saves, and the payload is four
// numbers per tick. If traffic ever matters, the framing already has a length
// prefix, so swapping the body for binary is one function.
type Frame struct {
	Kind    string `json:"k"`           // "hello", "input", "hash", "bye"
	Player  uint8  `json:"p,omitempty"` // who it is about
	Hash    uint64 `json:"h,omitempty"` // a world checksum, in "hash"
	Tick    uint64 `json:"t,omitempty"` // the tick a hash is about
	Cmds    []Cmd  `json:"c,omitempty"` // commands, in "input"
	Players int    `json:"n,omitempty"` // how many peers, in "hello"
	Version int    `json:"v,omitempty"` // protocol version, in "hello"
	// The lobby borrows this framing rather than inventing a second one: a room
	// code is one more field, and a second length-prefixed JSON codec would be
	// the kind of copy this repository keeps deleting.
	Room string `json:"r,omitempty"` // room code, in "join"
	Why  string `json:"y,omitempty"` // refusal reason, in "deny"
}

// Cmd is one player's input for one tick: the four bytes a lockstep game spends
// per tick per player, plus the tick number that says which tick it is for.
type Cmd struct {
	Tick  uint64 `json:"t"`
	Input uint32 `json:"i"`
}

// ProtocolVersion is bumped when the meaning of a frame changes. A session
// refuses a peer with a different version instead of desyncing five seconds in.
const ProtocolVersion = 1

// Kinds, as constants so a typo is a compile error rather than a frame nobody
// answers.
const (
	KindHello = "hello"
	KindInput = "input"
	KindHash  = "hash"
	KindBye   = "bye"
)

// ErrFrameTooLarge is returned for a length prefix that cannot be a frame. It
// exists so a corrupt stream fails at the boundary it broke, not inside JSON.
var ErrFrameTooLarge = errors.New("lockstep: frame too large")

// MaxFrame is the largest body accepted. A command is ~60 bytes.
const MaxFrame = 1 << 16

// WriteFrame writes a length-prefixed frame.
func WriteFrame(w io.Writer, f Frame) error {
	body, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if len(body) > MaxFrame {
		return fmt.Errorf("%w: %d bytes", ErrFrameTooLarge, len(body))
	}
	var head [4]byte
	binary.BigEndian.PutUint32(head[:], uint32(len(body)))
	if _, err := w.Write(head[:]); err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}

// ReadFrame reads one length-prefixed frame.
func ReadFrame(r io.Reader) (Frame, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return Frame{}, err
	}
	n := binary.BigEndian.Uint32(head[:])
	if n > MaxFrame {
		return Frame{}, fmt.Errorf("%w: %d bytes", ErrFrameTooLarge, n)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return Frame{}, err
	}
	var f Frame
	err := unmarshalFrame(body, &f)
	return f, err
}

// unmarshalFrame is the one place a body becomes a Frame, so TCP's Peek path and
// the ordinary ReadFrame path cannot drift apart in strictness.
func unmarshalFrame(body []byte, f *Frame) error { return json.Unmarshal(body, f) }
