package game

// Drawing for 狐狸推箱子: every pixel of the frame is painted here from the
// generated textures and the engine's vector helpers. The layout rules are:
//
//	top bar    6..28      title, room name, steps and best
//	board     32..246     the room, centred, in a soft card with a shadow
//	footer   248..266     a hint when a room opens, then the control legend
//	clear card on top     only after the last crate settles on its rug

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/pkg/text"
)

// overlayAt is when the clear card starts to appear after the winning move.
const overlayAt = 0.24

// background paints the warm vertical gradient every frame starts from.
func background() *ebiten.Image {
	img := ebiten.NewImage(viewW, viewH)
	for y := 0; y < viewH; y++ {
		t := float64(y) / float64(viewH-1)
		c := color.RGBA{
			R: lerp8(colBGTop.R, colBGBottom.R, t),
			G: lerp8(colBGTop.G, colBGBottom.G, t),
			B: lerp8(colBGTop.B, colBGBottom.B, t),
			A: 255,
		}
		for x := 0; x < viewW; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func lerp8(a, b uint8, t float64) uint8 {
	return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5)
}

// easeOut is the hop curve: quick off the mark, soft landing.
func easeOut(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return 1 - (1-t)*(1-t)
}

// roundRect fills a rounded rectangle out of two plain rects and four corner
// circles. Ebiten's vector package has no rounded-rect primitive; this is the
// smallest honest version of one and it antialiases cleanly.
func roundRect(dst *ebiten.Image, x, y, w, h, r float32, c color.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	vector.DrawFilledRect(dst, x+r, y, w-2*r, h, c, true)
	vector.DrawFilledRect(dst, x, y+r, w, h-2*r, c, true)
	vector.DrawFilledCircle(dst, x+r, y+r, r, c, true)
	vector.DrawFilledCircle(dst, x+w-r, y+r, r, c, true)
	vector.DrawFilledCircle(dst, x+r, y+h-r, r, c, true)
	vector.DrawFilledCircle(dst, x+w-r, y+h-r, r, c, true)
}

// draw paints one whole frame.
func (w *World) draw(dst *ebiten.Image) {
	dst.DrawImage(w.bg, nil)
	w.drawSky(dst)
	w.drawBoard(dst)

	overlay := w.solved && w.solveT >= overlayAt
	if !overlay {
		w.drawParticles(dst)
	}
	w.drawTopBar(dst)
	w.drawFooter(dst)
	if overlay {
		// Warm dim, then the confetti in front of it, then the card on top.
		vector.DrawFilledRect(dst, 0, 0, viewW, viewH, color.RGBA{0x3A, 0x24, 0x18, 96}, false)
		w.drawParticles(dst)
		w.drawClearCard(dst)
	}
}

// drawSky puts the soft sun, two slow clouds and a few drifting dust motes
// behind the room. Everything moves on w.t, which only advances in tick, so a
// frozen capture still shows one exact picture.
func (w *World) drawSky(dst *ebiten.Image) {
	// Sun with a halo, top right.
	vector.DrawFilledCircle(dst, 428, 44, 30, color.RGBA{0xFF, 0xE7, 0xC2, 40}, true)
	vector.DrawFilledCircle(dst, 428, 44, 18, colSun, true)

	// Two clouds drifting left to right, wrapping around.
	for i := 0; i < 2; i++ {
		span := float64(viewW + 160)
		cx := math.Mod(float64(i)*230+w.t*(3.0+float64(i)*1.4), span) - 80
		cy := 54.0 + float64(i)*30
		cloud(dst, float32(cx), float32(cy), colCloud)
	}

	// Dust motes: tiny warm specks rising slowly, deterministic per index.
	for i := 0; i < 16; i++ {
		bx := float64((i*97 + 31) % viewW)
		by := math.Mod(float64(i*61+13)-w.t*(4+float64(i%3)*2), float64(viewH))
		if by < 0 {
			by += float64(viewH)
		}
		x := bx + math.Sin(w.t*0.7+float64(i))*9
		a := uint8(60 + 30*math.Sin(w.t*1.3+float64(i)))
		vector.DrawFilledCircle(dst, float32(x), float32(by), 1.2, color.RGBA{0xFF, 0xF3, 0xD8, a}, true)
	}
}

func cloud(dst *ebiten.Image, x, y float32, c color.Color) {
	vector.DrawFilledCircle(dst, x, y, 9, c, true)
	vector.DrawFilledCircle(dst, x+11, y+2, 7, c, true)
	vector.DrawFilledCircle(dst, x-10, y+3, 6, c, true)
	vector.DrawFilledRect(dst, x-10, y+2, 21, 6, c, true)
}

// drawBoard draws the room card, its tiles and then the moving pieces.
func (w *World) drawBoard(dst *ebiten.Image) {
	b := w.board()
	ox, oy := w.boardOrigin()
	bw, bh := float32(b.W*tile), float32(b.H*tile)
	fx, fy := float32(ox), float32(oy)

	// Card: a soft drop shadow, a border, the cream face.
	roundRect(dst, fx-6, fy-4, bw+12, bh+12, 9, colPanelShad)
	roundRect(dst, fx-7, fy-7, bw+14, bh+14, 9, colPanelLine)
	roundRect(dst, fx-6, fy-6, bw+12, bh+12, 8, colPanel)

	// Static tiles: floor (with a rug where one lies) or wall.
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(ox+x*tile), float64(oy+y*tile))
			if b.Wall(x, y) {
				dst.DrawImage(w.a.wall[(x*3+y*5+x*y)%2], op)
				continue
			}
			v := (x*7 + y*11 + x*y*3) % 4
			if v < 0 {
				v += 4
			}
			dst.DrawImage(w.a.floor[v], op)
			if b.Goal(x, y) {
				dst.DrawImage(w.a.rug, op)
			}
		}
	}

	// Crates, with the one that was just pushed sliding between two cells.
	for i, on := range w.st.boxes {
		if !on {
			continue
		}
		x, y := i%b.W, i/b.W
		cellX, cellY := float64(x), float64(y)
		if i == w.boxTo && w.moveT < 1 && w.boxFrom >= 0 {
			fromX, fromY := float64(w.boxFrom%b.W), float64(w.boxFrom/b.W)
			e := easeOut(w.moveT)
			cellX = fromX + (cellX-fromX)*e
			cellY = fromY + (cellY-fromY)*e
		}
		px := float64(ox) + cellX*tile
		py := float64(oy) + cellY*tile
		if b.Goal(x, y) && w.moveT >= 1 {
			// A crate resting on its rug breathes a single pixel.
			py += math.Sin(w.t*2.4+float64(x)*1.3) * 0.8
		}
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(px, py)
		if b.Goal(x, y) {
			dst.DrawImage(w.a.boxed, op)
		} else {
			dst.DrawImage(w.a.crate, op)
		}
	}

	// The fox: glide between cells, hop in an arc, land with a shadow.
	cellX, cellY := float64(w.st.px), float64(w.st.py)
	if w.moveT < 1 {
		e := easeOut(w.moveT)
		cellX = float64(w.moveFromP[0]) + (cellX-float64(w.moveFromP[0]))*e
		cellY = float64(w.moveFromP[1]) + (cellY-float64(w.moveFromP[1]))*e
	}
	hop := 0.0
	if w.moveT < 1 {
		hop = -math.Sin(math.Pi*w.moveT) * 3.5
	}
	px := float64(ox) + cellX*tile
	py := float64(oy) + cellY*tile
	if w.solved && w.moveT >= 1 {
		// A tiny happy bounce on the clear card's beat.
		py -= math.Abs(math.Sin(w.solveT*6)) * 2
	}

	shadow := &ebiten.DrawImageOptions{}
	shadow.GeoM.Translate(px+4, py+17)
	dst.DrawImage(w.a.shadow, shadow)

	fox := &ebiten.DrawImageOptions{}
	fox.GeoM.Translate(px, py+hop)
	dst.DrawImage(w.a.fox[w.facing], fox)
}

// drawParticles draws dust, sparkles and hearts. A particle fades over the last
// third of a second of its life.
func (w *World) drawParticles(dst *ebiten.Image) {
	for _, p := range w.particles {
		if p.img == nil {
			continue
		}
		b := p.img.Bounds()
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(-float64(b.Dx())/2, -float64(b.Dy())/2)
		op.GeoM.Scale(p.scale, p.scale)
		op.GeoM.Rotate(p.rot)
		op.GeoM.Translate(p.x, p.y)
		if p.life < 0.3 {
			op.ColorScale.ScaleAlpha(float32(math.Max(p.life/0.3, 0)))
		}
		dst.DrawImage(p.img, op)
	}
}

// drawTopBar paints the header card: game name, room number and name, steps
// and the best count on record.
func (w *World) drawTopBar(dst *ebiten.Image) {
	roundRect(dst, 6, 6, viewW-12, 22, 7, colPanelShad)
	roundRect(dst, 6, 4, viewW-12, 22, 7, colPanelLine)
	roundRect(dst, 7, 5, viewW-14, 20, 6, colPanel)

	w.font.Draw(dst, "小狐狸推箱子", 16, 8, colAccent)
	title := fmt.Sprintf("第 %d 关 · %s", w.cur+1, w.board().Name)
	w.font.DrawCentered(dst, title, 236, 8, colInk)

	w.font.DrawAlign(dst, fmt.Sprintf("步数 %d", w.st.steps), 410, 8, text.Right, colInk)
	best := "最佳 —"
	if w.best[w.cur] > 0 {
		best = fmt.Sprintf("最佳 %d", w.best[w.cur])
	}
	w.font.DrawAlign(dst, best, 468, 8, text.Right, colInkSoft)
}

// drawFooter shows the room's hint for the first few seconds, then the control
// legend — except on a clear, where the only useful keys are the two named.
func (w *World) drawFooter(dst *ebiten.Image) {
	line := "方向键 / WASD 移动    Z 撤销    R 重来"
	switch {
	case w.solved:
		line = "Enter 下一关    R 重玩本关"
	case w.levelT < 5.0:
		line = "小提示：" + w.board().Hint
	}
	w.font.DrawCentered(dst, line, viewW/2, 251, colInkSoft)
}

// drawClearCard is the "room clear" panel. It slides up 8 px and settles, and
// names the room's best step count — the game's one number worth comparing.
func (w *World) drawClearCard(dst *ebiten.Image) {
	a := clamp01((w.solveT - overlayAt) / 0.2)
	cx := float32(viewW / 2)
	cardW, cardH := float32(272), float32(132)
	y := float32(136) - cardH/2 + float32((1-a)*8)
	x := cx - cardW/2

	roundRect(dst, x, y+3, cardW, cardH, 11, colPanelShad)
	roundRect(dst, x-1, y-1, cardW+2, cardH+2, 11, colAccent)
	roundRect(dst, x, y, cardW, cardH, 10, colPanel)

	title := "过关啦！"
	if w.cur == len(w.boards)-1 {
		title = "全部通关！"
	}
	// The fox pops in beside the title, drawn at double size from the same 24px
	// sprite the board uses.
	fox := &ebiten.DrawImageOptions{}
	fox.GeoM.Scale(2, 2)
	fox.GeoM.Translate(float64(cx)-128, float64(y)+12)
	dst.DrawImage(w.a.fox[dirDown], fox)

	w.big.DrawCentered(dst, title, float64(cx)+14, float64(y)+18, colAccent)

	stats := fmt.Sprintf("步数 %d      最佳 %d", w.st.steps, w.best[w.cur])
	w.font.DrawCentered(dst, stats, float64(cx), float64(y)+64, colInk)
	if w.newRecord {
		w.font.DrawCentered(dst, "新纪录！", float64(cx), float64(y)+82, colHeart)
	}

	next := "Enter 下一关      R 再玩一次"
	if w.cur == len(w.boards)-1 {
		next = "Enter 重新出发      R 再玩一次"
	}
	w.font.DrawCentered(dst, next, float64(cx), float64(y)+float64(cardH)-26, colInkSoft)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
