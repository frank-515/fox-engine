package netgame

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"

	"github.com/frank-515/fox-engine/pkg/core"
)

// The arena is the reference world: a box, one ship per player, bullets that
// bounce twice and die. It exists to be a Sim that is small enough to read and
// deterministic enough to prove the plumbing, not to be a good game.
const (
	// ArenaW and ArenaH are the arena in world units.
	ArenaW = 320.0
	ArenaH = 180.0
	// MaxPlayers is the widest match. Eight 4-byte commands a tick is 32 bytes,
	// which is why the protocol can afford to repeat the last few.
	MaxPlayers = 8
	// maxBullets bounds the bullet pool: a fixed array is what makes the state
	// snapshot a fixed size and the checksum cheap.
	maxBullets = 32
)

// Tuning. These are constants, not fields: a world whose physics can be changed
// at runtime is a world two peers can disagree about, and this one is the
// reference.
const (
	accel     = 900.0 // units per second squared at full stick
	drag      = 6.0   // per second; velocity decays towards zero
	maxSpeed  = 180.0
	fireSpeed = 260.0
	bulletTTL = 90 // ticks
	shipR     = 5.0
)

// Ship is one player's body.
type Ship struct {
	Pos   core.Vec2
	Vel   core.Vec2
	Alive bool
	// Cool is the ticks left before this ship may fire again.
	Cool int
}

// Bullet is one shot. A zero Life means the slot is free.
type Bullet struct {
	Pos   core.Vec2
	Vel   core.Vec2
	Owner uint8
	Life  int
}

// Arena is a deterministic world: Step is a pure function of (state, tick,
// commands), which is the whole contract pkg/lockstep asks for.
//
// Every field is fixed-size and every loop runs over indices, so two peers
// stepping the same commands do the same additions in the same order. There is
// no map anywhere in this file on purpose.
type Arena struct {
	Players int
	Ships   [MaxPlayers]Ship
	Bullets [maxBullets]Bullet
	Score   [MaxPlayers]int
	Tick    uint64
}

// NewArena starts a match with n ships on a ring.
func NewArena(n int) *Arena {
	if n < 1 {
		n = 1
	}
	if n > MaxPlayers {
		n = MaxPlayers
	}
	a := &Arena{Players: n}
	for i := 0; i < n; i++ {
		ang := 2 * math.Pi * float64(i) / float64(n)
		a.Ships[i] = Ship{
			Pos:   core.V(ArenaW/2+math.Cos(ang)*ArenaW/4, ArenaH/2+math.Sin(ang)*ArenaH/4),
			Alive: true,
		}
	}
	return a
}

// Step advances one tick with every player's command.
func (a *Arena) Step(tick uint64, cmds []uint32) {
	a.Tick = tick
	for i := 0; i < a.Players; i++ {
		if !a.Ships[i].Alive {
			continue
		}
		var cmd uint32
		if i < len(cmds) {
			cmd = cmds[i]
		}
		in := DecodeInput(cmd)

		s := &a.Ships[i]
		// Acceleration, then drag, then a speed clamp: three lines, no solver,
		// and it stays deterministic because the order never changes.
		s.Vel.X += in.X * accel * Step
		s.Vel.Y += in.Y * accel * Step
		d := 1 - drag*Step
		if d < 0 {
			d = 0
		}
		s.Vel.X *= d
		s.Vel.Y *= d
		if sp := s.Vel.Len(); sp > maxSpeed {
			s.Vel = s.Vel.Mul(maxSpeed / sp)
		}
		s.Pos = s.Pos.Add(s.Vel.Mul(Step))
		a.bounce(s)

		if s.Cool > 0 {
			s.Cool--
		}
		if in.Buttons&BtnFire != 0 && s.Cool == 0 {
			a.fire(i, in)
			s.Cool = 12
		}
	}
	a.moveBullets()
}

// bounce keeps a ship inside the box by flipping the component it hit and
// losing some speed, which is the cheapest thing that reads as a wall.
func (a *Arena) bounce(s *Ship) {
	if s.Pos.X < shipR {
		s.Pos.X = shipR
		s.Vel.X = math.Abs(s.Vel.X) * 0.6
	}
	if s.Pos.X > ArenaW-shipR {
		s.Pos.X = ArenaW - shipR
		s.Vel.X = -math.Abs(s.Vel.X) * 0.6
	}
	if s.Pos.Y < shipR {
		s.Pos.Y = shipR
		s.Vel.Y = math.Abs(s.Vel.Y) * 0.6
	}
	if s.Pos.Y > ArenaH-shipR {
		s.Pos.Y = ArenaH - shipR
		s.Vel.Y = -math.Abs(s.Vel.Y) * 0.6
	}
}

// fire takes the first free bullet slot. Full pool means the shot is lost, which
// is a rule every player sees, rather than an allocation that would make the
// state snapshot variable-sized.
func (a *Arena) fire(owner int, in Input) {
	dir := core.V(in.X, in.Y)
	if dir.Len() < 0.2 {
		// No stick: fire forward, along the ship's velocity, or right if still.
		dir = a.Ships[owner].Vel
		if dir.Len() < 1e-6 {
			dir = core.V(1, 0)
		}
	}
	dir = dir.Normalized()
	for i := 0; i < maxBullets; i++ {
		if a.Bullets[i].Life > 0 {
			continue
		}
		a.Bullets[i] = Bullet{
			Pos:   a.Ships[owner].Pos.Add(dir.Mul(shipR + 1)),
			Vel:   dir.Mul(fireSpeed),
			Owner: uint8(owner),
			Life:  bulletTTL,
		}
		return
	}
}

// moveBullets moves, bounces once per wall, ages and hits. A hit scores for the
// owner and puts the victim back at its start position: no death timers, so no
// extra state and no "who respawns first" question between peers.
func (a *Arena) moveBullets() {
	for i := 0; i < maxBullets; i++ {
		b := &a.Bullets[i]
		if b.Life <= 0 {
			continue
		}
		b.Pos = b.Pos.Add(b.Vel.Mul(Step))
		if b.Pos.X < 0 || b.Pos.X > ArenaW {
			b.Vel.X = -b.Vel.X
			b.Pos.X = math.Max(0, math.Min(ArenaW, b.Pos.X))
		}
		if b.Pos.Y < 0 || b.Pos.Y > ArenaH {
			b.Vel.Y = -b.Vel.Y
			b.Pos.Y = math.Max(0, math.Min(ArenaH, b.Pos.Y))
		}
		b.Life--
		for p := 0; p < a.Players; p++ {
			s := &a.Ships[p]
			if !s.Alive || int(b.Owner) == p {
				continue
			}
			if b.Pos.Sub(s.Pos).Len() > shipR+1 {
				continue
			}
			a.Score[b.Owner]++
			resetShip(s, p, a.Players)
			b.Life = 0
			break
		}
	}
}

// resetShip puts a hit ship back where NewArena put it.
func resetShip(s *Ship, i, n int) {
	ang := 2 * math.Pi * float64(i) / float64(n)
	s.Pos = core.V(ArenaW/2+math.Cos(ang)*ArenaW/4, ArenaH/2+math.Sin(ang)*ArenaH/4)
	s.Vel = core.Vec2{}
	s.Cool = 0
	s.Alive = true
}

// Checksum hashes the state at a fixed precision. Positions are rounded to
// 1/256 of a unit first: two peers that agree to a thousandth of a pixel are in
// the same world, and demanding bit equality of accumulated float rounding is
// how a protocol reports desyncs nobody can fix.
func (a *Arena) Checksum() uint64 {
	h := fnv.New64a()
	var buf [8]byte
	put := func(v float64) {
		binary.LittleEndian.PutUint64(buf[:], math.Float64bits(math.Round(v*256)/256))
		h.Write(buf[:])
	}
	puti := func(v int) {
		binary.LittleEndian.PutUint64(buf[:], uint64(v))
		h.Write(buf[:])
	}
	puti(a.Players)
	puti(int(a.Tick))
	for i := 0; i < a.Players; i++ {
		put(a.Ships[i].Pos.X)
		put(a.Ships[i].Pos.Y)
		put(a.Ships[i].Vel.X)
		put(a.Ships[i].Vel.Y)
		puti(a.Score[i])
		puti(a.Ships[i].Cool)
	}
	for i := 0; i < maxBullets; i++ {
		put(a.Bullets[i].Pos.X)
		put(a.Bullets[i].Pos.Y)
		puti(a.Bullets[i].Life)
		puti(int(a.Bullets[i].Owner))
	}
	return h.Sum64()
}

// SnapshotVersion is bumped when the byte layout below changes. A restore of a
// snapshot from another version is refused instead of misinterpreted.
const SnapshotVersion = 1

// Snapshot encodes the whole world. It is a fixed-size blob on purpose: a
// rollback every frame must not allocate a new shape each time, and a snapshot
// that can be sent to a rejoining peer must be self-describing.
func (a *Arena) Snapshot() []byte {
	const f = 8
	buf := make([]byte, 0, 8+MaxPlayers*f*4+maxBullets*8*4)
	buf = append(buf, SnapshotVersion, byte(a.Players))
	buf = binary.LittleEndian.AppendUint64(buf, a.Tick)
	putf := func(v float64) { buf = binary.LittleEndian.AppendUint64(buf, math.Float64bits(v)) }
	puti := func(v int64) { buf = binary.LittleEndian.AppendUint64(buf, uint64(v)) }
	for i := 0; i < MaxPlayers; i++ {
		putf(a.Ships[i].Pos.X)
		putf(a.Ships[i].Pos.Y)
		putf(a.Ships[i].Vel.X)
		putf(a.Ships[i].Vel.Y)
		puti(int64(a.Score[i]))
		puti(int64(a.Ships[i].Cool))
		if a.Ships[i].Alive {
			buf = append(buf, 1)
		} else {
			buf = append(buf, 0)
		}
	}
	for i := 0; i < maxBullets; i++ {
		putf(a.Bullets[i].Pos.X)
		putf(a.Bullets[i].Pos.Y)
		putf(a.Bullets[i].Vel.X)
		putf(a.Bullets[i].Vel.Y)
		puti(int64(a.Bullets[i].Life))
		buf = append(buf, a.Bullets[i].Owner)
	}
	return buf
}

// Restore loads a snapshot produced by Snapshot.
func (a *Arena) Restore(snap []byte) error {
	if len(snap) < 10 {
		return fmt.Errorf("arena: snapshot too short (%d bytes)", len(snap))
	}
	if snap[0] != SnapshotVersion {
		return fmt.Errorf("arena: snapshot version %d, this build speaks %d", snap[0], SnapshotVersion)
	}
	a.Players = int(snap[1])
	if a.Players < 1 || a.Players > MaxPlayers {
		return fmt.Errorf("arena: snapshot claims %d players", a.Players)
	}
	a.Tick = binary.LittleEndian.Uint64(snap[2:])
	p := 10
	need := func(n int) error {
		if p+n > len(snap) {
			return fmt.Errorf("arena: snapshot truncated at %d", p)
		}
		return nil
	}
	getf := func() (float64, error) {
		if err := need(8); err != nil {
			return 0, err
		}
		v := math.Float64frombits(binary.LittleEndian.Uint64(snap[p:]))
		p += 8
		return v, nil
	}
	geti := func() (int64, error) {
		if err := need(8); err != nil {
			return 0, err
		}
		v := int64(binary.LittleEndian.Uint64(snap[p:]))
		p += 8
		return v, nil
	}
	getb := func() (bool, error) {
		if err := need(1); err != nil {
			return false, err
		}
		v := snap[p] == 1
		p++
		return v, nil
	}
	for i := 0; i < MaxPlayers; i++ {
		s := Ship{}
		var err error
		if s.Pos.X, err = getf(); err != nil {
			return err
		}
		if s.Pos.Y, err = getf(); err != nil {
			return err
		}
		if s.Vel.X, err = getf(); err != nil {
			return err
		}
		if s.Vel.Y, err = getf(); err != nil {
			return err
		}
		sc, err := geti()
		if err != nil {
			return err
		}
		a.Score[i] = int(sc)
		cool, err := geti()
		if err != nil {
			return err
		}
		s.Cool = int(cool)
		if s.Alive, err = getb(); err != nil {
			return err
		}
		a.Ships[i] = s
	}
	for i := 0; i < maxBullets; i++ {
		b := Bullet{}
		var err error
		if b.Pos.X, err = getf(); err != nil {
			return err
		}
		if b.Pos.Y, err = getf(); err != nil {
			return err
		}
		if b.Vel.X, err = getf(); err != nil {
			return err
		}
		if b.Vel.Y, err = getf(); err != nil {
			return err
		}
		life, err := geti()
		if err != nil {
			return err
		}
		b.Life = int(life)
		if err := need(1); err != nil {
			return err
		}
		b.Owner = snap[p]
		p++
		a.Bullets[i] = b
	}
	return nil
}
