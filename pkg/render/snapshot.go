package render

// SpriteInfo is one entry of a frame snapshot: plain data, no pointers, so it
// can be serialised into a scene dump without the renderer leaking its guts.
type SpriteInfo struct {
	// Name is the sprite's debug label, empty when unnamed.
	Name string `json:"name"`
	// Layer is the draw layer, lower draws first.
	Layer int `json:"layer"`
	// SortY is the depth key inside the layer.
	SortY float64 `json:"sortY"`
	// Pos is the world anchor the sprite was drawn at.
	Pos [2]float64 `json:"pos"`
	// Bounds is the world AABB: x, y, width, height.
	Bounds [4]float64 `json:"bounds"`
	// Culled is true when the camera could not see the sprite.
	Culled bool `json:"culled"`
	// Screen is the canvas AABB the sprite covered: x, y, width, height, with
	// the camera, pivot, rotation and pixel snapping already applied. This is
	// the rectangle a tool clicks on; Bounds is where the game thinks it is.
	// For a culled sprite it is where the sprite would have been.
	Screen [4]float64 `json:"screen"`
}
