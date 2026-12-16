-- beat: the "second" tick, which is the one a script uses for things that do not
-- need a frame (a timer, a weather change, a message). It counts in `state`, so
-- the count survives a reload of this file.

function update(dt)
  state.beats = (state.beats or 0) + 1
  if state.beats % 5 == 0 then
    fox.log("beat " .. state.beats)
  end
end
