// Package ui is the engine's interface layer: one Scene, one tree of Nodes, one
// theme.
//
// # One door
//
// Up to v0.13 the package held two things side by side — an ebitenui wrapper with
// rich widgets that read the mouse itself, and a small self-driven control layer
// that took an Input value. A game had to pick one, and the two could never be
// tested the same way. v0.14 keeps the second and drops the first: ebitenui is no
// longer a dependency of the engine.
//
// # Three hosts, one click path
//
// Nothing in the package reads a device except input.go's ReadInput. A frame of
// intent arrives as an Input value, the scene decides what it hit, and the answer
// is the same whether the caller was a window, a headless protocol line, or a
// unit test. That is why `fox_headless_click` and a human's mouse can both drive
// the same menu.
//
// # Controls and chrome
//
// control.go owns what holds state and reacts: button, toggle, slider, options,
// list, slot, progress, separator and sprite. chrome.go owns what surrounds them:
// window frames, panel borders, the modal scrim, tooltips, the toast and the item
// a pointer carries. The two meet at Node and nowhere else, so restyling a frame
// never touches a control, and adding a control never touches a frame.
//
// # Tree, because windows and lists need it
//
// Node.Rect is relative to the parent. A floating window therefore moves by
// changing one rectangle, a list clips its rows without any bookkeeping, and a
// dialog is "a subtree" rather than "the nodes after index 7".
package ui
