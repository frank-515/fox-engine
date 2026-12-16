package mcpserver

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// resolve turns a tool-supplied path into an absolute path inside the root.
//
// Every file tool goes through here, so "inside the repository" is defined in
// exactly one place. Symlinks are resolved when the target exists: a link that
// points outside would otherwise be a free pass out of the sandbox.
func (s *Server) resolve(p string) (string, error) {
	if strings.TrimSpace(p) == "" || p == "." {
		return s.root, nil
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(s.root, p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if err := s.checkInside(abs); err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil && real != abs {
		if err := s.checkInside(real); err != nil {
			return "", err
		}
		return real, nil
	}
	return abs, nil
}

func (s *Server) checkInside(abs string) error {
	rel, err := filepath.Rel(s.root, abs)
	if err != nil {
		return fmt.Errorf("path %q: %w", abs, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("path %q is outside the repository root %q", abs, s.root)
	}
	return nil
}

// relToRoot makes paths in tool output short and stable: the model sees
// "pkg/render/renderer.go", not an absolute path that differs per machine.
func (s *Server) relToRoot(abs string) string {
	if rel, err := filepath.Rel(s.root, abs); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return abs
}

// argString reads a string argument with a default.
func argString(args map[string]any, key, def string) string {
	if v, ok := args[key].(string); ok && v != "" {
		return v
	}
	return def
}

// argInt reads a numeric argument with a default. JSON numbers arrive as
// float64, and clients sometimes send them as strings, so both are accepted.
func argInt(args map[string]any, key string, def int) int {
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
			return n
		}
	}
	return def
}

// argBool reads a boolean argument with a default.
func argBool(args map[string]any, key string, def bool) bool {
	if v, ok := args[key].(bool); ok {
		return v
	}
	return def
}

// argStringSlice reads a string array argument.
// argStringSlice reads a list argument. A single string is accepted too, because
// models routinely send "args": "--oneline" instead of an array.
func argStringSlice(args map[string]any, key string) []string {
	raw, ok := args[key].([]any)
	if !ok {
		if single, isStr := args[key].(string); isStr && single != "" {
			return []string{single}
		}
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
