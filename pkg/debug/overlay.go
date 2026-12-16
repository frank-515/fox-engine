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
)

// Priority is high so the overlay draws above every other module.
const Priority = 1000

// Overlay renders the debug panel. Toggle it with F1.
//
// It uses Ebiten's built-in bitmap font on purpose: this phase must run
// without any external asset, and ASCII is all the panel needs. The Chinese
// pixel font arrives in phase 2 together with the text layer.
type Overlay struct {
	Visible bool
	// Left is the offset from the canvas origin.
	Left, Top int
}

// New creates an overlay that starts visible.
func New() *Overlay {
	return &Overlay{Visible: true, Left: 4, Top: 4}
}

// Name implements engine.Module.
func (o *Overlay) Name() string { return "debug.overlay" }

// Priority implements engine.Module.
func (o *Overlay) Priority() int { return Priority }

// Update toggles the overlay with F1.
func (o *Overlay) Update(c *engine.Ctx) {
	if inpututil.IsKeyJustPressed(ebiten.KeyF1) {
		o.Visible = !o.Visible
	}
}

// Draw renders the panel text.
func (o *Overlay) Draw(c *engine.Ctx, dst *ebiten.Image) {
	if !o.Visible || dst == nil {
		return
	}
	f := c.Frame
	text := fmt.Sprintf(
		"FPS %5.1f   steps %d\n"+
			"fixed   %5.2f ms\n"+
			"update  %5.2f ms\n"+
			"draw    %5.2f ms\n"+
			"present %5.2f ms\n"+
			"alpha %.2f   scale %dx\n"+
			"F1 hide",
		f.FPS, f.Steps,
		f.FixedMS, f.UpdateMS, f.DrawMS, f.PresentMS,
		c.Clock.Alpha, c.Screen.Scale,
	)
	ebitenutil.DebugPrintAt(dst, text, o.Left, o.Top)
}
