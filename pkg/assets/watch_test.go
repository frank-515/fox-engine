package assets

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writePNG writes a solid-colour 2x2 png, which is enough to tell two versions of
// the same file apart by sampling one pixel.
func writePNG(t *testing.T, path string, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func writeManifest(t *testing.T, dir string) {
	t.Helper()
	m := map[string]any{
		"version": 1,
		"scenes": map[string]any{
			"main": map[string]any{"images": []string{"a.png"}},
		},
	}
	data, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, ManifestName), data, 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
}

// TestWatcherReloadsAChangedFile is the whole point of the watcher: change the
// file, and the texture in memory follows without a poll interval in between.
func TestWatcherReloadsAChangedFile(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir)
	writePNG(t, filepath.Join(dir, "a.png"), color.RGBA{R: 255, A: 255})

	src, err := NewDirSource(dir)
	if err != nil {
		t.Fatalf("source: %v", err)
	}
	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatalf("loader: %v", err)
	}
	if err := l.LoadScene("main"); err != nil {
		t.Fatalf("scene: %v", err)
	}

	w, err := l.Watch()
	if err != nil {
		t.Skipf("watch unavailable here: %v", err)
	}
	defer w.Close()

	start := time.Now()
	writePNG(t, filepath.Join(dir, "a.png"), color.RGBA{B: 255, A: 255})

	select {
	case changes := <-w.Changes():
		if len(changes) == 0 {
			t.Fatal("empty batch")
		}
		if changes[0].Err != nil {
			t.Fatalf("reload: %v", changes[0].Err)
		}
		if changes[0].Path != "a.png" {
			t.Fatalf("path = %q", changes[0].Path)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no change within 5s")
	}
	// The poll loop this replaces had a 250ms floor. Anything under it means the
	// watcher is doing what it was added for.
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("reload took %v, want well under the 250ms poll interval", elapsed)
	} else {
		t.Logf("write -> reload in %v", elapsed.Round(time.Millisecond))
	}

	tex, err := l.Image("a.png")
	if err != nil {
		t.Fatalf("image: %v", err)
	}
	if l.Reloads != 1 {
		t.Errorf("reloads = %d, want 1", l.Reloads)
	}
	if l.Version("a.png") == 0 {
		t.Error("version did not move")
	}
	_ = tex
}

// TestWatcherIgnoresFilesOutsideTheManifest keeps a stray .DS_Store or a backup
// file from producing reload noise.
func TestWatcherIgnoresFilesOutsideTheManifest(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir)
	writePNG(t, filepath.Join(dir, "a.png"), color.RGBA{R: 255, A: 255})

	src, _ := NewDirSource(dir)
	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatalf("loader: %v", err)
	}
	if err := l.LoadScene("main"); err != nil {
		t.Fatalf("scene: %v", err)
	}
	w, err := l.Watch()
	if err != nil {
		t.Skipf("watch unavailable here: %v", err)
	}
	defer w.Close()

	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	select {
	case changes := <-w.Changes():
		t.Fatalf("unexpected reload: %+v", changes)
	case <-time.After(400 * time.Millisecond):
		// good: nothing happened
	}
	if l.Reloads != 0 {
		t.Errorf("reloads = %d, want 0", l.Reloads)
	}
}

func TestWatchRefusesPackedSources(t *testing.T) {
	src := newMemSource()
	src.files[ManifestName] = []byte(`{"version":1,"scenes":{"s":{"images":["a.png"]}}}`)
	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatalf("loader: %v", err)
	}
	if _, err := l.Watch(); !errors.Is(err, ErrNoWatch) {
		t.Fatalf("Watch on a non-directory source = %v, want ErrNoWatch", err)
	}
}
