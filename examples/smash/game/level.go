package game

// The corridor is generated, not authored. Endless mode streams procedural
// zones (each built from its own seed, so a checkpoint can be re-entered at its
// exact start); campaign mode builds one authored level from its JSON
// definition: rows of glass, crystals, power-ups, chapter specials and a
// setpiece near the end. Rows are generated ahead of the camera and culled
// behind it, so the same code runs at ten metres and at ten thousand.

import (
	"image/color"
	"math"
	"math/rand"

	"github.com/frank-515/fox-engine/pkg/gfx3d"
)

const (
	// Corridor cross-section. +Y points down, so the ceiling is a negative y.
	halfW        = 2.15
	ceilY        = -3.25
	eyeY         = -1.55
	laneCount    = 4
	laneW        = halfW * 2 / laneCount
	playerHalf   = 0.30
	playerTopY   = eyeY - 0.95 // the highest point of the player's column
	playerBotY   = eyeY + 0.85 // the lowest
	zoneLen      = 280.0
	viewAhead    = 96.0
	viewBehind   = 6.0
	paneW        = laneW - 0.04
	paneH        = 3.12
	paneCY       = ceilY / 2
	blockW       = 1.0
	blockH       = 1.02
	blockCY      = -blockH / 2
	stackH       = 1.94
	stackCY      = -stackH / 2
	crossW       = 1.0
	crossH       = 1.36
	crossCY      = eyeY
	moverW       = 1.0
	crystalSmall = 1
	crystalBig   = 3

	// Chapter specials.
	pillarW     = 0.22
	pillarH     = paneH
	pillarStep  = 0.45
	pillarCount = 9
	pendAmp     = halfW - moverW/2 - 0.05
	gateW       = halfW*2 - 0.24
	gateOpenSin = 0.25 // sin(phase) above this is open
	gatePeriod  = 3.6  // seconds for a full closed → open → closed cycle
	coreW       = 0.94
	coreH       = 0.94
	coreBlockW  = 0.82
	coreBlockH  = 0.82
	coreRadius  = 3.2
	coreDelay   = 0.55 // seconds between the core breaking and its satellites
	coreStartHP = 3
)

type entKind uint8

const (
	entPane entKind = iota
	entBlock
	entStack
	entCross
	entMover
	entPillar
	entPendulum
	entGate
	entCore
	entCoreBlock
	entCrystal
	entPower
)

// glass reports whether the entity is a glass obstacle: something a ball
// shatters, and something the player must not touch.
func (k entKind) glass() bool {
	switch k {
	case entPane, entBlock, entStack, entCross, entMover, entPillar, entPendulum, entGate, entCore, entCoreBlock:
		return true
	}
	return false
}

type powerKind uint8

const (
	powerNone powerKind = iota
	powerSlow
	powerInfinite
	powerBlast
	powerShield
)

func (p powerKind) label() string {
	switch p {
	case powerSlow:
		return "缓时"
	case powerInfinite:
		return "无限球"
	case powerBlast:
		return "爆裂"
	case powerShield:
		return "护盾"
	}
	return ""
}

// ent is one thing standing in the corridor. Its world x is always
// pathX(z)+curOff: storing the offset from the centreline, not an absolute x,
// is what lets a row keep its lane while the corridor bends under it.
type ent struct {
	kind   entKind
	z      float64
	off    float64 // base offset from the corridor centreline
	curOff float64 // offset after motion this frame
	w, h   float64 // blocking box width and height
	cy     float64 // vertical centre of the blocking box
	alive  bool

	// motion
	phase float64 // mover / pendulum / gate phase
	amp   float64 // mover / pendulum half-travel
	freq  float64 // mover / pendulum / gate angular speed
	spin  float64 // cross angular speed
	rot   float64 // current rotation
	bob   float64 // crystal phase
	ghost bool    // an open gate: visible as an outline, but neither blocks nor catches balls

	// payload
	value int       // balls a crystal grants
	power powerKind // which power-up an orb is
	big   bool      // crystal size
	hp    int       // core: hits left before it breaks

	obj *gfx3d.Object
	aux *gfx3d.Object // second cross blade, glow halo, orb
	hub *gfx3d.Object // cross centre, pedestal
}

func laneOff(lane int) float64 { return -halfW + laneW*(float64(lane)+0.5) }

// overlapsPlayerCol reports whether a vertical column at offset `off` with
// width w (blocking) catches the player's column.
func (e *ent) overlapsPlayerCol() bool {
	if e.curOff-e.w/2 > playerHalf || e.curOff+e.w/2 < -playerHalf {
		return false
	}
	return e.cy-e.h/2 < playerBotY && e.cy+e.h/2 > playerTopY
}

// blocks reports whether touching this entity costs balls: glass, alive, not a
// ghosted gate, and actually in the player's way.
func (e *ent) blocks() bool { return e.alive && !e.ghost && e.kind.glass() && e.overlapsPlayerCol() }

// genParams is how one run's corridor is built. Single=true is a campaign level
// (one authored stretch, fixed style); single=false streams procedural zones
// forever, which is what endless, daily and zen use.
type genParams struct {
	single        bool
	seed          uint64
	style         int     // fixed style for single stretches
	length        float64 // metres, campaign only
	spacing       float64
	blocked       int
	specials      []string
	specialChance float64
	setpiece      string
	power         []powerKind
	crystalChance float64
	bigChance     float64
	powerRows     int
}

func defaultStreamParams(seed uint64, daily bool) genParams {
	return genParams{
		seed:     seed,
		specials: []string{"mover", "cross"},
		power:    powerCycleFor(0),
	}
}

type level struct {
	w        *World
	seed     uint64
	ents     []*ent
	done     map[int]bool
	p        genParams
	builtAll bool
	spawned  int // glass entities created this run (medal denominator)
}

func newLevel(w *World, seed uint64) *level {
	l := &level{w: w, seed: seed, done: make(map[int]bool)}
	l.p = defaultStreamParams(seed, false)
	return l
}

// configure installs the parameters for a run and clears what the last one left.
func (l *level) configure(p genParams) {
	l.p = p
	l.seed = p.seed
	l.reset()
}

func (l *level) reset() {
	l.ents = l.ents[:0]
	for k := range l.done {
		delete(l.done, k)
	}
	l.builtAll = false
	l.spawned = 0
}

// generate makes sure every row the camera can see exists.
func (l *level) generate(camZ, ahead float64) {
	if l.p.single {
		if !l.builtAll && camZ >= -1 {
			l.buildCampaign()
			l.builtAll = true
		}
		return
	}
	start := int(math.Floor(camZ / zoneLen))
	if start < 0 {
		start = 0
	}
	for zi := start; float64(zi)*zoneLen < camZ+ahead; zi++ {
		if l.done[zi] {
			continue
		}
		l.buildZone(zi)
		l.done[zi] = true
	}
}

// cull drops what is behind the camera and whatever has been destroyed.
func (l *level) cull(camZ float64) {
	keep := l.ents[:0]
	for _, e := range l.ents {
		if e.alive && e.z > camZ-viewBehind {
			keep = append(keep, e)
		}
	}
	l.ents = keep
}

func styleOf(zone int) int {
	n := len(zoneStyles)
	return ((zone % n) + n) % n
}

func (l *level) mats(zi int) *zoneMats { return &l.w.arts.mats[styleOf(zi)] }

// -- endless streaming --------------------------------------------------------

func (l *level) buildZone(zi int) {
	rng := rand.New(rand.NewSource(int64(l.seed) + int64(zi+1)*7919))
	z0 := float64(zi) * zoneLen
	spacing := 8.6 - 0.55*float64(minInt(zi, 4))
	powers := 0
	row := 0
	for z := z0 + 13; z < z0+zoneLen-10; z += spacing + (rng.Float64()*1.6 - 0.8) {
		prog := (z - z0) / zoneLen
		open := l.spawnRow(rng, zi, z, prog)
		if len(open) > 0 && rng.Float64() < 0.66 {
			lane := open[rng.Intn(len(open))]
			value := crystalSmall
			big := false
			if rng.Float64() < 0.22 {
				value, big = crystalBig, true
			}
			cy := -1.45 - rng.Float64()*0.72
			l.addCrystal(zi, z+spacing*0.52, lane, cy, value, big)
		}
		if row > 0 && row%9 == 4 && len(open) > 0 {
			lane := open[rng.Intn(len(open))]
			cyc := l.p.power
			l.addPower(zi, z+spacing*0.24, lane, -1.5, cyc[powers%len(cyc)])
			powers++
		}
		row++
	}
}

// spawnRow builds one band of obstacles and returns the lanes it leaves open.
func (l *level) spawnRow(rng *rand.Rand, zi int, z, prog float64) []int {
	blocked := 1
	if prog > 0.16 {
		blocked = 2
	}
	if prog > 0.45 && (zi >= 1 || prog > 0.6) {
		blocked = 3
	}
	if zi >= 3 && prog > 0.28 {
		blocked = 3
	}
	if prog < 0.09 {
		blocked = 1
	}
	lanes := rng.Perm(laneCount)
	occ := lanes[:blocked]
	open := lanes[blocked:]

	// A special piece owns the row at most once: a sliding pane sweeps the
	// whole corridor; a spinning cross holds one lane.
	if zi >= 1 && rng.Float64() < 0.32 {
		if zi >= 2 && rng.Float64() < 0.45 {
			l.addCross(zi, occ[0], z, rng.Float64()*math.Pi)
			occ = occ[1:]
		} else {
			l.addMover(zi, z, rng)
			return open
		}
	}
	for _, lane := range occ {
		if zi >= 1 && rng.Float64() < 0.26 {
			l.addBlock(zi, lane, z, rng.Float64() < 0.34)
		} else {
			l.addPane(zi, lane, z)
		}
	}
	return open
}

// -- campaign ----------------------------------------------------------------

// buildCampaign lays out one whole authored level in a single pass: rows from
// the lead-in to just before the setpiece, then the chapter's closing piece.
func (l *level) buildCampaign() {
	p := l.p
	rng := rand.New(rand.NewSource(int64(p.seed) ^ 0x5eed))
	zEnd := p.length - 28
	// The first row sits two metres past the lead-in: a breath of empty marble
	// before the glass starts, even after the ±0.65 m row jitter.
	zStart := levelLeadIn + 2.0
	nRows := math.Max(1, (zEnd-zStart)/p.spacing)
	powers := 0
	row := 0
	cc := p.crystalChance
	if cc <= 0 {
		cc = defCrystalChance
	}
	pr := p.powerRows
	if pr <= 0 {
		pr = defPowerRows
	}
	if p.bigChance <= 0 {
		p.bigChance = defBigChance
	}
	for z := zStart; z < zEnd; z += p.spacing*(1.06-0.14*float64(row)/nRows) + (rng.Float64()*1.3 - 0.65) {
		prog := (z - zStart) / math.Max(1, zEnd-zStart)
		row++
		open := l.spawnCampaignRow(rng, p, z, prog, &powers)
		sp := p.spacing * (1.06 - 0.14*prog)
		if len(open) > 0 && rng.Float64() < cc {
			lane := open[rng.Intn(len(open))]
			value := crystalSmall
			big := false
			if rng.Float64() < p.bigChance {
				value, big = crystalBig, true
			}
			cy := -1.45 - rng.Float64()*0.72
			l.addCrystal(p.style, z+sp*0.52, lane, cy, value, big)
		}
		if row > 2 && row%pr == pr/2 && len(open) > 0 {
			lane := open[rng.Intn(len(open))]
			l.addPower(p.style, z+sp*0.24, lane, -1.5, p.power[powers%len(p.power)])
			powers++
		}
	}
	l.buildSetpiece(p.style, p.length, p.setpiece, rng)
}

// campaignBlocked ramps the lane count across one level: never fewer than two
// lanes of glass (an empty-feeling corridor is the one thing a Smash Hit clone
// cannot afford), and the first tenth of a level opens on the gentler count.
func campaignBlocked(base int, prog float64) int {
	b := base
	if b < 2 {
		b = 2
	}
	if prog < 0.10 && b > 2 {
		b--
	}
	return b
}

func (l *level) spawnCampaignRow(rng *rand.Rand, p genParams, z, prog float64, powers *int) []int {
	blocked := campaignBlocked(p.blocked, prog)
	lanes := rng.Perm(laneCount)
	occ := lanes[:blocked]
	open := lanes[blocked:]

	if len(p.specials) > 0 && rng.Float64() < p.specialChance {
		kind := p.specials[rng.Intn(len(p.specials))]
		switch kind {
		case "mover":
			l.addMover(p.style, z, rng)
			return open
		case "pendulum":
			l.addPendulum(p.style, z, rng, 0)
			return open
		case "gate":
			l.addGate(p.style, z, rng, rng.Float64()*2*math.Pi)
			return open
		case "pillar":
			l.addPillarRow(p.style, z, rng)
			return open
		case "core":
			l.addCoreTower(p.style, z)
			return open
		case "cross":
			if len(occ) > 0 {
				l.addCross(p.style, occ[0], z, rng.Float64()*math.Pi)
				occ = occ[1:]
			}
		case "lattice":
			if blocked >= 2 {
				l.addLattice(p.style, occ[0], occ[1], z, rng.Float64()*math.Pi)
				occ = occ[2:]
			}
		}
	}
	for _, lane := range occ {
		if p.blocked >= 2 && rng.Float64() < 0.26 {
			l.addBlock(p.style, lane, z, rng.Float64() < 0.34)
		} else {
			l.addPane(p.style, lane, z)
		}
	}
	return open
}

// buildSetpiece places the chapter's closing piece just before the level end.
func (l *level) buildSetpiece(zi int, length float64, kind string, rng *rand.Rand) {
	switch kind {
	case "harp":
		for _, z := range []float64{length - 26, length - 22.6, length - 19.2} {
			l.addPillarRow(zi, z, rng)
		}
	case "pendulum":
		for _, z := range []float64{length - 26.5, length - 23.6, length - 20.7} {
			l.addPendulum(zi, z, rng, 0)
			l.addPendulum(zi, z+0.9, rng, math.Pi)
		}
	case "lattice":
		for _, z := range []float64{length - 25.5, length - 20.5} {
			ph := rng.Float64() * math.Pi
			l.addLattice(zi, 0, 1, z, ph)
			l.addLattice(zi, 2, 3, z, ph+math.Pi*0.5)
		}
	case "core":
		l.addCoreTower(zi, length-25)
		l.addCoreTower(zi, length-18.5)
	case "gate":
		for i, z := range []float64{length - 27, length - 22.8, length - 18.4} {
			l.addGate(zi, z, rng, float64(i)*2.1)
		}
	}
}

// -- entity constructors -----------------------------------------------------

func (l *level) push(e *ent, obj, aux, hub *gfx3d.Object) *ent {
	e.alive = true
	e.curOff = e.off
	e.obj, e.aux, e.hub = obj, aux, hub
	if e.kind.glass() {
		l.spawned++
	}
	l.ents = append(l.ents, e)
	return e
}

func (l *level) addPane(zi, lane int, z float64) *ent {
	m := l.mats(zi)
	off := laneOff(lane)
	obj := &gfx3d.Object{Name: "glass", Mesh: l.w.mesh.paneGlass, Mat: m.glass, Pos: gfx3d.V3(pathX(z)+off, paneCY, z)}
	frame := &gfx3d.Object{Name: "frame", Mesh: l.w.mesh.paneFrame, Mat: m.frame, Pos: gfx3d.V3(pathX(z)+off, paneCY, z)}
	return l.push(&ent{kind: entPane, z: z, off: off, w: paneW, h: paneH, cy: paneCY}, obj, nil, frame)
}

func (l *level) addBlock(zi, lane int, z float64, tall bool) *ent {
	m := l.mats(zi)
	off := laneOff(lane)
	e := &ent{kind: entBlock, z: z, off: off, w: blockW, h: blockH, cy: blockCY}
	mesh := l.w.mesh.blockGlass
	if tall {
		e.kind = entStack
		e.h = stackH
		e.cy = stackCY
		mesh = l.w.mesh.stackGlass
	}
	obj := &gfx3d.Object{Name: "glass.block", Mesh: mesh, Mat: m.glass, Pos: gfx3d.V3(pathX(z)+off, e.cy, z)}
	return l.push(e, obj, nil, nil)
}

func (l *level) addCross(zi, lane int, z, phase float64) *ent {
	m := l.mats(zi)
	off := laneOff(lane)
	e := &ent{kind: entCross, z: z, off: off, w: crossW, h: crossH, cy: crossCY, rot: phase, spin: 2.6}
	a := &gfx3d.Object{Name: "glass.cross.a", Mesh: l.w.mesh.crossGlass, Mat: m.glass}
	b := &gfx3d.Object{Name: "glass.cross.b", Mesh: l.w.mesh.crossGlass, Mat: m.glassDark}
	hub := &gfx3d.Object{Name: "glass.cross.hub", Mesh: l.w.mesh.hub, Mat: m.frame}
	return l.push(e, a, b, hub)
}

// addLattice is the "百叶栅": two spinning crosses side by side in one row.
func (l *level) addLattice(zi, laneA, laneB int, z, phase float64) {
	l.addCross(zi, laneA, z, phase)
	l.addCross(zi, laneB, z, phase+math.Pi*0.25)
}

func (l *level) addMover(zi int, z float64, rng *rand.Rand) *ent {
	m := l.mats(zi)
	e := &ent{
		kind: entMover, z: z, off: 0, w: moverW, h: paneH, cy: paneCY,
		amp: halfW - moverW/2 - 0.05, freq: 0.9 + rng.Float64()*0.35,
		phase: rng.Float64() * 6.28,
	}
	obj := &gfx3d.Object{Name: "glass.mover", Mesh: l.w.mesh.moverGlass, Mat: m.glass}
	frame := &gfx3d.Object{Name: "frame.mover", Mesh: l.w.mesh.moverFrame, Mat: m.frame}
	return l.push(e, obj, nil, frame)
}

// addPendulum is the "沙漏摆": a tall pane hung from the ceiling, swinging
// across the whole corridor. extraPhase lets a setpiece put two out of step.
func (l *level) addPendulum(zi int, z float64, rng *rand.Rand, extraPhase float64) *ent {
	m := l.mats(zi)
	e := &ent{
		kind: entPendulum, z: z, off: 0, w: moverW, h: paneH, cy: paneCY,
		amp: pendAmp, freq: 1.0 + rng.Float64()*0.25,
		phase: rng.Float64()*6.28 + extraPhase,
	}
	obj := &gfx3d.Object{Name: "glass.pendulum", Mesh: l.w.mesh.moverGlass, Mat: m.glass}
	frame := &gfx3d.Object{Name: "frame.pendulum", Mesh: l.w.mesh.moverFrame, Mat: m.frame}
	return l.push(e, obj, nil, frame)
}

// addPillarRow is the "竖琴廊": a comb of thin glass rods across the corridor.
// Only the centre rod stands in the player's column; the others are score and
// spectacle, and one well-placed ball can take several.
func (l *level) addPillarRow(zi int, z float64, rng *rand.Rand) {
	m := l.mats(zi)
	for i := 0; i < pillarCount; i++ {
		off := -pillarStep*float64(pillarCount/2) + pillarStep*float64(i)
		zz := z + (rng.Float64()*2-1)*0.12
		e := &ent{kind: entPillar, z: zz, off: off, w: pillarW, h: pillarH, cy: paneCY}
		obj := &gfx3d.Object{Name: "glass.pillar", Mesh: l.w.mesh.pillarGlass, Mat: m.glass, Pos: gfx3d.V3(pathX(zz)+off, paneCY, zz)}
		frame := &gfx3d.Object{Name: "frame.pillar", Mesh: l.w.mesh.pillarFrame, Mat: m.frame, Pos: gfx3d.V3(pathX(zz)+off, paneCY, zz)}
		l.push(e, obj, nil, frame)
	}
}

// addGate is the "金环门": a full-width glass door that opens and closes on a
// clock. While open it is a ghost — a ring outline you can fly through.
func (l *level) addGate(zi int, z float64, rng *rand.Rand, phase float64) *ent {
	m := l.mats(zi)
	period := gatePeriod + (rng.Float64()*2-1)*0.5
	e := &ent{
		kind: entGate, z: z, off: 0, w: gateW, h: paneH, cy: paneCY,
		freq: 2 * math.Pi / period, phase: phase,
	}
	obj := &gfx3d.Object{Name: "glass.gate", Mesh: l.w.mesh.gateGlass, Mat: m.glass, Pos: gfx3d.V3(pathX(z), paneCY, z)}
	frame := &gfx3d.Object{Name: "frame.gate", Mesh: l.w.mesh.gateFrame, Mat: m.frame, Pos: gfx3d.V3(pathX(z), paneCY, z)}
	return l.push(e, obj, nil, frame)
}

// addCoreTower is the "晶簇塔": a three-by-three wall of glass blocks with a
// three-hit core in the middle. Break the core and the whole tower follows.
func (l *level) addCoreTower(zi int, z float64) {
	m := l.mats(zi)
	cx := pathX(z)
	core := &ent{kind: entCore, z: z, off: 0, w: coreW, h: coreH, cy: eyeY, hp: coreStartHP}
	cobj := &gfx3d.Object{Name: "glass.core", Mesh: l.w.mesh.coreGlass, Mat: m.glass, Pos: gfx3d.V3(cx, eyeY, z)}
	halo := &gfx3d.Object{Name: "glass.core.halo", Billboard: true, Mat: m.halo, Pos: gfx3d.V3(cx, eyeY, z), Scale: gfx3d.V3(1.9, 1.9, 0)}
	l.push(core, cobj, halo, nil)
	for _, dy := range []float64{-1.0, 0, 1.0} {
		for _, dx := range []float64{-1.05, 0, 1.05} {
			if dx == 0 && dy == 0 {
				continue
			}
			e := &ent{kind: entCoreBlock, z: z, off: dx, w: coreBlockW, h: coreBlockH, cy: eyeY + dy}
			o := &gfx3d.Object{Name: "glass.coreblock", Mesh: l.w.mesh.coreBlockGlass, Mat: m.glass, Pos: gfx3d.V3(cx+dx, eyeY+dy, z)}
			l.push(e, o, nil, nil)
		}
	}
	_ = m
}

func (l *level) addCrystal(zi int, z float64, lane int, cy float64, value int, big bool) *ent {
	m := l.mats(zi)
	off := laneOff(lane)
	e := &ent{kind: entCrystal, z: z, off: off, w: 0.36, h: 0.9, cy: cy, value: value, big: big, bob: l.w.rng.Float64() * 6.28}
	mesh := l.w.mesh.crystal
	if big {
		mesh = l.w.mesh.crystalBig
	}
	obj := &gfx3d.Object{Name: "crystal", Mesh: mesh, Mat: m.crystal}
	halo := &gfx3d.Object{
		Name: "crystal.halo", Billboard: true,
		Mat:   m.halo,
		Scale: gfx3d.V3(1.5, 1.5, 0),
	}
	return l.push(e, obj, halo, nil)
}

func (l *level) addPower(zi int, z float64, lane int, cy float64, pk powerKind) *ent {
	off := laneOff(lane)
	e := &ent{kind: entPower, z: z, off: off, w: 0.42, h: 0.9, cy: cy, power: pk, bob: l.w.rng.Float64() * 6.28}
	col := powerColor(pk)
	mat := gfx3d.Material{Texture: l.w.arts.orb, Color: col, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true}
	obj := &gfx3d.Object{Name: "power", Billboard: true, Mat: mat, Scale: gfx3d.V3(0.9, 0.9, 0)}
	halo := &gfx3d.Object{
		Name: "power.halo", Billboard: true,
		Mat:   gfx3d.Material{Texture: l.w.arts.glow, Color: col, Blend: gfx3d.BlendAdd, Smooth: true, Unlit: true},
		Scale: gfx3d.V3(2.1, 2.1, 0),
	}
	return l.push(e, obj, halo, nil)
}

func powerColor(p powerKind) color.RGBA {
	switch p {
	case powerSlow:
		return color.RGBA{176, 150, 255, 255}
	case powerInfinite:
		return color.RGBA{150, 240, 255, 255}
	case powerBlast:
		return color.RGBA{255, 170, 90, 255}
	case powerShield:
		return color.RGBA{255, 220, 112, 255}
	}
	return color.RGBA{255, 255, 255, 255}
}

// -- per-frame motion --------------------------------------------------------

// animate advances what moves: sliding panes, pendulums, spinning crosses,
// gate clocks, bobbing crystals, and keeps every entity's offset in sync.
func (l *level) animate(dt, t float64) {
	for _, e := range l.ents {
		if !e.alive {
			continue
		}
		switch e.kind {
		case entCross:
			e.rot += e.spin * dt
		case entMover, entPendulum:
			e.phase += e.freq * dt
			e.curOff = e.off + e.amp*math.Sin(e.phase)
		case entGate:
			e.phase += e.freq * dt
			open := math.Sin(e.phase) > gateOpenSin
			if open != e.ghost {
				e.ghost = open
				if e.obj != nil {
					e.obj.Hidden = open
				}
				if e.hub != nil {
					e.hub.Hidden = open
				}
			}
		case entCrystal, entPower:
			e.bob += dt
			e.curOff = e.off + math.Sin(t*0.8+e.bob)*0.16
		}
	}
}

// gateGhostAt reports whether a gate will be open `t` seconds from now.
func gateGhostAt(e *ent, t float64) bool {
	return math.Sin(e.phase+e.freq*t) > gateOpenSin
}

// touchedAt reports the first glass entity the player's column meets while the
// camera travels from zFrom to zTo.
func (l *level) touchedAt(zFrom, zTo float64) *ent {
	for _, e := range l.ents {
		if !e.blocks() {
			continue
		}
		if e.z >= zFrom-0.35 && e.z <= zTo+0.35 {
			return e
		}
	}
	return nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
