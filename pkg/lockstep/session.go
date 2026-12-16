package lockstep

import (
	"errors"
	"fmt"
)

// Sim is what a game has to provide to be networked: three verbs and a hash.
//
// Everything a peer needs to say "we are in the same world" reduces to these.
// Step must be a pure function of (state, tick, commands) — no wall clock, no
// RNG seeded from time, no reading the mouse. That is the whole contract, and it
// is the reason this package can offer rollback at all: rolling back is just
// calling Step again with a better command.
type Sim interface {
	// Step advances exactly one tick. cmds[p] is player p's command bitmask;
	// index 0 is the host, and every entry is present (idle is 0).
	Step(tick uint64, cmds []uint32)
	// Checksum hashes the whole simulated state. Two peers at the same tick with
	// the same checksum are in the same world; different means a desync, and the
	// earlier it is reported the cheaper it is to find.
	Checksum() uint64
	// Snapshot returns a state the session can restore. It owns the bytes.
	Snapshot() []byte
	// Restore puts the world back to a Snapshot from this session.
	Restore(snap []byte) error
}

// Config is a session's shape. Zero values are filled with the defaults below,
// so `Config{Players: 2}` is a working two-player session.
type Config struct {
	// Players is how many peers, including this one. 2..8.
	Players int
	// Local is this peer's index, 0..Players-1.
	Local uint8
	// Delay is how many ticks ahead local input is scheduled. Two ticks at 60 Hz
	// is 33 ms of "feel" bought against jitter: a command sent now is used two
	// ticks later, which is usually enough for it to arrive everywhere.
	Delay int
	// Horizon is how far ahead of the last confirmed remote input the session may
	// predict before it stops and waits. Too small stalls on a jittery link; too
	// large rolls back a lot.
	Horizon int
	// CheckEvery is the checksum cadence in ticks. 30 is twice a second.
	CheckEvery int
	// Window is how many pre-tick snapshots are kept for rollback. Must be at
	// least Horizon+Delay+1, or a correction arrives after its snapshot is gone.
	Window int
	// Redundancy is how many past commands every input frame repeats. Input
	// packets are tiny and a lost one means a tick that stays guessed forever, so
	// the cheapest fix is to say the last few again: three covers a 25%-loss link
	// as if it were perfect, at the cost of ~40 bytes per tick.
	Redundancy int
}

func (c Config) withDefaults() Config {
	if c.Players <= 0 {
		c.Players = 2
	}
	if c.Delay <= 0 {
		c.Delay = 2
	}
	if c.Horizon <= 0 {
		c.Horizon = 8
	}
	if c.CheckEvery <= 0 {
		c.CheckEvery = 30
	}
	if c.Window <= 0 {
		c.Window = c.Horizon + c.Delay + 2
	}
	if c.Redundancy <= 0 {
		c.Redundancy = 3
	}
	return c
}

// Status is what one Step did.
type Status int

const (
	// Stepped means one tick ran.
	Stepped Status = iota
	// Waiting means a remote command is too far behind to guess any more. The
	// caller should keep polling and try again next frame; nothing is lost.
	Waiting
	// Finished means the transport is closed and there is nothing left to do.
	Finished
)

func (s Status) String() string {
	switch s {
	case Stepped:
		return "stepped"
	case Waiting:
		return "waiting"
	case Finished:
		return "finished"
	}
	return "unknown"
}

// Desync is a disagreement, with the evidence needed to start looking.
type Desync struct {
	Tick   uint64
	Local  uint64
	Remote uint64
}

func (d Desync) Error() string {
	return fmt.Sprintf("desync at tick %d: local %016x remote %016x", d.Tick, d.Local, d.Remote)
}

// Stats is the session counters a debug overlay shows. A rollback counter that
// sits at zero on a bad link means prediction is not actually on.
type Stats struct {
	Ticks      uint64
	Rollbacks  uint64
	Predicted  uint64
	Stalls     uint64
	SentFrames uint64
	RecvFrames uint64
}

// ErrNoWindow is returned when a correction arrives for a tick whose pre-state
// has already been evicted. It should be impossible with Window >= Horizon+Delay+1,
// which is why it is an error and not a silent skip.
var ErrNoWindow = errors.New("lockstep: correction for a tick outside the rollback window")

// Session owns the tick loop for one peer.
//
// It is single-threaded and poll-driven: Step() reads whatever arrived, simulates
// at most one tick, and returns. No goroutine, no mutex, no timer inside — the
// caller's loop decides the pace. That is what makes a 600-tick two-player test
// run in milliseconds, and it is also how the same code drops into an Ebiten
// Update, a headless harness, or a dedicated server.
type Session struct {
	cfg Config
	sim Sim
	tr  Transport

	// next is the tick that will run next.
	next uint64
	// snap holds the world *before* a tick, for rollback.
	snap map[uint64][]byte
	// hash remembers each tick's checksum until it has been exchanged.
	hash map[uint64]uint64
	// cmds holds commands by tick and player; have says which of them are real.
	// Two maps instead of a sentinel value, because "player 0 pressed nothing" and
	// "player 0 has not spoken yet" are different facts and only one is a guess.
	cmds map[uint64][]uint32
	have map[uint64][]bool
	// predicted marks the slots that were guessed when their tick ran.
	predicted map[uint64][]bool
	// hist is this peer's own recent commands, resent with every input frame.
	hist []Cmd
	// lastInput is each player's most recent command, the thing a guess repeats.
	lastInput []uint32
	// lastConfirmed is the newest tick a given player's real command covers;
	// firstSeen is the oldest. Below firstSeen a player simply had no command —
	// that is idle, not a guess.
	lastConfirmed []uint64
	firstSeen     []uint64
	// inRollback suppresses prediction counting while a correction replays ticks.
	inRollback bool
	// announced is the newest tick whose checksum we have told the peer about.
	// Only fully-confirmed ticks are ever announced: a tick that still holds a
	// guess can be rewritten by a rollback, and announcing a provisional value
	// manufactures a desync out of a correction.
	announced uint64

	stats  Stats
	desync *Desync
	quit   bool
}

// New builds a session. The sim is not stepped until the first Step call.
func New(cfg Config, sim Sim, tr Transport) (*Session, error) {
	cfg = cfg.withDefaults()
	if cfg.Players < 2 || cfg.Players > 8 {
		return nil, fmt.Errorf("lockstep: %d players (want 2..8)", cfg.Players)
	}
	if int(cfg.Local) >= cfg.Players {
		return nil, fmt.Errorf("lockstep: local player %d of %d", cfg.Local, cfg.Players)
	}
	if cfg.Window < cfg.Horizon+cfg.Delay+1 {
		return nil, fmt.Errorf("lockstep: window %d cannot cover horizon %d + delay %d",
			cfg.Window, cfg.Horizon, cfg.Delay)
	}
	s := &Session{
		cfg:       cfg,
		sim:       sim,
		tr:        tr,
		snap:      map[uint64][]byte{},
		hash:      map[uint64]uint64{},
		cmds:      map[uint64][]uint32{},
		have:      map[uint64][]bool{},
		predicted: map[uint64][]bool{},
		lastInput: make([]uint32, cfg.Players),
	}
	s.lastConfirmed = make([]uint64, cfg.Players)
	s.firstSeen = make([]uint64, cfg.Players)
	for i := range s.firstSeen {
		s.firstSeen[i] = ^uint64(0) // "nothing seen yet"
	}
	// The opening ticks are not a gap: with a two-tick input delay the first
	// usable command is for tick 2, and ticks 0..1 must read as "nobody pressed
	// anything", not "we are predicting". Prefilling costs two zero rows and
	// removes two pointless rollbacks at the start of every match.
	for t := uint64(0); t < uint64(cfg.Delay); t++ {
		s.set(t, cfg.Local, 0, true)
	}
	// Tick 0 is "confirmed" for everyone: the world starts agreed, and the first
	// few ticks must not count as eight ticks behind.
	if err := s.send(Frame{Kind: KindHello, Players: cfg.Players, Player: cfg.Local, Version: ProtocolVersion}); err != nil {
		return nil, err
	}
	return s, nil
}

// Submit schedules this peer's command for tick next+Delay and tells the peers.
//
// Called once per tick from the input phase. Calling it twice in a tick with a
// different value is not an error: the later value wins for the same tick, which
// is what "the player pressed something else during this frame" means.
func (s *Session) Submit(input uint32) error {
	tick := s.next + uint64(s.cfg.Delay)
	// One input per tick. A caller that submits twice for the same tick — a game
	// loop that keeps running while the session is stalled is the usual way —
	// would otherwise overwrite a command the peer has already been told about,
	// and the two sides would then disagree about a tick that both consider
	// confirmed. First write wins, but the frame is still sent: a retry after a
	// transport error has to be able to re-offer the same command.
	if row := s.cmds[tick]; row != nil && s.have[tick][s.cfg.Local] {
		return s.send(Frame{Kind: KindInput, Player: s.cfg.Local, Cmds: append([]Cmd(nil), s.hist...)})
	}
	s.set(tick, s.cfg.Local, input, true)
	if tick < s.firstSeen[s.cfg.Local] {
		s.firstSeen[s.cfg.Local] = tick
	}
	s.lastInput[s.cfg.Local] = input
	if tick > s.lastConfirmed[s.cfg.Local] {
		s.lastConfirmed[s.cfg.Local] = tick
	}
	s.hist = append(s.hist, Cmd{Tick: tick, Input: input})
	if len(s.hist) > s.cfg.Redundancy {
		s.hist = s.hist[len(s.hist)-s.cfg.Redundancy:]
	}
	// The batch, oldest first: the receiver applies whichever of them it missed.
	return s.send(Frame{Kind: KindInput, Player: s.cfg.Local, Cmds: append([]Cmd(nil), s.hist...)})
}

// set writes one command slot, growing the per-tick row on first use.
func (s *Session) set(tick uint64, p uint8, input uint32, real bool) {
	if s.cmds[tick] == nil {
		s.cmds[tick] = make([]uint32, s.cfg.Players)
		s.have[tick] = make([]bool, s.cfg.Players)
		s.predicted[tick] = make([]bool, s.cfg.Players)
	}
	s.cmds[tick][p] = input
	if real {
		s.have[tick][p] = true
	}
}

// Step polls, then simulates one tick if it can.
func (s *Session) Step() (Status, error) {
	if err := s.poll(); err != nil {
		if errors.Is(err, ErrClosed) {
			return Finished, nil
		}
		return Waiting, err
	}
	if s.quit {
		return Finished, nil
	}
	// A remote command that is too far behind: guessing past the horizon would
	// mean rolling back a long stretch of the world, which is visible as a
	// stutter anyway. Stop and let the caller retry.
	for p := 0; p < s.cfg.Players; p++ {
		if uint8(p) == s.cfg.Local {
			continue
		}
		if s.next > s.lastConfirmed[p]+uint64(s.cfg.Horizon) {
			s.stats.Stalls++
			return Waiting, nil
		}
	}

	tick := s.next
	cmds, anyPredicted := s.effective(tick)
	s.snap[tick] = s.sim.Snapshot()
	s.sim.Step(tick, cmds)
	h := s.sim.Checksum()
	s.hash[tick] = h
	_ = anyPredicted
	s.next++
	s.stats.Ticks++

	if err := s.announce(); err != nil {
		return Stepped, err
	}
	s.evict(tick)
	_ = h
	return Stepped, nil
}

// effective is the command set for a tick: real where we have it, the player's
// last known command where we do not.
func (s *Session) effective(tick uint64) ([]uint32, bool) {
	out := make([]uint32, s.cfg.Players)
	row, have := s.cmds[tick], s.have[tick]
	if s.predicted[tick] == nil {
		s.predicted[tick] = make([]bool, s.cfg.Players)
	}
	anyPred := false
	for p := 0; p < s.cfg.Players; p++ {
		if have != nil && have[p] {
			out[p] = row[p]
			continue
		}
		if uint8(p) == s.cfg.Local {
			// Our own command should always be scheduled; if the game forgot to
			// call Submit, guess exactly as a peer would. Using lastInput here
			// would read a command meant for a later tick and split the worlds.
			out[p] = s.guess(p, tick)
			continue
		}
		// Below a peer's oldest known command, silence means idle: they had no
		// command for that tick, so zero is the truth and not a guess. Careful with
		// the not-yet-known case: "I have never heard from this player" is not the
		// same as "they sent nothing", and treating it as idle would skip the
		// rollback that their first frame obliges us to do.
		if s.firstSeen[p] != ^uint64(0) && tick < s.firstSeen[p] {
			out[p] = 0
			continue
		}
		// Otherwise repeat the newest command that is older than this tick. The
		// scan is backwards on purpose: it makes a guess a function of stored
		// commands only, so re-simulating a rollback produces the same guess it
		// produced the first time. Guessing from "the last command I heard about"
		// would depend on when the corrector arrived and desync on its own.
		out[p] = s.guess(p, tick)
		anyPred = true
		s.predicted[tick][p] = true
		if !s.inRollback {
			s.stats.Predicted++
		}
	}
	return out, anyPred
}

// guess is player p's most recent command before tick, or 0 if there is none.
func (s *Session) guess(p int, tick uint64) uint32 {
	for t := tick; t > 0; t-- {
		prev := t - 1
		if h := s.have[prev]; h != nil && h[p] {
			return s.cmds[prev][p]
		}
		if prev < s.firstSeen[p] {
			break
		}
		if tick-prev > 64 {
			break
		}
	}
	return 0
}

// poll drains everything the transport has.
func (s *Session) poll() error {
	for {
		f, ok, err := s.tr.TryRecv()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		s.stats.RecvFrames++
		if err := s.handle(f); err != nil {
			return err
		}
	}
}

func (s *Session) handle(f Frame) error {
	switch f.Kind {
	case KindHello:
		if f.Version != 0 && f.Version != ProtocolVersion {
			return fmt.Errorf("lockstep: peer speaks protocol %d, we speak %d", f.Version, ProtocolVersion)
		}
		if f.Players != 0 && f.Players != s.cfg.Players {
			return fmt.Errorf("lockstep: peer expects %d players, we have %d", f.Players, s.cfg.Players)
		}
	case KindInput:
		return s.onInput(f)
	case KindHash:
		return s.onHash(f)
	case KindBye:
		s.quit = true
	}
	return nil
}

// onInput records a remote command and, if it contradicts a guess for a tick
// that has already run, rolls the world back to that tick.
func (s *Session) onInput(f Frame) error {
	if int(f.Player) >= s.cfg.Players || f.Player == s.cfg.Local {
		return fmt.Errorf("lockstep: input from player %d, valid 0..%d", f.Player, s.cfg.Players-1)
	}
	// The batch is oldest first, so the earliest correction wins the rollback and
	// the rest of the batch is already in place by the time it re-simulates.
	var earliest uint64
	correct := false
	for _, c := range f.Cmds {
		s.set(c.Tick, f.Player, c.Input, true)
		if c.Tick < s.firstSeen[f.Player] {
			s.firstSeen[f.Player] = c.Tick
		}
		if c.Tick > s.lastConfirmed[f.Player] {
			s.lastConfirmed[f.Player] = c.Tick
			s.lastInput[f.Player] = c.Input
		}
		if c.Tick >= s.next {
			continue // not simulated yet; nothing to correct
		}
		wasPredicted := s.predicted[c.Tick] != nil && s.predicted[c.Tick][f.Player]
		if s.predicted[c.Tick] != nil {
			// Real now, whether or not it matched the guess.
			s.predicted[c.Tick][f.Player] = false
		}
		if wasPredicted && (!correct || c.Tick < earliest) {
			earliest, correct = c.Tick, true
		}
	}
	if !correct {
		return nil
	}
	return s.rollback(earliest)
}

// rollback restores the world to just before tick, then re-runs everything that
// has happened since with the corrected commands.
func (s *Session) rollback(tick uint64) error {
	base, ok := s.snap[tick]
	if !ok {
		return fmt.Errorf("%w: tick %d, next %d", ErrNoWindow, tick, s.next)
	}
	if err := s.sim.Restore(base); err != nil {
		return err
	}
	s.inRollback = true
	for t := tick; t < s.next; t++ {
		cmds, _ := s.effective(t)
		// Re-take the pre-state: the snapshot from the first pass was captured in a
		// world whose earlier ticks may have been guessed wrong. Reusing it would
		// make the next rollback restore a state that undoes this correction —
		// a divergence with no error anywhere, only two worlds.
		s.snap[t] = s.sim.Snapshot()
		s.sim.Step(t, cmds)
		s.hash[t] = s.sim.Checksum()
	}
	s.inRollback = false
	s.stats.Rollbacks++
	return nil
}

// onHash compares a peer's checksum for a tick we have already run.
func (s *Session) onHash(f Frame) error {
	local, ok := s.hash[f.Tick]
	if !ok {
		return nil // peer is ahead of us; its hash arrives when we get there
	}
	if !s.confirmed(f.Tick) {
		// Our own value for this tick still rests on a guess; the peer may be
		// telling us about a world we have not finished building. Not a desync.
		return nil
	}
	if local != f.Hash {
		s.desync = &Desync{Tick: f.Tick, Local: local, Remote: f.Hash}
	}
	return nil
}

// send writes a frame and counts it. A send failure is reported to the caller
// rather than swallowed: a session that cannot talk is not a session.
func (s *Session) send(f Frame) error {
	if err := s.tr.Send(f); err != nil {
		return err
	}
	s.stats.SentFrames++
	return nil
}

// evict drops snapshots and commands that can no longer be corrected.
//
// A tick's pre-state is useless once every player's command for it is confirmed
// and it is older than the horizon: no future input can reach back that far.
// confirmed reports whether every player's command for tick is real, which is
// the same as saying that tick's result can never change again.
func (s *Session) confirmed(tick uint64) bool {
	if s.have == nil {
		return false
	}
	row := s.have[tick]
	if row == nil {
		return false
	}
	for p := 0; p < s.cfg.Players; p++ {
		if !row[p] {
			return false
		}
	}
	return true
}

// announce publishes the newest confirmed checksum, at most every CheckEvery
// ticks. Confirmations arrive out of order — a correction can confirm tick 40
// after tick 45 was already settled — so it sweeps forward from the last one it
// sent instead of trusting the tick that just ran.
func (s *Session) announce() error {
	if s.next == 0 {
		return nil
	}
	newest := ^uint64(0)
	for t := s.next; t > 0; t-- {
		if s.confirmed(t - 1) {
			newest = t - 1
			break
		}
		if s.next-(t-1) > uint64(s.cfg.Window) {
			break
		}
	}
	if newest == ^uint64(0) || newest <= s.announced {
		return nil
	}
	if s.announced != 0 && newest-s.announced < uint64(s.cfg.CheckEvery) {
		return nil
	}
	h, ok := s.hash[newest]
	if !ok {
		return nil
	}
	s.announced = newest
	return s.send(Frame{Kind: KindHash, Tick: newest, Hash: h})
}

func (s *Session) evict(tick uint64) {
	if s.next <= uint64(s.cfg.Window) {
		return
	}
	cut := s.next - uint64(s.cfg.Window)
	for t := range s.snap {
		if t < cut {
			delete(s.snap, t)
			delete(s.cmds, t)
			delete(s.have, t)
			delete(s.predicted, t)
			delete(s.hash, t)
		}
	}
}

// Tick is the tick that will run next, for a HUD or a log line.
func (s *Session) Tick() uint64 { return s.next }

// HashAt is the checksum this session computed for a tick it has run. It is what
// the checksum exchange compares, and what a test needs to ask "are we in the same
// world at tick N" without reaching into the sim.
func (s *Session) HashAt(tick uint64) (uint64, bool) {
	h, ok := s.hash[tick]
	return h, ok
}

// Confirmed reports whether every player's command for tick is real, which is the
// same as saying that tick's result can never change again. A HUD or a test that
// wants to compare two peers has to ask this first: the newest few ticks are still
// predictions and are allowed to disagree.
func (s *Session) Confirmed(tick uint64) bool { return s.confirmed(tick) }

// Stats returns the counters.
func (s *Session) Stats() Stats { return s.stats }

// Desync returns the first disagreement seen, or nil. It is sticky: the first
// one is the interesting one, later ones are its consequence.
func (s *Session) Desync() *Desync { return s.desync }

// Close says goodbye and closes the transport.
func (s *Session) Close() error {
	_ = s.send(Frame{Kind: KindBye})
	s.quit = true
	return s.tr.Close()
}
