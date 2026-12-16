package anim

// Blend trees: one state whose body is not one clip but a set of clips weighted
// by a parameter.
//
// Why a tree and not an if-else ladder: "walk when slow, run when fast" written
// by hand picks one clip and the switch is a pop. A 1D tree puts the two clips at
// two speeds and cross-weights them, so 40% of run shows at the speed between —
// that is what every 3D engine sells as "blend space", and at 2D pixel art the
// payoff is the same: no pop at the threshold.
//
// Why two shapes and not one: 1D is a line of points, 2D is a triangle soup. The
// code is separate because the maths is (a lerp versus three barycentric
// weights); the data is the same TreePoint so a designer moving a tree from a
// line to a plane only edits coordinates.
//
// Deliberate deviation from the plan's wording: PLAN-P29 R4-4 says "1D reusing
// Band". Band's UpTo is a *ceiling* — Mixer.Blend1D reads it as "pick me while
// the parameter is at most this" and returns exactly one clip. A tree needs the
// opposite reading — the coordinate a clip sits on, two clips sharing the weight
// between them. One struct with two meanings is how a 50-line file becomes a
// bug four months later, so the tree has its own points and Blend1D keeps its
// bands. See DECISIONS D-360.

import "sort"

// TreePoint is one clip placed at a coordinate in the blend space. In a 1D tree
// only X is read; in a 2D tree both.
type TreePoint struct {
	Clip string  `json:"clip"`
	X    float64 `json:"x"`
	Y    float64 `json:"y,omitempty"`
}

// TreeKind is how a tree lays its points out.
type TreeKind string

const (
	// Tree1D interpolates along one axis: speed, health, charge.
	Tree1D TreeKind = "1d"
	// Tree2D interpolates inside a triangle of three points: a 2D move
	// direction, or (speed, aim height).
	Tree2D TreeKind = "2d"
)

// Tree is a weighted set of clips driven by one or two parameters.
type Tree struct {
	Kind TreeKind `json:"kind"`
	// Param drives a 1D tree.
	Param string `json:"param,omitempty"`
	// ParamX and ParamY drive a 2D tree.
	ParamX string      `json:"x,omitempty"`
	ParamY string      `json:"y,omitempty"`
	Points []TreePoint `json:"points"`
}

// blended is one clip and its share of the frame.
type blended struct {
	clip string
	w    float64
}

// weights returns the clips and weights for a parameter pair. A 1D tree ignores
// y. The result is normalised, has no duplicate clips (two points on the same
// clip are added, which is how "walk" covers a whole region of the plane), and
// is empty for an empty tree.
func (t *Tree) weights(x, y float64) []blended {
	if t == nil || len(t.Points) == 0 {
		return nil
	}
	switch t.Kind {
	case Tree2D:
		return blend2D(x, y, t.Points)
	default:
		return blend1D(x, t.Points)
	}
}

// blend1D puts the parameter between the two nearest points on the line.
//
// Below the first point and above the last the end point takes everything: a
// walk cycle does not fade to nothing when the fox stands still, it just stops
// being asked for by the state machine's speed threshold.
func blend1D(v float64, pts []TreePoint) []blended {
	sorted := sortedByX(pts)
	switch n := len(sorted); {
	case n == 1:
		return []blended{{sorted[0].Clip, 1}}
	default:
	}
	if v <= sorted[0].X {
		return []blended{{sorted[0].Clip, 1}}
	}
	last := sorted[len(sorted)-1]
	if v >= last.X {
		return []blended{{last.Clip, 1}}
	}
	for i := 0; i+1 < len(sorted); i++ {
		a, b := sorted[i], sorted[i+1]
		if v < a.X || v > b.X {
			continue
		}
		if b.X == a.X {
			return []blended{{a.Clip, 1}}
		}
		w := (v - a.X) / (b.X - a.X)
		if a.Clip == b.Clip {
			return []blended{{a.Clip, 1}}
		}
		if w <= 0 {
			return []blended{{a.Clip, 1}}
		}
		if w >= 1 {
			return []blended{{b.Clip, 1}}
		}
		return []blended{{a.Clip, 1 - w}, {b.Clip, w}}
	}
	return []blended{{last.Clip, 1}}
}

// blend2D is the "simple" 2D blend of every engine's manual: find the triangle
// of three points that contains the parameter and give each corner the
// barycentric weight of the point inside it.
//
// Outside every triangle (a parameter at the edge of the space, which happens the
// first frame a joystick overshoots) the nearest point takes the whole frame.
// That is a visible pop at the hull, and it is still better than extrapolating:
// weights below zero would ask the renderer to draw a sprite at negative opacity,
// which reads as a missing frame.
func blend2D(x, y float64, pts []TreePoint) []blended {
	n := len(pts)
	if n == 0 {
		return nil
	}
	if n < 3 {
		return nearest2D(x, y, pts)
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			for k := j + 1; k < n; k++ {
				a, b, c, ok := barycentric(x, y, pts[i], pts[j], pts[k])
				if !ok {
					continue
				}
				const eps = 1e-9
				if a < -eps || b < -eps || c < -eps {
					continue
				}
				return mergeBlended([]blended{
					{pts[i].Clip, a}, {pts[j].Clip, b}, {pts[k].Clip, c},
				})
			}
		}
	}
	return nearest2D(x, y, pts)
}

// barycentric returns the weights of p inside the triangle a,b,c, and whether the
// triangle is non-degenerate. A degenerate one (three points on a line) is
// skipped by the caller: its denominator is zero and the weights are NaN.
func barycentric(x, y float64, a, b, c TreePoint) (wa, wb, wc float64, ok bool) {
	den := (b.Y-c.Y)*(a.X-c.X) + (c.X-b.X)*(a.Y-c.Y)
	if den > -1e-12 && den < 1e-12 {
		return 0, 0, 0, false
	}
	wa = ((b.Y-c.Y)*(x-c.X) + (c.X-b.X)*(y-c.Y)) / den
	wb = ((c.Y-a.Y)*(x-c.X) + (a.X-c.X)*(y-c.Y)) / den
	return wa, wb, 1 - wa - wb, true
}

func nearest2D(x, y float64, pts []TreePoint) []blended {
	best, bestD := pts[0].Clip, -1.0
	for _, p := range pts {
		dx, dy := x-p.X, y-p.Y
		d := dx*dx + dy*dy
		if bestD < 0 || d < bestD {
			best, bestD = p.Clip, d
		}
	}
	return []blended{{best, 1}}
}

// mergeBlended adds points that name the same clip and drops the ones that ended
// up with no weight, then normalises. Two points on one clip is a legitimate way
// to describe "this clip owns a region", and drawing it twice at half weight each
// would draw it at half opacity instead of once.
func mergeBlended(in []blended) []blended {
	order := make([]string, 0, len(in))
	sum := map[string]float64{}
	for _, b := range in {
		if b.w <= 0 {
			continue
		}
		if _, ok := sum[b.clip]; !ok {
			order = append(order, b.clip)
		}
		sum[b.clip] += b.w
	}
	out := make([]blended, 0, len(order))
	total := 0.0
	for _, clip := range order {
		total += sum[clip]
	}
	if total <= 0 {
		return nil
	}
	for _, clip := range order {
		w := sum[clip] / total
		if w <= 0 {
			continue
		}
		out = append(out, blended{clip, w})
	}
	return out
}

func sortedByX(pts []TreePoint) []TreePoint {
	out := append([]TreePoint(nil), pts...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].X != out[j].X {
			return out[i].X < out[j].X
		}
		return out[i].Clip < out[j].Clip
	})
	return out
}
