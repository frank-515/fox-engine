package mcpserver

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// fox_symbol answers "where is this declared" without reading files, and
// fox_todo reads the repository's own backlog. Both walk the tree with the same
// skip rules as fox_tree and fox_grep.

func (s *Server) toolSymbol(_ context.Context, args map[string]any) (*callResult, error) {
	want := strings.ToLower(argString(args, "name", ""))
	if want == "" {
		return errorResult("name is required"), nil
	}
	kind := argString(args, "kind", "any")
	switch kind {
	case "any", "func", "type", "const", "var":
	default:
		return errorResult("kind must be any, func, type, const or var"), nil
	}
	withTests := argBool(args, "tests", false)
	limit := argInt(args, "maxResults", 60)
	if limit < 1 {
		limit = 60
	}

	match := func(name string) bool { return strings.Contains(strings.ToLower(name), want) }

	var b strings.Builder
	found, files := 0, 0
	fset := token.NewFileSet()

	walkErr := filepath.WalkDir(s.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skippedDirs[d.Name()] || d.Name() == "testdata" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || (!withTests && strings.HasSuffix(path, "_test.go")) {
			return nil
		}
		if found >= limit {
			return fs.SkipAll
		}
		files++
		file, perr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if perr != nil {
			return nil // a file mid-edit should not break navigation
		}
		rel := s.relToRoot(path)

		for _, decl := range file.Decls {
			if found >= limit {
				break
			}
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if kind != "any" && kind != "func" {
					continue
				}
				// A method matches on either its own name or its receiver's type:
				// asking for "Renderer" should list what a Renderer can do.
				if !match(d.Name.Name) && !match(receiverTypeName(d)) {
					continue
				}
				fmt.Fprintf(&b, "%s:%d  %s\n", rel, fset.Position(d.Pos()).Line, funcSignature(fset, d))
				found++
			case *ast.GenDecl:
				specs := genDeclMatches(fset, d, kind, match)
				for _, line := range specs {
					if found >= limit {
						break
					}
					fmt.Fprintf(&b, "%s:%d  %s\n", rel, fset.Position(d.Pos()).Line, line)
					found++
				}
			}
		}
		return nil
	})
	if walkErr != nil && walkErr != fs.SkipAll {
		return errorResult("walk: %v", walkErr), nil
	}

	if found == 0 {
		return textResult("no declaration matches %q (scanned %d Go files)", want, files), nil
	}
	header := fmt.Sprintf("%d declaration(s) matching %q in %d Go files\n", found, want, files)
	if found >= limit {
		header += fmt.Sprintf("[stopped at maxResults=%d]\n", limit)
	}
	return textResult("%s%s", header, b.String()), nil
}

// funcSignature prints a function header without its body. Setting Body to nil
// makes go/printer emit exactly the declaration shape and nothing else.
func funcSignature(fset *token.FileSet, d *ast.FuncDecl) string {
	clone := *d
	clone.Doc = nil
	clone.Body = nil
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, &clone); err != nil {
		return "func " + d.Name.Name + "(...)"
	}
	return strings.Join(strings.Fields(buf.String()), " ")
}

// receiverTypeName returns the base type of a method's receiver, or "" for a
// plain function.
func receiverTypeName(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return ""
	}
	expr := d.Recv.List[0].Type
	for {
		star, ok := expr.(*ast.StarExpr)
		if !ok {
			break
		}
		expr = star.X
	}
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr: // generic receiver: Renderer[T]
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name
		}
	}
	return ""
}

// genDeclMatches renders the type/const/var names inside one declaration group.
func genDeclMatches(fset *token.FileSet, d *ast.GenDecl, kind string, match func(string) bool) []string {
	var out []string
	switch d.Tok {
	case token.TYPE:
		if kind != "any" && kind != "type" {
			return nil
		}
		for _, spec := range d.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || !match(ts.Name.Name) {
				continue
			}
			out = append(out, "type "+ts.Name.Name+" "+exprString(fset, ts.Type))
		}
	case token.CONST, token.VAR:
		want := "const"
		if d.Tok == token.VAR {
			want = "var"
		}
		if kind != "any" && kind != want {
			return nil
		}
		for _, spec := range d.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, name := range vs.Names {
				if !match(name.Name) {
					continue
				}
				line := want + " " + name.Name
				switch {
				case vs.Type != nil:
					line += " " + exprString(fset, vs.Type)
				case len(vs.Values) == 1:
					// Inferred type: show the initialiser instead, which is what
					// tells a reader what the value is.
					line += " = " + exprString(fset, vs.Values[0])
				}
				out = append(out, line)
			}
		}
	}
	return out
}

func exprString(fset *token.FileSet, e ast.Expr) string {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, e); err != nil {
		return "..."
	}
	s := strings.Join(strings.Fields(buf.String()), " ")
	if len(s) > 80 {
		s = s[:77] + "..."
	}
	return s
}

// markerPattern matches the project's backlog markers at the start of a comment
// line, so prose like "a TODO list" in a sentence does not count.
var markerPattern = regexp.MustCompile(`(?i)^(?:/[*#]+\s*|//\s*|\*\s*|#\s*)?(TODO|FIXME|XXX|HACK)\b[: ]*(.*)`)

func (s *Server) toolTodo(_ context.Context, args map[string]any) (*callResult, error) {
	glob := argString(args, "glob", "")
	limit := argInt(args, "maxResults", 60)
	if limit < 1 {
		limit = 60
	}

	type marker struct {
		path string
		line int
		kind string
		text string
	}
	var found []marker
	counts := map[string]int{}

	walkErr := filepath.WalkDir(s.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skippedDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		rel := s.relToRoot(path)
		if glob != "" {
			okGlob, _ := filepath.Match(glob, rel)
			okBase, _ := filepath.Match(glob, d.Name())
			if !okGlob && !okBase {
				return nil
			}
		}
		info, ierr := d.Info()
		if ierr != nil || info.Size() > 1<<20 {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil || isBinary(raw) {
			return nil
		}
		for i, line := range strings.Split(string(raw), "\n") {
			m := markerPattern.FindStringSubmatch(strings.TrimSpace(line))
			if m == nil {
				continue
			}
			kind := strings.ToUpper(m[1])
			counts[kind]++
			if len(found) < limit*4 {
				found = append(found, marker{rel, i + 1, kind, strings.TrimSpace(m[2])})
			}
		}
		return nil
	})
	if walkErr != nil && walkErr != fs.SkipAll {
		return errorResult("walk: %v", walkErr), nil
	}

	if len(found) == 0 {
		return textResult("no TODO/FIXME/XXX/HACK markers found"), nil
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].kind != found[j].kind {
			return found[i].kind < found[j].kind
		}
		return found[i].path < found[j].path
	})

	var b strings.Builder
	total := 0
	for _, kind := range []string{"TODO", "FIXME", "XXX", "HACK"} {
		if n := counts[kind]; n > 0 {
			fmt.Fprintf(&b, "%s %d\n", kind, n)
			total += n
		}
	}
	fmt.Fprintf(&b, "\n%d marker(s)\n", total)
	for i, m := range found {
		if i >= limit {
			fmt.Fprintf(&b, "... %d more, raise maxResults\n", total-limit)
			break
		}
		fmt.Fprintf(&b, "%-6s %s:%d  %s\n", m.kind, m.path, m.line, m.text)
	}
	return textResult("%s", b.String()), nil
}
