package main

// checkLights is the pixel proof for R6. The unit tests in pkg/light can prove
// the falloff is monotone and the map settles on one allocation, but they cannot
// see a picture: a lighting pass that silently multiplies by 1 draws a perfectly
// plausible frame. This check compares two real frames — lamps off and lamps on —
// and asks the three questions the feature is supposed to answer.
//
//   1. Is the screen still lit where the lamp is? (the brightest tile is not a
//      corner)
//   2. Is it dark where the lamp is not? (a corner got darker)
//   3. Did it go black? (the corner kept its ambient share — the floor matters,
//      D-375)

import (
	"fmt"
	"image"
	_ "image/png"
	"os"
	"path/filepath"

	"github.com/frank-515/fox-engine/pkg/headless"
)

const (
	lightFrames = 70
	lightTile   = 30
)

// lightTiles runs the shooter for lightFrames and returns mean brightness per
// lightTile×lightTile block. Brightness is the plain average of r, g, b: the
// question is "how lit", not "what colour".
func lightTiles(name string, lit bool) [][]float64 {
	if lit {
		os.Setenv("FOX_LIGHTS", "1")
	} else {
		os.Unsetenv("FOX_LIGHTS")
	}
	defer os.Unsetenv("FOX_LIGHTS")

	h := start(name, "-game", "topdown", "-auto", "-hud=false")
	defer h.stop()

	h.cmd(headless.Request{Cmd: "step", N: lightFrames})
	path := filepath.Join(h.dir, "frame.png")
	rep := h.cmd(headless.Request{Cmd: "frame", Path: path})
	if !rep.OK {
		fail(name+": frame", rep.Error)
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		fail(name+": open frame", err.Error())
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		fail(name+": decode frame", err.Error())
		return nil
	}
	b := img.Bounds()
	tiles := make([][]float64, 0, b.Dy()/lightTile)
	for y := b.Min.Y; y+lightTile <= b.Max.Y; y += lightTile {
		row := make([]float64, 0, b.Dx()/lightTile)
		for x := b.Min.X; x+lightTile <= b.Max.X; x += lightTile {
			var sum float64
			for j := y; j < y+lightTile; j++ {
				for i := x; i < x+lightTile; i++ {
					r, g, bl, _ := img.At(i, j).RGBA()
					sum += float64(r>>8+g>>8+bl>>8) / 3
				}
			}
			row = append(row, sum/float64(lightTile*lightTile))
		}
		tiles = append(tiles, row)
	}
	return tiles
}

func checkLights() {
	if os.Getenv("FOX_DET") == "" {
		// The demo's own pilot plus a fixed clock: the two runs must be the same
		// frame, or the comparison measures the fox's position, not the light.
		os.Setenv("FOX_DET", "1")
		os.Setenv("FOX_AUTO", "run")
		os.Setenv("FOX_HUD", "0")
		os.Setenv("FOX_DEBUG", "0")
		defer func() {
			os.Unsetenv("FOX_DET")
			os.Unsetenv("FOX_AUTO")
			os.Unsetenv("FOX_HUD")
			os.Unsetenv("FOX_DEBUG")
		}()
	}

	off := lightTiles("lights-off", false)
	on := lightTiles("lights-on", true)
	if off == nil || on == nil {
		return
	}
	if !ok("lights: both frames have tiles", len(on) > 2 && len(on[0]) > 2,
		fmt.Sprintf("%dx%d tiles", len(on[0]), len(on))) {
		return
	}

	// The far corner, not the average of all four: the cold fill light sits in the
	// top-left on purpose, so that corner is *supposed* to be brighter than the
	// unlit frame. The bottom-right one is out of reach of both lamps, which makes
	// it the only honest place to ask "did the room get dark".
	// Top-right, not bottom-right: the bottom strip is the help bar, which is
	// drawn after the composite (nobody wants their key hints dimmed) and is
	// therefore identical in both frames. A check that samples it would be
	// measuring the font.
	corner := func(g [][]float64) float64 { return g[0][len(g[0])-1] }
	brightest := func(g [][]float64) float64 {
		m := 0.0
		for _, row := range g {
			for _, v := range row {
				if v > m {
					m = v
				}
			}
		}
		return m
	}

	cornerOff, cornerOn := corner(off), corner(on)
	peakOn := brightest(on)

	// 1. The lamp is a place, not a tint: the brightest tile beats the corners by
	// a margin no uniform multiply could produce.
	ok("lights: the lit frame has a bright region and dark corners",
		peakOn > cornerOn*1.8, cmp(peakOn, cornerOn))

	// 2. Away from the lamp, the picture is darker than it was unlit.
	ok("lights: a corner is darker with the lamps on",
		cornerOn < cornerOff*0.92, cmp(cornerOn, cornerOff))

	// 3. ...but not black: the ambient floor is what keeps the room legible, and
	// a multiply that forgot it would read as a broken frame, not as night.
	ok("lights: the unlit corner keeps an ambient floor",
		cornerOn > cornerOff*0.25 && cornerOn > 1, cmp(cornerOn, cornerOff))

	// And the frame with the lamps off must be the old frame: a feature that
	// changes the default picture is not opt-in (D-376).
	if base := lightTiles("lights-off-again", false); base != nil {
		ok("lights: with the lamps off the picture is unchanged",
			sameTiles(base, off), cmp(brightest(base), brightest(off)))
	}
}

// sameTiles is the "opt-in means opt-in" test: two runs with the feature off must
// agree to the last bit, not approximately.
func sameTiles(a, b [][]float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

// cmp renders two numbers side by side for a failure line.
func cmp(a, b float64) string { return fmt.Sprintf("%.1f vs %.1f", a, b) }
