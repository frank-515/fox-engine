// Command gltfmk writes the diorama's lantern as a .glb file.
//
// The engine can load glTF; the demo needs something to load. Rather than commit
// a binary nobody can regenerate, this program writes the asset from code, the
// same way atlasgen writes the atlas: the file in the repository is an output,
// and `make gltf` reproduces it byte for byte.
//
// Usage: go run ./internal/gltfmk [-out examples/diorama/assets/lantern.glb]
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	out := flag.String("out", "examples/diorama/assets/lantern.glb", "output .glb path")
	flag.Parse()

	asset, err := buildLantern()
	if err != nil {
		fmt.Fprintln(os.Stderr, "gltfmk:", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "gltfmk:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, asset, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "gltfmk:", err)
		os.Exit(1)
	}
	fmt.Printf("gltfmk: wrote %s (%d bytes)\n", *out, len(asset))
}

// buildLantern is a box with a paper-lattice texture, in glTF space (+Y up).
//
// It is deliberately a plain lit material: the diorama hangs a point light next
// to it, and an unlit material would prove nothing about the lighting path.
func buildLantern() ([]byte, error) {
	// 24 vertices so every face gets its own normal and its own UV square; a
	// shared 8-vertex cube would smear the lattice across the faces.
	type face struct {
		n [3]float32
		v [4][3]float32
	}
	const hx, hy, hz = 0.45, 0.6, 0.45
	faces := []face{
		{n: [3]float32{0, 0, 1}, v: [4][3]float32{{-hx, hy, hz}, {hx, hy, hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		{n: [3]float32{0, 0, -1}, v: [4][3]float32{{hx, hy, -hz}, {-hx, hy, -hz}, {-hx, -hy, -hz}, {hx, -hy, -hz}}},
		{n: [3]float32{1, 0, 0}, v: [4][3]float32{{hx, hy, hz}, {hx, hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}}},
		{n: [3]float32{-1, 0, 0}, v: [4][3]float32{{-hx, hy, -hz}, {-hx, hy, hz}, {-hx, -hy, hz}, {-hx, -hy, -hz}}},
		{n: [3]float32{0, 1, 0}, v: [4][3]float32{{-hx, hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: [3]float32{0, -1, 0}, v: [4][3]float32{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, -hy, -hz}, {-hx, -hy, -hz}}},
	}
	uvs := [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	var pos, nrm, uv []byte
	var idx []byte
	for fi, f := range faces {
		for i := 0; i < 4; i++ {
			for c := 0; c < 3; c++ {
				pos = binary.LittleEndian.AppendUint32(pos, f32bits(f.v[i][c]))
				nrm = binary.LittleEndian.AppendUint32(nrm, f32bits(f.n[c]))
			}
			uv = binary.LittleEndian.AppendUint32(uv, f32bits(uvs[i][0]))
			uv = binary.LittleEndian.AppendUint32(uv, f32bits(uvs[i][1]))
		}
		base := uint16(fi * 4)
		// Counter-clockwise seen from outside, which is what glTF calls a front
		// face and what makes the exported normals agree with the winding.
		for _, t := range [6]uint16{0, 3, 2, 0, 2, 1} {
			idx = binary.LittleEndian.AppendUint16(idx, base+t)
		}
	}

	// Buffer layout: positions, normals, uvs, indices, then the PNG.
	layout := []struct {
		name string
		data []byte
	}{{"pos", pos}, {"nrm", nrm}, {"uv", uv}, {"idx", idx}}

	var bin []byte
	offsets := map[string]int{}
	for _, l := range layout {
		offsets[l.name] = len(bin)
		bin = append(bin, l.data...)
		// Accessors must start on their component size; four is safe for all of
		// float32, uint16 and a PNG blob.
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
	}

	pngBytes, err := latticePNG()
	if err != nil {
		return nil, err
	}
	pngAt := len(bin)
	bin = append(bin, pngBytes...)
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0", "generator": "fox-engine gltfmk"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "lantern", "mesh": 0}},
		"meshes": []any{map[string]any{"name": "lantern", "primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2}, "indices": 3, "material": 0}}}},
		"accessors": []any{
			vec3Accessor(0, 24),
			vec3Accessor(1, 24),
			map[string]any{"bufferView": 2, "byteOffset": 0, "componentType": 5126, "count": 24, "type": "VEC2"},
			map[string]any{"bufferView": 3, "byteOffset": 0, "componentType": 5123, "count": 36, "type": "SCALAR"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": offsets["pos"], "byteLength": len(pos)},
			map[string]any{"buffer": 0, "byteOffset": offsets["nrm"], "byteLength": len(nrm)},
			map[string]any{"buffer": 0, "byteOffset": offsets["uv"], "byteLength": len(uv)},
			map[string]any{"buffer": 0, "byteOffset": offsets["idx"], "byteLength": len(idx)},
			map[string]any{"buffer": 0, "byteOffset": pngAt, "byteLength": len(pngBytes)},
		},
		"buffers": []any{map[string]any{"byteLength": len(bin)}},
		"materials": []any{map[string]any{
			"name":      "lattice",
			"alphaMode": "OPAQUE",
			"pbrMetallicRoughness": map[string]any{
				"baseColorFactor":  []float64{1, 0.92, 0.78, 1},
				"baseColorTexture": map[string]any{"index": 0},
			},
		}},
		"textures": []any{map[string]any{"source": 0}},
		"images":   []any{map[string]any{"bufferView": 4, "mimeType": "image/png"}},
	}

	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}

	out := make([]byte, 0, 12+8+len(jsonBytes)+8+len(bin))
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67) // "glTF"
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, 0) // patched below
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jsonBytes)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A) // "JSON"
	out = append(out, jsonBytes...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942) // "BIN\0"
	out = append(out, bin...)
	binary.LittleEndian.PutUint32(out[8:], uint32(len(out)))
	return out, nil
}

// vec3Accessor is a float3 accessor starting at the head of its view: the view
// already carries the offset into the buffer, and doubling it is the classic way
// to read a model off by a vertex.
func vec3Accessor(view, count int) map[string]any {
	return map[string]any{"bufferView": view, "componentType": 5126, "count": count, "type": "VEC3"}
}

func f32bits(f float32) uint32 { return math.Float32bits(f) }

// latticePNG is the lantern's paper panel: warm glass crossed by thin wooden
// slats, drawn rather than photographed so it commits as a few hundred bytes.
func latticePNG() ([]byte, error) {
	const n = 16
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			c := color.RGBA{R: 246, G: 206, B: 138, A: 255}
			if x == 0 || y == 0 || x == n/2 || y == n/2 {
				c = color.RGBA{R: 92, G: 58, B: 32, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
