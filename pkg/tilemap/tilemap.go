// Package tilemap loads Tiled maps and draws them through the engine's camera.
//
// Tiled is the map editor everyone already has, and .tmx is what it saves. Rather
// than invent a format, this package reads .tmx with go-tiled and converts it
// once into plain data: no pointers into the XML tree, no loader hidden inside a
// struct, nothing that makes a map expensive to copy or awkward to inspect in a
// debugger.
//
// Layering: this package imports pkg/core and Ebiten, and nothing else from the
// engine. Images are handed in by name, so a packed build, a directory checkout
// and a unit test all feed the renderer the same way.
package tilemap

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"

	"github.com/lafriks/go-tiled"
)

// Set is one tileset: a grid of tiles cut out of a single image.
type Set struct {
	// FirstGID is the smallest tile id that belongs to this set. Tile ids in a
	// map are global, so this is what turns one into (set, local id).
	FirstGID uint32
	Name     string
	// Image is the tileset image path as written in the .tmx, relative to the map.
	Image string
	// ImageW and ImageH are the pixel size of that image.
	ImageW, ImageH int
	// TileW and TileH are one tile's size in pixels.
	TileW, TileH int
	// Columns is how many tiles fit in one row of the image. Zero means the
	// tileset packs its tiles as individual images instead of a grid.
	Columns int
	// Spacing and Margin are the gaps Tiled allows between tiles.
	Spacing, Margin int
}

// Tile returns the pixel rectangle of a tile id inside this set's image, and
// whether the id is in range. Local ids start at zero.
func (s Set) Tile(gid uint32) (x, y, w, h int, ok bool) {
	if gid < s.FirstGID || s.Columns <= 0 {
		return 0, 0, 0, 0, false
	}
	local := int(gid - s.FirstGID)
	x = s.Margin + (local%s.Columns)*(s.TileW+s.Spacing)
	y = s.Margin + (local/s.Columns)*(s.TileH+s.Spacing)
	// Without this bound any id above FirstGID looks valid, and the renderer
	// happily draws a rectangle outside the image.
	if s.ImageH > 0 && y+s.TileH > s.ImageH {
		return 0, 0, 0, 0, false
	}
	if s.ImageW > 0 && x+s.TileW > s.ImageW {
		return 0, 0, 0, 0, false
	}
	return x, y, s.TileW, s.TileH, true
}

// Flip flags live in the top three bits of a tile id, which is why a map's raw
// data cannot be compared with a tile id directly.
const (
	FlipH uint32 = 0x80000000
	FlipV uint32 = 0x40000000
	FlipD uint32 = 0x20000000
)

// Mask strips the flip flags to leave the tile id.
const Mask uint32 = ^(FlipH | FlipV | FlipD)

// Layer is one tile layer, flattened row by row.
type Layer struct {
	Name    string
	Width   int
	Height  int
	Visible bool
	Opacity float64
	OffsetX float64
	OffsetY float64
	// GIDs holds one entry per cell, row-major, flags stripped. Zero is empty.
	GIDs []uint32
	// Flags holds the flip bits for the same cell.
	Flags []uint32
}

// Empty reports whether the cell is blank, which the renderer skips.
func (l *Layer) Empty(x, y int) bool {
	if x < 0 || y < 0 || x >= l.Width || y >= l.Height {
		return true
	}
	return l.GIDs[y*l.Width+x] == 0
}

// At returns the tile id and flip flags for a cell.
func (l *Layer) At(x, y int) (gid, flags uint32, ok bool) {
	if x < 0 || y < 0 || x >= l.Width || y >= l.Height {
		return 0, 0, false
	}
	i := y*l.Width + x
	return l.GIDs[i], l.Flags[i], l.GIDs[i] != 0
}

// Object is one rectangle, point, ellipse or tile from an object layer. Games use
// these for spawn points, colliders and triggers, so the plain geometry and the
// custom properties are what matters.
type Object struct {
	ID    int
	Name  string
	Class string
	X, Y  float64
	W, H  float64
	// GID is set for tile objects, which are objects painted with a tile.
	GID uint32
	// Properties is the object's custom properties as strings, which is how Tiled
	// stores per-object numbers and flags.
	Properties map[string]string
}

// ObjectGroup is one object layer.
type ObjectGroup struct {
	Name    string
	Objects []Object
}

// Map is a loaded .tmx, converted to plain data.
type Map struct {
	Width, Height int // in tiles
	TileW, TileH  int
	// Orientation is "orthogonal", "isometric", "staggered" or "hexagonal".
	Orientation string
	Sets        []Set
	Layers      []Layer
	Objects     []ObjectGroup
	Properties  map[string]string
}

// LoadTMX parses .tmx bytes. External tilesets (.tsx) cannot be resolved from
// bytes alone: they are separate files, so a map that references one needs
// LoadFile or LoadFS.
func LoadTMX(data []byte) (*Map, error) {
	// An empty base directory is right for a self-contained map: embedded
	// tilesets load, external references fail with a clear error from go-tiled.
	m, err := tiled.LoadReader("", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("tilemap: parse tmx: %w", err)
	}
	return convert(m)
}

// LoadFS parses a map from an fs.FS, resolving external tilesets relative to the
// map's own directory. This is the path a packed build takes: .pak already reads
// files into memory, so the whole map lives under one root.
func LoadFS(fsys fs.FS, name string) (*Map, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("tilemap: read %s: %w", name, err)
	}
	base := path.Dir(name)
	m, err := tiled.LoadReader(base, bytes.NewReader(data), tiled.WithFileSystem(fsys))
	if err != nil {
		return nil, fmt.Errorf("tilemap: parse %s: %w", name, err)
	}
	return convert(m)
}

// convert turns the XML-shaped go-tiled map into our own structures. It is the
// only place that knows go-tiled exists.
func convert(m *tiled.Map) (*Map, error) {
	out := &Map{
		Width:       m.Width,
		Height:      m.Height,
		TileW:       m.TileWidth,
		TileH:       m.TileHeight,
		Orientation: m.Orientation,
		Properties:  props(derefProps(m.Properties)),
	}

	for _, ts := range m.Tilesets {
		s := Set{
			FirstGID: ts.FirstGID,
			Name:     ts.Name,
			TileW:    ts.TileWidth,
			TileH:    ts.TileHeight,
			Columns:  ts.Columns,
			Spacing:  ts.Spacing,
			Margin:   ts.Margin,
		}
		if ts.Image != nil {
			s.Image = ts.Image.Source
			s.ImageW = ts.Image.Width
			s.ImageH = ts.Image.Height
		}
		if s.TileW == 0 || s.TileH == 0 {
			// A tileset that only has per-tile images has no grid; such a set is
			// loaded but cannot be drawn from one image, so say so once here
			// instead of dividing by zero later.
			return nil, fmt.Errorf("tilemap: tileset %q has no tile size", ts.Name)
		}
		out.Sets = append(out.Sets, s)
	}

	for _, l := range m.Layers {
		layer := Layer{
			Name:    l.Name,
			Visible: l.Visible,
			Opacity: float64(l.Opacity),
			OffsetX: l.OffsetX,
			OffsetY: l.OffsetY,
			Width:   m.Width,
			Height:  m.Height,
		}
		if layer.Opacity == 0 {
			// Tiled omits the attribute when it is 1; go-tiled leaves zero.
			layer.Opacity = 1
		}
		layer.GIDs = make([]uint32, len(l.Tiles))
		layer.Flags = make([]uint32, len(l.Tiles))
		for i, t := range l.Tiles {
			// go-tiled decodes a cell into (tileset, local id, flip flags), so the
			// global id every renderer wants has to be rebuilt here.
			if t == nil || t.Nil || t.Tileset == nil {
				continue
			}
			layer.GIDs[i] = t.Tileset.FirstGID + t.ID
			if t.HorizontalFlip {
				layer.Flags[i] |= FlipH
			}
			if t.VerticalFlip {
				layer.Flags[i] |= FlipV
			}
			if t.DiagonalFlip {
				layer.Flags[i] |= FlipD
			}
		}
		out.Layers = append(out.Layers, layer)
	}

	for _, g := range m.ObjectGroups {
		group := ObjectGroup{Name: g.Name}
		for _, o := range g.Objects {
			group.Objects = append(group.Objects, Object{
				ID:         int(o.ID),
				Name:       o.Name,
				Class:      o.Class,
				X:          o.X,
				Y:          o.Y,
				W:          o.Width,
				H:          o.Height,
				GID:        o.GID & Mask,
				Properties: props(o.Properties),
			})
		}
		out.Objects = append(out.Objects, group)
	}

	return out, nil
}

// derefProps hides go-tiled's pointer-versus-slice inconsistency: a map's
// properties are a pointer, things that own them use a slice. One adapter keeps
// the rest of the file honest.
func derefProps(p *tiled.Properties) tiled.Properties {
	if p == nil {
		return nil
	}
	return *p
}

// props flattens Tiled's typed property list into strings. A map file is
// authored data, not a schema, so keeping the strings is enough and avoids a
// type switch on every read.
func props(list tiled.Properties) map[string]string {
	if len(list) == 0 {
		return nil
	}
	out := make(map[string]string, len(list))
	for _, v := range list {
		if v == nil {
			continue
		}
		out[v.Name] = fmt.Sprint(v.Value)
	}
	return out
}

// Set returns the tileset a tile id belongs to: the one with the largest
// FirstGID that is still at or below the id. A linear scan over two or three sets
// is faster than the sort a binary search would need, and it does not depend on
// the file listing its tilesets in ascending order.
func (m *Map) Set(gid uint32) (Set, bool) {
	best := -1
	for i := range m.Sets {
		if m.Sets[i].FirstGID <= gid && (best < 0 || m.Sets[i].FirstGID > m.Sets[best].FirstGID) {
			best = i
		}
	}
	if best < 0 || gid == 0 {
		return Set{}, false
	}
	return m.Sets[best], true
}

// LayerByName finds a tile layer by the name it has in Tiled.
func (m *Map) LayerByName(name string) (*Layer, bool) {
	for i := range m.Layers {
		if m.Layers[i].Name == name {
			return &m.Layers[i], true
		}
	}
	return nil, false
}

// ObjectsByName finds an object layer by name.
func (m *Map) ObjectsByName(name string) (*ObjectGroup, bool) {
	for i := range m.Objects {
		if m.Objects[i].Name == name {
			return &m.Objects[i], true
		}
	}
	return nil, false
}

// PixelWidth and PixelHeight are the map size in pixels, which is what a game
// needs for camera bounds.
func (m *Map) PixelWidth() int  { return m.Width * m.TileW }
func (m *Map) PixelHeight() int { return m.Height * m.TileH }
