package main

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/frank-515/fox-engine/pkg/assets"
)

func sprite(name string, w, h int) Sprite {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	// A single opaque pixel so a sheet drawn from this is not all zeros.
	img.Set(0, 0, image.White)
	return Sprite{Name: name, Img: img}
}

func TestPackPutsEveryFrameInsideTheSheetWithoutOverlap(t *testing.T) {
	sprites := []Sprite{
		sprite("fox", 16, 16),
		sprite("crate", 12, 12),
		sprite("moss", 16, 8),
		sprite("bullet", 4, 4),
	}
	for _, maxWidth := range []int{16, 32, 64, 512} {
		sheet, err := Pack(sprites, maxWidth, 2)
		if err != nil {
			t.Fatalf("maxWidth %d: %v", maxWidth, err)
		}
		if len(sheet.Frames) != len(sprites) {
			t.Fatalf("maxWidth %d: %d frames, want %d", maxWidth, len(sheet.Frames), len(sprites))
		}
		bounds := sheet.Image.Bounds()
		if sheet.Width != bounds.Dx() || sheet.Height != bounds.Dy() {
			t.Fatalf("reported size %dx%d does not match the image %v", sheet.Width, sheet.Height, bounds)
		}
		seen := make(map[string]assets.Rect, len(sheet.Frames))
		for _, f := range sheet.Frames {
			if !f.Rect.R().In(bounds) {
				t.Fatalf("maxWidth %d: frame %q at %v leaves the sheet %v", maxWidth, f.Name, f.Rect.R(), bounds)
			}
			if f.Rect.W > maxWidth {
				t.Fatalf("maxWidth %d: frame %q is %d wide", maxWidth, f.Name, f.Rect.W)
			}
			seen[f.Name] = f.Rect
		}
		// Overlap check: at padding 0 two frames may touch, never intersect.
		rects := make([]assets.Rect, 0, len(seen))
		for _, r := range seen {
			rects = append(rects, r)
		}
		for i := range rects {
			for j := i + 1; j < len(rects); j++ {
				if rects[i].R().Overlaps(rects[j].R()) {
					t.Fatalf("maxWidth %d: frames %v and %v overlap", maxWidth, rects[i].R(), rects[j].R())
				}
			}
		}
	}
}

func TestPackIsDeterministic(t *testing.T) {
	sprites := []Sprite{
		sprite("b", 10, 10),
		sprite("a", 10, 10),
		sprite("c", 20, 6),
	}
	first, err := Pack(sprites, 32, 2)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Pack([]Sprite{sprites[2], sprites[0], sprites[1]}, 32, 2)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(first.Frames)
	b, _ := json.Marshal(second.Frames)
	if string(a) != string(b) {
		t.Fatalf("packing depends on input order:\n%s\n%s", a, b)
	}
	if first.Width != second.Width || first.Height != second.Height {
		t.Fatalf("sizes differ: %dx%d vs %dx%d", first.Width, first.Height, second.Width, second.Height)
	}
}

func TestWriteProducesAnAtlasTheLoaderAccepts(t *testing.T) {
	sprites := []Sprite{sprite("fox", 16, 16), sprite("crate", 12, 12)}
	sheet, err := Pack(sprites, 64, 2)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "actors.png")
	jsonPath := filepath.Join(dir, "actors.json")
	if err := sheet.Write(pngPath, jsonPath, "actors.png"); err != nil {
		t.Fatal(err)
	}

	blob, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := assets.ParseAtlas(blob)
	if err != nil {
		t.Fatalf("the loader rejects what we wrote: %v", err)
	}
	if atlas.Image != "actors.png" || atlas.Width != sheet.Width || atlas.Height != sheet.Height {
		t.Fatalf("atlas header = %+v", atlas)
	}
	if _, ok := atlas.Frame("fox"); !ok {
		t.Fatal("fox frame is missing")
	}
	if _, err := os.Stat(pngPath); err != nil {
		t.Fatalf("sheet png: %v", err)
	}
}

func TestPackRejectsASpriteWiderThanTheSheet(t *testing.T) {
	if _, err := Pack([]Sprite{sprite("wide", 40, 4)}, 32, 2); err == nil {
		t.Fatal("packed a frame wider than the sheet")
	}
}

func TestLoadNamesFramesByFileStem(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []struct {
		name string
		w, h int
	}{{"fox.png", 16, 16}, {"crate.png", 12, 12}} {
		out, err := os.Create(filepath.Join(dir, f.name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(out, image.NewRGBA(image.Rect(0, 0, f.w, f.h))); err != nil {
			out.Close()
			t.Fatal(err)
		}
		out.Close()
	}
	sprites, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sprites) != 2 || sprites[0].Name != "crate" || sprites[1].Name != "fox" {
		t.Fatalf("loaded %+v", sprites)
	}
}

func TestLoadRejectsAnEmptyDirectory(t *testing.T) {
	if _, err := Load(t.TempDir()); err == nil {
		t.Fatal("Load accepted a directory with no png files")
	}
}
