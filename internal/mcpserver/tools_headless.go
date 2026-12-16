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

	"github.com/frank-515/fox-engine/pkg/headless"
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
				"game":    strProp("which demo to host: platformer (default) or topdown"),
				"auto":    boolProp("let the demo play itself (topdown: walk and shoot)", false),
				"hud":     boolProp("draw the shooter's readout panel (topdown only)", true),
				"assets":  strProp("asset directory for topdown; default examples/topdown/assets"),
				"rebuild": boolProp("force a rebuild of dist/fox-headless", false),
				"tps":     intProp("Ebiten updates per second; commands are batched, so this barely matters", 60),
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
	if game != "platformer" && game != "topdown" {
		return errorResult("unknown game %q: pick platformer or topdown", game), nil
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
		fmt.Fprintf(&b, "  %3d  %-14s layer %2d sortY %6.1f pos (%.0f, %.0f) bounds [%.0f, %.0f, %.0fx%.0f]",
			i, name, sp.Layer, sp.SortY, sp.Pos[0], sp.Pos[1],
			sp.Bounds[0], sp.Bounds[1], sp.Bounds[2], sp.Bounds[3])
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
