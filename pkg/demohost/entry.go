// Package demohost — entry glue shared by every demo's main.
//
// Each of the five demo mains used to carry its own copy of the same sixty
// lines: two environment readers, a -capture/-capture-frame flag pair, the same
// "if asked then attach a Capture" branch, and the same font path constant with
// the same comment above it. Five copies of an entry point is how "run any demo
// the same way" stops being true — one of them eventually forgets WithSettle, or
// parses the frame differently, and the picture it writes is quietly different.
//
// What stays in each main is what is actually different: which world to build and
// which flags that world understands.
package demohost

import (
	"flag"
	"os"
	"strconv"
	"strings"

	"github.com/frank-515/fox-engine/pkg/engine"
)

// Font is the pixel face every UI demo lays out against. It is a path because
// the demos load it through the asset system; it is here because four mains
// declared it four times and a fifth nearly declared it again.
const Font = "assets/fonts/fusion-pixel-12px-sc.ttf"

// World is the slice of a demo world that an entry point needs. Every demo world
// satisfies it; none of them are required to be the same type.
type World interface {
	Add(...engine.Module)
	Run() error
	Close() error
}

// CaptureRequest is the -capture flag pair, resolved.
type CaptureRequest struct {
	dir   string
	frame int
}

// DefineCapture registers -capture and -capture-frame with the environment as
// the default, so the same picture can be asked for either way:
//
//	FOX_CAPTURE=dist/x FOX_CAPTURE_FRAME=70 go run ./examples/topdown
//	go run ./examples/topdown -capture dist/x -capture-frame 70
//
// The default frame is per-demo because "settled" is per-demo.
func DefineCapture(defFrame int) *CaptureRequest {
	c := &CaptureRequest{}
	flag.StringVar(&c.dir, "capture", EnvString("FOX_CAPTURE", ""), "write frame.png + scene.json here and exit")
	flag.IntVar(&c.frame, "capture-frame", EnvInt("FOX_CAPTURE_FRAME", defFrame), "frame to capture")
	return c
}

// Asked reports whether a capture was requested. Use it to pick deterministic
// and headless-ish options before building the world.
func (c *CaptureRequest) Asked() bool { return c != nil && c.dir != "" }

// Deterministic reports whether this run must be reproducible: a capture, or an
// explicit FOX_DET=1.
func (c *CaptureRequest) Deterministic() bool {
	return c.Asked() || EnvBool("FOX_DET", false)
}

// Devices reports whether the real mouse and keyboard should be read. A capture
// is driven by its own input path (and a headless host by the protocol), so a
// capture with devices on would only make the picture less comparable.
func (c *CaptureRequest) Devices() bool { return !c.Asked() }

// Module returns the capture module, or nil when no capture was asked for.
//
// It is a module rather than an Attach method because the two worlds it is added
// to have different Add signatures (`engine.Engine.Add` returns the engine for
// chaining, the demos' `Add` does not) and one helper that took either would have
// to be an interface neither satisfies. Returning the module keeps the call site
// to two lines and lets each world add it in its own way.
func (c *CaptureRequest) Module(src Source, opts ...Option) engine.Module {
	if !c.Asked() {
		return nil
	}
	return NewCapture(src, c.dir, c.frame, opts...)
}

// EnvString reads a trimmed environment variable, or def.
func EnvString(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// Style reads FOX_STYLE: "smooth" asks for the non-pixel presentation, and
// anything else — including unset — is the pixel style the game was built in. It
// lives here because both the window binary and the headless host have to agree
// on it: a capture taken through a different style than the window would be a
// different picture, and the byte-identical parity check would fail for a reason
// that reads like a renderer bug.
func Style() engine.Style {
	switch strings.ToLower(EnvString("FOX_STYLE", "")) {
	case "smooth", "linear", "paint", "vector":
		return engine.StyleSmooth
	}
	return engine.StylePixel
}

// EnvBool accepts the spellings people actually type in a Makefile or a CI
// environment. Anything unrecognised is def, not an error: a typo in an
// environment variable should not stop a demo from starting.
func EnvBool(key string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

// EnvFloat reads a decimal environment variable, or def. Same rule as EnvInt: a
// malformed value counts as absent, so a typo cannot turn an effect on at 0.
func EnvFloat(key string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}

// EnvInt reads an integer environment variable, or def. A malformed value is
// treated as absent rather than as zero: FOX_CAPTURE_FRAME=7o should not silently
// capture frame 0.
func EnvInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
