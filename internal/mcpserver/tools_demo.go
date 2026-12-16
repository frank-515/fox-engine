package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The capture tool drives the demo the same way a developer would:
//
//	FOX_CAPTURE=<dir> FOX_CAPTURE_FRAME=<n> go run ./examples/topdown
//
// The demo writes frame.png and scene.json and exits. That indirection is what
// lets an AI see the game: it cannot watch a window, but it can read a PNG.

// sceneFile mirrors examples/topdown/capture.go. It is duplicated on purpose:
// internal/mcpserver must not import the demo, and the JSON field names are the
// contract between them (documented in docs/MCP.md).
type sceneFile struct {
	Frame  int `json:"frame"`
	Screen struct {
		W     int `json:"w"`
		H     int `json:"h"`
		Scale int `json:"scale"`
	} `json:"screen"`
	Camera struct {
		Pos  [2]float64 `json:"pos"`
		Zoom float64    `json:"zoom"`
		View [4]float64 `json:"view"`
	} `json:"camera"`
	Renderer struct {
		Queued int `json:"queued"`
		Drawn  int `json:"drawn"`
		Culled int `json:"culled"`
	} `json:"renderer"`
	Stats struct {
		FPS       float64 `json:"fps"`
		FixedMS   float64 `json:"fixedMs"`
		UpdateMS  float64 `json:"updateMs"`
		DrawMS    float64 `json:"drawMs"`
		PresentMS float64 `json:"presentMs"`
		Steps     int     `json:"steps"`
	} `json:"stats"`
	Clock struct {
		Alpha   float64 `json:"alpha"`
		Elapsed float64 `json:"elapsed"`
	} `json:"clock"`
	World struct {
		Player [2]float64 `json:"player"`
		Crates int        `json:"crates"`
		Hits   int        `json:"hits"`
	} `json:"world"`
	Sprites []spriteInfo `json:"sprites"`
}

type spriteInfo struct {
	Name   string     `json:"name"`
	Layer  int        `json:"layer"`
	SortY  float64    `json:"sortY"`
	Pos    [2]float64 `json:"pos"`
	Bounds [4]float64 `json:"bounds"`
	Culled bool       `json:"culled"`
}

// capture runs the demo and returns the directory it wrote into.
func (s *Server) capture(ctx context.Context, frames int) (dir string, sc *sceneFile, runLog string, err error) {
	if frames <= 0 {
		frames = 45
	}
	dir, err = os.MkdirTemp("", "fox-capture-")
	if err != nil {
		return "", nil, "", err
	}

	res := s.runEnv(ctx, "",
		[]string{"FOX_CAPTURE=" + dir, "FOX_CAPTURE_FRAME=" + strconv.Itoa(frames)},
		"go", "run", "./examples/topdown")
	if !res.ok() {
		return dir, nil, res.summary() + "\n" + truncate(res.Output, 3000, 5000),
			fmt.Errorf("the demo did not produce a frame")
	}

	data, rerr := os.ReadFile(filepath.Join(dir, "scene.json"))
	if rerr != nil {
		return dir, nil, res.summary() + "\n" + truncate(res.Output, 3000, 3000),
			fmt.Errorf("no scene.json: %w", rerr)
	}
	var parsed sceneFile
	if jerr := json.Unmarshal(data, &parsed); jerr != nil {
		return dir, nil, "", fmt.Errorf("scene.json is not valid JSON: %w", jerr)
	}
	return dir, &parsed, res.summary(), nil
}

func (s *Server) toolFrame(ctx context.Context, args map[string]any) (*callResult, error) {
	dir, sc, runLog, err := s.capture(ctx, argInt(args, "frames", 45))
	defer os.RemoveAll(dir)
	if err != nil {
		return errorResult("capture failed: %v\n%s", err, runLog), nil
	}
	png, rerr := os.ReadFile(filepath.Join(dir, "frame.png"))
	if rerr != nil {
		return errorResult("capture wrote no frame.png: %v", rerr), nil
	}

	caption := fmt.Sprintf("frame %d, %dx%d at %dx\n%s",
		sc.Frame, sc.Screen.W, sc.Screen.H, sc.Screen.Scale, summarize(sc, 12))
	return imageResult(caption, png), nil
}

func (s *Server) toolScene(ctx context.Context, args map[string]any) (*callResult, error) {
	dir, sc, runLog, err := s.capture(ctx, argInt(args, "frames", 45))
	defer os.RemoveAll(dir)
	if err != nil {
		return errorResult("capture failed: %v\n%s", err, runLog), nil
	}

	limit := argInt(args, "limit", 40)
	var b strings.Builder
	b.WriteString(summarize(sc, limit))

	if raw, rerr := os.ReadFile(filepath.Join(dir, "scene.json")); rerr == nil {
		b.WriteString("\nraw scene.json (truncated):\n")
		b.WriteString(truncate(string(raw), 200, 12000))
	}
	return textResult("%s", b.String()), nil
}

// summarize is the human-readable half of a capture: what the camera sees, what
// the renderer did, and the draw order as the renderer resolved it.
func summarize(sc *sceneFile, limit int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "camera  pos (%.0f, %.0f) zoom %.2f view [%.0f, %.0f, %.0fx%.0f]\n",
		sc.Camera.Pos[0], sc.Camera.Pos[1], sc.Camera.Zoom,
		sc.Camera.View[0], sc.Camera.View[1], sc.Camera.View[2], sc.Camera.View[3])
	fmt.Fprintf(&b, "sprites queued %d, drawn %d, culled %d\n",
		sc.Renderer.Queued, sc.Renderer.Drawn, sc.Renderer.Culled)
	fmt.Fprintf(&b, "frame   fixed %.2fms update %.2fms draw %.2fms present %.2fms  fps %.1f\n",
		sc.Stats.FixedMS, sc.Stats.UpdateMS, sc.Stats.DrawMS, sc.Stats.PresentMS, sc.Stats.FPS)
	fmt.Fprintf(&b, "world   player (%.0f, %.0f) crates %d wall hits %d\n",
		sc.World.Player[0], sc.World.Player[1], sc.World.Crates, sc.World.Hits)

	shown := 0
	for _, sp := range sc.Sprites {
		if sp.Culled || shown >= limit {
			continue
		}
		shown++
		name := sp.Name
		if name == "" {
			name = "(unnamed)"
		}
		fmt.Fprintf(&b, "  draw %2d  %-12s layer %d  sortY %6.1f  bounds [%.0f, %.0f, %.0fx%.0f]\n",
			shown, name, sp.Layer, sp.SortY, sp.Bounds[0], sp.Bounds[1], sp.Bounds[2], sp.Bounds[3])
	}
	if shown == 0 {
		b.WriteString("  (nothing drawn)\n")
	} else if shown < sc.Renderer.Drawn {
		fmt.Fprintf(&b, "  ... %d more drawn sprites\n", sc.Renderer.Drawn-shown)
	}
	return b.String()
}
