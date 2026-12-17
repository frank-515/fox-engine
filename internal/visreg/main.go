// Command visreg compares two screenshots and fails when they differ.
//
// Captures are the engine's own evidence: `make shot` renders a frame and writes
// PNG + scene.json. Nothing in that pipeline notices when the picture changes,
// though — a sprite can move two pixels, a colour can shift, a font can lose a
// glyph, and every capture still "succeeds". This tool is the missing half: it
// reads the committed baseline, compares it against a fresh capture, tolerates the
// per-channel noise a GPU produces, and exits non-zero on anything larger.
//
// Usage:
//
//	go run ./internal/visreg -want docs/img/baselines/topdown.png -got dist/capture/frame.png
//
// Exit codes: 0 identical within tolerance, 1 regression, 2 usage or IO error.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"github.com/frank-515/fox-engine/internal/demos"
)

func main() {
	var (
		want    = flag.String("want", "", "baseline image (committed)")
		got     = flag.String("got", "", "fresh capture to verify")
		out     = flag.String("out", "", "write a diff image here (optional)")
		jsonOut = flag.String("json", "", "write the result as JSON here (optional)")
		tol     = flag.Int("tolerance", 2, "per-channel difference that still counts as equal (0-255)")
		maxPct  = flag.Float64("max-diff", 0.001, "fraction of differing pixels allowed (0.001 = 0.1%)")
		quiet   = flag.Bool("quiet", false, "only print on failure")
		table   = flag.Bool("table", false, "compare every shot in internal/demos against its baseline")
		dir     = flag.String("dir", "dist/capture-visreg", "with -table: where the captures live")
		update  = flag.Bool("update", false, "with -table: adopt the captures that differ into the baselines")
	)
	flag.Parse()

	if *table {
		os.Exit(runTable(*dir, *tol, *maxPct, *quiet, *update))
	}

	if *want == "" || *got == "" {
		fmt.Fprintln(os.Stderr, "visreg: -want and -got are required")
		flag.Usage()
		os.Exit(2)
	}

	w, err := readPNG(*want)
	if err != nil {
		fmt.Fprintf(os.Stderr, "visreg: baseline: %v\n", err)
		os.Exit(2)
	}
	g, err := readPNG(*got)
	if err != nil {
		fmt.Fprintf(os.Stderr, "visreg: capture: %v\n", err)
		os.Exit(2)
	}

	res := Compare(w, g, Options{Tolerance: *tol})
	res.Baseline, res.Capture = *want, *got

	if *out != "" && res.Different() {
		if err := writeDiff(*out, w, g, res); err != nil {
			fmt.Fprintf(os.Stderr, "visreg: diff image: %v\n", err)
		} else if !*quiet {
			fmt.Printf("diff image: %s\n", *out)
		}
	}
	if *jsonOut != "" {
		if err := writeJSON(*jsonOut, res); err != nil {
			fmt.Fprintf(os.Stderr, "visreg: json: %v\n", err)
			os.Exit(2)
		}
	}

	ok := res.SameShape && res.Ratio() <= *maxPct
	if !*quiet || !ok {
		fmt.Println(res.Summary())
	}
	if !ok {
		fmt.Printf("FAIL: %.4f%% of pixels differ, limit %.4f%%\n", res.Ratio()*100, *maxPct*100)
		os.Exit(1)
	}
}

// runTable compares the whole capture set. One process per shot was the old
// shape in the Makefile; it meant nine chances to forget a line, and no single
// place that knew how many pictures there are. The table knows.
// runTable compares the whole capture set. With update set, a shot that differs
// is adopted: the capture is copied over the baseline and counted as updated, not
// as a failure.
//
// Updating deliberately beats `make baseline` for the everyday case: that target
// rewrites all 26 baselines, so a shot nobody meant to touch is quietly re-blessed
// too. This one touches only the shots that actually moved — the list printed is
// the review.
func runTable(dir string, tol int, maxPct float64, quiet, update bool) int {
	bad, updated := 0, 0
	for _, s := range demos.Shots() {
		want := demos.BaselinePath(s.Name)
		got := filepath.Join(dir, s.Name, "frame.png")
		w, err := readPNG(want)
		if err != nil {
			fmt.Printf("FAIL %s: baseline: %v\n", s.Name, err)
			bad++
			continue
		}
		g, err := readPNG(got)
		if err != nil {
			fmt.Printf("FAIL %s: capture: %v\n", s.Name, err)
			bad++
			continue
		}
		res := Compare(w, g, Options{Tolerance: tol})
		res.Baseline, res.Capture = want, got
		if res.Different() {
			out := filepath.Join(dir, s.Name+".diff.png")
			if err := writeDiff(out, w, g, res); err == nil && !quiet {
				fmt.Printf("  diff image: %s\n", out)
			}
		}
		ok := res.SameShape && res.Ratio() <= maxPct
		if ok {
			if !quiet {
				fmt.Printf("ok   %s: %s\n", s.Name, res.Summary())
			}
			continue
		}
		if update {
			if err := copyFile(got, want); err != nil {
				fmt.Printf("FAIL %s: update: %v\n", s.Name, err)
				bad++
				continue
			}
			updated++
			if !quiet {
				fmt.Printf("upd  %s: %s\n", s.Name, res.Summary())
			}
			continue
		}
		fmt.Printf("FAIL %s: %s\n", s.Name, res.Summary())
		bad++
	}
	if updated > 0 {
		fmt.Printf("visreg: %d of %d baselines updated\n", updated, len(demos.Shots()))
		if bad == 0 {
			return 0
		}
	}
	if bad > 0 {
		fmt.Printf("visreg: %d of %d baselines regressed\n", bad, len(demos.Shots()))
		return 1
	}
	fmt.Printf("visreg: %d baselines match\n", len(demos.Shots()))
	return 0
}

// copyFile replaces dst with src, going through a temporary name so an
// interrupted run cannot leave a half-written baseline behind.
func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// Options tunes the comparison.
type Options struct {
	// Tolerance is the per-channel difference that still counts as equal. Two is
	// enough to absorb the rounding of a GPU blend while catching a one-step
	// palette shift in a font or a sprite.
	Tolerance int
}

// Result is what Compare found.
type Result struct {
	Baseline string `json:"baseline,omitempty"`
	Capture  string `json:"capture,omitempty"`
	WantW    int    `json:"want_w,omitempty"` // baseline size
	WantH    int    `json:"want_h,omitempty"`
	GotW     int    `json:"got_w,omitempty"` // capture size
	GotH     int    `json:"got_h,omitempty"`
	// SameShape is false when the two images differ in size, which is always a
	// regression: the logical canvas is fixed.
	SameShape bool `json:"same_shape"`
	// DiffPixels is how many pixels exceeded Tolerance on some channel.
	DiffPixels int `json:"diff_pixels"`
	// TotalPixels is the image area, for the ratio.
	TotalPixels int `json:"total_pixels"`
	// MaxDelta is the largest single-channel difference found.
	MaxDelta int `json:"max_delta"`
	// Box is the bounding box of the differing pixels, in image coordinates.
	Box image.Rectangle `json:"box"`
}

// Ratio is the fraction of differing pixels.
func (r Result) Ratio() float64 {
	if r.TotalPixels == 0 {
		return 0
	}
	return float64(r.DiffPixels) / float64(r.TotalPixels)
}

// Different reports whether anything changed at all, shape included.
func (r Result) Different() bool { return !r.SameShape || r.DiffPixels > 0 }

// Same reports a pixel-identical comparison.
func (r Result) Same() bool { return r.SameShape && r.DiffPixels == 0 }

// Summary is one line a human can paste into a report.
func (r Result) Summary() string {
	if !r.SameShape {
		return fmt.Sprintf("size changed: baseline %dx%d, capture %dx%d", r.WantW, r.WantH, r.GotW, r.GotH)
	}
	if r.DiffPixels == 0 {
		return fmt.Sprintf("ok: %dx%d identical (%d px)", r.WantW, r.WantH, r.TotalPixels)
	}
	return fmt.Sprintf("%dx%d: %d of %d px differ (%.3f%%), max channel delta %d, box %v",
		r.WantW, r.WantH, r.DiffPixels, r.TotalPixels, r.Ratio()*100, r.MaxDelta, r.Box)
}

// Compare measures how far two images are apart. The images are compared over
// their overlapping area when the sizes differ, and the size difference itself is
// recorded rather than treated as an error, so the caller decides what matters.
func Compare(want, got image.Image, opt Options) Result {
	tol := opt.Tolerance
	if tol < 0 {
		tol = 0
	}
	wb, gb := want.Bounds(), got.Bounds()
	res := Result{
		WantW: wb.Dx(), WantH: wb.Dy(),
		GotW: gb.Dx(), GotH: gb.Dy(),
		SameShape: wb.Dx() == gb.Dx() && wb.Dy() == gb.Dy(),
	}

	w := minInt(wb.Dx(), gb.Dx())
	h := minInt(wb.Dy(), gb.Dy())
	res.TotalPixels = w * h

	first := true
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			wr, wg, wb2, wa := want.At(wb.Min.X+x, wb.Min.Y+y).RGBA()
			gr, gg, gb2, ga := got.At(gb.Min.X+x, gb.Min.Y+y).RGBA()
			d := maxInt(
				channelDelta(wr, gr),
				maxInt(channelDelta(wg, gg), maxInt(channelDelta(wb2, gb2), channelDelta(wa, ga))),
			)
			if d > res.MaxDelta {
				res.MaxDelta = d
			}
			if d <= tol {
				continue
			}
			res.DiffPixels++
			if first {
				res.Box = image.Rect(x, y, x+1, y+1)
				first = false
			} else {
				res.Box = res.Box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return res
}

// channelDelta converts 16-bit colour values to an 8-bit difference, which is the
// scale Tolerance is documented in.
func channelDelta(a, b uint32) int {
	d := int(a>>8) - int(b>>8)
	if d < 0 {
		d = -d
	}
	return d
}

// writeDiff saves the capture with every differing pixel painted magenta, so the
// change is visible at a glance instead of described.
func writeDiff(path string, want, got image.Image, res Result) error {
	gb := got.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, gb.Dx(), gb.Dy()))
	for y := 0; y < gb.Dy(); y++ {
		for x := 0; x < gb.Dx(); x++ {
			c := got.At(gb.Min.X+x, gb.Min.Y+y)
			dst.Set(x, y, c)
		}
	}
	if res.SameShape {
		// Re-walk with the same rule Compare used, so the highlight matches the
		// count exactly.
		marker := color.RGBA{R: 255, G: 0, B: 255, A: 255}
		for y := 0; y < gb.Dy(); y++ {
			for x := 0; x < gb.Dx(); x++ {
				wr, wg, wb, wa := want.At(x, y).RGBA()
				gr, gg, gbb, ga := got.At(x, y).RGBA()
				d := maxInt(channelDelta(wr, gr), maxInt(channelDelta(wg, gg), maxInt(channelDelta(wb, gbb), channelDelta(wa, ga))))
				if d > 2 {
					dst.Set(x, y, marker)
				}
			}
		}
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return writePNG(path, dst)
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return img, nil
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func writeJSON(path string, v any) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func minInt(a, b int) int {
	return int(math.Min(float64(a), float64(b)))
}

func maxInt(a, b int) int {
	return int(math.Max(float64(a), float64(b)))
}
