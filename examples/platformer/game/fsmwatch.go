package game

// Hot reload for the FSM file.
//
// Why not pkg/assets' watcher: that watcher is bound to a Loader and a manifest,
// and the platformer has neither — its art is drawn in code, there is no asset
// directory to load. Reusing the *mechanism* is what matters, so this is the same
// fsnotify dependency with the same debounce rule, just aimed at one file.
//
// The goroutine never touches the Machine. It only puts the new bytes in a
// channel; the game's update loop drains that channel and calls Reload, so the
// machine keeps its one-thread rule and a save during a jump cannot reach into a
// machine mid-update.

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// fsmReload is one delivered file body, or the error that reading it produced.
type fsmReload struct {
	data []byte
	err  error
}

// fsmWatcher watches one file and publishes its contents on change.
type fsmWatcher struct {
	path   string
	fsw    *fsnotify.Watcher
	out    chan fsmReload
	closed chan struct{}
	once   sync.Once
}

// watchFSM starts watching path. The parent directory is watched rather than the
// file: an editor that saves by rename replaces the inode, and a watch on the old
// inode goes silent after the first save — the classic "hot reload worked once".
func watchFSM(path string) (*fsmWatcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := fsw.Add(filepath.Dir(path)); err != nil {
		fsw.Close()
		return nil, err
	}
	w := &fsmWatcher{
		path:   path,
		fsw:    fsw,
		out:    make(chan fsmReload, 1),
		closed: make(chan struct{}),
	}
	go w.loop()
	return w, nil
}

// Events is the channel the game drains. Buffered by one: a save during a long
// frame replaces the pending body instead of blocking the watcher.
func (w *fsmWatcher) Events() <-chan fsmReload { return w.out }

// Close stops the watcher. Safe to call twice.
func (w *fsmWatcher) Close() {
	if w == nil {
		return
	}
	w.once.Do(func() {
		close(w.closed)
		_ = w.fsw.Close()
	})
}

// loop debounces and reads. One save can produce three events (chmod, write,
// rename); reloading three times would also parse the file while the editor is
// still writing it, which is how a half-written JSON file gets "hot reload is
// broken" blamed on the engine.
func (w *fsmWatcher) loop() {
	var timer *time.Timer
	for {
		select {
		case <-w.closed:
			return
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			if filepath.Clean(ev.Name) != filepath.Clean(w.path) {
				continue
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(60*time.Millisecond, func() {
				// The timer fires on its own goroutine; hand the body to the game
				// through the buffered channel.
				data, err := os.ReadFile(w.path)
				select {
				case w.out <- fsmReload{data: data, err: err}:
				default: // a pending body is already waiting; the newer save wins next tick
				}
			})
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			select {
			case w.out <- fsmReload{err: err}:
			default:
			}
		}
	}
}
