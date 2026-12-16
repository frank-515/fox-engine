package tilemap

import (
	"testing"

	"github.com/frank-515/fox-engine/pkg/core"
)

// testTMX is a four-by-two map with an embedded tileset, one tile layer, one
// object layer and a flipped tile, which is enough to cover every branch of the
// conversion.
const testTMX = `<?xml version="1.0" encoding="UTF-8"?>
<map version="1.0" tiledversion="1.10.2" orientation="orthogonal" renderorder="right-down" width="4" height="2" tilewidth="8" tileheight="8" nextlayerid="3" nextobjectid="2">
 <properties>
  <property name="theme" value="night"/>
  <property name="gravity" type="float" value="900"/>
 </properties>
 <tileset firstgid="1" name="ground" tilewidth="8" tileheight="8" tilecount="4" columns="2">
  <image source="tiles.png" width="16" height="16"/>
 </tileset>
 <layer id="1" name="ground" width="4" height="2">
  <data encoding="csv">
1,2,0,0,
3,4,3221225473,0
</data>
 </layer>
 <objectgroup id="2" name="spawn">
  <object id="1" name="player" type="actor" x="8" y="16" width="8" height="8">
   <properties>
    <property name="hp" type="int" value="5"/>
   </properties>
  </object>
 </objectgroup>
</map>`

func loadTest(t *testing.T) *Map {
	t.Helper()
	m, err := LoadTMX([]byte(testTMX))
	if err != nil {
		t.Fatalf("LoadTMX: %v", err)
	}
	return m
}

func TestLoadMapGeometry(t *testing.T) {
	m := loadTest(t)
	if m.Width != 4 || m.Height != 2 {
		t.Errorf("size = %dx%d, want 4x2", m.Width, m.Height)
	}
	if m.TileW != 8 || m.TileH != 8 {
		t.Errorf("tile size = %dx%d, want 8x8", m.TileW, m.TileH)
	}
	if m.Orientation != "orthogonal" {
		t.Errorf("orientation = %q", m.Orientation)
	}
	if got := m.PixelWidth(); got != 32 {
		t.Errorf("pixel width = %d, want 32", got)
	}
	if got := m.PixelHeight(); got != 16 {
		t.Errorf("pixel height = %d, want 16", got)
	}
	if m.Properties["theme"] != "night" || m.Properties["gravity"] != "900" {
		t.Errorf("properties = %v", m.Properties)
	}
}

func TestLoadTileset(t *testing.T) {
	m := loadTest(t)
	if len(m.Sets) != 1 {
		t.Fatalf("sets = %d, want 1", len(m.Sets))
	}
	s := m.Sets[0]
	if s.FirstGID != 1 || s.Name != "ground" || s.Columns != 2 {
		t.Errorf("set = %+v", s)
	}
	if s.Image != "tiles.png" || s.ImageW != 16 || s.ImageH != 16 {
		t.Errorf("image = %q %dx%d", s.Image, s.ImageW, s.ImageH)
	}

	// Local ids 0..3 walk the 2x2 grid left to right, top to bottom.
	cases := []struct{ gid, x, y int }{{1, 0, 0}, {2, 8, 0}, {3, 0, 8}, {4, 8, 8}}
	for _, c := range cases {
		x, y, w, h, ok := s.Tile(uint32(c.gid))
		if !ok || x != c.x || y != c.y || w != 8 || h != 8 {
			t.Errorf("tile %d = (%d,%d) %dx%d ok=%v, want (%d,%d) 8x8", c.gid, x, y, w, h, ok, c.x, c.y)
		}
	}
	if _, _, _, _, ok := s.Tile(99); ok {
		t.Error("tile 99 resolved inside a set that ends at 4")
	}
}

func TestLoadLayerDataAndFlags(t *testing.T) {
	m := loadTest(t)
	l, ok := m.LayerByName("ground")
	if !ok {
		t.Fatal("no layer named ground")
	}
	if len(l.GIDs) != 8 || l.Width != 4 || l.Height != 2 {
		t.Fatalf("layer = %dx%d with %d cells", l.Width, l.Height, len(l.GIDs))
	}
	want := []uint32{1, 2, 0, 0, 3, 4, 1, 0}
	for i, w := range want {
		if l.GIDs[i] != w {
			t.Errorf("cell %d = %d, want %d", i, l.GIDs[i], w)
		}
	}
	if l.Opacity != 1 {
		t.Errorf("opacity = %v, want 1 when the attribute is absent", l.Opacity)
	}
	if !l.Visible {
		t.Error("layer should default to visible")
	}
	// Cell 6 was authored as 3221225473: horizontal plus vertical flip.
	if l.Flags[6] != FlipH|FlipV {
		t.Errorf("flags for cell 6 = %#x, want %#x", l.Flags[6], FlipH|FlipV)
	}
	if l.Empty(0, 0) || !l.Empty(2, 0) || !l.Empty(9, 9) {
		t.Error("Empty is wrong for filled, blank and out-of-range cells")
	}
	if _, _, ok := l.At(0, 5); ok {
		t.Error("At accepted an out-of-range row")
	}
}

func TestLoadObjects(t *testing.T) {
	m := loadTest(t)
	g, ok := m.ObjectsByName("spawn")
	if !ok {
		t.Fatal("no object group named spawn")
	}
	if len(g.Objects) != 1 {
		t.Fatalf("objects = %d, want 1", len(g.Objects))
	}
	o := g.Objects[0]
	if o.Name != "player" || o.Class != "actor" {
		t.Errorf("object = %+v", o)
	}
	if o.X != 8 || o.Y != 16 || o.W != 8 || o.H != 8 {
		t.Errorf("object geometry = %v,%v %vx%v", o.X, o.Y, o.W, o.H)
	}
	if o.Properties["hp"] != "5" {
		t.Errorf("object properties = %v", o.Properties)
	}
}

func TestSetLookupPrefersHighestFirstGID(t *testing.T) {
	m := &Map{Sets: []Set{{FirstGID: 1}, {FirstGID: 100}, {FirstGID: 50}}}
	if s, ok := m.Set(120); !ok || s.FirstGID != 100 {
		t.Errorf("Set(120) = %+v ok=%v, want first gid 100", s, ok)
	}
	if s, ok := m.Set(60); !ok || s.FirstGID != 50 {
		t.Errorf("Set(60) = %+v ok=%v, want first gid 50", s, ok)
	}
	if _, ok := m.Set(0); ok {
		t.Error("Set(0) matched the first set, but zero is empty")
	}
}

func TestLayerRangeCulls(t *testing.T) {
	m := &Map{Width: 100, Height: 100, TileW: 16, TileH: 16, Layers: []Layer{
		{Name: "ground", Width: 100, Height: 100, Visible: true, Opacity: 1},
	}}
	r := NewRenderer(m)

	// A 480x270 view at the origin touches 31x18 tiles plus the partial edge.
	x0, y0, x1, y1 := r.LayerRange(&m.Layers[0], View{W: 480, H: 270, Zoom: 1})
	if x0 != 0 || y0 != 0 {
		t.Errorf("origin = (%d,%d), want (0,0)", x0, y0)
	}
	if x1 < 30 || y1 < 17 {
		t.Errorf("visible range = %dx%d, too small for 480x270", x1-x0, y1-y0)
	}

	// Scrolled far right, the left edge is culled but never past the map.
	x0, _, x1, _ = r.LayerRange(&m.Layers[0], View{X: 1000, W: 480, H: 270, Zoom: 1})
	if x0 != 62 {
		t.Errorf("x0 at world 1000 = %d, want 62", x0)
	}
	if x1 > 100 {
		t.Errorf("x1 = %d ran past the map width", x1)
	}

	// A view entirely outside the map produces an empty range, not a negative one.
	x0, y0, x1, y1 = r.LayerRange(&m.Layers[0], View{X: -9000, Y: -9000, W: 100, H: 100, Zoom: 1})
	if x0 != 0 || y0 != 0 || x1 < 0 || y1 < 0 {
		t.Errorf("off-map range = %d,%d..%d,%d", x0, y0, x1, y1)
	}
}

func TestLoadRejectsBrokenInput(t *testing.T) {
	if _, err := LoadTMX([]byte("not a map")); err == nil {
		t.Error("garbage parsed as a map")
	}
}

func TestViewFrom(t *testing.T) {
	v := ViewFrom(coreRect(10, 20, 100, 50), 2)
	if v.X != 10 || v.Y != 20 || v.W != 100 || v.H != 50 || v.Zoom != 2 {
		t.Errorf("view = %+v", v)
	}
}

// coreRect builds a core.Rect, kept at the bottom so the import list above stays
// about the package under test.
func coreRect(x, y, w, h float64) core.Rect {
	return core.Rect{X: x, Y: y, W: w, H: h}
}
