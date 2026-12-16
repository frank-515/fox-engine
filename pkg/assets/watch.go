package assets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// ErrNoWatch means this loader cannot watch: a packed `.pak` is immutable, and
// pretending otherwise would produce a feature that never fires.
var ErrNoWatch = errors.New("assets: source is not watchable (packed builds are immutable)")

// Watch turns filesystem notifications into asset reloads.
//
// Polling was the phase 4 answer because it needs no dependency and a stat loop
// is noise in a 60Hz frame. It has one real cost: the delay is the interval, so
// a 0.25s poll means a 0.25s wait, and lowering it multiplies syscalls. fsnotify
// flips that: the kernel speaks when a file changes, so the reload lands in the
// next frame and the poll can stay off.
//
// The watcher is deliberately additive. Poll still exists and still works, the
// packed build has neither, and a game that never calls Watch behaves exactly as
// it did in phase 4.
type Watcher struct {
	l    *Loader
	fsw  *fsnotify.Watcher
	root string

	// debounce collects paths for a short window: one save in an editor can
	// produce three events (chmod, write, rename) and reloading a 7MB font three
	// times is the kind of thing that makes hot reload feel worse than restarting.
	debounce time.Duration

	mu     sync.Mutex
	dirs   map[string]bool
	once   sync.Once
	closed chan struct{}
	out    chan []Change
}

// Watch starts watching the directory behind a directory source.
//
// The channel returned by Changes delivers one batch per quiet period, already
// reloaded: the caller only decides what to redraw.
func (l *Loader) Watch() (*Watcher, error) {
	ds, ok := l.src.(*DirSource)
	if !ok {
		return nil, ErrNoWatch
	}
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("assets: watch: %w", err)
	}
	w := &Watcher{
		l:        l,
		fsw:      fsw,
		root:     ds.Root(),
		debounce: 60 * time.Millisecond,
		dirs:     make(map[string]bool),
		closed:   make(chan struct{}),
		out:      make(chan []Change, 16),
	}
	if err := w.addTree(); err != nil {
		fsw.Close()
		return nil, err
	}
	go w.loop()
	return w, nil
}

// Changes is the stream of reloaded batches. It closes when the watcher does.
func (w *Watcher) Changes() <-chan []Change { return w.out }

// Close stops watching. It is safe to call twice.
func (w *Watcher) Close() error {
	var err error
	w.once.Do(func() {
		close(w.closed)
		err = w.fsw.Close()
	})
	return err
}

// addTree registers the root and every subdirectory. A new subdirectory is added
// when it appears, so creating "audio/" while the game runs starts reloading the
// files put in it.
func (w *Watcher) addTree() error {
	return filepath.WalkDir(w.root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // an unreadable corner must not stop the rest
		}
		if d.IsDir() {
			return w.addDir(path)
		}
		return nil
	})
}

func (w *Watcher) addDir(path string) error {
	w.mu.Lock()
	if w.dirs[path] {
		w.mu.Unlock()
		return nil
	}
	w.dirs[path] = true
	w.mu.Unlock()
	if err := w.fsw.Add(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("assets: watch %s: %w", path, err)
	}
	return nil
}

func (w *Watcher) loop() {
	defer close(w.out)

	var (
		pending = map[string]bool{}
		timer   *time.Timer
		tick    <-chan time.Time
	)
	flush := func() {
		if len(pending) == 0 {
			return
		}
		paths := make([]string, 0, len(pending))
		for p := range pending {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		pending = map[string]bool{}
		if changes := w.l.reloadPaths(paths); len(changes) > 0 {
			select {
			case w.out <- changes:
			case <-w.closed:
			}
		}
	}

	for {
		select {
		case <-w.closed:
			if timer != nil {
				timer.Stop()
			}
			return
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
				_ = w.addTree()
				continue
			}
			rel, err := w.rel(ev.Name)
			if err != nil {
				continue
			}
			pending[rel] = true
			if timer == nil {
				timer = time.NewTimer(w.debounce)
				tick = timer.C
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(w.debounce)
			}
		case <-tick:
			timer, tick = nil, nil
			flush()
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			// A watch error is not fatal: polling still exists, and a reload that
			// silently stops working is worse than one that logs once.
			if err != nil {
				w.l.noteErr(fmt.Errorf("assets: watch: %w", err))
			}
		}
	}
}

// rel turns an absolute event path into the slash-separated name the manifest
// uses, and rejects anything outside the root.
func (w *Watcher) rel(name string) (string, error) {
	rel, err := filepath.Rel(w.root, name)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	if strings.HasPrefix(rel, "../") || rel == ".." {
		return "", fmt.Errorf("assets: %s is outside %s", name, w.root)
	}
	// Editors write swap and temp files next to the real one; they are never in
	// the manifest, and reloadPaths ignores them anyway.
	return rel, nil
}

// reloadPaths re-reads the given assets if they are loaded, plus the manifest
// (which can add or remove files). Unknown paths are ignored: a random file
// dropped into the folder is not an error.
func (l *Loader) reloadPaths(paths []string) []Change {
	l.mu.Lock()
	defer l.mu.Unlock()

	var out []Change
	manifestTouched := false
	for _, p := range paths {
		if p == ManifestName {
			manifestTouched = true
			continue
		}
		it, ok := l.items[p]
		if !ok {
			continue
		}
		mod, size, err := l.src.Stat(p)
		if err != nil {
			out = append(out, Change{Path: p, Kind: it.kind, Err: err})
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

	// A manifest change can add files, remove them, or change a font size, so the
	// only honest answer is a full reload of what is loaded.
	if manifestTouched {
		if data, err := l.src.ReadFile(ManifestName); err == nil {
			if m, perr := ParseManifest(data); perr == nil {
				l.man = m
			}
		}
		for _, it := range l.items {
			it.mod = time.Time{}
		}
		out = append(out, l.pollLocked(true)...)
	}
	return out
}
