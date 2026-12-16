// Package vm is a small, deterministic bytecode virtual machine for level
// scripts: a script can loop, keep numbers, branch and hand the frame back.
//
// # Why this exists at all
//
// pkg/script deliberately has no interpreter: flags, numbers, conditions and
// actions are data, and data survives JSON and tests. That covers "is this flag
// set" and "do this thing". It does not cover the three shapes every level
// eventually asks for:
//
//	x = 0
//	while (x < 10) { x = x + 1; yield; }     // a cutscene that waits
//	if (kills >= 3 && !boss_dead) { ... }    // a rule with arithmetic in it
//
// Writing those as a data tree means inventing a scripting language out of
// structs — which is what this package is, only with the honesty of being one.
//
// # Why it does not become Lua
//
// A language nobody can debug is worse than no language. So the VM ships with
// the things that make a language debuggable instead of the things that make it
// powerful: a disassembler, a per-frame instruction budget, a step counter, a
// trace hook, and errors that carry the source line. There are no tables, no
// closures, no metatables, no dynamic code, and no way to reach the file system,
// the clock or a random source from a script. A script can only touch what its
// host hands it, and the host is a map of named functions.
//
// # Guarantees
//
// Same program, same inputs, same result: no map iteration reaches the stack, no
// floating-point ordering depends on time, and the only clock is the host's. A
// script that never yields cannot hang the game, because Run returns when its
// fuel is spent.
package vm
