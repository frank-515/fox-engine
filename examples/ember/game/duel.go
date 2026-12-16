package game

// The duel: N bot runs, one window, one report.
//
// This is the part of phase two that a person cannot do by hand. A balance
// question — "is the boss killing 40% of runs?" — needs two hundred runs, and two
// hundred hand-played runs is a week of evenings. The bot plays them at whatever
// speed this machine can simulate, the report says where runs end, and the longest
// run is written out as a replay and then *replayed* to prove the file reproduces
// it. One command, three answers: balance, a demo, and a determinism test.
//
// The loop is deliberately outside the engine's own: a duel has no camera, no
// light map and no drawing that matters, so it steps World.update directly and
// draws a progress page. Sixty ticks a second of game time cost nothing; what
// costs is the picture, and there is no picture.

import (
	"fmt"
	"image/color"
	"io"
	"sort"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/i18n"
	"github.com/frank-515/fox-engine/pkg/replay"
)

// DuelConfig is what a duel run needs.
type DuelConfig struct {
	// Matches is how many runs to play. Each one gets its own seed.
	Matches int
	// Seed is the first seed; match i uses Seed+i, so a duel is reproducible.
	Seed uint64
	// Limit is the wall-clock limit per match in game seconds.
	Limit float64
	// SaveBest writes the longest run as a replay file.
	SaveBest bool
	// Out is where the report goes. Nil means "do not print".
	Out io.Writer
}

// MatchResult is one finished run.
type MatchResult struct {
	Seed    uint64
	Seconds float64
	Wave    int
	Kills   int
	Won     bool
	Mods    string
	replay  *replay.Replay
}

// duelGame is the ebiten.Game that wraps the report: it exists so the batch has a
// graphics context (textures were created at NewWorld) and somewhere to draw its
// progress.
type duelGame struct {
	w     *World
	cfg   DuelConfig
	seeds []uint64
	idx   int
	steps int

	cur     *MatchResult
	results []MatchResult

	// trace is the per-tick state hash of the current match, kept for the best
	// run only: the duel report can say "desynced at tick 60", and a trace can say
	// "diverged at tick 7", which is the difference between a mystery and a bug.
	trace     []uint64
	bestTrace []uint64

	// best is the longest run, kept for the determinism proof at the end.
	best       *MatchResult
	verifyNote string
	printed    bool
	done       bool
}

// RunDuel opens a small window, plays cfg.Matches bot runs and prints the report.
func RunDuel(opts Options, cfg DuelConfig) error {
	if cfg.Matches <= 0 {
		return fmt.Errorf("ember: duel needs at least one match")
	}
	if cfg.Limit <= 0 {
		cfg.Limit = 300
	}
	opts.Bot = true
	opts.Record = true
	opts.Deterministic = true
	opts.Devices = false
	w, err := NewWorld(opts)
	if err != nil {
		return err
	}
	defer w.Close()
	w.skipLights = true

	d := &duelGame{w: w, cfg: cfg}
	for i := 0; i < cfg.Matches; i++ {
		d.seeds = append(d.seeds, cfg.Seed+uint64(i))
	}
	return ebiten.RunGame(d)
}

func (d *duelGame) begin() {
	seed := d.seeds[d.idx]
	d.w.StartMatch(seed)
	d.cur = &MatchResult{Seed: seed, Mods: modIDs(d.w.mods)}
	d.steps = 0
	d.trace = nil
}

// close records the finished match and moves on.
func (d *duelGame) close(won bool) {
	w := d.w
	d.cur.Seconds = w.clock
	d.cur.Wave = w.wave + 1
	d.cur.Kills = w.kills
	d.cur.Won = won
	if w.rec != nil {
		d.cur.replay = w.rec.Replay()
	}
	d.results = append(d.results, *d.cur)
	if d.best == nil || d.cur.Seconds > d.best.Seconds {
		best := *d.cur
		d.best = &best
		d.bestTrace = d.trace
	}
	d.trace = nil
	d.cur = nil
	d.idx++
}

func (d *duelGame) tick() {
	w := d.w
	w.update(1.0 / 60.0)
	d.steps++
	d.trace = append(d.trace, w.Checksum())
	switch {
	case w.state == stateWon:
		d.close(true)
	case w.state == stateDead:
		d.close(false)
	case w.clock >= d.cfg.Limit:
		d.close(false)
	}
}

func (d *duelGame) Update() error {
	if d.done {
		return ebiten.Termination
	}
	deadline := time.Now().Add(12 * time.Millisecond)
	for time.Now().Before(deadline) {
		if d.idx >= len(d.seeds) && d.cur == nil {
			break
		}
		if d.cur == nil {
			d.begin()
		}
		d.tick()
	}
	if d.idx >= len(d.seeds) && d.cur == nil {
		d.finish()
		d.done = true
	}
	return nil
}

// finish verifies the best replay by playing it back, then prints the report.
// The verification is the point: a duel whose best run cannot be replayed is a
// duel of a game that is not deterministic, and every number in the report is
// then a number about this machine's luck.
func (d *duelGame) finish() {
	if d.best != nil && d.best.replay != nil {
		r := d.best.replay
		d.w.opts.Record = false
		d.w.StartPlayback(r)
		firstBad := 0
		for i := 0; i < r.Len(); i++ {
			d.w.update(1.0 / 60.0)
			if i < len(d.bestTrace) && d.bestTrace[i] != d.w.Checksum() {
				firstBad = i + 1
				break
			}
			if d.w.rpDone {
				break
			}
		}
		if firstBad > 0 {
			d.verifyNote = fmt.Sprintf("DIVERGED at tick %d", firstBad)
			d.w.desyncs++
		} else if d.w.desyncs > 0 {
			d.verifyNote = d.w.lastDesync
		} else if path, err := SaveReplay(r); err == nil {
			d.verifyNote = path
		} else {
			d.verifyNote = err.Error()
		}
	}
	if d.cfg.Out != nil {
		d.print()
	}
	d.printed = true
}

func (d *duelGame) print() {
	out := d.cfg.Out
	if d.best != nil {
		b := d.best
		fmt.Fprintf(out, "best: seed %d, %.1f s, wave %d, %d kills%s\n",
			b.Seed, b.Seconds, b.Wave, b.Kills, wonSuffix(b.Won))
		if d.verifyNote != "" {
			if d.w.desyncs > 0 {
				fmt.Fprintf(out, "replay: DESYNC — %s\n", d.verifyNote)
			} else {
				fmt.Fprintf(out, "replay: verified %d ticks, wrote %s\n", b.replay.Len(), d.verifyNote)
			}
		}
	}

	var secs []float64
	wins, atBoss := 0, 0
	byWave := map[int]int{}
	for _, r := range d.results {
		secs = append(secs, r.Seconds)
		if r.Won {
			wins++
		}
		if r.Wave >= len(waves) {
			atBoss++
		}
		byWave[r.Wave]++
	}
	sort.Float64s(secs)
	fmt.Fprintf(out, "matches: %d  won: %d  reached boss: %d\n", len(secs), wins, atBoss)
	if len(secs) > 0 {
		fmt.Fprintf(out, "survived s: min %.1f  median %.1f  max %.1f  mean %.1f\n",
			secs[0], secs[len(secs)/2], secs[len(secs)-1], mean(secs))
	}
	var order []int
	for k := range byWave {
		order = append(order, k)
	}
	sort.Ints(order)
	fmt.Fprintf(out, "ended at wave:")
	for _, k := range order {
		fmt.Fprintf(out, "  w%d=%d", k, byWave[k])
	}
	fmt.Fprintln(out)
	fmt.Fprintf(out, "modifier spread:\n")
	seen := map[string]int{}
	for _, r := range d.results {
		seen[r.Mods]++
	}
	var keys []string
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(out, "  %-34s %d\n", k, seen[k])
	}
}

func wonSuffix(won bool) string {
	if won {
		return " (won)"
	}
	return ""
}

func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v))
}

// Layout is the duel window: the same logical canvas as the game, because the
// font is sized for it.
func (d *duelGame) Layout(int, int) (int, int) { return viewW, viewH }

func (d *duelGame) Draw(dst *ebiten.Image) {
	dst.Fill(color.RGBA{10, 9, 12, 255})
	face := d.w.face
	face.DrawCentered(dst, i18n.T("ember.duel.title"), viewW/2, 34, color.RGBA{255, 214, 150, 255})
	face.DrawCentered(dst, fmt.Sprintf("%d / %d", len(d.results), len(d.seeds)), viewW/2, 96,
		color.RGBA{232, 226, 214, 255})

	if d.cur != nil {
		face.DrawCentered(dst, fmt.Sprintf("seed %d · %.0f s · wave %d", d.cur.Seed, d.w.clock, d.w.wave+1),
			viewW/2, 120, color.RGBA{168, 158, 148, 255})
	}

	// The last five results, newest first: enough to see a trend without a table.
	for i := 0; i < 5 && i < len(d.results); i++ {
		r := d.results[len(d.results)-1-i]
		face.DrawCentered(dst, fmt.Sprintf("%.0f s   wave %d   %d kills%s",
			r.Seconds, r.Wave, r.Kills, wonSuffix(r.Won)),
			viewW/2, 150+float64(i)*14, color.RGBA{140, 132, 124, 255})
	}

	if d.printed {
		face.DrawCentered(dst, i18n.T("ember.duel.done"), viewW/2, viewH-30,
			color.RGBA{255, 226, 186, 255})
	}
}
