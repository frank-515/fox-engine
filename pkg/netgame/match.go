package netgame

import (
	"github.com/frank-515/fox-engine/pkg/lockstep"
)

// Match is one peer's side of a running networked arena: a clock, a session and
// the world the session steps.
//
// It is the shape a game copies: the game owns Update, calls Update every frame
// with the real delta, and reads Arena() to draw. Nothing here polls sockets
// itself; the session does that inside Step, which is what keeps this package
// testable without a window or a timer.
type Match struct {
	cfg   lockstep.Config
	sim   *Arena
	sess  *lockstep.Session
	clock Clock

	// input is the local intent latched for the coming ticks, and owed is how
	// many ticks the clock asked for but the session could not run because a
	// remote command had not arrived yet.
	input Input
	owed  int

	ran int
}

// NewMatch starts a match over an already-connected transport.
//
// cfg.Players must match the world: the host builds one of these per peer, all
// with the same Config except Local.
func NewMatch(cfg lockstep.Config, tr lockstep.Transport, sim *Arena) (*Match, error) {
	if sim == nil {
		sim = NewArena(cfg.Players)
	}
	if cfg.Players != sim.Players {
		// A session that expects three players over a two-ship world would wait
		// forever for a command nobody sends.
		cfg.Players = sim.Players
	}
	sess, err := lockstep.New(cfg, sim, tr)
	if err != nil {
		return nil, err
	}
	return &Match{cfg: cfg, sim: sim, sess: sess}, nil
}

// Input latches this frame's local intent. It applies to every tick this frame
// runs: an intent is a state, not an event, so a 30 Hz frame that runs two ticks
// must not fire twice as often as a 60 Hz one.
func (m *Match) Input(in Input) { m.input = in }

// Update runs as many ticks as the frame's delta earns, and returns how many
// actually stepped.
//
// When the session is waiting for a remote command the remaining ticks are kept
// as owed and retried next frame: dropping them would make the simulation run
// slower for the peer with the worse link, which in lockstep means a slower game
// for everyone.
func (m *Match) Update(dt float64) (int, error) {
	m.owed += m.clock.Advance(dt)
	ran := 0
	for m.owed > 0 {
		cmd := m.input.Encode()
		if err := m.sess.Submit(cmd); err != nil {
			return ran, err
		}
		status, err := m.sess.Step()
		if err != nil {
			return ran, err
		}
		if status == lockstep.Waiting {
			// Not an error: the peer is late, the tick is still owed.
			break
		}
		if status == lockstep.Finished {
			m.owed = 0
			break
		}
		m.owed--
		ran++
	}
	m.ran = ran
	return ran, nil
}

// Arena is the world, for drawing and for the AI operator to inspect.
func (m *Match) Arena() *Arena { return m.sim }

// Alpha is the interpolation factor for the display.
func (m *Match) Alpha() float64 { return m.clock.Alpha() }

// Tick is the next tick the session will run.
func (m *Match) Tick() uint64 { return m.sess.Tick() }

// Stats is the session's counters, for an overlay or a test.
func (m *Match) Stats() lockstep.Stats { return m.sess.Stats() }

// Desync reports a disagreement with the evidence, or nil.
func (m *Match) Desync() *lockstep.Desync { return m.sess.Desync() }

// Close shuts the session's transport down.
func (m *Match) Close() error { return m.sess.Close() }

// Owed is how many ticks the clock asked for that have not run yet, which a
// debug overlay shows as "the game is behind".
func (m *Match) Owed() int { return m.owed }

// Confirmed reports whether a tick is settled: every player's command is real, so
// its hash can no longer change. Comparing a peer's HashAt for an unconfirmed tick
// compares predictions, which are meant to differ.
func (m *Match) Confirmed(tick uint64) bool { return m.sess.Confirmed(tick) }

// HashAt is this peer's checksum for a tick it has already run, or false if the
// tick is outside its window. Two peers comparing these are comparing worlds.
func (m *Match) HashAt(tick uint64) (uint64, bool) { return m.sess.HashAt(tick) }
