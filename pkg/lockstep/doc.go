// Package lockstep is the network layer: input-delayed lockstep with prediction
// and rollback, and a checksum exchange that says out loud when two machines
// disagree.
//
// Why lockstep and not "send the state": a game's state is the whole world, and
// sending it every tick costs bandwidth that grows with the level, not with what
// changed. Commands are tiny — four bytes and a tick number — and every peer
// already has the world. That is the whole trade: pay in determinism, save in
// bytes.
//
// Why prediction and not "wait for everyone": waiting turns latency into input
// lag, and at 60 Hz a 100 ms round trip is six ticks of lag on every keypress.
// So the local player's commands are applied immediately, remote commands are
// guessed (the last one, repeated), and when the real one arrives the world is
// rolled back to before that tick and re-simulated. The player feels nothing
// except the rare correction.
//
// What this package does not do, on purpose: it does not carry rendering, audio
// or UI state (they are derived), it does not decide who is authoritative (every
// peer is), and it does not hide a desync — a mismatch is reported with the tick
// and both hashes, because a silent desync is two players in different games.
package lockstep
