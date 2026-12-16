package ui

import "image"

// Small constructors so a test reads as geometry rather than as struct literals.

func pt(x, y int) image.Point { return image.Pt(x, y) }

func point(x, y int) image.Point { return image.Pt(x, y) }

func rect(x0, y0, x1, y1 int) image.Rectangle { return image.Rect(x0, y0, x1, y1) }
