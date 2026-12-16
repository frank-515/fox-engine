package gfx3d

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// LoadOBJ reads a Wavefront OBJ file into a mesh.
//
// The subset is the one a low-poly prop actually uses: positions, texture
// coordinates, normals and polygonal faces, triangulated as a fan. Materials,
// smoothing groups and groups are parsed and ignored — a prop gets its texture
// from the Material that wraps it, which keeps the loader from growing a second
// material system next to the one the renderer already has.
func LoadOBJ(path string) (*Mesh, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("gfx3d: obj: %w", err)
	}
	defer f.Close()
	return ReadOBJ(f)
}

// ReadOBJ parses an OBJ stream.
func ReadOBJ(r io.Reader) (*Mesh, error) {
	var (
		positions []Vec3
		uvs       []Vec2
		normals   []Vec3

		m      = &Mesh{}
		key2ix = map[[3]int]uint32{}
		sc     = bufio.NewScanner(r)
	)
	// A whole prop fits in the default 64 KB token, but a long vertex line on a
	// dense mesh does not; the buffer is cheap and removes a class of "my model
	// will not load".
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		// A comment may follow data on the same line; exporters do it and it
		// would otherwise become a field named "#".
		if i := strings.IndexByte(text, '#'); i >= 0 {
			text = strings.TrimSpace(text[:i])
		}
		if text == "" {
			continue
		}
		fields := strings.Fields(text)
		switch fields[0] {
		case "v":
			if len(fields) < 4 {
				return nil, fmt.Errorf("gfx3d: obj line %d: v needs three numbers", line)
			}
			x, err1 := strconv.ParseFloat(fields[1], 64)
			y, err2 := strconv.ParseFloat(fields[2], 64)
			z, err3 := strconv.ParseFloat(fields[3], 64)
			if err1 != nil || err2 != nil || err3 != nil {
				return nil, fmt.Errorf("gfx3d: obj line %d: bad vertex", line)
			}
			positions = append(positions, V3(x, y, z))

		case "vt":
			u, v := 0.0, 0.0
			var err error
			if len(fields) > 1 {
				u, err = strconv.ParseFloat(fields[1], 64)
				if err != nil {
					return nil, fmt.Errorf("gfx3d: obj line %d: bad texture coordinate", line)
				}
			}
			if len(fields) > 2 {
				v, err = strconv.ParseFloat(fields[2], 64)
				if err != nil {
					return nil, fmt.Errorf("gfx3d: obj line %d: bad texture coordinate", line)
				}
			}
			// OBJ's V axis points up; this engine's canvas points down. Flipping
			// here is what makes a texture come out the way its author drew it.
			uvs = append(uvs, V2(u, 1-v))

		case "vn":
			if len(fields) < 4 {
				return nil, fmt.Errorf("gfx3d: obj line %d: vn needs three numbers", line)
			}
			x, _ := strconv.ParseFloat(fields[1], 64)
			y, _ := strconv.ParseFloat(fields[2], 64)
			z, _ := strconv.ParseFloat(fields[3], 64)
			normals = append(normals, V3(x, y, z))

		case "f":
			if len(fields) < 4 {
				return nil, fmt.Errorf("gfx3d: obj line %d: f needs at least three vertices", line)
			}
			corners := make([]uint32, 0, len(fields)-1)
			for _, f := range fields[1:] {
				vi, ti, ni, err := parseOBJCorner(f, len(positions), len(uvs), len(normals))
				if err != nil {
					return nil, fmt.Errorf("gfx3d: obj line %d: %w", line, err)
				}
				key := [3]int{vi, ti, ni}
				ix, ok := key2ix[key]
				if !ok {
					ix = uint32(len(m.Positions))
					key2ix[key] = ix
					m.Positions = append(m.Positions, positions[vi])
					m.UVs = append(m.UVs, uvOrZero(uvs, ti))
					m.Normals = append(m.Normals, normalOrZero(normals, ni))
				}
				corners = append(corners, ix)
			}
			// Fan triangulation: right for the convex faces a low-poly prop is
			// made of, and a warning-free no-op for the triangles most files use.
			for i := 1; i+1 < len(corners); i++ {
				m.Indices = append(m.Indices, corners[0], corners[i], corners[i+1])
			}

		case "o", "g", "s", "usemtl", "mtllib":
			// Recognised so an unexpected keyword is not silently a vertex.
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("gfx3d: obj: %w", err)
	}
	if len(m.Positions) == 0 || len(m.Indices) == 0 {
		return nil, fmt.Errorf("gfx3d: obj: no faces")
	}
	return m, nil
}

// parseOBJCorner reads one "v", "v/vt", "v//vn" or "v/vt/vn" reference.
//
// OBJ indices are 1-based and may be negative, meaning "counting back from the
// end"; both forms appear in real files and a loader that only takes the first
// fails on the second without explaining why.
func parseOBJCorner(s string, nPos, nUV, nNorm int) (vi, ti, ni int, err error) {
	parts := strings.Split(s, "/")
	resolve := func(text string, count int) (int, bool, error) {
		if text == "" {
			return -1, false, nil
		}
		n, err := strconv.Atoi(text)
		if err != nil {
			return 0, false, fmt.Errorf("bad index %q", text)
		}
		if n < 0 {
			n = count + n + 1
		}
		if n < 1 || n > count {
			return 0, false, fmt.Errorf("index %d out of range 1..%d", n, count)
		}
		return n - 1, true, nil
	}
	vi, _, err = resolve(parts[0], nPos)
	if err != nil {
		return 0, 0, 0, err
	}
	ti, _, err = resolve(partsAt(parts, 1), nUV)
	if err != nil {
		return 0, 0, 0, err
	}
	ni, _, err = resolve(partsAt(parts, 2), nNorm)
	if err != nil {
		return 0, 0, 0, err
	}
	return vi, ti, ni, nil
}

// partsAt returns the nth part or an empty string.
func partsAt(parts []string, i int) string {
	if i < len(parts) {
		return parts[i]
	}
	return ""
}

// uvOrZero returns the texture coordinate or the zero value.
func uvOrZero(uvs []Vec2, i int) Vec2 {
	if i >= 0 && i < len(uvs) {
		return uvs[i]
	}
	return Vec2{}
}

// normalOrZero returns the normal or the zero value, which the renderer reads as
// "use the face normal".
func normalOrZero(ns []Vec3, i int) Vec3 {
	if i >= 0 && i < len(ns) {
		return ns[i]
	}
	return Vec3{}
}
