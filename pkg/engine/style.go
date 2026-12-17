package engine

// Style is how the logical canvas reaches the window. It is a first-class
// choice, not a default with an escape hatch: the engine draws the same picture
// either way, and only the last step — one image, one rectangle, one scale —
// differs.
//
//	A 480x270 canvas of pixel art         → StylePixel
//	A 1280x720 canvas of hand-drawn art   → StyleSmooth
//	A 3D scene shaded per pixel           → StyleSmooth, plus gfx3d.World.Sample > 1
//
// StylePixel is the zero value, so every program written before this choice
// existed keeps the exact picture it had: integer scale, nearest sampling, one
// logical pixel landing on a whole block of device pixels, no half-pixel
// sampling anywhere.
//
// StyleSmooth is the opposite bet: the scale is fractional, both layers are
// sampled linearly, and the canvas is free to be whatever resolution the art
// actually has. What it costs is crispness at low resolution — a 480x270 canvas
// stretched 2.66x looks soft rather than blocky — which is why smooth art should
// simply be drawn at the resolution it needs instead of being upscaled.
type Style int

const (
	// StylePixel is integer scaling with nearest sampling: pixel art, crisp,
	// every logical pixel a whole block of device pixels.
	StylePixel Style = iota
	// StyleSmooth is fractional scaling with linear sampling: anything that is
	// not pixel art — painted art, vector shapes, a shaded 3D scene, a UI that
	// wants smooth type at any window size.
	StyleSmooth
)

// String names the style for logs, HUDs and the headless state dump.
func (s Style) String() string {
	switch s {
	case StyleSmooth:
		return "smooth"
	case StylePixel:
		return "pixel"
	}
	return "unknown"
}

// TextureFilter overrides how the final present samples the canvas. The zero
// value follows Style, which is what almost every game wants; the explicit
// values exist because the two axes are genuinely independent: smooth art at an
// integer scale (a painted 640x360 canvas shown at 2x) still wants linear
// sampling, and pixel art shown through a fractional scale sometimes wants
// nearest so it at least stays blocky.
type TextureFilter int

const (
	// FilterAuto follows Style.
	FilterAuto TextureFilter = iota
	// FilterNearest samples the nearest texel: the pixel-art look, at any scale.
	FilterNearest
	// FilterLinear samples between texels: the smooth look, at any scale.
	FilterLinear
)

// String names the filter for logs and state dumps.
func (f TextureFilter) String() string {
	switch f {
	case FilterNearest:
		return "nearest"
	case FilterLinear:
		return "linear"
	case FilterAuto:
		return "auto"
	}
	return "unknown"
}
