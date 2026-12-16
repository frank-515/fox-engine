package headless

import (
	"encoding/json"
	"fmt"
)

// ScreenInfo is the logical canvas and the window scale it was shown at.
type ScreenInfo struct {
	W     int `json:"w"`
	H     int `json:"h"`
	Scale int `json:"scale"`
}

// SceneFile is scene.json: one finished frame, described.
//
// Both writers of that file — the `frame` command and the game's own capture
// hook — produce this type, so "the picture next to the numbers" means the same
// thing whichever path made it. Before this there were two shapes: the command
// wrote the bare snapshot, the hook wrapped it in an envelope, and a tool that
// read a capture had to know which one it was looking at.
//
// The snapshot's fields live at the top level rather than under "state": the
// documented reads are scene.json["world"]["level"] (docs/ACCEPTANCE.md,
// docs/ASSETS.md), and a documented path that stops working is the kind of
// silent break this file exists to prevent. Reserved keys — game, frame, screen,
// ui — win over a snapshot field of the same name, so data cannot forge the
// envelope.
type SceneFile struct {
	// Game is the game's name, the same string "hello" reports.
	Game string `json:"game"`
	// Frame is the frame number the picture came from.
	Frame int `json:"frame"`
	// Screen is the logical canvas and the window scale it was shown at. Scale 0
	// means the writer did not know it (a host that never opened a scaled window).
	Screen ScreenInfo `json:"screen"`
	// UI is the widget tree, present only for a world with widgets.
	UI []UINode `json:"ui,omitempty"`
	// State is the world's typed snapshot: the same document the `state` command
	// returns, flattened into the object by MarshalJSON.
	State any `json:"-"`
}

// sceneReserved are the envelope's own keys; a snapshot cannot overwrite them.
var sceneReserved = map[string]bool{"game": true, "frame": true, "screen": true, "ui": true}

// MarshalJSON merges the snapshot into the envelope.
func (d SceneFile) MarshalJSON() ([]byte, error) {
	type envelope struct {
		Game   string     `json:"game"`
		Frame  int        `json:"frame"`
		Screen ScreenInfo `json:"screen"`
		UI     []UINode   `json:"ui,omitempty"`
	}
	head, err := json.Marshal(envelope{Game: d.Game, Frame: d.Frame, Screen: d.Screen, UI: d.UI})
	if err != nil {
		return nil, err
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(head, &out); err != nil {
		return nil, err
	}
	if d.State == nil {
		return json.Marshal(out)
	}
	raw, err := json.Marshal(d.State)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("scene state is not a JSON object: %w", err)
	}
	for k, v := range fields {
		if sceneReserved[k] {
			// Frame 0 means the writer did not know the frame number (a world with
			// no FrameNumber capability); the snapshot's own count is better than
			// a confident zero.
			if k == "frame" && d.Frame == 0 {
				out[k] = v
			}
			continue
		}
		out[k] = v
	}
	return json.Marshal(out)
}

// sceneOf describes a world as it stands. Everything optional is asked for
// through the capability chain, so a world behind a host describes itself too.
func (s *Session) sceneOf() (SceneFile, error) {
	w := s.World
	var doc SceneFile
	doc.Game = w.Name()
	if n, ok := As[interface{ FrameNumber() int }](w); ok {
		doc.Frame = n.FrameNumber()
	}
	if sz, ok := As[Sized](w); ok {
		doc.Screen.W, doc.Screen.H = sz.Size()
	}
	doc.Screen.Scale = s.WindowScale
	if ui, ok := As[Interactive](w); ok {
		doc.UI = ui.UINodes()
	}
	state, err := w.Snapshot()
	if err != nil {
		return doc, err
	}
	doc.State = state
	return doc, nil
}
