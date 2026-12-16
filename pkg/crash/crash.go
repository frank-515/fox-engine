// Package crash writes the bundle a person (or an AI) needs to debug a dead run:
// what game, which frame, what was on screen, what the last commands were, and
// the stack.
//
// "It crashed" is not a bug report. A stack alone says where the code died but
// not what the world looked like; a screenshot alone says what it looked like but
// not why. The bundle keeps them together, in one directory, named after the game
// and the minute, so a crash during an automated run can be picked up later
// without a human watching the terminal.
//
// The package deliberately depends on nothing from the engine: it reads the
// stack and phase through a two-method interface (CrashStack/CrashPhase), so
// pkg/engine stays a leaf and any other subsystem can use the same reporter.
package crash

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"
)

// Stacked is an error that knows where it was raised.
type Stacked interface {
	error
	CrashStack() []byte
	CrashPhase() string
}

// Bundle is everything one crash wrote down.
type Bundle struct {
	// Dir is the parent directory. Empty means "dist/crash", which is where the
	// repository's .gitignore already expects build output to land.
	Dir string
	// Game names the world, so two crashes from two demos do not share a folder.
	Game string
	// Err is what stopped the run. Its stack is used when it carries one.
	Err error
	// Scene is the world's state document at the moment of failure, if the world
	// could still produce one.
	Scene any
	// Commands is the tail of the command log, oldest first.
	Commands []string
	// Frame is a PNG of the last painted frame, if there was one.
	Frame []byte
	// Note is a free-form line for the caller ("panic in SetAction", "SIGSEGV").
	Note string
}

// Report is the JSON file inside a bundle directory.
type Report struct {
	Time     string   `json:"time"`
	Game     string   `json:"game"`
	Go       string   `json:"go"`
	OS       string   `json:"os"`
	Arch     string   `json:"arch"`
	Phase    string   `json:"phase,omitempty"`
	Panic    string   `json:"panic"`
	Note     string   `json:"note,omitempty"`
	Commands []string `json:"commands,omitempty"`
	// HasScene and HasFrame say whether the sibling files exist, so a reader does
	// not have to stat them and a missing file is stated rather than implied.
	HasScene bool `json:"hasScene"`
	HasFrame bool `json:"hasFrame"`
}

// Write creates a bundle directory and fills it. It returns the directory, not
// the report path: the caller prints one path and a human opens the folder.
//
// A write error is returned, and the directory is left in place even when a
// later file fails — a half bundle still beats nothing.
func Write(b Bundle) (dir string, err error) {
	parent := b.Dir
	if parent == "" {
		parent = filepath.Join("dist", "crash")
	}
	name := b.Game
	if name == "" {
		name = "unknown"
	}
	stamp := time.Now().UTC().Format("20060102-150405.000000000")
	dir = filepath.Join(parent, fmt.Sprintf("%s-%s", sanitize(name), stamp))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("crash: %w", err)
	}

	rep := Report{
		Time:     time.Now().UTC().Format(time.RFC3339Nano),
		Game:     b.Game,
		Go:       runtime.Version(),
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
		Panic:    panicText(b.Err),
		Note:     b.Note,
		Commands: append([]string(nil), b.Commands...),
	}
	if s, ok := b.Err.(Stacked); ok {
		rep.Phase = s.CrashPhase()
		if len(s.CrashStack()) > 0 {
			if err := os.WriteFile(filepath.Join(dir, "stack.txt"), s.CrashStack(), 0o644); err != nil {
				return dir, fmt.Errorf("crash: stack: %w", err)
			}
		}
	}
	if b.Scene != nil {
		if data, err := json.MarshalIndent(b.Scene, "", "  "); err == nil {
			if err := os.WriteFile(filepath.Join(dir, "scene.json"), data, 0o644); err == nil {
				rep.HasScene = true
			}
		}
	}
	if len(b.Frame) > 0 {
		if err := os.WriteFile(filepath.Join(dir, "frame.png"), b.Frame, 0o644); err == nil {
			rep.HasFrame = true
		}
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return dir, fmt.Errorf("crash: report: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.json"), data, 0o644); err != nil {
		return dir, fmt.Errorf("crash: report: %w", err)
	}
	return dir, nil
}

// Guard runs fn and, when it returns a crash, writes a bundle and wraps the
// error with the path. A non-crash error (a missing asset, a closed window that
// the engine already turned into nil) is returned untouched: writing a bundle for
// "file not found" would train everyone to ignore bundles.
func Guard(game, dir string, scene func() any, fn func() error) error {
	err := fn()
	if err == nil {
		return nil
	}
	if !IsCrash(err) {
		return err
	}
	path, werr := Write(Bundle{Dir: dir, Game: game, Err: err, Scene: safeScene(scene)})
	if werr != nil {
		return fmt.Errorf("%w (crash report failed: %v)", err, werr)
	}
	return fmt.Errorf("%w\ncrash report: %s", err, path)
}

// IsCrash reports whether err came from a recovered panic.
func IsCrash(err error) bool {
	var s Stacked
	return errors.As(err, &s)
}

// StackOf returns the stack carried by err, if any.
func StackOf(err error) []byte {
	var s Stacked
	if errors.As(err, &s) {
		return s.CrashStack()
	}
	return nil
}

func panicText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// safeScene calls the scene closure with its own recover: a world that panics
// while being described must not take the report down with it.
func safeScene(scene func() any) (out any) {
	if scene == nil {
		return nil
	}
	defer func() {
		if r := recover(); r != nil {
			out = map[string]string{"error": fmt.Sprintf("scene unavailable: %v", r)}
		}
	}()
	return scene()
}

// sanitize keeps a folder name readable: letters, digits, dash and underscore.
func sanitize(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "unknown"
	}
	return string(out)
}

// Entry is one bundle on disk, for a tool that lists them.
type Entry struct {
	// Dir is the bundle directory.
	Dir string `json:"dir"`
	// Report is the parsed report.json.
	Report Report `json:"report"`
	// HasStack says whether stack.txt exists.
	HasStack bool `json:"hasStack"`
}

// List reads the bundles under dir, newest first. A missing directory is an empty
// list, not an error: "there have been no crashes" is the normal answer.
func List(dir string) ([]Entry, error) {
	if dir == "" {
		dir = filepath.Join("dist", "crash")
	}
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(ents))
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		bdir := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(filepath.Join(bdir, "report.json"))
		if err != nil {
			continue
		}
		var rep Report
		if err := json.Unmarshal(data, &rep); err != nil {
			continue
		}
		_, serr := os.Stat(filepath.Join(bdir, "stack.txt"))
		out = append(out, Entry{Dir: bdir, Report: rep, HasStack: serr == nil})
	}
	// The folder name carries the timestamp at nanosecond precision, so a string
	// sort is a time sort.
	sort.Slice(out, func(i, j int) bool { return out[i].Dir > out[j].Dir })
	return out, nil
}
