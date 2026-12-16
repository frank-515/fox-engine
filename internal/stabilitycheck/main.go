// Command stabilitycheck keeps docs/STABILITY.md honest in the one way a script
// can: every package has a level, and every level names a package that exists.
//
// It deliberately does not judge which level is right. That is a human decision
// per package. What rots without a check is coverage — a new package nobody
// classified, or a table row left behind after a rename — and that is what this
// reports.
package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	docPath = "docs/STABILITY.md"
	prefix  = "github.com/frank-515/fox-engine/"
)

var levels = map[string]bool{"Stable": true, "Beta": true, "Experimental": true}

// row is "| `pkg/anim` | Beta | ... |" — the backticks are required so a stray
// table row in prose cannot be mistaken for a classification.
var row = regexp.MustCompile("^\\|\\s*`(pkg/[^`]+)`\\s*\\|\\s*([A-Za-z]+)\\s*\\|")

func main() {
	listed, err := readDoc(docPath)
	if err != nil {
		fmt.Println("stabilitycheck:", err)
		os.Exit(1)
	}
	actual, err := packages()
	if err != nil {
		fmt.Println("stabilitycheck:", err)
		os.Exit(1)
	}

	var problems []string
	for _, p := range actual {
		if _, ok := listed[p]; !ok {
			problems = append(problems, fmt.Sprintf("%s has no stability level (add a row to %s)", p, docPath))
		}
	}
	for p := range listed {
		if !contains(actual, p) {
			problems = append(problems, fmt.Sprintf("%s is listed in %s but does not exist", p, docPath))
		}
	}

	sort.Strings(problems)
	for _, p := range problems {
		fmt.Println("stabilitycheck:", p)
	}
	if len(problems) > 0 {
		fmt.Printf("stabilitycheck: %d problem(s) — %d packages, %d classified\n",
			len(problems), len(actual), len(listed))
		os.Exit(1)
	}
	counts := map[string]int{}
	for _, lv := range listed {
		counts[lv]++
	}
	fmt.Printf("stabilitycheck: %d packages — %d stable, %d beta, %d experimental\n",
		len(actual), counts["Stable"], counts["Beta"], counts["Experimental"])
}

func readDoc(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := row.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		if !levels[m[2]] {
			return nil, fmt.Errorf("%s: %s has unknown level %q (want Stable, Beta or Experimental)",
				path, m[1], m[2])
		}
		out[m[1]] = m[2]
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no classification rows found", path)
	}
	return out, nil
}

// packages lists ./pkg/... as "pkg/x" (and "pkg/x/y" for subpackages), sorted.
func packages() ([]string, error) {
	out, err := exec.Command("go", "list", "./pkg/...").Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	var list []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		p := strings.TrimPrefix(strings.TrimSpace(line), prefix)
		if p == "" {
			continue
		}
		// Normalise separators so the doc can be written the unix way on any host.
		list = append(list, filepath.ToSlash(p))
	}
	sort.Strings(list)
	return list, nil
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
