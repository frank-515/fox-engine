package gfx3d

// glTF loading: the format a real model comes in.
//
// OBJ was enough while every prop was a box built by primitives.go. It carries
// no material, no hierarchy and no units, so "import a character" meant remaking
// it. glTF 2.0 is what Blender exports, what the web uses, and what a browser
// tool can produce without a plugin — so this loader reads it.
//
// What is deliberately not here:
//
//   - Animation and skins. A prop in this engine is one baked mesh; playback
//     needs a skeleton-aware vertex stage that does not exist yet, and half a
//     skeleton is worse than none. The bind pose is what loads.
//   - Punctual lights, cameras and morph targets: the world already has lights
//     (PointLight) and one camera per Draw, so importing them would create a
//     second, competing scene description.
//   - Sampler state. The renderer samples nearest/repeat, period. A file that
//     asks for linear + clamp gets what every other prop gets, and the difference
//     is invisible at 480x270.
//
// Everything the file does carry is kept: the node hierarchy is baked into the
// vertices (this engine has no node tree by design), base colour, base colour
// texture, alpha mode and KHR_materials_unlit all land on Material.

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Asset is a glTF scene resolved into this engine's terms: one mesh and one
// material per primitive, already in scene space and already in engine space
// (+Y down). Adding it to a World is a loop, not a node tree.
type Asset struct {
	Meshes []*Mesh
	Mats   []Material
}

// AddTo puts every primitive into the world as an object named prefix or
// prefix/N, and returns the objects so the caller can move them.
func (a *Asset) AddTo(w *World, prefix string) []*Object {
	out := make([]*Object, 0, len(a.Meshes))
	for i := range a.Meshes {
		name := prefix
		if len(a.Meshes) > 1 {
			name = fmt.Sprintf("%s/%d", prefix, i)
		}
		out = append(out, w.Add(&Object{Name: name, Mesh: a.Meshes[i], Mat: a.Mats[i]}))
	}
	return out
}

// LoadGLTF reads a .gltf (JSON, with .bin and image files next to it) or a .glb
// (one binary blob) file.
func LoadGLTF(path string) (*Asset, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("gfx3d: gltf: %w", err)
	}
	var bin []byte
	jsonBytes := raw
	if len(raw) >= 12 && string(raw[0:4]) == "glTF" {
		jsonBytes, bin, err = splitGLB(raw)
		if err != nil {
			return nil, err
		}
	}
	var doc gltfDoc
	dec := json.NewDecoder(bytes.NewReader(jsonBytes))
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("gfx3d: gltf %s: %w", filepath.Base(path), err)
	}
	return doc.build(filepath.Dir(path), bin)
}

// splitGLB cuts a .glb into its JSON chunk and its binary chunk.
func splitGLB(raw []byte) (jsonBytes, bin []byte, err error) {
	if len(raw) < 20 {
		return nil, nil, fmt.Errorf("gfx3d: glb: file is too short")
	}
	if v := binary.LittleEndian.Uint32(raw[4:8]); v != 2 {
		return nil, nil, fmt.Errorf("gfx3d: glb: version %d, only 2 is supported", v)
	}
	total := int(binary.LittleEndian.Uint32(raw[8:12]))
	if total > len(raw) {
		return nil, nil, fmt.Errorf("gfx3d: glb: header says %d bytes, file has %d", total, len(raw))
	}
	off := 12
	for off+8 <= total {
		n := int(binary.LittleEndian.Uint32(raw[off : off+4]))
		kind := binary.LittleEndian.Uint32(raw[off+4 : off+8])
		off += 8
		if off+n > len(raw) {
			return nil, nil, fmt.Errorf("gfx3d: glb: chunk runs past the end of the file")
		}
		switch kind {
		case 0x4E4F534A: // "JSON"
			jsonBytes = raw[off : off+n]
		case 0x004E4942: // "BIN\0"
			bin = raw[off : off+n]
		}
		off += n
		// Chunks are 4-byte aligned; the length already includes the padding.
	}
	if len(jsonBytes) == 0 {
		return nil, nil, fmt.Errorf("gfx3d: glb: no JSON chunk")
	}
	return jsonBytes, bin, nil
}

// gltfToEngine maps glTF (+Y up, +Z towards the viewer) onto this engine (+Y
// down, -Z towards the camera at yaw 0).
//
// RotX(pi) flips both Y and Z: up becomes down, and the front that faced the
// glTF viewer now faces the engine camera. It is a proper rotation (determinant
// +1), which is the whole point — a mirror would have flipped the sign of every
// cross product, so every triangle would have been wound the wrong way and
// back-face culling would have shown models inside out. Rotating costs nothing
// and needs no re-winding.
var gltfToEngine = RotX(math.Pi)

type gltfDoc struct {
	Asset struct {
		Version string `json:"version"`
	} `json:"asset"`
	Scene     int              `json:"scene"`
	Scenes    []gltfScene      `json:"scenes"`
	Nodes     []gltfNode       `json:"nodes"`
	Meshes    []gltfMesh       `json:"meshes"`
	Accessors []gltfAccessor   `json:"accessors"`
	Views     []gltfBufferView `json:"bufferViews"`
	Buffers   []gltfBuffer     `json:"buffers"`
	Materials []gltfMaterial   `json:"materials"`
	Textures  []gltfTexture    `json:"textures"`
	Images    []gltfImage      `json:"images"`
}

type gltfScene struct {
	Nodes []int `json:"nodes"`
}

type gltfNode struct {
	Name        string    `json:"name"`
	Mesh        *int      `json:"mesh"`
	Children    []int     `json:"children"`
	Matrix      []float64 `json:"matrix"`
	Translation []float64 `json:"translation"`
	Rotation    []float64 `json:"rotation"`
	Scale       []float64 `json:"scale"`
}

type gltfMesh struct {
	Name       string          `json:"name"`
	Primitives []gltfPrimitive `json:"primitives"`
}

type gltfPrimitive struct {
	Attributes map[string]int `json:"attributes"`
	Indices    *int           `json:"indices"`
	Material   *int           `json:"material"`
	Mode       *int           `json:"mode"`
}

type gltfAccessor struct {
	BufferView    *int      `json:"bufferView"`
	ByteOffset    int       `json:"byteOffset"`
	ComponentType int       `json:"componentType"`
	Count         int       `json:"count"`
	Type          string    `json:"type"`
	Normalized    bool      `json:"normalized"`
	Sparse        *struct{} `json:"sparse"`
}

type gltfBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type gltfBuffer struct {
	ByteLength int    `json:"byteLength"`
	URI        string `json:"uri"`
}

type gltfMaterial struct {
	Name       string   `json:"name"`
	AlphaMode  string   `json:"alphaMode"`
	AlphaCTOff *float64 `json:"alphaCutoff"`
	DoubleSide bool     `json:"doubleSide"`
	PBR        struct {
		BaseColorFactor  []float64 `json:"baseColorFactor"`
		BaseColorTexture *struct {
			Index int `json:"index"`
		} `json:"baseColorTexture"`
	} `json:"pbrMetallicRoughness"`
	Extensions map[string]json.RawMessage `json:"extensions"`
}

type gltfTexture struct {
	Source *int `json:"source"`
}

type gltfImage struct {
	URI        string `json:"uri"`
	BufferView *int   `json:"bufferView"`
	MimeType   string `json:"mimeType"`
}

// build resolves the document into assets. It returns an error instead of a
// partial scene: a file that fails halfway loaded is a file whose holes are
// invisible until the prop is on screen.
func (d *gltfDoc) build(dir string, bin []byte) (*Asset, error) {
	if d.Asset.Version != "" && !strings.HasPrefix(d.Asset.Version, "2.") {
		return nil, fmt.Errorf("gfx3d: gltf: version %q, only 2.x is supported", d.Asset.Version)
	}
	roots := d.roots()
	if len(roots) == 0 {
		return nil, fmt.Errorf("gfx3d: gltf: no scene and no nodes")
	}

	a := &Asset{}
	texCache := map[int]*Texture{}
	rootsOK := false
	for _, n := range roots {
		if err := d.walk(n, Identity(), dir, bin, a, texCache); err != nil {
			return nil, err
		}
		rootsOK = true
	}
	if !rootsOK || len(a.Meshes) == 0 {
		return nil, fmt.Errorf("gfx3d: gltf: no triangle geometry")
	}
	return a, nil
}

// roots is the scene's node list, or every node when the file has no scene.
func (d *gltfDoc) roots() []int {
	if d.Scene >= 0 && d.Scene < len(d.Scenes) && len(d.Scenes[d.Scene].Nodes) > 0 {
		return d.Scenes[d.Scene].Nodes
	}
	if len(d.Scenes) > 0 && len(d.Scenes[0].Nodes) > 0 {
		return d.Scenes[0].Nodes
	}
	child := make(map[int]bool)
	for _, n := range d.Nodes {
		for _, c := range n.Children {
			child[c] = true
		}
	}
	out := make([]int, 0, len(d.Nodes))
	for i := range d.Nodes {
		if !child[i] {
			out = append(out, i)
		}
	}
	return out
}

// walk bakes one node and its children into the asset.
func (d *gltfDoc) walk(i int, parent Mat4, dir string, bin []byte, a *Asset, texCache map[int]*Texture) error {
	if i < 0 || i >= len(d.Nodes) {
		return fmt.Errorf("gfx3d: gltf: node %d does not exist", i)
	}
	n := &d.Nodes[i]
	local := localMatrix(n)
	world := Mul(parent, local)

	if n.Mesh != nil {
		if *n.Mesh < 0 || *n.Mesh >= len(d.Meshes) {
			return fmt.Errorf("gfx3d: gltf: node %q points at mesh %d, which does not exist", n.Name, *n.Mesh)
		}
		m := &d.Meshes[*n.Mesh]
		for pi, p := range m.Primitives {
			if p.Mode != nil && *p.Mode != 4 {
				// 4 is TRIANGLES. Puntos and strips are skipped loudly: silently
				// dropping them is how a model loses half its surface.
				return fmt.Errorf("gfx3d: gltf: mesh %q primitive %d: mode %d is not triangles", nameOr(m.Name, *n.Mesh), pi, *p.Mode)
			}
			mesh, err := d.primitiveMesh(&p, dir, bin)
			if err != nil {
				return fmt.Errorf("gfx3d: gltf: mesh %q primitive %d: %w", nameOr(m.Name, *n.Mesh), pi, err)
			}
			mesh = mesh.Baked(Mul(gltfToEngine, world))
			mat, err := d.material(p.Material, dir, bin, texCache)
			if err != nil {
				return err
			}
			a.Meshes = append(a.Meshes, mesh)
			a.Mats = append(a.Mats, mat)
		}
	}
	for _, c := range n.Children {
		if err := d.walk(c, world, dir, bin, a, texCache); err != nil {
			return err
		}
	}
	return nil
}

func nameOr(s string, i int) string {
	if s != "" {
		return s
	}
	return fmt.Sprintf("#%d", i)
}

// localMatrix is the node's transform, from either the explicit matrix or the
// TRS fields glTF allows an exporter to use instead.
func localMatrix(n *gltfNode) Mat4 {
	if len(n.Matrix) == 16 {
		var m Mat4
		// glTF matrices are column-major; Mat4 here is row-major.
		for c := 0; c < 4; c++ {
			for r := 0; r < 4; r++ {
				m[r*4+c] = n.Matrix[c*4+r]
			}
		}
		return m
	}
	t := V3(at(n.Translation, 0), at(n.Translation, 1), at(n.Translation, 2))
	s := V3(1, 1, 1)
	if len(n.Scale) == 3 {
		s = V3(n.Scale[0], n.Scale[1], n.Scale[2])
	}
	m := Mul(Translate(t.X, t.Y, t.Z), quatMatrix(n.Rotation))
	return Mul(m, Scale(s.X, s.Y, s.Z))
}

func at(v []float64, i int) float64 {
	if i < len(v) {
		return v[i]
	}
	return 0
}

// quatMatrix turns a glTF quaternion (x, y, z, w) into a rotation matrix.
func quatMatrix(q []float64) Mat4 {
	if len(q) != 4 {
		return Identity()
	}
	x, y, z, w := q[0], q[1], q[2], q[3]
	return Mat4{
		1 - 2*(y*y+z*z), 2 * (x*y - z*w), 2 * (x*z + y*w), 0,
		2 * (x*y + z*w), 1 - 2*(x*x+z*z), 2 * (y*z - x*w), 0,
		2 * (x*z - y*w), 2 * (y*z + x*w), 1 - 2*(x*x+y*y), 0,
		0, 0, 0, 1,
	}
}

// primitiveMesh turns one primitive's accessors into a Mesh in file space.
func (d *gltfDoc) primitiveMesh(p *gltfPrimitive, dir string, bin []byte) (*Mesh, error) {
	posIx, ok := p.Attributes["POSITION"]
	if !ok {
		return nil, fmt.Errorf("no POSITION attribute")
	}
	pos, n, err := d.readVec3(posIx, dir, bin)
	if err != nil {
		return nil, fmt.Errorf("POSITION: %w", err)
	}
	m := &Mesh{Positions: pos}
	if ix, ok := p.Attributes["NORMAL"]; ok {
		ns, _, err := d.readVec3(ix, dir, bin)
		if err != nil {
			return nil, fmt.Errorf("NORMAL: %w", err)
		}
		if len(ns) == len(m.Positions) {
			m.Normals = ns
		}
	}
	if ix, ok := p.Attributes["TEXCOORD_0"]; ok {
		uvs, _, err := d.readVec2(ix, dir, bin)
		if err != nil {
			return nil, fmt.Errorf("TEXCOORD_0: %w", err)
		}
		if len(uvs) == len(m.Positions) {
			m.UVs = uvs
		}
	}
	if p.Indices != nil {
		idx, err := d.readIndices(*p.Indices, dir, bin)
		if err != nil {
			return nil, fmt.Errorf("indices: %w", err)
		}
		m.Indices = idx
	} else {
		if n%3 != 0 {
			return nil, fmt.Errorf("%d vertices without indices is not a triangle list", n)
		}
		m.Indices = make([]uint32, n)
		for i := range m.Indices {
			m.Indices[i] = uint32(i)
		}
	}
	if len(m.Indices)%3 != 0 {
		return nil, fmt.Errorf("%d indices is not a triangle list", len(m.Indices))
	}
	for _, i := range m.Indices {
		if int(i) >= len(m.Positions) {
			return nil, fmt.Errorf("index %d is past the %d vertices", i, len(m.Positions))
		}
	}
	return m, nil
}

// material resolves a glTF material into the engine's one-material-type model.
func (d *gltfDoc) material(ix *int, dir string, bin []byte, cache map[int]*Texture) (Material, error) {
	mat := Material{}
	if ix == nil || *ix < 0 || *ix >= len(d.Materials) {
		return mat, nil
	}
	g := &d.Materials[*ix]
	f := g.PBR.BaseColorFactor
	if len(f) == 4 {
		// glTF base colours are linear; the canvas is sRGB. Converting here is
		// what stops every imported model from looking washed out.
		mat.Color = srgbRGBA(f[0], f[1], f[2], f[3])
	}
	if t := g.PBR.BaseColorTexture; t != nil {
		tex, err := d.texture(t.Index, dir, bin, cache)
		if err != nil {
			return Material{}, err
		}
		mat.Texture = tex
	}
	switch g.AlphaMode {
	case "BLEND":
		mat.Blend = BlendAlpha
	case "MASK", "", "OPAQUE":
		mat.Blend = BlendOpaque
	}
	if _, ok := g.Extensions["KHR_materials_unlit"]; ok {
		mat.Unlit = true
	}
	mat.DoubleSided = g.DoubleSide
	return mat, nil
}

// texture loads and caches an image, since several materials share one.
func (d *gltfDoc) texture(ix int, dir string, bin []byte, cache map[int]*Texture) (*Texture, error) {
	if t, ok := cache[ix]; ok {
		return t, nil
	}
	if ix < 0 || ix >= len(d.Textures) {
		return nil, fmt.Errorf("gfx3d: gltf: texture %d does not exist", ix)
	}
	src := d.Textures[ix].Source
	if src == nil {
		return nil, fmt.Errorf("gfx3d: gltf: texture %d has no image source", ix)
	}
	if *src < 0 || *src >= len(d.Images) {
		return nil, fmt.Errorf("gfx3d: gltf: image %d does not exist", *src)
	}
	img := &d.Images[*src]
	raw, err := d.imageBytes(img, dir, bin)
	if err != nil {
		return nil, err
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("gfx3d: gltf: image: %w", err)
	}
	t := TextureFromImage(decoded)
	cache[ix] = t
	return t, nil
}

// imageBytes is the image payload: a data URI, a file next to the .gltf, or a
// slice of the .glb's binary chunk.
func (d *gltfDoc) imageBytes(img *gltfImage, dir string, bin []byte) ([]byte, error) {
	if img.BufferView != nil {
		return d.viewBytes(*img.BufferView, dir, bin)
	}
	return readURI(img.URI, dir, bin)
}

func readURI(uri, dir string, _ []byte) ([]byte, error) {
	if uri == "" {
		return nil, fmt.Errorf("gfx3d: gltf: empty uri")
	}
	if strings.HasPrefix(uri, "data:") {
		i := strings.Index(uri, "base64,")
		if i < 0 {
			return nil, fmt.Errorf("gfx3d: gltf: data uri is not base64")
		}
		return base64.StdEncoding.DecodeString(uri[i+len("base64,"):])
	}
	return os.ReadFile(filepath.Join(dir, filepath.FromSlash(uri)))
}

// viewBytes returns a bufferView's slice of its buffer.
func (d *gltfDoc) viewBytes(i int, dir string, bin []byte) ([]byte, error) {
	if i < 0 || i >= len(d.Views) {
		return nil, fmt.Errorf("gfx3d: gltf: bufferView %d does not exist", i)
	}
	v := &d.Views[i]
	if v.Buffer < 0 || v.Buffer >= len(d.Buffers) {
		return nil, fmt.Errorf("gfx3d: gltf: buffer %d does not exist", v.Buffer)
	}
	var data []byte
	if v.Buffer == 0 && len(bin) > 0 && d.Buffers[0].URI == "" {
		// The .glb binary chunk. A .glb may still name an external .bin as buffer
		// 0, in which case the URI wins.
		data = bin
	} else {
		b, err := readURI(d.Buffers[v.Buffer].URI, dir, bin)
		if err != nil {
			return nil, fmt.Errorf("gfx3d: gltf: buffer %d: %w", v.Buffer, err)
		}
		data = b
	}
	if v.ByteOffset+v.ByteLength > len(data) {
		return nil, fmt.Errorf("gfx3d: gltf: bufferView %d runs past its buffer", i)
	}
	return data[v.ByteOffset : v.ByteOffset+v.ByteLength], nil
}

// readVec3 returns the accessor as positions.
func (d *gltfDoc) readVec3(ix int, dir string, bin []byte) ([]Vec3, int, error) {
	f, n, err := d.readFloats(ix, 3, dir, bin)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Vec3, n)
	for i := 0; i < n; i++ {
		out[i] = V3(f[i*3], f[i*3+1], f[i*3+2])
	}
	return out, n, nil
}

// readVec2 returns the accessor as texture coordinates.
func (d *gltfDoc) readVec2(ix int, dir string, bin []byte) ([]Vec2, int, error) {
	f, n, err := d.readFloats(ix, 2, dir, bin)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Vec2, n)
	for i := 0; i < n; i++ {
		out[i] = V2(f[i*2], f[i*2+1])
	}
	return out, n, nil
}

// readFloats reads a float accessor of `stride` components per element.
//
// Only the component types a mesh uses are accepted: float for positions and
// UVs, and the integer types for indices. Normalised integers in a POSITION
// accessor are legal glTF but almost never exported, and guessing them wrong
// would put a model in the wrong place rather than fail.
func (d *gltfDoc) readFloats(ix, stride int, dir string, bin []byte) ([]float64, int, error) {
	if ix < 0 || ix >= len(d.Accessors) {
		return nil, 0, fmt.Errorf("accessor %d does not exist", ix)
	}
	a := &d.Accessors[ix]
	if a.Sparse != nil {
		return nil, 0, fmt.Errorf("sparse accessors are not supported")
	}
	if a.ComponentType != 5126 {
		return nil, 0, fmt.Errorf("componentType %d is not float", a.ComponentType)
	}
	if a.BufferView == nil {
		return nil, 0, fmt.Errorf("accessor %d has no bufferView", ix)
	}
	raw, err := d.viewBytes(*a.BufferView, dir, bin)
	if err != nil {
		return nil, 0, err
	}
	size := stride * 4
	if size == 0 || a.ByteOffset+size*a.Count > len(raw) {
		return nil, 0, fmt.Errorf("accessor %d: %d elements of %d bytes do not fit", ix, a.Count, size)
	}
	strideBytes := d.Views[*a.BufferView].ByteStride
	if strideBytes == 0 {
		strideBytes = size
	}
	out := make([]float64, a.Count*stride)
	for i := 0; i < a.Count; i++ {
		base := a.ByteOffset + i*strideBytes
		for c := 0; c < stride; c++ {
			bits := binary.LittleEndian.Uint32(raw[base+c*4:])
			out[i*stride+c] = float64(math.Float32frombits(bits))
		}
	}
	return out, a.Count, nil
}

// readIndices reads an index accessor of ubyte, ushort or uint.
func (d *gltfDoc) readIndices(ix int, dir string, bin []byte) ([]uint32, error) {
	if ix < 0 || ix >= len(d.Accessors) {
		return nil, fmt.Errorf("accessor %d does not exist", ix)
	}
	a := &d.Accessors[ix]
	if a.Sparse != nil {
		return nil, fmt.Errorf("sparse accessors are not supported")
	}
	if a.BufferView == nil {
		return nil, fmt.Errorf("accessor %d has no bufferView", ix)
	}
	raw, err := d.viewBytes(*a.BufferView, dir, bin)
	if err != nil {
		return nil, err
	}
	var width int
	switch a.ComponentType {
	case 5121:
		width = 1
	case 5123:
		width = 2
	case 5125:
		width = 4
	default:
		return nil, fmt.Errorf("componentType %d is not an index type", a.ComponentType)
	}
	if a.ByteOffset+a.Count*width > len(raw) {
		return nil, fmt.Errorf("accessor %d: indices run past the buffer", ix)
	}
	out := make([]uint32, a.Count)
	for i := range out {
		base := a.ByteOffset + i*width
		switch width {
		case 1:
			out[i] = uint32(raw[base])
		case 2:
			out[i] = uint32(binary.LittleEndian.Uint16(raw[base:]))
		case 4:
			out[i] = binary.LittleEndian.Uint32(raw[base:])
		}
	}
	return out, nil
}

// srgbRGBA converts a linear glTF colour to the 8-bit sRGB the canvas expects.
func srgbRGBA(r, g, b, a float64) color.RGBA {
	return color.RGBA{
		R: uint8(linearToSRGB(r)*255 + 0.5),
		G: uint8(linearToSRGB(g)*255 + 0.5),
		B: uint8(linearToSRGB(b)*255 + 0.5),
		A: uint8(clamp01(a)*255 + 0.5),
	}
}

// linearToSRGB is the sRGB transfer function, not a gamma 2.2 approximation: the
// two differ by up to three levels in the shadows, which is visible on a dark
// set like the diorama.
func linearToSRGB(v float64) float64 {
	v = clamp01(v)
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}
