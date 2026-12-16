// Package netgame is the layer between pkg/lockstep and a game: a clock that
// keeps the simulation at a fixed rate, an input codec that fits a frame's
// intent into four bytes, and a lobby that turns "some people on a TCP port"
// into ready-to-run sessions with the same slot numbers on every peer.
//
// # What pkg/lockstep is, and what this package adds
//
// lockstep is the protocol: it takes commands per tick and a Sim, keeps peers in
// step, predicts, rolls back and shouts when two worlds drift apart. It knows
// nothing about time, about what a player pressed, or about how players find
// each other. Every game that used it would write those three things again.
//
// So this package is three small things and no policy:
//
//   - Clock turns an irregular frame delta into "run N ticks of 1/60 s", so the
//     simulation rate does not depend on the render rate.
//   - Input is the four-byte command: two axes and a button mask, encoded once
//     and decoded by the same code on every peer.
//   - Arena is a deterministic world small enough to read in one sitting: it is
//     the reference Sim, the thing the tests drive, and the thing a game copies
//     when it starts its own.
//   - Room is the lobby: a room code, slot assignment, a ready barrier, and then
//     the same connection carries the session.
//
// # What it deliberately does not do
//
// No matchmaking service, no NAT punch-through, no relay, no encryption, no
// reconnect into a running match, no server-side simulation. A "networked game"
// here means two to eight peers on a reachable address, one of them hosting. The
// rest is infrastructure, and pretending otherwise would be the kind of claim
// this repository keeps having to walk back.
package netgame
