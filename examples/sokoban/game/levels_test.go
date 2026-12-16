package game

import "testing"

// TestEveryLevelParses is the floor under the level table: a typo in a map must
// fail here, before it becomes a room nobody can finish.
func TestEveryLevelParses(t *testing.T) {
	if len(Levels) < 5 {
		t.Fatalf("only %d levels, want the full little journey", len(Levels))
	}
	names := map[string]bool{}
	for i, l := range Levels {
		if l.Name == "" {
			t.Errorf("level %d has no name", i)
		}
		if names[l.Name] {
			t.Errorf("level %d: duplicate name %q", i, l.Name)
		}
		names[l.Name] = true
		if l.Hint == "" {
			t.Errorf("level %d (%s) has no hint", i, l.Name)
		}
		b, err := ParseLevel(l)
		if err != nil {
			t.Errorf("level %d: %v", i, err)
			continue
		}
		if b.W > maxCols || b.H > maxRows {
			t.Errorf("level %d (%s) is %dx%d, larger than the %dx%d that fits the canvas",
				i, l.Name, b.W, b.H, maxCols, maxRows)
		}
	}
}

// TestParseLevelRefusesBadMaps checks the parser complains instead of guessing.
func TestParseLevelRefusesBadMaps(t *testing.T) {
	bad := []Level{
		{Name: "no fox", Rows: []string{"#.#", "#$#"}},
		{Name: "two foxes", Rows: []string{"#@.@", "#$  "}},
		{Name: "no crates", Rows: []string{"###", "#@#", "###"}},
		{Name: "count mismatch", Rows: []string{"#@.$", "#  ."}},
		{Name: "bad char", Rows: []string{"#@$?", "#  ."}},
		{Name: "empty", Rows: nil},
	}
	for _, l := range bad {
		if _, err := ParseLevel(l); err == nil {
			t.Errorf("%s: parsed without error", l.Name)
		}
	}
}

// TestEveryLevelIsSolvable runs a breadth-first Sokoban solver over every map.
//
// It is deliberately small: a state is (box set, fox position), pushes are
// explored by walking, and a box pushed into a non-rug corner is pruned. Eight
// small rooms solve in a few milliseconds, and the price is a promise: no room
// in this game can be a dead end. The test also prints the shortest solution so
// the best-step hint in the UI has a number to be checked against.
func TestEveryLevelIsSolvable(t *testing.T) {
	for i, l := range Levels {
		b, err := ParseLevel(l)
		if err != nil {
			t.Fatalf("level %d: %v", i, err)
		}
		pushes, moves := solveBoard(b)
		if pushes < 0 {
			t.Errorf("level %d (%s) has no solution", i, b.Name)
			continue
		}
		t.Logf("level %d %s: solvable in %d moves (%d pushes)", i+1, b.Name, moves, pushes)
	}
}

// TestLargestLevelsUseRealPuzzles keeps the table from quietly becoming eight
// copies of "push right": the last room should take at least a dozen moves.
func TestLastLevelTakesSomeThought(t *testing.T) {
	b, err := ParseLevel(Levels[len(Levels)-1])
	if err != nil {
		t.Fatal(err)
	}
	_, moves := solveBoard(b)
	if moves < 12 {
		t.Fatalf("last level solves in %d moves; it is meant to be the finale", moves)
	}
}

// solveBoard is the solver. It returns (-1, -1) when the board has no solution.
//
// Plain BFS over (fox cell, sorted box cells) minimises moves, which is the
// number the player sees on the HUD. State is keyed by a string so the code
// stays short and obviously correct rather than clever.
func solveBoard(b *Board) (pushes, moves int) {
	type node struct {
		px, py int
		boxes  string // one byte per cell: 1 = box
	}
	start := node{px: b.startPX, py: b.startPY, boxes: string(boxBytes(b.startBoxes))}
	startKey := stateKey(start.px, start.py, start.boxes)
	type dist struct{ pushes, moves int }
	seen := map[string]dist{startKey: {}}
	queue := []node{start}
	dirs := [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		d := seen[stateKey(cur.px, cur.py, cur.boxes)]
		if allOnGoal(b, cur.boxes) {
			return d.pushes, d.moves
		}
		for _, dr := range dirs {
			nx, ny := cur.px+dr[0], cur.py+dr[1]
			if !b.Floor(nx, ny) {
				continue
			}
			bi := b.At(nx, ny)
			nb := cur.boxes
			np := d.pushes
			if cur.boxes[bi] == 1 {
				bx, by := nx+dr[0], ny+dr[1]
				if !b.Floor(bx, by) {
					continue
				}
				bb := b.At(bx, by)
				if cur.boxes[bb] == 1 {
					continue
				}
				if !b.Goal(bx, by) && cornered(b, bx, by) {
					continue
				}
				buf := []byte(cur.boxes)
				buf[bi] = 0
				buf[bb] = 1
				nb = string(buf)
				np++
			}
			key := stateKey(nx, ny, nb)
			nd := dist{pushes: np, moves: d.moves + 1}
			// BFS visits in move order, so the first visit to a state has the
			// fewest moves; a second visit only matters if it saved pushes.
			if old, ok := seen[key]; ok && old.moves <= nd.moves {
				continue
			}
			seen[key] = nd
			queue = append(queue, node{px: nx, py: ny, boxes: nb})
		}
	}
	return -1, -1
}

func boxBytes(boxes []bool) []byte {
	out := make([]byte, len(boxes))
	for i, on := range boxes {
		if on {
			out[i] = 1
		}
	}
	return out
}

func stateKey(px, py int, boxes string) string {
	return string([]byte{byte(px), byte(py)}) + boxes
}

func allOnGoal(b *Board, boxes string) bool {
	for i, on := range boxes {
		if on == 1 && !b.goals[i] {
			return false
		}
	}
	return true
}

// cornered reports a box in a corner the fox can never push it out of: against
// one horizontal and one vertical wall at once, off a rug.
func cornered(b *Board, x, y int) bool {
	up, down := b.Wall(x, y-1), b.Wall(x, y+1)
	left, right := b.Wall(x-1, y), b.Wall(x+1, y)
	return (up || down) && (left || right)
}
