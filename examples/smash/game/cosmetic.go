package game

// Cosmetics: ten looks unlocked by medal points (bronze 1, silver 2, gold 3; a
// perfect campaign is 120). There is no equip screen yet — the newest unlocked
// piece of each family is simply worn, which means every medal a player earns
// can visibly change the game on the very next run.

type cosmetic struct {
	ID   string
	Name string
	Kind string // "ball" | "cross" | "trail" | "halo"
	At   int    // medal points needed
}

var cosmetics = []cosmetic{
	{"ball_gold", "钢球 · 镀金", "ball", 3},
	{"cross_cross", "准星 · 十字", "cross", 6},
	{"cross_thin", "准星 · 细环", "cross", 12},
	{"trail_gold", "拖尾 · 流金", "trail", 20},
	{"ball_rose", "钢球 · 玫瑰", "ball", 30},
	{"halo_warm", "光环 · 暖光", "halo", 42},
	{"trail_wide", "拖尾 · 宽幅", "trail", 56},
	{"ball_cyan", "钢球 · 青钢", "ball", 72},
	{"cross_star", "准星 · 星点", "cross", 90},
	{"halo_rainbow", "光环 · 流彩", "halo", 110},
}

// look is the set of cosmetic indices currently worn. Index 0 of each family is
// the default; cosmetics are listed in unlock order, so scanning forward and
// keeping the last unlocked one is enough.
type look struct {
	ball  int // 0 steel, 1 gold, 2 rose, 3 cyan
	cross int // 0 ring, 1 cross, 2 thin, 3 star
	trail int // 0 soft, 1 gold, 2 wide
	halo  int // 0 plain, 1 warm, 2 rainbow
}

func unlockedCosmetics(points int) int {
	n := 0
	for _, c := range cosmetics {
		if points >= c.At {
			n++
		}
	}
	return n
}

func lookFor(points int) look {
	l := look{}
	for _, c := range cosmetics {
		if points < c.At {
			continue
		}
		switch c.Kind {
		case "ball":
			l.ball++
		case "cross":
			l.cross++
		case "trail":
			l.trail++
		case "halo":
			l.halo++
		}
	}
	return l
}

// look returns what the player is wearing right now.
func (w *World) look() look { return lookFor(w.progress.medalPoints()) }
