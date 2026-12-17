package gfx3d

import "math"

// SubPixel keeps a moving camera on the whole-pixel grid and hands the leftover
// back to the presenter, which moves the finished frame by that fraction.
//
// The problem it exists for: a game renders into a small canvas (480x270) and
// the window upscales it by an integer factor (3x on a laptop, 5x maximised).
// The camera moves continuously, but the picture can only land on whole canvas
// pixels, so at 3x every pixel the camera crosses is a three-screen-pixel jump.
// Worse, a fox walking at 1.4 pixels a frame produces a 1, 1, 2, 1, 2 pattern:
// the frame advances by a different amount every frame, which the eye reads as
// judder rather than as speed.
//
// So: the camera keeps the whole pixels (content is stable, no crawling), and
// Present translates the frame by the fraction. With nearest-neighbour filtering
// and an integer scale, a fractional translate still lands on whole *device*
// pixels — a third of a canvas pixel at 3x — so the motion becomes smooth
// without ever resampling the art into mush.
//
// One thing it does not do: it moves the whole frame, so a near object and a far
// object shift by the same sub-pixel amount. At half a pixel the parallax error
// on this camera is a tenth of a pixel, which is below what a pixel can show.
type SubPixel struct {
	// total is how far the camera has travelled, in pixels, since Reset. It is
	// cumulative and unbounded: the fraction is only meaningful against a fixed
	// origin, and 10 minutes of walking is 50k pixels, which float64 holds
	// exactly.
	totalX, totalY float64
	last           Vec3
	started        bool
}

// Reset forgets the accumulated travel. Call it when the camera is teleported —
// a new room, a new run, a cut in a trailer — or the frame jumps by the fraction
// that was pending.
func (s *SubPixel) Reset() { *s = SubPixel{} }

// Step snaps cam to the pixel grid and returns it together with the offset, in
// pixels, that the presenter has to translate the finished frame by. viewH is
// the canvas height, which is what fixes the size of a pixel on the target
// plane.
//
// The camera keeps the whole pixels and gives away the remainder; the two always
// add up to the camera the caller asked for.
func (s *SubPixel) Step(cam Camera, viewH int) (Camera, float64, float64) {
	if viewH <= 0 {
		return cam, 0, 0
	}
	right, up, _ := cam.Basis()
	dist := cam.Target.Sub(cam.Pos).Len()
	if dist < 1e-6 {
		return cam, 0, 0
	}
	// One pixel on the plane through the target: the height of the view plane
	// divided by the canvas height. Pixels are square, so one number serves both
	// axes even though the canvas is not.
	wpp := 2 * dist * math.Tan(cam.fov()/2) / float64(viewH)
	if wpp <= 0 {
		return cam, 0, 0
	}

	if !s.started {
		s.last = cam.Target
		s.started = true
	}
	d := cam.Target.Sub(s.last)
	s.last = cam.Target
	s.totalX += d.Dot(right) / wpp
	s.totalY += d.Dot(up) / wpp

	// The camera drops the fraction, so the world it draws sits that far along
	// the motion; the presenter pulls the frame back by the same fraction.
	fracX := s.totalX - math.Round(s.totalX)
	fracY := s.totalY - math.Round(s.totalY)
	shift := right.Scale(fracX * wpp).Add(up.Scale(fracY * wpp))
	cam.Pos = cam.Pos.Sub(shift)
	cam.Target = cam.Target.Sub(shift)
	return cam, -fracX, -fracY
}
