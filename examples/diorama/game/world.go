// Package game is the 3D showcase: a fox statue on a pedestal, a crate loaded
// from an OBJ file, embers that always face the eye, a menu whose background
// keeps turning, and 3D drawn *inside* the widget layer — a cube icon in the top
// bar and a turntable preview in the exhibit panel.
//
// Nothing here is a special case in the engine: the scene is one gfx3d.World
// drawn into the whole canvas, the icons are gfx3d.Worlds drawn into the
// rectangles of ui.Custom nodes. Same renderer, same camera type, different
// rectangles.
package game

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/engine"
	"github.com/frank-515/fox-engine/pkg/gfx3d"
	"github.com/frank-515/fox-engine/pkg/light"
	"github.com/frank-515/fox-engine/pkg/render"
	"github.com/frank-515/fox-engine/pkg/text"
	"github.com/frank-515/fox-engine/pkg/ui"
)

// Logical canvas: the same 480x270 the other demos use, so the pixel font and
// the scale stay honest.
// The opening camera. Reset and the first frame share these numbers so that
// "put the view back" means the view the room opened with, not a near miss.
const (
	camYaw   = 0.55
	camPitch = 0.24
	camDist  = 8.6
)

const (
	viewW = 480
	viewH = 270
)

// crateOBJ is the prop loaded from disk, to prove the loader rather than only the
// primitives. The path is relative to the repository root, like fontPath.
const (
	crateOBJ   = "examples/diorama/assets/crate.obj"
	lanternGLB = "examples/diorama/assets/lantern.glb"
)

// Options configure the world.
type Options struct {
	// FontPath is the pixel font. Empty is an error, not a silent fallback.
	FontPath string
	// Deterministic feeds the clock a fixed delta so frame N is always the same
	// picture; a capture and a headless run then agree byte for byte.
	Deterministic bool
	// Devices samples the real mouse and keyboard. The window build sets it; a
	// headless host leaves it off.
	Devices bool
	// StartMenu opens on the title screen instead of the hall, so a screenshot of
	// the menu needs no scripted keypress first.
	StartMenu bool
	// StartTheme picks the opening skin by name; empty means the first preset.
	StartTheme string
	// StartItem selects an exhibit at frame 0: "fox", "crate" or "ember".
	StartItem string
	// NoEmbers starts with the billboards switched off, so a baseline can show
	// the room without them and a diff can prove they are what changed.
	NoEmbers bool
	// Bloom runs the room through the post chain: bright-pass, a half-resolution
	// blur, added back on top. The embers and the lantern glass are what it is
	// for — before R5 the only way to make them glow was to draw them brighter.
	Bloom bool
	// Lit puts a 2D light map over the room and a tiled normal map under it, so
	// the floor catches the light as a surface instead of as a flat picture. Off
	// by default: the old baselines have to stay byte-identical (D-376).
	Lit bool
}

// mode is which screen is in front.
type mode int

const (
	modeMenu mode = iota
	modeStage
)

func (m mode) String() string {
	if m == modeStage {
		return "stage"
	}
	return "menu"
}

// exhibits are the three things on show, in list order.
var exhibits = []string{"狐狸雕像", "木箱", "余烬"}

// exhibitKeys maps an option string to a row.
func exhibitIndex(name string) int {
	switch name {
	case "crate", "木箱":
		return 1
	case "ember", "余烬":
		return 2
	}
	return 0
}

// World is one running screen, stepped by hand or by Ebiten.
type World struct {
	opts  Options
	eng   *engine.Engine
	face  *text.Font
	scene *ui.Scene

	// hall is the room, previews are the little worlds the UI draws inside its
	// own rectangles. Same type, three different sizes.
	hall     *gfx3d.World
	iconCube *gfx3d.World
	iconCard *gfx3d.World
	preview  *gfx3d.World

	texGround, texCrate, texEmber *gfx3d.Texture
	foxMeshes                     [3]*gfx3d.Mesh
	crateMesh                     *gfx3d.Mesh
	// lantern is the glTF prop: an imported model, not a primitive built here.
	lantern *gfx3d.Asset

	frames int
	mode   mode
	fade   float64

	// camera and light, all driven by the world so a capture is reproducible.
	yaw, pitch, dist float64
	light, ambient   float64
	spin, embers     bool

	selected int
	last     string
	clicks   int

	// pointer is where the host last put the mouse, in logical pixels.
	pointer image.Point
	// drag3d is the orbit gesture: it starts on empty canvas and only there, so
	// dragging a window never spins the room.
	drag3d bool
	// pend holds input edges for the next frame, filled by SetAction.
	pend ui.Input
	// escDown and enterDown are edge states for the two keys the demo owns, so a
	// held key does not retrigger a transition every frame.
	escDown, enterDown bool

	stats gfx3d.Stats

	// animation phases, advanced from the frame counter so two runs agree.
	iconSpin    float64
	cardFlip    float64
	previewSpin float64
	emberPhase  float64

	statsLabel *ui.Node
	selLabel   *ui.Node
	menuPanel  *ui.Node
	hallPanels []*ui.Node
	iconA      *ui.Node
	iconB      *ui.Node
	previewBox *ui.Node

	actions []string

	// post is the bloom pipeline: the room renders into room, then the chain's
	// glow is drawn over it. Both are nil unless Options.Bloom asked for them, so
	// the old path stays the old path (D-368).
	post  *render.Chain
	room  *render.Target
	bloom int

	// lit is the light pipeline: room → lit → bloom → screen. The extra image
	// exists because the composite reads the room while it writes (D-372).
	lit     *render.Target
	lmap    *light.Map
	normals *ebiten.Image
	lights  int
}

// themeIndex resolves a preset name to its row, falling back to the first.
func themeIndex(name string) int {
	for i, t := range ui.Themes() {
		if t.Name == name {
			return i
		}
	}
	return 0
}

// NewWorld builds the scene and its engine.
func NewWorld(opts Options) (*World, error) {
	if opts.FontPath == "" {
		return nil, fmt.Errorf("diorama: a font path is required")
	}
	font, err := text.LoadFile(opts.FontPath, 12)
	if err != nil {
		return nil, fmt.Errorf("diorama: font: %w", err)
	}
	mesh, err := gfx3d.LoadOBJ(crateOBJ)
	if err != nil {
		return nil, fmt.Errorf("diorama: crate: %w", err)
	}

	w := &World{
		opts:      opts,
		face:      font,
		yaw:       camYaw,
		pitch:     camPitch,
		dist:      camDist,
		light:     0.55,
		ambient:   0.34,
		spin:      true,
		embers:    !opts.NoEmbers,
		crateMesh: mesh,
		selected:  exhibitIndex(opts.StartItem),
		actions: []string{
			"nav.up", "nav.down", "nav.left", "nav.right", "ui.confirm",
			"menu.enter", "menu.back", "cam.reset", "cam.spin", "light.next",
		},
	}
	if opts.StartMenu {
		w.mode = modeMenu
	} else {
		w.mode = modeStage
	}

	if w.lantern, err = gfx3d.LoadGLTF(lanternGLB); err != nil {
		return nil, fmt.Errorf("diorama: lantern: %w", err)
	}

	w.texGround = groundTexture()
	w.texCrate = crateTexture()
	w.texEmber = emberTexture()
	w.foxMeshes = foxStatue()

	w.buildHall()
	w.buildIcons()
	w.buildPreview()

	w.scene = ui.NewScene(viewW, viewH, ui.ThemeByIndex(themeIndex(opts.StartTheme)), font.Face(), font.LineHeight())
	w.buildUI()
	w.syncVisibility()
	w.refresh()

	if opts.Lit {
		// Half-resolution light map over the full canvas: the falloff has no detail
		// worth more, and the composite is one texture fetch per pixel either way.
		w.lit = render.NewTarget(viewW, viewH)
		w.lmap = light.NewMap(viewW/2, viewH/2, viewW, viewH)
		// A tiled bevel: 24px planks, strong enough that the lamp has something to
		// graze. Generated, so the demo ships no art it does not have.
		w.normals = light.NormalTile(viewW, viewH, 24, 9)
		w.lmap.SetNormals(w.normals, 0.85)
	}
	// The room target exists whenever anything needs to look at the finished room:
	// bloom extracts its glow, and the light composite reads it while writing a
	// second image (D-372). Without either, the hall draws straight to the screen
	// and this is the old path.
	if opts.Bloom || opts.Lit {
		w.room = render.NewTarget(viewW, viewH)
	}
	if opts.Bloom {
		// render.Bloom is bright-pass then two separable blurs at half resolution.
		// The bright pass keeps its threshold in the alpha channel, so drawing the
		// result over the room is additive in effect (only lit pixels land) without
		// needing an additive blend: dark pixels come back fully transparent.
		w.post = render.Bloom(0.5, 3.0)
	}

	eng := engine.New(engine.Config{
		Title:         "Fox Engine - Diorama",
		Width:         viewW,
		Height:        viewH,
		Deterministic: opts.Deterministic,
		// The demo owns Escape: it returns to the menu, it does not quit.
		NoQuitKey: true,
	})
	eng.Add(&screenModule{w: w})
	// F10 opens the one real settings screen. These demos draw their own panels on
	// purpose — a pause menu on top would be chrome over the exhibit — so they get
	// the settings page without the menu.
	eng.Add(demohost.NewKeysPage(viewW, viewH, nil))
	w.eng = eng
	return w, nil
}

// buildHall fills the 3D room once. Everything is placed in world units where
// y = 0 is the floor and "up" is negative y.
func (w *World) buildHall() {
	hall := gfx3d.New()
	hall.Ambient = w.ambient
	hall.Light = w.lightVector()

	hall.Add(&gfx3d.Object{
		Name: "floor",
		Mesh: gfx3d.Plane(30, 30, 15, 10),
		Mat:  gfx3d.Material{Texture: w.texGround},
	})

	// The pedestal: a slab and a lip, the lip slightly wider so the silhouette
	// reads at 480x270.
	hall.Add(&gfx3d.Object{
		Name: "pedestal",
		Mesh: gfx3d.Box(2.6, 0.9, 2.6),
		Mat:  gfx3d.Material{Color: color.RGBA{R: 62, G: 60, B: 74, A: 255}},
		Pos:  gfx3d.V3(0, -0.45, 0),
	})
	hall.Add(&gfx3d.Object{
		Name: "pedestal.lip",
		Mesh: gfx3d.Box(3.0, 0.18, 3.0),
		Mat:  gfx3d.Material{Color: color.RGBA{R: 84, G: 80, B: 98, A: 255}},
		Pos:  gfx3d.V3(0, -0.83, 0),
	})

	// The statue: three meshes, one per colour, all spinning about the same
	// origin so they turn as one piece.
	foxColours := [3]color.RGBA{
		{R: 214, G: 122, B: 62, A: 255},  // orange coat
		{R: 240, G: 226, B: 204, A: 255}, // cream chest, muzzle, tail tip
		{R: 74, G: 56, B: 48, A: 255},    // dark legs, nose, ear insides
	}
	foxNames := [3]string{"fox.coat", "fox.cream", "fox.dark"}
	for i := range w.foxMeshes {
		hall.Add(&gfx3d.Object{
			Name: foxNames[i],
			Mesh: w.foxMeshes[i],
			Mat:  gfx3d.Material{Color: foxColours[i]},
			Pos:  gfx3d.V3(0, -0.95, 0),
			Spin: 0.7,
		})
	}

	hall.Add(&gfx3d.Object{
		Name:  "crate",
		Mesh:  w.crateMesh,
		Mat:   gfx3d.Material{Texture: w.texCrate},
		Pos:   gfx3d.V3(2.6, -0.8, 1.4),
		Rot:   gfx3d.V3(0.55, 0, 0),
		Scale: gfx3d.V3(1.6, 1.6, 1.6),
	})

	// The lantern: a glTF model, hung off the floor on the left, with a real point
	// light inside it. This is the whole 3D story in one prop — an imported mesh
	// with a texture, a hierarchy flattened at load, and a lamp that falls off
	// with distance instead of a global brightness knob.
	lanternPos := gfx3d.V3(-2.45, -0.92, 1.5)
	for _, o := range w.lantern.AddTo(hall, "lantern") {
		o.Pos = lanternPos
		o.Scale = gfx3d.V3(1.35, 1.35, 1.35)
	}
	hall.Lights = append(hall.Lights, gfx3d.PointLight{
		Pos:   lanternPos,
		Color: color.RGBA{R: 255, G: 186, B: 120, A: 255},
		// A short reach keeps the falloff readable: the floor under the lantern is
		// warm, the far corner is not, and that gradient is what a point light buys
		// over a second global brightness knob.
		Radius:    4.6,
		Intensity: 1.75,
	})

	// Embers: billboards, unlit, so they glow regardless of the key light.
	for i := 0; i < 3; i++ {
		angle := float64(i) * 2 * math.Pi / 3
		hall.AddBillboard(
			fmt.Sprintf("ember.%d", i),
			w.texEmber,
			gfx3d.V3(math.Cos(angle)*2.9, -3.0, math.Sin(angle)*2.9),
			gfx3d.V2(0.8, 0.8),
			// Additive: an ember is light, not paint. It still depth-tests, so an
			// ember behind the statue is hidden by it.
			gfx3d.Material{Unlit: true, Blend: gfx3d.BlendAdd},
		)
	}

	w.hall = hall
}

// buildIcons makes the two tiny worlds the top bar shows: a cube and a card that
// turns over.
func (w *World) buildIcons() {
	w.iconCube = gfx3d.New()
	w.iconCube.Add(&gfx3d.Object{
		Name: "cube",
		Mesh: gfx3d.Cube(1),
		Mat:  gfx3d.Material{Color: color.RGBA{R: 236, G: 168, B: 92, A: 255}},
	})
	w.iconCube.Add(&gfx3d.Object{
		Name: "cube.edge",
		Mesh: gfx3d.Box(1.02, 0.12, 0.12),
		Mat:  gfx3d.Material{Color: color.RGBA{R: 120, G: 84, B: 48, A: 255}},
		Pos:  gfx3d.V3(0, 0.5, 0),
	})

	w.iconCard = gfx3d.New()
	w.iconCard.Add(&gfx3d.Object{
		Name: "card",
		Mesh: gfx3d.Quad(1, 1.3),
		Mat:  gfx3d.Material{Texture: w.texCrate, DoubleSided: true},
	})
}

// buildPreview fills the turntable world the exhibit panel draws.
func (w *World) buildPreview() {
	w.preview = gfx3d.New()
	w.preview.Ambient = 0.42
	w.refreshPreview()
}

// refreshPreview swaps the turntable's contents for the selected exhibit.
func (w *World) refreshPreview() {
	p := w.preview
	p.Clear()
	switch w.selected {
	case 1:
		p.Add(&gfx3d.Object{
			Name:  "preview.crate",
			Mesh:  w.crateMesh,
			Mat:   gfx3d.Material{Texture: w.texCrate},
			Scale: gfx3d.V3(1.7, 1.7, 1.7),
		})
	case 2:
		p.AddBillboard("preview.ember", w.texEmber, gfx3d.V3(0, 0, 0),
			gfx3d.V2(1.5, 1.5), gfx3d.Material{Unlit: true, Blend: gfx3d.BlendAdd})
	default:
		colours := [3]color.RGBA{
			{R: 214, G: 122, B: 62, A: 255},
			{R: 240, G: 226, B: 204, A: 255},
			{R: 74, G: 56, B: 48, A: 255},
		}
		// The statue's own frame stands on y=0 and rises to about -2.9, so the
		// turntable drops it by half its height to centre it in the panel. The
		// height is measured, not guessed: a constant here drifts the moment the
		// statue is retuned, and the panel then shows its chest and nothing else.
		_, top := statueBounds(w.foxMeshes)
		for i := range w.foxMeshes {
			p.Add(&gfx3d.Object{
				Name:  fmt.Sprintf("preview.fox.%d", i),
				Mesh:  w.foxMeshes[i],
				Mat:   gfx3d.Material{Color: colours[i]},
				Pos:   gfx3d.V3(0, -top/2, 0),
				Scale: gfx3d.V3(1, 1, 1),
			})
		}
	}
}

// previewCamera frames whatever the turntable holds.
func (w *World) previewCamera() gfx3d.Camera {
	dist := 5.2
	target := gfx3d.V3(0, 0, 0)
	if w.selected == 2 {
		dist, target = 1.9, gfx3d.V3(0, 0, 0)
	}
	// Three-quarters and slightly above, not dead-on: a fox seen from straight
	// ahead is a column with ears, because its silhouette depends on the muzzle
	// and the depth of the head, and both vanish head-on.
	return gfx3d.Orbit(target, w.previewSpin+0.5, 0.18, dist)
}

// lightVector turns the light slider into a direction: the sun goes round the
// room once as the slider crosses 0..1.
func (w *World) lightVector() gfx3d.Vec3 {
	a := w.light * 2 * math.Pi
	return gfx3d.V3(math.Sin(a), -1, math.Cos(a)).Normalize()
}

// camera is the hall's camera: fixed in the menu, under the player's thumb in
// the hall.
func (w *World) camera() gfx3d.Camera {
	target := gfx3d.V3(0, -3.0, 0)
	if w.mode == modeMenu {
		return gfx3d.Orbit(target, w.yaw*0.5+0.2, 0.24, 11.5)
	}
	return gfx3d.Orbit(target, w.yaw, w.pitch, w.dist)
}

// clampF keeps a value inside a range.
func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ---------------------------------------------------------------------------
// UI

// buildUI lays the screens out once. Every control reads the world through a
// closure, so a change is a refresh(), never a rebuild: that is what keeps a
// drag alive across a state change and what keeps the node names stable for the
// headless protocol.
func (w *World) buildUI() {
	s := w.scene

	// ---- top bar ---------------------------------------------------------
	s.Add(&ui.Node{Kind: ui.Panel, Name: "bar", Rect: image.Rect(6, 4, 474, 24), Text: "Fox Engine · 狐狸陈列室"})

	// Two 3D widgets in the bar. They are Custom nodes: the widget layer has no
	// idea a mesh exists, it only hands over a rectangle.
	w.iconA = &ui.Node{Kind: ui.Custom, Name: "bar.icon.cube", Rect: image.Rect(372, 8, 388, 22)}
	w.iconA.OnDraw = func(dst *ebiten.Image, r image.Rectangle) {
		w.iconCube.Draw(dst, r, gfx3d.Orbit(gfx3d.V3(0, 0, 0), w.iconSpin, 0.5, 2.4))
	}
	w.iconA.Hint = "一个 24 像素高的立方体，就是同一个渲染器"
	w.iconB = &ui.Node{Kind: ui.Custom, Name: "bar.icon.card", Rect: image.Rect(394, 8, 408, 22)}
	w.iconB.OnDraw = func(dst *ebiten.Image, r image.Rectangle) {
		w.iconCard.Objects[0].Rot = gfx3d.V3(w.cardFlip, 0, 0)
		w.iconCard.Draw(dst, r, gfx3d.Orbit(gfx3d.V3(0, 0, 0), 0, 0, 2.6))
	}
	w.iconB.Hint = "会翻面的卡片：两面都要画，所以它是双面的"
	s.Add(w.iconA, w.iconB)

	s.Add(ui.NewButton("bar.menu", "菜单", image.Rect(416, 8, 466, 22), func(*ui.Node) {
		w.openMenu()
	}).WithHint("回到标题画面（Esc 也行）"))

	// ---- light panel -----------------------------------------------------
	light := &ui.Node{Kind: ui.Panel, Name: "light", Rect: image.Rect(8, 30, 152, 132)}
	light.Add(
		&ui.Node{Kind: ui.Label, Name: "light.title", Text: "灯光", Rect: image.Rect(8, 6, 132, 20)},
		ui.NewSlider("light.angle", "阳光", image.Rect(8, 20, 136, 36), w.light, func(n *ui.Node) {
			w.light = n.Value
			w.hall.Light = w.lightVector()
			w.last = "阳光转到 " + n.Summary()
		}).WithHint("光源绕场一周：滑块从左到右是 360 度"),
		ui.NewSlider("light.ambient", "环境光", image.Rect(8, 40, 136, 56), w.ambient, func(n *ui.Node) {
			w.ambient = n.Value
			w.hall.Ambient = n.Value
			w.last = "环境光 " + n.Summary()
		}).WithHint("背光面的亮度下限，调到 0 就只剩硬边阴影"),
		ui.NewToggle("light.spin", "自动旋转", image.Rect(8, 60, 136, 78), w.spin, func(n *ui.Node) {
			w.spin = n.On
			w.last = "自动旋转 " + onOff(n.On)
			w.applySpin()
		}).WithHint("雕像和木箱自己转"),
		ui.NewToggle("light.embers", "显示余烬", image.Rect(8, 80, 136, 98), w.embers, func(n *ui.Node) {
			w.embers = n.On
			w.last = "余烬 " + onOff(n.On)
			w.applyEmbers()
		}).WithHint("关掉就只剩三件实物"),
	)
	s.Add(light)

	// ---- exhibit panel ---------------------------------------------------
	ex := &ui.Node{Kind: ui.Panel, Name: "exhibit", Rect: image.Rect(328, 30, 474, 232), Clip: true}
	s.Add(ex)
	ex.Add(&ui.Node{Kind: ui.Label, Name: "exhibit.title", Text: "展品", Rect: image.Rect(8, 6, 136, 20)})
	list := ui.NewList("exhibit.list", image.Rect(8, 20, 138, 78), exhibits, w.selected)
	list.Hint = "点一行看预览 · 上下键也行"
	list.Changed = func(n *ui.Node) { w.selectExhibit(n.Index) }
	list.Press = func(n *ui.Node) { w.selectExhibit(n.Index) }
	ex.Add(list)

	// The turntable: a frame drawn by the chrome, the 3D itself by a Custom node.
	ex.Add(&ui.Node{Kind: ui.Panel, Name: "exhibit.frame", Rect: image.Rect(14, 88, 132, 190)})
	w.previewBox = &ui.Node{Kind: ui.Custom, Name: "exhibit.preview", Rect: image.Rect(18, 92, 128, 186)}
	w.previewBox.OnDraw = func(dst *ebiten.Image, r image.Rectangle) {
		w.preview.Draw(dst, r, w.previewCamera())
	}
	w.previewBox.Press = func(*ui.Node) {
		w.previewSpin += 0.4
		w.last = "转一下预览"
	}
	w.previewBox.Hint = "点一下转 20 度"
	ex.Add(w.previewBox)

	w.selLabel = &ui.Node{Kind: ui.Label, Name: "exhibit.sel", Text: "", Rect: image.Rect(8, 192, 138, 206)}
	ex.Add(w.selLabel)

	// ---- bottom bar ------------------------------------------------------
	s.Add(&ui.Node{Kind: ui.Panel, Name: "foot", Rect: image.Rect(6, 236, 474, 264), Text: ""})
	w.statsLabel = &ui.Node{Kind: ui.Label, Name: "foot.stats", Text: "", Rect: image.Rect(12, 240, 250, 254)}
	s.Add(w.statsLabel)
	s.Add(&ui.Node{Kind: ui.Label, Name: "foot.hint", Text: "拖画面转视角 · 滚轮缩放 · Esc 菜单",
		Rect: image.Rect(256, 240, 470, 254), Disabled: true})

	// ---- the menu --------------------------------------------------------
	w.menuPanel = &ui.Node{Kind: ui.Panel, Name: "menu", Rect: image.Rect(96, 58, 384, 214)}
	s.Add(w.menuPanel)
	w.menuPanel.Add(
		&ui.Node{Kind: ui.Label, Name: "menu.title", Text: "狐狸陈列室", Rect: image.Rect(18, 14, 240, 34)},
		&ui.Node{Kind: ui.Label, Name: "menu.sub", Text: "Fox Diorama · 三件展品", Rect: image.Rect(18, 36, 260, 50), Disabled: true},
		&ui.Node{Kind: ui.Separator, Name: "menu.rule", Rect: image.Rect(18, 56, 270, 57)},
	)
	w.menuPanel.Add(ui.NewButton("menu.enter", "走进展厅", image.Rect(18, 64, 132, 88), func(*ui.Node) {
		w.enterHall()
	}).WithHint("Enter 也行"))
	w.menuPanel.Add(ui.NewButton("menu.about", "关于", image.Rect(18, 94, 90, 118), func(*ui.Node) {
		w.scene.Say("一个 480x270 的 3D 房间，没有 z-buffer，也没有着色器", 120)
		w.last = "关于"
	}))
	w.menuPanel.Add(ui.NewButton("menu.quit", "退出", image.Rect(18, 124, 90, 148), func(*ui.Node) {
		w.scene.Say("这是展厅，不是牢笼：按 Esc 回到这里就行", 120)
		w.last = "退出（没真退）"
	}))

	// The menu gets its own turntable cube, so the title screen already shows
	// that the 3D is live rather than a picture.
	menuIcon := &ui.Node{Kind: ui.Custom, Name: "menu.icon", Rect: image.Rect(176, 66, 276, 146)}
	menuIcon.OnDraw = func(dst *ebiten.Image, r image.Rectangle) {
		w.hall.Draw(dst, r, gfx3d.Orbit(gfx3d.V3(0, -2.6, 0), w.yaw*0.6+0.9, 0.28, 7.4))
	}
	w.menuPanel.Add(menuIcon)

	// Everything that belongs to the hall and not to the title screen. The bar
	// itself stays in both modes; its button and icons do not.
	w.hallPanels = []*ui.Node{light, ex, w.iconA, w.iconB}
}

// syncVisibility shows the panels of the current mode and hides the rest.
func (w *World) syncVisibility() {
	stage := w.mode == modeStage
	w.menuPanel.Hidden = stage
	for _, n := range w.hallPanels {
		if n != nil {
			n.Hidden = !stage
		}
	}
	// The title bar stays in both modes; its controls only make sense in the hall.
	if b := w.scene.Find("bar.menu"); b != nil {
		b.Hidden = !stage
	}
}

// refresh rewrites every node whose text depends on the world, and pushes the
// state into the 3D side. One function, called after any change.
func (w *World) refresh() {
	w.hall.Light = w.lightVector()
	w.hall.Ambient = w.ambient
	w.applySpin()
	w.applyEmbers()

	name := ""
	if w.selected >= 0 && w.selected < len(exhibits) {
		name = exhibits[w.selected]
	}
	if w.selLabel != nil {
		w.selLabel.Text = "选中：" + name
	}
	if w.statsLabel != nil {
		w.statsLabel.Text = fmt.Sprintf("三角 %d · 绘制 %d · 批次 %d", w.stats.Tris, w.stats.Drawn, w.stats.Batches)
	}
	w.syncVisibility()
}

// applySpin pushes the spin toggle into the objects that turn.
func (w *World) applySpin() {
	rate := 0.0
	if w.spin {
		rate = 0.7
	}
	for _, name := range []string{"fox.coat", "fox.cream", "fox.dark"} {
		w.hall.SetSpin(name, rate)
	}
	if o := w.hall.Get("crate"); o != nil {
		o.Spin = rate * 0.5
	}
}

// applyEmbers shows or hides the billboards.
func (w *World) applyEmbers() {
	for i := 0; i < 3; i++ {
		if o := w.hall.Get(fmt.Sprintf("ember.%d", i)); o != nil {
			o.Hidden = !w.embers
		}
	}
}

// selectExhibit picks a row of the list and rebuilds the turntable.
func (w *World) selectExhibit(i int) {
	if i < 0 || i >= len(exhibits) {
		return
	}
	w.selected = i
	w.refreshPreview()
	w.last = "选中 " + exhibits[i]
	if n := w.scene.Find("exhibit.list"); n != nil && n.Index != i {
		n.Index = i
	}
	w.refresh()
}

// enterHall and openMenu are the two transitions.
func (w *World) enterHall() {
	w.mode = modeStage
	w.fade = 1
	w.last = "走进展厅"
	w.refresh()
}

func (w *World) openMenu() {
	if w.mode == modeMenu {
		return
	}
	w.mode = modeMenu
	w.fade = 1
	w.last = "回到标题"
	w.refresh()
}

// resetCamera puts the view back where it started.
func (w *World) resetCamera() {
	w.yaw, w.pitch, w.dist = camYaw, camPitch, camDist
	w.last = "视角复位"
}

// onOff renders a bool the way the other demos do.
func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
}

// ---------------------------------------------------------------------------
// input

// Apply feeds one frame of intent into the scene and into the camera. The window
// adapter and the headless commands both end up here.
func (w *World) Apply(in ui.Input) *ui.Node {
	prev := w.pointer
	hit := w.scene.Update(in)

	// The orbit gesture starts on empty canvas, and only there: a press that
	// lands on a panel, a slider or a row belongs to that widget, even when the
	// hand keeps moving. The test is Hovered rather than the returned hit,
	// because Scene.Update reports a hit when a gesture *completes* — reading it
	// here would call every press "empty canvas" and spin the room behind a drag
	// that started on the exhibit list.
	if in.Pressed && w.scene.Hovered() == nil {
		w.drag3d = true
	}
	if in.Released {
		w.drag3d = false
	}
	if w.drag3d && in.Down && prev != (image.Point{}) && in.Mouse != prev {
		w.yaw += float64(in.Mouse.X-prev.X) * 0.012
		w.pitch = clampF(w.pitch+float64(in.Mouse.Y-prev.Y)*0.008, -0.25, 1.1)
	}
	if in.Wheel != 0 && !w.overList() {
		w.dist = clampF(w.dist-in.Wheel*0.55, 4.5, 16)
	}
	if hit != nil {
		w.clicks++
	}
	w.pointer = in.Mouse
	return hit
}

// overList reports whether the pointer is over a list, which owns the wheel.
func (w *World) overList() bool {
	h := w.scene.Hovered()
	return h != nil && (h.Kind == ui.List || (h.Parent != nil && h.Parent.Kind == ui.List))
}

// SetAction turns an action name into an input edge for the next frame.
func (w *World) SetAction(name string, down bool) error {
	if !down {
		return nil
	}
	switch name {
	case "nav.up":
		w.pend.KeyUp = true
	case "nav.down":
		w.pend.KeyDown = true
	case "nav.left":
		w.pend.KeyLeft = true
	case "nav.right":
		w.pend.KeyRight = true
	case "ui.confirm":
		w.pend.Activate = true
	case "menu.enter":
		w.enterHall()
	case "menu.back":
		w.openMenu()
	case "cam.reset":
		w.resetCamera()
	case "cam.spin":
		w.spin = !w.spin
		w.applySpin()
		w.last = "自动旋转 " + onOff(w.spin)
		w.refresh()
	case "light.next":
		w.light = math.Mod(w.light+0.25, 1)
		w.hall.Light = w.lightVector()
		w.last = "阳光转了 90 度"
		w.refresh()
	default:
		return fmt.Errorf("diorama: unknown action %q", name)
	}
	return nil
}

// Actions lists the accepted names.
func (w *World) Actions() []string { return w.actions }

// advance moves everything that depends on time: the fade, the menu's slow turn,
// the statue, the embers, the icon spins. Called once per frame from the module,
// never from two places.
func (w *World) advance(dt float64) {
	w.frames++
	if w.mode == modeMenu {
		// The title screen keeps turning without input, which is what makes it a
		// menu background rather than a still.
		w.yaw += dt * 0.24
	}
	if w.fade > 0 {
		w.fade -= dt / 0.26
		if w.fade < 0 {
			w.fade = 0
		}
	}
	w.animate(dt)
}

// animate turns the models.
func (w *World) animate(dt float64) {
	if dt <= 0 {
		dt = 1.0 / 60
	}
	w.hall.Tick(dt)
	w.iconSpin += dt * 0.9
	w.cardFlip += dt * 1.4
	w.previewSpin += dt * 0.5
	w.emberPhase += dt
	// A lantern that does not flicker reads as a plastic box. It rides the same
	// switch as the embers — "the room is alive" — because a light that keeps
	// breathing while everything else is stopped is exactly the kind of motion
	// that makes "the room holds still" untestable.
	if len(w.hall.Lights) > 0 {
		intensity := 1.7
		if w.embers {
			intensity += 0.25*math.Sin(w.emberPhase*7.3) + 0.08*math.Sin(w.emberPhase*17.1)
		}
		w.hall.Lights[0].Intensity = intensity
	}
	for i := 0; i < 3; i++ {
		if o := w.hall.Get(fmt.Sprintf("ember.%d", i)); o != nil {
			base := -3.0
			o.Pos.Y = base + math.Sin(w.emberPhase*1.6+float64(i)*2.1)*0.28
			o.Pos.X = math.Cos(float64(i)*2*math.Pi/3+w.emberPhase*0.6) * 2.9
			o.Pos.Z = math.Sin(float64(i)*2*math.Pi/3+w.emberPhase*0.6) * 2.9
		}
	}
}

// ---------------------------------------------------------------------------
// demohost.Game / demohost.UI

// Name identifies the demo in the protocol.
func (w *World) Name() string { return "diorama" }

// Size is the logical canvas.
func (w *World) Size() (int, int) { return viewW, viewH }

// SnapshotDoc is this demo's scene document.
//
// A struct, not a map: the field names are a promise to tools, and SnapshotKeys
// plus one test turns a rename into a failure instead of a silent zero.
type SnapshotDoc struct {
	Mode     string  `json:"mode"`
	Yaw      float64 `json:"yaw"`
	Pitch    float64 `json:"pitch"`
	Dist     float64 `json:"dist"`
	Light    float64 `json:"light"`
	Ambient  float64 `json:"ambient"`
	Spin     bool    `json:"spin"`
	Embers   bool    `json:"embers"`
	Objects  int     `json:"objects"`
	Tris     int     `json:"tris"`
	Drawn    int     `json:"drawn"`
	Culled   int     `json:"culled"`
	Pixels   int     `json:"pixels"`
	Occluded int     `json:"occluded"`
	Batches  int     `json:"batches"`
	// Lights is how many point lights the room carries and Gltf how many imported
	// glTF meshes it shows: both are facts a tool can assert on without reading
	// the source.
	Lights   int     `json:"lights"`
	Gltf     int     `json:"gltf"`
	Selected string  `json:"selected"`
	Last     string  `json:"last"`
	Clicks   int     `json:"clicks"`
	Frame    int     `json:"frame"`
	Fade     float64 `json:"fade"`
}

// SnapshotKeys is the promise the document makes to tools, sorted.
var SnapshotKeys = []string{
	"ambient", "batches", "clicks", "culled", "dist", "drawn", "embers", "fade",
	"frame", "gltf", "last", "light", "lights", "mode", "objects", "occluded",
	"pitch", "pixels", "selected", "spin", "tris", "yaw",
}

// Snapshot is the state an agent reads after a click or a drag.
func (w *World) Snapshot() (any, error) { return w.snapshotDoc(), nil }

func (w *World) snapshotDoc() SnapshotDoc {
	name := ""
	if w.selected >= 0 && w.selected < len(exhibits) {
		name = exhibits[w.selected]
	}
	return SnapshotDoc{
		Mode:     w.mode.String(),
		Yaw:      round3(w.yaw),
		Pitch:    round3(w.pitch),
		Dist:     round3(w.dist),
		Light:    round3(w.light),
		Ambient:  round3(w.ambient),
		Spin:     w.spin,
		Embers:   w.embers,
		Objects:  w.hall.Count(),
		Tris:     w.stats.Tris,
		Drawn:    w.stats.Drawn,
		Culled:   w.stats.Culled,
		Pixels:   w.stats.Pixels,
		Occluded: w.stats.Occluded,
		Batches:  w.stats.Batches,
		Lights:   len(w.hall.Lights),
		Gltf:     len(w.lantern.Meshes),
		Selected: name,
		Last:     w.last,
		Clicks:   w.clicks,
		Frame:    w.frames,
		Fade:     round3(w.fade),
	}
}

// Scene is the widget tree the dump and the gestures work on.
func (w *World) Scene() *ui.Scene { return w.scene }

// TakeInput returns the edges collected since the last frame and clears them.
func (w *World) TakeInput() ui.Input {
	in := w.pend
	w.pend = ui.Input{}
	return in
}

// Push feeds one frame of intent; Apply already remembers the pointer.
func (w *World) Push(in ui.Input) *ui.Node { return w.Apply(in) }

// Advance steps the engine and draws one frame.
func (w *World) Advance(dt float64) (int, error) {
	steps, err := w.eng.Step(dt)
	if err != nil {
		return steps, err
	}
	if w.eng.Render() == nil {
		return steps, fmt.Errorf("diorama: render failed: %w", w.eng.Err())
	}
	w.frames++
	return steps, nil
}

// Buffer is the canvas the last Advance drew into.
func (w *World) Buffer() *ebiten.Image { return w.eng.Buffer() }

// round3 keeps a float readable in JSON: three decimals is more precision than a
// camera orbit needs and far less than a float64 prints.
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// Reset rebuilds the screen's state, the visible mode included.
func (w *World) Reset() error {
	w.yaw, w.pitch, w.dist = camYaw, camPitch, camDist
	w.light, w.ambient = 0.34, 0.34
	w.spin, w.embers = true, true
	w.selected = 0
	w.last, w.clicks, w.fade = "", 0, 0
	w.mode = modeStage
	if w.opts.StartMenu {
		w.mode = modeMenu
	}
	w.pend = ui.Input{}
	w.pointer = image.Point{}
	w.refreshPreview()
	w.refresh()
	return nil
}

// Close releases the engine's modules.
func (w *World) Close() error { return w.eng.Close() }

// Freeze stops the world so a capture can photograph one exact frame.
func (w *World) Freeze() { w.eng.Freeze() }

// ---------------------------------------------------------------------------
// the UI layer as a protocol surface

// ---------------------------------------------------------------------------
// engine module

// screenModule draws the room and the widgets, and in a window translates the
// real devices into ui.Input.
type screenModule struct{ w *World }

func (m *screenModule) Name() string  { return "diorama.screen" }
func (m *screenModule) Priority() int { return 0 }

func (m *screenModule) Init(*engine.Ctx) error { return nil }

// Update is the whole per-frame life of the demo: input, then time.
//
// It lives in the module rather than in World.Step on purpose. The window loop
// calls module Update, and the headless host reaches the same method through
// Engine.Step, so there is exactly one code path and a capture cannot drift from
// what a player sees.
func (m *screenModule) Update(c *engine.Ctx) {
	w := m.w

	dt := c.Clock.DeltaTime
	if dt <= 0 {
		dt = c.Clock.FixedStep
	}
	w.advance(dt)
	w.lightFrame()

	if !w.opts.Devices {
		return
	}
	mx, my := c.Screen.ToLogical(ebiten.CursorPosition())
	in := ui.ReadInput(image.Pt(mx, my))

	// Escape and Enter are the demo's own, so they never reach the widget layer.
	// Both are edge-triggered: a held key must not restart a transition every
	// frame.
	esc := ebiten.IsKeyPressed(ebiten.KeyEscape)
	if esc && !w.escDown {
		w.openMenu()
	}
	w.escDown = esc

	enter := ebiten.IsKeyPressed(ebiten.KeyEnter)
	if enter && !w.enterDown && w.mode == modeMenu {
		w.enterHall()
	}
	w.enterDown = enter
	w.Apply(in)
}

// lightFrame queues this frame's lights. Two of them: a warm lamp over the
// exhibit, which is where the eye is, and a cold rim from the left so the normal
// map has a second direction to be lit from and the floor reads as a surface.
//
// The positions are canvas constants rather than world coordinates: the room is
// the whole screen at a fixed camera, so a light in scene pixels is already the
// light in the room. If the diorama ever gets a moving camera, this is the line
// that has to change.
func (w *World) lightFrame() {
	if w.lmap == nil {
		return
	}
	w.lmap.Clear()
	w.lmap.Add(light.Light{
		Kind: light.Point, X: float64(viewW) * 0.50, Y: float64(viewH) * 0.52,
		Radius: 150, Intensity: 1.2, Color: [3]float32{1.0, 0.84, 0.58},
	})
	w.lmap.Add(light.Light{
		Kind: light.Point, X: 38, Y: float64(viewH) * 0.36,
		Radius: 128, Intensity: 0.75, Color: [3]float32{0.44, 0.58, 1.0},
	})
	if err := w.lmap.Draw(); err != nil {
		w.lights = -1
		return
	}
	w.lights = w.lmap.Drawn()
}

func (m *screenModule) Draw(_ *engine.Ctx, dst *ebiten.Image) {
	w := m.w

	// A dusk sky, drawn from constants: a gradient in bands and a horizon line.
	dst.Fill(color.RGBA{R: 22, G: 20, B: 30, A: 255})
	bands := []color.RGBA{
		{R: 34, G: 30, B: 48, A: 255},
		{R: 44, G: 38, B: 58, A: 255},
		{R: 58, G: 48, B: 68, A: 255},
		{R: 74, G: 58, B: 76, A: 255},
	}
	for i, c := range bands {
		vector.DrawFilledRect(dst, 0, float32(i*22), viewW, 22, c, false)
	}
	vector.DrawFilledRect(dst, 0, 88, viewW, 2, color.RGBA{R: 122, G: 92, B: 96, A: 255}, false)

	// The room. One world, one camera, the whole canvas.
	if w.room != nil {
		// Draw into an offscreen image so the glow can be extracted from the
		// finished room rather than from each triangle: bloom is a property of the
		// picture, not of the geometry.
		w.room.Clear()
		w.stats = w.hall.Draw(w.room.Image(), image.Rect(0, 0, viewW, viewH), w.camera())
		// The light composite is a second image, never the same one: the shader
		// reads the room while it writes, and a texture cannot be both (D-372).
		src := w.room.Image()
		if w.lmap != nil && w.lit != nil {
			w.lit.Resize(viewW, viewH)
			if err := light.Composite(w.lit.Image(), src, w.lmap.Image(), 0.36); err == nil {
				src = w.lit.Image()
			}
		}
		dst.DrawImage(src, nil)
		if w.post != nil {
			w.post.Apply(dst, src, viewW, viewH)
			w.bloom++
		}
	} else {
		w.stats = w.hall.Draw(dst, image.Rect(0, 0, viewW, viewH), w.camera())
	}

	if w.mode == modeMenu {
		// The menu sits over a dimmed room: the backdrop is live, the reading is
		// calm.
		vector.DrawFilledRect(dst, 0, 0, viewW, viewH, color.RGBA{R: 8, G: 6, B: 14, A: 150}, false)
	}

	// The stats label is written after the 3D pass and before the widgets draw,
	// so the number on screen is the frame it belongs to.
	w.statsLabel.Text = fmt.Sprintf("三角 %d · 绘制 %d · 批次 %d", w.stats.Tris, w.stats.Drawn, w.stats.Batches)
	w.scene.Draw(dst)

	if w.fade > 0 {
		a := uint8(clampF(w.fade, 0, 1) * 255)
		vector.DrawFilledRect(dst, 0, 0, viewW, viewH, color.RGBA{R: 0, G: 0, B: 0, A: a}, false)
	}
}

// escDown is the edge state for Escape, kept on the World so the module has no
// hidden fields of its own.
//
// It lives here rather than in the module because Reset and the headless host
// both need to clear it.

// Add registers extra engine modules, the way the other demos take a capture hook.
func (w *World) Add(modules ...engine.Module) { w.eng.Add(modules...) }

// Run opens the window and blocks. The window build sets Options.Devices.
func (w *World) Run() error { return w.eng.Run() }
