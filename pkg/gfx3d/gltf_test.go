package gfx3d

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// quadGltf is a one-quad scene facing +Z, with UVs, a red base colour and
// KHR_materials_unlit. It is the smallest file that exercises every path the
// loader claims to support: buffer, bufferView with a stride-free layout,
// accessors, indices, material.
func quadGltf(alphaMode string) (jsonText string, bin []byte) {
	bin = make([]byte, 0, 92)
	pos := [][3]float32{{-1, -1, 0}, {1, -1, 0}, {1, 1, 0}, {-1, 1, 0}}
	for _, p := range pos {
		for _, v := range p {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
	}
	uv := [][2]float32{{0, 1}, {1, 1}, {1, 0}, {0, 0}}
	for _, u := range uv {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(u[0]))
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(u[1]))
	}
	for _, i := range []uint16{0, 1, 2, 0, 2, 3} {
		bin = binary.LittleEndian.AppendUint16(bin, i)
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []any{
			map[string]any{"nodes": []int{0}},
		},
		"nodes": []any{
			map[string]any{"name": "quad", "mesh": 0, "translation": []float64{0, 0, 0}},
		},
		"meshes": []any{
			map[string]any{
				"name": "quad",
				"primitives": []any{
					map[string]any{
						"attributes": map[string]any{"POSITION": 0, "TEXCOORD_0": 1},
						"indices":    2,
						"material":   0,
					},
				},
			},
		},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 4, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 4, "type": "VEC2"},
			map[string]any{"bufferView": 2, "componentType": 5123, "count": 6, "type": "SCALAR"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 48},
			map[string]any{"buffer": 0, "byteOffset": 48, "byteLength": 32},
			map[string]any{"buffer": 0, "byteOffset": 80, "byteLength": 12},
		},
		"buffers": []any{
			map[string]any{"byteLength": len(bin), "uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(bin)},
		},
		"materials": []any{
			map[string]any{
				"name":      "red",
				"alphaMode": alphaMode,
				"extensions": map[string]any{
					"KHR_materials_unlit": map[string]any{},
				},
				"pbrMetallicRoughness": map[string]any{
					"baseColorFactor": []float64{1, 0, 0, 1},
				},
			},
		},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return string(b), bin
}

// writeGltf and writeGlb put the same scene on disk in the two container forms a
// file can arrive in.
func writeGltf(t *testing.T, dir string) string {
	t.Helper()
	j, _ := quadGltf("OPAQUE")
	p := filepath.Join(dir, "quad.gltf")
	if err := os.WriteFile(p, []byte(j), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeGlb(t *testing.T, dir string) string {
	t.Helper()
	j, bin := quadGltf("OPAQUE")
	for len(j)%4 != 0 {
		j += " "
	}
	body := make([]byte, 0, 12+8+len(j)+8+len(bin))
	body = binary.LittleEndian.AppendUint32(body, 0x46546C67) // "glTF"
	body = binary.LittleEndian.AppendUint32(body, 2)
	totalAt := len(body)
	body = binary.LittleEndian.AppendUint32(body, 0) // patched below
	body = binary.LittleEndian.AppendUint32(body, uint32(len(j)))
	body = binary.LittleEndian.AppendUint32(body, 0x4E4F534A) // JSON
	body = append(body, j...)
	body = binary.LittleEndian.AppendUint32(body, uint32(len(bin)))
	body = binary.LittleEndian.AppendUint32(body, 0x004E4942) // BIN
	body = append(body, bin...)
	binary.LittleEndian.PutUint32(body[totalAt:], uint32(len(body)))

	p := filepath.Join(dir, "quad.glb")
	if err := os.WriteFile(p, body, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadGLTFBakesIntoEngineSpace(t *testing.T) {
	for _, tc := range []struct {
		name string
		path func(*testing.T, string) string
	}{
		{"gltf", writeGltf},
		{"glb", writeGlb},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, err := LoadGLTF(tc.path(t, t.TempDir()))
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			if len(a.Meshes) != 1 || len(a.Mats) != 1 {
				t.Fatalf("one quad is one mesh and one material, got %d and %d", len(a.Meshes), len(a.Mats))
			}
			m := a.Meshes[0]
			if m.TriCount() != 2 {
				t.Fatalf("a quad is two triangles, got %d", m.TriCount())
			}
			if len(m.UVs) != 4 {
				t.Fatalf("the UVs did not survive: %d", len(m.UVs))
			}
			// glTF is +Y up; the engine is +Y down. The file's bottom-left corner
			// (-1,-1) has to land at (-1,+1).
			if p := m.Positions[0]; p.X != -1 || p.Y != 1 {
				t.Fatalf("the Y axis was not flipped: %v", p)
			}
			min, max := m.Bounds()
			if min.X != -1 || max.X != 1 || math.Abs(min.Z) > 1e-6 || math.Abs(max.Z) > 1e-6 {
				t.Fatalf("X must survive and Z must stay flat, got %v..%v", min, max)
			}
			// The quad faced its own viewer at +Z; Orbit puts this engine's viewer
			// at -Z, so the mirrored quad has to face -Z to be visible from there.
			if n := m.FaceNormal(0); n.Z >= -0.5 {
				t.Fatalf("the quad must face the default camera at -Z, got normal %v", n)
			}
			mat := a.Mats[0]
			if mat.Color.R != 255 || mat.Color.G != 0 || mat.Color.A != 255 {
				t.Fatalf("baseColorFactor 1,0,0,1 must become opaque red, got %v", mat.Color)
			}
			if !mat.Unlit {
				t.Fatal("KHR_materials_unlit must set Unlit")
			}
			if mat.Blend != BlendOpaque {
				t.Fatalf("alphaMode OPAQUE must stay opaque, got blend %v", mat.Blend)
			}
		})
	}
}

func TestLoadGLTFUnlitQuadIsDrawable(t *testing.T) {
	a, err := LoadGLTF(writeGltf(t, t.TempDir()))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	dst := ebiten.NewImage(96, 96)
	w := New()
	a.AddTo(w, "quad")
	st := w.Draw(dst, image.Rect(0, 0, 96, 96), Orbit(V3(0, 0, 0), 0, 0.2, 6))
	if st.Drawn != 2 || st.Culled != 0 {
		t.Fatalf("the imported quad must be visible, got %d drawn %d culled", st.Drawn, st.Culled)
	}
	if st.Pixels == 0 {
		t.Fatal("the quad covered no pixels")
	}
}

func TestLoadGLTFSRGBAndAlphaMode(t *testing.T) {
	j, _ := quadGltf("BLEND")
	dir := t.TempDir()
	p := filepath.Join(dir, "glass.gltf")
	if err := os.WriteFile(p, []byte(j), 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := LoadGLTF(p)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if a.Mats[0].Blend != BlendAlpha {
		t.Fatalf("alphaMode BLEND must become BlendAlpha, got %v", a.Mats[0].Blend)
	}
	// 0.5 linear is not 128 sRGB: the transfer curve must be applied, or every
	// imported mid-grey is too dark.
	if got := linearToSRGB(0.5); math.Abs(got-0.7354) > 0.001 {
		t.Fatalf("linear 0.5 must map to sRGB 0.735, got %.4f", got)
	}
}
