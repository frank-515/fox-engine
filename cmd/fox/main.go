// Command fox is the one entry point for running what this repo ships.
//
// Before it, "how do I start a demo" had as many answers as there were demos:
// `go run ./examples/topdown`, `go run ./examples/diorama -menu`, plus two
// flags for the one that needs an asset directory. The demo table already knew
// every name and directory (internal/demos), so this command is a reader of that
// table, not a second list:
//
//	fox list                     # every demo, what it is, how to run it
//	fox run diorama -menu        # run one, arguments passed straight through
//	fox launcher -out ~/Desktop  # double-clickable launchers + an index page
//
// The launcher exists because an HTML page cannot start a process: a browser
// will not exec `go run`. On macOS the honest equivalent is a `.command` file,
// which Finder and Terminal both open on double-click, so the page lists the
// demos and each card points at a file that really does start one.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/frank-515/fox-engine/internal/demos"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "fox:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return runMenu()
	}
	switch args[0] {
	case "menu":
		return runMenu()
	case "list", "ls":
		return list(os.Stdout, root())
	case "run":
		if len(args) < 2 {
			return errors.New("fox run <demo> [args…] — see `fox list`")
		}
		return runDemo(args[1], args[2:])
	case "launcher":
		out := defaultLauncherDir()
		rest := args[1:]
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "-out", "--out":
				if i+1 >= len(rest) {
					return errors.New("-out needs a directory")
				}
				out = rest[i+1]
				i++
			case "-h", "--help":
				usage()
				return nil
			default:
				out = rest[i]
			}
		}
		return writeLauncher(out, root())
	case "-h", "--help", "help":
		usage()
		return nil
	default:
		return fmt.Errorf("unknown command %q — see `fox help`", args[0])
	}
}

func usage() {
	fmt.Print(`fox — run what this repo ships

  fox list                     every demo, its directory, its flags
  fox run <demo> [args…]       start one (arguments passed straight to main)
  fox launcher [-out DIR]      write double-clickable launchers + index.html

Every demo opens a real window. A hidden window is opt-in only: FOX_HIDDEN=1
(or a capture via FOX_CAPTURE) — and when that happens the run says so on stderr
instead of leaving you wondering which one you are looking at.

Examples
  fox
  fox run diorama -menu
  fox launcher -out ~/Desktop/fox-launcher
`)
}

// root is the module root: the nearest ancestor of the working directory that
// holds a go.mod naming this module. Running from anywhere inside the tree works
// — `go run ./cmd/fox launcher` from a subdirectory is a normal thing to do.
func root() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if ok, _ := isModuleRoot(dir); ok {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "."
		}
		dir = parent
	}
}

func isModuleRoot(dir string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false, err
	}
	return strings.Contains(string(data), "module github.com/frank-515/fox-engine"), nil
}

func list(w io.Writer, dir string) error {
	rows := demos.All()
	name := 0
	for _, d := range rows {
		if len(d.Name) > name {
			name = len(d.Name)
		}
	}
	fmt.Fprintf(w, "%-*s  %-*s  %s\n", name, "demo", 32, "directory", "what it is")
	for _, d := range rows {
		fmt.Fprintf(w, "%-*s  %-*s  %s\n", name, d.Name, 32, d.Dir, d.Summary)
	}
	fmt.Fprintf(w, "\n%d demos. Start one with: fox run <demo>   (from %s)\n", len(rows), dir)
	return nil
}

func runDemo(name string, args []string) error {
	if !demos.Has(name) {
		return fmt.Errorf("no demo %q — %s", name, strings.Join(demos.Names(), ", "))
	}
	dir := ""
	for _, d := range demos.All() {
		if d.Name == name {
			dir = d.Dir
		}
	}
	cmd := exec.Command("go", append([]string{"run", dir}, args...)...)
	cmd.Dir = root()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// defaultLauncherDir keeps generated files out of the repository by default: a
// launcher is for the person at this machine, not an artifact to commit.
func defaultLauncherDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "fox-launcher"
	}
	return filepath.Join(home, "Desktop", "fox-launcher")
}

// writeLauncher writes one .command per demo plus an index.html that lists them.
//
// The scripts carry the absolute module root, because a double-clicked .command
// starts in the home directory, not in the repository. They are idempotent: a
// second run overwrites its own output and nothing else.
func writeLauncher(out, dir string) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	rows := demos.All()
	menu := fmt.Sprintf(`#!/bin/sh
# Generated by `+"`fox launcher`"+` — double-click for the picker (all demos in one window).
# It is as safe to delete as the rest; regenerate with: go run ./cmd/fox launcher -out %q
cd %q || { echo "fox: the repository moved (expected %s)"; exit 1; }
exec go run ./cmd/fox menu
`, out, dir, dir)
	if err := os.WriteFile(filepath.Join(out, "fox-menu.command"), []byte(menu), 0o755); err != nil {
		return err
	}
	for _, d := range rows {
		path := filepath.Join(out, d.Name+".command")
		body := fmt.Sprintf(`#!/bin/sh
# Generated by `+"`fox launcher`"+` — double-click to play %s.
# It is safe to delete; regenerate with: go run ./cmd/fox launcher -out %q
cd %q || { echo "fox: the repository moved (expected %s)"; exit 1; }
exec go run %s
`, d.Name, out, dir, dir, d.Dir)
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(out, "index.html"), []byte(indexHTML(out, dir, rows)), 0o644)
}

func indexHTML(out, dir string, rows []demos.Demo) string {
	var b strings.Builder
	b.WriteString(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8">
<title>Fox Engine · 启动器</title>
<style>
:root { color-scheme: dark; }
body { margin: 0; padding: 40px; background: #14121a; color: #ece7f5;
  font: 15px/1.6 ui-sans-serif, system-ui, -apple-system, "PingFang SC", sans-serif; }
h1 { font-size: 20px; margin: 0 0 4px; letter-spacing: .02em; }
p.sub { color: #9c93b0; margin: 0 0 28px; font-size: 13px; }
.grid { display: grid; gap: 12px; grid-template-columns: repeat(auto-fill, minmax(280px, 1fr)); }
.card { border: 1px solid #2c2637; border-radius: 10px; padding: 16px; background: #1b1824; }
.card h2 { font-size: 15px; margin: 0 0 6px; color: #ffb454; font-family: ui-monospace, Menlo, monospace; }
.card p { margin: 0 0 10px; color: #b9b0c9; font-size: 13px; }
code { background: #241f30; border-radius: 4px; padding: 2px 6px; font-size: 12px; color: #cbbfe0; }
footer { margin-top: 28px; color: #7d7490; font-size: 12px; }
</style></head><body>
<h1>Fox Engine · 启动器</h1>
<p class="sub">每张卡对应同目录的一个 <code>.command</code>：Finder 里双击就在独立窗口里启动。想先看选单就双击 <code>fox-menu.command</code>。</p>
<div class="grid">
<div class="card"><h2>fox-menu</h2><p>选单：一个窗口列出全部 demo，↑↓ + Enter 进入</p><code>fox-menu.command</code></div>
`)
	for _, d := range rows {
		fmt.Fprintf(&b, `<div class="card"><h2>%s</h2><p>%s</p><code>%s.command</code></div>
`, d.Name, d.Summary, d.Name)
	}
	fmt.Fprintf(&b, `</div>
<footer>Generated by <code>fox launcher</code> · repository: <code>%s</code><br>
command line: <code>go run ./cmd/fox run &lt;demo&gt;</code></footer>
</body></html>
`, dir)
	return b.String()
}
