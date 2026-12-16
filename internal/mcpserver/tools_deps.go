package mcpserver

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// fox_deps exists because "can I use this library?" is a recurring question, and
// the answer should come from the repository, not from memory: what is required,
// with which version, and how much is already in the module graph.

func (s *Server) toolDeps(ctx context.Context, _ map[string]any) (*callResult, error) {
	direct, indirect := readGoModRequires(s.root)

	var b strings.Builder
	fmt.Fprintf(&b, "direct requirements (%d)\n", len(direct))
	for _, req := range direct {
		fmt.Fprintf(&b, "  %-46s %s\n", req.path, req.version)
	}
	if len(indirect) > 0 {
		fmt.Fprintf(&b, "indirect requirements (%d)\n", len(indirect))
		for _, req := range indirect {
			fmt.Fprintf(&b, "  %-46s %s\n", req.path, req.version)
		}
	}

	// The full graph needs the module cache but not the network: `go list -m all`
	// resolves from go.sum for anything already built.
	if res := s.run(ctx, "", "go", "list", "-m", "all"); res.ok() {
		all := strings.Fields(res.Output)
		if len(all) > 0 {
			fmt.Fprintf(&b, "\nmodule graph: %d modules\n", len(all))
		}
	} else {
		b.WriteString("\nmodule graph unavailable (needs the module cache or network)\n")
	}

	// `go mod why` is deliberately not run: it downloads modules to answer, which
	// turns a one-second question into a network call.
	return textResult("%s", b.String()), nil
}

type requirement struct {
	path    string
	version string
}

// readGoModRequires splits go.mod requirements into direct and indirect. It reads
// the file rather than running `go mod graph` because the answer is right there
// and the parse is trivial.
func readGoModRequires(root string) (direct, indirect []requirement) {
	raw, err := os.ReadFile(root + "/go.mod")
	if err != nil {
		return nil, nil
	}
	inBlock := false
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "require ("):
			inBlock = true
			continue
		case inBlock && line == ")":
			inBlock = false
			continue
		}
		var body string
		switch {
		case inBlock:
			body = line
		case strings.HasPrefix(line, "require "):
			body = strings.TrimPrefix(line, "require ")
		default:
			continue
		}
		if body == "" || strings.HasPrefix(body, "//") {
			continue
		}
		isIndirect := strings.Contains(body, "// indirect")
		body = strings.Split(body, "//")[0]
		fields := strings.Fields(body)
		if len(fields) < 2 {
			continue
		}
		req := requirement{path: fields[0], version: fields[1]}
		if isIndirect {
			indirect = append(indirect, req)
		} else {
			direct = append(direct, req)
		}
	}
	return direct, indirect
}
