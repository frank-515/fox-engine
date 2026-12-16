// Package i18n turns the settings screen's language row from a stored string into
// text that actually changes.
//
// It is deliberately thin. The catalogue lives in two JSON files compiled into the
// binary, the matching is golang.org/x/text's (already in the module graph), and
// formatting is x/text/message's printer — which is where "12,345" comes from
// without a hand-written thousands separator.
//
// The intended failure mode is at build time, not at run time: internal/i18ncheck
// compares every key the code asks for against both tables and refuses a build
// when a table is short one line. A missing key at run time therefore only happens
// in a binary that skipped the gate, and it falls back to Chinese rather than to
// "settings.volume" on a button.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

//go:embed assets/i18n/*.json
var files embed.FS

// DefaultLang is the language every unknown code falls back to. It is also the
// language the tables are written in first, so a half-finished translation is
// always half-English rather than half-empty.
const DefaultLang = "zh"

// langs is the supported set, in the order a language picker shows them. Adding
// one means adding assets/i18n/<code>.json; Langs is what i18ncheck walks.
var langs = []string{"zh", "en"}

type bundle struct {
	mu      sync.RWMutex
	tables  map[string]map[string]string
	tags    map[string]language.Tag
	matcher language.Matcher
	lang    string
	tag     language.Tag
	p       *message.Printer
}

var std = load()

func load() *bundle {
	b := &bundle{
		tables: map[string]map[string]string{},
		tags:   map[string]language.Tag{},
		lang:   DefaultLang,
	}
	var tags []language.Tag
	for _, code := range langs {
		data, err := files.ReadFile("assets/i18n/" + code + ".json")
		if err != nil {
			// The files are compiled in: a missing one is a broken build, and a
			// panic here names the file instead of showing empty buttons later.
			panic(fmt.Sprintf("i18n: %s.json is not embedded: %v", code, err))
		}
		var t map[string]string
		if err := json.Unmarshal(data, &t); err != nil {
			panic(fmt.Sprintf("i18n: %s.json does not parse: %v", code, err))
		}
		b.tables[code] = t
		tag := language.Make(code)
		b.tags[code] = tag
		tags = append(tags, tag)
	}
	b.matcher = language.NewMatcher(tags)
	b.set(DefaultLang)
	return b
}

func (b *bundle) set(code string) {
	if _, ok := b.tables[code]; !ok {
		code = DefaultLang
	}
	b.lang = code
	b.tag = b.tags[code]
	b.p = message.NewPrinter(b.tag)
}

// SetLang switches the language for every T after it. The code is matched the way
// a browser's Accept-Language would be, so "en-US" and "en_GB" both land on "en";
// anything unrecognised falls back to Chinese instead of panicking or blanking the
// screen.
func (b *bundle) SetLang(code string) {
	tag, _, conf := b.matcher.Match(language.Make(code))
	if conf == language.No {
		b.mu.Lock()
		b.set(DefaultLang)
		b.mu.Unlock()
		return
	}
	// Base, not String: the matcher answers "en-US" for "en-US", and the table is
	// named for the language, not for one region of it.
	base, _ := tag.Base()
	use := base.String()
	if _, ok := b.tables[use]; !ok {
		use = DefaultLang
	}
	b.mu.Lock()
	b.set(use)
	b.mu.Unlock()
}

// T is one translated, formatted line. Args are %d/%s/%v like fmt; integers go
// through the locale's printer, so a play time reads "12,345" in English and
// "12,345" in Chinese (both group by three — the difference is a comma in one and
// none in the other only for locales that ask for it).
func (b *bundle) T(key string, args ...any) string {
	b.mu.RLock()
	lang, p := b.lang, b.p
	b.mu.RUnlock()

	text, ok := b.tables[lang][key]
	if !ok {
		// Dead key in a translated table: answer in the source language rather than
		// in a key name. i18ncheck is what makes this branch unreachable.
		if text, ok = b.tables[DefaultLang][key]; !ok {
			return key
		}
	}
	if len(args) == 0 {
		return text
	}
	return p.Sprintf(text, args...)
}

// N formats a number in the current locale. It exists for the call sites that
// build a line themselves and only need the digits localised.
func (b *bundle) N(v any) string {
	b.mu.RLock()
	p := b.p
	b.mu.RUnlock()
	return p.Sprintf("%v", v)
}

func (b *bundle) Lang() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.lang
}

func (b *bundle) Tag() language.Tag {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.tag
}

// Keys is every key in a table, sorted: the gate and the tests both want a stable
// order to diff.
func (b *bundle) Keys(lang string) []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return keysOf(b.tables[lang])
}

func keysOf(t map[string]string) []string {
	out := make([]string, 0, len(t))
	for k := range t {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Langs lists the supported codes in picker order.
func (b *bundle) Langs() []string { return append([]string(nil), langs...) }

// NativeName is how a language names itself ("中文", "English"), which is the only
// label a picker may use: a player who cannot read the current language still has
// to find their own.
func NativeName(code string) string {
	switch code {
	case "en":
		return "English"
	case "zh":
		return "中文"
	}
	return code
}

// ---------------------------------------------------------------------------
// The package-level API: one process, one language.

// SetLang switches the language for the whole process.
func SetLang(code string) { std.SetLang(code) }

// T translates one line.
func T(key string, args ...any) string { return std.T(key, args...) }

// Key marks a key that is translated later rather than here: a table row whose
// line is chosen at runtime ("this modifier's name", "this action's label"). It
// returns its argument unchanged, because it is not a lookup — it exists so
// i18ncheck can see the literal. Without it, every word that reaches the screen
// through a variable reads as an orphan and the table gets trimmed by hand.
func Key(key string) string { return key }

// N formats a number in the current locale.
func N(v any) string { return std.N(v) }

// Lang is the current code ("zh", "en").
func Lang() string { return std.Lang() }

// Langs lists the supported codes.
func Langs() []string { return std.Langs() }

// Keys lists one table's keys, sorted. The gate uses it; so does a test that wants
// to prove the two tables agree.
func Keys(lang string) []string { return std.Keys(lang) }

// Snap is a copy of every table, for the gate: it compares what the code asks for
// against what the tables answer without re-reading the JSON itself.
func Snap() map[string]map[string]string {
	std.mu.RLock()
	defer std.mu.RUnlock()
	out := make(map[string]map[string]string, len(std.tables))
	for lang, t := range std.tables {
		cp := make(map[string]string, len(t))
		for k, v := range t {
			cp[k] = v
		}
		out[lang] = cp
	}
	return out
}
