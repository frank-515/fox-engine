// Package replay turns a run into a file: a seed, one command mask per tick and
// a checksum every so often.
//
// A replay is not a video. Video records what the screen looked like; this
// records what the player did, and reproduces the screen by re-running the same
// deterministic simulation. That is why a ten-minute run fits in a few kilobytes
// and why the file is only worth trusting when the checksums match: the file
// says "at tick 3600 the world hashed to 0x…", and a playback that disagrees is
// a desync, not a rendering artefact.
//
// The format is deliberately boring:
//
//	FOXREP1\n                  magic, one line
//	<u32 header length><json>  seed, tick rate, game-specific meta
//	<zlib: varint count, varint mask>*   run-length encoded commands
//
// Run-length encoding is the whole compression story: a player holds a direction
// for seconds at a time, so a 36,000-tick run is usually a few hundred runs.
package replay

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Magic is the first line of every file. A reader that does not see it should
// stop before trying to make sense of the bytes after it.
const Magic = "FOXREP1"

// Version is the format's version. Bump it when the header meaning changes; a
// reader refuses anything it does not know.
const Version = 1

// Check is one recorded state hash: the tick it was taken at and the value.
type Check struct {
	Tick uint64 `json:"tick"`
	Sum  uint64 `json:"sum"`
}

// Header is everything except the commands.
type Header struct {
	Game    string            `json:"game"`
	Version int               `json:"version"`
	Seed    uint64            `json:"seed"`
	TPS     int               `json:"tps"`
	Ticks   int               `json:"ticks"`
	Meta    map[string]string `json:"meta,omitempty"`
	Checks  []Check           `json:"checks,omitempty"`
}

// Replay is a header and the command mask for every tick.
type Replay struct {
	Header
	Frames []uint32
}

// ErrNotAReplay is returned for a file that does not start with the magic.
var ErrNotAReplay = errors.New("replay: not a FOXREP1 file")

// ErrVersion is returned for a file this build cannot read.
var ErrVersion = errors.New("replay: unsupported version")

// New starts an empty replay for a game.
func New(game string, seed uint64, tps int) *Replay {
	if tps <= 0 {
		tps = 60
	}
	return &Replay{Header: Header{Game: game, Version: Version, Seed: seed, TPS: tps,
		Meta: map[string]string{}}}
}

// Frame appends one tick's command mask.
func (r *Replay) Frame(mask uint32) { r.Frames = append(r.Frames, mask) }

// SetMeta records a piece of game-specific information: the modifiers, the
// result, the date. Never read by this package.
func (r *Replay) SetMeta(k, v string) {
	if r.Meta == nil {
		r.Meta = map[string]string{}
	}
	r.Meta[k] = v
}

// MetaValue is SetMeta's reader, with the zero value for a missing key.
func (r *Replay) MetaValue(k string) string { return r.Meta[k] }

// Len is the number of ticks recorded.
func (r *Replay) Len() int { return len(r.Frames) }

// Encode writes the file. The result is deterministic: the same replay encodes
// to the same bytes, so two peers can compare files.
func (r *Replay) Encode() ([]byte, error) {
	r.Ticks = len(r.Frames)
	h := r.Header
	if h.Meta == nil {
		h.Meta = map[string]string{}
	}
	h.Version = Version
	head, err := json.Marshal(h)
	if err != nil {
		return nil, fmt.Errorf("replay: header: %w", err)
	}

	var out bytes.Buffer
	out.WriteString(Magic)
	out.WriteByte('\n')
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(head)))
	out.Write(n[:])
	out.Write(head)

	zw := zlib.NewWriter(&out)
	var buf [binary.MaxVarintLen64]byte
	for i := 0; i < len(r.Frames); {
		j := i
		for j < len(r.Frames) && r.Frames[j] == r.Frames[i] {
			j++
		}
		k := binary.PutUvarint(buf[:], uint64(j-i))
		zw.Write(buf[:k])
		k = binary.PutUvarint(buf[:], uint64(r.Frames[i]))
		zw.Write(buf[:k])
		i = j
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("replay: compress: %w", err)
	}
	return out.Bytes(), nil
}

// Decode reads a file written by Encode.
func Decode(b []byte) (*Replay, error) {
	nl := bytes.IndexByte(b, '\n')
	if nl < 0 || string(b[:nl]) != Magic {
		return nil, ErrNotAReplay
	}
	b = b[nl+1:]
	if len(b) < 4 {
		return nil, ErrNotAReplay
	}
	hl := int(binary.BigEndian.Uint32(b[:4]))
	if len(b) < 4+hl || hl <= 0 {
		return nil, fmt.Errorf("replay: header length %d past end of file", hl)
	}
	var h Header
	if err := json.Unmarshal(b[4:4+hl], &h); err != nil {
		return nil, fmt.Errorf("replay: header: %w", err)
	}
	if h.Version != Version {
		return nil, fmt.Errorf("%w: file %d, this build %d", ErrVersion, h.Version, Version)
	}
	if h.Meta == nil {
		h.Meta = map[string]string{}
	}

	zr, err := zlib.NewReader(bytes.NewReader(b[4+hl:]))
	if err != nil {
		return nil, fmt.Errorf("replay: open frames: %w", err)
	}
	defer zr.Close()
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("replay: read frames: %w", err)
	}
	r := &Replay{Header: h}
	for i := 0; i < len(raw); {
		count, k := binary.Uvarint(raw[i:])
		if k <= 0 {
			return nil, fmt.Errorf("replay: bad run length at %d", i)
		}
		i += k
		if i >= len(raw) {
			return nil, fmt.Errorf("replay: run length with no mask")
		}
		mask, k := binary.Uvarint(raw[i:])
		if k <= 0 {
			return nil, fmt.Errorf("replay: bad run mask at %d", i)
		}
		i += k
		// A corrupt count must not be able to ask for terabytes of frames.
		if count > 1<<24 {
			return nil, fmt.Errorf("replay: run of %d ticks is not believable", count)
		}
		for j := uint64(0); j < count; j++ {
			r.Frames = append(r.Frames, uint32(mask))
		}
	}
	if h.Ticks != len(r.Frames) {
		return nil, fmt.Errorf("replay: header says %d ticks, file has %d", h.Ticks, len(r.Frames))
	}
	return r, nil
}

// Recorder builds a replay as the game runs, taking a checksum on a fixed
// cadence so a later playback can prove it agreed.
type Recorder struct {
	r     *Replay
	every int
	next  int
}

// NewRecorder starts recording. every is the checksum cadence in ticks; once a
// second is often enough to point at the right second and cheap enough to forget.
func NewRecorder(game string, seed uint64, tps, every int) *Recorder {
	if every <= 0 {
		every = tps
	}
	return &Recorder{r: New(game, seed, tps), every: every, next: every}
}

// Frame records one tick's command mask and, when the cadence comes up, the state
// hash for that tick. The hash is taken through a closure because only the game
// knows what its state is.
func (rc *Recorder) Frame(mask uint32, sum func() uint64) {
	rc.r.Frame(mask)
	tick := len(rc.r.Frames)
	if tick >= rc.next {
		rc.r.Checks = append(rc.r.Checks, Check{Tick: uint64(tick), Sum: sum()})
		rc.next = tick + rc.every
	}
}

// SetMeta attaches one string of information to the header as it records. Use it
// instead of Replay().SetMeta: Replay returns a copy, so a write through it is
// lost.
func (rc *Recorder) SetMeta(k, v string) { rc.r.SetMeta(k, v) }

// Replay is a snapshot of the recording so far. It is a copy: the caller keeps
// it (to play back, to write) while the recorder goes on appending, and a shared
// slice would let the recording grow underneath its own player.
func (rc *Recorder) Replay() *Replay {
	f := make([]uint32, len(rc.r.Frames))
	copy(f, rc.r.Frames)
	out := &Replay{
		Header: rc.r.Header,
		Frames: f,
	}
	out.Header.Checks = append([]Check(nil), rc.r.Checks...)
	if rc.r.Meta != nil {
		out.Meta = make(map[string]string, len(rc.r.Meta))
		for k, v := range rc.r.Meta {
			out.Meta[k] = v
		}
	}
	return out
}

// Player walks a replay one tick at a time and checks the hashes it meets.
type Player struct {
	r      *Replay
	i      int
	checks []Check
	fail   []error
}

// NewPlayer starts at tick zero.
func NewPlayer(r *Replay) *Player {
	return &Player{r: r, checks: append([]Check(nil), r.Checks...)}
}

// Next returns the next tick's mask. ok is false once the recording ends.
func (p *Player) Next() (mask uint32, ok bool) {
	if p.i >= len(p.r.Frames) {
		return 0, false
	}
	m := p.r.Frames[p.i]
	p.i++
	return m, true
}

// Tick is how many frames have been handed out, which is also the tick the caller
// has just simulated.
func (p *Player) Tick() int { return p.i }

// Verify compares the live state hash with the one recorded for this tick. A
// mismatch is remembered and returned once, so a playback can keep going and
// still say exactly when it first disagreed.
func (p *Player) Verify(tick int, sum uint64) error {
	for len(p.checks) > 0 && p.checks[0].Tick < uint64(tick) {
		p.checks = p.checks[1:]
	}
	if len(p.checks) == 0 || p.checks[0].Tick != uint64(tick) {
		return nil
	}
	want := p.checks[0]
	p.checks = p.checks[1:]
	if want.Sum != sum {
		err := fmt.Errorf("replay: desync at tick %d: file %#016x, live %#016x", tick, want.Sum, sum)
		p.fail = append(p.fail, err)
		return err
	}
	return nil
}

// Failures are the desyncs seen so far, oldest first.
func (p *Player) Failures() []error { return append([]error(nil), p.fail...) }
