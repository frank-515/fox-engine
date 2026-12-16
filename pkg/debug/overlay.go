// Package debug provides the in-game developer overlay: frame timing, FPS,
// simulation state. It draws into the logical canvas so it scales with the
// game like everything else.
package debug

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/meminfo"
)

// Priority is high so the overlay draws above every other module.
const Priority = 1000

// Section is one named block of text a game contributes to the F3 panel: the
// scene tree, the live audio voices, the counts the loader is holding.
//
// It is a function rather than a string because the panel must show this frame's
// numbers, not the numbers of whatever frame last pushed a string.
type Section struct {
	Title string
	Lines func() []string
}

// Overlay renders the debug panel.
//
// F1 hides and shows the panel, F3 switches the detail panel: the sections games
// register, which is where "why is it slow" and "what is alive" get answered. Two
// keys and not one because a timing panel is cheap and always useful, while a
// scene tree of 200 entities is noise until something is wrong.
//
// It uses Ebiten's built-in bitmap font on purpose: a debug panel that needs the
// game's font assets cannot be trusted to draw when the font is the thing that
// broke.
type Overlay struct {
	Visible bool
	// Details is the F3 panel: registered sections, drawn under the timings.
	Details bool
	// Left is the offset from the canvas origin.
	Left, Top int
	// Frozen replaces the timing numbers with fixed text. Set it when a run must
	// be reproducible — a captured baseline, a headless/window parity check — so
	// the picture does not encode how long this machine took to draw it. The
	// panel keeps its shape (same lines, same width) so the screenshot still
	// proves the panel draws; it just stops proving how fast the box is.
	Frozen bool

	sections []Section

	// last is the frame stats the panel showed, kept for Dump.
	last      *engine.FrameStats
	lastAlpha float64
	lastScale int

	// mem is the last memory sample and how often it refreshes. ReadMemStats
	// stops the world for a few microseconds, which is invisible once a second
	// and measurable sixty times a second — an instrument that changes the thing
	// it measures.
	mem      meminfo.Snapshot
	memEvery int
	memAt    int
	memSeen  bool
}

// New creates an overlay that starts visible.
func New() *Overlay {
	return &Overlay{Visible: true, Left: 4, Top: 4}
}

// Name implements engine.Module.
func (o *Overlay) Name() string { return "debug.overlay" }

// Priority implements engine.Module.
func (o *Overlay) Priority() int { return Priority }

// AddSection registers an F3 block. Registering after the first frame is fine;
// the panel reads the list every frame.
func (o *Overlay) AddSection(s Section) {
	o.sections = append(o.sections, s)
}

// Toggle flips the panel, as F1 does. Tests and tools use it directly.
func (o *Overlay) Toggle() { o.Visible = !o.Visible }

// ToggleDetails flips the F3 panel, as F3 does.
func (o *Overlay) ToggleDetails() { o.Details = !o.Details }

// Update toggles the overlay with F1 and the detail panel with F3.
func (o *Overlay) Update(c *engine.Ctx) {
	if inpututil.IsKeyJustPressed(ebiten.KeyF1) {
		o.Toggle()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
		o.ToggleDetails()
	}
	// Memory is sampled only while the detail panel is open: closed panels must
	// not cost anything, and a game that never presses F3 must never pay for
	// ReadMemStats.
	if o.Details && !o.Frozen {
		every := o.memEvery
		if every <= 0 {
			every = 30
		}
		// c is always non-nil when the engine calls this; the tools construct the
		// overlay directly and pass nil, and a nil frame number is simply "sample
		// now".
		frame := 0
		if c != nil && c.Frame != nil {
			frame = int(c.Frame.TotalSteps)
		}
		if !o.memSeen || frame-o.memAt >= every || frame < o.memAt {
			o.mem = meminfo.Read()
			o.mem.Frame = frame
			o.memAt, o.memSeen = frame, true
		}
	}
}

// Memory is the last sample the panel took. Tools read it instead of calling
// ReadMemStats themselves, so "what F3 shows" and "what the tool reports" are the
// same reading.
func (o *Overlay) Memory() meminfo.Snapshot { return o.mem }

// Dump is what the panel is showing, as lines. It is the headless answer to
// "what does F3 look like right now": a tool can read the same text a player sees
// without a screenshot and without a vision model.
func (o *Overlay) Dump() []string {
	if o == nil || !o.Visible {
		return nil
	}
	out := append([]string(nil), o.timings()...)
	if !o.Details {
		return out
	}
	// Memory first and always: every game that presses F3 wants to know whether
	// it is leaking, and none of them would remember to register the section.
	out = append(out, "[mem]")
	if o.Frozen {
		out = append(out, meminfo.FrozenLines()...)
	} else if o.memSeen {
		out = append(out, o.mem.Lines()...)
	} else {
		out = append(out, meminfo.Read().Lines()...)
	}
	for _, s := range o.sections {
		out = append(out, "["+s.Title+"]")
		if s.Lines != nil {
			out = append(out, s.Lines()...)
		}
	}
	return out
}

// timings is the always-on half of the panel.
func (o *Overlay) timings() []string {
	if o.Frozen {
		// Same seven lines, same columns, no clock. The dashing is deliberate: a
		// number here would be a lie that changes run to run.
		return []string{
			"FPS  60.0   steps 1",
			"fixed      -- ms",
			"update     -- ms",
			"draw       -- ms",
			"present    -- ms",
			"alpha 0.00   scale 3x",
			"F1 hide   F3 " + map[bool]string{true: "less", false: "detail"}[o.Details],
		}
	}
	f := engine.FrameStats{}
	if o.last != nil {
		f = *o.last
	}
	return []string{
		fmt.Sprintf("FPS %5.1f   steps %d", f.FPS, f.Steps),
		fmt.Sprintf("fixed   %5.2f ms", f.FixedMS),
		fmt.Sprintf("update  %5.2f ms", f.UpdateMS),
		fmt.Sprintf("draw    %5.2f ms", f.DrawMS),
		fmt.Sprintf("present %5.2f ms", f.PresentMS),
		fmt.Sprintf("alpha %.2f   scale %dx", o.lastAlpha, o.lastScale),
		fmt.Sprintf("F1 hide   F3 %s", map[bool]string{true: "less", false: "detail"}[o.Details]),
	}
}

// Draw renders the panel text.
func (o *Overlay) Draw(c *engine.Ctx, dst *ebiten.Image) {
	if !o.Visible || dst == nil {
		return
	}
	// Remember the numbers so Dump can report what Draw drew, instead of
	// re-deriving a panel from a context it does not have.
	o.last, o.lastAlpha, o.lastScale = c.Frame, c.Clock.Alpha, c.Screen.Scale
	y := o.Top
	for _, line := range o.Dump() {
		ebitenutil.DebugPrintAt(dst, line, o.Left, y)
		y += 16
	}
}
