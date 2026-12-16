package lockstep

import (
	"encoding/binary"
	"testing"
)

// tally is a toy sim: its state is a running mix of every tick and command, so
// any divergence — a missed command, a different order, a tick run twice — shows
// up in the checksum immediately. It has no rendering, no asset, no clock, which
// is exactly what a determinism test needs.
type tally struct {
	v     uint64
	steps uint64
	// corrupt makes this peer disagree on purpose, for the desync test.
	corrupt bool
}

func (t *tally) Step(tick uint64, cmds []uint32) {
	mix := tick*2654435761 + 0x9e3779b97f4a7c15
	for _, c := range cmds {
		mix = mix*131 + uint64(c)
	}
	t.v = t.v*1099511628211 + mix
	t.steps++
	if t.corrupt && t.steps > 40 {
		t.v++
	}
}

func (t *tally) Checksum() uint64 { return t.v*31 + t.steps }

func (t *tally) Snapshot() []byte {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint64(b[0:], t.v)
	binary.LittleEndian.PutUint64(b[8:], t.steps)
	return b
}

func (t *tally) Restore(b []byte) error {
	if len(b) != 16 {
		return ErrNoWindow
	}
	t.v = binary.LittleEndian.Uint64(b[0:])
	t.steps = binary.LittleEndian.Uint64(b[8:])
	return nil
}

// inputFor is a command sequence that depends only on (player, tick), never on
// what the peer did. A real game's commands come from a player's hands, which is
// the same thing: local data, no conversation.
func inputFor(player uint8, tick uint64) uint32 {
	return uint32(player)<<12 | uint32(tick%7)*3 | uint32(tick/5%2)
}

// runTicks drives two sessions in lockstep at the same pace, the way one frame
// drives both. No sleeps: the tick number is the only clock.
func runTicks(t *testing.T, n int, sessions ...*Session) {
	t.Helper()
	// Input first, then step — the order a real frame uses. Submitting after the
	// step would leave the first Delay ticks unclaimed and turn the start of every
	// match into a prediction.
	for i := 0; i < n; i++ {
		for _, s := range sessions {
			if err := s.Submit(inputFor(s.cfg.Local, s.Tick()+uint64(s.cfg.Delay))); err != nil {
				t.Fatalf("submit at tick %d: %v", s.Tick(), err)
			}
		}
		for _, s := range sessions {
			if _, err := s.Step(); err != nil {
				t.Fatalf("tick %d: %v", i, err)
			}
		}
	}
}

// two builds a pair of sessions over one link, each side with its own sim.
func two(t *testing.T, cfg Config, opt InProcOption) (*Session, *Session, *tally, *tally) {
	t.Helper()
	a, b := NewPair([]InProcOption{opt}, []InProcOption{opt})
	ca := cfg
	ca.Local = 0
	cb := cfg
	cb.Local = 1
	s0, err := New(ca, &tally{}, a)
	if err != nil {
		t.Fatalf("s0: %v", err)
	}
	s1, err := New(cb, &tally{}, b)
	if err != nil {
		t.Fatalf("s1: %v", err)
	}
	return s0, s1, s0.sim.(*tally), s1.sim.(*tally)
}

// The base promise: on a perfect link both peers run the same ticks with the
// same commands and end up in the same world, with no prediction and no rollback.
func TestPerfectLinkStaysInSync(t *testing.T) {
	s0, s1, t0, t1 := two(t, Config{Players: 2}, WithDelay(0))
	defer s0.Close()
	defer s1.Close()

	runTicks(t, 300, s0, s1)

	if got, want := s0.Tick(), uint64(300); got != want {
		t.Fatalf("s0 ran %d ticks, want %d", got, want)
	}
	if got, want := s1.Tick(), uint64(300); got != want {
		t.Fatalf("s1 ran %d ticks, want %d", got, want)
	}
	if t0.Checksum() != t1.Checksum() {
		t.Fatalf("worlds differ: %016x vs %016x", t0.Checksum(), t1.Checksum())
	}
	for _, s := range []*Session{s0, s1} {
		if st := s.Stats(); st.Rollbacks != 0 || st.Predicted != 0 {
			t.Errorf("perfect link predicted %d and rolled back %d times", st.Predicted, st.Rollbacks)
		}
		if d := s.Desync(); d != nil {
			t.Errorf("desync on a perfect link: %v", d)
		}
	}
}

// Latency is the reason prediction exists: with four ticks of delay the session
// must guess, roll back when the truth arrives, and still end up in the same
// world once the pipe drains.
func TestLatencyPredictsRollsBackAndConverges(t *testing.T) {
	s0, s1, t0, t1 := two(t, Config{Players: 2, Delay: 2, Horizon: 8}, WithDelay(4))
	defer s0.Close()
	defer s1.Close()

	runTicks(t, 400, s0, s1)

	st := s0.Stats()
	if st.Predicted == 0 {
		t.Fatal("four ticks of latency produced no prediction — prediction is off")
	}
	if st.Rollbacks == 0 {
		t.Fatal("prediction happened but nothing was ever corrected")
	}
	if d := s0.Desync(); d != nil {
		t.Fatalf("rolled back into a different world: %v", d)
	}
	// Ticks older than the link delay cannot be corrected any more, so they must
	// agree. This is the assertion that catches "rollback restored the wrong
	// snapshot": the whole history would shift.
	last := s0.Tick()
	for _, s := range []*Session{s0, s1} {
		for tick := last - 12; tick < last-2; tick++ {
			h0, ok0 := s0.HashAt(tick)
			h1, ok1 := s.HashAt(tick)
			if !ok0 || !ok1 {
				t.Fatalf("tick %d missing a hash (%v/%v)", tick, ok0, ok1)
			}
			if h0 != h1 {
				t.Fatalf("tick %d: %016x vs %016x after settling", tick, h0, h1)
			}
		}
	}
	_ = t0
	_ = t1
}

// A lossy link must never desync: a dropped command is a tick that stays
// predicted, not a tick that runs with the wrong data.
func TestDroppedFramesPredictButNeverDesync(t *testing.T) {
	lossy := WithDrop(func(n int) bool { return n%4 == 0 })
	s0, s1, _, _ := two(t, Config{Players: 2, Delay: 2, Horizon: 10}, lossy)
	defer s0.Close()
	defer s1.Close()

	runTicks(t, 400, s0, s1)

	if d := s0.Desync(); d != nil {
		t.Fatalf("a dropped frame turned into a desync: %v", d)
	}
	if d := s1.Desync(); d != nil {
		t.Fatalf("a dropped frame turned into a desync (peer): %v", d)
	}
	// It also must not have stopped: a stall per drop would mean the horizon is
	// too tight for the link it is supposed to cover.
	if s0.Stats().Ticks != 400 {
		t.Fatalf("ran %d of 400 ticks", s0.Stats().Ticks)
	}
}

// A peer that genuinely diverges must be caught by the checksum exchange, with
// the tick and both hashes — not by a player noticing later.
func TestDesyncIsReportedWithEvidence(t *testing.T) {
	a, b := NewPair([]InProcOption{WithDelay(0)}, []InProcOption{WithDelay(0)})
	cfg0 := Config{Players: 2, CheckEvery: 10}
	cfg1 := cfg0
	cfg1.Local = 1
	s0, err := New(cfg0, &tally{}, a)
	if err != nil {
		t.Fatal(err)
	}
	s1, err := New(cfg1, &tally{corrupt: true}, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s0.Close()
	defer s1.Close()

	runTicks(t, 200, s0, s1)

	d := s0.Desync()
	if d == nil {
		t.Fatal("one peer drifted and nobody noticed")
	}
	if d.Local == d.Remote {
		t.Fatalf("desync with equal hashes: %v", d)
	}
	if d.Tick == 0 {
		t.Errorf("desync tick is 0, which is never the interesting one: %v", d)
	}
}

// A silent peer stops the sim instead of freezing the world at a tick that never
// resolves: Waiting is a status the caller can see, and the tick counter proves
// nothing advanced past the horizon.
func TestSilentPeerStallsAtTheHorizon(t *testing.T) {
	a, _ := NewPair(nil, nil)
	s, err := New(Config{Players: 2, Horizon: 3, Delay: 1}, &tally{}, a)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// Player 0 submits; player 1 never speaks after hello.
	for i := 0; i < 40; i++ {
		if _, err := s.Step(); err != nil {
			t.Fatal(err)
		}
		_ = s.Submit(inputFor(0, s.Tick()))
	}
	if got := s.Tick(); got > 6 {
		t.Fatalf("ran %d ticks with no peer input, horizon was 3", got)
	}
	if s.Stats().Stalls == 0 {
		t.Error("stall never counted — a HUD reading Stalls would show 0 while frozen")
	}
}

// The constructor refuses shapes that cannot work, rather than failing three
// hundred ticks later with a rollback it cannot perform.
func TestNewRejectsImpossibleConfigs(t *testing.T) {
	tr, _ := NewPair(nil, nil)
	cases := []struct {
		name string
		cfg  Config
	}{
		{"one player", Config{Players: 1}},
		{"nine players", Config{Players: 9}},
		{"local out of range", Config{Players: 2, Local: 2}},
		{"window too small for horizon", Config{Players: 2, Delay: 4, Horizon: 8, Window: 5}},
	}
	for _, c := range cases {
		if _, err := New(c.cfg, &tally{}, tr); err == nil {
			t.Errorf("%s: accepted a config it cannot honour", c.name)
		}
	}
}

// Frames have to survive the wire and be rejected when they are nonsense. A
// length prefix that lies is how a stream read turns into an allocation.
func TestFramesRoundTripAndRejectJunk(t *testing.T) {
	var buf []byte
	for _, f := range []Frame{
		{Kind: KindHello, Players: 2, Player: 1, Version: ProtocolVersion},
		{Kind: KindInput, Player: 1, Cmds: []Cmd{{Tick: 12345, Input: 0xdeadbeef}, {Tick: 12346, Input: 7}}},
		{Kind: KindHash, Tick: 900, Hash: 0xfeedfacecafebeef},
	} {
		w := &sliceWriter{buf: &buf}
		if err := WriteFrame(w, f); err != nil {
			t.Fatalf("write %v: %v", f.Kind, err)
		}
	}
	r := &sliceReader{buf: buf}
	for i := 0; i < 3; i++ {
		f, err := ReadFrame(r)
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if f.Kind == "" {
			t.Fatalf("frame %d decoded empty", i)
		}
	}

	// A length prefix larger than MaxFrame must be refused before allocating.
	junk := &sliceReader{buf: []byte{0xff, 0xff, 0xff, 0xff}}
	if _, err := ReadFrame(junk); err == nil {
		t.Fatal("a 4 GB length prefix was accepted")
	}
}

type sliceWriter struct{ buf *[]byte }

func (w *sliceWriter) Write(p []byte) (int, error) {
	*w.buf = append(*w.buf, p...)
	return len(p), nil
}

type sliceReader struct {
	buf []byte
	off int
}

func (r *sliceReader) Read(p []byte) (int, error) {
	if r.off >= len(r.buf) {
		return 0, errEOF
	}
	n := copy(p, r.buf[r.off:])
	r.off += n
	return n, nil
}

var errEOF = errStr("eof")

type errStr string

func (e errStr) Error() string { return string(e) }
