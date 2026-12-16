-- demo: a crate every three seconds, at a place this script picks.
--
-- It is deliberately the smallest module that can change the game: no reads of
-- the world, one emit, and a random position. Everything it touches is declared
-- in module.json, and `deterministic` means math.random is not even present —
-- fox.rand comes from the game's seeded generator, so a captured frame repeats.

local acc = 0
local made = 0

function start()
  fox.log("demo: one crate every 3s")
end

function update(dt)
  acc = acc + dt
  if acc < 3 then
    return
  end
  acc = 0
  made = made + 1
  state.made = made
  -- 432 and 222 keep the crate inside the 480x270 field with a margin; the game
  -- clamps as well, because a script is not trusted to be right.
  fox.emit("crate", 24 + fox.rand() * 432, 24 + fox.rand() * 222)
end
