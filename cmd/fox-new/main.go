// Command fox-new writes a new demo into the tree, so "add a demo" is two files
// and one command instead of six edits by hand.
//
// What a demo needs is small but scattered: a window entry point, a world that
// the headless host can also drive, an entry in internal/demos so the host, the
// MCP whitelist, the capture table and the Makefile all see it. The first two are
// files only the author can fill in; the third is bookkeeping, which is what this
// command does:
//
//	fox new -name hello
//	go run ./examples/hello
//	go run ./cmd/fox-headless -game hello
//
// The generated demo draws a square that moves with the arrow keys and reports
// its position in scene.json, which is the smallest thing that proves all four
// paths (window, capture, headless, MCP) are wired.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

//go:embed templates/*
var templates embed.FS

// begin and end bracket the generated rows in the registry. They are the whole
// contract between this command and internal/demos: edit inside, keep them.
const (
	begin  = "// fox-new:begin — generated demos land here; keep both markers"
	end    = "// fox-new:end"
	imarks = "// fox-new:imports — generated demos import here; keep both markers"
)

func main() {
	name := flag.String("name", "", "demo name, lowercase, no spaces (becomes the -game value)")
	root := flag.String("root", ".", "module root")
	summary := flag.String("summary", "", "one-line summary for the registry")
	remove := flag.Bool("remove", false, "delete the demo and its registry row instead of creating one")
	dry := flag.Bool("dry", false, "print what would be written and change nothing")
	flag.Parse()

	if err := run(*name, *root, *summary, *remove, *dry); err != nil {
		fmt.Fprintf(os.Stderr, "fox-new: %v\n", err)
		os.Exit(1)
	}
}

func run(name, root, summary string, remove, dry bool) error {
	if name == "" {
		return errors.New("-name is required")
	}
	if err := validName(name); err != nil {
		return err
	}
	if summary == "" {
		summary = "a " + name + " demo: one moving square, every path wired"
	}
	dir := filepath.Join(root, "examples", name)

	if remove {
		if err := removeRow(root, name); err != nil {
			return err
		}
		if err := removeImport(root, name); err != nil {
			return err
		}
		if dry {
			fmt.Printf("would remove %s\n", dir)
			return nil
		}
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
		fmt.Printf("removed %s and its registry row\n", dir)
		return nil
	}

	// Two files, and no overwrite: a scaffold that eats a working demo is worse
	// than one that refuses.
	if _, err := os.Stat(filepath.Join(dir, "game", "game.go")); err == nil {
		return fmt.Errorf("%s already exists (use -remove first)", dir)
	}
	files := []struct {
		path string
		tmpl string
	}{
		{filepath.Join(dir, "main.go"), "templates/main.go.txt"},
		{filepath.Join(dir, "game", "game.go"), "templates/game.go.txt"},
	}
	data := struct{ Name, Title, Summary string }{name, title(name), summary}
	for _, f := range files {
		out, err := render(f.tmpl, data)
		if err != nil {
			return err
		}
		if dry {
			fmt.Printf("--- %s\n%s\n", f.path, out)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(f.path, []byte(out), 0o644); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", f.path)
	}

	row, err := render("templates/registry.txt", data)
	if err != nil {
		return err
	}
	if err := insertImport(root, name, dry); err != nil {
		return err
	}
	if err := insertRow(root, name, row, dry); err != nil {
		return err
	}
	if dry {
		return nil
	}
	fmt.Printf("\nnext:\n  go run ./examples/%s\n  go run ./cmd/fox-headless -game %s\n  make check\n", name, name)
	return nil
}

// validName keeps the name usable as a directory, a -game value and a Go
// identifier prefix at once: lowercase letters, digits and dashes.
func validName(name string) error {
	if name != strings.ToLower(name) {
		return fmt.Errorf("name %q must be lowercase", name)
	}
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			continue
		}
		return fmt.Errorf("name %q has %q: use a-z, 0-9 and dashes", name, r)
	}
	return nil
}

// title turns "hello-world" into "Hello World" for the window title.
func title(name string) string {
	words := strings.Split(name, "-")
	for i, w := range words {
		if w == "" {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

func render(name string, data any) (string, error) {
	raw, err := templates.ReadFile(name)
	if err != nil {
		return "", err
	}
	t, err := template.New(filepath.Base(name)).Parse(string(raw))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return "", err
	}
	return fmtGo(name, b.String()), nil
}

// fmtGo runs go/format over generated Go, so a scaffold lands already formatted
// and a generated diff never mixes content with whitespace. A template that does
// not parse is returned as-is: the build then names the line, which beats a
// formatter error that points at nothing.
func fmtGo(name, src string) string {
	if !strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, ".go.txt") {
		return src
	}
	out, err := format.Source([]byte(src))
	if err != nil {
		return src
	}
	return string(out)
}

func registryPath(root string) string { return filepath.Join(root, "internal", "demos", "demos.go") }

// insertRow puts the generated Demo into the registry between the markers. It is
// a text edit rather than a go/ast rewrite because the alternative is formatting
// the whole file back, and a diff that touches every line hides the one that
// matters.
func insertRow(root, name, row string, dry bool) error {
	path := registryPath(root)
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(src)
	if strings.Contains(text, fmt.Sprintf(`Name:    %q,`, name)) {
		return fmt.Errorf("registry already has a demo named %q", name)
	}
	if !strings.Contains(text, begin) || !strings.Contains(text, end) {
		return fmt.Errorf("%s lost its fox-new markers", path)
	}
	// Insert after the begin marker, which keeps the generated rows together and
	// at the start of the table (before the hand-written ones, so a diff of a
	// generated demo is always the same small hunk).
	const marker = "\t" + begin + "\n"
	at := strings.Index(text, marker)
	if at < 0 {
		return fmt.Errorf("%s: marker on its own line not found", path)
	}
	at += len(marker)
	text = text[:at] + row + text[at:]
	if dry {
		fmt.Printf("--- %s (row inserted)\n", path)
		return nil
	}
	return os.WriteFile(path, []byte(fmtGo(path, text)), 0o644)
}

// insertImport adds the demo's game package to demos.go, above the generated
// imports marker. Removing a row without its import leaves a file that no longer
// compiles, which is why both live here.
func insertImport(root, name string, dry bool) error {
	path := registryPath(root)
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(src)
	line := fmt.Sprintf("\t%s \"github.com/frank-515/fox-engine/examples/%s/game\"\n", name, name)
	if strings.Contains(text, line) {
		return nil
	}
	at := strings.Index(text, "\t"+imarks+"\n")
	if at < 0 {
		return fmt.Errorf("%s lost its fox-new imports marker", path)
	}
	text = text[:at] + line + text[at:]
	if dry {
		return nil
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

func removeImport(root, name string) error {
	path := registryPath(root)
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	line := fmt.Sprintf("\t%s \"github.com/frank-515/fox-engine/examples/%s/game\"\n", name, name)
	text := strings.Replace(string(src), line, "", 1)
	return os.WriteFile(path, []byte(text), 0o644)
}

func removeRow(root, name string) error {
	path := registryPath(root)
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(src)
	start := strings.Index(text, fmt.Sprintf("\t{\n\t\tName:    %q,", name))
	if start < 0 {
		return fmt.Errorf("%s has no row for %q", path, name)
	}
	// The row ends at the first "\t},\n" after its Name line: generated rows have
	// no nested struct literals, so the first one is the row's own close.
	rel := strings.Index(text[start:], "\n\t},\n")
	if rel < 0 {
		return fmt.Errorf("%s: could not find the end of the %q row", path, name)
	}
	text = text[:start] + text[start+rel+len("\n\t},\n"):]
	return os.WriteFile(path, []byte(text), 0o64)
}
