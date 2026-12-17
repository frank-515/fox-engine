package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/frank-515/fox-engine/internal/demos"
)

// The capture tool drives the demo the same way a developer would:
//
//	FOX_CAPTURE=<dir> FOX_CAPTURE_FRAME=<n> go run ./examples/hello
//
// The demo writes frame.png and scene.json and exits. That indirection is what
// lets an AI see the game: it cannot watch a window, but it can read a PNG.

// sceneFile mirrors the capture JSON every demo writes (internal/demohost). It
// is duplicated on purpose: internal/mcpserver must not import the demo, and the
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
		// Phase 3 additions. Decoding is tolerant of absent keys, so an older
		// demo binary still reads as zeros here instead of failing the call.
		Entities  int `json:"entities"`
		Bodies    int `json:"bodies"`
		Bullets   int `json:"bullets"`
		Contacts  int `json:"contacts"`
		Destroyed int `json:"destroyed"`
		// Phase 4: asset cache size and hot reload count.
		Assets  int `json:"assets"`
		Reloads int `json:"reloads"`
		// Phase 5: feedback state.
		Particles int     `json:"particles"`
		Numbers   int     `json:"numbers"`
		HitstopMs float64 `json:"hitstopMs"`
		Deaths    int     `json:"deaths"`
		Audio     string  `json:"audio"`
		UI        string  `json:"ui"`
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
		"go", "run", "./examples/"+demos.Default())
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
	fmt.Fprintf(&b, "sim     entities %d bodies %d bullets %d contacts %d destroyed %d\n",
		sc.World.Entities, sc.World.Bodies, sc.World.Bullets, sc.World.Contacts, sc.World.Destroyed)
	if sc.World.Assets > 0 {
		fmt.Fprintf(&b, "assets  %d loaded, %d hot reload(s)\n", sc.World.Assets, sc.World.Reloads)
	}
	if sc.World.Particles > 0 || sc.World.Numbers > 0 || sc.World.HitstopMs > 0 {
		fmt.Fprintf(&b, "feel    %d particles, %d numbers, hitstop %.0fms, %d kills\n",
			sc.World.Particles, sc.World.Numbers, sc.World.HitstopMs, sc.World.Deaths)
	}
	if sc.World.Audio != "" {
		fmt.Fprintf(&b, "audio   %s\n", sc.World.Audio)
	}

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

// captureImage is capture plus a decoded PNG, for the tools that inspect pixels
// rather than print numbers.
func (s *Server) captureImage(ctx context.Context, frames int) (img image.Image, runLog string, err error) {
	dir, _, runLog, err := s.capture(ctx, frames)
	defer os.RemoveAll(dir)
	if err != nil {
		return nil, runLog, err
	}
	f, oerr := os.Open(filepath.Join(dir, "frame.png"))
	if oerr != nil {
		return nil, runLog, oerr
	}
	defer f.Close()
	decoded, derr := png.Decode(f)
	if derr != nil {
		return nil, runLog, derr
	}
	return decoded, runLog, nil
}

// toolZoom crops and magnifies part of a frame. Checking a 6x view of one
// sprite's feet is how a depth-sorting change gets verified, and doing that by
// hand was the old workflow.
func (s *Server) toolZoom(ctx context.Context, args map[string]any) (*callResult, error) {
	x, y := argInt(args, "x", 0), argInt(args, "y", 0)
	w, h := argInt(args, "w", 160), argInt(args, "h", 90)
	scale := argInt(args, "scale", 4)
	if scale < 1 {
		scale = 1
	}
	if scale > 8 {
		scale = 8
	}
	if w < 1 || h < 1 {
		return errorResult("w and h must be at least 1 canvas pixel"), nil
	}

	img, runLog, err := s.captureImage(ctx, argInt(args, "frames", 45))
	if err != nil {
		return errorResult("capture failed: %v\n%s", err, runLog), nil
	}
	b := img.Bounds()
	if x < 0 || y < 0 || x+w > b.Dx() || y+h > b.Dy() {
		return errorResult("crop [%d, %d, %dx%d] is outside the %dx%d canvas", x, y, w, h, b.Dx(), b.Dy()), nil
	}

	crop := image.NewNRGBA(image.Rect(0, 0, w*scale, h*scale))
	for dy := 0; dy < h*scale; dy++ {
		for dx := 0; dx < w*scale; dx++ {
			src := img.At(b.Min.X+x+dx/scale, b.Min.Y+y+dy/scale)
			crop.Set(dx, dy, src)
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, crop); err != nil {
		return errorResult("encode crop: %v", err), nil
	}
	caption := fmt.Sprintf("crop [%d, %d, %dx%d] at %dx, canvas %dx%d",
		x, y, w, h, scale, b.Dx(), b.Dy())
	return imageResult(caption, out.Bytes()), nil
}

// toolPixels answers colour questions without a picture: dominant colours with
// their share, plus named sample points.
func (s *Server) toolPixels(ctx context.Context, args map[string]any) (*callResult, error) {
	img, runLog, err := s.captureImage(ctx, argInt(args, "frames", 45))
	if err != nil {
		return errorResult("capture failed: %v\n%s", err, runLog), nil
	}
	top := argInt(args, "top", 6)
	if top < 1 {
		top = 6
	}
	b := img.Bounds()

	hist := make(map[uint32]int, 256)
	transparent := 0
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			r, g, bl, a := img.At(px, py).RGBA()
			if a == 0 {
				transparent++
				continue
			}
			key := (r>>8)<<24 | (g>>8)<<16 | (bl>>8)<<8 | (a >> 8)
			hist[key]++
		}
	}
	keys := make([]uint32, 0, len(hist))
	for k := range hist {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return hist[keys[i]] > hist[keys[j]] })

	total := b.Dx()*b.Dy() - transparent
	var out strings.Builder
	fmt.Fprintf(&out, "canvas %dx%d, %d opaque pixels", b.Dx(), b.Dy(), total)
	if transparent > 0 {
		fmt.Fprintf(&out, ", %d transparent", transparent)
	}
	out.WriteString("\ndominant colours\n")
	for i, k := range keys {
		if i >= top {
			break
		}
		share := float64(hist[k]) / float64(total) * 100
		fmt.Fprintf(&out, "  %s  %5.1f%%  (%d px)\n", hexOf(k), share, hist[k])
	}

	points, perr := parsePoints(args["points"])
	if perr != nil {
		return errorResult("%v", perr), nil
	}
	if len(points) > 0 {
		out.WriteString("samples\n")
		for _, p := range points {
			if p[0] < b.Min.X || p[0] >= b.Max.X || p[1] < b.Min.Y || p[1] >= b.Max.Y {
				fmt.Fprintf(&out, "  (%d, %d) outside the canvas\n", p[0], p[1])
				continue
			}
			r, g, bl, a := img.At(p[0], p[1]).RGBA()
			fmt.Fprintf(&out, "  (%3d, %3d)  #%02x%02x%02x  alpha %3d\n",
				p[0], p[1], r>>8, g>>8, bl>>8, a>>8)
		}
	}
	return textResult("%s", out.String()), nil
}

func hexOf(key uint32) string {
	return fmt.Sprintf("#%02x%02x%02x", key>>24&0xff, key>>16&0xff, key>>8&0xff)
}

// parsePoints accepts [[x, y], ...] as JSON numbers.
func parsePoints(raw any) ([][2]int, error) {
	if raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("points must be an array of [x, y] pairs")
	}
	out := make([][2]int, 0, len(list))
	for i, item := range list {
		pair, ok := item.([]any)
		if !ok || len(pair) != 2 {
			return nil, fmt.Errorf("points[%d] must be a [x, y] pair", i)
		}
		x, okx := pair[0].(float64)
		y, oky := pair[1].(float64)
		if !okx || !oky {
			return nil, fmt.Errorf("points[%d] must contain two numbers", i)
		}
		out = append(out, [2]int{int(x), int(y)})
	}
	return out, nil
}
