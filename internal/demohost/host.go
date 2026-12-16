// Package demohost is the glue every demo used to write by hand.
//
// A demo is a game: it names itself, steps its engine, draws a frame and
// describes its state. Everything else a headless host needs — the frame loop
// that feeds synthetic input first and draws after, the widget-tree dump, the
// click/hover/drag/scroll gestures, the capture pair — is the same for every
// demo, so it lives here once instead of five times.
//
// The split is deliberate:
//
//   - Game is what only the demo can answer (Name, Size, Snapshot, Reset…).
//   - UI is the extra a widget demo has: a Scene and an input sink.
//   - Host turns either one into the full headless.World contract.
//
// A demo therefore implements four small methods (TakeInput, Push, Advance,
// Buffer) and its real work; Host owns the protocol shape.
package demohost

import (
	"encoding/json"
	"fmt"
	"image"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank-515/fox-engine/pkg/headless"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// Game is the part of a demo a headless host cannot know.
type Game interface {
	// Name identifies the game in "hello" and in error messages.
	Name() string
	// Size is the logical canvas.
	Size() (int, int)
	// Advance steps the engine by dt and draws one frame into Buffer.
	//
	// Drawing every step is the contract, not wasted work: modules push sprites
	// during Update and the renderer clears the queue during Draw, so a step
	// without a draw would leave this frame's sprites to be drawn again with the
	// next one.
	Advance(dt float64) (int, error)
	// Buffer is the canvas the last Advance drew into.
	Buffer() *ebiten.Image
	// Snapshot is the scene document: JSON-able data an agent reads.
	Snapshot() (any, error)
	// SetAction presses or releases one named action, as the keyboard would.
	SetAction(name string, down bool) error
	// Actions lists the action names this game accepts.
	Actions() []string
	// Reset returns to the state the world started in.
	Reset() error
}

// UI is a game whose interface is a widget tree. A demo that implements it gets
// the ui, click, hover, drag and scroll commands for free.
type UI interface {
	Game
	// Scene is the widget tree the dump and the gestures work on.
	Scene() *ui.Scene
	// TakeInput returns the input edges collected since the last frame and
	// clears them, so a key pressed between two steps is applied exactly once.
	TakeInput() ui.Input
	// Push feeds one frame of intent and returns the widget it landed on.
	Push(in ui.Input) *ui.Node
}

// Host adapts a Game to headless.World and, when the game has widgets, to the
// Interactive, Dragger and Scroller interfaces the protocol looks for.
//
// The pointer is Host state, not demo state: gestures move it, every step hands
// it to the demo, and a demo never has to remember where the mouse was.
type Host struct {
	game    Game
	ui      UI // nil when the game has no widget tree
	pointer image.Point
}

// New wraps a game. The game keeps ownership of its world; the host owns the
// protocol.
//
// The returned type is chosen by the game: a widget demo gets a *UIHost (the
// gesture commands), a sprite demo gets a plain *Host. That is what keeps "this
// world has no UI layer" true for a sprite demo instead of turning it into an
// interactive world with zero widgets.
func New(g Game) headless.World {
	// A harness knows where its pointer is and a window does not: point every
	// input adapter (the widget scene and the pause screen) at this host's
	// pointer, so a gesture moves both and a screenshot never inherits the OS
	// cursor's position. The window demos do not go through here and keep the
	// real mouse; -1,-1 is off the canvas, which is what "nobody is pointing"
	// means to a widget.
	h := &Host{game: g, pointer: image.Pt(-1, -1)}
	Cursor = func() (image.Point, bool) { return h.pointer, true }
	if u, ok := g.(UI); ok {
		h.ui = u
		return &UIHost{Host: h}
	}
	return h
}

// Game returns the wrapped demo, for a capture hook or a caller that needs a
// demo-specific method.
func (h *Host) Game() Game { return h.game }

// Unwrap hands the demo back to the protocol's capability lookup, so an
// optional interface the demo implements (a draw-order description, typing) is
// a capability of the host without the host re-declaring it.
func (h *Host) Unwrap() any { return h.game }

// ---------------------------------------------------------------------------
// headless.World

func (h *Host) Name() string     { return h.game.Name() }
func (h *Host) Size() (int, int) { return h.game.Size() }

// Step feeds the pending input, then advances and draws.
func (h *Host) Step(dt float64) (int, error) {
	if h.ui != nil {
		in := h.ui.TakeInput()
		in.Mouse = h.pointer
		h.ui.Push(in)
	}
	return h.game.Advance(dt)
}

// Frame is the last drawn canvas. A nil buffer means the engine never drew,
// which is a host bug, not an empty frame.
func (h *Host) Frame() (*ebiten.Image, error) {
	if img := h.game.Buffer(); img != nil {
		return img, nil
	}
	return nil, fmt.Errorf("%s: no logical canvas", h.game.Name())
}

func (h *Host) Snapshot() (any, error) { return h.game.Snapshot() }

// spriteSource is a game that draws sprites; a widget-only demo does not
// implement it at all, which is a better answer than returning an empty slice.
type spriteSource interface {
	Sprites() []headless.Sprite
}

func (h *Host) Sprites() []headless.Sprite {
	if s, ok := h.game.(spriteSource); ok {
		return s.Sprites()
	}
	return nil
}

func (h *Host) SetAction(name string, down bool) error { return h.game.SetAction(name, down) }
func (h *Host) Actions() []string                      { return h.game.Actions() }

// Reset clears the pointer too: a gesture that survives a reset would leave the
// first frame of the new run hovering something the caller never pointed at.
func (h *Host) Reset() error {
	h.pointer = image.Pt(-1, -1)
	return h.game.Reset()
}

// Close releases whatever the demo holds, if it holds anything. The host
// forwards it so a caller's "close the world when done" keeps working through
// the wrapper.
func (h *Host) Close() error {
	if c, ok := h.game.(interface{ Close() error }); ok {
		return c.Close()
	}
	return nil
}

// ---------------------------------------------------------------------------
// headless.Interactive / Dragger / Scroller

// UIHost is a Host whose demo has a widget tree: the gestures the protocol
// looks for live only here, so their presence is the answer to "does this world
// have a UI layer".
type UIHost struct {
	*Host
}

// UINodes dumps the widget tree in draw order.
func (h *UIHost) UINodes() []headless.UINode { return Nodes(h.ui.Scene()) }

// UIClick presses and releases at one point: one frame with the button down,
// one with it up, which is what the scene's edge detection expects.
func (h *UIHost) UIClick(x, y float64) (string, error) {
	h.pointer = image.Pt(int(x), int(y))
	hit := h.ui.Push(ui.Input{Mouse: h.pointer, Pressed: true, Down: true, Released: true})
	if hit == nil {
		return "", nil
	}
	return hit.Name, nil
}

// UIHover moves the pointer without pressing.
func (h *UIHost) UIHover(x, y float64) error {
	h.pointer = image.Pt(int(x), int(y))
	h.ui.Scene().Hover(x, y)
	return nil
}

// UIDrag presses, moves in four steps and releases: the intermediate points are
// what turn a press into a drag, so a single jump would be seen as a teleport.
func (h *UIHost) UIDrag(x1, y1, x2, y2 float64) (string, error) {
	from := image.Pt(int(x1), int(y1))
	to := image.Pt(int(x2), int(y2))
	h.ui.Push(ui.Input{Mouse: from, Pressed: true, Down: true})
	for i := 1; i <= 3; i++ {
		p := image.Pt(
			from.X+(to.X-from.X)*i/4,
			from.Y+(to.Y-from.Y)*i/4)
		h.ui.Push(ui.Input{Mouse: p, Down: true})
	}
	h.pointer = to
	hit := h.ui.Push(ui.Input{Mouse: to, Released: true})
	if hit == nil {
		return "", nil
	}
	return hit.Name, nil
}

// UIScroll turns the wheel at one point.
func (h *UIHost) UIScroll(x, y, dy float64) error {
	h.pointer = image.Pt(int(x), int(y))
	h.ui.Push(ui.Input{Mouse: h.pointer, Wheel: dy})
	return nil
}

// ---------------------------------------------------------------------------
// shared helpers

// Nodes dumps a scene in draw order with absolute rectangles.
//
// One dump, five callers: the headless "ui" command, the MCP tree tool, the
// capture file and any test that wants to see the tree.
func Nodes(s *ui.Scene) []headless.UINode {
	if s == nil {
		return nil
	}
	focused := ""
	if n := s.Focused(); n != nil {
		focused = n.Name
	}
	hovered := s.Hovered()
	out := make([]headless.UINode, 0, 48)
	order := 0
	s.WalkDepth(func(n *ui.Node, abs image.Rectangle, depth int) {
		parent := ""
		if n.Parent != nil {
			parent = n.Parent.Name
		}
		out = append(out, headless.UINode{
			Order:     order,
			Name:      n.Name,
			Kind:      string(n.Kind),
			Parent:    parent,
			Depth:     depth,
			Rect:      [4]float64{float64(abs.Min.X), float64(abs.Min.Y), float64(abs.Dx()), float64(abs.Dy())},
			Text:      n.Text,
			Value:     n.Summary(),
			Scroll:    int(n.Scroll),
			Focused:   n.Name == focused && focused != "",
			Hovered:   n == hovered,
			Enabled:   !n.Disabled && !n.Hidden,
			Focusable: n.Focusable(),
		})
		order++
	})
	return out
}

// Keys returns the JSON field paths of a typed snapshot, sorted, with nested
// objects flattened ("world.anim_frame").
//
// It is the other half of the schema test: a demo declares the fields its scene
// document promises (SnapshotKeys), and a unit test marshals the struct and
// compares. Renaming a field without updating the promise now fails a test
// instead of silently returning 0 to an agent.
func Keys(doc any) ([]string, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("snapshot is not a JSON object: %w", err)
	}
	var out []string
	flatten(&out, "", m)
	sort.Strings(out)
	return out, nil
}

// flatten walks into nested objects and records a dotted path for every leaf.
func flatten(out *[]string, prefix string, v any) {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		// An empty object is still a field: "state": {} must not vanish from
		// the schema just because this frame had nothing to say.
		if prefix != "" {
			*out = append(*out, prefix)
		}
		return
	}
	for k, child := range m {
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}
		flatten(out, path, child)
	}
}
