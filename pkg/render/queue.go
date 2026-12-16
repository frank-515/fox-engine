package render

import "slices"

// Queue collects one frame worth of sprites and hands them back in draw order.
//
// Push order is the tie-breaker, so the queue sorts stably: two crates with the
// same SortY never swap places between frames, which would otherwise show up as
// a flicker wherever they touch.
type Queue struct {
	items    []Sprite
	unsorted bool
}

// Push appends a sprite to the frame.
func (q *Queue) Push(s Sprite) {
	q.items = append(q.items, s)
	q.unsorted = true
}

// Len returns how many sprites are queued.
func (q *Queue) Len() int { return len(q.items) }

// Reset empties the queue but keeps the backing array, so a steady frame rate
// does not allocate.
func (q *Queue) Reset() {
	q.items = q.items[:0]
	q.unsorted = false
}

// Sorted returns the queued sprites in draw order, sorting in place the first
// time it is called after a Push.
func (q *Queue) Sorted() []Sprite {
	if q.unsorted {
		slices.SortStableFunc(q.items, func(a, b Sprite) int {
			switch {
			case a.less(&b):
				return -1
			case b.less(&a):
				return 1
			default:
				return 0
			}
		})
		q.unsorted = false
	}
	return q.items
}
