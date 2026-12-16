package mcpserver

// The crash provider: what a dead run left behind.
//
// A crash bundle is written by the window host (internal/demohost) and by the
// headless host (cmd/fox-headless) in the same shape, under dist/crash. The tools
// here are how an agent reads one without a shell: which runs died, with what
// panic, and where the scene and frame are.
//
// It is its own provider instead of a headless tool because a crash outlives the
// process that produced it: the host that wrote it is gone by the time anyone
// asks.

import (
	"context"
	"fmt"
	"strings"

	"github.com/frank-515/fox-engine/pkg/crash"
)

type crashProvider struct{ s *Server }

func (p *crashProvider) Name() string { return "crash" }

func (p *crashProvider) Tools() []*Tool {
	s := p.s
	return []*Tool{
		{
			Name:  "fox_crash",
			Title: "Recent crash bundles",
			Description: "Lists what died and why: every bundle under dist/crash, newest first, with the panic line, " +
				"the phase, the note, whether a scene and a frame were saved, and the last commands the run " +
				"executed. Empty output means nothing has crashed — which is the normal answer. Read the " +
				"bundle's scene.json and frame.png with fox_read / fox_frame when one exists.",
			Schema: objSchema(map[string]any{
				"limit": intProp("How many bundles to describe. Default 5.", 5),
			}),
			Handler: s.toolCrash,
		},
	}
}

func (s *Server) toolCrash(_ context.Context, args map[string]any) (*callResult, error) {
	n := argInt(args, "limit", 5)
	if n <= 0 {
		n = 5
	}
	entries, err := crash.List("")
	if err != nil {
		return errorResult("crash: %v", err), nil
	}
	if len(entries) == 0 {
		return textResult("no crash bundles in dist/crash (nothing has died)"), nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d bundle(s), newest first:\n", len(entries))
	for i, e := range entries {
		if i >= n {
			fmt.Fprintf(&b, "… and %d older\n", len(entries)-n)
			break
		}
		rep := e.Report
		fmt.Fprintf(&b, "\n%s\n  game %s · %s", e.Dir, rep.Game, rep.Time)
		if rep.Phase != "" {
			fmt.Fprintf(&b, " · phase %s", rep.Phase)
		}
		fmt.Fprintf(&b, "\n  panic: %s", strings.SplitN(rep.Panic, "\n", 2)[0])
		if rep.Note != "" {
			fmt.Fprintf(&b, "\n  note: %s", rep.Note)
		}
		fmt.Fprintf(&b, "\n  scene %v · frame %v · stack %v", rep.HasScene, rep.HasFrame, e.HasStack)
		if len(rep.Commands) > 0 {
			lo := len(rep.Commands) - 5
			if lo < 0 {
				lo = 0
			}
			fmt.Fprintf(&b, "\n  last commands:")
			for _, c := range rep.Commands[lo:] {
				fmt.Fprintf(&b, "\n    %s", c)
			}
		}
		b.WriteString("\n")
	}
	return textResult("%s", strings.TrimRight(b.String(), "\n")), nil
}
