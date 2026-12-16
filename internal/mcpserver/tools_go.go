package mcpserver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func (s *Server) toolStatus(ctx context.Context, _ map[string]any) (*callResult, error) {
	var b strings.Builder
	b.WriteString("Fox Engine repository\n")
	fmt.Fprintf(&b, "root       %s\n", s.root)
	fmt.Fprintf(&b, "module     %s\n", modulePath(s.root))
	fmt.Fprintf(&b, "go         %s\n", strings.TrimSpace(s.run(ctx, "", "go", "version").Output))

	if g := s.run(ctx, "", "git", "describe", "--tags", "--dirty", "--always"); g.ok() {
		fmt.Fprintf(&b, "version    %s\n", strings.TrimSpace(g.Output))
	}
	if l := s.run(ctx, "", "git", "log", "--oneline", "-5"); l.ok() {
		fmt.Fprintf(&b, "recent     \n%s\n", indent(strings.TrimRight(l.Output, "\n"), "           "))
	}
	if st := s.run(ctx, "", "git", "status", "--short"); st.ok() {
		out := strings.TrimSpace(st.Output)
		if out == "" {
			b.WriteString("worktree   clean\n")
		} else {
			fmt.Fprintf(&b, "worktree   \n%s\n", indent(out, "           "))
		}
	}
	if pk := s.run(ctx, "", "go", "list", "./..."); pk.ok() {
		pkgs := strings.Fields(pk.Output)
		fmt.Fprintf(&b, "packages   %d\n", len(pkgs))
		for _, p := range pkgs {
			fmt.Fprintf(&b, "           %s\n", strings.TrimPrefix(p, modulePath(s.root)+"/"))
		}
	}
	fmt.Fprintf(&b, "tools      %d in %d providers\n", len(s.Tools()), len(s.Providers()))
	for _, group := range s.Providers() {
		fmt.Fprintf(&b, "           %-8s %s\n", group, strings.Join(s.ToolsUnder(group), " "))
	}
	if tasks := declaredTaskNames(s); tasks != "" {
		fmt.Fprintf(&b, "tasks      %s\n", tasks)
	}
	return textResult("%s", b.String()), nil
}

// modulePath reads the module line of go.mod.
func modulePath(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "(no go.mod)"
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return "(no module line)"
}

func indent(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = prefix + l
	}
	return strings.Join(lines, "\n")
}

func (s *Server) toolGo(ctx context.Context, args map[string]any) (*callResult, error) {
	task := argString(args, "task", "")
	if task == "" {
		return errorResult("task is required"), nil
	}
	res := s.goTask(ctx, task, argString(args, "packages", ""))

	out := res.summary() + "\n"
	if strings.TrimSpace(res.Output) == "" {
		out += "(no output)\n"
	} else {
		out += truncate(res.Output, 4000, 8000)
	}
	r := textResult("%s", out)
	// A failing build or test is reported as a tool error so the client surfaces
	// it, while the content still carries everything needed to fix it.
	r.IsError = !res.ok()
	return r, nil
}

// safeGitArg is the character set allowed in extra git arguments. It rules out
// whitespace, quotes, semicolons and shell metacharacters, so nothing can turn a
// read-only git call into something else.
var safeGitArg = regexp.MustCompile(`^[A-Za-z0-9._~/^:@=-]{1,60}$`)

var gitActions = map[string][]string{
	"status":   {"--short", "--porcelain", "--branch"},
	"log":      {"--oneline", "--decorate", "--stat", "--graph"},
	"diff":     {"--stat", "--cached", "--name-only", "--name-status"},
	"describe": {"--tags", "--dirty", "--always", "--long"},
	"show":     {"--stat", "--name-only"},
	"branch":   {"--list", "-a", "-v"},
}

func (s *Server) toolGit(ctx context.Context, args map[string]any) (*callResult, error) {
	action := argString(args, "action", "")
	allowed, ok := gitActions[action]
	if !ok {
		return errorResult("action must be one of status, log, diff, describe, show, branch"), nil
	}

	extra := argStringSlice(args, "args")
	checked := make([]string, 0, len(extra))
	for _, a := range extra {
		if !safeGitArg.MatchString(a) {
			return errorResult("argument %q contains characters that are not allowed", a), nil
		}
		// Flags are whitelisted per action; bare words (a ref, a path) and
		// numbers are allowed so "log -5" and "diff HEAD~1" work.
		if strings.HasPrefix(a, "-") && !contains(allowed, a) && !regexp.MustCompile(`^-\d+$`).MatchString(a) {
			return errorResult("flag %q is not allowed for git %s (allowed: %s)", a, action, strings.Join(allowed, " ")), nil
		}
		checked = append(checked, a)
	}

	res := s.run(ctx, "", "git", append([]string{action}, checked...)...)
	out := res.summary() + "\n"
	if strings.TrimSpace(res.Output) == "" {
		out += "(no output)\n"
	} else {
		out += truncate(res.Output, 4000, 6000)
	}
	r := textResult("%s", out)
	r.IsError = !res.ok()
	return r, nil
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
