package main

import (
	"fmt"
	"image/color"
	"log"
	"os"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank515/fox-engine/pkg/assets"
	"github.com/frank515/fox-engine/pkg/camera"
	"github.com/frank515/fox-engine/pkg/engine"
	"github.com/frank515/fox-engine/pkg/render"
	"github.com/frank515/fox-engine/pkg/text"
)

const hudPriority = 700

// shortChange trims the asset path to its last element: the HUD line has room for
// one file name, and the full path is in the log.
func shortChange(s string) string {
	if s == "" {
		return "无变化"
	}
	if i := strings.LastIndexByte(s, '/'); i >= 0 && i+1 < len(s) {
		return s[i+1:]
	}
	return s
}

var (
	colPanel  = color.RGBA{R: 12, G: 10, B: 16, A: 200}
	colText   = color.RGBA{R: 240, G: 232, B: 214, A: 255}
	colAccent = color.RGBA{R: 255, G: 168, B: 76, A: 255}
)

// muteWord, musicWord and stopWord turn mixer state into one word each: the HUD
// line has room for three facts, not three sentences.
func muteWord(muted bool) string {
	if muted {
		return "静音"
	}
	return "开"
}

func musicWord(name string) string {
	if name == "" {
		return "无"
	}
	return name
}

func stopWord(active bool) string {
	if active {
		return "顿"
	}
	return "-"
}

// hud draws the Chinese readout in screen space, above the sprites and below
// the developer overlay. It exists to prove three things at once: the pixel font
// renders real Chinese, the renderer reports what it did, and the camera exposes
// its state without exposing its internals.
type hud struct {
	cam  *camera.Camera
	rd   *render.Renderer
	game *game
	as   *assets.Loader
	font *text.Font
	ver  uint64 // asset version the current face was built from

	// panel can be switched off with FOX_HUD=0. A capture then shows the game
	// instead of the game plus a panel over the middle of the screen, which
	// matters when the picture is meant for a vision model.
	panel bool
}

func newHUD(cam *camera.Camera, rd *render.Renderer, g *game, as *assets.Loader) *hud {
	return &hud{cam: cam, rd: rd, game: g, as: as, panel: os.Getenv("FOX_HUD") != "0"}
}

func (h *hud) Name() string  { return "game.hud" }
func (h *hud) Priority() int { return hudPriority }

func (h *hud) Init(_ *engine.Ctx) error {
	// The font is an asset like any other now: it comes from the manifest, so a
	// packed build and a source checkout load it the same way.
	if err := h.buildFont(); err != nil {
		return err
	}
	f := h.font
	log.Printf("hud: font ready, line spacing %.1fpx", f.LineSpacing)
	return nil
}

// buildFont turns the loaded bytes into a drawable face. Textures reload
// themselves in place; a font cannot, so the owner rebuilds it when the asset
// version moves. That is the whole hot-reload story for fonts.
func (h *hud) buildFont() error {
	data, size, err := h.as.FontData(assetFont)
	if err != nil {
		return fmt.Errorf("hud: font asset: %w", err)
	}
	f, err := text.LoadBytes(data, size)
	if err != nil {
		return fmt.Errorf("hud: build font: %w", err)
	}
	h.font, h.ver = f, h.as.Version(assetFont)
	return nil
}

func (h *hud) Draw(c *engine.Ctx, dst *ebiten.Image) {
	if dst == nil {
		return
	}
	if v := h.as.Version(assetFont); v != h.ver {
		if err := h.buildFont(); err != nil {
			log.Printf("hud: %v", err)
		}
	}
	if h.font == nil {
		return
	}

	h.drawNumbers(dst)
	if !h.panel {
		return
	}

	// One Stats() call feeds the audio line; it is a snapshot, not a live view.
	st := h.game.au.Stats()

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
			h.game.cratesN, h.game.broken, h.game.wallHits, h.game.in.Device()), colText},
		{fmt.Sprintf("资源 %d 个 %.0fKB   重载 %d %s   %s",
			h.as.Count(), float64(h.as.Bytes())/1024, h.as.Reloads, h.game.hotMode,
			shortChange(h.game.lastPoll)), colText},
		{fmt.Sprintf("粒子 %d   飘字 %d   击倒 %d", h.game.fx.Len(), h.game.nums.Len(), h.game.deaths), colText},
		{fmt.Sprintf("音频 %s   音乐 %s %d%%   顿帧 %s",
			muteWord(st.Muted), musicWord(st.Music), int(st.MusicVol*100),
			stopWord(h.game.hitstop.Active())), colText},
		{"WASD 移动 / 空格射击 / M 静音 / F5 重载素材 / F1 帧面板 / F2 线框", colAccent},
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

// drawNumbers paints the floating damage labels in screen space. The labels live
// in world coordinates, so the camera projects them: a number above a crate stays
// above that crate while the camera moves, and a shake shakes them too.
func (h *hud) drawNumbers(dst *ebiten.Image) {
	for _, n := range h.game.nums.Items() {
		a := n.Alpha()
		if a <= 0 {
			continue
		}
		p := h.cam.WorldToScreen(n.Pos)
		c := n.Color
		c.A = uint8(float64(c.A) * a)
		w, _ := h.font.Measure(n.Text)
		h.font.Draw(dst, n.Text, p.X-w/2, p.Y, c)
	}
}
