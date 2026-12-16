package game

// The animation bridge: what a tool, the F3 panel and a hot-reloaded file see.
//
// Everything here is deliberately thin. The machine owns the state; this translates
// it into the two shapes the outside world speaks — the headless snapshot (JSON,
// for cmd/fox-headless and the MCP tool) and the plain lines the debug panel draws.

import (
	"os"
	"strings"

	"github.com/frank-515/fox-engine/pkg/anim"
)

// defaultFSMPath is where a live-edited definition is looked for, relative to the
// repository root. The file is optional: captures and players run the built-in
// table, and only a developer with the repository checked out gets hot reload.
const defaultFSMPath = "examples/platformer/assets/anim/player.fsm.json"

// fsmPathFromEnv is FOX_FSM, or the default path. An empty value disables the
// watch entirely, which is what a capture wants: no filesystem noise and no
// chance of a stale file changing a baseline.
func fsmPathFromEnv() string {
	if v, ok := os.LookupEnv("FOX_FSM"); ok {
		return v
	}
	return defaultFSMPath
}

// openFSM loads the definition at path and starts watching it. A missing file is
// not an error: the built-in machine keeps running and nothing is shown.
func (g *game) openFSM(path string) {
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	f, err := anim.LoadFSM(data)
	if err != nil {
		g.fsmErr = err.Error()
		return
	}
	if err := g.machine.Reload(f); err != nil {
		g.fsmErr = err.Error()
		return
	}
	g.fsmPath = path
	w, err := watchFSM(path)
	if err != nil {
		g.fsmErr = "fsm: watch: " + err.Error()
		return
	}
	g.fsmWatch = w
}

// drainFSM applies the newest reloaded definition, if one is waiting. Called once
// per update, on the game's thread: the machine is single-threaded by contract and
// a save arriving mid-jump must land between frames, not inside one.
func (g *game) drainFSM() {
	if g.fsmWatch == nil {
		return
	}
	select {
	case r := <-g.fsmWatch.Events():
		if r.err != nil {
			g.fsmErr = "fsm: " + r.err.Error()
			return
		}
		f, err := anim.LoadFSM(r.data)
		if err != nil {
			// Keep running the last good definition. A half-written save is the
			// normal case here, not an exceptional one.
			g.fsmErr = err.Error()
			return
		}
		if err := g.machine.Reload(f); err != nil {
			g.fsmErr = err.Error()
			return
		}
		g.fsmErr = ""
	default:
	}
}

// debugAnim is the F3 block: the state, its parameters, what is blending, the
// last arrows, and the file being watched with its last error.
func (g *game) debugAnim() []string {
	if g.machine == nil {
		return nil
	}
	lines := g.machine.DebugLines()
	if g.fsmPath != "" {
		lines = append(lines, "fsm "+g.fsmPath)
	}
	if g.fsmErr != "" {
		lines = append(lines, "fsm ! "+oneLine(g.fsmErr, 120))
	}
	return lines
}

// oneLine flattens a multi-line error so the panel's fixed height holds: a JSON
// parse error is one long line with a byte offset, and the panel shows one line.
func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > max {
		s = s[:max] + "…"
	}
	return s
}

// Anim is the machine as the headless protocol reports it.
func (w *World) Anim() *anim.Snapshot {
	if w == nil || w.g == nil || w.g.machine == nil {
		return nil
	}
	s := w.g.machine.Snapshot()
	if w.g.fsmErr != "" {
		s.Nodes = append(s.Nodes, "! "+oneLine(w.g.fsmErr, 100))
	}
	return s
}

// AnimSetParam writes one parameter by name. It is the whole write surface: a
// harness reproduces a bug by setting a fact and stepping, and everything else it
// might want to know is in the snapshot.
func (w *World) AnimSetParam(name, value string) error {
	if w == nil || w.g == nil || w.g.machine == nil {
		return errNoMachine
	}
	return w.g.machine.SetParam(name, value)
}

type constErr string

func (e constErr) Error() string { return string(e) }

const errNoMachine = constErr("platformer: no animation state machine")
