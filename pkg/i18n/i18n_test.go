package i18n

import (
	"strings"
	"testing"
)

// The whole point of the package: a language switch changes what a caller reads,
// immediately and without rebuilding anything.
func TestSetLangChangesWhatTAnswers(t *testing.T) {
	defer SetLang(DefaultLang)

	SetLang("zh")
	if got := T("settings.title"); got != "设置" {
		t.Fatalf("zh title = %q, want 设置", got)
	}
	SetLang("en")
	if got := T("settings.title"); got != "Settings" {
		t.Fatalf("en title = %q, want Settings", got)
	}
	if Lang() != "en" {
		t.Fatalf("Lang = %q, want en", Lang())
	}
}

// A region-qualified code is not a new language: the matcher lands en-US on en.
func TestRegionCodesMatchTheirLanguage(t *testing.T) {
	defer SetLang(DefaultLang)
	for _, code := range []string{"en-US", "en_GB", "EN"} {
		SetLang(code)
		if Lang() != "en" {
			t.Fatalf("SetLang(%q) -> %q, want en", code, Lang())
		}
	}
}

// An unknown code must fall back to Chinese and must not panic or blank the UI:
// a settings file written by a newer build is the realistic source of one.
func TestUnknownLanguageFallsBackWithoutPanicking(t *testing.T) {
	defer SetLang(DefaultLang)
	SetLang("xx-YY")
	if Lang() != DefaultLang {
		t.Fatalf("Lang = %q, want %q", Lang(), DefaultLang)
	}
	if got := T("settings.title"); got != "设置" {
		t.Fatalf("title = %q, want 设置", got)
	}
}

// Two tables that disagree are the "half Chinese, half English screen" this
// feature exists to prevent; i18ncheck refuses a build, and this refuses a merge.
func TestBothTablesHaveTheSameKeys(t *testing.T) {
	zh, en := Keys("zh"), Keys("en")
	if len(zh) == 0 {
		t.Fatal("the zh table is empty (embedding is broken)")
	}
	if len(zh) != len(en) {
		t.Fatalf("zh has %d keys, en has %d", len(zh), len(en))
	}
	for i := range zh {
		if zh[i] != en[i] {
			t.Fatalf("key %d: zh %q vs en %q", i, zh[i], en[i])
		}
	}
}

// No key may be a label instead of a sentence: a table whose value is its own key
// is a table nobody translated.
func TestNoValueIsItsOwnKey(t *testing.T) {
	for lang, table := range Snap() {
		for k, v := range table {
			if v == "" {
				t.Fatalf("%s: %q is empty", lang, k)
			}
			if v == k {
				t.Fatalf("%s: %q is its own key", lang, k)
			}
		}
	}
}

// Formatting goes through the locale's printer, which is what makes a play time
// read as a number a person writes.
func TestNumbersFollowTheLocale(t *testing.T) {
	defer SetLang(DefaultLang)
	SetLang("en")
	if got := N(12345); got != "12,345" {
		t.Fatalf("en N(12345) = %q, want 12,345", got)
	}
	SetLang("zh")
	if got := T("save.slot", 3); !strings.Contains(got, "3") {
		t.Fatalf("zh slot line = %q", got)
	}
	SetLang("en")
	if got := T("save.minutes", 90); got != "90 min" {
		t.Fatalf("en minutes = %q, want 90 min", got)
	}
}

// A key that no table has comes back as itself rather than as an empty button, so
// a typo is visible on screen and greppable in a test run.
func TestAMissingKeyComesBackAsItself(t *testing.T) {
	if got := T("settings.there.is.no.such.row"); got != "settings.there.is.no.such.row" {
		t.Fatalf("missing key = %q", got)
	}
}
