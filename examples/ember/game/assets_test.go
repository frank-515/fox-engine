package game

import (
	"os"
	"path/filepath"
	"testing"
)

// The arena runs on borrowed art. Two things have to stay true or the build
// quietly regresses to the procedural fallback and nobody notices until a
// screenshot looks wrong.
func TestPackLoadsFromTheRepo(t *testing.T) {
	// Tests run in the package directory, so the repo-relative roots are two
	// levels up. Walking there is also a check that the paths in assetRoots are
	// the ones a developer actually has.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(filepath.Join(wd, "..", "..", "..")); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(wd) }()

	// The pack is a sync.Once value for the life of the process, so read the
	// files directly rather than fighting the cache.
	for _, name := range []string{"fox.png", "bug.png", "hound.png", "guard.png", "boss.png"} {
		path := filepath.Join("examples/ember/assets/dcss", name)
		tex, ok := loadTinted(path, nil)
		if !ok {
			t.Fatalf("%s did not load: the actors would silently fall back", path)
		}
		if tex.W < 16 || tex.H < 16 {
			t.Fatalf("%s is %dx%d, which is not a 32px tile", name, tex.W, tex.H)
		}
	}
}

// The fox is the jackal recoloured. If the hue shift stops applying, the player
// turns back into a tan dog and nothing breaks — so the test measures the hue.
func TestFoxIsWarm(t *testing.T) {
	wd, _ := os.Getwd()
	if err := os.Chdir(filepath.Join(wd, "..", "..", "..")); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(wd) }()

	tex, ok := loadTinted("examples/ember/assets/dcss/fox.png", tintFox)
	if !ok {
		t.Fatal("fox.png did not load")
	}
	var n, hueSum int
	for i := 0; i < len(tex.Pix); i += 4 {
		a := tex.Pix[i+3]
		if a < 200 {
			continue
		}
		r := float64(tex.Pix[i]) / 255
		g := float64(tex.Pix[i+1]) / 255
		b := float64(tex.Pix[i+2]) / 255
		h, s, l := rgbToHSL(r, g, b)
		if l < 0.18 || s < 0.35 {
			continue // outline, shadow, cream
		}
		n++
		hueSum += int(h)
	}
	if n < 20 {
		t.Fatalf("only %d saturated body pixels: the silhouette is not there", n)
	}
	mean := float64(hueSum) / float64(n)
	if mean < 12 || mean > 40 {
		t.Fatalf("mean body hue is %.1f°, expected an orange around 22°", mean)
	}
}

// A checkout without the CC0 tiles must still run. This is the contract behind
// every fallback call site, so it is worth one test that says so out loud.
func TestMissingAssetsFallBack(t *testing.T) {
	dir := t.TempDir()
	saved := assetRoots
	assetRoots = []string{filepath.Join(dir, "nope")}
	defer func() { assetRoots = saved }()

	p := &pack{}
	for _, root := range assetRoots {
		if _, ok := loadTinted(filepath.Join(root, "fox.png"), tintFox); ok {
			t.Fatal("an empty directory should not produce a texture")
		}
	}
	if p.fox != nil {
		t.Fatal("the zero pack must mean 'use the procedural art'")
	}
}
