package mcpserver

// The headless provider: drive a real game with no window, over the line protocol
// in pkg/headless.
//
// Why a child process instead of calling the engine in-process: on macOS the
// window system wants the main thread and this server already owns it. A child
// also means a wedged game cannot wedge the tools, "stop" is unambiguous, and a
// crash leaves a stderr tail to read instead of a dead server.
//
// The division of labour is the point of the provider: the engine exposes
// stepping (pkg/engine), the protocol exposes commands (pkg/headless), the host
// runs them on a real loop (cmd/fox-headless), and these tools are a thin client.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/frank-515/fox-engine/internal/demos"
	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/inspect"
)

// headlessBin is where the host is built. dist/ is already the home of the
// packed build, and a stale binary from an older tree is exactly why start
// rebuilds by default.
const headlessBin = "dist/fox-headless"

// callTimeout bounds one command. A step of 200k frames at ~3000 steps/s is a
// minute, so this is generous on purpose: a harness that asks for a big run
// should wait for it, and a wedged host is caught by the next timeout.
const callTimeout = 120 * time.Second

type headlessProvider struct{ s *Server }

func (p *headlessProvider) Name() string { return "headless" }

func (p *headlessProvider) Tools() []*Tool {
	s := p.s
	return []*Tool{
		{
			Name:  "fox_headless_start",
			Title: "Start a headless game",
			Description: "Build (unless fresh) and start cmd/fox-headless as a child process, then read its hello. " +
				"The game runs with a hidden window: no frame is ever presented, but the picture is real, so frame works. " +
				"Call fox_headless_stop when done; only one game runs at a time.",
			Schema: objSchema(map[string]any{
				"game":    strProp("which demo to host (default platformer): " + strings.Join(demos.Names(), ", ")),
				"auto":    boolProp("let the demo play itself (topdown: walk and shoot)", false),
				"hud":     boolProp("draw the shooter's readout panel (topdown only)", true),
				"overlay": boolProp("start with the F1/F3 debug overlay on (topdown only)", false),
				"assets":  strProp("asset directory for topdown; default examples/topdown/assets"),
				"rebuild": boolProp("force a rebuild of dist/fox-headless", false),
				"tps":     intProp("Ebiten updates per second; commands are batched, so this barely matters", 60),
				"bag":     boolProp("enchant only: open the bag window at frame 0", false),
				"set":     boolProp("enchant only: open the settings window at frame 0", false),
				"theme":   strProp("enchant only: opening skin, dark | light | ember"),
				"menu":    boolProp("diorama only: open on the title screen", false),
				"exhibit": strProp("diorama only: exhibit at frame 0, fox | crate | ember"),
			}),
			Handler: s.toolHeadlessStart,
		},
		{
			Name:  "fox_headless_step",
			Title: "Step the headless game",
			Description: "Advance N frames (default 1, capped at 200000) and report what changed. " +
				"Deterministic: frame N is always the same picture, so this is how a test reproduces a bug.",
			Schema: objSchema(map[string]any{
				"n": intProp("frames to advance", 1),
			}),
			Handler: s.toolHeadlessStep,
		},
		{
			Name:  "fox_headless_input",
			Title: "Press or release an action",
			Description: "Hold an action down (or release it) without stepping. Named actions, not keys: " +
				"move.left, move.right, jump, crouch for the platformer; move.up/down/left/right, fire, assets.reload, " +
				"audio.mute for the shooter. Call fox_headless_actions to list them.",
			Schema: objSchema(map[string]any{
				"action": strProp("action name, e.g. move.right"),
				"down": map[string]any{
					"type": "boolean", "description": "true presses, false releases",
				},
			}, "action", "down"),
			Handler: s.toolHeadlessInput,
		},
		{
			Name:  "fox_headless_press",
			Title: "Tap an action",
			Description: "Queue a tap: the next step holds the action for its first frame and releases it after, " +
				"which is what a polling input map can see. Does not advance time by itself.",
			Schema: objSchema(map[string]any{
				"action": strProp("action name, e.g. jump"),
			}, "action"),
			Handler: s.toolHeadlessPress,
		},
		{
			Name:  "fox_headless_hold",
			Title: "Hold an action for N frames",
			Description: "Press, step N frames, release — one call for \"walk right for a second\". " +
				"The action is always released afterwards, even if a step fails.",
			Schema: objSchema(map[string]any{
				"action": strProp("action name, e.g. move.right"),
				"frames": intProp("how many frames to hold", 30),
			}, "action"),
			Handler: s.toolHeadlessHold,
		},
		{
			Name:  "fox_headless_overlay",
			Title: "Read or drive the debug overlay",
			Description: "The F1/F3 panel as text: frame timings plus, with details on, the sections the game registered " +
				"(entities by type, audio voices, asset counts). No arguments reads it; visible/details set the two switches. " +
				"Only for a game started with overlay=true.",
			Schema: objSchema(map[string]any{
				"visible": optBoolProp("show the panel (omit to leave it alone)"),
				"details": optBoolProp("show the F3 sections (omit to leave it alone)"),
			}),
			Handler: s.toolHeadlessOverlay,
		},
		{
			Name:  "fox_anim",
			Title: "Read or drive the animation state machine",
			Description: "The running game's animation state machine: current node, its parameters, what is blending, the arrows " +
				"and the last five transitions taken. With param/value it writes one parameter first (a number for a float, " +
				"true/false for a bool, fire/clear for a trigger), then reports. This is how a bug becomes reproducible: " +
				"set the fact, step one frame, read the state.",
			Schema: objSchema(map[string]any{
				"param": strProp("parameter to write before reading (omit to only read)"),
				"value": strProp("value for that parameter: 3.5, true, false, fire, clear"),
			}),
			Handler: s.toolAnim,
		},
		{
			Name:        "fox_headless_state",
			Title:       "Read the world state",
			Description: "The scene document of the current frame — camera, renderer counters, game state — as JSON.",
			Schema:      objSchema(nil),
			Handler:     s.toolHeadlessState,
		},
		{
			Name:  "fox_headless_sprites",
			Title: "List what is drawn",
			Description: "The frame's draw list, in draw order, with world bounds and culled flags. " +
				"Use it to answer \"is the fox on screen\" without looking at a picture.",
			Schema: objSchema(map[string]any{
				"limit": intProp("maximum sprites to list", 40),
				"all":   boolProp("include culled sprites", false),
			}),
			Handler: s.toolHeadlessSprites,
		},
		{
			Name:  "fox_headless_frame",
			Title: "Grab the frame",
			Description: "Write the current frame as PNG (and scene.json beside it) and return the image. " +
				"Pixels come from the real renderer, so this is what the player would have seen.",
			Schema: objSchema(map[string]any{
				"path":   strProp("where to write; a directory gets frame.png + scene.json, a plain path is one PNG; default a temp dir"),
				"inline": boolProp("return the PNG itself, not just its path", true),
			}),
			Handler: s.toolHeadlessFrame,
		},
		{
			Name:  "fox_headless_hierarchy",
			Title: "Read the draw hierarchy",
			Description: "The frame as a stack: the camera, the layers bottom-up, and every node in draw order with " +
				"both its world rect and the canvas rect it covered. This is how a caller learns what is on screen, " +
				"what is on top of what, and which canvas rectangle belongs to which object.",
			Schema: objSchema(map[string]any{
				"nodes":  boolProp("list the nodes in draw order", true),
				"layers": boolProp("roll the nodes up per layer", true),
				"limit":  intProp("maximum nodes to list", 60),
				"json":   boolProp("return the hierarchy as raw JSON instead of a table", false),
			}),
			Handler: s.toolHeadlessHierarchy,
		},
		{
			Name:  "fox_headless_pick",
			Title: "Pick what is under a point",
			Description: "Canvas point in, nodes out, topmost first: the last thing painted is the thing in front. " +
				"Use it to answer \"what is the fox standing next to\" or to aim a description at a rectangle instead of guessing.",
			Schema: objSchema(map[string]any{
				"x":     numProp("canvas x, 0..479"),
				"y":     numProp("canvas y, 0..269"),
				"limit": intProp("maximum hits", 8),
				"json":  boolProp("return the hits as raw JSON", false),
			}),
			Handler: s.toolHeadlessPick,
		},
		{
			Name:  "fox_headless_ui",
			Title: "List the widgets on screen",
			Description: "The UI layer as data: every widget's name, kind, canvas rect and state (on/off, 80%, the " +
				"chosen option), plus which one has the keyboard focus and which one the pointer is over. " +
				"Widgets are separate from sprites because they are clicked, not placed. Works on any demo whose " +
				"world implements headless.Interactive (the uilab demo is the reference).",
			Schema: objSchema(map[string]any{
				"limit": intProp("maximum widgets to list", headless.DefaultUILimit),
				"json":  boolProp("return the widgets as raw JSON", false),
			}),
			Handler: s.toolHeadlessUI,
		},
		{
			Name:  "fox_headless_click",
			Title: "Click a widget",
			Description: "Press at a canvas point, report the widget that took it and its new value, then step one " +
				"frame so a panel the click opened is already in the picture. A point with nothing under it is not " +
				"an error: it reports an empty hit, which is the honest answer for a missed click.",
			Schema: objSchema(map[string]any{
				"x": numProp("canvas x, 0..479"),
				"y": numProp("canvas y, 0..269"),
			}),
			Handler: s.toolHeadlessClick,
		},
		{
			Name:  "fox_headless_hover",
			Title: "Hover a point",
			Description: "Move the pointer without pressing, then step one frame so the highlight and the tooltip are " +
				"in the picture. Use it before fox_headless_frame to show what a control is.",
			Schema: objSchema(map[string]any{
				"x": numProp("canvas x, 0..479"),
				"y": numProp("canvas y, 0..269"),
			}),
			Handler: s.toolHeadlessHover,
		},
		{
			Name:  "fox_headless_drag",
			Title: "Drag between two points",
			Description: "Press at (x,y), move to (x2,y2) over a few frames and release — the gesture drag and " +
				"drop needs. It reports what was picked up and what took the drop. Use it to move an item from a " +
				"hotbar slot into a window slot, or to drag a window by its title bar.",
			Schema: objSchema(map[string]any{
				"x":  numProp("canvas x to press at, 0..479"),
				"y":  numProp("canvas y to press at, 0..269"),
				"x2": numProp("canvas x to release at"),
				"y2": numProp("canvas y to release at"),
			}),
			Handler: s.toolHeadlessDrag,
		},
		{
			Name:  "fox_headless_scroll",
			Title: "Scroll a list",
			Description: "Turn the wheel at a canvas point, then step one frame so the scrolled rows are in the " +
				"picture. dy is in wheel notches and positive scrolls down, the way a mouse reports a wheel-down. " +
				"Reports the list under the point and its position after the scroll.",
			Schema: objSchema(map[string]any{
				"x":  numProp("canvas x, 0..479"),
				"y":  numProp("canvas y, 0..269"),
				"dy": numProp("wheel delta in notches; positive scrolls down"),
			}),
			Handler: s.toolHeadlessScroll,
		},
		{
			Name:  "fox_headless_type",
			Title: "Type text",
			Description: "Type a string into whatever has focus — the only way to fill a text field, a chat box " +
				"or a search bar from outside. Pass the characters themselves, not key names, so Chinese and " +
				"emoji work. Focus a field with fox_headless_click first; the text is appended at the end of " +
				"the current value. Backspace is a separate command (fox_headless_press with action ui.backspace " +
				"if the game maps it), so delete deliberately, not by accident.",
			Schema: objSchema(map[string]any{
				"text": strProp("characters to type; non-empty"),
			}),
			Handler: s.toolHeadlessType,
		},
		{
			Name:  "fox_headless_shot",
			Title: "Act, then look",
			Description: "Run a script of step/press/hold/input, then capture the frame — one call, one timing rule. " +
				"A clip crops and magnifies it (a 40x40 region at 8x shows the fox; the whole frame does not). " +
				"Example: script=[{\"cmd\":\"press\",\"action\":\"jump\"},{\"cmd\":\"step\",\"n\":6}], " +
				"clip={\"x\":0,\"y\":180,\"w\":80,\"h\":60,\"scale\":4}.",
			Schema: objSchema(map[string]any{
				"script": scriptProp("tape of {cmd,n,action,down}; only step, press, hold and input are allowed"),
				"frames": intProp("shorthand: advance this many frames after the script", 0),
				"clip":   clipProp(),
				"path":   strProp("where to write; default a temp dir"),
				"inline": boolProp("return the PNG itself, not just its path", true),
			}),
			Handler: s.toolHeadlessShot,
		},
		{
			Name:  "fox_headless_diff",
			Title: "Measure a frame against a reference",
			Description: "Compare the current canvas with a PNG: how many pixels differ, by how much, and in which box. " +
				"\"It looks the same\" is not a test result; 176 pixels in an 11x32 box at (26,207) is.",
			Schema: objSchema(map[string]any{
				"path":   strProp("the reference PNG, usually a frame written earlier"),
				"out":    strProp("write a diff image here: the frame with changed pixels in red"),
				"inline": boolProp("return the diff image", false),
				"json":   boolProp("return the numbers as raw JSON", false),
			}),
			Handler: s.toolHeadlessDiff,
		},
		{
			Name:  "fox_headless_talk",
			Title: "Open a conversation",
			Description: "Start the conversation the player could start with the talk key: the nearest speaker, or the " +
				"one named by target (\"owl\"). Returns the node now on screen — speaker, the text visible so far, " +
				"whether the typewriter is still running, and the choices if this node asks something. A speaker " +
				"out of reach is an error, not an empty conversation.",
			Schema: objSchema(map[string]any{
				"target": strProp("actor name to talk to; empty means whoever is in reach"),
			}),
			Handler: s.toolHeadlessTalk,
		},
		{
			Name:  "fox_headless_advance",
			Title: "Advance the conversation",
			Description: "The talk key pressed again: finish the typewriter first, then move to the next node. On a " +
				"node that waits for a choice it refuses, because advancing past a question would answer it for the " +
				"player. Returns the new node.",
			Schema:  objSchema(nil),
			Handler: s.toolHeadlessAdvance,
		},
		{
			Name:  "fox_headless_choose",
			Title: "Pick a dialogue option",
			Description: "Answer the current node by index into its choices (0 is the first, the same number " +
				"fox_headless_ui shows as dlg.choice.N). Choosing is not advancing, so it works even while the " +
				"question is still typing out. Returns the node the answer led to.",
			Schema: objSchema(map[string]any{
				"index": intProp("0-based choice index; -1 or less is an error", -1),
			}),
			Handler: s.toolHeadlessChoose,
		},
		{
			Name:  "fox_edit",
			Title: "Edit a content document",
			Description: "Read and write the running game's content documents — the zones, the conversation, the props — " +
				"by path, the way a level editor would drag them. verb=list shows the documents; get/set/insert/delete " +
				"address one path (\"levels.hills[1].pos[0]\"); save writes the file the document came from; revert " +
				"discards edits and re-reads it; json prints the whole document. The value is JSON text and must keep " +
				"the type that is already there, and every change is validated by the game's own loader before it " +
				"touches the world — a rejected edit changes nothing. Take a shot before and after to see it.",
			Schema: objSchema(map[string]any{
				"verb":  strProp("list, get, set, insert, delete, save, revert or json"),
				"doc":   strProp("document id, e.g. platformer/actors"),
				"path":  strProp("path inside the document, e.g. levels.hills[1].pos[0]"),
				"value": strProp("JSON text for set/insert: 140, \"text\", {…}"),
				"index": intProp("position for insert (0..len); len appends", -1),
			}),
			Handler: s.toolEdit,
		},
		{
			Name:  "fox_inspect",
			Title: "Inspect and change live state",
			Description: "The running world's own objects, field by field, with current values — and the ability to " +
				"change them. verb=tree lists every object with its fields (the same numbers F3 prints, addressed by " +
				"path); get/set address one path; call runs a named action on an object (cam.spin, light.next); undo " +
				"steps back one set/call. Documents live in fox_edit; this is the live instance. A misspelled path " +
				"is refused and lists the fields that do exist.",
			Schema: objSchema(map[string]any{
				"verb":  strProp("tree, paths, get, set, call or undo"),
				"key":   strProp("path of the field or object, e.g. player.pos.x"),
				"value": strProp("new value for set (text; parsed as the field's own type)"),
				"arg":   strProp("extra argument for call, when the action takes one"),
			}),
			Handler: s.toolInspect,
		},
		{
			Name:        "fox_headless_actions",
			Title:       "List actions",
			Description: "The action names the running game accepts, so a caller does not have to guess.",
			Schema:      objSchema(nil),
			Handler:     s.toolHeadlessActions,
		},
		{
			Name:        "fox_headless_reset",
			Title:       "Reset the game",
			Description: "Rebuild the world from scratch: frame zero, no bullets, no stale sprites, no stuck keys.",
			Schema:      objSchema(nil),
			Handler:     s.toolHeadlessReset,
		},
		{
			Name:        "fox_headless_status",
			Title:       "Headless status",
			Description: "Whether a host is running, which game, how many frames, and the last few stderr lines.",
			Schema:      objSchema(nil),
			Handler:     s.toolHeadlessStatus,
		},
		{
			Name:        "fox_headless_stop",
			Title:       "Stop the headless game",
			Description: "Ask the host to quit, then make sure the process is gone. Safe to call when nothing runs.",
			Schema:      objSchema(nil),
			Handler:     s.toolHeadlessStop,
		},
	}
}

// session is the live child process and its protocol client.
type session struct {
	mu   sync.Mutex
	cmd  *exec.Cmd
	cli  *headless.Client
	game string
	// stderr keeps the tail of the host's log: when a command fails, the reason
	// is usually in there, not in the reply.
	stderr *tailBuffer
	// lastFrame, lastSteps let status answer without a round trip.
	lastFrame, lastSteps int
}

// tailBuffer keeps the last max bytes written, so a talkative host cannot grow
// the server's memory without bound.
type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func newTailBuffer(max int) *tailBuffer { return &tailBuffer{max: max} }

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.Write(p)
	if t.buf.Len() > t.max {
		b := t.buf.Bytes()
		keep := b[t.buf.Len()-t.max:]
		t.buf.Reset()
		t.buf.Write(keep)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}

// headlessSession is the one running game. A second start stops the first: two
// games would each own a graphics context and neither would be "the" state a
// caller is talking about.
var headlessSession struct {
	sync.Mutex
	s *session
}

func (s *Server) headless() *session {
	headlessSession.Lock()
	defer headlessSession.Unlock()
	return headlessSession.s
}

func (s *Server) setHeadless(sess *session) *session {
	headlessSession.Lock()
	defer headlessSession.Unlock()
	old := headlessSession.s
	headlessSession.s = sess
	return old
}

func (s *Server) toolHeadlessStart(ctx context.Context, args map[string]any) (*callResult, error) {
	game := argString(args, "game", "platformer")
	// The registry is the whitelist: a demo that exists there can be hosted, and
	// one that does not cannot. A second list here is how a demo becomes
	// "unknown" to a tool that should have seen it.
	if !demos.Has(game) {
		return errorResult("unknown game %q: pick %s", game, strings.Join(demos.Names(), ", ")), nil
	}

	// One game at a time, and the old one is stopped even if the new one fails to
	// start: a half-dead host would answer the next command with stale state.
	if old := s.setHeadless(nil); old != nil {
		stopSession(old)
	}

	if err := s.buildHeadless(ctx, argBool(args, "rebuild", false)); err != nil {
		return errorResult("build failed: %v", err), nil
	}

	bin := filepath.Join(s.root, headlessBin)
	cmd := exec.Command(bin)
	cmd.Dir = s.root
	cmd.Env = append(os.Environ(),
		"FOX_HEADLESS=1",
	)
	flags := []string{"-game", game, "-quiet"}
	if argBool(args, "auto", false) {
		flags = append(flags, "-auto")
	}
	if v := argString(args, "assets", ""); v != "" {
		flags = append(flags, "-assets", v)
	}
	if !argBool(args, "hud", true) {
		flags = append(flags, "-hud=false")
	}
	if argBool(args, "overlay", false) {
		flags = append(flags, "-overlay")
	}
	if argBool(args, "bag", false) {
		flags = append(flags, "-bag")
	}
	if argBool(args, "set", false) {
		flags = append(flags, "-set")
	}
	if v := argString(args, "theme", ""); v != "" {
		flags = append(flags, "-theme", v)
	}
	if argBool(args, "menu", false) {
		flags = append(flags, "-menu")
	}
	if v := argString(args, "exhibit", ""); v != "" {
		flags = append(flags, "-exhibit", v)
	}
	if tps := argInt(args, "tps", 60); tps >= 0 {
		flags = append(flags, "-tps", fmt.Sprint(tps))
	}
	cmd.Args = append(cmd.Args, flags...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return errorResult("stdin: %v", err), nil
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return errorResult("stdout: %v", err), nil
	}
	stderr := newTailBuffer(16 << 10)
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		return errorResult("start: %v", err), nil
	}

	sess := &session{cmd: cmd, cli: headless.NewClient(stdout, stdin), game: game, stderr: stderr}
	s.setHeadless(sess)

	// The hello doubles as the readiness check: it is answered only after the
	// host's first frame callback has run, which means the graphics context is
	// alive and a step will not block on a window that never appears.
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "hello"})
	if err != nil {
		output := stderr.String()
		stopSession(sess)
		s.setHeadless(nil)
		return errorResult("the host did not answer hello: %v\n%s", err, truncate(output, 40, 4000)), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "headless %s running (pid %d)\n", game, cmd.Process.Pid)
	fmt.Fprintf(&b, "actions  %s\n", strings.Join(rep.Actions, ", "))
	fmt.Fprintf(&b, "commands %s\n", strings.Join(rep.Commands, ", "))
	if rep.State != nil {
		b.WriteString("state    " + compactJSON(rep.State) + "\n")
	}
	b.WriteString("next: fox_headless_step to advance, fox_headless_frame to look")
	return textResult("%s", b.String()), nil
}

// buildHeadless builds the host into dist/. It builds on every start unless the
// binary is newer than every Go file it depends on, which is cheaper than a
// wrong binary and faster than a rebuild.
func (s *Server) buildHeadless(ctx context.Context, force bool) error {
	bin := filepath.Join(s.root, headlessBin)
	if !force {
		if st, err := os.Stat(bin); err == nil && !s.staleHeadless(st) {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Join(s.root, "dist"), 0o755); err != nil {
		return err
	}
	res := s.runEnv(ctx, "",
		[]string{"CGO_ENABLED=0"},
		"go", "build", "-o", headlessBin, "./cmd/fox-headless")
	if !res.ok() {
		return fmt.Errorf("%s", truncate(res.Output, 40, 4000))
	}
	return nil
}

// staleHeadless reports whether any .go file under the module is newer than the
// binary. Walking a few dozen directories is microseconds; getting it wrong is a
// harness testing last week's engine.
func (s *Server) staleHeadless(bin os.FileInfo) bool {
	stale := false
	_ = filepath.WalkDir(s.root, func(path string, d os.DirEntry, err error) error {
		if err != nil || stale {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "dist", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if fi, err := d.Info(); err == nil && fi.ModTime().After(bin.ModTime()) {
			stale = true
		}
		return nil
	})
	return stale
}

func (s *Server) toolHeadlessStep(ctx context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	n := argInt(args, "n", 1)
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "step", N: n})
	if err != nil {
		return s.headlessFailure(sess, "step", err), nil
	}
	if !rep.OK {
		return errorResult("step refused: %s", rep.Error), nil
	}
	return textResult("frame %d, %d fixed step(s) after %d asked, %.1fms\n%s",
		rep.Frame, rep.Ran, n, rep.MS, s.headlessSummary(sess)), nil
}

func (s *Server) toolHeadlessInput(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	action := argString(args, "action", "")
	if action == "" {
		return errorResult("action is required (try fox_headless_actions)"), nil
	}
	down := argBool(args, "down", true)
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "input", Action: action, Down: &down})
	if err != nil {
		return s.headlessFailure(sess, "input", err), nil
	}
	if !rep.OK {
		return errorResult("input refused: %s", rep.Error), nil
	}
	verb := "released"
	if down {
		verb = "pressed"
	}
	return textResult("%s %s; frame %d (this does not advance time)", verb, action, rep.Frame), nil
}

func (s *Server) toolHeadlessPress(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	action := argString(args, "action", "")
	if action == "" {
		return errorResult("action is required (try fox_headless_actions)"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "press", Action: action})
	if err != nil {
		return s.headlessFailure(sess, "press", err), nil
	}
	if !rep.OK {
		return errorResult("press refused: %s", rep.Error), nil
	}
	return textResult("queued a tap on %s; the next step delivers it for one frame (frame %d)", action, rep.Frame), nil
}

func (s *Server) toolHeadlessHold(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	action := argString(args, "action", "")
	if action == "" {
		return errorResult("action is required (try fox_headless_actions)"), nil
	}
	frames := argInt(args, "frames", 30)
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "hold", Action: action, N: frames})
	if err != nil {
		return s.headlessFailure(sess, "hold", err), nil
	}
	if !rep.OK {
		return errorResult("hold refused: %s", rep.Error), nil
	}
	return textResult("held %s for %d frame(s), %d fixed step(s); frame %d\n%s",
		action, frames, rep.Ran, rep.Frame, s.headlessSummary(sess)), nil
}

func (s *Server) toolHeadlessState(_ context.Context, _ map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "state"})
	if err != nil {
		return s.headlessFailure(sess, "state", err), nil
	}
	if !rep.OK {
		return errorResult("state refused: %s", rep.Error), nil
	}
	pretty, _ := json.MarshalIndent(rep.State, "", "  ")
	return textResult("frame %d\n%s", rep.Frame, truncate(string(pretty), 60, 20000)), nil
}

func (s *Server) toolHeadlessSprites(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	limit := argInt(args, "limit", 40)
	all := argBool(args, "all", false)
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "sprites"})
	if err != nil {
		return s.headlessFailure(sess, "sprites", err), nil
	}
	if !rep.OK {
		return errorResult("sprites refused: %s", rep.Error), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "frame %d: %d sprite(s) queued\n", rep.Frame, rep.Count)
	shown := 0
	for i, sp := range rep.Sprites {
		if sp.Culled && !all {
			continue
		}
		if shown >= limit {
			fmt.Fprintf(&b, "  ... %d more\n", rep.Count-shown)
			break
		}
		shown++
		name := sp.Name
		if name == "" {
			name = "(unnamed)"
		}
		fmt.Fprintf(&b, "  %3d  %-14s layer %2d sortY %6.1f world [%.0f, %.0f, %.0fx%.0f] screen [%.0f, %.0f, %.0fx%.0f]",
			i, name, sp.Layer, sp.SortY,
			sp.Bounds[0], sp.Bounds[1], sp.Bounds[2], sp.Bounds[3],
			sp.Screen[0], sp.Screen[1], sp.Screen[2], sp.Screen[3])
		if sp.Culled {
			b.WriteString("  culled")
		}
		b.WriteString("\n")
	}
	if shown == 0 {
		b.WriteString("  (nothing drawn)\n")
	}
	return textResult("%s", b.String()), nil
}

func (s *Server) toolHeadlessFrame(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	dir := argString(args, "path", "")
	if dir == "" {
		tmp, err := os.MkdirTemp("", "fox-headless-frame-")
		if err != nil {
			return errorResult("temp dir: %v", err), nil
		}
		dir = tmp
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "frame", Path: dir})
	if err != nil {
		return s.headlessFailure(sess, "frame", err), nil
	}
	if !rep.OK {
		return errorResult("frame refused: %s", rep.Error), nil
	}

	caption := fmt.Sprintf("frame %d, %dx%d, %d bytes, sha %s\n%s\n%s",
		rep.Frame, rep.Width, rep.Height, rep.Bytes, rep.Hash, rep.FramePath, s.headlessSummary(sess))
	if !argBool(args, "inline", true) {
		return textResult("%s", caption), nil
	}
	png, rerr := os.ReadFile(rep.FramePath)
	if rerr != nil {
		return errorResult("the host wrote a frame the server cannot read: %v", rerr), nil
	}
	return imageResult(caption, png), nil
}

func (s *Server) toolHeadlessHierarchy(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "hierarchy"})
	if err != nil {
		return s.headlessFailure(sess, "hierarchy", err), nil
	}
	if !rep.OK || rep.Hierarchy == nil {
		return errorResult("hierarchy refused: %s", rep.Error), nil
	}
	h := *rep.Hierarchy
	if argBool(args, "json", false) {
		return textResult("%s", compactJSON(h)), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "frame %d: %d sprite(s), %d drawn, %d culled, %d layer(s)\n",
		h.Frame, h.Sprites, h.Drawn, h.Culled, len(h.Layers))
	fmt.Fprintf(&b, "camera %s at (%.1f, %.1f) zoom %.2f rotation %.3f, view [%.0f, %.0f, %.0fx%.0f]\n",
		h.Camera.Projection, h.Camera.Pos[0], h.Camera.Pos[1], h.Camera.Zoom, h.Camera.Rotation,
		h.Camera.View[0], h.Camera.View[1], h.Camera.View[2], h.Camera.View[3])

	if argBool(args, "layers", true) {
		b.WriteString("layers, bottom to top:\n")
		for _, l := range h.Layers {
			names := l.Names
			if len(names) > 6 {
				names = append(names[:6:6], fmt.Sprintf("+%d", len(l.Names)-6))
			}
			fmt.Fprintf(&b, "  %4d  %2d drawn  %2d culled  %s\n",
				l.Layer, l.Drawn, l.Culled, strings.Join(names, " "))
		}
	}

	if argBool(args, "nodes", true) {
		limit := argInt(args, "limit", 60)
		b.WriteString("nodes, in draw order (last is on top):\n")
		shown := 0
		for _, n := range h.Nodes {
			if shown >= limit {
				fmt.Fprintf(&b, "  ... %d more\n", len(h.Nodes)-shown)
				break
			}
			shown++
			name := n.Name
			if name == "" {
				name = "(unnamed)"
			}
			fmt.Fprintf(&b, "  %3d  %-14s layer %4d  world [%.0f, %.0f, %.0fx%.0f]  screen [%.0f, %.0f, %.0fx%.0f]",
				n.Order, name, n.Layer,
				n.World[0], n.World[1], n.World[2], n.World[3],
				n.Screen[0], n.Screen[1], n.Screen[2], n.Screen[3])
			if n.Culled {
				b.WriteString("  culled")
			}
			b.WriteString("\n")
		}
	}
	return textResult("%s", b.String()), nil
}

func (s *Server) toolHeadlessPick(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	x, y := argFloat(args, "x", -1), argFloat(args, "y", -1)
	if x < 0 || y < 0 {
		return errorResult("pick needs x and y in canvas pixels"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{
		Cmd: "pick", X: x, Y: y, Limit: argInt(args, "limit", headless.DefaultPickLimit),
	})
	if err != nil {
		return s.headlessFailure(sess, "pick", err), nil
	}
	if !rep.OK {
		return errorResult("pick refused: %s", rep.Error), nil
	}
	if argBool(args, "json", false) {
		return textResult("%s", compactJSON(rep.Hits)), nil
	}
	if len(rep.Hits) == 0 {
		return textResult("point (%.0f, %.0f): nothing there (%d node(s) on the canvas at all)",
			x, y, rep.Count), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "point (%.0f, %.0f): %d node(s) under it, topmost first\n", x, y, rep.Count)
	for _, n := range rep.Hits {
		name := n.Name
		if name == "" {
			name = "(unnamed)"
		}
		fmt.Fprintf(&b, "  %3d  %-14s layer %4d  screen [%.0f, %.0f, %.0fx%.0f]  world [%.0f, %.0f, %.0fx%.0f]\n",
			n.Order, name, n.Layer,
			n.Screen[0], n.Screen[1], n.Screen[2], n.Screen[3],
			n.World[0], n.World[1], n.World[2], n.World[3])
	}
	return textResult("%s", b.String()), nil
}

func (s *Server) toolHeadlessShot(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	dir := argString(args, "path", "")
	if dir == "" {
		tmp, err := os.MkdirTemp("", "fox-headless-shot-")
		if err != nil {
			return errorResult("temp dir: %v", err), nil
		}
		dir = tmp
	}

	script := scriptArg(args)
	if n := argInt(args, "frames", 0); n > 0 {
		script = append(script, headless.Request{Cmd: "step", N: n})
	}

	rep, err := callWithTimeout(sess, headless.Request{
		Cmd: "shot", Script: script, Clip: clipArg(args), Path: dir,
	})
	if err != nil {
		return s.headlessFailure(sess, "shot", err), nil
	}
	if !rep.OK {
		return errorResult("shot refused: %s", rep.Error), nil
	}

	caption := fmt.Sprintf("frame %d after %d scripted step(s): %dx%d, %d bytes, sha %s\n%s\n%s",
		rep.Frame, rep.Ran, rep.Width, rep.Height, rep.Bytes, rep.Hash, rep.FramePath, s.headlessSummary(sess))
	if !argBool(args, "inline", true) {
		return textResult("%s", caption), nil
	}
	data, rerr := os.ReadFile(rep.FramePath)
	if rerr != nil {
		return errorResult("the host wrote a frame the server cannot read: %v", rerr), nil
	}
	return imageResult(caption, data), nil
}

func (s *Server) toolHeadlessDiff(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	ref := argString(args, "path", "")
	if ref == "" {
		return errorResult("diff needs path: the reference PNG to compare against"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "diff", Path: ref, Out: argString(args, "out", "")})
	if err != nil {
		return s.headlessFailure(sess, "diff", err), nil
	}
	if !rep.OK || rep.Diff == nil {
		return errorResult("diff refused: %s", rep.Error), nil
	}
	d := *rep.Diff
	if argBool(args, "json", false) {
		return textResult("%s", compactJSON(d)), nil
	}

	caption := fmt.Sprintf("diff vs %s\n  %d of %d pixels differ (%.3f%%), max channel delta %d",
		ref, d.Changed, d.Total, d.Ratio*100, d.MaxDelta)
	if d.Changed > 0 {
		caption += fmt.Sprintf("\n  changed box [%d, %d, %dx%d]", d.Box[0], d.Box[1], d.Box[2], d.Box[3])
	} else {
		caption += "\n  identical"
	}
	if d.Path != "" {
		caption += "\n  diff image " + d.Path
	}
	if d.Path != "" && argBool(args, "inline", false) {
		data, rerr := os.ReadFile(d.Path)
		if rerr != nil {
			return errorResult("diff image unreadable: %v", rerr), nil
		}
		return imageResult(caption, data), nil
	}
	return textResult("%s", caption), nil
}

func (s *Server) toolHeadlessActions(_ context.Context, _ map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "actions"})
	if err != nil {
		return s.headlessFailure(sess, "actions", err), nil
	}
	return textResult("%s actions: %s", sess.game, strings.Join(rep.Actions, ", ")), nil
}

func (s *Server) toolEdit(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	verb := argString(args, "verb", "list")
	rep, err := callWithTimeout(sess, headless.Request{
		Cmd:   "edit",
		Arg:   verb,
		Key:   argString(args, "doc", ""),
		Path:  argString(args, "path", ""),
		Value: argString(args, "value", ""),
		Index: argInt(args, "index", -1),
	})
	if err != nil {
		return s.headlessFailure(sess, "edit", err), nil
	}
	if !rep.OK {
		return errorResult("edit refused: %s", rep.Error), nil
	}
	return textResult("%s", formatEdit(rep)), nil
}

func (s *Server) toolInspect(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	verb := argString(args, "verb", "tree")
	cmd := verb
	if verb == "paths" {
		cmd = "inspect"
	}
	rep, err := callWithTimeout(sess, headless.Request{
		Cmd:   cmd,
		Key:   argString(args, "key", ""),
		Value: argString(args, "value", ""),
		Arg:   argString(args, "arg", ""),
	})
	if err != nil {
		return s.headlessFailure(sess, cmd, err), nil
	}
	if !rep.OK {
		return errorResult("%s refused: %s", verb, rep.Error), nil
	}
	return textResult("%s", formatInspect(verb, rep)), nil
}

func (s *Server) toolHeadlessTalk(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "talk", Target: argString(args, "target", "")})
	if err != nil {
		return s.headlessFailure(sess, "talk", err), nil
	}
	if !rep.OK {
		return errorResult("talk refused: %s", rep.Error), nil
	}
	return textResult("%s", formatDialogue(sess.game, rep.Dialogue)), nil
}

func (s *Server) toolHeadlessAdvance(_ context.Context, _ map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "advance"})
	if err != nil {
		return s.headlessFailure(sess, "advance", err), nil
	}
	if !rep.OK {
		return errorResult("advance refused: %s", rep.Error), nil
	}
	return textResult("%s", formatDialogue(sess.game, rep.Dialogue)), nil
}

func (s *Server) toolHeadlessChoose(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	i := argInt(args, "index", -1)
	if i < 0 {
		return errorResult("choose needs a choice index (0 is the first option)"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "choose", Index: i})
	if err != nil {
		return s.headlessFailure(sess, "choose", err), nil
	}
	if !rep.OK {
		return errorResult("choose refused: %s", rep.Error), nil
	}
	return textResult("%s", formatDialogue(sess.game, rep.Dialogue)), nil
}

func (s *Server) toolHeadlessReset(_ context.Context, _ map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "reset"})
	if err != nil {
		return s.headlessFailure(sess, "reset", err), nil
	}
	if !rep.OK {
		return errorResult("reset refused: %s", rep.Error), nil
	}
	return textResult("reset to frame 0\n%s", s.headlessSummary(sess)), nil
}

func (s *Server) toolHeadlessOverlay(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	req := headless.Request{Cmd: "overlay"}
	if v, ok := args["visible"].(bool); ok {
		req.Visible = &v
	}
	if v, ok := args["details"].(bool); ok {
		req.Details = &v
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "overlay", Visible: req.Visible, Details: req.Details})
	if err != nil {
		return s.headlessFailure(sess, "overlay", err), nil
	}
	if !rep.OK {
		return errorResult("overlay refused: %s", rep.Error), nil
	}
	if len(rep.Overlay) == 0 {
		return textResult("overlay hidden (visible=%v details=%v) — frame %d", rep.OverlayShown, rep.OverlayDetail, rep.Frame), nil
	}
	return textResult("visible=%v details=%v — frame %d\n%s",
		rep.OverlayShown, rep.OverlayDetail, rep.Frame, strings.Join(rep.Overlay, "\n")), nil
}

func (s *Server) toolAnim(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	req := headless.Request{Cmd: "anim"}
	if v, ok := args["param"].(string); ok && v != "" {
		req.Key = v
		val, _ := args["value"].(string)
		req.Value = val
	}
	rep, err := callWithTimeout(sess, req)
	if err != nil {
		return s.headlessFailure(sess, "anim", err), nil
	}
	if !rep.OK {
		return errorResult("anim refused: %s", rep.Error), nil
	}
	if rep.Anim == nil {
		return textResult("frame %d: the game reported no animation state", rep.Frame), nil
	}
	a := rep.Anim
	var b strings.Builder
	fmt.Fprintf(&b, "frame %d: state %s", rep.Frame, a.State)
	if a.Prev != "" && a.Fade > 0 {
		fmt.Fprintf(&b, " (fading in from %s, %d%%)", a.Prev, int(a.Fade*100+0.5))
	}
	fmt.Fprintf(&b, "  t=%.2fs  clip %s\n", a.Time, a.Clip)
	if len(a.Params) > 0 {
		b.WriteString("params: ")
		for i, p := range a.Params {
			if i > 0 {
				b.WriteString("  ")
			}
			switch p.Kind {
			case "bool":
				fmt.Fprintf(&b, "%s=%t", p.Name, p.Bool)
			case "trigger":
				v := "-"
				if p.Pending {
					v = "fired"
				}
				fmt.Fprintf(&b, "%s=%s", p.Name, v)
			default:
				fmt.Fprintf(&b, "%s=%.2f", p.Name, p.Value)
			}
		}
		b.WriteString("\n")
	}
	if len(a.Samples) > 1 {
		b.WriteString("blend: ")
		for i, sm := range a.Samples {
			if i > 0 {
				b.WriteString(" + ")
			}
			fmt.Fprintf(&b, "%s %d%%", sm.Clip, int(sm.Weight*100+0.5))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "nodes: %s\n", strings.Join(a.Nodes, ", "))
	fmt.Fprintf(&b, "arrows: %d\n", len(a.Arrows))
	for _, tr := range a.Arrows {
		fmt.Fprintf(&b, "  %s -> %s", tr.From, tr.To)
		if len(tr.When) > 0 {
			fmt.Fprintf(&b, " [%s]", strings.Join(tr.When, " && "))
		}
		if tr.ExitTime > 0 {
			fmt.Fprintf(&b, " @%d%%", int(tr.ExitTime*100))
		}
		b.WriteString("\n")
	}
	if len(a.History) > 0 {
		b.WriteString("recent: ")
		for i, h := range a.History {
			if i > 0 {
				b.WriteString(" ")
			}
			fmt.Fprintf(&b, "%s->%s", h.From, h.To)
		}
		b.WriteString("\n")
	}
	return textResult("%s", strings.TrimRight(b.String(), "\n")), nil
}

func (s *Server) toolHeadlessStatus(_ context.Context, _ map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return textResult("no headless game is running"), nil
	}
	state := "unknown"
	if sess.cmd.ProcessState != nil {
		state = sess.cmd.ProcessState.String()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s running (pid %d, %s)\n", sess.game, sess.cmd.Process.Pid, state)
	tail := sess.stderr.String()
	if tail == "" {
		b.WriteString("stderr empty\n")
	} else {
		b.WriteString("stderr tail:\n" + truncate(tail, 20, 3000))
	}
	return textResult("%s", b.String()), nil
}

func (s *Server) toolHeadlessStop(_ context.Context, _ map[string]any) (*callResult, error) {
	sess := s.setHeadless(nil)
	if sess == nil {
		return textResult("no headless game was running"), nil
	}
	stopSession(sess)
	return textResult("stopped %s", sess.game), nil
}

// headlessSummary is a one-call answer to "what does the world look like now",
// so a step does not need a second tool call to be useful.
func (s *Server) headlessSummary(sess *session) string {
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "state"})
	if err != nil || !rep.OK {
		return ""
	}
	return compactJSON(rep.State)
}

// headlessFailure turns a transport error into something a model can act on: the
// host's own log usually says why.
func (s *Server) toolHeadlessUI(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "ui", Limit: argInt(args, "limit", headless.DefaultUILimit)})
	if err != nil {
		return s.headlessFailure(sess, "ui", err), nil
	}
	if !rep.OK {
		return errorResult("ui refused: %s", rep.Error), nil
	}
	if argBool(args, "json", false) {
		return textResult("%s", compactJSON(rep.UI)), nil
	}
	if len(rep.UI) == 0 {
		return errorResult("this world reports no widgets (it has no UI layer, or the scene is empty)"), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%d widget(s), in draw order (last is on top); focus on %s\n",
		rep.Count, orNone(rep.Focused))
	for _, n := range rep.UI {
		mark := " "
		if n.Focused {
			mark = ">"
		} else if n.Hovered {
			mark = "*"
		}
		state := n.Value
		if state == "" {
			state = "-"
		}
		note := ""
		if !n.Enabled {
			note = " (disabled)"
		}
		fmt.Fprintf(&b, "  %s %3d  %-8s %-22s [%4.0f,%4.0f %3.0fx%2.0f]  %s%s\n",
			mark, n.Order, n.Kind, n.Name, n.Rect[0], n.Rect[1], n.Rect[2], n.Rect[3], state, note)
		if n.Text != "" {
			fmt.Fprintf(&b, "        text %q\n", n.Text)
		}
	}
	return textResult("%s", strings.TrimRight(b.String(), "\n")), nil
}

func (s *Server) toolHeadlessClick(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	x, y := argFloat(args, "x", -1), argFloat(args, "y", -1)
	if x < 0 || y < 0 {
		return errorResult("click needs x and y in canvas pixels"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "click", X: x, Y: y})
	if err != nil {
		return s.headlessFailure(sess, "click", err), nil
	}
	if !rep.OK {
		return errorResult("click refused: %s", rep.Error), nil
	}
	if rep.Hit == "" {
		return textResult("click (%.0f, %.0f): nothing there (no widget under that point)", x, y), nil
	}
	if rep.HitValue != "" {
		return textResult("click (%.0f, %.0f): %s, now %s (focus %s)", x, y, rep.Hit, rep.HitValue, orNone(rep.Focused)), nil
	}
	return textResult("click (%.0f, %.0f): %s (focus %s)", x, y, rep.Hit, orNone(rep.Focused)), nil
}

func (s *Server) toolHeadlessDrag(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	x, y := argFloat(args, "x", -1), argFloat(args, "y", -1)
	x2, y2 := argFloat(args, "x2", -1), argFloat(args, "y2", -1)
	for _, v := range []float64{x, y, x2, y2} {
		if v < 0 {
			return errorResult("drag needs x, y (press) and x2, y2 (release) in canvas pixels"), nil
		}
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "drag", X: x, Y: y, X2: x2, Y2: y2})
	if err != nil {
		return s.headlessFailure(sess, "drag", err), nil
	}
	if !rep.OK {
		return errorResult("drag refused: %s", rep.Error), nil
	}
	if rep.Hit == "" {
		return textResult("drag (%.0f, %.0f) -> (%.0f, %.0f): released over nothing", x, y, x2, y2), nil
	}
	if rep.HitValue != "" {
		return textResult("drag (%.0f, %.0f) -> (%.0f, %.0f): dropped on %s, now %s",
			x, y, x2, y2, rep.Hit, rep.HitValue), nil
	}
	return textResult("drag (%.0f, %.0f) -> (%.0f, %.0f): dropped on %s", x, y, x2, y2, rep.Hit), nil
}

func (s *Server) toolHeadlessScroll(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	x, y := argFloat(args, "x", -1), argFloat(args, "y", -1)
	dy := argFloat(args, "dy", 0)
	if x < 0 || y < 0 || dy == 0 {
		return errorResult("scroll needs x, y and a non-zero dy"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "scroll", X: x, Y: y, DY: dy})
	if err != nil {
		return s.headlessFailure(sess, "scroll", err), nil
	}
	if !rep.OK {
		return errorResult("scroll refused: %s", rep.Error), nil
	}
	if rep.Hit == "" {
		return textResult("scroll %+.0f at (%.0f, %.0f): nothing under the pointer scrolled", dy, x, y), nil
	}
	if rep.HitValue != "" {
		return textResult("scroll %+.0f at (%.0f, %.0f): %s now %s", dy, x, y, rep.Hit, rep.HitValue), nil
	}
	return textResult("scroll %+.0f at (%.0f, %.0f): %s moved", dy, x, y, rep.Hit), nil
}

func (s *Server) toolHeadlessType(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	text, _ := args["text"].(string)
	if text == "" {
		return errorResult("type needs a non-empty text"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "type", Text: text})
	if err != nil {
		return s.headlessFailure(sess, "type", err), nil
	}
	if !rep.OK {
		return errorResult("type refused: %s", rep.Error), nil
	}
	if rep.Hit != "" {
		return textResult("typed %q; focus is on %s", text, rep.Hit), nil
	}
	return textResult("typed %q", text), nil
}

func (s *Server) toolHeadlessHover(_ context.Context, args map[string]any) (*callResult, error) {
	sess := s.headless()
	if sess == nil {
		return errorResult("no game is running: call fox_headless_start first"), nil
	}
	x, y := argFloat(args, "x", -1), argFloat(args, "y", -1)
	if x < 0 || y < 0 {
		return errorResult("hover needs x and y in canvas pixels"), nil
	}
	rep, err := callWithTimeout(sess, headless.Request{Cmd: "hover", X: x, Y: y})
	if err != nil {
		return s.headlessFailure(sess, "hover", err), nil
	}
	if !rep.OK {
		return errorResult("hover refused: %s", rep.Error), nil
	}
	if rep.Hit == "" {
		return textResult("hover (%.0f, %.0f): nothing there", x, y), nil
	}
	return textResult("hover (%.0f, %.0f): %s", x, y, rep.Hit), nil
}

// orNone keeps a printed name readable when there is none.
// formatDialogue renders one node as the three lines a caller needs: where the
// conversation is, what the player can read right now, and what to answer with.
// The visible text is quoted as it stands — a typewriter halfway through a line
// is a fact worth seeing, not a detail to hide behind the full paragraph.
func formatDialogue(game string, st *headless.DialogueState) string {
	if st == nil || !st.Open {
		return "no conversation is open"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s/%s", game, st.Script, st.Node)
	if st.Speaker != "" {
		fmt.Fprintf(&b, " — %s", st.Speaker)
	}
	b.WriteString("\n")
	if st.Text != "" {
		fmt.Fprintf(&b, "  \"%s\"", st.Text)
	}
	if st.Typing {
		b.WriteString(" (still typing; advance finishes the line)")
	} else {
		b.WriteString(" (complete)")
	}
	if len(st.Choices) > 0 {
		b.WriteString("\n  choices:")
		for i, c := range st.Choices {
			fmt.Fprintf(&b, "\n   %d) %s", i, c)
		}
	}
	return b.String()
}

func orNone(name string) string {
	if name == "" {
		return "(none)"
	}
	return name
}

func (s *Server) headlessFailure(sess *session, what string, err error) *callResult {
	tail := sess.stderr.String()
	if tail == "" {
		tail = "(stderr empty)"
	}
	return &callResult{IsError: true, Content: []content{{Type: "text", Text: fmt.Sprintf(
		"%s failed: %v\nhost log:\n%s", what, err, truncate(tail, 20, 3000))}}}
}

// callWithTimeout runs one protocol call with a deadline. A host that stopped
// answering must not hold a tool call open until the server's own timeout.
func callWithTimeout(sess *session, req headless.Request) (headless.Reply, error) {
	type outcome struct {
		rep headless.Reply
		err error
	}
	ch := make(chan outcome, 1)
	go func() {
		rep, err := sess.cli.Call(req)
		ch <- outcome{rep, err}
	}()
	select {
	case out := <-ch:
		return out.rep, out.err
	case <-time.After(callTimeout):
		return headless.Reply{}, fmt.Errorf("no reply within %s", callTimeout)
	}
}

// stopSession quits politely, then insists. The polite quit flushes whatever the
// host was writing; the kill covers a host that is wedged inside a step.
func stopSession(sess *session) {
	done := make(chan struct{})
	go func() {
		_, _ = sess.cli.Call(headless.Request{Cmd: "quit"})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	_ = sess.cmd.Process.Kill()
	_ = sess.cmd.Wait()
}

// compactJSON renders a scene document on one line, trimmed: enough to see the
// numbers, short enough to read in a tool result.
func compactJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return "(unencodable)"
	}
	return truncate(string(data), 0, 900)
}

// argFloat reads a number argument, accepting both 240 and 240.0.
func argFloat(args map[string]any, key string, def float64) float64 {
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case string:
		var f float64
		if _, err := fmt.Sscanf(n, "%g", &f); err == nil {
			return f
		}
	}
	return def
}

// number turns a decoded JSON value into an int, for nested objects.
func number(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

// clipArg reads the crop either as a nested object or as flat x/y/w/h/scale.
func clipArg(args map[string]any) *headless.Clip {
	if m, ok := args["clip"].(map[string]any); ok {
		return &headless.Clip{
			X: number(m["x"]), Y: number(m["y"]),
			W: number(m["w"]), H: number(m["h"]),
			Scale: number(m["scale"]),
		}
	}
	w, h := argInt(args, "w", 0), argInt(args, "h", 0)
	if w <= 0 || h <= 0 {
		return nil
	}
	return &headless.Clip{X: argInt(args, "x", 0), Y: argInt(args, "y", 0), W: w, H: h, Scale: argInt(args, "scale", 1)}
}

// scriptArg reads the shot tape: a list of {cmd, n, action, down} objects.
func scriptArg(args map[string]any) []headless.Request {
	list, ok := args["script"].([]any)
	if !ok {
		return nil
	}
	out := make([]headless.Request, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		req := headless.Request{
			Cmd:    strOf(m["cmd"]),
			N:      number(m["n"]),
			Action: strOf(m["action"]),
		}
		if v, ok := m["down"].(bool); ok {
			down := v
			req.Down = &down
		}
		out = append(out, req)
	}
	return out
}

func strOf(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// scriptProp and clipProp describe the nested object arguments for tools/list.
func scriptProp(desc string) map[string]any {
	return map[string]any{
		"type":        "array",
		"description": desc,
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"cmd":    map[string]any{"type": "string", "description": "step, press, hold or input"},
				"n":      map[string]any{"type": "integer", "description": "frames for step/hold"},
				"action": map[string]any{"type": "string", "description": "action name for press/hold/input"},
				"down":   map[string]any{"type": "boolean", "description": "state for input"},
			},
		},
	}
}

func clipProp() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "crop of the canvas: {x, y, w, h, scale}; scale magnifies with nearest neighbour",
		"properties": map[string]any{
			"x":     map[string]any{"type": "integer"},
			"y":     map[string]any{"type": "integer"},
			"w":     map[string]any{"type": "integer"},
			"h":     map[string]any{"type": "integer"},
			"scale": map[string]any{"type": "integer"},
		},
	}
}

// formatEdit renders an edit reply for a model: the document set when listing,
// the value a get produced, and always whether the document is dirty and where it
// would save to. "ok" alone would hide the difference between an edit that lives
// in memory and one on disk.
// formatInspect prints the inspector's answer the way a reader wants it: objects
// with their numbers for tree, one path per line for paths, and a value for
// get/set/call. Undo says what it restored, not just that it worked.
func formatInspect(verb string, rep headless.Reply) string {
	var b strings.Builder
	switch verb {
	case "tree", "paths":
		if verb == "tree" {
			// The reply crossed a process boundary as JSON, so the objects come back
			// as maps; decode them into the typed view the formatter wants.
			var objs []inspect.ObjectInfo
			if raw, err := json.Marshal(rep.Tree); err == nil {
				_ = json.Unmarshal(raw, &objs)
			}
			if len(objs) > 0 {
				for _, o := range objs {
					fmt.Fprintf(&b, "%s", o.Path)
					if o.Doc != "" {
						fmt.Fprintf(&b, " — %s", o.Doc)
					}
					b.WriteString("\n")
					for _, f := range o.Fields {
						v, _ := json.Marshal(f.Value)
						mark := ""
						if f.ReadOnly {
							mark = "  (read-only)"
						}
						fmt.Fprintf(&b, "  %-14s %-6s %s%s\n", f.Name, f.Kind, v, mark)
					}
					for _, a := range o.Actions {
						fmt.Fprintf(&b, "  action %s", a.Name)
						if a.Doc != "" {
							fmt.Fprintf(&b, " — %s", a.Doc)
						}
						b.WriteString("\n")
					}
				}
			} else if rep.Tree != nil {
				v, _ := json.MarshalIndent(rep.Tree, "", "  ")
				b.Write(v)
				b.WriteString("\n")
			}
			fmt.Fprintf(&b, "undo depth %d\n", rep.UndoDepth)
		}
		for _, p := range rep.Paths {
			b.WriteString(p)
			b.WriteString("\n")
		}
		if verb == "paths" && len(rep.Paths) == 0 {
			b.WriteString("(no writable paths)\n")
		}
	case "undo":
		if rep.UndoneOK {
			fmt.Fprintf(&b, "undid %s (undo depth %d)\n", rep.Undone, rep.UndoDepth)
		} else {
			b.WriteString("nothing to undo\n")
		}
	default: // get, set, call
		v, _ := json.Marshal(rep.Field)
		fmt.Fprintf(&b, "%s = %s", rep.Path, v)
		if verb != "get" {
			fmt.Fprintf(&b, "  (undo depth %d)", rep.UndoDepth)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func formatEdit(rep headless.Reply) string {
	var b strings.Builder
	if rep.Doc != nil {
		fmt.Fprintf(&b, "%s", rep.Doc.ID)
		if rep.Path != "" {
			fmt.Fprintf(&b, " · %s", rep.Path)
		}
		if rep.Field != nil {
			v, _ := json.Marshal(rep.Field)
			fmt.Fprintf(&b, " = %s", v)
		}
		if rep.Doc.Dirty {
			b.WriteString("  [dirty]")
		}
		if rep.Doc.File != "" {
			fmt.Fprintf(&b, "  (%s)", rep.Doc.File)
		}
		b.WriteString("\n")
	}
	if rep.Text != "" {
		b.WriteString(rep.Text)
		b.WriteString("\n")
	}
	if len(rep.Docs) > 0 {
		for _, d := range rep.Docs {
			state := "clean"
			if d.Dirty {
				state = "dirty"
			}
			file := d.File
			if file == "" {
				file = "generated"
			}
			fmt.Fprintf(&b, "%s — %s, %d values, %s, %s\n", d.ID, d.Doc, d.Nodes, state, file)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
