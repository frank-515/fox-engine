// Command storeart builds every Steam store asset for Splinter from the game's
// own 480x270 pixel frames, so the shop page looks exactly like the game:
// pixel art, nearest-neighbour upscales, the same bitmap font.
//
// It is deterministic and offline: no AI art, no photo-bashing, no external
// binaries. Raw material is a directory of 480x270 PNG frames captured with
//
//	go run ./examples/smash -auto -mode campaign -level N \
//	    -capture /tmp/rawshots/c1 -capture-frame 660
//
// (c1..c5: one clean frame per chapter; b1..b3: three combat moments).
//
// Usage:
//
//	go run ./internal/storeart -raw /tmp/rawshots -out dist/smash-p3 -font assets/fonts/fusion-pixel-12px-sc.ttf
//
// Outputs (all under -out):
//
//	screens/*.png            8 store screenshots, 1920x1080
//	capsule/*.png            page main visual, 3 capsules, library assets,
//	                         page background and the community icon
//	achievements/256/*.png   one icon per achievement
//	achievements/64/*.png
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var (
	colInk   = color.RGBA{11, 13, 20, 255}
	colInk2  = color.RGBA{22, 26, 42, 255}
	colGold  = color.RGBA{232, 193, 90, 255}
	colIvory = color.RGBA{242, 234, 216, 255}
	colIce   = color.RGBA{150, 214, 232, 255}
)

func main() {
	raw := flag.String("raw", "/tmp/rawshots", "directory with c1..c5 and b1..b3 frame.png captures")
	art := flag.String("art", "", "directory with HUD-free c1..c5 frame.png captures for key art (default: -raw)")
	out := flag.String("out", "dist/smash-p3", "output root")
	fontPath := flag.String("font", "assets/fonts/fusion-pixel-12px-sc.ttf", "bitmap-style pixel font")
	flag.Parse()

	fc, err := fontCache(*fontPath)
	if err != nil {
		log.Fatalf("storeart: font: %v", err)
	}
	artDir := *art
	if artDir == "" {
		artDir = *raw
	}
	frames := map[string]*image.RGBA{}
	artFrames := map[string]*image.RGBA{}
	for _, k := range []string{"c1", "c2", "c3", "c4", "c5", "b1", "b2", "b3"} {
		img, err := loadPNG(filepath.Join(*raw, k, "frame.png"))
		if err != nil {
			log.Fatalf("storeart: raw frame %s: %v", k, err)
		}
		if img.Bounds().Dx() != 480 || img.Bounds().Dy() != 270 {
			log.Fatalf("storeart: raw frame %s is %v, want 480x270", k, img.Bounds().Size())
		}
		frames[k] = img
	}
	if artDir != *raw {
		for _, k := range []string{"c1", "c2", "c3", "c4", "c5"} {
			img, err := loadPNG(filepath.Join(artDir, k, "frame.png"))
			if err != nil {
				log.Fatalf("storeart: art frame %s: %v", k, err)
			}
			artFrames[k] = img
		}
	} else {
		for _, k := range []string{"c1", "c2", "c3", "c4", "c5"} {
			artFrames[k] = frames[k]
		}
	}

	shots := []struct {
		name string
		key  string
	}{
		{"01-ivory-atelier", "c1"},
		{"02-amber-gallery", "c2"},
		{"03-jade-conservatory", "c3"},
		{"04-violet-vault", "c4"},
		{"05-gilded-corridor", "c5"},
		{"06-shatter", "b1"},
		{"07-volley", "b2"},
		{"08-cascade", "b3"},
	}
	for _, s := range shots {
		img := scaleNearest(frames[s.key], 4)
		mustWrite(filepath.Join(*out, "screens", s.name+".png"), img)
	}

	buildCapsules(*out, artFrames, fc)
	buildAchievements(*out, fc)
	fmt.Println("storeart: screens, capsules and achievements written to", *out)
}

// ---------------------------------------------------------------- font

type fontCacheT struct {
	f *opentype.Font
}

func fontCache(path string) (*fontCacheT, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := opentype.Parse(b)
	if err != nil {
		return nil, err
	}
	return &fontCacheT{f: f}, nil
}

// text rasterises s at the font's native 12px, then thresholds the coverage
// into hard pixels: no anti-aliasing, so the glyphs survive being blown up by
// 6-12x as clean pixel blocks.
func (fc *fontCacheT) text(s string, c color.RGBA) (*image.RGBA, error) {
	face, err := opentype.NewFace(fc.f, &opentype.FaceOptions{Size: 12, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	w := font.MeasureString(face, s).Ceil() + 2
	if w < 4 {
		w = 4
	}
	h := 18
	buf := image.NewRGBA(image.Rect(0, 0, w, h))
	d := font.Drawer{Dst: buf, Src: image.NewUniform(color.RGBA{255, 255, 255, 255}), Face: face}
	d.Dot = fixed.P(1, 13)
	d.DrawString(s)
	out := image.NewRGBA(buf.Bounds())
	b := buf.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if buf.RGBAAt(x, y).A >= 110 {
				out.SetRGBA(x, y, c)
			}
		}
	}
	return trimRGBA(out), nil
}

// trimRGBA crops fully transparent margins.
func trimRGBA(in *image.RGBA) *image.RGBA {
	b := in.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if in.RGBAAt(x, y).A != 0 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x+1 > maxX {
					maxX = x + 1
				}
				if y+1 > maxY {
					maxY = y + 1
				}
			}
		}
	}
	if minX >= maxX {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	out := image.NewRGBA(image.Rect(0, 0, maxX-minX, maxY-minY))
	draw.Draw(out, out.Bounds(), in, image.Pt(minX, minY), draw.Src)
	return out
}

// ---------------------------------------------------------------- pixels

func loadPNG(path string) (*image.RGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return toRGBA(img), nil
}

func toRGBA(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok && r.Bounds().Min == image.Pt(0, 0) {
		out := image.NewRGBA(r.Bounds())
		copy(out.Pix, r.Pix)
		return out
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}

func mustWrite(path string, img image.Image) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

func scaleNearest(src *image.RGBA, k int) *image.RGBA {
	sb := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, sb.Dx()*k, sb.Dy()*k))
	for y := 0; y < out.Rect.Dy(); y++ {
		sy := sb.Min.Y + y/k
		for x := 0; x < out.Rect.Dx(); x++ {
			out.SetRGBA(x, y, src.RGBAAt(sb.Min.X+x/k, sy))
		}
	}
	return out
}

// sampleNearest resizes src to w x h with nearest sampling (used only when the
// target aspect differs slightly from 16:9 and an integer multiple would not
// fit).
func sampleNearest(src *image.RGBA, w, h int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := y * sh / h
		for x := 0; x < w; x++ {
			out.SetRGBA(x, y, src.RGBAAt(sb.Min.X+x*sw/w, sy))
		}
	}
	return out
}

// cover fills a w x h canvas with src scaled by an integer factor (keeps pixels
// square) and centre-cropped.
func cover(src *image.RGBA, k, w, h int) *image.RGBA {
	big := scaleNearest(src, k)
	ox := (big.Rect.Dx() - w) / 2
	oy := (big.Rect.Dy() - h) / 2
	if ox < 0 || oy < 0 {
		log.Fatalf("storeart: cover %dx%d from scale %d (%dx%d) too small", w, h, k, big.Rect.Dx(), big.Rect.Dy())
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), big, image.Pt(ox, oy), draw.Src)
	return out
}

func blit(dst *image.RGBA, src *image.RGBA, x, y int) {
	r := image.Rect(x, y, x+src.Rect.Dx(), y+src.Rect.Dy())
	draw.Draw(dst, r, src, image.Pt(0, 0), draw.Over)
}

// shade multiplies dst by a darkening factor that ramps across a strip: used to
// put a readable panel behind the wordmark without flattening the whole frame.
func shadeLeft(dst *image.RGBA, x0, x1 int, max float64) {
	w := dst.Rect.Dx()
	h := dst.Rect.Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var t float64
			if x <= x0 {
				t = 1
			} else if x >= x1 {
				t = 0
			} else {
				t = 1 - float64(x-x0)/float64(x1-x0)
			}
			if t <= 0 {
				continue
			}
			f := 1 - max*t
			c := dst.RGBAAt(x, y)
			dst.SetRGBA(x, y, color.RGBA{uint8(float64(c.R) * f), uint8(float64(c.G) * f), uint8(float64(c.B) * f), 255})
		}
	}
}

func shadeBottom(dst *image.RGBA, y0, y1 int, max float64) {
	w := dst.Rect.Dx()
	h := dst.Rect.Dy()
	for y := y0; y < y1 && y < h; y++ {
		t := float64(y-y0) / float64(y1-y0)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		f := 1 - max*t
		for x := 0; x < w; x++ {
			c := dst.RGBAAt(x, y)
			dst.SetRGBA(x, y, color.RGBA{uint8(float64(c.R) * f), uint8(float64(c.G) * f), uint8(float64(c.B) * f), 255})
		}
	}
}

// panel paints a solid rounded-ish pixel frame border.
func frame(dst *image.RGBA, c color.RGBA, inset, thick int) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	for y := inset; y < h-inset; y++ {
		for x := inset; x < w-inset; x++ {
			if x < inset+thick || y < inset+thick || x >= w-inset-thick || y >= h-inset-thick {
				a := dst.RGBAAt(x, y).A
				if a < 255 {
					// opaque border only where the destination is opaque
					continue
				}
				dst.SetRGBA(x, y, c)
			}
		}
	}
}

func fillBackdrop(w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		t := float64(y) / float64(h-1)
		c := color.RGBA{
			uint8(float64(colInk.R) + (float64(colInk2.R)-float64(colInk.R))*t),
			uint8(float64(colInk.G) + (float64(colInk2.G)-float64(colInk.G))*t),
			uint8(float64(colInk.B) + (float64(colInk2.B)-float64(colInk.B))*t),
			255,
		}
		for x := 0; x < w; x++ {
			dst.SetRGBA(x, y, c)
		}
	}
	return dst
}

// putText renders s at pixel scale k, optionally with a one-block drop shadow.
func putText(dst *image.RGBA, fc *fontCacheT, s string, x, y, k int, c color.RGBA, shadow bool) (int, int) {
	t, err := fc.text(s, c)
	if err != nil {
		log.Fatal(err)
	}
	big := scaleNearest(t, k)
	if shadow {
		sh, _ := fc.text(s, colInk)
		blit(dst, scaleNearest(sh, k), x+k, y+k)
	}
	blit(dst, big, x, y)
	return big.Rect.Dx(), big.Rect.Dy()
}

func textSize(fc *fontCacheT, s string, k int) (int, int) {
	t, err := fc.text(s, colIvory)
	if err != nil {
		log.Fatal(err)
	}
	return t.Rect.Dx() * k, t.Rect.Dy() * k
}

func centerText(dst *image.RGBA, fc *fontCacheT, s string, y, k int, c color.RGBA, shadow bool) {
	w, _ := textSize(fc, s, k)
	putText(dst, fc, s, (dst.Rect.Dx()-w)/2, y, k, c, shadow)
}

const wordCN = "碎光"
const wordEN = "S P L I N T E R"

// ---------------------------------------------------------------- capsules

func buildCapsules(out string, frames map[string]*image.RGBA, fc *fontCacheT) {
	dir := filepath.Join(out, "capsule")

	// Page background: text-free chapter 4 corridor, 1440x810 cropped to 1438x810.
	bg := cover(frames["c4"], 3, 1440, 810)
	bgCrop := crop(bg, 1, 0, 1438, 810)
	mustWrite(filepath.Join(dir, "background_1438x810.png"), bgCrop)

	// Page main visual 1232x706: chapter 1, wordmark on a shaded left panel.
	mv := cover(frames["c1"], 3, 1232, 706)
	shadeLeft(mv, 360, 760, 0.82)
	shadeBottom(mv, 520, 706, 0.55)
	putText(mv, fc, wordCN, 44, 470, 8, colGold, true)
	putText(mv, fc, wordEN, 48, 588, 3, colIvory, true)
	putText(mv, fc, "40 LEVELS · 5 CHAPTERS · ONE MORE THROW", 48, 676, 1, colIvory, true)
	mustWrite(filepath.Join(dir, "main_visual_1232x706.png"), mv)

	// Header capsule 920x430: chapter 1, 2x pixels.
	hd := cover(frames["c1"], 2, 920, 430)
	shadeLeft(hd, 300, 620, 0.82)
	putText(hd, fc, wordCN, 28, 236, 6, colGold, true)
	putText(hd, fc, wordEN, 30, 316, 2, colIvory, true)
	putText(hd, fc, "BREAK EVERY PANE IN YOUR WAY", 30, 376, 1, colIce, true)
	mustWrite(filepath.Join(dir, "header_920x430.png"), hd)

	// Small capsule 462x174.
	sm := cover(frames["c2"], 1, 480, 270)
	sm = crop(sm, 0, 48, 480, 174)
	sm = crop(sm, 9, 0, 462, 174)
	shadeLeft(sm, 250, 400, 0.85)
	putText(sm, fc, wordCN, 14, 58, 4, colGold, true)
	putText(sm, fc, "SPLINTER", 16, 122, 1, colIvory, true)
	mustWrite(filepath.Join(dir, "small_462x174.png"), sm)

	// Vertical capsule 748x896: title block + chapter 5 corridor slice.
	vt := fillBackdrop(748, 896)
	centerText(vt, fc, wordCN, 28, 10, colGold, true)
	centerText(vt, fc, wordEN, 158, 3, colIvory, false)
	slice := cover(frames["c5"], 2, 748, 520)
	blit(vt, slice, 0, 216)
	frame(vt, colGold, 0, 3)
	shadeBottom(vt, 736, 896, 0.75)
	centerText(vt, fc, "40 LEVELS · 5 CHAPTERS", 758, 2, colIvory, true)
	centerText(vt, fc, "ENDLESS · DAILY · ZEN", 800, 2, colIce, true)
	mustWrite(filepath.Join(dir, "vertical_748x896.png"), vt)

	// Library capsule 600x900: chapter 3 jade slice.
	lc := fillBackdrop(600, 900)
	centerText(lc, fc, wordCN, 36, 8, colGold, true)
	centerText(lc, fc, wordEN, 142, 2, colIvory, false)
	slice3 := cover(frames["c3"], 2, 600, 480)
	blit(lc, slice3, 0, 226)
	frame(lc, colGold, 0, 3)
	shadeBottom(lc, 706, 900, 0.78)
	centerText(lc, fc, "GLASS-BREAKING", 760, 2, colIvory, true)
	centerText(lc, fc, "PIXEL ARCADE", 804, 2, colIce, true)
	mustWrite(filepath.Join(dir, "library_600x900.png"), lc)

	// Library hero 3840x1240: chapter 1 at 8x, 3840 wide banner.
	lh := fillBackdrop(3840, 1240)
	hero := cover(frames["c1"], 8, 3840, 1240)
	// blend the sides back into the backdrop so the wordmark reads
	shadeLeft(hero, 900, 2100, 0.85)
	shadeBottom(hero, 950, 1240, 0.6)
	blit(lh, hero, 0, 0)
	putText(lh, fc, wordCN, 140, 300, 18, colGold, true)
	putText(lh, fc, wordEN, 148, 640, 5, colIvory, true)
	putText(lh, fc, "BREAK EVERY PANE IN YOUR WAY", 148, 810, 3, colIce, true)
	putText(lh, fc, "40 LEVELS · 5 CHAPTERS · ENDLESS · DAILY · ZEN", 148, 890, 2, colIvory, true)
	mustWrite(filepath.Join(dir, "library_hero_3840x1240.png"), lh)

	// Library logo 1280x720: transparent PNG with a dark outlined wordmark.
	lg := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	cnW, cnH := textSize(fc, wordCN, 14)
	cnX := (1280 - cnW) / 2
	cnY := 150
	putText(lg, fc, wordCN, cnX, cnY, 14, colGold, false)
	enW, _ := textSize(fc, wordEN, 4)
	enX := (1280 - enW) / 2
	enY := cnY + cnH + 24
	putText(lg, fc, wordEN, enX, enY, 4, colIvory, false)
	mustWrite(filepath.Join(dir, "library_logo_1280x720.png"), lg)

	// Community icon 184x184: navy tile, gold frame, "碎" seal.
	ci := fillBackdrop(184, 184)
	frame(ci, colGold, 0, 4)
	seal, _ := fc.text("碎", colGold)
	big := scaleNearest(seal, 10)
	blit(ci, big, (184-big.Rect.Dx())/2, (184-big.Rect.Dy())/2-4)
	mustWrite(filepath.Join(dir, "community_184x184.png"), ci)
}

func crop(src *image.RGBA, x, y, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), src, image.Pt(x, y), draw.Src)
	return out
}

// ---------------------------------------------------------------- achievements

// tier: 0 bronze, 1 silver, 2 gold (matches the Steamworks icon set).
type achIcon struct {
	api   string
	tier  int
	motif string
}

var achIcons = []achIcon{
	{"ACH_FIRST_BREAK", 0, "pane"},
	{"ACH_FIRST_CLEAR", 0, "flag"},
	{"ACH_CH1_CLEAR", 0, "medal"},
	{"ACH_CH2_CLEAR", 0, "medal"},
	{"ACH_CH3_CLEAR", 1, "medal"},
	{"ACH_CH4_CLEAR", 1, "medal"},
	{"ACH_CH5_CLEAR", 1, "medal"},
	{"ACH_CAMPAIGN_CLEAR", 2, "crown"},
	{"ACH_GOLD_ALL", 2, "crown"},
	{"ACH_COMBO_10", 0, "bolt"},
	{"ACH_COMBO_25", 1, "bolt"},
	{"ACH_COMBO_50", 2, "bolt"},
	{"ACH_MULTI_5", 0, "fan"},
	{"ACH_SMASHER_1000", 0, "pane"},
	{"ACH_SMASHER_5000", 1, "pane"},
	{"ACH_NO_HIT_LEVEL", 1, "feather"},
	{"ACH_FULL_CLEAR", 2, "star"},
	{"ACH_SHIELD_SAVE", 0, "shield"},
	{"ACH_ENDLESS_500", 0, "road"},
	{"ACH_ENDLESS_1500", 2, "road"},
	{"ACH_DAILY_DONE", 0, "sun"},
	{"ACH_ZEN_300", 1, "lotus"},
	{"ACH_COSMETICS_5", 0, "mask"},
	{"ACH_COSMETICS_ALL", 2, "mask"},
}

// 12x12 pixel motifs ('#' = light, '+' = highlight, '.' = empty), centred in
// the medallion. They stay legible at 64px (4px per cell) and read as pixel
// art rather than clip-art.
var motifs = map[string][]string{
	"pane": { // cracked glass pane
		"............",
		"..########..",
		"..#++....#..",
		"..#..#...#..",
		"..#...#..#..",
		"..#....#.#..",
		"..###.#..#..",
		"..##...#.#..",
		"..#...#..#..",
		"..#..#...#..",
		"..########..",
		"............",
	},
	"flag": {
		"....##......",
		"....##......",
		"....#######.",
		"....#######.",
		"....###.....",
		"....##......",
		"....##......",
		"....##......",
		"....##......",
		"....##......",
		"...####.....",
		"............",
	},
	"medal": {
		"..###..###..",
		"..###..###..",
		"...##..##...",
		"....####....",
		"..########..",
		".###++++###.",
		".##++++++##.",
		".##++..++##.",
		".###++++###.",
		"..########..",
		"....####....",
		"............",
	},
	"crown": {
		"............",
		"#...#..#...#",
		"##.##..##.##",
		"############",
		"############",
		"#++##++##++#",
		"############",
		"############",
		"#.#.#.#.#.#.",
		"############",
		"...#.#..#...",
		"............",
	},
	"bolt": {
		".........##.",
		"........###.",
		".......###..",
		"......###...",
		".....#######",
		"....#######.",
		"......###...",
		".....###....",
		"....###.....",
		"...###......",
		"..##........",
		"............",
	},
	"fan": { // five-ball volley
		"...##..##...",
		"..####.####.",
		"..####.####.",
		"...##..##...",
		"......##....",
		"......##....",
		"....######..",
		"....######..",
		"....######..",
		".....####...",
		"............",
		"............",
	},
	"feather": {
		".........##.",
		"........###.",
		".......###..",
		"......###...",
		".....###....",
		"....###.....",
		"...###......",
		"..###.......",
		".###........",
		".##.........",
		"##..........",
		"............",
	},
	"star": {
		".....++.....",
		".....##.....",
		"....####....",
		"############",
		".##########.",
		"..########..",
		"...######...",
		"..###..###..",
		".##......##.",
		"............",
		"............",
		"............",
	},
	"shield": {
		"..########..",
		".##########.",
		"###++++++###",
		"###++..++###",
		"###+....+###",
		"###+....+###",
		"###++..++###",
		".###++++###.",
		"..########..",
		"...######...",
		"....####....",
		"............",
	},
	"road": {
		".....##.....",
		"....####....",
		"...##..##...",
		"..###..###..",
		".###.##.###.",
		".##..##..##.",
		".##..##..##.",
		".#...##...#.",
		".#..####..#.",
		"....####....",
		"............",
		"............",
	},
	"sun": {
		".....++.....",
		".#...##...#.",
		"..#.####.#..",
		"...######...",
		".##++++++##.",
		".##++++++##.",
		"..########..",
		"...######...",
		"..#.####.#..",
		".#...##...#.",
		"............",
		"............",
	},
	"lotus": {
		".....++.....",
		"....####....",
		"..##.##.##..",
		".###.##.###.",
		"###########.",
		".#########..",
		"..#######...",
		"...#####....",
		"....###.....",
		"............",
		"............",
		"............",
	},
	"mask": { // cosmetics: a fox mask
		"............",
		".##......##.",
		"####....####",
		"############",
		"############",
		"##..####..##",
		"##..####..##",
		".####..####.",
		"..###..###..",
		"...##..##...",
		"....####....",
		"............",
	},
}

func tierCols(tier int) (bg, ring, light color.RGBA) {
	switch tier {
	case 2:
		return color.RGBA{58, 44, 16, 255}, color.RGBA{240, 200, 82, 255}, color.RGBA{255, 244, 200, 255}
	case 1:
		return color.RGBA{44, 50, 60, 255}, color.RGBA{196, 208, 220, 255}, color.RGBA{240, 246, 252, 255}
	default:
		return color.RGBA{56, 34, 22, 255}, color.RGBA{214, 132, 74, 255}, color.RGBA{246, 208, 170, 255}
	}
}

func buildAchievements(out string, fc *fontCacheT) {
	dir := filepath.Join(out, "achievements")
	for _, a := range achIcons {
		for _, size := range []int{256, 64} {
			img := achBadge(a, size)
			mustWrite(filepath.Join(dir, fmt.Sprintf("%d", size), a.api+".png"), img)
		}
	}
}

// achBadge draws on a 32x32 logical grid: outer ring, disc, motif. 256 = x8,
// 64 = x4, so both files share the exact same pixels.
func achBadge(a achIcon, size int) *image.RGBA {
	const n = 32
	c := image.NewRGBA(image.Rect(0, 0, n, n))
	bg, ring, light := tierCols(a.tier)
	// transparent corners; circle mask
	inside := func(x, y int, r float64) bool {
		dx := float64(x) + 0.5 - n/2
		dy := float64(y) + 0.5 - n/2
		return dx*dx+dy*dy <= r*r
	}
	crack := func(x, y int) bool { return (x*7+y*13)%11 == 0 } // subtle ring texture
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			switch {
			case !inside(x, y, 15.2):
				// transparent
			case !inside(x, y, 13.4):
				c.SetRGBA(x, y, ring)
			case !inside(x, y, 12.2):
				c.SetRGBA(x, y, colInk)
			default:
				if crack(x, y) && inside(x, y, 14.0) {
					c.SetRGBA(x, y, light)
				} else {
					c.SetRGBA(x, y, bg)
				}
			}
		}
	}
	// top-left sheen on the ring
	for i := 0; i < 7; i++ {
		x := 8 + i
		y := 6 - i/2
		if inside(x, y, 14.6) && !inside(x, y, 13.2) {
			c.SetRGBA(x, y, light)
		}
	}
	m := motifs[a.motif]
	ox, oy := 10, 10
	for j := 0; j < len(m) && j < 12; j++ {
		row := m[j]
		for i := 0; i < len(row) && i < 12; i++ {
			var col color.RGBA
			switch row[i] {
			case '#':
				col = light
			case '+':
				col = ring
			default:
				continue
			}
			c.SetRGBA(ox+i, oy+j, col)
		}
	}
	k := size / n
	return scaleNearest(c, k)
}

var _ = strings.TrimSpace
