package main

// checkDiorama covers the 3D showcase.
//
// What can be asserted from outside is not "this looks three-dimensional" — it
// is the contract around it: a world with objects renders a picture, the camera
// moves only for gestures that belong to it, the widget layer still answers
// clicks on top of the 3D, and 3D drawn inside a widget follows that widget.

import (
	"fmt"
	"strings"

	"github.com/frank-515/fox-engine/pkg/headless"
)

func checkDiorama() {
	h := start("diorama", "-game", "diorama")
	defer h.stop()

	// Let the hall settle: render statistics only exist once a frame has been
	// drawn, so a snapshot taken at frame zero would read all zeroes.
	h.cmd(headless.Request{Cmd: "step", N: 10})

	// The hall: ten objects, a picture, and a camera.
	st := h.fresh()
	openYaw, openPitch, openDist := stateNum(st, "yaw"), stateNum(st, "pitch"), stateNum(st, "dist")
	objects := stateNum(st, "objects")
	drawn := stateNum(st, "drawn")
	tris := stateNum(st, "tris")
	ok("3d: the hall builds and draws its objects",
		objects >= 8 && tris > 100 && drawn > 0,
		fmt.Sprintf("objects=%v tris=%v drawn=%v", objects, tris, drawn))
	ok("3d: the hall opens in stage mode", stateStr(st, "mode") == "stage",
		fmt.Sprintf("mode=%q", stateStr(st, "mode")))

	// A drag on empty canvas orbits the room.
	yaw0 := stateNum(st, "yaw")
	pitch0 := stateNum(st, "pitch")
	rep := h.cmd(headless.Request{Cmd: "drag", X: 240, Y: 150, X2: 300, Y2: 175})
	st = h.fresh()
	yaw1 := stateNum(st, "yaw")
	pitch1 := stateNum(st, "pitch")
	ok("3d: dragging empty canvas orbits the camera",
		rep.OK && yaw1 != yaw0 && pitch1 != pitch0,
		fmt.Sprintf("yaw %v->%v pitch %v->%v err=%s", yaw0, yaw1, pitch0, pitch1, rep.Error))

	// A drag that starts on a widget is that widget's gesture, not the camera's.
	yaw0 = yaw1
	page := h.cmd(headless.Request{Cmd: "ui"})
	list := findUI(page.UI, "exhibit.list")
	if list == nil {
		fail("3d: the exhibit list is in the tree", fmt.Sprintf("%d widgets", page.Count))
		return
	}
	h.cmd(headless.Request{
		Cmd: "drag",
		X:   centerX(list.Rect), Y: centerY(list.Rect),
		X2: centerX(list.Rect) + 60, Y2: centerY(list.Rect) + 20,
	})
	st = h.fresh()
	ok("3d: a drag that starts on the list leaves the camera alone",
		stateNum(st, "yaw") == yaw1,
		fmt.Sprintf("yaw %v -> %v", yaw1, stateNum(st, "yaw")))

	// The wheel over the canvas zooms; over the list it scrolls instead.
	d0 := stateNum(h.fresh(), "dist")
	h.cmd(headless.Request{Cmd: "scroll", X: 240, Y: 150, DY: 3})
	d1 := stateNum(h.fresh(), "dist")
	ok("3d: the wheel over empty canvas zooms", d1 < d0, fmt.Sprintf("dist %v -> %v", d0, d1))
	h.cmd(headless.Request{Cmd: "scroll", X: centerX(list.Rect), Y: centerY(list.Rect), DY: 3})
	ok("3d: the wheel over the list does not zoom", stateNum(h.fresh(), "dist") == d1,
		fmt.Sprintf("dist %v -> %v", d1, stateNum(h.fresh(), "dist")))

	// Picking a row changes what the turntable holds, which is visible as a
	// different picture even though the room behind is unchanged.
	before := h.cmd(headless.Request{Cmd: "frame"}).Hash
	rep = h.cmd(headless.Request{Cmd: "click", X: centerX(list.Rect), Y: list.Rect[1] + 30})
	if !strings.HasPrefix(rep.Hit, "exhibit.") {
		fail("3d: clicking a list row selects it", fmt.Sprintf("hit=%q", rep.Hit))
	} else {
		sel := stateStr(h.fresh(), "selected")
		after := h.cmd(headless.Request{Cmd: "frame"}).Hash
		ok("3d: the selected exhibit changes the preview picture",
			sel != "狐狸雕像" && after != before,
			fmt.Sprintf("selected=%q hash %s -> %s", sel, before, after))
	}

	// The spin toggle is a widget that reaches into the 3D world.
	page = h.cmd(headless.Request{Cmd: "ui"})
	tg := findUI(page.UI, "light.spin")
	if tg == nil {
		fail("3d: the spin toggle is in the tree", "")
		return
	}
	h.cmd(headless.Request{Cmd: "click", X: centerX(tg.Rect), Y: centerY(tg.Rect)})
	// spin is a JSON bool, so it has to be compared as text, not through the
	// string helper (which would read an empty string out of a bool).
	if stateText(h.fresh(), "spin") != "false" {
		fail("3d: the spin toggle reaches the objects", h.state())
		return
	}

	// The embers bob on their own clock, so they have to go off before stillness
	// means anything: two toggles, two different reasons for the picture to move.
	page = h.cmd(headless.Request{Cmd: "ui"})
	if em := findUI(page.UI, "light.embers"); em != nil {
		h.cmd(headless.Request{Cmd: "click", X: centerX(em.Rect), Y: centerY(em.Rect)})
	}
	// Only the room is compared, cropped to the canvas between the two panels:
	// the preview turntable in the right-hand panel turns on purpose, and a full
	// frame would blame the room for it.
	room := headless.Clip{X: 160, Y: 34, W: 150, H: 190, Scale: 1}
	h.cmd(headless.Request{Cmd: "step", N: 5})
	off := h.cmd(headless.Request{Cmd: "frame", Clip: &room}).Hash
	h.cmd(headless.Request{Cmd: "step", N: 20})
	still := h.cmd(headless.Request{Cmd: "frame", Clip: &room}).Hash
	ok("3d: with spin and embers off, the room holds still for twenty frames",
		still == off && off != "" && stateText(h.fresh(), "embers") == "false",
		fmt.Sprintf("%s then %s", off, still))

	// The menu is a second screen, and the action path back is the demo's own.
	h.cmd(headless.Request{Cmd: "press", Action: "menu.back"})
	rep = h.cmd(headless.Request{Cmd: "step", N: 20})
	st = h.fresh()
	ok("3d: menu.back switches to the title screen", stateStr(st, "mode") == "menu",
		fmt.Sprintf("mode=%q err=%s", stateStr(st, "mode"), rep.Error))
	page = h.cmd(headless.Request{Cmd: "ui"})
	enter := findUI(page.UI, "menu.enter")
	ok("3d: the title screen offers a way in", enter != nil && enter.Enabled,
		fmt.Sprintf("%d widgets", page.Count))
	if enter != nil {
		h.cmd(headless.Request{Cmd: "click", X: centerX(enter.Rect), Y: centerY(enter.Rect)})
		h.cmd(headless.Request{Cmd: "step", N: 20})
		st = h.fresh()
		ok("3d: the button walks back into the hall", stateStr(st, "mode") == "stage",
			fmt.Sprintf("mode=%q", stateStr(st, "mode")))
	}

	// The 3D inside the widget layer has to follow the widget it is drawn in:
	// the preview sits inside the exhibit panel, so relayout moves it and the
	// picture changes with it.
	page = h.cmd(headless.Request{Cmd: "ui"})
	prev := findUI(page.UI, "exhibit.preview")
	if prev == nil {
		fail("3d: the preview is a custom widget", "")
		return
	}
	ok("3d: the preview is a custom node inside the panel",
		prev.Kind == "custom" && prev.Parent == "exhibit",
		fmt.Sprintf("kind=%q parent=%q", prev.Kind, prev.Parent))

	// Reset returns the demo to the state it opened in. The opening camera is read
	// from the live snapshot rather than written out here: a hard-coded 0.55/0.16
	// would have to be edited every time the hall is reframed, and the check would
	// then be asserting yesterday's taste instead of reset's contract.
	h.cmd(headless.Request{Cmd: "reset"})
	h.cmd(headless.Request{Cmd: "step", N: 3})
	after := h.fresh()
	ok("3d: reset restores the opening camera",
		stateNum(after, "yaw") == openYaw && stateNum(after, "pitch") == openPitch &&
			stateNum(after, "dist") == openDist && stateStr(after, "mode") == "stage",
		fmt.Sprintf("yaw=%v pitch=%v dist=%v mode=%q (opened at %v/%v/%v)",
			stateNum(after, "yaw"), stateNum(after, "pitch"), stateNum(after, "dist"),
			stateStr(after, "mode"), openYaw, openPitch, openDist))
	ok("3d: reset restores the selection and the toggles",
		stateStr(after, "selected") == "狐狸雕像" && stateText(after, "spin") == "true" &&
			stateText(after, "embers") == "true",
		fmt.Sprintf("selected=%q spin=%v embers=%v",
			stateStr(after, "selected"), stateText(after, "spin"), stateText(after, "embers")))

	// Two cold hosts on the same flags draw the same frame: the demo is
	// deterministic from a fixed seed, which is what makes the parity run and any
	// recorded baseline worth keeping.
	cold1 := runOnce("diorama-cold-a", 20, "-game", "diorama", "-exhibit", "ember")
	cold2 := runOnce("diorama-cold-b", 20, "-game", "diorama", "-exhibit", "ember")
	ok("3d: two cold hosts draw the same frame", cold1 == cold2 && cold1 != "",
		fmt.Sprintf("%s / %s", cold1, cold2))
}

// stateText reads any snapshot field as text, whatever its JSON type. Numbers,
// bools and strings all land here; only string fields should use stateStr.
func stateText(rep headless.Reply, key string) string {
	m, ok := rep.State.(map[string]any)
	if !ok {
		return ""
	}
	return fmt.Sprint(m[key])
}

// fresh asks for a snapshot on purpose. Gesture replies carry the outcome of
// the gesture, not the scene, so reading a field off the reply to a click or a
// drag silently yields zero — and comparing two zeroes looks like a pass.
func (h *host) fresh() headless.Reply {
	return h.cmd(headless.Request{Cmd: "state"})
}
