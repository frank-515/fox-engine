package mcpserver

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// cmdResult is everything a caller needs to know about a finished command.
type cmdResult struct {
	Cmd      string
	Output   string
	Exit     int
	Duration time.Duration
	TimedOut bool
}

// ok reports whether the command exited zero within its deadline.
func (r cmdResult) ok() bool { return !r.TimedOut && r.Exit == 0 }

// summary is the one-line header tools put above the raw output.
func (r cmdResult) summary() string {
	state := "ok"
	switch {
	case r.TimedOut:
		state = "timed out"
	case r.Exit != 0:
		state = fmt.Sprintf("exit %d", r.Exit)
	}
	return fmt.Sprintf("$ %s\n[%s in %s]", r.Cmd, state, r.Duration.Round(time.Millisecond))
}

// run executes a command in the repository root and captures its combined
// output. CGO is pinned off for the same reason the Makefile pins it: Ebitengine
// does not need cgo here, and a cgo link pulls in the macOS SDK, which is where
// mismatched Command Line Tools installs blow up.
func (s *Server) run(ctx context.Context, dir string, name string, args ...string) cmdResult {
	return s.runEnv(ctx, dir, nil, name, args...)
}

// runEnv is run with extra environment variables layered on top.
func (s *Server) runEnv(ctx context.Context, dir string, extraEnv []string, name string, args ...string) cmdResult {
	start := time.Now()
	if dir == "" {
		dir = s.root
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Env = append(cmd.Env, extraEnv...)

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	err := cmd.Run()
	res := cmdResult{
		Cmd:      strings.Join(append([]string{name}, args...), " "),
		Output:   buf.String(),
		Duration: time.Since(start),
	}
	if cmd.ProcessState != nil {
		res.Exit = cmd.ProcessState.ExitCode()
	} else if err != nil {
		res.Exit = -1
	}
	if ctx.Err() == context.DeadlineExceeded {
		res.TimedOut = true
	}
	return res
}

// truncate keeps the start and the end of a long output.
//
// The head shows the command and the first failure; the tail shows the summary
// a test or compiler prints last. Dropping the middle is what keeps a 2000-line
// panic from eating the model's whole context window.
func truncate(s string, head, tail int) string {
	if len(s) <= head+tail {
		return s
	}
	omitted := len(s) - head - tail
	return s[:head] +
		fmt.Sprintf("\n... [%d bytes omitted] ...\n", omitted) +
		s[len(s)-tail:]
}

// goTask runs one of the fixed Go workflows. The task list is closed on purpose:
// an AI that can run arbitrary shell commands inside a repo is a liability, and
// these are the seven commands a Go project actually needs in a loop.
func (s *Server) goTask(ctx context.Context, task string, pkgs string) cmdResult {
	if pkgs == "" {
		pkgs = "./..."
	}
	switch task {
	case "build":
		return s.run(ctx, "", "go", "build", pkgs)
	case "vet":
		return s.run(ctx, "", "go", "vet", pkgs)
	case "test":
		return s.run(ctx, "", "go", "test", pkgs)
	case "test-race":
		return s.run(ctx, "", "go", "test", "-race", pkgs)
	case "test-verbose":
		return s.run(ctx, "", "go", "test", "-v", pkgs)
	case "bench":
		return s.run(ctx, "", "go", "test", "-run", "XXX", "-bench", ".", "-benchtime", "200x", pkgs)
	case "tidy":
		return s.run(ctx, "", "go", "mod", "tidy")
	case "fmt-check":
		return s.run(ctx, "", "gofmt", "-l", ".")
	case "fmt":
		return s.run(ctx, "", "gofmt", "-w", ".")
	default:
		return cmdResult{Cmd: "go " + task, Exit: -1, Output: "unknown task " + task}
	}
}
