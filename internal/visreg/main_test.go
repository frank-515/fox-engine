package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func canvas(w, h int, fill color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, fill)
		}
	}
	return img
}

func TestIdenticalImagesPass(t *testing.T) {
	a := canvas(16, 16, color.RGBA{10, 20, 30, 255})
	b := canvas(16, 16, color.RGBA{10, 20, 30, 255})
	res := Compare(a, b, Options{})
	if !res.Same() {
		t.Fatalf("identical images were not equal: %s", res.Summary())
	}
	if res.Ratio() != 0 || res.MaxDelta != 0 {
		t.Errorf("ratio %v max %v, want 0/0", res.Ratio(), res.MaxDelta)
	}
}

func TestWithinToleranceIsNotADiff(t *testing.T) {
	a := canvas(8, 8, color.RGBA{100, 100, 100, 255})
	b := canvas(8, 8, color.RGBA{102, 101, 100, 255}) // two steps on one channel
	if res := Compare(a, b, Options{Tolerance: 2}); res.Different() {
		t.Errorf("a 2-step difference inside tolerance was reported: %s", res.Summary())
	}
	if res := Compare(a, b, Options{Tolerance: 1}); res.DiffPixels != 64 {
		t.Errorf("with tolerance 1 the difference should be caught: %s", res.Summary())
	}
}

func TestSinglePixelChangeIsCaught(t *testing.T) {
	a := canvas(20, 20, color.RGBA{0, 0, 0, 255})
	b := canvas(20, 20, color.RGBA{0, 0, 0, 255})
	b.Set(7, 9, color.RGBA{255, 255, 255, 255})
	res := Compare(a, b, Options{})
	if res.DiffPixels != 1 {
		t.Fatalf("diff pixels = %d, want 1", res.DiffPixels)
	}
	want := image.Rect(7, 9, 8, 10)
	if res.Box != want {
		t.Errorf("box = %v, want %v", res.Box, want)
	}
	if res.MaxDelta != 255 {
		t.Errorf("max delta = %d, want 255", res.MaxDelta)
	}
	if res.Ratio() != 1.0/400.0 {
		t.Errorf("ratio = %v", res.Ratio())
	}
}

func TestBoxCoversAllDifferences(t *testing.T) {
	a := canvas(32, 32, color.RGBA{0, 0, 0, 255})
	b := canvas(32, 32, color.RGBA{0, 0, 0, 255})
	b.Set(2, 3, color.RGBA{255, 0, 0, 255})
	b.Set(28, 20, color.RGBA{0, 255, 0, 255})
	res := Compare(a, b, Options{})
	want := image.Rect(2, 3, 29, 21)
	if res.Box != want {
		t.Errorf("box = %v, want %v", res.Box, want)
	}
}

func TestSizeChangeIsAlwaysADifference(t *testing.T) {
	a := canvas(480, 270, color.RGBA{0, 0, 0, 255})
	b := canvas(480, 240, color.RGBA{0, 0, 0, 255})
	res := Compare(a, b, Options{})
	if res.SameShape {
		t.Fatal("a size change reported the same shape")
	}
	if !res.Different() {
		t.Error("a size change was not a difference")
	}
	if res.TotalPixels != 480*240 {
		t.Errorf("total = %d, want the overlapping area", res.TotalPixels)
	}
}

func TestAlphaIsCompared(t *testing.T) {
	a := canvas(4, 4, color.RGBA{0, 0, 0, 0})
	b := canvas(4, 4, color.RGBA{0, 0, 0, 255})
	if res := Compare(a, b, Options{}); res.DiffPixels != 16 {
		t.Errorf("an alpha-only change gave %d diffs, want 16", res.DiffPixels)
	}
}

func TestDiffImageAndJSONAreWritten(t *testing.T) {
	dir := t.TempDir()
	a := canvas(12, 12, color.RGBA{0, 0, 0, 255})
	b := canvas(12, 12, color.RGBA{0, 0, 0, 255})
	b.Set(3, 3, color.RGBA{255, 255, 255, 255})
	res := Compare(a, b, Options{})

	diffPath := filepath.Join(dir, "diff.png")
	if err := writeDiff(diffPath, a, b, res); err != nil {
		t.Fatal(err)
	}
	img, err := readPNG(diffPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, _ = img.At(3, 3).RGBA(); img.Bounds().Dx() != 12 {
		t.Error("diff image has the wrong size")
	}

	jsonPath := filepath.Join(dir, "res.json")
	if err := writeJSON(jsonPath, res); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(jsonPath)
	if err != nil || len(data) == 0 {
		t.Fatalf("json not written: %v", err)
	}
}

func TestSummaryMentionsTheShapeWhenItChanged(t *testing.T) {
	a := canvas(4, 4, color.RGBA{0, 0, 0, 255})
	b := canvas(5, 4, color.RGBA{0, 0, 0, 255})
	if s := Compare(a, b, Options{}).Summary(); s == "" || s[:13] != "size changed:" {
		t.Errorf("summary = %q", s)
	}
}
