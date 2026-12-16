package shader

import (
	"strings"
	"testing"
)

// TestBuiltins is the reason this package exists. A Kage shader is a string, so
// a typo in one is invisible to the Go compiler; if this test is green, every
// effect the game can name is known to compile on the device.
func TestBuiltinsCompile(t *testing.T) {
	if len(SpriteEffects)+len(PostPasses)+len(Blends) == 0 {
		t.Fatal("no built-ins registered")
	}
	all := append(append(append([]string{}, SpriteEffects...), PostPasses...), Blends...)
	for _, name := range all {
		s, ok := Get(name)
		if !ok {
			t.Errorf("%s: not registered", name)
			continue
		}
		if _, err := s.Program(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A shader registered but never used must not be compiled at registration time:
// registration happens in init, before the graphics device exists in some hosts.
// The cost of that is paid here, where it is visible.
func TestCompileIsLazyAndCached(t *testing.T) {
	const name = "test_cache"
	src := []byte(`//kage:unit pixels
package main

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	return imageSrc0At(src)
}`)
	a, err := Compile(name, src)
	if err != nil {
		t.Fatal(err)
	}
	before := CompileCount()
	if _, err := a.Program(); err != nil {
		t.Fatal(err)
	}
	once := CompileCount()
	if once != before+1 {
		t.Fatalf("first compile: count %d -> %d, want +1", before, once)
	}
	if _, err := a.Program(); err != nil {
		t.Fatal(err)
	}
	if got := CompileCount(); got != once {
		t.Fatalf("second Program recompiled: %d -> %d", once, got)
	}
	// Same name, same source: the same entry, not a second one.
	b, err := Compile(name, src)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("same name and source produced a second entry")
	}
}

// A broken shader must say which shader and where, because the error is the only
// thing a person sees when their effect silently fails to draw.
func TestBadShaderNamesTheLine(t *testing.T) {
	s := MustCompile("test_bad", []byte(`//kage:unit pixels
package main

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	return notAFunction(src)
}`))
	_, err := s.Program()
	if err == nil {
		t.Fatal("a call to an undefined function compiled")
	}
	msg := err.Error()
	if !strings.Contains(msg, `"test_bad"`) {
		t.Errorf("error does not name the shader: %s", msg)
	}
	if !strings.Contains(msg, ":5") && !strings.Contains(msg, "5:") {
		t.Errorf("error does not carry the line number: %s", msg)
	}
}

// Set refuses a uniform the device cannot take, and says which one. A silent
// zero would look like a shader bug.
func TestSetRefusesBadUniforms(t *testing.T) {
	if err := Set("dissolve", map[string]any{"Amount": "lots"}); err == nil {
		t.Fatal("a string uniform was accepted")
	}
	if err := Set("dissolve", map[string]any{"Amount": 0.25}); err != nil {
		t.Fatalf("a float uniform was refused: %v", err)
	}
	if err := Set("nope_not_real", map[string]any{"Amount": 1.0}); err == nil {
		t.Fatal("an unknown shader was accepted")
	}
}

// Merged gives the defaults with the overrides on top, in the types the device
// wants: JSON numbers (float64) become float32, pairs become []float32.
func TestMergedNormalizes(t *testing.T) {
	m := Merged("radial", map[string]any{"Radius": 90.0, "Center": [2]float64{10, 20}})
	if v, ok := m["Radius"].(float32); !ok || v != 90 {
		t.Errorf("Radius: %T %v, want float32 90", m["Radius"], m["Radius"])
	}
	got, ok := m["Center"].([]float32)
	if !ok || len(got) != 2 || got[0] != 10 || got[1] != 20 {
		t.Errorf("Center: %T %v, want []float32{10,20}", m["Center"], m["Center"])
	}
	// A default the caller did not touch survives.
	if m["Softness"] == nil {
		t.Error("default Softness was dropped")
	}
}

// Merged is called per frame by the light pass and its result is mutated in
// place. If the underlying slices were shared with the registry, the first frame
// would rewrite the built-in defaults for every frame after it.
func TestMergedDoesNotAliasDefaults(t *testing.T) {
	a := Merged("light2d", nil)
	col, ok := a["Color"].([]float32)
	if !ok || len(col) != 3 {
		t.Fatalf("Color: %T %v", a["Color"], a["Color"])
	}
	col[0] = 0.25
	b := Merged("light2d", nil)
	if got := b["Color"].([]float32)[0]; got != 1 {
		t.Fatalf("mutating one Merged result changed the default: %v", got)
	}
}
