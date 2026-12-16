package main

import (
	"fmt"
	"image/color"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank515/fox-engine/pkg/camera"
	"github.com/frank515/fox-engine/pkg/engine"
	"github.com/frank515/fox-engine/pkg/render"
	"github.com/frank515/fox-engine/pkg/text"
)

const hudPriority = 700

var (
	colPanel  = color.RGBA{R: 12, G: 10, B: 16, A: 200}
	colText   = color.RGBA{R: 240, G: 232, B: 214, A: 255}
	colAccent = color.RGBA{R: 255, G: 168, B: 76, A: 255}
)

// hud draws the Chinese readout in screen space, above the sprites and below
// the developer overlay. It exists to prove three things at once: the pixel font
// renders real Chinese, the renderer reports what it did, and the camera exposes
// its state without exposing its internals.
type hud struct {
	cam  *camera.Camera
	rd   *render.Renderer
	game *game
	font *text.Font
}

func newHUD(cam *camera.Camera, rd *render.Renderer, g *game) *hud {
	return &hud{cam: cam, rd: rd, game: g}
}

func (h *hud) Name() string  { return "game.hud" }
func (h *hud) Priority() int { return hudPriority }

func (h *hud) Init(_ *engine.Ctx) error {
	f, err := loadFont()
	if err != nil {
		return fmt.Errorf("hud: load font: %w", err)
	}
	h.font = f
	log.Printf("hud: font ready, line spacing %.1fpx", f.LineSpacing)
	return nil
}

func (h *hud) Draw(c *engine.Ctx, dst *ebiten.Image) {
	if dst == nil || h.font == nil {
		return
	}

	const (
		padX = 5.0
		padY = 4.0
	)
	lines := [...]struct {
		s   string
		clr color.Color
	}{
		{fmt.Sprintf("精灵 %d   绘制 %d   剔除 %d", h.rd.Queued, h.rd.Drawn, h.rd.Culled), colText},
		{fmt.Sprintf("实体 %d   碰撞体 %d   子弹 %d   接触 %d",
			h.game.world.Len(), h.game.space.Len(), h.game.bulletsN, h.game.contacts), colText},
		{fmt.Sprintf("箱 %d   击碎 %d   撞墙 %d   输入 %s",
			h.game.cratesN, h.game.shots, h.game.hits, h.game.in.Device()), colText},
		{"WASD 移动 / 空格射击 / F1 帧面板 / F2 线框", colAccent},
	}

	// Size the panel to the text instead of guessing a width: a longer reading
	// or a wider font must not spill outside the box.
	textW := 0.0
	for _, l := range lines {
		if w, _ := h.font.Measure(l.s); w > textW {
			textW = w
		}
	}
	panelW := textW + padX*2
	panelH := h.font.LineSpacing*float64(len(lines)) + padY*2
	x := 4.0
	y := float64(c.Screen.H) - panelH - 4

	vector.DrawFilledRect(dst, float32(x), float32(y), float32(panelW), float32(panelH), colPanel, false)

	ty := y + padY
	for _, l := range lines {
		h.font.Draw(dst, l.s, x+padX, ty, l.clr)
		ty += h.font.LineSpacing
	}
}
