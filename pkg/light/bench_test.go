package light

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// 64 lights at half resolution is the budget R6-4 asks for. Read the number as
// the submission cost of the pass, not as a frame time: with no GPU in a test
// process the fragments are rasterised on the CPU, so the absolute figure is a
// ceiling, and the F3 panel in the demos carries the real one.
func BenchmarkMap64Lights(b *testing.B) {
	const w, h = 640, 360
	m := NewMap(w/2, h/2, w, h)
	lights := make([]Light, 64)
	for i := range lights {
		lights[i] = Light{Radius: 90, X: float64(40 + (i*37)%w), Y: float64(30 + (i*53)%h), Intensity: 1,
			Color: [3]float32{1, 0.85, 0.6}}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Clear()
		for _, l := range lights {
			m.Add(l)
		}
		if err := m.Draw(); err != nil {
			b.Fatal(err)
		}
	}
}

// The composite is one full-target quad whatever the number of lights, so it is
// measured on its own: if this grows, something upstream started drawing twice.
func BenchmarkComposite(b *testing.B) {
	s := ebiten.NewImage(320, 180)
	l := ebiten.NewImage(160, 90)
	d := ebiten.NewImage(320, 180)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := Composite(d, s, l, 0.18); err != nil {
			b.Fatal(err)
		}
	}
}
