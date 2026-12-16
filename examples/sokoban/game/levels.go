package game

import "fmt"

// The board is drawn from 24-pixel tiles on the engine's 480x270 logical canvas.
// A room may be at most 16 columns by 8 rows: 384x192 fits under the top bar
// with room for a footer hint, and anything larger would shrink the art or
// scroll, neither of which belongs in a one-screen puzzle.
const (
	tile    = 24
	maxCols = 16
	maxRows = 8
)

// Level is one hand-written room: a name, a one-line hint, and the map.
//
// The map alphabet is the classic Sokoban one so a level stays readable (and
// editable) as plain text:
//
//	#  wall          .  rug (a box belongs here)
//	$  crate         *  crate already on a rug
//	@  the fox       +  the fox standing on a rug
//	(space) wooden floor
//
// Every row is padded to the widest row on parse, so trailing spaces in a Go
// string literal never have to be counted by hand.
type Level struct {
	Name string
	Hint string
	Rows []string
}

// Levels are the eight rooms, in the order they are played. Each one was checked
// by TestEveryLevelIsSolvable: the solver in levels_test.go must find a solution
// for every board, so a typo in a map fails `go test` instead of shipping a room
// nobody can finish.
var Levels = []Level{
	{
		Name: "阳光小院",
		Hint: "把木箱推到小地毯上，阳光会落在上面",
		Rows: []string{
			"########",
			"#      #",
			"#  $.  #",
			"#   @  #",
			"#      #",
			"########",
		},
	},
	{
		Name: "书房拾光",
		Hint: "两个箱子一左一右，先推哪一边都行",
		Rows: []string{
			"#########",
			"#       #",
			"# .$ $. #",
			"#   @   #",
			"#       #",
			"#########",
		},
	},
	{
		Name: "午后茶室",
		Hint: "三个并排的小地毯，从中间开始推最省事",
		Rows: []string{
			"##########",
			"#        #",
			"#  ...   #",
			"#  $$$   #",
			"#   @    #",
			"#        #",
			"##########",
		},
	},
	{
		Name: "窗边沙发",
		Hint: "墙挡住了路，先把下方那只箱子推到右边",
		Rows: []string{
			"##########",
			"#        #",
			"#  .  .  #",
			"#  $##$  #",
			"#   @    #",
			"#   $ .  #",
			"#        #",
			"##########",
		},
	},
	{
		Name: "林间木屋",
		Hint: "隔墙把房间分成两半，先把中间的箱子归位",
		Rows: []string{
			"###########",
			"#    #    #",
			"# .  #  . #",
			"# $  #  $ #",
			"#        @#",
			"# . $ $ . #",
			"#         #",
			"###########",
		},
	},
	{
		Name: "阁楼月光",
		Hint: "上下各两只箱子，把中间的路让出来",
		Rows: []string{
			"###########",
			"#  .   .  #",
			"#  $ # $  #",
			"#    @    #",
			"#  $ # $  #",
			"#  .   .  #",
			"#         #",
			"###########",
		},
	},
	{
		Name: "暖炉夜话",
		Hint: "多走几步路，绕到箱子的左边再往右推",
		Rows: []string{
			"##########",
			"#        #",
			"#  $  .  #",
			"#  #  #  #",
			"#  $  .  #",
			"#   @    #",
			"#        #",
			"##########",
		},
	},
	{
		Name: "花园野餐",
		Hint: "最后一间屋子，慢慢来，每一步都算数",
		Rows: []string{
			"###########",
			"#         #",
			"#  . . .  #",
			"#  $ $ $  #",
			"#   # #   #",
			"#  $   .  #",
			"#    @    #",
			"###########",
		},
	},
}

// Board is a parsed level's static layout: walls and rugs never move, so they
// are read from the map once and kept. The moving parts (boxes, the fox) live
// in a state, so undo can restore a whole snapshot without touching the map.
type Board struct {
	Name, Hint string
	W, H       int

	walls []bool
	goals []bool

	startBoxes []bool
	startPX    int
	startPY    int

	count int // boxes, which equals goals on a valid board
}

// At returns the flat index of a cell. Callers stay inside 0..W-1 / 0..H-1.
func (b *Board) At(x, y int) int { return y*b.W + x }

// Inside reports whether (x, y) is a cell of the board at all. Outside the map
// is treated as void: not floor, not wall, nothing may walk there.
func (b *Board) Inside(x, y int) bool { return x >= 0 && y >= 0 && x < b.W && y < b.H }

// Wall reports whether the cell is a wall. Anything outside the board counts as
// wall too, so a stray step can never leave the map.
func (b *Board) Wall(x, y int) bool {
	if !b.Inside(x, y) {
		return true
	}
	return b.walls[y*b.W+x]
}

// Goal reports whether a rug lies on the cell.
func (b *Board) Goal(x, y int) bool {
	return b.Inside(x, y) && b.goals[y*b.W+x]
}

// Floor reports a walkable cell (inside the map and not a wall).
func (b *Board) Floor(x, y int) bool {
	return b.Inside(x, y) && !b.walls[y*b.W+x]
}

// ParseLevel turns a Level's text into a Board, refusing maps a game could not
// play: more than one fox, no fox, no boxes, or a different number of boxes and
// rugs.
func ParseLevel(l Level) (*Board, error) {
	if len(l.Rows) == 0 {
		return nil, fmt.Errorf("level %q: empty map", l.Name)
	}
	w := 0
	for _, r := range l.Rows {
		if len(r) > w {
			w = len(r)
		}
	}
	h := len(l.Rows)
	b := &Board{
		Name:       l.Name,
		Hint:       l.Hint,
		W:          w,
		H:          h,
		walls:      make([]bool, w*h),
		goals:      make([]bool, w*h),
		startBoxes: make([]bool, w*h),
		startPX:    -1,
		startPY:    -1,
	}
	players := 0
	for y, row := range l.Rows {
		// Pad short rows with spaces: the map is the rectangle of its widest row.
		for x := 0; x < w; x++ {
			var ch byte = ' '
			if x < len(row) {
				ch = row[x]
			}
			i := y*w + x
			switch ch {
			case '#':
				b.walls[i] = true
			case ' ':
				// floor
			case '.':
				b.goals[i] = true
			case '$':
				b.startBoxes[i] = true
			case '*':
				b.startBoxes[i] = true
				b.goals[i] = true
			case '@':
				b.startPX, b.startPY = x, y
				players++
			case '+':
				b.startPX, b.startPY = x, y
				b.goals[i] = true
				players++
			default:
				return nil, fmt.Errorf("level %q: (%d,%d): unknown map char %q", l.Name, x, y, ch)
			}
		}
	}
	if players != 1 {
		return nil, fmt.Errorf("level %q: need exactly one fox (@), found %d", l.Name, players)
	}
	goals := 0
	for i := range b.goals {
		if b.goals[i] {
			goals++
		}
		if b.startBoxes[i] {
			b.count++
		}
	}
	if b.count == 0 {
		return nil, fmt.Errorf("level %q: no crates ($)", l.Name)
	}
	if b.count != goals {
		return nil, fmt.Errorf("level %q: %d crates but %d rugs", l.Name, b.count, goals)
	}
	return b, nil
}
