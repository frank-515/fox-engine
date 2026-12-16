package prefab

import (
	"strings"
	"testing"
)

func crate() Def {
	return New("crate").
		Num("hp", 2).
		Num("damage", 1).
		Tag("sprite", "crate").
		Build()
}

func TestBuilderAndGetters(t *testing.T) {
	d := crate()
	if d.Name() != "crate" || d.Num("hp") != 2 || d.Tag("sprite") != "crate" {
		t.Fatalf("unexpected def: %+v", d)
	}
	if d.Num("missing") != 0 || d.Tag("missing") != "" {
		t.Fatal("missing fields must read as zero values")
	}
	if d.HasNum("missing") {
		t.Fatal("HasNum must be false for an unset field")
	}
	if got := len(d.Numbers()); got != 2 {
		t.Fatalf("Numbers() = %d entries, want 2", got)
	}
	// Empty keys are ignored, not registered as "".
	if b := New("x").Num("", 1).Tag("", "v"); len(b.Build().Numbers()) != 0 || len(b.Build().Tags()) != 0 {
		t.Fatal("empty keys must be dropped")
	}
}

func TestBuildReturnsACopy(t *testing.T) {
	b := New("x").Num("hp", 1)
	d1 := b.Build()
	d1.numbers["hp"] = 99
	if d2 := b.Build(); d2.Num("hp") != 1 {
		t.Fatal("Build must not hand out the builder's map")
	}
}

func TestDefineRequiresAName(t *testing.T) {
	r := NewRegistry()
	if err := r.Define(New("").Num("hp", 1).Build()); err == nil {
		t.Fatal("a nameless template must be rejected")
	}
}

func TestDefineReplacesAndGetReturnsACopy(t *testing.T) {
	r := NewRegistry()
	if err := r.Define(crate()); err != nil {
		t.Fatal(err)
	}
	if err := r.Define(New("crate").Num("hp", 5).Build()); err != nil {
		t.Fatal(err)
	}
	d, ok := r.Get("crate")
	if !ok || d.Num("hp") != 5 {
		t.Fatalf("redefine did not replace: %+v %v", d, ok)
	}
	d.numbers["hp"] = 42
	again, _ := r.Get("crate")
	if again.Num("hp") != 5 {
		t.Fatal("Get must return an independent copy")
	}
}

func TestOverrideMergesNumbersAndTags(t *testing.T) {
	r := NewRegistry()
	_ = r.Define(crate())
	_ = r.Define(New("moss").Num("hp", 1).Tag("sprite", "moss").Build())

	err := r.Override([]byte(`{
		"crate": {"numbers": {"hp": 4}, "tags": {"sprite": "crate_big"}},
		"moss":  {"numbers": {"hp": 2}}
	}`))
	if err != nil {
		t.Fatalf("override: %v", err)
	}
	c, _ := r.Get("crate")
	if c.Num("hp") != 4 || c.Num("damage") != 1 {
		t.Fatalf("numbers merge is wrong: %+v", c.Numbers())
	}
	if c.Tag("sprite") != "crate_big" {
		t.Fatalf("tag override lost: %q", c.Tag("sprite"))
	}
	m, _ := r.Get("moss")
	if m.Num("hp") != 2 || m.Tag("sprite") != "moss" {
		t.Fatalf("other template changed unexpectedly: %+v", m.Numbers())
	}
}

func TestOverrideRejectsUnknownTemplateAndLeavesTheRegistryAlone(t *testing.T) {
	r := NewRegistry()
	_ = r.Define(crate())

	err := r.Override([]byte(`{"crat": {"numbers": {"hp": 9}}}`))
	if err == nil || !strings.Contains(err.Error(), "unknown template") {
		t.Fatalf("err = %v, want an unknown-template error", err)
	}
	d, _ := r.Get("crate")
	if d.Num("hp") != 2 {
		t.Fatal("a rejected override must not touch existing templates")
	}
}

func TestOverrideRejectsUnknownNumbersAndTags(t *testing.T) {
	r := NewRegistry()
	_ = r.Define(crate())

	if err := r.Override([]byte(`{"crate": {"numbers": {"hpp": 1}}}`)); err == nil {
		t.Fatal("a mistyped number key must be rejected")
	}
	if err := r.Override([]byte(`{"crate": {"tags": {"sprtie": "x"}}}`)); err == nil {
		t.Fatal("a mistyped tag key must be rejected")
	}
	// A mixed document must be all-or-nothing: the good half must not land.
	err := r.Override([]byte(`{"crate": {"numbers": {"damage": 5}}, "nope": {"numbers": {"hp": 1}}}`))
	if err == nil {
		t.Fatal("expected an error")
	}
	if d, _ := r.Get("crate"); d.Num("damage") != 1 {
		t.Fatal("a rejected document wrote part of itself")
	}
}

func TestOverrideRejectsMalformedJSONAndUnknownFields(t *testing.T) {
	r := NewRegistry()
	_ = r.Define(crate())
	if err := r.Override([]byte(`{"crate": `)); err == nil {
		t.Fatal("truncated JSON must fail")
	}
	if err := r.Override([]byte(`{"crate": {"number": {"hp": 1}}}`)); err == nil {
		t.Fatal("an unknown section must fail")
	}
}

func TestOverrideEmptyIsANoOp(t *testing.T) {
	r := NewRegistry()
	_ = r.Define(crate())
	for _, doc := range []string{"", "  ", "{}"} {
		if err := r.Override([]byte(doc)); err != nil {
			t.Fatalf("%q: %v", doc, err)
		}
	}
}

func TestNamesAreSortedAndLenCounts(t *testing.T) {
	r := NewRegistry()
	_ = r.Define(New("crate").Build())
	_ = r.Define(New("arrow").Build())
	_ = r.Define(New("moss").Build())
	names := r.Names()
	want := []string{"arrow", "crate", "moss"}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("Names = %v, want %v", names, want)
		}
	}
	if r.Len() != 3 {
		t.Fatalf("Len = %d", r.Len())
	}
}
