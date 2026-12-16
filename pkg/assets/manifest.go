// Package assets loads a game's art, atlases and fonts from a manifest, and
// reloads them when the files change underneath.
//
// The package is deliberately free of Ebiten: pixels arrive as stdlib
// [image.Image] and are handed to a [Backend], which the game implements with
// Ebiten textures. That keeps every rule in here — path validation, reference
// counting, change detection — testable without a window or a GPU.
package assets

import (
	"encoding/json"
	"fmt"
	"image"
	"path"
	"sort"
	"strings"
)

// ManifestVersion guards the manifest's shape. A loader that meets a newer
// version refuses instead of guessing: an asset list is not something to
// half-understand.
const ManifestVersion = 1

// Manifest is the single file that lists every asset the game ships. It is
// deliberately boring data: no globs, no imports, no inheritance. What the file
// says is what gets loaded.
type Manifest struct {
	Version int               `json:"version"`
	Scenes  map[string]*Scene `json:"scenes"`
}

// Scene is one loadable unit. Loading a scene brings in exactly these assets and
// nothing else; releasing it unloads whatever no other loaded scene still needs.
type Scene struct {
	// Images are standalone textures, used for one-off art.
	Images []string `json:"images,omitempty"`
	// Atlases pair a sheet with its frame table.
	Atlases []AtlasRef `json:"atlases,omitempty"`
	// Fonts are TTF/OTF files with the point size to rasterise at.
	Fonts []FontRef `json:"fonts,omitempty"`
	// Audio is sound files, listed as plain paths. The loader hands back the
	// bytes; decoding them is the audio layer's job (pkg/audio), which keeps this
	// package free of a dependency on a sibling subsystem.
	Audio []string `json:"audio,omitempty"`
	// Data is plain game data (tuning tables, prefab overrides) that wants to
	// travel with the scene: hot reload, pak packing and the same-address-space
	// guarantee, without teaching the engine what the JSON means.
	Data []string `json:"data,omitempty"`
}

// AtlasRef names a sprite sheet and the JSON file describing its frames.
type AtlasRef struct {
	Image string `json:"image"`
	Data  string `json:"data"`
}

// FontRef names a font file and its design size. A pixel font only looks right
// at one size, so the size travels with the asset instead of the call site.
type FontRef struct {
	Path string  `json:"path"`
	Size float64 `json:"size"`
}

// Atlas is a sprite sheet plus named frames inside it. The packer writes this
// file; the loader reads it. It is plain data so it can be hand-edited when a
// designer needs to nudge a frame without rerunning the packer.
type Atlas struct {
	Image  string          `json:"image"`
	Width  int             `json:"width"`
	Height int             `json:"height"`
	Frames map[string]Rect `json:"frames"`
}

// Rect is a frame inside the sheet, in source pixels.
type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// R returns the frame as a stdlib rectangle, ready for [image.Image.SubImage],
// `render.Sprite.Src` or an Ebiten `SubImage` call.
func (r Rect) R() image.Rectangle {
	return image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H)
}

// Names lists the frames in a stable order.
func (a *Atlas) Names() []string {
	out := make([]string, 0, len(a.Frames))
	for n := range a.Frames {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Frame looks a frame up. It returns the zero rect and false when the name is
// unknown, because a missing frame is a content bug worth seeing plainly.
func (a *Atlas) Frame(name string) (Rect, bool) {
	r, ok := a.Frames[name]
	return r, ok
}

// ParseManifest decodes and validates a manifest. Every problem it can catch
// statically is caught here, at load time, not on the frame where the sprite was
// supposed to appear.
func ParseManifest(data []byte) (*Manifest, error) {
	var m Manifest
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("assets: manifest is not valid json: %w", err)
	}
	if m.Version != ManifestVersion {
		return nil, fmt.Errorf("assets: manifest version %d, want %d", m.Version, ManifestVersion)
	}
	if len(m.Scenes) == 0 {
		return nil, fmt.Errorf("assets: manifest declares no scenes")
	}
	for name, sc := range m.Scenes {
		if sc == nil {
			return nil, fmt.Errorf("assets: scene %q is null", name)
		}
		if err := sc.validate(name); err != nil {
			return nil, err
		}
	}
	return &m, nil
}

func (s *Scene) validate(name string) error {
	if len(s.Images)+len(s.Atlases)+len(s.Fonts)+len(s.Audio)+len(s.Data) == 0 {
		return fmt.Errorf("assets: scene %q lists no assets", name)
	}
	for _, p := range s.Images {
		if err := validPath(p); err != nil {
			return fmt.Errorf("assets: scene %q image %q: %w", name, p, err)
		}
	}
	for _, a := range s.Atlases {
		if err := validPath(a.Image); err != nil {
			return fmt.Errorf("assets: scene %q atlas image %q: %w", name, a.Image, err)
		}
		if err := validPath(a.Data); err != nil {
			return fmt.Errorf("assets: scene %q atlas data %q: %w", name, a.Data, err)
		}
	}
	for _, a := range s.Audio {
		if err := validPath(a); err != nil {
			return fmt.Errorf("assets: scene %q audio %q: %w", name, a, err)
		}
	}
	for _, d := range s.Data {
		if err := validPath(d); err != nil {
			return fmt.Errorf("assets: scene %q data %q: %w", name, d, err)
		}
	}
	for _, f := range s.Fonts {
		if err := validPath(f.Path); err != nil {
			return fmt.Errorf("assets: scene %q font %q: %w", name, f.Path, err)
		}
		if f.Size <= 0 {
			return fmt.Errorf("assets: scene %q font %q: size must be positive", name, f.Path)
		}
	}
	return nil
}

// validPath rejects paths that could escape the asset root. The packer and the
// directory source both normalise, but a manifest is data a human edits, so it
// gets checked instead of trusted.
func validPath(p string) error {
	if p == "" {
		return fmt.Errorf("empty path")
	}
	if strings.ContainsRune(p, '\\') {
		return fmt.Errorf("use forward slashes, not backslashes")
	}
	if path.IsAbs(p) || strings.HasPrefix(p, "/") {
		return fmt.Errorf("must be relative to the asset root")
	}
	if c := path.Clean(p); c == ".." || strings.HasPrefix(c, "../") {
		return fmt.Errorf("escapes the asset root")
	}
	return nil
}

// ParseAtlas decodes an atlas file and checks the frames fit the sheet.
func ParseAtlas(data []byte) (*Atlas, error) {
	var a Atlas
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, fmt.Errorf("assets: atlas is not valid json: %w", err)
	}
	if a.Image == "" {
		return nil, fmt.Errorf("assets: atlas names no image")
	}
	if a.Width <= 0 || a.Height <= 0 {
		return nil, fmt.Errorf("assets: atlas %s has size %dx%d", a.Image, a.Width, a.Height)
	}
	if len(a.Frames) == 0 {
		return nil, fmt.Errorf("assets: atlas %s has no frames", a.Image)
	}
	sheet := image.Rect(0, 0, a.Width, a.Height)
	for name, r := range a.Frames {
		if r.W <= 0 || r.H <= 0 {
			return nil, fmt.Errorf("assets: atlas %s frame %q has size %dx%d", a.Image, name, r.W, r.H)
		}
		if !r.R().In(sheet) {
			return nil, fmt.Errorf("assets: atlas %s frame %q at %v leaves the sheet", a.Image, name, r.R())
		}
	}
	return &a, nil
}
