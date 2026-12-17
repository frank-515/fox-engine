package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	// Registers the PNG decoder used below; the loader registers it in the same
	// way, so this test decodes exactly what the game decodes.
	_ "image/png"

	"github.com/frank-515/fox-engine/pkg/assets"
	"github.com/frank-515/fox-engine/pkg/pak"
)

// TestPackedAssetsMatchTheSource is the claim the .pak format is built on: what
// the game decodes out of a container is byte-for-byte, and then pixel-for-pixel,
// what it decodes out of the source directory.
//
// Two separate runs of the demo cannot prove this. The camera smooths toward its
// target using wall-clock time, so two runs that finish a frame 6ms apart differ
// in thousands of pixels for reasons that have nothing to do with assets. This
// test removes the clock from the question and compares the decoded content
// directly: bytes first (that is what the SHA-256 list promises), then the
// decoded pixel buffer (that is what the renderer actually consumes).
func TestPackedAssetsMatchTheSource(t *testing.T) {
	// The asset directory is built here rather than borrowed from a demo: this
	// test is about the container and the manifest, and a demo that changes its
	// art must not be able to change what it proves.
	src := t.TempDir()
	writeFixture(t, src)

	dst := filepath.Join(t.TempDir(), "game.pak")
	st, err := pak.Write(dst, src)
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	if st.Files == 0 {
		t.Fatal("packed zero files")
	}

	r, err := pak.Open(dst)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer r.Close()

	// Every listed file must decode to the same bytes and the same pixels as the
	// file on disk. The manifest is what the loader will ask for, so the list is
	// the right set of paths to walk.
	raw, err := os.ReadFile(filepath.Join(src, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	m, err := assets.ParseManifest(raw)
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}

	paths := map[string]bool{"manifest.json": true}
	for _, sc := range m.Scenes {
		for _, p := range sc.Images {
			paths[p] = true
		}
		for _, a := range sc.Atlases {
			paths[a.Image] = true
			paths[a.Data] = true
		}
		for _, f := range sc.Fonts {
			paths[f.Path] = true
		}
	}

	for p := range paths {
		disk, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(p)))
		if err != nil {
			t.Fatalf("%s: read from disk: %v", p, err)
		}
		packed, err := r.ReadFile(p)
		if err != nil {
			t.Fatalf("%s: read from pak: %v", p, err)
		}
		if !bytes.Equal(disk, packed) {
			t.Fatalf("%s: packed bytes differ from the source (%d vs %d bytes)", p, len(packed), len(disk))
		}

		// The 7MB font is not an image; comparing its bytes is the whole story.
		if !strings.HasSuffix(p, ".png") {
			continue
		}
		srcImg, _, err := image.Decode(bytes.NewReader(disk))
		if err != nil {
			t.Fatalf("%s: decode source: %v", p, err)
		}
		pakImg, _, err := image.Decode(bytes.NewReader(packed))
		if err != nil {
			t.Fatalf("%s: decode packed: %v", p, err)
		}
		if !samePixels(srcImg, pakImg) {
			t.Fatalf("%s: decoded pixels differ between source and pak", p)
		}
	}
}

// fixtureManifest lists exactly what writeFixture puts on disk. Images plus the
// manifest is the smallest scene the loader accepts, which is the point: the pak
// format is not allowed to depend on a demo shipping a font or an audio bed.
const fixtureManifest = `{
  "version": 1,
  "scenes": {
    "level": {
      "images": ["images/dot.png", "images/strip.png"]
    }
  }
}`

// writeFixture lays out two images of different sizes into dir: a 3x2 with an
// alpha ramp and a 1x5 strip. Two sizes because a container that lost a row or
// a column would still "decode" a single square.
func writeFixture(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(fixtureManifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dot := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			dot.SetNRGBA(x, y, color.NRGBA{R: uint8(30 * x), G: uint8(80 * y), B: 200, A: uint8(255 - 40*x - 40*y)})
		}
	}
	strip := image.NewNRGBA(image.Rect(0, 0, 1, 5))
	for y := 0; y < 5; y++ {
		strip.SetNRGBA(0, y, color.NRGBA{R: 250, G: uint8(20 * y), B: 10, A: 255})
	}
	for name, img := range map[string]*image.NRGBA{"images/dot.png": dot, "images/strip.png": strip} {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("%s: create: %v", name, err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatalf("%s: encode: %v", name, err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("%s: close: %v", name, err)
		}
	}
}

// samePixels compares two images by their RGBA values. Bounds are checked first
// because a crop and a full image with the same content should not pass.
func samePixels(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	ba, bb := a.Bounds(), b.Bounds()
	for y := ba.Min.Y; y < ba.Max.Y; y++ {
		for x := ba.Min.X; x < ba.Max.X; x++ {
			r1, g1, b1, a1 := a.At(x, y).RGBA()
			r2, g2, b2, a2 := b.At(x+bb.Min.X-ba.Min.X, y+bb.Min.Y-ba.Min.Y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				return false
			}
		}
	}
	return true
}
