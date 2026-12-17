package game

// Snapshot is what a capture, a headless host or a test reads to know the
// state without looking at pixels. Keep it plain JSON-able data.

import "math"

func (k entKind) String() string {
	switch k {
	case entPane:
		return "pane"
	case entBlock:
		return "block"
	case entStack:
		return "stack"
	case entCross:
		return "cross"
	case entMover:
		return "mover"
	case entPillar:
		return "pillar"
	case entPendulum:
		return "pendulum"
	case entGate:
		return "gate"
	case entCore:
		return "core"
	case entCoreBlock:
		return "core_block"
	case entCrystal:
		return "crystal"
	case entPower:
		return "power"
	}
	return "?"
}

func (w *World) stateName() string {
	switch w.state {
	case stateTitle:
		return "title"
	case stateSelect:
		return "select"
	case stateRun:
		return "run"
	case stateResult:
		return "result"
	case stateOver:
		return "over"
	case stateSettings:
		return "settings"
	case stateCredits:
		return "credits"
	}
	return "?"
}

// pageName is the high-level page the player is looking at: the state, or
// "pause" while the pause menu is open over a run / "settings" while it was
// opened from pause with the run still logically paused.
func (w *World) pageName() string {
	if w.paused && w.state == stateRun {
		return "pause"
	}
	return w.stateName()
}

func (w *World) Snapshot() (any, error) {
	ents := map[string]int{}
	for _, e := range w.lvl.ents {
		if e.alive {
			ents[e.kind.String()]++
		}
	}
	m := map[string]any{
		"game":            "splinter",
		"state":           w.stateName(),
		"mode":            w.mode.String(),
		"paused":          w.paused,
		"frames":          w.frames,
		"zone":            w.zone + 1,
		"zone_name":       w.style().name,
		"distance_m":      w.score(),
		"balls":           w.balls,
		"multiball":       w.multiball(),
		"combo":           w.combo,
		"crystals":        w.crystals,
		"smashed":         w.smashed,
		"best_m":          w.rec.Best,
		"best_combo":      w.bestCombo,
		"checkpoint_zone": w.continueZone() + 1,
		"power":           w.powerName(w.power),
		"power_s":         math.Round(w.powerT*100) / 100,
		"shots":           len(w.ballsInFlight),
		"shards":          len(w.shards),
		"entities":        ents,
		"chunks":          len(w.chunks),
		"aim":             []float64{math.Round(w.aim.X*10) / 10, math.Round(w.aim.Y*10) / 10},
		"unlocked":        w.progress.Unlocked,
		"medals":          append([]int(nil), w.progress.Medals...),
		"tutorial_step":   w.tutStep,
		"page":            w.pageName(),
		"lang":            w.lang,
		"menu_idx":        w.menuIdx,
		"pause_idx":       w.pauseIdx,
		"settings_page":   map[string]any{"tab": w.setTab, "row": w.setIdx, "rebinding": w.rebindAct},
		"achievements":    len(w.progress.Achievements),
		"pending_scores":  len(w.progress.PendingScores),
		"steam":           w.st != nil && w.st.Available(),
		"settings": map[string]any{
			"music": w.settings.MusicVol, "sfx": w.settings.SfxVol, "master": w.settings.MasterVol,
			"muted": w.settings.Muted,
			"shake": w.settings.Shake, "flash": w.settings.Flash,
			"display": string(w.settings.Mode), "width": w.settings.Width, "height": w.settings.Height,
			"render_scale": w.settings.RenderScale, "vsync": w.settings.VSync, "fps": w.settings.FPSLimit,
			"sensitivity": w.settings.Sensitivity, "invert_y": w.settings.InvertY,
			"deadzone": w.settings.PadDeadzone, "aim_assist": w.settings.AimAssist,
			"autofire": w.settings.AutoFire, "slow": w.settings.SlowMode,
			"units": w.settings.Units, "lang": w.settings.Lang,
			"bindings": w.settings.Bindings, "pad_bindings": w.settings.PadBindings,
		},
	}
	if w.mode == modeCampaign && w.def.ID != "" {
		m["level_id"] = w.def.ID
		m["level_name"] = w.def.Name
		m["chapter"] = w.def.Chapter + 1
		m["level_m"] = math.Round(w.def.Length*10) / 10
		m["smash_ratio"] = math.Round(w.levelRatio*1000) / 1000
		m["smash_pct"] = math.Round(w.smashPct()*10) / 10
		m["total_glass"] = w.totalGlass
		m["medal"] = w.levelMedal
	}
	switch w.mode {
	case modeDaily:
		m["daily_key"] = w.dailyKey
		m["daily_mod"] = w.daily.Name
		m["daily_best"] = w.progress.DailyBest[w.dailyKey]
	case modeZen:
		m["zen"] = true
	}
	return m, nil
}
