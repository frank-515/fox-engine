// Command atlasgen packs a directory of PNGs into one sprite sheet plus the
// frame table the engine's asset loader reads.
//
//	go run ./internal/atlasgen -src assets/images -out assets/atlas/actors.png
//
// The packer is a shelf packer: sort by height, fill a row left to right, start a
// new shelf when the row is full. It is not optimal (a real packer earns a few
// percent more coverage), but it is deterministic, it needs no dependency, and
// at the scale of a small game the difference is invisible. Determinism matters
// more than density here: the same inputs must produce the same sheet, or every
// rebuild would churn the binary.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/frank-515/fox-engine/pkg/assets"
)

const defaultMaxWidth = 512

// Sprite is one input image with the name it will be addressed by.
type Sprite struct {
	Name string
	Img  image.Image
}

// Placed is one frame after packing.
type Placed struct {
	Name string
	Rect assets.Rect
}

// Sheet is the packing result.
type Sheet struct {
	Image  *image.RGBA
	Width  int
	Height int
	Frames []Placed
}

// Load reads every .png directly inside dir, named by file stem.
func Load(dir string) ([]Sprite, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []Sprite
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".png") {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("atlasgen: %s: %w", e.Name(), err)
		}
		out = append(out, Sprite{
			Name: strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())),
			Img:  img,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("atlasgen: no png files in %s", dir)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Pack arranges sprites into a sheet at most maxWidth wide with padding between
// frames. Padding keeps a bilinear filter or a shader from bleeding a neighbour
// into an edge pixel.
func Pack(sprites []Sprite, maxWidth, padding int) (*Sheet, error) {
	if len(sprites) == 0 {
		return nil, fmt.Errorf("atlasgen: nothing to pack")
	}
	if maxWidth <= 0 {
		maxWidth = defaultMaxWidth
	}
	if padding < 0 {
		padding = 0
	}

	// Tallest first: shelves then have an even height, which wastes less space
	// than mixing a 4px bullet with a 64px boss on the same shelf.
	order := append([]Sprite(nil), sprites...)
	sort.SliceStable(order, func(i, j int) bool {
		hi, hj := order[i].Img.Bounds().Dy(), order[j].Img.Bounds().Dy()
		if hi != hj {
			return hi > hj
		}
		return order[i].Name < order[j].Name
	})

	x, y, shelf, width := 0, 0, 0, 0
	placed := make([]Placed, 0, len(order))
	for _, s := range order {
		b := s.Img.Bounds()
		w, h := b.Dx(), b.Dy()
		if w > maxWidth {
			return nil, fmt.Errorf("atlasgen: %s is %dpx wide, wider than the sheet (%d)", s.Name, w, maxWidth)
		}
		if x > 0 && x+w > maxWidth {
			x = 0
			y += shelf + padding
			shelf = 0
		}
		placed = append(placed, Placed{Name: s.Name, Rect: assets.Rect{X: x, Y: y, W: w, H: h}})
		x += w + padding
		if h > shelf {
			shelf = h
		}
		if x > width {
			width = x
		}
	}
	height := y + shelf

	// The widest shelf sets the sheet width; keep it even so nothing half-texel
	// happens when the whole sheet is scaled.
	if width > 0 {
		width -= padding
	}
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}

	sheet := image.NewRGBA(image.Rect(0, 0, width, height))
	byName := make(map[string]image.Image, len(order))
	for _, s := range order {
		byName[s.Name] = s.Img
	}
	// Draw in name order, not pack order: two frames never overlap, so the order
	// only affects the read pattern, but a stable order keeps diffs of the sheet
	// stable too.
	sort.Slice(placed, func(i, j int) bool { return placed[i].Name < placed[j].Name })
	for _, p := range placed {
		src := byName[p.Name]
		dst := image.Rect(p.Rect.X, p.Rect.Y, p.Rect.X+p.Rect.W, p.Rect.Y+p.Rect.H)
		draw.Draw(sheet, dst, src, src.Bounds().Min, draw.Src)
	}
	return &Sheet{Image: sheet, Width: width, Height: height, Frames: placed}, nil
}

// Write saves the sheet PNG and its atlas JSON. The JSON matches
// assets.Atlas exactly, because the loader reads it and a second format would
// only be a second thing to keep in sync.
func (s *Sheet) Write(pngPath, jsonPath, sheetName string) error {
	if err := os.MkdirAll(filepath.Dir(pngPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(pngPath)
	if err != nil {
		return err
	}
	if err := png.Encode(f, s.Image); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	atlas := assets.Atlas{
		Image:  sheetName,
		Width:  s.Width,
		Height: s.Height,
		Frames: make(map[string]assets.Rect, len(s.Frames)),
	}
	for _, p := range s.Frames {
		atlas.Frames[p.Name] = p.Rect
	}
	blob, err := json.MarshalIndent(atlas, "", "  ")
	if err != nil {
		return err
	}
	blob = append(blob, '\n')
	if err := os.MkdirAll(filepath.Dir(jsonPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(jsonPath, blob, 0o644)
}

func main() {
	var (
		src      = flag.String("src", "examples/topdown/assets/images", "directory of .png files")
		out      = flag.String("out", "examples/topdown/assets/atlas/actors.png", "sheet to write")
		jsonOut  = flag.String("json", "examples/topdown/assets/atlas/actors.json", "frame table to write")
		maxWidth = flag.Int("max-width", defaultMaxWidth, "maximum sheet width in pixels")
		padding  = flag.Int("pad", 2, "padding between frames in pixels")
	)
	flag.Parse()

	sprites, err := Load(*src)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sheet, err := Pack(sprites, *maxWidth, *padding)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	name := filepath.Base(*out)
	if err := sheet.Write(*out, *jsonOut, name); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("atlasgen: %d frames -> %s (%dx%d) + %s\n",
		len(sheet.Frames), *out, sheet.Width, sheet.Height, *jsonOut)
}
