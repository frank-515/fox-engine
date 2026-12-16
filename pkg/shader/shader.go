// Package shader owns the project's Kage shaders (Kage is Ebiten's shader
// language: a small GLSL dialect compiled at runtime).
//
// The reason this is a package rather than a handful of ebiten.NewShader calls
// at each call site: a shader is a string, so a typo in one is not a compile
// error in Go. Everything here is arranged so that a broken shader fails in
// `make check` (TestBuiltins compiles every built-in) instead of at the moment a
// player triggers the effect.
//
// Compilation needs the graphics device, so it happens lazily on first use:
// registering source is free and can happen in tests, in package init or before
// RunGame; Get() is what actually asks the device. Builtins() reports the
// registry, not the device.
package shader

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
)

// Shader is a compiled (or compiling) program plus the source it came from.
type Shader struct {
	Name string

	mu   sync.Mutex
	src  string
	prog *ebiten.Shader
	err  error
}

// Program returns the compiled program, compiling on first use. The error is the
// Kage compiler's, with this shader's name in front of it.
func (s *Shader) Program() (*ebiten.Shader, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.prog != nil {
		return s.prog, nil
	}
	prog, err := ebiten.NewShader([]byte(s.src))
	compiles++
	if err != nil {
		s.err = fmt.Errorf("shader %q: %w", s.Name, err)
		return nil, s.err
	}
	s.prog = prog
	s.err = nil
	return s.prog, nil
}

// Source returns the Kage source this shader was registered with.
func (s *Shader) Source() string { return s.src }

// Err returns the last compile error, or nil.
func (s *Shader) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

var (
	mu       sync.Mutex
	registry = map[string]*Shader{}
	defaults = map[string]map[string]any{}
	compiles int
)

// Compile registers src under name and returns the shader. Registering the same
// name with the same source returns the existing entry without recompiling;
// registering it with different source replaces the entry (the next Program call
// compiles the new source).
//
// No device call happens here — see Program. That is what lets a test register a
// deliberately broken shader and assert on the error without a window.
func Compile(name string, src []byte) (*Shader, error) {
	if name == "" {
		return nil, errors.New("shader: empty name")
	}
	if len(src) == 0 {
		return nil, fmt.Errorf("shader %q: empty source", name)
	}
	text := string(src)
	mu.Lock()
	defer mu.Unlock()
	if old, ok := registry[name]; ok && old.src == text {
		return old, nil
	}
	s := &Shader{Name: name, src: text}
	registry[name] = s
	return s, nil
}

// MustCompile is Compile for the built-in table, where a failure is a bug in
// this package rather than a runtime condition.
func MustCompile(name string, src []byte) *Shader {
	s, err := Compile(name, src)
	if err != nil {
		panic(err)
	}
	return s
}

// Get looks a shader up by name.
func Get(name string) (*Shader, bool) {
	mu.Lock()
	defer mu.Unlock()
	s, ok := registry[name]
	return s, ok
}

// Names lists every registered shader, sorted, so a tool can print a stable
// list and a diff of two runs means something.
func Names() []string {
	mu.Lock()
	defer mu.Unlock()
	out := make([]string, 0, len(registry))
	for name := range registry {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Set stores default uniform values for a shader. A draw site's own uniforms
// override these, so a game can set the "house style" once (grain amount, wave
// speed) and still override per sprite.
//
// Values must be float32/float64, int, bool (as float), or [2]float64/[4]float64
// for vec2/vec4 uniforms; anything else is refused here rather than silently
// becoming a zero in the shader.
func Set(name string, uniforms map[string]any) error {
	if _, ok := Get(name); !ok {
		return fmt.Errorf("shader %q: not registered (have: %s)", name, strings.Join(Names(), ", "))
	}
	for k, v := range uniforms {
		if err := checkUniform(k, v); err != nil {
			return fmt.Errorf("shader %q: %w", name, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	cp := map[string]any{}
	for k, v := range uniforms {
		cp[k] = v
	}
	defaults[name] = cp
	return nil
}

// Uniforms returns a copy of the default uniforms for a shader.
func Uniforms(name string) map[string]any {
	mu.Lock()
	defer mu.Unlock()
	src := defaults[name]
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// Merged returns the defaults overlaid with overrides, ready for a draw call.
// It is what the renderer passes to DrawTrianglesShader, and what an MCP tool
// shows after an edit.
func Merged(name string, overrides map[string]any) map[string]any {
	out := Uniforms(name)
	for k, v := range overrides {
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return normalize(out)
}

// CompileCount reports how many times a program was actually handed to the
// device. It exists so a test can prove the cache works ("compile the same name
// twice, the device is asked once") without guessing from timing.
func CompileCount() int {
	mu.Lock()
	defer mu.Unlock()
	return compiles
}

// checkUniform rejects values a Kage uniform cannot take. The device would
// panic or silently zero them, and a zero uniform looks like a bug in the
// shader, not in the caller.
func checkUniform(k string, v any) error {
	switch t := v.(type) {
	case float32, float64, int, bool, [2]float64, [2]float32, [4]float64, [4]float32:
		return nil
	case []float32:
		if len(t) == 2 || len(t) == 3 || len(t) == 4 {
			return nil
		}
		return fmt.Errorf("uniform %q: vec length %d (want 2, 3 or 4)", k, len(t))
	}
	return fmt.Errorf("uniform %q: unsupported type %T (want float, bool, []float32 of 2-4)", k, v)
}

// normalize converts the convenient numeric types into the ones the device
// takes (float32 and []float32). A caller writing 0.5, an MCP client writing
// JSON numbers (float64), and a literal [2]float64 all end up as the same
// uniform, because "which Go float did you use" is not a thing a game should
// have to remember.
func normalize(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		switch t := v.(type) {
		case []float32:
			// Copied, not shared: Merged hands out a map the caller is expected to
			// mutate per frame, and aliasing the registered default would let one
			// frame's light colour rewrite the library's idea of a light forever.
			out[k] = append([]float32(nil), t...)
		case float64:
			out[k] = float32(t)
		case int:
			out[k] = float32(t)
		case [2]float64:
			out[k] = []float32{float32(t[0]), float32(t[1])}
		case [4]float64:
			out[k] = []float32{float32(t[0]), float32(t[1]), float32(t[2]), float32(t[3])}
		case [2]float32:
			out[k] = []float32{t[0], t[1]}
		case [3]float32:
			out[k] = []float32{t[0], t[1], t[2]}
		case [4]float32:
			out[k] = []float32{t[0], t[1], t[2], t[3]}
		default:
			out[k] = v
		}
	}
	return out
}

// Reset clears the registry. Only tests use it: a package-level registry is
// exactly the sort of state that leaks between tests and hides ordering bugs.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	registry = map[string]*Shader{}
	defaults = map[string]map[string]any{}
	compiles = 0
}
