// i18ncheck is the gate that keeps a translated build from shipping half
// translated: three questions, each of which has cost a real user a real screen.
//
//  1. Does every key the code asks for exist in zh.json? A missing one renders as
//     the key itself ("settings.volume" on a button).
//  2. Do zh.json and en.json have exactly the same keys? A table that is short one
//     line is the "half Chinese, half English" screen this feature exists to stop.
//  3. Is every key in the tables actually used? An orphan is a line that was
//     translated once and then had its call site deleted; it silently rots.
//
// It reads the source rather than running the binary: the point is to fail a build
// before the binary exists.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/frank-515/fox-engine/pkg/i18n"
	"github.com/frank-515/fox-engine/pkg/input"
)

func main() {
	root := flag.String("root", ".", "repository root")
	quiet := flag.Bool("quiet", false, "only report problems")
	flag.Parse()

	used, err := scan(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "i18ncheck: %v\n", err)
		os.Exit(2)
	}
	// Actions are translated by construction ("action."+name), so the code never
	// spells those keys out. The table of actions is the source of truth for them;
	// a new action therefore needs a line in both tables on the same commit.
	for _, a := range input.DefaultTable().Actions() {
		used["action."+a] = true
	}

	tables := i18n.Snap()
	zh, en := tables["zh"], tables["en"]
	problems := 0

	var missing []string
	for k := range used {
		if _, ok := zh[k]; !ok {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	for _, k := range missing {
		fmt.Printf("i18ncheck: %q is used but not in zh.json\n", k)
		problems++
	}

	if len(zh) != len(en) {
		problems++
		fmt.Printf("i18ncheck: zh.json has %d keys, en.json has %d\n", len(zh), len(en))
	}
	for _, k := range i18n.Keys("zh") {
		if _, ok := en[k]; !ok {
			fmt.Printf("i18ncheck: %q is in zh.json but not in en.json\n", k)
			problems++
		}
	}
	for _, k := range i18n.Keys("en") {
		if _, ok := zh[k]; !ok {
			fmt.Printf("i18ncheck: %q is in en.json but not in zh.json\n", k)
			problems++
		}
	}

	var orphans []string
	for k := range en {
		if !used[k] {
			orphans = append(orphans, k)
		}
	}
	sort.Strings(orphans)
	for _, k := range orphans {
		fmt.Printf("i18ncheck: %q is in the tables but nothing asks for it\n", k)
		problems++
	}

	if problems > 0 {
		fmt.Printf("i18ncheck: %d problem(s)\n", problems)
		os.Exit(1)
	}
	if !*quiet {
		fmt.Printf("i18ncheck: %d keys in %d languages, %d call sites — all match\n",
			len(zh), len(i18n.Langs()), len(used))
	}
}

// scan walks the tree for calls of the form i18n.T("key"...) or T("key"...) and
// returns the literal keys. Parsing Go instead of grepping text is what keeps a key
// inside a comment or a string that merely mentions T( from counting.
func scan(root string) (map[string]bool, error) {
	used := map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "dist", "node_modules", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			if !isTrans(call.Fun) {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			key, err := strconv.Unquote(lit.Value)
			if err == nil {
				used[key] = true
			}
			return true
		})
		return nil
	})
	return used, err
}

// isTrans reports whether an expression is T, Key, or <something>.T/.Key. Key is
// the marker for a literal that is translated later, from a table.
func isTrans(e ast.Expr) bool {
	switch f := e.(type) {
	case *ast.Ident:
		return f.Name == "T" || f.Name == "Key"
	case *ast.SelectorExpr:
		return f.Sel.Name == "T" || f.Sel.Name == "Key"
	}
	return false
}
