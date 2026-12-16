package render

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// ImageFromPixels builds an image from a row-major block of RGBA colours: pixel
// (x, y) is px[y*w+x].
//
// The picture is assembled in a plain Go buffer and uploaded once. That matters
// because an ebiten.Image can be written before the game loop starts but not
// read back: anything that wants to inspect or flip its own pixels — mirroring
// a sprite, stamping a palette, stamping a character map — should do that on
// []color.RGBA first and hand the finished buffer here. Colours are
// premultiplied the same way Image.Set would premultiply them, so an opaque
// palette looks identical whichever way a demo paints it.
//
// It panics if the size is not positive or px does not hold exactly w*h
// colours: both are programming mistakes, and a half-drawn sprite is worse
// than a stack trace at boot (NewWorld runs before the window opens).
func ImageFromPixels(w, h int, px []color.RGBA) *ebiten.Image {
	if w <= 0 || h <= 0 {
		panic(fmt.Sprintf("render: ImageFromPixels needs a positive size, got %dx%d", w, h))
	}
	if len(px) != w*h {
		panic(fmt.Sprintf("render: ImageFromPixels needs %d colours for %dx%d, got %d", w*h, w, h, len(px)))
	}
	buf := make([]byte, w*h*4)
	for i, c := range px {
		// color.Color.RGBA returns alpha-premultiplied 16-bit channels, which is
		// the format WritePixels expects (and what Image.Set stores).
		r, g, b, a := c.RGBA()
		buf[i*4+0] = byte(r >> 8)
		buf[i*4+1] = byte(g >> 8)
		buf[i*4+2] = byte(b >> 8)
		buf[i*4+3] = byte(a >> 8)
	}
	img := ebiten.NewImage(w, h)
	img.WritePixels(buf)
	return img
}

// FillRoundRect fills a rounded rectangle at (x, y, w, h) with corner radius
// radius. A radius of zero (or a non-positive size) draws nothing special; a
// radius larger than half the shorter side is clamped, so a pill is the
// roundest shape a rect can become.
//
// This is the companion to vector.DrawFilledRect for the UI cards and labels
// every cozy demo ends up drawing by hand.
func FillRoundRect(dst *ebiten.Image, x, y, w, h, radius float32, clr color.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	vector.FillPath(dst, roundRectPath(x, y, w, h, radius), nil, pathOptions(clr))
}

// StrokeRoundRect outlines a rounded rectangle. The stroke straddles the edge
// (half inside, half outside), the same convention as vector.StrokeRect.
func StrokeRoundRect(dst *ebiten.Image, x, y, w, h, radius, width float32, clr color.Color) {
	if w <= 0 || h <= 0 || width <= 0 {
		return
	}
	vector.StrokePath(dst, roundRectPath(x, y, w, h, radius),
		&vector.StrokeOptions{Width: width, LineJoin: vector.LineJoinRound},
		pathOptions(clr))
}

// pathOptions carries the paint colour into a vector path draw: FillPath and
// StrokePath take colour as a ColorScale, not as a color argument.
func pathOptions(clr color.Color) *vector.DrawPathOptions {
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(clr)
	return op
}

// roundRectPath traces a rounded rectangle clockwise. Angles are in radians
// with y growing downward: -pi/2 is up, 0 is right.
func roundRectPath(x, y, w, h, radius float32) *vector.Path {
	if radius < 0 {
		radius = 0
	}
	if max := float32(math.Min(float64(w), float64(h))) / 2; radius > max {
		radius = max
	}
	x1, y1 := x+w, y+h
	const halfPi = float32(math.Pi / 2)
	p := &vector.Path{}
	if radius == 0 {
		p.MoveTo(x, y)
		p.LineTo(x1, y)
		p.LineTo(x1, y1)
		p.LineTo(x, y1)
		p.Close()
		return p
	}
	p.MoveTo(x+radius, y)
	p.LineTo(x1-radius, y)
	p.Arc(x1-radius, y+radius, radius, -halfPi, 0, vector.Clockwise)
	p.LineTo(x1, y1-radius)
	p.Arc(x1-radius, y1-radius, radius, 0, halfPi, vector.Clockwise)
	p.LineTo(x+radius, y1)
	p.Arc(x+radius, y1-radius, radius, halfPi, 2*halfPi, vector.Clockwise)
	p.LineTo(x, y+radius)
	p.Arc(x+radius, y+radius, radius, -2*halfPi, -halfPi, vector.Clockwise)
	p.Close()
	return p
}
