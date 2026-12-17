package game

// Movie mode: the 30-second trailer, cut by the game itself.
//
// A trailer made by recording someone playing is a trailer of the worst run they
// had that day. This mode is a director: a fixed timeline that changes room,
// changes fire form, forces the boss to its second phase and ends on the win
// screen, with the player made unkillable so the footage is the whole fight and
// not a death at second nine. Every frame is written as raw RGBA into one file;
// tools/mktrailer.swift turns that into an H.264 mp4, because the repo has no
// video dependency and does not want one.
//
// It is deliberately not a gameplay feature: nothing here is reachable from a
// normal run, nothing here reads a file, and the simulation is still the normal
// simulation — the director only presses buttons and changes rooms.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/core"
)

// movieFrames is 30 seconds at 30 fps, the length the pitch asks for. Thirty and
// not sixty: a trailer is watched on a phone and re-encoded by whatever site it
// lands on, and 900 frames of a 480x270 canvas is small enough to keep in `/tmp`.
const (
	movieFPS    = 30
	movieSecond = 30
)

// movieW, movieH are the canvas. The game's logical canvas is 480x270; the
// encoder upscales it 4x with nearest-neighbour, which is the right filter for
// pixel art and the reason the file stays small.
const (
	movieW = 480
	movieH = 270
)

// movie is the director's state: where the frames go, and which beat we are on.
type movie struct {
	dir    string
	f      *os.File
	frames int
	beat   int
	// stage is the last room the director asked for, so a switch happens once and
	// not every frame of the beat.
	stage int
	bad   bool
	buf   []byte
	done  bool // the cut is complete; the loop stops on the next frame
}

// movieBeat is one cut: when it starts, which room, which fire form, and what the
// director does the moment it begins.
type movieBeat struct {
	at    float64
	arena int
	form  int
	// boss forces the fifth wave early; win ends the run on the victory screen.
	boss bool
	win  bool
}

var movieBeats = []movieBeat{
	{at: 0.0, arena: 0, form: 0},              // the ring, embers
	{at: 7.5, arena: 1, form: 1},              // the hall, fire walls
	{at: 15.0, arena: 2, form: 0},             // the tomb, tight
	{at: 21.5, arena: 0, form: 1, boss: true}, // the ring again, the boss
	{at: 27.5, arena: 0, form: 1, boss: true, win: true},
}

// newMovie opens the frame file. A failure is not fatal: the run continues as a
// normal capture-less session, which is what a person running the flag by hand
// probably wanted anyway.
func newMovie(dir string) *movie {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "ember: movie: %v\n", err)
		return nil
	}
	f, err := os.Create(filepath.Join(dir, "frames.rgba"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "ember: movie: %v\n", err)
		return nil
	}
	return &movie{dir: dir, f: f}
}

// writeFrame appends one frame. The canvas is read back as RGBA, which is what
// the encoder expects; the header is written at Close, when the count is known.
func (m *movie) writeFrame(dst *ebiten.Image) {
	if m == nil || m.bad {
		return
	}
	if m.buf == nil {
		m.buf = make([]byte, movieW*movieH*4)
	}
	dst.ReadPixels(m.buf)
	if _, err := m.f.Write(m.buf); err != nil {
		m.bad = true
		return
	}
	m.frames++
	if m.frames >= movieFPS*movieSecond {
		m.done = true
	}
}

// Close writes the sidecar and flushes. The sidecar is JSON because the encoder
// reads it and a person debugging a bad cut reads it too.
func (m *movie) Close() error {
	if m == nil {
		return nil
	}
	meta := map[string]any{
		"w": movieW, "h": movieH, "fps": movieFPS, "frames": m.frames,
		"pixel": "rgba",
	}
	b, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(m.dir, "frames.json"), b, 0o644); err != nil {
		return err
	}
	fmt.Printf("movie: %d frames -> %s\n", m.frames, m.dir)
	return m.f.Close()
}

// direct advances the cut. It runs before the simulation so a room switch and the
// input for that frame are the same frame.
func (w *World) direct() {
	m := w.movie
	if m == nil {
		return
	}
	// The cut opens on the title card, which is the game's own title screen: two
	// seconds of name while the room is already lit behind it.
	if w.state == stateTitle {
		if w.titleT > 2.2 {
			w.state = statePlay
			w.stateT = 0
			w.clock = 0
		}
		return
	}
	t := w.clock
	beat := -1
	for i := range movieBeats {
		if t >= movieBeats[i].at {
			beat = i
		}
	}
	if beat < 0 || beat == m.beat {
		return
	}
	m.beat = beat
	b := movieBeats[beat]
	if b.arena != w.arenaIdx {
		w.setArena(b.arena)
		w.resetRun()
		w.state = statePlay
		w.clock = t
	}
	w.p.form = b.form
	if b.boss && !w.bossAlive() {
		w.spawnBoss()
		if boss := w.livingBoss(); boss != nil {
			// Straight to phase two: the ash ring is the shot worth having, and a
			// real player takes a minute to get here.
			boss.hp = boss.maxHP / 2
			boss.phase = 2
			boss.snuff = 0.1
			w.dark = true
			for i := range w.braziers {
				w.braziers[i].lit = false
				w.braziers[i].relit = 999
			}
		}
	}
	if b.win {
		w.state = stateWon
		w.stateT = 0
		w.clock = t
	}
}

// bossAlive and livingBoss are the director's two questions about the boss, in
// one place: "is there one" is asked by the timeline, "which one" by the setup.
func (w *World) bossAlive() bool { return w.livingBoss() != nil }

func (w *World) livingBoss() *mob {
	for _, m := range w.mobs {
		if m.kind == kindBoss && !m.dead {
			return m
		}
	}
	return nil
}

// movieInput is the director's hands: walk toward the nearest mob, swing when it
// is close, dash when it is very close, throw fire on a slow beat. It is the
// auto-play with the timers retuned for footage — no wait-and-see, no retreat.
func (w *World) movieInput(dt float64) {
	w.held["move.left"], w.held["move.right"] = false, false
	w.held["move.up"], w.held["move.down"] = false, false
	var target *mob
	best := 1e9
	for _, m := range w.mobs {
		if m.dead {
			continue
		}
		if d := dist(m.pos, w.p.pos); d < best {
			best, target = d, m
		}
	}
	dir := core.Vec2{X: 0, Y: 1}
	if target != nil {
		dir = norm(sub(target.pos, w.p.pos))
	}
	w.p.face = dir
	w.held["move.left"] = dir.X < -0.3
	w.held["move.right"] = dir.X > 0.3
	w.held["move.up"] = dir.Y > 0.3
	w.held["move.down"] = dir.Y < -0.3
	w.held["attack"] = target != nil && best < 2.0
	w.held["dash"] = target != nil && best < 1.0 && mathMod(w.clock, 1.7) < dt*2
	// Fire on a two-second beat: enough patches on the floor to read as a fight,
	// not so many that the room turns into a single orange wash.
	w.held["fire"] = w.p.charges > 0 && mathMod(w.clock, 2.0) < dt
}

func mathMod(a, m float64) float64 {
	for a >= m {
		a -= m
	}
	for a < 0 {
		a += m
	}
	return a
}
