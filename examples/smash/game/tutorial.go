package game

// The first level teaches by doing: three prompts that wait for the player to
// actually do the thing, then get out of the way. Nothing here pauses the run.

const tutDone = 3

var tutLines = [tutDone]string{
	"瞄准玻璃，按左键 / 空格发射钢球（每发消耗 1 颗）",
	"打碎玻璃不扣球，撞上没碎的玻璃才会 -10 颗",
	"蓝水晶 +1 颗、大水晶 +3 颗；连击 10 颗，下一发变成多重球",
}

// tutAdvance moves the tutorial forward over every step whose deed is done.
// Called once per run frame; cheap enough to be unconditional.
func (w *World) tutAdvance(dt float64) {
	if w.mode != modeCampaign || w.tutStep >= tutDone {
		return
	}
	w.tutT += dt
	for w.tutStep < tutDone {
		done := false
		switch w.tutStep {
		case 0:
			done = w.ballsFired > 0
		case 1:
			done = w.smashed > 0
		case 2:
			done = w.crystals > 0
		}
		if !done {
			break
		}
		w.tutStep++
		w.tutT = 0
	}
}

// tutLine is the prompt currently on screen, or "" when there is none.
func (w *World) tutLine() string {
	if w.mode != modeCampaign || !w.opts.TutorialOn() || w.tutStep >= tutDone || w.state != stateRun || w.paused {
		return ""
	}
	return w.tr("tut." + itoa(w.tutStep))
}
