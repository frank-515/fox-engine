package assets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/frank-515/fox-engine/pkg/text"
)

// ---- fixtures ---------------------------------------------------------

// memSource is a Source backed by a map, so a test can change "files" without
// touching a disk and can move mtimes exactly where it wants to.
type memSource struct {
	mu    sync.Mutex
	files map[string][]byte
	mods  map[string]time.Time
}

func newMemSource() *memSource {
	return &memSource{files: map[string][]byte{}, mods: map[string]time.Time{}}
}

func (m *memSource) put(name string, data []byte, mod time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[name] = data
	m.mods[name] = mod
}

func (m *memSource) ReadFile(name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.files[name]
	if !ok {
		return nil, fmt.Errorf("%s: not found", name)
	}
	return data, nil
}

func (m *memSource) Stat(name string) (time.Time, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.files[name]
	if !ok {
		return time.Time{}, 0, fmt.Errorf("%s: not found", name)
	}
	return m.mods[name], int64(len(data)), nil
}

func (m *memSource) List() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.files))
	for n := range m.files {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// fakeTexture records uploads instead of touching a GPU.
type fakeTexture struct {
	mu      sync.Mutex
	updates int
	bounds  image.Rectangle
	last    *image.RGBA
}

func (f *fakeTexture) SetPixels(src image.Image) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b := src.Bounds()
	if f.bounds.Dx() != b.Dx() || f.bounds.Dy() != b.Dy() {
		return fmt.Errorf("size changed")
	}
	f.updates++
	f.last = toRGBAForTest(src)
	return nil
}

func (f *fakeTexture) Bounds() image.Rectangle { return f.bounds }
func (f *fakeTexture) Native() any             { return f }

func (f *fakeTexture) uploads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.updates
}

type fakeBackend struct {
	mu    sync.Mutex
	made  map[*fakeTexture]bool
	count int
}

func (b *fakeBackend) NewTexture(src image.Image) (Texture, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.made == nil {
		b.made = map[*fakeTexture]bool{}
	}
	tex := &fakeTexture{bounds: image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy())}
	b.made[tex] = true
	b.count++
	return tex, nil
}

func toRGBAForTest(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func pngBytes(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func manifestJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fixture builds a source with a manifest, one image and one atlas (sheet+data).
func fixture(t *testing.T) *memSource {
	t.Helper()
	src := newMemSource()
	atlas := Atlas{
		Image:  "atlas/actors.png",
		Width:  16,
		Height: 16,
		Frames: map[string]Rect{"crate": {X: 0, Y: 0, W: 12, H: 12}},
	}
	src.put(ManifestName, manifestJSON(t, Manifest{
		Version: 1,
		Scenes: map[string]*Scene{
			"level": {
				Images:  []string{"images/fox.png"},
				Atlases: []AtlasRef{{Image: "atlas/actors.png", Data: "atlas/actors.json"}},
			},
		},
	}), time.Unix(100, 0))
	src.put("images/fox.png", pngBytes(t, 16, 16, color.RGBA{R: 200, A: 255}), time.Unix(100, 0))
	src.put("atlas/actors.png", pngBytes(t, 16, 16, color.RGBA{G: 200, A: 255}), time.Unix(100, 0))
	src.put("atlas/actors.json", manifestJSON(t, atlas), time.Unix(100, 0))
	return src
}

// ---- manifest and atlas parsing ---------------------------------------

func TestParseManifestRejectsBrokenManifests(t *testing.T) {
	good := Manifest{Version: 1, Scenes: map[string]*Scene{"level": {Images: []string{"a.png"}}}}

	cases := []struct {
		name string
		raw  string
	}{
		{"wrong version", `{"version":2,"scenes":{"l":{"images":["a.png"]}}}`},
		{"no scenes", `{"version":1,"scenes":{}}`},
		{"null scene", `{"version":1,"scenes":{"l":null}}`},
		{"empty scene", `{"version":1,"scenes":{"l":{}}}`},
		{"escaping path", `{"version":1,"scenes":{"l":{"images":["../a.png"]}}}`},
		{"absolute path", `{"version":1,"scenes":{"l":{"images":["/etc/a.png"]}}}`},
		{"backslash", `{"version":1,"scenes":{"l":{"images":["a\\b.png"]}}}`},
		{"unknown field", `{"version":1,"scenes":{"l":{"image":["a.png"]}}}`},
		{"font without size", `{"version":1,"scenes":{"l":{"fonts":[{"path":"f.ttf"}]}}}`},
		{"atlas without data", `{"version":1,"scenes":{"l":{"atlases":[{"image":"a.png"}]}}}`},
		{"not json", `nope`},
	}
	for _, c := range cases {
		if _, err := ParseManifest([]byte(c.raw)); err == nil {
			t.Errorf("%s: accepted", c.name)
		}
	}

	blob := manifestJSON(t, good)
	if _, err := ParseManifest(blob); err != nil {
		t.Fatalf("good manifest rejected: %v", err)
	}
}

func TestParseAtlasRejectsBadFrames(t *testing.T) {
	cases := []string{
		`{"image":"a.png","width":16,"height":16,"frames":{}}`,
		`{"image":"","width":16,"height":16,"frames":{"a":{"x":0,"y":0,"w":4,"h":4}}}`,
		`{"image":"a.png","width":0,"height":16,"frames":{"a":{"x":0,"y":0,"w":4,"h":4}}}`,
		`{"image":"a.png","width":16,"height":16,"frames":{"a":{"x":14,"y":0,"w":4,"h":4}}}`,
		`{"image":"a.png","width":16,"height":16,"frames":{"a":{"x":0,"y":0,"w":0,"h":4}}}`,
	}
	for i, raw := range cases {
		if _, err := ParseAtlas([]byte(raw)); err == nil {
			t.Errorf("case %d accepted: %s", i, raw)
		}
	}

	ok := `{"image":"a.png","width":16,"height":16,"frames":{"a":{"x":0,"y":0,"w":4,"h":4},"b":{"x":4,"y":4,"w":12,"h":12}}}`
	a, err := ParseAtlas([]byte(ok))
	if err != nil {
		t.Fatalf("valid atlas rejected: %v", err)
	}
	if r, found := a.Frame("b"); !found || r.R() != image.Rect(4, 4, 16, 16) {
		t.Fatalf("frame b = %v %v", r.R(), found)
	}
	if names := a.Names(); len(names) != 2 || names[0] != "a" {
		t.Fatalf("names = %v", names)
	}
}

// ---- loader -----------------------------------------------------------

func TestLoadSceneLoadsEverythingItPromises(t *testing.T) {
	src := fixture(t)
	be := &fakeBackend{}
	l, err := New(src, be)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("level"); err != nil {
		t.Fatal(err)
	}
	if got := l.Count(); got != 3 {
		t.Fatalf("loaded %d assets, want 3 (image, sheet, atlas data): %v", got, l.Loaded())
	}
	if be.count != 2 {
		t.Fatalf("created %d textures, want 2", be.count)
	}
	if _, err := l.Image("images/fox.png"); err != nil {
		t.Fatal(err)
	}
	a, err := l.Atlas("atlas/actors.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Frame("crate"); !ok {
		t.Fatal("crate frame missing")
	}
	if err := l.LoadScene("level"); err != nil {
		t.Fatalf("loading twice: %v", err)
	}
	if l.Count() != 3 {
		t.Fatalf("second load changed the cache: %v", l.Loaded())
	}
}

func TestUnknownSceneAndWrongKindAreErrors(t *testing.T) {
	l, err := New(fixture(t), &fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("nope"); err == nil {
		t.Fatal("loaded an unknown scene")
	}
	if err := l.LoadScene("level"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Image("atlas/actors.json"); err == nil {
		t.Fatal("Image returned the atlas data file")
	}
	if _, err := l.Atlas("images/fox.png"); err == nil {
		t.Fatal("Atlas returned an image")
	}
}

func TestReleaseSceneUnloadsEverything(t *testing.T) {
	l, err := New(fixture(t), &fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("level"); err != nil {
		t.Fatal(err)
	}
	if err := l.ReleaseScene("level"); err != nil {
		t.Fatal(err)
	}
	if l.Count() != 0 {
		t.Fatalf("still loaded after release: %v", l.Loaded())
	}
	if err := l.ReleaseScene("level"); err != nil {
		t.Fatalf("releasing twice: %v", err)
	}
}

func TestPolicyCatchesATypoInTheManifest(t *testing.T) {
	src := fixture(t)
	src.files[ManifestName] = manifestJSON(t, Manifest{
		Version: 1,
		Scenes:  map[string]*Scene{"level": {Images: []string{"images/fxo.png"}}},
	})
	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("level"); err == nil {
		t.Fatal("loaded a scene with a missing file")
	}
	// A failed scene must leave nothing behind, or a retry would half-work.
	if l.Count() != 0 {
		t.Fatalf("failed load left %v", l.Loaded())
	}
}

func TestPollReloadsOnlyChangedFiles(t *testing.T) {
	src := fixture(t)
	be := &fakeBackend{}
	l, err := New(src, be)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("level"); err != nil {
		t.Fatal(err)
	}
	tex, err := l.Image("images/fox.png")
	if err != nil {
		t.Fatal(err)
	}
	ft := tex.(*fakeTexture)

	if changes := l.Poll(); len(changes) != 0 {
		t.Fatalf("nothing changed, but Poll reported %v", changes)
	}

	// A new colour, a new mtime: what saving a png in an editor looks like.
	src.put("images/fox.png", pngBytes(t, 16, 16, color.RGBA{B: 255, A: 255}), time.Unix(200, 0))
	changes := l.Poll()
	if len(changes) != 1 || changes[0].Path != "images/fox.png" || changes[0].Err != nil {
		t.Fatalf("changes = %v", changes)
	}
	if ft.uploads() != 1 {
		t.Fatalf("texture updated %d times, want 1", ft.uploads())
	}
	if got := ft.last.At(0, 0); got.(color.RGBA).B != 255 {
		t.Fatalf("pixels after reload = %v, want the new blue", got)
	}
	if l.Reloads != 1 {
		t.Fatalf("reload counter = %d", l.Reloads)
	}
	if changes := l.Poll(); len(changes) != 0 {
		t.Fatalf("second poll reported %v again", changes)
	}
}

func TestPollReportsAResizeInsteadOfBreakingSprites(t *testing.T) {
	src := fixture(t)
	be := &fakeBackend{}
	l, err := New(src, be)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("level"); err != nil {
		t.Fatal(err)
	}
	tex, _ := l.Image("images/fox.png")
	ft := tex.(*fakeTexture)

	// A different size cannot be written into the same texture, so the reload
	// must fail loudly and leave the old pixels alone.
	src.put("images/fox.png", pngBytes(t, 24, 24, color.RGBA{R: 255, A: 255}), time.Unix(300, 0))
	changes := l.Poll()
	if len(changes) != 1 || changes[0].Err == nil {
		t.Fatalf("resize changes = %v, want one error", changes)
	}
	if ft.uploads() != 0 {
		t.Fatalf("texture was written despite the size change")
	}
	if ft.bounds.Dx() != 16 {
		t.Fatalf("bounds changed to %v", ft.bounds)
	}
}

func TestPollReloadsAtlasData(t *testing.T) {
	src := fixture(t)
	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("level"); err != nil {
		t.Fatal(err)
	}
	atlas := Atlas{
		Image:  "atlas/actors.png",
		Width:  16,
		Height: 16,
		Frames: map[string]Rect{"crate": {X: 0, Y: 0, W: 12, H: 12}, "moss": {X: 12, Y: 0, W: 4, H: 4}},
	}
	src.put("atlas/actors.json", manifestJSON(t, atlas), time.Unix(400, 0))
	changes := l.Poll()
	if len(changes) != 1 || changes[0].Kind != KindAtlas {
		t.Fatalf("changes = %v", changes)
	}
	a, err := l.Atlas("atlas/actors.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Frame("moss"); !ok {
		t.Fatal("the new frame table was not picked up")
	}
}

func TestReloadAllForcesEvenWithoutAnMtimeChange(t *testing.T) {
	src := fixture(t)
	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("level"); err != nil {
		t.Fatal(err)
	}
	changes := l.ReloadAll()
	if len(changes) != 3 {
		t.Fatalf("forced reload touched %d assets, want 3: %v", len(changes), changes)
	}
	for _, c := range changes {
		if c.Err != nil {
			t.Fatalf("forced reload failed: %v", c.Err)
		}
	}
}

func TestReloadAllPicksUpAManifestEdit(t *testing.T) {
	src := fixture(t)
	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	// A manifest that adds a scene is exactly what a designer does next.
	src.put(ManifestName, manifestJSON(t, Manifest{
		Version: 1,
		Scenes: map[string]*Scene{
			"level":  {Images: []string{"images/fox.png"}},
			"second": {Images: []string{"atlas/actors.png"}},
		},
	}), time.Unix(500, 0))
	l.ReloadAll()
	if got := l.SceneNames(); len(got) != 2 || got[0] != "level" || got[1] != "second" {
		t.Fatalf("scenes after reload = %v", got)
	}
}

func TestNewRejectsMissingManifest(t *testing.T) {
	if _, err := New(newMemSource(), &fakeBackend{}); err == nil {
		t.Fatal("built a loader with no manifest")
	}
}

func TestNilArgumentsAreRefused(t *testing.T) {
	if _, err := New(nil, &fakeBackend{}); err == nil {
		t.Fatal("accepted a nil source")
	}
	if _, err := New(fixture(t), nil); err == nil {
		t.Fatal("accepted a nil backend")
	}
}

// TestFontsComeFromTheManifest uses the real pixel font: a font asset is binary
// data the loader hands to pkg/text, and nothing fakes that convincingly.
func TestFontsComeFromTheManifest(t *testing.T) {
	path := "../../examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("font not available: %v", err)
	}
	src := newMemSource()
	src.put(ManifestName, manifestJSON(t, Manifest{
		Version: 1,
		Scenes:  map[string]*Scene{"hud": {Fonts: []FontRef{{Path: "fonts/pixel.ttf", Size: 12}}}},
	}), time.Unix(1, 0))
	src.put("fonts/pixel.ttf", data, time.Unix(1, 0))

	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("hud"); err != nil {
		t.Fatal(err)
	}
	data2, size, err := l.FontData("fonts/pixel.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if size != 12 {
		t.Fatalf("font size = %v, want the manifest's 12", size)
	}
	f, err := text.LoadBytes(data2, size)
	if err != nil {
		t.Fatalf("the bytes the loader kept are not a usable font: %v", err)
	}
	if w, _ := f.Measure("狐狸"); w <= 0 {
		t.Fatalf("loaded font measures Chinese as %v wide", w)
	}
	if l.Version("fonts/pixel.ttf") == 0 {
		t.Fatal("font version is 0 after a load")
	}
}
