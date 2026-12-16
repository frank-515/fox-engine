// Package headless runs a Fox world with no player: a harness steps it, injects
// input, reads the state and grabs the frame.
//
// The package is the contract half of headless mode. It knows nothing about
// windows, processes or Ebiten loops — a World is anything that can be stepped
// and observed, and Serve speaks a line protocol over any io.ReadWriter. That is
// what lets the same code serve three callers: cmd/fox-headless (a real invisible
// window), the MCP server (a child process) and a unit test (a fake world, no
// graphics at all).
//
// Protocol, one JSON object per line, request then reply:
//
//	{"id":1,"cmd":"step","n":60}
//	{"id":1,"ok":true,"frame":60,"steps":60,"ran":60,"ms":3.4}
//
// The full command table is docs/HEADLESS.md; the field names here are the
// contract, so they are documented next to the structs rather than repeated.
package headless

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/anim"
	"github.com/frank-515/fox-engine/pkg/edit"
	"github.com/frank-515/fox-engine/pkg/meminfo"
)

// Sized worlds can state their logical screen size, which lets hello and ping
// answer "how big is a frame" without the cost of drawing one.
type Sized interface {
	Size() (int, int)
}

// Sprite is one entry of a frame's draw list.
//
// It mirrors pkg/render's SpriteInfo deliberately instead of importing it: engine
// subsystems do not import each other (internal/archtest), and a headless host
// should not drag the renderer in just to describe a rectangle. The JSON field
// names are the contract, so a tool reads both identically.
type Sprite struct {
	// Order is the draw index: 0 was painted first.
	Order  int        `json:"order"`
	Name   string     `json:"name"`
	Layer  int        `json:"layer"`
	SortY  float64    `json:"sortY"`
	Pos    [2]float64 `json:"pos"`
	Bounds [4]float64 `json:"bounds"`
	Screen [4]float64 `json:"screen"`
	Culled bool       `json:"culled"`
}

// World is the thing being tested: one game, driven by hand.
type World interface {
	// Name identifies the game in "hello" and in error messages.
	Name() string
	// Step advances one whole frame and returns how many fixed steps ran.
	// dt <= 0 means "one fixed step".
	Step(dt float64) (int, error)
	// Snapshot returns the frame's scene (camera, renderer counters, game
	// state) as JSON-able data. The demo decides the fields; the headless layer
	// only promises to pass them through.
	Snapshot() (any, error)
	// Sprites is the last frame's draw list, for "what is on screen".
	Sprites() []Sprite
	// Frame returns the logical canvas of the last drawn frame.
	Frame() (*ebiten.Image, error)
	// SetAction presses or releases one named action, as the keyboard would.
	SetAction(name string, down bool) error
	// Actions lists the action names this world accepts.
	Actions() []string
	// Reset returns to the state the world started in.
	Reset() error
}

// Overlay is a world with a developer panel a tool can drive without a
// keyboard. F1 and F3 exist so a person can look; the same two switches exist
// here so a harness can look, and read the panel as text instead of OCR-ing a
// screenshot.
type Overlay interface {
	// OverlayState is (visible, details).
	OverlayState() (visible, details bool)
	// SetOverlay sets both switches in absolute terms.
	SetOverlay(visible, details bool) error
	// OverlayLines is what the panel is showing.
	OverlayLines() []string
}

// Request is one command line.
type Request struct {
	// ID is echoed back so a client can match replies. Optional.
	ID int `json:"id,omitempty"`
	// Cmd is the verb: hello, ping, step, input, press, hold, state, sprites,
	// frame, actions, reset, quit.
	Cmd string `json:"cmd"`
	// N is the frame count for step and hold. Default 1 (step) or 0 (hold).
	N int `json:"n,omitempty"`
	// DT is the frame delta for step. 0 means one fixed step.
	DT float64 `json:"dt,omitempty"`
	// Action names an input action for input, press and hold.
	Action string `json:"action,omitempty"`
	// Down is the state for input; nil means "not given" (an error).
	Down *bool `json:"down,omitempty"`
	// Path is the output file or directory for frame and shot, and the reference
	// PNG for diff.
	Path string `json:"path,omitempty"`
	// Limit caps the list length for sprites (0 = all).
	Limit int `json:"limit,omitempty"`
	// X is the canvas x for pick.
	X float64 `json:"x,omitempty"`
	// Y is the canvas y for pick. Declared separately: a grouped
	// "X, Y float64 `json:"x"`" would give both fields the same JSON name and
	// encoding/json would silently drop the pair.
	Y float64 `json:"y,omitempty"`
	// X2 and Y2 are the release point for drag, the end of the gesture.
	X2 float64 `json:"x2,omitempty"`
	Y2 float64 `json:"y2,omitempty"`
	// Path makes mem write a heap profile (implies a collection first). Same field
	// the frame commands use for their output file.
	// GC makes mem collect before reading (default false: the reading then
	// includes garbage the collector has not reached, which is what a player's
	// machine looks like).
	GC bool `json:"gc,omitempty"`
	// Text is what to type for the type command: a string, not a key name, so
	// Chinese and emoji arrive as themselves instead of after five round trips
	// through a key table.
	Text string `json:"text,omitempty"`
	// DY is the wheel delta for scroll, in rows: positive scrolls down.
	DY float64 `json:"dy,omitempty"`
	// Target names what to talk to for the talk command: an actor name, or empty
	// for "whatever is in reach".
	Target string `json:"target,omitempty"`
	// Index is the choice number for the choose command.
	Index int `json:"index,omitempty"`
	// Clip crops and magnifies the written frame (frame, shot). Optional.
	Clip *Clip `json:"clip,omitempty"`
	// Script is a tape of step/press/hold/input operations run by shot, in order,
	// before the frame is taken. It exists so "jump, wait 6 frames, look" is one
	// call with one timing rule instead of three round trips that can drift.
	Script []Request `json:"script,omitempty"`
	// Out is the diff image path for diff. Optional.
	Out string `json:"out,omitempty"`
	// Key names a live field ("world/player/x") or an object ("world/player") for
	// the inspect family. Value is the new value for set, and the action name for
	// call; Arg is that action's argument.
	Key   string `json:"key,omitempty"`
	Value string `json:"value,omitempty"`
	Arg   string `json:"arg,omitempty"`
	// Visible and Details are the overlay switches. nil means "leave it alone",
	// which is what makes {"cmd":"overlay"} a read.
	Visible *bool `json:"visible,omitempty"`
	Details *bool `json:"details,omitempty"`
}

// Reply is one answer line. OK=false carries Error and nothing else matters.
type Reply struct {
	ID    int    `json:"id"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`

	// Game and Frame/Steps appear on every reply, so a client that lost count
	// can resynchronise from any answer.
	Game  string `json:"game,omitempty"`
	Frame int    `json:"frame,omitempty"`
	Steps int    `json:"steps,omitempty"`

	// Ran is the fixed steps this command executed.
	Ran int `json:"ran,omitempty"`
	// MS is how long the command took.
	MS float64 `json:"ms,omitempty"`

	// State is the scene snapshot (state, hello).
	State any `json:"state,omitempty"`
	// Sprites is the draw list (sprites).
	Sprites []Sprite `json:"sprites,omitempty"`
	// Count is len(Sprites) before Limit, so truncation is visible.
	Count int `json:"count,omitempty"`
	// Hierarchy is the frame as layers and ordered nodes (hierarchy).
	Hierarchy *Hierarchy `json:"hierarchy,omitempty"`
	// Hits are the nodes under the picked point, topmost first (pick).
	Hits []Node `json:"hits,omitempty"`
	// UI is the widget list in draw order (ui).
	UI []UINode `json:"ui,omitempty"`
	// Hit names the widget a click landed on, empty when it hit nothing (click).
	Hit string `json:"hit,omitempty"`
	// HitValue is that widget's value after the click: "on", "80%", "English".
	HitValue string `json:"hitValue,omitempty"`
	// Focused names the widget the keyboard is on, after any UI command.
	Focused string `json:"focused,omitempty"`
	// Diff is how the canvas differs from a reference PNG (diff).
	Diff *Diff `json:"diff,omitempty"`
	// Dialogue is the conversation state (talk, advance, choose).
	Dialogue *DialogueState `json:"dialogue,omitempty"`
	// Anim is the animation state machine's state (anim).
	Anim *anim.Snapshot `json:"anim,omitempty"`
	// Mem is the runtime's memory reading (mem): what F3's [mem] block shows,
	// plus every number behind it.
	Mem *meminfo.Snapshot `json:"mem,omitempty"`
	// Overlay is the debug panel as lines, and its two switches (overlay).
	Overlay       []string `json:"overlay,omitempty"`
	OverlayShown  bool     `json:"overlayShown"`
	OverlayDetail bool     `json:"overlayDetail"`
	// Commands lists the accepted verbs (hello).
	Commands []string `json:"commands,omitempty"`
	// Actions lists the accepted input names (hello, actions).
	Actions []string `json:"actions,omitempty"`

	// Tree is the inspector's object list (inspect), Field is the value a get/set/
	// call produced, Undone is the path the last undo restored.
	Tree      any      `json:"tree,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Field     any      `json:"field,omitempty"`
	Undone    string   `json:"undone,omitempty"`
	UndoneOK  bool     `json:"undoneOk,omitempty"`
	UndoDepth int      `json:"undoDepth,omitempty"`

	// Docs and Doc are the editable-document set and the one this reply is about;
	// Path is the document path a get/set/edit addressed, Text the document's JSON
	// (edit arg=json).
	Docs []edit.Info `json:"docs,omitempty"`
	Doc  *edit.Info  `json:"doc,omitempty"`
	Path string      `json:"path,omitempty"`
	Text string      `json:"text,omitempty"`

	// FramePath, Width, Height, Bytes and Hash describe a written frame.
	FramePath string `json:"framePath,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	Hash      string `json:"hash,omitempty"`
}

// Commands is the accepted verb list, in documentation order.
var Commands = []string{
	"hello", "ping", "step", "input", "press", "hold", "state", "sprites",
	"hierarchy", "pick", "shot", "diff", "frame", "actions", "reset", "quit",
	"ui", "click", "hover", "drag", "scroll", "type", "overlay", "mem",
	"inspect", "get", "set", "call", "undo", "edit",
	"talk", "advance", "choose",
	"anim",
}

// Session owns a world and serves commands against it. It is not safe for
// concurrent use: the host serialises commands (it runs them inside its frame
// callback), which is also what keeps a step and a frame grab ordered.
type Session struct {
	World World
	// MaxStep caps one step/hold command so a typo cannot lock the host for a
	// minute. 0 means DefaultMaxStep.
	MaxStep int
	// WindowScale is the window multiplier the host opened, written into
	// scene.json so the numbers next to a picture say how big it was shown.
	// 0 means "not known"; the scene file then says scale 0 rather than guessing.
	WindowScale int
	// Logf, if set, receives one line per command.
	Logf func(format string, args ...any)

	// OnFail, if set, is called with the error behind every failed command, before
	// the reply is written. The reply carries only the error's text (it is JSON),
	// so this is the one place a host can still see the error itself — including
	// a recovered panic, whose stack would otherwise be lost by the time a human
	// reads "panic: runtime error".
	OnFail func(req Request, err error)

	// pending holds taps queued by "press" that the next step has not consumed
	// yet. A tap cannot be delivered between two samples of a polling input map:
	// down and up in the same instant is invisible, which is why a press must
	// own a frame.
	pending []string
}

// DefaultMaxStep is generous on purpose: a 60s run at 60fps is 3600 frames and
// the platformer steps ~2000/frame/s.
const DefaultMaxStep = 200000

// Serve reads commands from r and writes replies to w until EOF, "quit", or a
// write error.
//
// It reads whole lines rather than streaming through json.Decoder: a decoder that
// has hit a syntax error can keep returning that same error without consuming
// input, and a command loop must always make progress — one bad line, one error
// reply, next line.
func (s *Session) Serve(r io.Reader, w io.Writer) error {
	in := bufio.NewReaderSize(r, 1<<16)
	out := bufio.NewWriterSize(w, 1<<16)

	for {
		line, readErr := in.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			var req Request
			if err := json.Unmarshal(line, &req); err != nil {
				if werr := writeReply(out, Reply{OK: false, Error: "bad request: " + err.Error()}); werr != nil {
					return werr
				}
			} else {
				rep, quit := s.handle(req)
				if err := writeReply(out, rep); err != nil {
					return err
				}
				if quit {
					return nil
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

// Do runs one command and returns its reply. The second result means "stop
// serving".
//
// Serve is the loop; Do is the unit. A host with its own main loop (Ebiten's
// frame callback) drives commands through Do instead of handing its stdin to
// Serve, so world mutations and frame grabs stay on one thread.
func (s *Session) Do(req Request) (Reply, bool) { return s.handle(req) }

func writeReply(w *bufio.Writer, rep Reply) error {
	data, err := json.Marshal(rep)
	if err != nil {
		data = []byte(`{"ok":false,"error":"reply is not encodable"}`)
	}
	if _, err := w.Write(append(data, '\n')); err != nil {
		return err
	}
	return w.Flush()
}

// handle runs one command. The second result means "stop serving".
//
// The results are named so the recover below can replace them: with unnamed
// results the return values are already copied out by the time a deferred
// function runs, and a recovered panic would silently become an empty reply.
func (s *Session) handle(req Request) (rep Reply, quit bool) {
	start := time.Now()
	rep = Reply{ID: req.ID}

	defer func() {
		// A panic inside a world (a nil sprite, a closed image) must come back
		// as a failed command, not as a dead host: the whole point of driving a
		// game from a test harness is that the harness survives it.
		if p := recover(); p != nil {
			err := fmt.Errorf("panic: %v", p)
			s.notify(req, err)
			rep = s.decorate(Reply{ID: req.ID, OK: false, Error: err.Error()})
		}
	}()

	if s.World != nil {
		rep.Game = s.World.Name()
	}
	if s.Logf != nil {
		s.Logf("headless: %s %+v", req.Cmd, req)
	}

	switch req.Cmd {
	case "hello", "ping":
		rep.OK = true
		rep.Commands = Commands
		if s.World != nil {
			rep.Actions = s.World.Actions()
			if req.Cmd == "hello" {
				state, err := s.World.Snapshot()
				if err != nil {
					return s.fail(req, err), false
				}
				rep.State = state
			}
		}

	case "step":
		n := req.N
		if n <= 0 {
			n = 1
		}
		if max := s.maxStep(); n > max {
			return s.fail(req, fmt.Errorf("step %d exceeds MaxStep %d", n, max)), false
		}
		ran, err := s.runSteps(n, req.DT)
		if err != nil {
			return s.fail(req, err), false
		}
		rep.Ran = ran
		rep.OK = true

	case "input":
		if req.Down == nil {
			return s.fail(req, errors.New("input needs \"down\": true or false")), false
		}
		if err := s.World.SetAction(req.Action, *req.Down); err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true

	case "press":
		if req.Action == "" {
			return s.fail(req, errors.New("press needs \"action\"")), false
		}
		// Queue it: the next step presses it for its first frame and releases it
		// after, so "press jump; step 20" jumps on the frame the player would.
		s.pending = append(s.pending, req.Action)
		rep.OK = true

	case "hold":
		n := req.N
		if n <= 0 {
			n = 1
		}
		if max := s.maxStep(); n > max {
			return s.fail(req, fmt.Errorf("hold %d exceeds MaxStep %d", n, max)), false
		}
		if err := s.World.SetAction(req.Action, true); err != nil {
			return s.fail(req, err), false
		}
		ran, err := s.runSteps(n, req.DT)
		rep.Ran = ran
		if err != nil {
			// Release even if a step failed: half a press is a stuck key.
			_ = s.World.SetAction(req.Action, false)
			return s.fail(req, err), false
		}
		// Release even if a step failed: half a press is a stuck key.
		if err := s.World.SetAction(req.Action, false); err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true

	case "state":
		state, err := s.World.Snapshot()
		if err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.State = state

	case "anim":
		return s.handleAnim(req, &rep)

	case "mem":
		// A forced collection first, when asked: a soak wants "live objects", not
		// "objects the GC has not got to yet". It costs ~10 ms and is never the
		// default, because a debug command that changes the frame it measures is
		// a command a tool cannot trust.
		if req.GC || req.Path != "" {
			runtime.GC()
		}
		// A number answers "how much"; a profile answers "of what". The path is the
		// only way to find out why a demo's steady state is 185 MB, and it is one
		// line here against re-running the whole thing under a profiler that cannot
		// drive the game.
		if req.Path != "" {
			f, err := os.Create(req.Path)
			if err != nil {
				return s.fail(req, err), false
			}
			err = pprof.WriteHeapProfile(f)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return s.fail(req, err), false
			}
		}
		m := meminfo.Read()
		rep.Mem = &m
		rep.OK = true

	case "overlay":
		ov, ok := As[Overlay](s.World)
		if !ok {
			return s.fail(req, fmt.Errorf("%s has no debug overlay", s.World.Name())), false
		}
		visible, details := ov.OverlayState()
		if req.Visible != nil || req.Details != nil {
			if req.Visible != nil {
				visible = *req.Visible
			}
			if req.Details != nil {
				details = *req.Details
			}
			if err := ov.SetOverlay(visible, details); err != nil {
				return s.fail(req, err), false
			}
			// Draw the frame the change belongs to, so the lines below describe
			// the panel as asked for — not as it was one frame ago.
			if _, err := s.World.Step(0); err != nil {
				return s.fail(req, err), false
			}
		}
		rep.OK = true
		rep.OverlayShown, rep.OverlayDetail = visible, details
		rep.Overlay = ov.OverlayLines()

	case "sprites":
		all := s.World.Sprites()
		rep.Count = len(all)
		if req.Limit > 0 && len(all) > req.Limit {
			all = all[:req.Limit]
		}
		rep.OK = true
		rep.Sprites = all

	case "hierarchy":
		h, err := s.hierarchy()
		if err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.Hierarchy = &h
		rep.Count = len(h.Nodes)

	case "talk", "advance", "choose":
		d, err := s.dialogue()
		if err != nil {
			return s.fail(req, err), false
		}
		// A conversation command is often the first thing a client sends, and a
		// world initialises on its first step: take one, so "talk" on a fresh
		// session talks instead of reporting that no dialogue is loaded.
		if _, err := s.World.Step(1); err != nil {
			return s.fail(req, err), false
		}
		switch req.Cmd {
		case "talk":
			err = d.DialogueTalk(req.Target)
		case "advance":
			err = d.DialogueAdvance()
		case "choose":
			err = d.DialogueChoose(req.Index)
		}
		if err != nil {
			return s.fail(req, err), false
		}
		st, err := s.dialogueState()
		if err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.Dialogue = st

	case "ui":
		nodes, err := s.uiNodes()
		if err != nil {
			return s.fail(req, err), false
		}
		total := len(nodes)
		if req.Limit > 0 && len(nodes) > req.Limit {
			nodes = nodes[:req.Limit]
		}
		rep.OK = true
		rep.UI = nodes
		rep.Count = total
		rep.Focused = s.focusedWidget()

	case "click":
		hit, err := s.uiClick(req.X, req.Y)
		if err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.Hit = hit
		rep.HitValue = s.widgetValue(hit)
		rep.Focused = s.focusedWidget()

	case "hover":
		ui, err := s.interactive()
		if err != nil {
			return s.fail(req, err), false
		}
		if err := ui.UIHover(req.X, req.Y); err != nil {
			return s.fail(req, err), false
		}
		// One frame so the world can pick up the hover and draw it: a tool that
		// hovers then captures expects the highlight to be in the picture.
		if _, err := s.World.Step(1); err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.Hit = s.hoveredWidget()

	case "drag":
		hit, err := s.uiDrag(req.X, req.Y, req.X2, req.Y2)
		if err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.Hit = hit
		rep.HitValue = s.widgetValue(hit)

	case "scroll":
		if err := s.uiScroll(req.X, req.Y, req.DY); err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.Hit = s.hoveredWidget()
		rep.HitValue = s.widgetValue(rep.Hit)

	case "type":
		if err := s.uiType(req.Text); err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.Hit = s.hoveredWidget()
		rep.HitValue = s.widgetValue(rep.Hit)

	case "pick":
		hits, total, err := s.pick(req.X, req.Y, req.Limit)
		if err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.Hits = hits
		rep.Count = total

	case "shot":
		ran, err := s.runScript(req.Script)
		rep.Ran = ran
		if err != nil {
			return s.fail(req, err), false
		}
		path, w, h, n, hash, err := s.writeFrame(req.Path, req.Clip)
		if err != nil {
			return s.fail(req, err), false
		}
		state, err := s.World.Snapshot()
		if err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.State = state
		rep.FramePath, rep.Width, rep.Height, rep.Bytes, rep.Hash = path, w, h, n, hash

	case "diff":
		d, err := s.diffFrames(req.Path, req.Out)
		if err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.Diff = &d

	case "frame":
		path, w, h, n, hash, err := s.writeFrame(req.Path, req.Clip)
		if err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.FramePath, rep.Width, rep.Height, rep.Bytes, rep.Hash = path, w, h, n, hash

	case "actions":
		rep.OK = true
		if s.World != nil {
			rep.Actions = s.World.Actions()
		}

	case "reset":
		if err := s.World.Reset(); err != nil {
			return s.fail(req, err), false
		}
		state, err := s.World.Snapshot()
		if err != nil {
			return s.fail(req, err), false
		}
		rep.OK = true
		rep.State = state

	case "inspect", "get", "set", "call", "undo":
		return s.inspectCmd(req, rep), false

	case "edit":
		return s.editCmd(req, rep), false

	case "quit":
		rep.OK = true
		quit = true

	default:
		return s.fail(req, fmt.Errorf("unknown command %q (try hello)", req.Cmd)), false
	}

	rep = s.decorate(rep)
	rep.MS = float64(time.Since(start).Microseconds()) / 1000.0
	return rep, quit
}

// runSteps advances n frames, delivering queued taps on the first one.
func (s *Session) runSteps(n int, dt float64) (int, error) {
	if n <= 0 {
		n = 1
	}
	taps := s.pending
	s.pending = nil
	for _, a := range taps {
		if err := s.World.SetAction(a, true); err != nil {
			return 0, err
		}
	}

	ran := 0
	var firstErr error
	for i := 0; i < n; i++ {
		steps, err := s.World.Step(dt)
		ran += steps
		if err != nil {
			firstErr = err
			break
		}
		if i == 0 {
			// One frame down is a tap: the map saw the press, and the next sample
			// sees the release, which is exactly what JustPressed means.
			for _, a := range taps {
				if rerr := s.World.SetAction(a, false); rerr != nil && firstErr == nil {
					firstErr = rerr
				}
			}
		}
	}
	return ran, firstErr
}

// decorate fills the fields every reply carries, so a tool never has to draw a
// frame just to learn the name and the size of the world it is driving.
func (s *Session) decorate(rep Reply) Reply {
	if s.World == nil {
		return rep
	}
	if rep.Game == "" {
		rep.Game = s.World.Name()
	}
	if sz, ok := s.World.(Sized); ok && rep.Width == 0 {
		rep.Width, rep.Height = sz.Size()
	}
	if n, ok := As[interface{ FrameNumber() int }](s.World); ok {
		rep.Frame = n.FrameNumber()
	}
	if n, ok := As[interface{ TotalSteps() int }](s.World); ok {
		rep.Steps = n.TotalSteps()
	}
	return rep
}

func (s *Session) fail(req Request, err error) Reply {
	s.notify(req, err)
	return s.decorate(Reply{ID: req.ID, OK: false, Error: err.Error()})
}

func (s *Session) notify(req Request, err error) {
	if s.OnFail != nil {
		s.OnFail(req, err)
	}
}

func (s *Session) maxStep() int {
	if s.MaxStep > 0 {
		return s.MaxStep
	}
	return DefaultMaxStep
}

// writeFrame encodes the current logical canvas. A path ending in .png is that
// file; anything else (empty, a separator, an existing directory, a bare name) is
// a capture directory and gets frame.png plus scene.json. The scene next to the PNG is the same JSON "state"
// returns, so a screenshot and the numbers describing it never drift apart.
func (s *Session) writeFrame(path string, clip *Clip) (string, int, int, int, string, error) {
	img, err := s.World.Frame()
	if err != nil {
		return "", 0, 0, 0, "", err
	}
	if img == nil {
		return "", 0, 0, 0, "", errors.New("frame: the world has no drawn frame yet (step once first)")
	}

	// A path ending in .png is that file; anything else is a capture directory
	// (frame.png + scene.json), which is what the FOX_CAPTURE hook produces too.
	dirMode := path == "" ||
		strings.HasSuffix(path, "/") ||
		strings.HasSuffix(path, string(os.PathSeparator)) ||
		!strings.EqualFold(filepath.Ext(path), ".png")
	if !dirMode {
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			dirMode = true
		}
	}
	file := path
	if dirMode {
		dir := path
		if dir == "" {
			dir = "."
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", 0, 0, 0, "", err
		}
		file = filepath.Join(dir, "frame.png")
		if err := s.writeScene(filepath.Join(dir, "scene.json")); err != nil {
			return "", 0, 0, 0, "", err
		}
	} else if d := filepath.Dir(file); d != "" {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", 0, 0, 0, "", err
		}
	}

	// A clip needs pixels; a plain frame goes straight from the logical canvas to
	// the encoder, because that is the picture the window shows and the one the
	// baselines were made from.
	var out image.Image = img
	if clip != nil {
		px, err := s.pixels(img)
		if err != nil {
			return "", 0, 0, 0, "", err
		}
		if err := clip.Validate(px.Rect.Dx(), px.Rect.Dy()); err != nil {
			return "", 0, 0, 0, "", err
		}
		out = crop(px, *clip)
	}

	bounds := out.Bounds()
	sum := sha256.New()
	f, err := os.Create(file)
	if err != nil {
		return "", 0, 0, 0, "", err
	}
	defer f.Close()
	if err := png.Encode(io.MultiWriter(f, sum), out); err != nil {
		return "", 0, 0, 0, "", err
	}
	st, err := f.Stat()
	if err != nil {
		return "", 0, 0, 0, "", err
	}
	return file, bounds.Dx(), bounds.Dy(), int(st.Size()), hex.EncodeToString(sum.Sum(nil))[:16], nil
	// ("file" is the PNG, not the directory the caller passed: a harness wants
	// the path it can open.)
}

func (s *Session) writeScene(path string) error {
	doc, err := s.sceneOf()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// runScript executes a tape of step / press / hold / input operations in order and
// returns how many fixed steps it advanced.
//
// The point is timing: "press jump, step 6, screenshot" through three round trips
// depends on the client sending them in time and on nothing else running in
// between. As one command the frames are counted here and nowhere else, so the
// same tape always photographs the same frame.
func (s *Session) runScript(script []Request) (int, error) {
	total := 0
	for i, op := range script {
		switch op.Cmd {
		case "", "step":
			n := op.N
			if n <= 0 {
				n = 1
			}
			if max := s.maxStep(); n > max {
				return total, fmt.Errorf("script[%d]: step %d exceeds MaxStep %d", i, n, max)
			}
			ran, err := s.runSteps(n, op.DT)
			total += ran
			if err != nil {
				return total, fmt.Errorf("script[%d]: %w", i, err)
			}

		case "press":
			if op.Action == "" {
				return total, fmt.Errorf("script[%d]: press needs \"action\"", i)
			}
			s.pending = append(s.pending, op.Action)

		case "hold":
			if op.Action == "" {
				return total, fmt.Errorf("script[%d]: hold needs \"action\"", i)
			}
			n := op.N
			if n <= 0 {
				n = 1
			}
			if max := s.maxStep(); n > max {
				return total, fmt.Errorf("script[%d]: hold %d exceeds MaxStep %d", i, n, max)
			}
			if err := s.World.SetAction(op.Action, true); err != nil {
				return total, fmt.Errorf("script[%d]: %w", i, err)
			}
			ran, err := s.runSteps(n, op.DT)
			total += ran
			// Release even on failure: a half-held key poisons every later check.
			if rerr := s.World.SetAction(op.Action, false); rerr != nil && err == nil {
				err = rerr
			}
			if err != nil {
				return total, fmt.Errorf("script[%d]: %w", i, err)
			}

		case "input":
			if op.Down == nil {
				return total, fmt.Errorf("script[%d]: input needs \"down\": true or false", i)
			}
			if err := s.World.SetAction(op.Action, *op.Down); err != nil {
				return total, fmt.Errorf("script[%d]: %w", i, err)
			}

		case "click":
			// A click steps one frame of its own, so "click Apply, wait 6, look"
			// covers the panel that opens on the press.
			if _, err := s.uiClick(op.X, op.Y); err != nil {
				return total, fmt.Errorf("script[%d]: %w", i, err)
			}
			total++

		case "hover":
			ui, err := s.interactive()
			if err != nil {
				return total, fmt.Errorf("script[%d]: %w", i, err)
			}
			if err := ui.UIHover(op.X, op.Y); err != nil {
				return total, fmt.Errorf("script[%d]: %w", i, err)
			}

		case "drag":
			if _, err := s.uiDrag(op.X, op.Y, op.X2, op.Y2); err != nil {
				return total, fmt.Errorf("script[%d]: %w", i, err)
			}
			total++

		case "scroll":
			if err := s.uiScroll(op.X, op.Y, op.DY); err != nil {
				return total, fmt.Errorf("script[%d]: %w", i, err)
			}

		case "type":
			if err := s.uiType(op.Text); err != nil {
				return total, fmt.Errorf("script[%d]: %w", i, err)
			}

		default:
			return total, fmt.Errorf("script[%d]: %q is not allowed (step, press, hold, input, click, hover, drag, scroll only)", i, op.Cmd)
		}
	}
	return total, nil
}

// Client is the other end: one request line, one reply line, one call at a time.
type Client struct {
	mu   sync.Mutex
	in   *bufio.Reader
	out  io.Writer
	next int
}

// NewClient wraps the pipes of a running host.
func NewClient(r io.Reader, w io.Writer) *Client {
	return &Client{in: bufio.NewReaderSize(r, 1<<16), out: w}
}

// Call sends one request and reads its reply. IDs are assigned by the client
// when the caller leaves them at zero, and a reply with a different ID is
// skipped — that only happens if a previous call timed out, and silently
// accepting the stale line would misattribute state.
func (c *Client) Call(req Request) (Reply, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.next++
	if req.ID == 0 {
		req.ID = c.next
	}
	data, err := json.Marshal(req)
	if err != nil {
		return Reply{}, err
	}
	if _, err := c.out.Write(append(data, '\n')); err != nil {
		return Reply{}, err
	}
	for {
		line, err := c.in.ReadBytes('\n')
		if err != nil {
			return Reply{}, err
		}
		var rep Reply
		if err := json.Unmarshal(line, &rep); err != nil {
			return Reply{}, fmt.Errorf("headless: bad reply %q: %w", strings.TrimSpace(string(line)), err)
		}
		if rep.ID == req.ID {
			return rep, nil
		}
	}
}

// Raw sends a line verbatim and returns the next reply, whatever its ID: a line
// that does not parse carries no ID for the server to echo. It exists so that
// tests and tools can prove malformed input is answered instead of ignored.
func (c *Client) Raw(line string) (Reply, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, err := c.out.Write([]byte(strings.TrimRight(line, "\n") + "\n")); err != nil {
		return Reply{}, err
	}
	data, err := c.in.ReadBytes('\n')
	if err != nil {
		return Reply{}, err
	}
	var rep Reply
	if err := json.Unmarshal(data, &rep); err != nil {
		return Reply{}, fmt.Errorf("headless: bad reply %q: %w", strings.TrimSpace(string(data)), err)
	}
	return rep, nil
}

// Image decodes a PNG written by a "frame" command, for callers that would
// rather compare pictures than read a hash.
func Image(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}
