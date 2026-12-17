package game

// Input drivers: one place that fills the action map every frame.
//
// The simulation reads `w.held` and nothing else, so "who is playing" is a
// swappable part: the keyboard, the auto-play used by captures, the bot used by
// the duel, or a file. Everything downstream — pressed edges, the replay
// recorder, the checksum — sees the same map and cannot tell the difference.
// That is why a recorded bot run and a replayed bot run agree bit for bit.

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/frank-515/fox-engine/pkg/appdir"
	"github.com/frank-515/fox-engine/pkg/replay"
)

// Command bits. The order is the file format: appending is safe, reordering
// silently rewrites every replay on disk.
const (
	bitUp uint32 = 1 << iota
	bitDown
	bitLeft
	bitRight
	bitAttack
	bitDash
	bitFire
	bitForm
	bitStart
)

// bitNames maps a bit to the action name the bindings table and the headless
// protocol use. len(bitNames) is the mask's width.
var bitNames = []struct {
	bit  uint32
	name string
}{
	{bitUp, "move.up"},
	{bitDown, "move.down"},
	{bitLeft, "move.left"},
	{bitRight, "move.right"},
	{bitAttack, actAttack},
	{bitDash, actDash},
	{bitFire, actFire},
	{bitForm, actForm},
	{bitStart, "start"},
}

// heldMask reads the action map as one integer, which is what a replay stores.
func heldMask(w *World) uint32 {
	var m uint32
	for _, b := range bitNames {
		if w.held[b.name] {
			m |= b.bit
		}
	}
	return m
}

// setMask writes a mask back into the action map. Every known action is written,
// including the zeroes: a replay frame must not inherit a held key from the frame
// before it.
func (w *World) setMask(m uint32) {
	for _, b := range bitNames {
		w.held[b.name] = m&b.bit != 0
	}
}

// driver fills w.held for one frame.
type driver interface {
	Pump(w *World, dt float64)
}

// deviceDriver is the real player: keyboard, pad, and the saved bindings.
type deviceDriver struct{}

func (deviceDriver) Pump(w *World, _ float64) {
	if w.opts.Devices {
		w.readDevices()
		return
	}
	// Headless without a replay or a bot: the protocol writes w.held itself
	// through SetAction, so there is nothing to pump.
}

// autoDriver is the capture/soak player: it never stops, so a screenshot run is
// a real fight.
type autoDriver struct{}

func (autoDriver) Pump(w *World, dt float64) { w.autoPlay(dt) }

// botDriver is the duel player. State lives in the driver, not the world: a
// replay must not depend on how long the bot has been thinking.
type botDriver struct{ b botBrain }

func (d *botDriver) Pump(w *World, dt float64) { w.botThink(&d.b, dt) }

// replayDriver feeds a recorded mask, one tick at a time, and stops at the end.
type replayDriver struct{ p *replay.Player }

func (d *replayDriver) Pump(w *World, _ float64) {
	m, ok := d.p.Next()
	if !ok {
		w.rpDone = true
		w.setMask(0)
		return
	}
	w.setMask(m)
}

// startRecording begins a recording for the current seed and modifiers.
func (w *World) startRecording() {
	w.rec = replay.NewRecorder("ember", w.seed, 60, 60)
	w.rec.SetMeta("mods", modIDs(w.mods))
	// The room is part of the run: a replay that only recorded the seed would play
	// a Hall run back inside the Ring and diverge on the first wall.
	w.rec.SetMeta("arena", strconv.Itoa(w.arenaIdx))
	if w.opts.Daily != "" {
		w.rec.SetMeta("daily", w.opts.Daily)
	}
	w.recSaved = false
}

// RecordTick is called once per simulated frame with the mask that drove it. The
// checksum is taken at the top of the tick, before the simulation runs, so the
// file's hash for tick N is "the state tick N started from" — the same moment a
// playback can compare against.
func (w *World) RecordTick(mask uint32) {
	if w.rec == nil {
		return
	}
	w.rec.Frame(mask, w.Checksum)
}

// finishRun saves the recording once, when a run stops being playable.
func (w *World) finishRun(result string) {
	// The book is written first and unconditionally: whether this run was
	// recorded is a different question from whether it counted.
	if w.opts.tracksRecords() && !w.noted {
		w.noted = true
		w.noteResult(result)
	}
	if w.rec == nil || w.recSaved {
		return
	}
	w.recSaved = true
	r := w.rec.Replay()
	r.SetMeta("result", result)
	r.SetMeta("clock", fmt.Sprintf("%.2f", w.clock))
	r.SetMeta("kills", fmt.Sprintf("%d", w.kills))
	r.SetMeta("wave", fmt.Sprintf("%d", w.wave+1))
	path, err := SaveReplay(r)
	if err != nil {
		log.Printf("ember: replay: %v", err)
		return
	}
	w.lastReplay = path
}

// ReplayDir is where runs are written: an explicit FOX_REPLAY_DIR (tests, a
// tool), otherwise the per-user support directory. Never the working directory:
// a double-clicked build has cwd "/".
func ReplayDir() (string, error) {
	if d := os.Getenv("FOX_REPLAY_DIR"); d != "" {
		return d, os.MkdirAll(d, 0o755)
	}
	root, err := appdir.Support("Fox")
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "ember", "replays")
	return dir, os.MkdirAll(dir, 0o755)
}

// KeepReplays is how many files the directory holds before the oldest go. A
// replay is a hundred kilobytes of "how did that run go"; a thousand of them is
// a disk problem nobody asked for.
const KeepReplays = 24

// SaveReplay writes a recording under a name that sorts by date and says what
// happened, then trims the directory.
func SaveReplay(r *replay.Replay) (string, error) {
	dir, err := ReplayDir()
	if err != nil {
		return "", err
	}
	blob, err := r.Encode()
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s_%s_seed%d.foxrep",
		time.Now().Format("2006-01-02_150405"), r.MetaValue("result"), r.Seed)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, blob, 0o644); err != nil {
		return "", err
	}
	trimReplays(dir)
	return path, nil
}

// LoadReplay reads a file, and says which modifiers it used.
func LoadReplay(path string) (*replay.Replay, []mod, error) {
	blob, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	r, err := replay.Decode(blob)
	if err != nil {
		return nil, nil, err
	}
	mods, unknown := modsByID(r.MetaValue("mods"))
	if len(unknown) > 0 {
		log.Printf("ember: replay %s: unknown modifiers %v (this build plays without them)",
			filepath.Base(path), unknown)
	}
	return r, mods, nil
}

// ListReplays returns the newest-first replay paths in the replay directory.
func ListReplays() ([]string, error) {
	dir, err := ReplayDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".foxrep") {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out, nil
}

// trimReplays deletes the oldest files beyond KeepReplays. Name order is time
// order because SaveReplay prefixes the timestamp.
func trimReplays(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".foxrep") {
			names = append(names, e.Name())
		}
	}
	if len(names) <= KeepReplays {
		return
	}
	sort.Strings(names)
	for _, n := range names[:len(names)-KeepReplays] {
		os.Remove(filepath.Join(dir, n))
	}
}
