package main

import (
	"image/png"
	"log"
	"os"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/frank515/fox-engine/pkg/engine"
)

// shot dumps one finished frame to a PNG and exits. It is a development tool,
// not part of the engine: it makes the demo verifiable without a human looking
// at a window, which is how the "Chinese text renders, depth sorting works"
// acceptance criterion is checked in CI or on a machine with no one in front.
//
//	FOX_SHOT=/tmp/frame.png FOX_SHOT_FRAME=40 go run ./examples/topdown
type shot struct {
	path  string
	at    int
	frame int
}

// newShot returns nil unless FOX_SHOT is set, so the normal build has no cost.
func newShot() *shot {
	path := os.Getenv("FOX_SHOT")
	if path == "" {
		return nil
	}
	at, err := strconv.Atoi(os.Getenv("FOX_SHOT_FRAME"))
	if err != nil || at <= 0 {
		at = 40 // long enough for the camera to settle and glyphs to be cached
	}
	return &shot{path: path, at: at}
}

func (s *shot) Name() string  { return "dev.shot" }
func (s *shot) Priority() int { return 1100 }

func (s *shot) Update(_ *engine.Ctx) { s.frame++ }

// Draw runs after every other module, so the PNG holds the finished frame.
func (s *shot) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	if dst == nil || s.frame < s.at {
		return
	}
	f, err := os.Create(s.path)
	if err != nil {
		log.Fatalf("shot: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, dst); err != nil {
		log.Fatalf("shot: encode: %v", err)
	}
	log.Printf("shot: wrote %s after %d frames", s.path, s.frame)
	os.Exit(0)
}
