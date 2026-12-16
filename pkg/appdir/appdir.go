// Package appdir answers "where does this program put things" for the three
// places a shipped game needs and a source checkout does not:
//
//	~/Library/Application Support/<App>/   saves, crash bundles, settings
//	~/Library/Logs/<App>/                  the log file
//	<exe>/../Resources/                    the bundled assets, inside a .app
//
// The rules are macOS's, because that is the only platform the release pipeline
// builds for (D-387). A non-darwin build falls back to XDG-ish paths rather than
// failing, so a Linux test run of the same code still works.
//
// Every function takes the app name instead of reading a global: the tests use a
// scratch directory, and nothing has to agree on a global.
package appdir

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

// Env names the overrides. They exist because a tool (a capture, a CI job, a
// test) must be able to say "write your mess here" without touching the user's
// real folders.
const (
	EnvSupport = "FOX_APP_SUPPORT"
	EnvLogs    = "FOX_LOGS"
	EnvRes     = "FOX_RESOURCES"
)

// Support is the per-user, per-app data directory:
//
//	~/Library/Application Support/<App>
//
// Created on demand: a caller that asks for the crash directory needs it to exist
// right now, in the middle of handling a crash.
func Support(app string) (string, error) {
	if v := os.Getenv(EnvSupport); v != "" {
		return v, os.MkdirAll(v, 0o755)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Library", "Application Support", app)
	if runtime.GOOS != "darwin" {
		dir = filepath.Join(home, ".local", "share", app)
	}
	return dir, os.MkdirAll(dir, 0o755)
}

// Logs is the per-user, per-app log directory:
//
//	~/Library/Logs/<App>
func Logs(app string) (string, error) {
	if v := os.Getenv(EnvLogs); v != "" {
		return v, os.MkdirAll(v, 0o755)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Library", "Logs", app)
	if runtime.GOOS != "darwin" {
		dir = filepath.Join(home, ".local", "state", app, "log")
	}
	return dir, os.MkdirAll(dir, 0o755)
}

// CrashRoot is the directory crash bundles are written into:
//
//	<Support>/crash
//
// The bundle itself is named by pkg/crash (game + nanosecond stamp), so the root
// is the right thing to hand it; handing it a timestamped directory would nest
// one stamp inside another.
func CrashRoot(app string) (string, error) {
	base, err := Support(app)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "crash")
	return dir, os.MkdirAll(dir, 0o755)
}

// CrashDir is the directory one crash bundle goes into. The timestamp is in the
// name so two crashes never share a folder and "the one from last night" is
// findable without opening a JSON file.
//
//	<Support>/crash/2026-12-17-013045
func CrashDir(app string, now time.Time) (string, error) {
	root, err := CrashRoot(app)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, now.Format("2006-01-02-150405"))
	return dir, os.MkdirAll(dir, 0o755)
}

// Resources finds the asset bundle relative to the running executable:
//
//	dist/Fox.app/Contents/MacOS/fox  ->  dist/Fox.app/Contents/Resources
//
// This is the one path that cannot be relative to the working directory: a
// double-clicked .app starts with cwd "/" (D-387). An explicit override wins, and
// when the executable is not inside a bundle the returned directory simply does
// not exist, which is the caller's signal to fall back to the source tree.
func Resources() string {
	if v := os.Getenv(EnvRes); v != "" {
		return v
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	// os.Executable resolves symlinks on macOS, which is what we want: the binary
	// inside the bundle is the real file, not a path through a temp dir.
	return filepath.Join(filepath.Dir(filepath.Dir(exe)), "Resources")
}

// OpenLog opens <Logs>/<name>.log for appending and rotates the old ones:
//
//	fox.log   -> fox.log.1
//	fox.log.1 -> fox.log.2      (…up to keep-1, the oldest is deleted)
//
// A game left open for a weekend must not produce a 2 GB text file, and a crash
// report is only useful if the line before it survived. Rotation happens on open
// rather than at size, because a session that starts clean is easier to read than
// a file with three sessions interleaved.
//
// The writer is returned open; the caller is the one that knows when the process
// ends.
func OpenLog(app, name string, keep int) (io.WriteCloser, error) {
	dir, err := Logs(app)
	if err != nil {
		return nil, err
	}
	if keep < 1 {
		keep = 1
	}
	path := filepath.Join(dir, name+".log")
	// Three steps, in this order, because each one looks at files the previous
	// one may have moved:
	//   1. drop everything at or beyond `keep` (a smaller keep than last launch)
	//   2. shift .N -> .N+1 from the oldest down, so nothing is overwritten
	//   3. move the live file to .1, or delete it when keep is 1
	for i := keep; ; i++ {
		p := path + "." + strconv.Itoa(i)
		if _, err := os.Stat(p); err != nil {
			break
		}
		if err := os.Remove(p); err != nil {
			return nil, fmt.Errorf("rotate %s: %w", p, err)
		}
	}
	for i := keep - 1; i >= 1; i-- {
		old := path + "." + strconv.Itoa(i)
		if _, err := os.Stat(old); err != nil {
			continue
		}
		next := path + "." + strconv.Itoa(i+1)
		if err := os.Rename(old, next); err != nil {
			return nil, fmt.Errorf("rotate %s: %w", old, err)
		}
	}
	if _, err := os.Stat(path); err == nil {
		if keep == 1 {
			if err := os.Remove(path); err != nil {
				return nil, fmt.Errorf("rotate %s: %w", path, err)
			}
		} else if err := os.Rename(path, path+".1"); err != nil {
			return nil, fmt.Errorf("rotate %s: %w", path, err)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return f, nil
}
