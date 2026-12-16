// Package gfx3d is a small 3D layer inside a 2D engine: enough for a rotating
// crate on a pedestal, a low-poly statue behind a menu, a cube icon inside a UI
// panel or a camera-facing sprite in a 3D crowd. Not a scene graph, not a shader
// pipeline, not a game engine.
//
// What it does: transforms triangles, culls back faces, clips at the near plane,
// shades each face with a Lambert term and one directional light, subdivides the
// triangles whose texture would smear under the affine mapping Ebiten uses,
// sorts back to front and hands the result to ebiten.DrawTriangles batched by
// texture.
//
// What it does not do: shadows, per-pixel lighting, a depth buffer, skeletal
// animation or GPU meshes. Depth is painter's algorithm on triangle centroids,
// which is right for convex props over a ground plane and wrong for two
// triangles that pierce each other. That trade is the point of "simple": on a
// 480x270 canvas drawn at 3x the difference is invisible, and the code stays
// small enough to read in an afternoon.
//
// Coordinates follow the 2D side: +X right, +Z away from the viewer, +Y down.
// The ground is the plane y = 0 and "above" is negative y, so a prop is placed
// at (x, 0, z) the way a sprite is placed at (x, y) and nothing has to be
// flipped when the two layers meet.
//
// Drawing into a rectangle rather than a whole image is what makes the same
// renderer serve a scene and a widget:
//
//	world.Draw(dst, image.Rect(0, 0, 480, 270), cam)   // the scene
//	world.Draw(dst, iconRect, gfx3d.Orbit(...))        // a 24x24 UI icon
package gfx3d
