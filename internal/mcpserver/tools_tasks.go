package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// Declared tasks are the data-driven extension point: mcp/tasks.json names a
// command, what it is for, and how long it may take. An agent can add a task by
// editing that file with fox_write and use it immediately — no Go, no restart.
//
// The manifest never turns into a shell. The argv is fixed by the file, argv[0]
// must be in taskBinaries, and extra arguments must be plain words with no
// whitespace or metacharacters. Editing the manifest is as powerful as editing
// the code, which is the point: both are reviewed in git.

const taskManifest = "mcp/tasks.json"

// taskBinaries is deliberately short: these are the tools a Go project's tasks
// actually need. Adding one is a deliberate edit to this file.
var taskBinaries = map[string]bool{
	"go": true, "gofmt": true, "make": true, "git": true,
	"golangci-lint": true, "staticcheck": true,
}

// safeTaskArg is the same character class as git arguments: no spaces, quotes or
// shell metacharacters, so an appended argument cannot change the command.
var safeTaskArg = regexp.MustCompile(`^[A-Za-z0-9._/:=@%,+-]{1,120}$`)

var taskNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

type taskSpec struct {
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	Command        []string          `json:"command"`
	Env            map[string]string `json:"env"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
}

type taskManifestFile struct {
	Tasks []taskSpec `json:"tasks"`
}

// loadTasks reads and validates the manifest every call, so an edit takes effect
// on the next tool call rather than at process start.
func (s *Server) loadTasks() ([]taskSpec, error) {
	full, err := s.resolve(taskManifest)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var file taskManifestFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", taskManifest, err)
	}
	for i := range file.Tasks {
		t := &file.Tasks[i]
		if !taskNamePattern.MatchString(t.Name) {
			return nil, fmt.Errorf("%s: task %d has an invalid name %q (lowercase letters, digits, - and _)", taskManifest, i, t.Name)
		}
		if len(t.Command) == 0 {
			return nil, fmt.Errorf("%s: task %q has no command", taskManifest, t.Name)
		}
		if !taskBinaries[t.Command[0]] {
			return nil, fmt.Errorf("%s: task %q runs %q, which is not in the allowlist (go, gofmt, make, git, golangci-lint, staticcheck)",
				taskManifest, t.Name, t.Command[0])
		}
		if t.TimeoutSeconds < 0 || t.TimeoutSeconds > 300 {
			return nil, fmt.Errorf("%s: task %q timeout must be 0-300 seconds", taskManifest, t.Name)
		}
	}
	return file.Tasks, nil
}

func (s *Server) toolTasks(_ context.Context, _ map[string]any) (*callResult, error) {
	tasks, err := s.loadTasks()
	if err != nil {
		return errorResult("%v", err), nil
	}
	if len(tasks) == 0 {
		return textResult("no tasks declared. Create %s with:\n\n"+
			`{"tasks":[{"name":"shot","description":"Render one frame into dist/capture/.",`+
			`"command":["make","shot"],"timeoutSeconds":120}]}`+"\n\n"+
			"Allowed binaries: go, gofmt, make, git, golangci-lint, staticcheck.", taskManifest), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%d task(s) in %s\n", len(tasks), taskManifest)
	for _, t := range tasks {
		fmt.Fprintf(&b, "\n%s\n  %s\n  $ %s\n", t.Name, t.Description, strings.Join(t.Command, " "))
		if t.TimeoutSeconds > 0 {
			fmt.Fprintf(&b, "  timeout %ds\n", t.TimeoutSeconds)
		}
	}
	return textResult("%s", b.String()), nil
}

func (s *Server) toolTask(ctx context.Context, args map[string]any) (*callResult, error) {
	name := argString(args, "name", "")
	if name == "" {
		return errorResult("name is required; call fox_tasks for the list"), nil
	}
	tasks, err := s.loadTasks()
	if err != nil {
		return errorResult("%v", err), nil
	}

	var spec *taskSpec
	for i := range tasks {
		if tasks[i].Name == name {
			spec = &tasks[i]
			break
		}
	}
	if spec == nil {
		var known []string
		for _, t := range tasks {
			known = append(known, t.Name)
		}
		return errorResult("no task named %q (known: %s); add it to %s", name, strings.Join(known, ", "), taskManifest), nil
	}

	argv := append([]string{}, spec.Command...)
	for _, extra := range argStringSlice(args, "args") {
		if !safeTaskArg.MatchString(extra) {
			return errorResult("extra argument %q contains characters that are not allowed", extra), nil
		}
		argv = append(argv, extra)
	}

	timeout := 120 * time.Second
	if spec.TimeoutSeconds > 0 {
		timeout = time.Duration(spec.TimeoutSeconds) * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	env := make([]string, 0, len(spec.Env))
	for k, v := range spec.Env {
		env = append(env, k+"="+v)
	}
	res := s.runEnv(runCtx, "", env, argv[0], argv[1:]...)
	res.Cmd = strings.Join(argv, " ")

	out := fmt.Sprintf("task %s: %s\n", spec.Name, spec.Description) + res.summary() + "\n"
	if strings.TrimSpace(res.Output) == "" {
		out += "(no output)\n"
	} else {
		out += truncate(res.Output, 4000, 8000)
	}
	r := textResult("%s", out)
	r.IsError = !res.ok()
	return r, nil
}

// declaredTaskNames is the one-line task list fox_status prints.
func declaredTaskNames(s *Server) string {
	tasks, err := s.loadTasks()
	if err != nil || len(tasks) == 0 {
		return ""
	}
	names := make([]string, 0, len(tasks))
	for _, t := range tasks {
		names = append(names, t.Name)
	}
	return strings.Join(names, " ")
}
