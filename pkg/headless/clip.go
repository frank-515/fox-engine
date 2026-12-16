package headless

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
)

// Clip is a crop of the logical canvas, optionally magnified.
//
// It exists so an agent can look at a 40×40 region around the player instead of
// an entire 480×270 frame: at 1:1 the fox is 12 pixels tall and no model reads
// that; at 8× it is unmistakable, and the PNG is still smaller than the frame.
// Scale uses nearest neighbour, because a magnified pixel-art sprite must stay
// crisp and an interpolated one lies about the pixels.
type Clip struct {
	X     int `json:"x"`
	Y     int `json:"y"`
	W     int `json:"w"`
	H     int `json:"h"`
	Scale int `json:"scale"`
}

// Validate checks the clip against a canvas of w×h and fills a zero scale with 1.
func (c *Clip) Validate(w, h int) error {
	if c.W <= 0 || c.H <= 0 {
		return fmt.Errorf("clip needs w and h (got %dx%d); the canvas is %dx%d", c.W, c.H, w, h)
	}
	if c.Scale <= 0 {
		c.Scale = 1
	}
	if c.Scale > MaxClipScale {
		return fmt.Errorf("clip scale %d exceeds %d", c.Scale, MaxClipScale)
	}
	if c.X < 0 || c.Y < 0 || c.X+c.W > w || c.Y+c.H > h {
		return fmt.Errorf("clip %d,%d %dx%d is outside the %dx%d canvas", c.X, c.Y, c.W, c.H, w, h)
	}
	return nil
}

// MaxClipScale caps magnification: 16× of a 480×270 canvas is already 7680 wide,
// and beyond that the file is bigger than the answer.
const MaxClipScale = 16

// Diff is how two frames differ, as numbers rather than adjectives.
//
// "It looks the same" is not a test result. This says how many pixels moved, how
// far, and where — enough for a tool to decide "that is the animation" versus
// "that is a regression at the wrong end of the screen".
type Diff struct {
	// Width and Height are the compared canvas size. Two fields, not a group:
	// a group shares one tag, so encoding/json sees the name twice and drops
	// both of them (go vet's structtag check has the same opinion).
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// Changed is the number of pixels whose RGBA differs at all.
	Changed int `json:"changed"`
	// Total is Width * Height.
	Total int `json:"total,omitempty"`
	// Ratio is Changed / Total.
	Ratio float64 `json:"ratio,omitempty"`
	// MaxDelta is the largest single-channel difference, 0–255.
	MaxDelta int `json:"maxDelta,omitempty"`
	// Box is the changed region: x, y, width, height. Empty when nothing changed.
	Box [4]int `json:"box,omitempty"`
	// Path is the diff image, when one was asked for.
	Path string `json:"path,omitempty"`
}

// pixels returns the canvas as straight pixel data.
//
// ReadPixels only works once the game loop is running, which is exactly when a
// session handles commands: the host runs them inside Update. A purely fake world
// (tests) never gets here.
func (s *Session) pixels(img *ebiten.Image) (*image.RGBA, error) {
	if img == nil {
		return nil, errors.New("frame: the world has no drawn frame yet (step once first)")
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	// ReadPixels copies ARGB-premultiplied bytes and does not report failure: a
	// canvas that is not ready yet is caught by the nil check above.
	img.ReadPixels(dst.Pix)
	return dst, nil
}

// crop returns a cropped, magnified copy of src.
func crop(src *image.RGBA, c Clip) *image.RGBA {
	box := image.Rect(c.X, c.Y, c.X+c.W, c.Y+c.H)
	out := image.NewRGBA(image.Rect(0, 0, c.W*c.Scale, c.H*c.Scale))
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			// One source pixel becomes a scale×scale block: a copy per texel, not
			// an interpolation, so the magnified image is the truth.
			col := src.RGBAAt(box.Min.X+x, box.Min.Y+y)
			for dy := 0; dy < c.Scale; dy++ {
				row := out.Pix[out.PixOffset(x*c.Scale, y*c.Scale+dy):]
				for dx := 0; dx < c.Scale; dx++ {
					row[dx*4+0] = col.R
					row[dx*4+1] = col.G
					row[dx*4+2] = col.B
					row[dx*4+3] = col.A
				}
			}
		}
	}
	return out
}

// diffFrames compares the current canvas with a PNG on disk.
func (s *Session) diffFrames(path, out string) (Diff, error) {
	if path == "" {
		return Diff{}, errors.New("diff needs \"path\": the PNG to compare against")
	}
	img, err := s.World.Frame()
	if err != nil {
		return Diff{}, err
	}
	cur, err := s.pixels(img)
	if err != nil {
		return Diff{}, err
	}

	f, err := os.Open(path)
	if err != nil {
		return Diff{}, fmt.Errorf("diff: %w", err)
	}
	defer f.Close()
	want, err := png.Decode(f)
	if err != nil {
		return Diff{}, fmt.Errorf("diff: %s is not a PNG: %w", path, err)
	}
	wb := want.Bounds()
	cb := cur.Bounds()
	if wb.Dx() != cb.Dx() || wb.Dy() != cb.Dy() {
		return Diff{}, fmt.Errorf("diff: %s is %dx%d, the canvas is %dx%d",
			path, wb.Dx(), wb.Dy(), cb.Dx(), cb.Dy())
	}

	d := Diff{Width: cb.Dx(), Height: cb.Dy(), Total: cb.Dx() * cb.Dy()}
	minX, minY := cb.Dx(), cb.Dy()
	maxX, maxY := -1, -1

	var marked *image.RGBA
	if out != "" {
		marked = image.NewRGBA(cb)
		draw.Draw(marked, cb, cur, image.Point{}, draw.Src)
	}

	for y := 0; y < cb.Dy(); y++ {
		for x := 0; x < cb.Dx(); x++ {
			c := cur.RGBAAt(x, y)
			// The PNG was decoded to non-premultiplied RGBA; the canvas is
			// premultiplied. Converting through the colour model puts both on
			// the same scale, so an opaque game compares exactly.
			w := color.RGBAModel.Convert(want.At(wb.Min.X+x, wb.Min.Y+y)).(color.RGBA)
			dr, dg, db, da := absDiff(c.R, w.R), absDiff(c.G, w.G), absDiff(c.B, w.B), absDiff(c.A, w.A)
			if dr == 0 && dg == 0 && db == 0 && da == 0 {
				continue
			}
			d.Changed++
			for _, v := range [4]int{dr, dg, db, da} {
				if v > d.MaxDelta {
					d.MaxDelta = v
				}
			}
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if marked != nil {
				marked.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			}
		}
	}

	if d.Changed > 0 {
		d.Box = [4]int{minX, minY, maxX - minX + 1, maxY - minY + 1}
		d.Ratio = float64(d.Changed) / float64(d.Total)
	}
	if marked != nil {
		f, err := os.Create(out)
		if err != nil {
			return d, fmt.Errorf("diff: %w", err)
		}
		defer f.Close()
		if err := png.Encode(f, marked); err != nil {
			return d, fmt.Errorf("diff: %w", err)
		}
		d.Path = out
	}
	return d, nil
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
