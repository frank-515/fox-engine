package game

// Where the actors come from.
//
// The five cut-outs are Dungeon Crawl Stone Soup's tiles, which the project
// released under CC0 (see assets/dcss/LICENSE-CC0.txt). They are 32x32, painted
// rather than generated, and they share one palette — which is the whole reason
// to borrow them: five sprites drawn by five different hands would not read as
// one game, and none of the five would look like it was lit by this room.
//
// They are loaded from disk and *recoloured* for this game:
//
//   - the fox is the jackal, hue-shifted to orange with the pale parts pulled
//     toward cream, because there is no fox tile and the player has to be the
//     warmest thing on screen;
//   - the boss is tinted violet so its eyes match the hood.
//
// The procedural painters in art.go stay as the fallback. A checkout without the
// assets still runs — and, more importantly, a headless run from any working
// directory gives the same simulation, just a homelier picture.

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sync"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

// assetRoots are searched in order. The repo-relative one is what `go run
// ./examples/ember` sees; the other two are what a built binary in the repo root
// or beside its assets sees. A miss is not an error: it falls back.
var assetRoots = []string{
	"examples/ember/assets/dcss",
	"assets/dcss",
	// Inside a shipped .app: Contents/MacOS/ember next to Contents/Resources/dcss.
	"../Resources/dcss",
}

// exeRoots are the roots that only make sense relative to the running binary. A
// double-clicked app has cwd "/", so a relative path is the one thing that cannot
// work there; `make app` copies the tiles into Contents/Resources and this is the
// line that finds them.
func exeRoots() []string {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	dir := filepath.Dir(exe)
	return []string{
		filepath.Join(dir, "..", "Resources", "dcss"),
		filepath.Join(dir, "assets", "dcss"),
	}
}

type pack struct {
	fox, bug, hound, guard, boss *gfx3d.Texture
	dir                          string // "" when nothing was loaded
}

var (
	packOnce sync.Once
	packVal  *pack
)

// loadPack reads the tiles once. It never fails: the zero pack is the signal to
// use the procedural art.
func loadPack() *pack {
	packOnce.Do(func() {
		roots := append(append([]string{}, assetRoots...), exeRoots()...)
		for _, root := range roots {
			p := &pack{dir: root}
			var ok bool
			if p.fox, ok = loadTinted(filepath.Join(root, "fox.png"), tintFox); !ok {
				continue
			}
			if p.bug, ok = loadTinted(filepath.Join(root, "bug.png"), nil); !ok {
				continue
			}
			if p.hound, ok = loadTinted(filepath.Join(root, "hound.png"), nil); !ok {
				continue
			}
			if p.guard, ok = loadTinted(filepath.Join(root, "guard.png"), nil); !ok {
				continue
			}
			if p.boss, ok = loadTinted(filepath.Join(root, "boss.png"), tintBoss); !ok {
				continue
			}
			packVal = p
			return
		}
		packVal = &pack{}
	})
	return packVal
}

// loadTinted reads one PNG and applies a per-pixel map, if any.
func loadTinted(path string, f func(r, g, b, a float64) (float64, float64, float64, float64)) (*gfx3d.Texture, bool) {
	file, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		return nil, false
	}
	b := img.Bounds()
	t := tex(b.Dx(), b.Dy())
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r16, g16, b16, a16 := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			// The tile is 8-bit data; 16-bit channels are the same value times
			// 257, so dividing by 255 is exact up to rounding and avoids the
			// double gamma that /65535 with float32 intermediates would give.
			r := float64(r16>>8) / 255
			g := float64(g16>>8) / 255
			bb := float64(b16>>8) / 255
			a := float64(a16>>8) / 255
			if f != nil {
				r, g, bb, a = f(r, g, bb, a)
			}
			t.Set(x, y, color.RGBA{
				R: uint8(math.Round(clamp01(r) * 255)),
				G: uint8(math.Round(clamp01(g) * 255)),
				B: uint8(math.Round(clamp01(bb) * 255)),
				A: uint8(math.Round(clamp01(a) * 255)),
			})
		}
	}
	return t, true
}

// tintFox turns a tan jackal into the fox: every warm pixel goes to the game's
// fox orange, the pale ones go toward cream (muzzle, chest, paws) and the dark
// outline is left alone — the outline is what keeps the silhouette readable in a
// dark room, so it is the one thing the recolour must not touch.
func tintFox(r, g, b, a float64) (float64, float64, float64, float64) {
	if a < 0.03 {
		return r, g, b, a
	}
	h, s, l := rgbToHSL(r, g, b)
	switch {
	case l < 0.14:
		// Outline and baked shadow.
		return r, g, b, a
	case l > 0.60 && s < 0.50:
		// Pale parts become the fox's cream, not a washed-out tan.
		cr, cg, cb := hslToRGB(38, 0.55, 0.86)
		return mixc(r, cr, 0.55), mixc(g, cg, 0.55), mixc(b, cb, 0.55), a
	case s > 0.06 && (h < 110 || h > 320):
		// Warm body: pull the hue to 22°, raise saturation, lift value a little.
		nr, ng, nb := hslToRGB(22+(h-50)*0.10, math.Min(1, s*2.05+0.16), math.Min(0.84, l*1.10))
		return nr, ng, nb, a
	}
	return r, g, b, a
}

// tintBoss cools the necromancer towards the arena's violet, so the hood reads
// as the same family as the eyes it is hiding.
func tintBoss(r, g, b, a float64) (float64, float64, float64, float64) {
	if a < 0.03 {
		return r, g, b, a
	}
	_, s, l := rgbToHSL(r, g, b)
	if l < 0.12 {
		return r, g, b, a
	}
	nr, ng, nb := hslToRGB(272, math.Min(0.55, s*0.6+0.18), l*0.92)
	return nr, ng, nb, a
}

func mixc(a, b, t float64) float64 { return a*(1-t) + b*t }

// rgbToHSL takes and returns 0..1 channels, with hue in degrees.
func rgbToHSL(r, g, b float64) (h, s, l float64) {
	mx := math.Max(r, math.Max(g, b))
	mn := math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, s, l
}

// hslToRGB is the inverse of rgbToHSL.
func hslToRGB(h, s, l float64) (r, g, b float64) {
	c := (1 - math.Abs(2*l-1)) * s
	hp := math.Mod(math.Mod(h, 360)+360, 360) / 60
	x := c * (1 - math.Abs(math.Mod(hp, 2)-1))
	switch {
	case hp < 1:
		r, g, b = c, x, 0
	case hp < 2:
		r, g, b = x, c, 0
	case hp < 3:
		r, g, b = 0, c, x
	case hp < 4:
		r, g, b = 0, x, c
	case hp < 5:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	m := l - c/2
	return r + m, g + m, b + m
}

// imageOf converts a texture for the overlay passes, which draw with ebiten
// rather than the software rasteriser. Textures are straight alpha; ebiten wants
// premultiplied, so the multiply happens here, once, instead of showing as a
// white fringe around every sprite.
func imageOf(t *gfx3d.Texture) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, t.W, t.H))
	for y := 0; y < t.H; y++ {
		for x := 0; x < t.W; x++ {
			i := (y*t.W + x) * 4
			a := uint32(t.Pix[i+3])
			img.Pix[i+0] = uint8(uint32(t.Pix[i+0]) * a / 255)
			img.Pix[i+1] = uint8(uint32(t.Pix[i+1]) * a / 255)
			img.Pix[i+2] = uint8(uint32(t.Pix[i+2]) * a / 255)
			img.Pix[i+3] = uint8(a)
		}
	}
	return img
}
