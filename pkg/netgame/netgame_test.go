package netgame

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/frank-515/fox-engine/pkg/lockstep"
)

func TestInputRoundTripsThroughFourBytes(t *testing.T) {
	cases := []Input{
		{},
		{X: 1, Y: -1, Buttons: BtnFire},
		{X: -1, Y: 1, Buttons: BtnFire | BtnDash},
		{X: 0.5, Y: 0.25, Buttons: BtnMenu},
		{X: 0.37, Y: -0.62},
	}
	for _, in := range cases {
		got := DecodeInput(in.Encode())
		if math.Abs(got.X-in.X) > 1.0/axisScale+1e-9 || math.Abs(got.Y-in.Y) > 1.0/axisScale+1e-9 {
			t.Fatalf("%+v round-tripped to %+v: axis error above one byte", in, got)
		}
		if got.Buttons != in.Buttons {
			t.Fatalf("%+v round-tripped to %+v: buttons lost", in, got)
		}
	}
	// Full deflection must survive exactly, or a wall of "why is my ship 0.7%
	// slower than theirs" bugs arrives later.
	one := DecodeInput(Input{X: 1, Y: 1}.Encode())
	if one.X != 1 || one.Y != 1 {
		t.Fatalf("full deflection decoded to %+v", one)
	}
	// Out of range is clamped, not wrapped: a diagonal at 1.4 must read as full
	// throw, never as a jump to the far side.
	if clamped := DecodeInput(Input{X: 2, Y: -3}.Encode()); clamped.X != 1 || clamped.Y != -1 {
		t.Fatalf("out of range axis decoded to %+v", clamped)
	}
	// NaN is not an input; it must not become garbage.
	if (Input{X: math.NaN(), Y: math.NaN()}).Encode() != 0 {
		t.Fatalf("NaN encoded to a non-zero command")
	}
}

func TestClockCatchesUpButNotForever(t *testing.T) {
	var c Clock
	if n := c.Advance(-1); n != 0 {
		t.Fatalf("negative dt produced %d ticks", n)
	}
	if n := c.Advance(math.NaN()); n != 0 {
		t.Fatalf("NaN dt produced %d ticks", n)
	}
	if n := c.Advance(Step / 2); n != 0 {
		t.Fatalf("half a step produced %d ticks", n)
	}
	if n := c.Advance(Step / 2); n != 1 {
		t.Fatalf("two halves produced %d ticks", n)
	}
	if a := c.Alpha(); a < 0 || a >= 1 {
		t.Fatalf("alpha %v outside [0,1)", a)
	}
	// A one-second stall is 60 ticks of work; running all of them would freeze
	// the frame that discovered them. MaxCatchUp caps that and the rest is dropped
	// on purpose.
	if n := c.Advance(1.0); n != MaxCatchUp {
		t.Fatalf("a one second stall ran %d ticks, want %d", n, MaxCatchUp)
	}
	// A five second stall must not turn into a spiral.
	if n := c.Advance(5.0); n != MaxCatchUp {
		t.Fatalf("a five second stall ran %d ticks", n)
	}
	c.Reset()
	if n := c.Advance(Step); n != 1 {
		t.Fatalf("after Reset a step ran %d ticks", n)
	}
}

// script is the same input sequence in every run: the point of a determinism
// test is that only the code path varies.
func script(tick int) Input {
	switch (tick / 7) % 4 {
	case 0:
		return Input{X: 1, Buttons: BtnFire}
	case 1:
		return Input{Y: 1}
	case 2:
		return Input{X: -0.6, Y: -0.8, Buttons: BtnFire}
	default:
		return Input{}
	}
}

func TestArenaIsDeterministic(t *testing.T) {
	run := func() (*Arena, []uint64) {
		a := NewArena(2)
		var hashes []uint64
		for i := 0; i < 240; i++ {
			a.Step(uint64(i), []uint32{script(i).Encode(), script(i + 3).Encode()})
			hashes = append(hashes, a.Checksum())
		}
		return a, hashes
	}
	a, ha := run()
	b, hb := run()
	for i := range ha {
		if ha[i] != hb[i] {
			t.Fatalf("tick %d diverged: %016x vs %016x", i, ha[i], hb[i])
		}
	}
	if a.Tick != 239 || b.Tick != 239 {
		t.Fatalf("ticks did not advance: %d %d", a.Tick, b.Tick)
	}
	// The script has to actually move things, or the test proves nothing.
	if a.Ships[0].Pos.X == a.Ships[1].Pos.X && a.Ships[0].Pos.Y == a.Ships[1].Pos.Y {
		t.Fatalf("both ships ended in the same place: the script never took effect")
	}

	// A different command must produce a different world at once, or the hashes
	// above would agree for the wrong reason.
	c, d := NewArena(2), NewArena(2)
	c.Step(0, []uint32{Input{X: 1}.Encode(), 0})
	d.Step(0, []uint32{Input{X: -1}.Encode(), 0})
	if c.Checksum() == d.Checksum() {
		t.Fatalf("opposite inputs hashed the same: the checksum ignores the state")
	}
}

func TestArenaSnapshotRestoresExactly(t *testing.T) {
	a := NewArena(3)
	for i := 0; i < 120; i++ {
		a.Step(uint64(i), []uint32{script(i).Encode(), script(i + 2).Encode(), script(i + 5).Encode()})
	}
	snap := a.Snapshot()
	want := a.Checksum()

	// Run ten more ticks, then rewind.
	next := a.Tick + 1
	for i := 0; i < 10; i++ {
		a.Step(next+uint64(i), []uint32{1, 2, 3})
	}
	if a.Checksum() == want {
		t.Fatalf("ten ticks changed nothing: the checksum is not covering the world")
	}
	b := NewArena(1)
	if err := b.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if b.Checksum() != want {
		t.Fatalf("restored checksum %016x, want %016x", b.Checksum(), want)
	}
	// And the restored world must continue identically, not just hash the same.
	c := NewArena(1)
	if err := c.Restore(snap); err != nil {
		t.Fatalf("restore into a second arena: %v", err)
	}
	for i := 0; i < 10; i++ {
		b.Step(next+uint64(i), []uint32{1, 2, 3})
		c.Step(next+uint64(i), []uint32{1, 2, 3})
	}
	if b.Checksum() != c.Checksum() {
		t.Fatalf("two worlds restored from one snapshot diverged after ten ticks")
	}
}

func TestArenaSnapshotRejectsJunk(t *testing.T) {
	a := NewArena(2)
	snap := a.Snapshot()
	b := NewArena(2)

	if err := b.Restore(snap[:8]); err == nil {
		t.Fatalf("a truncated snapshot was accepted")
	}
	if err := b.Restore(snap[:len(snap)-3]); err == nil {
		t.Fatalf("a snapshot missing its tail was accepted")
	}
	badVer := append([]byte{}, snap...)
	badVer[0] = SnapshotVersion + 1
	if err := b.Restore(badVer); err == nil {
		t.Fatalf("a snapshot from a newer version was accepted")
	}
	badPlayers := append([]byte{}, snap...)
	badPlayers[1] = 0
	if err := b.Restore(badPlayers); err == nil {
		t.Fatalf("a snapshot claiming zero players was accepted")
	}
}

func TestTwoMatchesStayInSync(t *testing.T) {
	linkA, linkB := lockstep.NewPair(nil, []lockstep.InProcOption{lockstep.WithDelay(1)})
	a, err := NewMatch(lockstep.Config{Players: 2, Local: 0}, linkA, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewMatch(lockstep.Config{Players: 2, Local: 1}, linkB, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	for frame := 0; frame < 600; frame++ {
		a.Input(script(frame))
		b.Input(script(frame + 1))
		for _, m := range []*Match{a, b} {
			if _, err := m.Update(Step); err != nil {
				t.Fatalf("frame %d: %v", frame, err)
			}
		}
	}
	if d := a.Desync(); d != nil {
		t.Fatalf("host desynced: %v", d)
	}
	if d := b.Desync(); d != nil {
		t.Fatalf("guest desynced: %v", d)
	}
	if a.Tick() == 0 {
		t.Fatalf("the match never advanced")
	}
	if ta, tb := a.Tick(), b.Tick(); ta > tb+8 || tb > ta+8 {
		t.Fatalf("peers drifted apart: ticks %d vs %d", ta, tb)
	}
	if s := a.Stats(); s.Ticks == 0 {
		t.Fatalf("host stats report no ticks")
	}
}

func TestLobbyRefusesWrongCodeAndFullRoom(t *testing.T) {
	room, err := Host("", 2)
	if err != nil {
		t.Fatal(err)
	}
	defer room.Close()

	// A wrong code gets an answer, not a hang, and the room survives it.
	accepted := make(chan error, 1)
	go func() { accepted <- room.Accept(2 * time.Second) }()
	time.Sleep(20 * time.Millisecond)
	if _, err := Join(room.Addr(), "000000", time.Second); err == nil {
		t.Fatalf("a wrong room code was accepted")
	}

	c, err := Join(room.Addr(), room.Code(), time.Second)
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	defer c.Close()
	if err := <-accepted; err != nil {
		t.Fatalf("accept: %v", err)
	}
	if c.Slot() != 1 || c.Players() != 2 {
		t.Fatalf("guest seated at %d of %d", c.Slot(), c.Players())
	}

	// A third peer is told the room is full. Nobody is in Accept at this point, and
	// it still gets an answer: the listener goroutine keeps the door and says no.
	if _, err := Join(room.Addr(), room.Code(), time.Second); err == nil {
		t.Fatalf("a third peer was seated in a two seat room")
	} else if !strings.Contains(err.Error(), "full") {
		t.Fatalf("third peer refused with %q, want a full room", err)
	}

	// The ready barrier: the guest sends ready and waits for start, so the two
	// calls have to be concurrent, and both must be joined before Session touches
	// the room.
	guestReady := make(chan error, 1)
	go func() { guestReady <- c.Ready(3 * time.Second) }()
	if err := room.WaitReady(3 * time.Second); err != nil {
		t.Fatalf("ready barrier: %v", err)
	}
	if err := <-guestReady; err != nil {
		t.Fatalf("guest ready: %v", err)
	}
	host, err := room.Session(lockstep.Config{})
	if err != nil {
		t.Fatalf("host session: %v", err)
	}
	defer host.Close()
	guest, err := c.Session(lockstep.Config{})
	if err != nil {
		t.Fatalf("guest session: %v", err)
	}
	defer guest.Close()
	if host.Arena().Players != 2 || guest.Arena().Players != 2 {
		t.Fatalf("worlds have %d and %d players, want 2", host.Arena().Players, guest.Arena().Players)
	}
}

// TestThreePlayerMatchOverTCP is the whole stack: real sockets, a lobby handshake,
// a host that relays, and three worlds that must agree.
func TestThreePlayerMatchOverTCP(t *testing.T) {
	const players = 3
	room, err := Host("", players)
	if err != nil {
		t.Fatal(err)
	}
	defer room.Close()

	accepted := make(chan error, 1)
	go func() { accepted <- room.Accept(5 * time.Second) }()

	c1, err := Join(room.Addr(), room.Code(), 2*time.Second)
	if err != nil {
		t.Fatalf("guest 1: %v", err)
	}
	c2, err := Join(room.Addr(), room.Code(), 2*time.Second)
	if err != nil {
		t.Fatalf("guest 2: %v", err)
	}
	if err := <-accepted; err != nil {
		t.Fatalf("accept: %v", err)
	}
	if c1.Slot() != 1 || c2.Slot() != 2 {
		t.Fatalf("slots %d and %d, want 1 and 2", c1.Slot(), c2.Slot())
	}

	ready := make(chan error, 1)
	go func() { ready <- room.WaitReady(5 * time.Second) }()
	// Ready must be called concurrently: Ready sends, then waits for start, and the
	// host sends start only after every guest has said ready. Doing them in a loop
	// deadlocks — which is exactly what the first version of this test did.
	guestReady := make(chan error, 2)
	for _, c := range []*Client{c1, c2} {
		go func(c *Client) { guestReady <- c.Ready(5 * time.Second) }(c)
	}
	for i := 0; i < 2; i++ {
		if err := <-guestReady; err != nil {
			t.Fatalf("guest ready: %v", err)
		}
	}
	if err := <-ready; err != nil {
		t.Fatalf("ready barrier: %v", err)
	}

	host, err := room.Session(lockstep.Config{})
	if err != nil {
		t.Fatal(err)
	}
	m1, err := c1.Session(lockstep.Config{})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := c2.Session(lockstep.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	defer m1.Close()
	defer m2.Close()

	matches := []*Match{host, m1, m2}
	inputs := make([][players]Input, 0)
	for frame := 0; frame < 400; frame++ {
		var set [players]Input
		for p := 0; p < players; p++ {
			set[p] = script(frame + p*11)
		}
		inputs = append(inputs, set)
		for p, m := range matches {
			m.Input(set[p])
		}
		for _, m := range matches {
			if _, err := m.Update(Step); err != nil {
				t.Fatalf("frame %d: %v", frame, err)
			}
		}
		// Real time, not a for-loop: 400 ticks of 60 Hz game is 6.6 seconds of wall
		// clock, and a test that simulates it in 30 ms floods the sockets with more
		// frames than any link could carry. Pacing the loop keeps the test honest
		// about what a real connection can do.
		time.Sleep(300 * time.Microsecond)
	}

	// Let the tail settle: the newest ticks are predictions, and predictions are
	// supposed to differ until the real commands arrive and any rollback has run.
	for frame := 0; frame < 90; frame++ {
		for _, m := range matches {
			m.Input(Input{})
			if _, err := m.Update(Step); err != nil {
				t.Fatalf("settle frame %d: %v", frame, err)
			}
		}
	}
	for i, m := range matches {
		if d := m.Desync(); d != nil {
			t.Fatalf("peer %d desynced: %v", i, d)
		}
	}
	// Find the newest tick every peer has confirmed. Waiting is normal; three peers
	// on sockets do not step in lockstep frame by frame, and the kernel's socket
	// wakeups are not instant on a busy machine — so give the relay a little wall
	// clock (stepping in the meantime) instead of reading the confirmations once.
	tick, ok := commonConfirmed(matches)
	for deadline := time.Now().Add(3 * time.Second); !ok && time.Now().Before(deadline); {
		for _, m := range matches {
			m.Input(Input{})
			if _, err := m.Update(Step); err != nil {
				t.Fatalf("confirm wait: %v", err)
			}
		}
		time.Sleep(2 * time.Millisecond)
		tick, ok = commonConfirmed(matches)
	}
	if !ok || tick < 100 {
		t.Fatalf("no tick confirmed by all three peers (newest %d): the relay is not carrying", tick)
	}
	want, ok := matches[0].HashAt(tick)
	if !ok {
		t.Fatalf("host has no hash for tick %d", tick)
	}
	for i, m := range matches[1:] {
		got, ok := m.HashAt(tick)
		if !ok {
			t.Fatalf("peer %d has no hash for tick %d", i+1, tick)
		}
		if got != want {
			t.Fatalf("tick %d: peer %d hashes %016x, host %016x", tick, i+1, got, want)
		}
	}
}

// commonConfirmed is the newest tick every peer has confirmed, or 0/false.
func commonConfirmed(matches []*Match) (uint64, bool) {
	for t := matches[0].Tick(); t > 0; t-- {
		tick := t - 1
		ok := true
		for _, m := range matches {
			if !m.Confirmed(tick) {
				ok = false
				break
			}
		}
		if ok {
			return tick, true
		}
	}
	return 0, false
}
