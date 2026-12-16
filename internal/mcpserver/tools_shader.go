package mcpserver

// The shader provider: the built-in Kage library as data, plus a compile check.
//
// Why this is not part of the headless provider: none of it needs a running
// game. A shader is a string in a registry, and the two questions worth asking
// about it — "what is in the library" and "does this source compile" — are
// answered by importing the package. That makes this provider the one piece of
// R5 an agent can drive with nothing else alive, which is exactly what a person
// iterating on a shader wants at 2am.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/frank-515/fox-engine/pkg/shader"
)

type shaderProvider struct{ s *Server }

func (p *shaderProvider) Name() string { return "shader" }

func (p *shaderProvider) Tools() []*Tool {
	s := p.s
	return []*Tool{
		{
			Name:  "fox_shader",
			Title: "Inspect and compile-check Kage shaders",
			Description: "The engine's shader library, as text. list shows every registered program with its uniforms; " +
				"get returns one program's full Kage source; compile runs a .kage/.goquirk file through the real " +
				"compiler and reports the error with its line; check compiles the whole built-in set and names the ones " +
				"that fail. Compiling is the same call the game makes, so a program that passes here is a program that " +
				"loads — but nothing here draws, so a shader that compiles can still look wrong.",
			Schema: objSchema(map[string]any{
				"action": strProp("list (default), get, compile, or check"),
				"name":   strProp("program name, for get"),
				"path":   strProp("file to compile, for compile: a Kage source, form-agnostic extension"),
			}),
			Handler: s.toolShader,
		},
	}
}

func (s *Server) toolShader(_ context.Context, args map[string]any) (*callResult, error) {
	action, _ := args["action"].(string)
	if action == "" {
		action = "list"
	}
	switch action {
	case "list":
		return textResult("%s", shaderListing()), nil
	case "get":
		name, _ := args["name"].(string)
		if name == "" {
			return errorResult("get needs a name: %s", strings.Join(shader.Names(), ", ")), nil
		}
		sh, ok := shader.Get(name)
		if !ok {
			return errorResult("no shader %q: %s", name, strings.Join(shader.Names(), ", ")), nil
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s\n\n%s\n", name, sh.Source())
		fmt.Fprintf(&b, "uniforms: %s\n", uniformLine(shader.Uniforms(name)))
		if err := sh.Err(); err != nil {
			fmt.Fprintf(&b, "compile: FAILED %v\n", err)
		} else {
			b.WriteString("compile: ok\n")
		}
		return textResult("%s", b.String()), nil
	case "compile":
		path, _ := args["path"].(string)
		if path == "" {
			return errorResult("compile needs a path"), nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return errorResult("read %s: %v", path, err), nil
		}
		name := "user/" + filepath.Base(path)
		sh, err := shader.Compile(name, src)
		if err != nil {
			return textResult("%s: FAILED\n%v", path, err), nil
		}
		if err := sh.Err(); err != nil {
			return textResult("%s: FAILED\n%v", path, err), nil
		}
		return textResult("%s: ok (%d lines, %d programs compiled so far)",
			path, strings.Count(string(src), "\n")+1, shader.CompileCount()), nil
	case "check":
		names := shader.Names()
		sort.Strings(names)
		var bad []string
		for _, n := range names {
			sh, ok := shader.Get(n)
			if !ok {
				bad = append(bad, n+": missing")
				continue
			}
			if err := sh.Err(); err != nil {
				bad = append(bad, n+": "+err.Error())
			}
		}
		if len(bad) > 0 {
			return textResult("%d of %d programs fail:\n%s", len(bad), len(names), strings.Join(bad, "\n")), nil
		}
		return textResult("all %d programs compile (%d sprite effects, %d post passes)",
			len(names), len(shader.SpriteEffects), len(shader.PostPasses)), nil
	default:
		return errorResult("unknown action %q: list, get, compile, check", action), nil
	}
}

// shaderListing groups the library the way it is meant to be used: per-sprite
// effects first (the ones a draw call can name), then whole-target passes (the
// ones a chain runs), because mixing them in one alphabetical list hides the
// fact that they are not interchangeable.
func shaderListing() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d programs (%d sprite effects, %d post passes)\n",
		len(shader.Names()), len(shader.SpriteEffects), len(shader.PostPasses))
	for _, group := range []struct {
		title string
		names []string
	}{
		{"sprite effects — render.Sprite.Shader", shader.SpriteEffects},
		{"post passes — render.Pass / Chain", shader.PostPasses},
	} {
		fmt.Fprintf(&b, "\n%s\n", group.title)
		for _, n := range group.names {
			state := "ok"
			if sh, ok := shader.Get(n); ok {
				if err := sh.Err(); err != nil {
					state = "FAILED"
				}
			}
			fmt.Fprintf(&b, "  %-10s %-7s %s\n", n, state, uniformLine(shader.Uniforms(n)))
		}
	}
	return b.String()
}

// uniformLine renders defaults in the order the shader declares them, so a
// caller comparing two listings sees the differences in place.
func uniformLine(u map[string]any) string {
	keys := make([]string, 0, len(u))
	for k := range u {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", k, u[k]))
	}
	return strings.Join(parts, " ")
}
