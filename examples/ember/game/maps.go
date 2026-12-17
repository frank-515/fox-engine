package game

// The arenas.
//
// Phase one had one room, and it was written as constants: arenaHalf, a package
// level brazierSpots, a floor of 19 by 19 with the tiling baked in. Phase three
// needs three rooms that are not the same fight, so the room becomes data: the
// extent, what stands in it, how dark it is, and which cast arrives when.
//
// Nothing here draws. The renderer reads the same struct, which is the only way
// a wall and the wall's collision can be guaranteed to agree — the alternative
// is a level file and a loader, and this is a showcase, not an editor.
//
// Determinism: the arena is chosen before the run starts and is a function of
// the seed's map index, not of the RNG. Two runs of the same seed on the same
// map are the same run, which is what the replay verifies.

import (
	"image/color"

	"github.com/frank-515/fox-engine/pkg/core"
	"github.com/frank-515/fox-engine/pkg/gfx3d"
	"github.com/frank-515/fox-engine/pkg/i18n"
)

// arenaDef is one room: geometry, mood, and the five encounters that happen in
// it. Every number here is a design choice that changes how the fight reads, so
// they are all in one place.
type arenaDef struct {
	// key names this room in the i18n table. A key that is assembled at run time
	// is a key the i18n gate cannot prove exists, so it is a literal.
	key string

	// half is how far from the origin an actor may stand. wallHalf is the inside
	// face of the stone, always a little further out so nobody clips a corner.
	half     float64
	wallHalf float64

	pillars  []core.Vec2
	braziers []core.Vec2

	// ambient is the floor of the shading ramp: 0.42 is a hall with light in it,
	// 0.30 is a hall where the only light is the fire you are carrying.
	ambient float64

	// lightScale divides each brazier's light. Light adds: eight braziers at the
	// Ring's intensity sum to two and a half times the light in the middle of the
	// room, which read as an overexposed beige floor. This is per room because the
	// count is per room.
	lightScale float64

	// poolScale shrinks the warm ellipse drawn under each brazier. Same reason as
	// lightScale, different surface: the pool is the single biggest contributor to
	// "the floor is beige" and it is a quad, not a light.
	poolScale float64

	// Tile counts, not texel sizes: the floor texture repeats tiles times across
	// the room, so a stone is (2*half)/tiles metres. The stone texture is authored
	// for a 3.6-unit tile, which is what the wall and pillar UV scales express.
	floorTiles float64
	wallUV     gfx3d.Vec2
	pillarUV   gfx3d.Vec2

	// tint multiplies the stone and the floor. The three rooms had to differ at a
	// glance from a 480x270 frame, and tint is cheaper than three texture sets.
	floorTint color.RGBA
	stoneTint color.RGBA

	// camDist is how far the eye sits from the fox. A bigger room needs a wider
	// shot or the walls are never on screen and the room reads as a plain field.
	camDist float64

	// pillarTop and pillarBase describe the taper: a full column is 1.1 wide at
	// the foot and 0.8 at the top; a broken stump ends at 0.55 of the height.
	pillarH    float64
	pillarBase float64
	pillarTop  float64

	waves []waveDef
}

// The three rooms.
//
// Design discipline: each room changes one thing about the fight, not the whole
// fight. The Ring teaches the loop, the Hall takes the walls away (nothing to
// hide behind, more of everything), the Tomb takes the light away (two braziers
// and no room to run).
var arenas = []arenaDef{
	{
		key:        i18n.Key("ember.arena.ring"),
		half:       7.4,
		wallHalf:   9.0,
		ambient:    0.42,
		floorTiles: 4.75,
		wallUV:     gfx3d.V2(5.3, 1.5),
		pillarUV:   gfx3d.V2(1.2, 1.7),
		floorTint:  color.RGBA{255, 255, 255, 255},
		stoneTint:  color.RGBA{255, 255, 255, 255},
		camDist:    8.8,
		lightScale: 1.0,
		poolScale:  1.0,
		pillarH:    3.2,
		pillarBase: 1.1,
		pillarTop:  0.8,
		pillars: []core.Vec2{
			{X: -7.2, Y: -7.2}, {X: 7.2, Y: -7.2},
			{X: -7.2, Y: 7.2}, {X: 7.2, Y: 7.2},
			{X: 0, Y: -8.0}, {X: 0, Y: 8.0},
		},
		braziers: []core.Vec2{
			{X: -6.4, Y: -6.4}, {X: 6.4, Y: -6.4},
			{X: -6.4, Y: 6.4}, {X: 6.4, Y: 6.4},
			{X: 0, Y: -5.6}, {X: 0, Y: 5.6},
		},
		waves: []waveDef{
			{at: 0.5, bugs: 3},
			{at: 32, bugs: 3, hounds: 2},
			{at: 88, hounds: 5},
			{at: 146, guards: 2},
			{at: 205, boss: true},
		},
	},
	{
		// The Hall: bigger, darker, no corner to be pinned in. Eight braziers
		// because a room this size with six is a room with two black quarters,
		// and the hounds live in whichever quarter you are not looking at.
		key:        i18n.Key("ember.arena.hall"),
		half:       9.6,
		wallHalf:   11.6,
		ambient:    0.30,
		floorTiles: 6.2,
		wallUV:     gfx3d.V2(6.6, 1.5),
		pillarUV:   gfx3d.V2(1.2, 1.7),
		floorTint:  color.RGBA{196, 200, 214, 255},
		stoneTint:  color.RGBA{188, 192, 206, 255},
		camDist:    12.4,
		lightScale: 0.72,
		poolScale:  0.8,
		pillarH:    2.4,
		pillarBase: 1.2,
		pillarTop:  0.9,
		pillars: []core.Vec2{
			{X: -8.4, Y: -8.4}, {X: 8.4, Y: -8.4},
			{X: -8.4, Y: 8.4}, {X: 8.4, Y: 8.4},
			{X: -4.2, Y: -9.4}, {X: 4.2, Y: -9.4},
			{X: -4.2, Y: 9.4}, {X: 4.2, Y: 9.4},
		},
		braziers: []core.Vec2{
			{X: -8.0, Y: -8.0}, {X: 8.0, Y: -8.0},
			{X: -8.0, Y: 8.0}, {X: 8.0, Y: 8.0},
			{X: 0, Y: -8.4}, {X: 0, Y: 8.4},
			{X: -8.4, Y: 0}, {X: 8.4, Y: 0},
		},
		waves: []waveDef{
			{at: 0.5, bugs: 2},
			{at: 38, bugs: 4, hounds: 3},
			{at: 98, hounds: 6},
			{at: 156, guards: 3},
			{at: 220, boss: true},
		},
	},
	{
		// The Tomb: two braziers, on the long axis, and four pillars close enough
		// to the middle that the room is a set of lanes. Bugs are what a lane is
		// good for; a hound in a lane is a wall you cannot get around.
		key:        i18n.Key("ember.arena.tomb"),
		half:       5.6,
		wallHalf:   7.0,
		ambient:    0.47,
		floorTiles: 3.6,
		wallUV:     gfx3d.V2(4.0, 1.5),
		pillarUV:   gfx3d.V2(1.2, 1.7),
		floorTint:  color.RGBA{238, 228, 214, 255},
		stoneTint:  color.RGBA{232, 218, 200, 255},
		camDist:    7.2,
		lightScale: 1.05,
		poolScale:  0.9,
		pillarH:    3.6,
		pillarBase: 1.0,
		pillarTop:  0.75,
		pillars: []core.Vec2{
			{X: -3.6, Y: -3.6}, {X: 3.6, Y: -3.6},
			{X: -3.6, Y: 3.6}, {X: 3.6, Y: 3.6},
			{X: 0, Y: -6.0}, {X: 0, Y: 6.0},
		},
		braziers: []core.Vec2{
			{X: 0, Y: -4.6}, {X: 0, Y: 4.6},
			{X: -5.0, Y: 0}, {X: 5.0, Y: 0},
		},
		waves: []waveDef{
			{at: 0.5, bugs: 4},
			{at: 30, bugs: 3, hounds: 2},
			{at: 82, hounds: 4, guards: 1},
			{at: 134, guards: 2, hounds: 2},
			{at: 186, boss: true},
		},
	},
}

// arenaFor picks a room by index, wrapping. A replay records the index, so the
// same index must always be the same room: this is why it is a slice and not a
// map, whose iteration order is not a promise.
func arenaFor(i int) *arenaDef {
	if len(arenas) == 0 {
		return nil
	}
	if i < 0 {
		i = -i
	}
	return &arenas[i%len(arenas)]
}

// arenaBlurb is the one line that says what this room asks of you.
func arenaBlurb(i int) string {
	switch i % len(arenas) {
	case 1:
		return i18n.Key("ember.arena.blurb.hall")
	case 2:
		return i18n.Key("ember.arena.blurb.tomb")
	default:
		return i18n.Key("ember.arena.blurb.ring")
	}
}

// arenaName is the display name of a room, by index.
func arenaName(i int) string {
	switch i % len(arenas) {
	case 1:
		return i18n.Key("ember.arena.hall")
	case 2:
		return i18n.Key("ember.arena.tomb")
	default:
		return i18n.Key("ember.arena.ring")
	}
}
