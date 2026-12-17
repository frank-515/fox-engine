package game

// Input: keyboard, mouse and gamepad all feed the same held map the headless
// protocol drives. Bindings live in settings.json as portable names validated
// through pkg/input; the in-run controls are:
//
//	mouse / stick       aim
//	left click / Space  fire        (gamepad A / RT too)
//	Enter               confirm     (gamepad A)
//	Esc / P             back, pause (gamepad B / Start)
//	R                   retry       (gamepad X)
//	C                   continue    (gamepad Y)

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/frank-515/fox-engine/pkg/input"
)

// heldName maps a rebindable action to the key it sets in World.held.
func heldName(action string) string {
	switch action {
	case "move.left":
		return "left"
	case "move.right":
		return "right"
	case "move.up":
		return "up"
	case "move.down":
		return "down"
	case "confirm":
		return "enter"
	case "back", "pause":
		return "escape"
	}
	return action // fire, retry, continue
}

// heldNames lists the internal held keys, in edge-detection order.
var heldNames = []string{"left", "right", "up", "down", "fire", "enter", "escape", "retry", "continue", "tabprev", "tabnext"}

// actionKeyLabels returns the displayed keyboard binding(s) of an action.
func (w *World) actionKeyLabels(action string) string {
	keys := w.settings.Bindings[action]
	if len(keys) == 0 {
		return "-"
	}
	out := keys[0]
	for _, k := range keys[1:] {
		out += "/" + k
	}
	return out
}

// actionPadLabels returns the displayed gamepad binding(s) of an action.
func (w *World) actionPadLabels(action string) string {
	btn := w.settings.PadBindings[action]
	if len(btn) == 0 {
		return "-"
	}
	out := btn[0]
	for _, b := range btn[1:] {
		out += "/" + b
	}
	return out
}

// padDeadzone is the stick deadzone as a 0..1 fraction.
func (w *World) padDeadzone() float64 {
	return float64(clampInt(w.settings.PadDeadzone, 5, 50)) / 100
}

// firstGamepad returns the first connected standard gamepad, if any.
func firstGamepad() (ebiten.GamepadID, bool) {
	ids := ebiten.AppendGamepadIDs(nil)
	if len(ids) == 0 {
		return 0, false
	}
	return ids[0], true
}

// padButtonDown reports whether any connected gamepad holds the named button.
func padButtonDown(name string) bool {
	b, ok := input.ParseButton(name)
	if !ok {
		return false
	}
	ids := ebiten.AppendGamepadIDs(nil)
	for _, id := range ids {
		if ebiten.IsGamepadButtonPressed(id, b) {
			return true
		}
	}
	return false
}

// padAim returns the combined analog aim vector (-1..1 per axis): the left
// stick drives the coarse aim, the right stick the fine trim.
func (w *World) padAim() (x, y float64) {
	ids := ebiten.AppendGamepadIDs(nil)
	if len(ids) == 0 {
		return 0, 0
	}
	dz := w.padDeadzone()
	id := ids[0]
	ax := func(v float64) float64 {
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		if v > -dz && v < dz {
			return 0
		}
		// rescale past the deadzone so control is continuous.
		sign := 1.0
		if v < 0 {
			sign = -1
		}
		return sign * (absF(v) - dz) / (1 - dz)
	}
	lx := ax(ebiten.GamepadAxisValue(id, 0))
	ly := ax(ebiten.GamepadAxisValue(id, 1))
	rx := ax(ebiten.GamepadAxisValue(id, 2))
	ry := ax(ebiten.GamepadAxisValue(id, 3))
	return lx*0.75 + rx*0.45, ly*0.75 + ry*0.45
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// readInput fills World.held from the real devices when devices are enabled.
// Headless harnesses (Devices=false) drive the same map through SetAction.
func (w *World) readInput() {
	if !w.opts.Devices {
		return
	}
	for _, n := range heldNames {
		w.held[n] = false
	}
	// Keyboard through the binding table.
	for _, a := range actionOrder {
		for _, name := range w.settings.Bindings[a] {
			if k, ok := input.ParseKey(name); ok && ebiten.IsKeyPressed(k) {
				w.held[heldName(a)] = true
			}
		}
		for _, name := range w.settings.PadBindings[a] {
			if padButtonDown(name) {
				w.held[heldName(a)] = true
			}
		}
	}
	// Dpad always navigates as well, even if a player rebound the buttons:
	// menus should never become unreachable on a pad.
	for _, pair := range [][2]string{{"Left", "left"}, {"Right", "right"}, {"Up", "up"}, {"Down", "down"}} {
		if padButtonDown(pair[0]) {
			w.held[pair[1]] = true
		}
	}
	// Stick pushes count as directions (menus and aim keys).
	px, py := w.padAim()
	if px < -0.55 {
		w.held["left"] = true
	} else if px > 0.55 {
		w.held["right"] = true
	}
	if py < -0.55 {
		w.held["up"] = true
	} else if py > 0.55 {
		w.held["down"] = true
	}
	// Left/right tab keys for the settings / credits pages (not rebindable).
	if ebiten.IsKeyPressed(ebiten.KeyQ) {
		w.held["tabprev"] = true
	}
	if ebiten.IsKeyPressed(ebiten.KeyE) {
		w.held["tabnext"] = true
	}
	// Mouse: left button fires / clicks; position feeds aim elsewhere.
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		w.held["fire"] = true
	}
	// Logical pointer position for menu hover/click.
	w.mouseMoved = false
	if w.eng != nil && w.eng.Screen() != nil {
		mx, my := ebiten.CursorPosition()
		lx, ly := w.eng.Screen().ToLogical(mx, my)
		fx, fy := float64(lx), float64(ly)
		if fx != w.lastMX || fy != w.lastMY {
			w.mouseMoved = true
			w.lastMX, w.lastMY = fx, fy
		}
		w.mouseX, w.mouseY = fx, fy
		w.mouseOn = fx >= 0 && fy >= 0 && fx < viewW && fy < viewH
	}
}

// moveAimPad applies the analog sticks inside a run.
func (w *World) moveAimPad(dt float64) {
	ax, ay := w.padAim()
	if ax == 0 && ay == 0 {
		return
	}
	sens := float64(clampInt(w.settings.Sensitivity, 10, 100)) / 50
	sp := 300.0 * sens * dt
	w.aim.X += ax * sp
	if w.settings.InvertY {
		w.aim.Y -= ay * sp
	} else {
		w.aim.Y += ay * sp
	}
}

// startRebind begins listening for the next key or gamepad button.
func (w *World) startRebind(action string) {
	if action == "" {
		return
	}
	w.rebindAct = action
}

// finishRebind applies the captured key/button name to the action, saves and
// stops listening. It reports whether the name was a valid key or button.
func (w *World) finishRebind(name string) bool {
	if w.rebindAct == "" {
		return false
	}
	act := w.rebindAct
	if name == "Esc" || name == "Escape" {
		w.rebindAct = ""
		return false
	}
	if k, ok := input.ParseKey(name); ok {
		kn := input.KeyName(k)
		if kn == "" {
			return false
		}
		w.settings.Bindings[act] = []string{kn}
		w.rebindAct = ""
		w.commitSettings()
		return true
	}
	if b, ok := input.ParseButton(name); ok {
		bn := input.ButtonName(b)
		if bn == "" {
			return false
		}
		w.settings.PadBindings[act] = []string{bn}
		w.rebindAct = ""
		w.commitSettings()
		return true
	}
	return false
}

// pollRebind listens for the next physical key or pad button press.
func (w *World) pollRebind() {
	if w.rebindAct == "" || !w.opts.Devices {
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		w.rebindAct = ""
		return
	}
	for _, k := range inpututil.AppendJustPressedKeys(nil) {
		if name := input.KeyName(k); name != "" {
			w.finishRebind(name)
			return
		}
	}
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		for _, b := range inpututil.AppendJustPressedGamepadButtons(id, nil) {
			if name := input.ButtonName(b); name != "" {
				w.finishRebind(name)
				return
			}
		}
	}
}
