// Command platformer is the engine's second demo, and the reason "general" is a
// claim instead of a hope: a side-view game with gravity, one-way platforms, a
// ramp, a two-level transition, a save file and a parallax background, built out
// of the same packages the top-down shooter uses and with no engine changes to
// make room for it.
//
// Run it from the repository root:
//
//	go run ./examples/platformer
//
// Controls: A/D or the arrows to run, Space to jump, S to fall through a platform,
// and R to forget the save.
package main

import (
	"flag"
	"log"
	"os"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank515/fox-engine/pkg/camera"
	"github.com/frank515/fox-engine/pkg/engine"
	"github.com/frank515/fox-engine/pkg/input"
	"github.com/frank515/fox-engine/pkg/render"
)

// Module priorities. Same numbers as the other demo on purpose: a game that needs
// a different order should be able to see the difference at a glance.
const (
	prioInput   = 1
	prioWorld   = 10
	prioBG      = 400
	prioRender  = 500
	prioOverlay = 600
	prioCapture = 1200
)

func main() {
	var (
		capture = flag.String("capture", envString("FOX_CAPTURE", ""), "write frame.png + scene.json here and exit")
		frame   = flag.Int("capture-frame", envInt("FOX_CAPTURE_FRAME", 60), "frame to capture")
	)
	flag.Parse()

	cam := camera.New(viewW, viewH)
	rd := render.New(cam)

	in := input.New()
	in.Bind(actLeft, ebiten.KeyA, ebiten.KeyLeft)
	in.Bind(actRight, ebiten.KeyD, ebiten.KeyRight)
	in.Bind(actJump, ebiten.KeySpace, ebiten.KeyW, ebiten.KeyUp)
	in.Bind(actDown, ebiten.KeyS, ebiten.KeyDown)

	g := newGame(rd, in)
	g.auto = envString("FOX_AUTO", "") == "run"
	// A capture (or FOX_NO_SAVE=1) starts from a clean slate, so the same frame
	// number always shows the same level.
	g.noSave = *capture != "" || envString("FOX_NO_SAVE", "") == "1"

	eng := engine.New(engine.Config{
		Title:       "Fox Engine - platformer",
		Width:       viewW,
		Height:      viewH,
		WindowScale: 3,
		// Captures must be comparable: same frame number, same picture.
		Deterministic: *capture != "" || envString("FOX_DET", "") == "1",
	})
	eng.Add(
		&inputModule{m: in},
		g,
		&background{g: g},
		&terrain{g: g},
		rd,
		&overlay{g: g},
	)
	if *capture != "" {
		eng.Add(newCapture(rd, cam, g, *capture, *frame))
	}
	if err := eng.Run(); err != nil {
		log.Fatal(err)
	}
}

// inputModule samples the map once per frame, before anything reads it.
type inputModule struct{ m *input.Map }

func (i *inputModule) Name() string       { return "input" }
func (i *inputModule) Priority() int      { return prioInput }
func (i *inputModule) Update(*engine.Ctx) { i.m.Update() }

func envString(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return def
		}
		n = n*10 + int(r-'0')
	}
	if n == 0 {
		return def
	}
	return n
}
