package game

// Interface text lives in lang/*.json: ten locales, the same key set in every
// file, embedded into the binary. A missing key falls back to English and then
// to the key itself, so a typo shows up in testing rather than crashing.

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"strings"
	"sync"

	"github.com/frank-515/fox-engine/pkg/text"
)

//go:embed lang/*.json
var langFS embed.FS

var (
	langOnce   sync.Once
	langTables map[string]map[string]string
)

// supportedLangs lists the locale codes in menu order.
func supportedLangs() []string {
	return []string{"zh", "zh-Hant", "en", "ja", "ko", "fr", "de", "es", "pt", "ru"}
}

func loadLangTables() map[string]map[string]string {
	langOnce.Do(func() {
		langTables = map[string]map[string]string{}
		entries, err := langFS.ReadDir("lang")
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			code := strings.TrimSuffix(e.Name(), ".json")
			raw, err := langFS.ReadFile(path.Join("lang", e.Name()))
			if err != nil {
				continue
			}
			var tbl map[string]string
			if json.Unmarshal(raw, &tbl) == nil {
				langTables[code] = tbl
			}
		}
	})
	return langTables
}

// langTable returns the raw table for a locale (tests and diagnostics).
func langTable(code string) map[string]string {
	return loadLangTables()[code]
}

// setLang switches the interface language (normalized; unknown leaves it as is).
func (w *World) setLang(code string) {
	if c := normalizeLang(code); c != "" {
		w.lang = c
	}
}

// tr returns the localized string for key, formatted with args when given.
func (w *World) tr(key string, args ...any) string {
	tables := loadLangTables()
	tpl, ok := tables[w.lang][key]
	if !ok {
		tpl, ok = tables["en"][key]
		if !ok {
			tpl, ok = tables["zh"][key]
			if !ok {
				return key
			}
		}
	}
	if len(args) == 0 {
		return tpl
	}
	return fmt.Sprintf(tpl, args...)
}

// langOK reports whether a locale table exists.
func langOK(code string) bool {
	_, ok := loadLangTables()[code]
	return ok
}

// langLabel is the native name shown on the language tab.
func langLabel(code string) string {
	for i, c := range supportedLangs() {
		if c == code {
			return langNames()[i]
		}
	}
	return code
}

// dist formats a distance in the player's chosen unit.
func (w *World) dist(m int) string {
	if w.settings.Units == "ft" {
		ft := int(math.Round(float64(m) * 3.28084))
		return w.tr("unit.ft", ft)
	}
	return w.tr("unit.m", m)
}

// zoneName is the localized chapter/zone name.
func (w *World) zoneName(idx int) string {
	if idx < 0 || idx >= len(zoneStyles) {
		idx = 0
	}
	return w.tr("zone." + itoa(idx))
}

// levelName is the level's display name: its Chinese author-given name in
// Simplified Chinese, and the Latin subtitle everywhere else.
func (w *World) levelName(d levelDef) string {
	if w.lang == "zh" {
		return d.Name
	}
	return d.Latin
}

func modeKey(m gameMode) string {
	switch m {
	case modeCampaign:
		return "mode.campaign"
	case modeEndless:
		return "mode.endless"
	case modeDaily:
		return "mode.daily"
	case modeZen:
		return "mode.zen"
	}
	return "mode.campaign"
}

func (w *World) modeName(m gameMode) string { return w.tr(modeKey(m)) }

// powerKey maps a power to its localization key.
func powerKey(p powerKind) string {
	switch p {
	case powerSlow:
		return "power.slow"
	case powerInfinite:
		return "power.infinite"
	case powerBlast:
		return "power.blast"
	case powerShield:
		return "power.shield"
	}
	return ""
}

func (w *World) powerName(p powerKind) string {
	if k := powerKey(p); k != "" {
		return w.tr(k)
	}
	return ""
}

// dailyName/dailyDesc localize a daily modifier by its catalogue index.
func (w *World) dailyName(m dailyMod) string {
	return w.tr("daily." + itoa(m.Idx) + ".name")
}

func (w *World) dailyDesc(m dailyMod) string {
	return w.tr("daily." + itoa(m.Idx) + ".desc")
}

// speakable maps the menu labels through tr().
func (w *World) displayName() string { return w.tr("title.name") }

// localizedGlyphCheck reports every rune in every table that the font cannot
// draw. It is the per-language version of the old one-language font test.
func localizedGlyphCheck(f *text.Font) []string {
	var out []string
	tables := loadLangTables()
	for _, code := range supportedLangs() {
		tbl := tables[code]
		for key, val := range tbl {
			if miss := f.Missing(val); len(miss) > 0 {
				out = append(out, fmt.Sprintf("%s %s: %q", code, key, string(miss)))
			}
		}
	}
	return out
}
