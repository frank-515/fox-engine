package assets

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // register the decoders assets may meet
	_ "image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// ManifestName is where the asset root keeps its manifest.
const ManifestName = "manifest.json"

// Source is where bytes come from. A directory in development, a `.pak` in a
// build: the loader does not know the difference, which is what makes "run the
// same code against the packed build" true instead of aspirational.
type Source interface {
	ReadFile(name string) ([]byte, error)
	Stat(name string) (time.Time, int64, error)
	List() []string
}

// DirSource reads a plain asset directory.
type DirSource struct{ root string }

// NewDirSource opens an asset directory. The path is resolved through symlinks
// once, here, because on macOS /var is a link to /private/var and comparing
// unresolved roots against walked paths silently rejects every file.
func NewDirSource(root string) (*DirSource, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("assets: %s: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("assets: %s is not a directory", root)
	}
	return &DirSource{root: abs}, nil
}

// Root is where the directory source reads from.
func (d *DirSource) Root() string { return d.root }

// ReadFile reads one asset.
func (d *DirSource) ReadFile(name string) ([]byte, error) {
	p, err := d.resolve(name)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

// Stat reports mtime and size, which is all the change detector needs.
func (d *DirSource) Stat(name string) (time.Time, int64, error) {
	p, err := d.resolve(name)
	if err != nil {
		return time.Time{}, 0, err
	}
	info, err := os.Stat(p)
	if err != nil {
		return time.Time{}, 0, err
	}
	return info.ModTime(), info.Size(), nil
}

// List walks the tree and returns every file, relative and slash-separated.
func (d *DirSource) List() []string {
	var out []string
	filepath.WalkDir(d.root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(d.root, p)
		if rerr != nil {
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(out)
	return out
}

func (d *DirSource) resolve(name string) (string, error) {
	if err := validPath(name); err != nil {
		return "", fmt.Errorf("assets: %q: %w", name, err)
	}
	return filepath.Join(d.root, filepath.FromSlash(name)), nil
}

// Texture is an uploaded image the renderer can draw. Native returns whatever
// the backend really is (`*ebiten.Image` in a game), so callers that must reach
// the concrete type do it once, at the edge, instead of the loader guessing.
type Texture interface {
	// SetPixels replaces the contents from a decoded image. It is how a hot
	// reload keeps existing sprite references valid: the pointer never changes,
	// so nothing in the game has to be rebuilt.
	SetPixels(img image.Image) error
	Bounds() image.Rectangle
	Native() any
}

// Backend turns decoded images into textures. The engine ships the Ebiten one in
// the demo; a test backend can count calls and never touch a GPU.
type Backend interface {
	NewTexture(img image.Image) (Texture, error)
}

// Kind separates the three things a scene can contain, because they reload
// differently: textures get new pixels, atlases get a new frame table, fonts get
// re-rasterised.
type Kind int

const (
	KindImage Kind = iota + 1
	KindAtlas
	KindFont
	KindAudio
	KindData
)

func (k Kind) String() string {
	switch k {
	case KindImage:
		return "image"
	case KindAtlas:
		return "atlas"
	case KindFont:
		return "font"
	case KindAudio:
		return "audio"
	case KindData:
		return "data"
	}
	return "unknown"
}

// Change reports one asset that was reloaded (or that failed to reload) by Poll
// or ReloadAll. The game does not have to act on it; it exists so the HUD and
// the logs can say what just happened.
type Change struct {
	Path string
	Kind Kind
	Err  error
}

func (c Change) String() string {
	if c.Err != nil {
		return fmt.Sprintf("%s %s: %v", c.Kind, c.Path, c.Err)
	}
	return fmt.Sprintf("%s %s", c.Kind, c.Path)
}

type item struct {
	kind     Kind
	path     string
	tex      Texture
	atlas    *Atlas
	font     []byte // TTF bytes; pkg/text builds the face, assets does not link it
	fontSize float64
	sound    []byte // wav bytes; pkg/audio decodes them, assets does not link it
	blob     []byte // opaque game data (json tables); the engine never parses it
	ver      uint64 // bumped on every successful decode
	mod      time.Time
	size     int64
	refs     int
}

// Loader owns the cache and the scene reference counts.
type Loader struct {
	src Source
	be  Backend

	mu     sync.Mutex
	man    *Manifest
	items  map[string]*item
	scenes map[string]bool
	// Reloads counts successful reloads; the demo shows it in the HUD, which is
	// how a human sees that hot reload is alive without opening a log.
	Reloads int
	errs    []error
}

// New reads the manifest and returns a loader. Nothing else is loaded yet: a
// scene has to be asked for by name.
func New(src Source, be Backend) (*Loader, error) {
	if src == nil {
		return nil, errors.New("assets: nil source")
	}
	if be == nil {
		return nil, errors.New("assets: nil backend")
	}
	data, err := src.ReadFile(ManifestName)
	if err != nil {
		return nil, fmt.Errorf("assets: read %s: %w", ManifestName, err)
	}
	m, err := ParseManifest(data)
	if err != nil {
		return nil, err
	}
	return &Loader{
		src:    src,
		be:     be,
		man:    m,
		items:  make(map[string]*item),
		scenes: make(map[string]bool),
	}, nil
}

// Root is the directory this loader reads from, when the source is a directory.
// A watcher needs it, and so does any log line that wants to say what is being
// watched.
func (l *Loader) Root() string {
	if d, ok := l.src.(*DirSource); ok {
		return d.Root()
	}
	return ""
}

// Manifest returns the parsed manifest.
func (l *Loader) Manifest() *Manifest { return l.man }

// SceneNames lists the scenes the manifest declares, sorted.
func (l *Loader) SceneNames() []string {
	out := make([]string, 0, len(l.man.Scenes))
	for n := range l.man.Scenes {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// LoadScene loads every asset of one scene. Loading the same scene twice is
// allowed and only bumps the reference count, so two game states can both say
// "I need the level" without coordinating.
func (l *Loader) LoadScene(name string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	sc, ok := l.man.Scenes[name]
	if !ok {
		return fmt.Errorf("assets: unknown scene %q", name)
	}
	if l.scenes[name] {
		return nil // already loaded; one load per scene per process
	}

	// Collect first, then load: a scene that fails halfway leaves nothing half
	// loaded, so the game never sees a partial level.
	type job struct {
		path string
		kind Kind
		ref  FontRef
	}
	var jobs []job
	for _, p := range sc.Images {
		jobs = append(jobs, job{path: p, kind: KindImage})
	}
	for _, a := range sc.Atlases {
		jobs = append(jobs, job{path: a.Data, kind: KindAtlas})
		jobs = append(jobs, job{path: a.Image, kind: KindImage})
	}
	for _, f := range sc.Fonts {
		jobs = append(jobs, job{path: f.Path, kind: KindFont, ref: f})
	}
	for _, a := range sc.Audio {
		jobs = append(jobs, job{path: a, kind: KindAudio})
	}
	for _, d := range sc.Data {
		jobs = append(jobs, job{path: d, kind: KindData})
	}

	// Loading can fail halfway (a missing file, a corrupt wav), and a game that
	// retries must not find the previous attempt's leftovers in the cache. So the
	// claims taken so far are handed back on any error.
	var claimed []string
	for _, j := range jobs {
		if err := l.loadLocked(j.path, j.kind, j.ref); err != nil {
			l.releaseLocked(claimed)
			return err
		}
		claimed = append(claimed, j.path)
	}
	l.scenes[name] = true
	return nil
}

// ReleaseScene drops one scene's claim on its assets. Anything no loaded scene
// claims any more is unloaded.
func (l *Loader) ReleaseScene(name string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	sc, ok := l.man.Scenes[name]
	if !ok {
		return fmt.Errorf("assets: unknown scene %q", name)
	}
	if !l.scenes[name] {
		return nil
	}
	var paths []string
	for _, p := range sc.Images {
		paths = append(paths, p)
	}
	for _, a := range sc.Atlases {
		paths = append(paths, a.Data, a.Image)
	}
	for _, f := range sc.Fonts {
		paths = append(paths, f.Path)
	}
	paths = append(paths, sc.Audio...)
	paths = append(paths, sc.Data...)
	l.releaseLocked(paths)
	delete(l.scenes, name)
	return nil
}

// releaseLocked drops one claim per path, unloading whatever nobody claims
// again. Duplicate paths are fine: each claim was incremented separately.
func (l *Loader) releaseLocked(paths []string) {
	for _, p := range paths {
		it, ok := l.items[p]
		if !ok {
			continue
		}
		it.refs--
		if it.refs <= 0 {
			delete(l.items, p)
		}
	}
}

func (l *Loader) loadLocked(name string, kind Kind, ref FontRef) error {
	if it, ok := l.items[name]; ok {
		it.refs++
		return nil
	}
	mod, size, err := l.src.Stat(name)
	if err != nil {
		return fmt.Errorf("assets: %s: %w", name, err)
	}
	it := &item{kind: kind, path: name, mod: mod, size: size, refs: 1}
	if err := l.decodeLocked(it, ref); err != nil {
		return err
	}
	l.items[name] = it
	return nil
}

// decodeLocked fills an item's payload. Reused by the hot-reload path so a
// first load and a reload cannot drift apart.
func (l *Loader) decodeLocked(it *item, ref FontRef) error {
	data, err := l.src.ReadFile(it.path)
	if err != nil {
		return fmt.Errorf("assets: %s: %w", it.path, err)
	}
	switch it.kind {
	case KindImage:
		img, _, derr := image.Decode(bytes.NewReader(data))
		if derr != nil {
			return fmt.Errorf("assets: %s: %w", it.path, derr)
		}
		if it.tex == nil {
			tex, terr := l.be.NewTexture(img)
			if terr != nil {
				return fmt.Errorf("assets: %s: %w", it.path, terr)
			}
			it.tex = tex
			it.ver++
			return nil
		}
		if serr := it.tex.SetPixels(img); serr != nil {
			return fmt.Errorf("assets: %s: %w", it.path, serr)
		}
	case KindAtlas:
		a, aerr := ParseAtlas(data)
		if aerr != nil {
			return fmt.Errorf("assets: %s: %w", it.path, aerr)
		}
		it.atlas = a
	case KindAudio:
		if len(data) == 0 {
			return fmt.Errorf("assets: %s is empty", it.path)
		}
		// Kept as bytes on purpose: decoding happens in pkg/audio, which this
		// package may not import. A hot reload replaces the slice, and the audio
		// system notices through Version.
		it.sound = data
	case KindData:
		if len(data) == 0 {
			return fmt.Errorf("assets: %s is empty", it.path)
		}
		it.blob = data
	case KindFont:
		if len(data) == 0 {
			return fmt.Errorf("assets: %s is empty", it.path)
		}
		if ref.Size <= 0 {
			ref.Size = 12
		}
		// The bytes are kept, not rasterised: pkg/text is a sibling subsystem and
		// the asset layer may not link it. The game builds the face, which also
		// means a game that brings its own font stack can still use the loader.
		it.font = data
		it.fontSize = ref.Size
	default:
		return fmt.Errorf("assets: %s: unknown kind %v", it.path, it.kind)
	}
	it.ver++
	return nil
}

// Image returns a loaded texture.
func (l *Loader) Image(path string) (Texture, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	it, ok := l.items[path]
	if !ok || it.kind != KindImage {
		return nil, fmt.Errorf("assets: image %q is not loaded", path)
	}
	return it.tex, nil
}

// Atlas returns a loaded atlas, addressed by its data file.
func (l *Loader) Atlas(dataPath string) (*Atlas, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	it, ok := l.items[dataPath]
	if !ok || it.kind != KindAtlas {
		return nil, fmt.Errorf("assets: atlas %q is not loaded", dataPath)
	}
	return it.atlas, nil
}

// FontData returns a loaded font's bytes and its design size. Rasterising is the
// caller's job (pkg/text), which keeps this package from depending on a sibling.
func (l *Loader) FontData(path string) ([]byte, float64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	it, ok := l.items[path]
	if !ok || it.kind != KindFont {
		return nil, 0, fmt.Errorf("assets: font %q is not loaded", path)
	}
	return it.font, it.fontSize, nil
}

// Audio returns a loaded sound file's bytes.
func (l *Loader) Audio(path string) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	it, ok := l.items[path]
	if !ok || it.kind != KindAudio {
		return nil, fmt.Errorf("assets: audio %q is not loaded", path)
	}
	return it.sound, nil
}

// Data returns a loaded game data file's bytes.
func (l *Loader) Data(path string) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	it, ok := l.items[path]
	if !ok || it.kind != KindData {
		return nil, fmt.Errorf("assets: data %q is not loaded", path)
	}
	return it.blob, nil
}

// Version reports how many times an asset has been decoded. The HUD uses it to
// notice that a font needs re-rasterising: textures update themselves in place,
// but a face has to be rebuilt by whoever owns it.
func (l *Loader) Version(path string) uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if it, ok := l.items[path]; ok {
		return it.ver
	}
	return 0
}

// Loaded lists what is in the cache right now, sorted.
func (l *Loader) Loaded() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, 0, len(l.items))
	for p := range l.items {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Count is len(Loaded) without the allocation, for a HUD drawn every frame.
func (l *Loader) Count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.items)
}

// Bytes is the total size of the loaded assets, for the HUD.
func (l *Loader) Bytes() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	var n int64
	for _, it := range l.items {
		n += it.size
	}
	return n
}

// noteErr records a background failure (a watcher error) under the same lock the
// rest of the cache uses.
func (l *Loader) noteErr(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errs = append(l.errs, err)
}

// Poll re-stats every loaded asset and reloads the ones that changed. It is
// cheap by design (one stat per asset, called a few times a second), which is
// why the engine polls mtimes instead of taking on a filesystem-notification
// dependency.
func (l *Loader) Poll() []Change {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pollLocked(false)
}

// ReloadAll re-reads the manifest and reloads every loaded asset, whether or not
// its mtime moved. This is the F5 path: after a git checkout mtimes can look
// unchanged, and a forced reload is the only thing a developer can trust.
func (l *Loader) ReloadAll() []Change {
	l.mu.Lock()
	defer l.mu.Unlock()

	var out []Change
	if data, err := l.src.ReadFile(ManifestName); err == nil {
		if m, perr := ParseManifest(data); perr == nil {
			l.man = m
		} else {
			out = append(out, Change{Path: ManifestName, Kind: KindImage, Err: perr})
		}
	}
	// Touch every item's mtime so pollLocked sees it as changed.
	for _, it := range l.items {
		it.mod = time.Time{}
	}
	return append(out, l.pollLocked(true)...)
}

func (l *Loader) pollLocked(force bool) []Change {
	var out []Change
	paths := make([]string, 0, len(l.items))
	for p := range l.items {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	for _, p := range paths {
		it := l.items[p]
		mod, size, err := l.src.Stat(p)
		if err != nil {
			out = append(out, Change{Path: p, Kind: it.kind, Err: err})
			continue
		}
		if !force && mod.Equal(it.mod) && size == it.size {
			continue
		}
		it.mod, it.size = mod, size
		if err := l.decodeLocked(it, FontRef{Size: it.fontSize}); err != nil {
			l.errs = append(l.errs, err)
			out = append(out, Change{Path: p, Kind: it.kind, Err: err})
			continue
		}
		l.Reloads++
		out = append(out, Change{Path: p, Kind: it.kind})
	}
	return out
}
