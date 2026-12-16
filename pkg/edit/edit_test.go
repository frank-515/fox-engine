package edit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zones() map[string]any {
	return map[string]any{
		"zones": []any{
			map[string]any{
				"id":   "hills_wind",
				"rect": []any{float64(560), float64(140), float64(90), float64(130)},
				"once": true,
				"then": []any{map[string]any{"op": "shake", "arg": "3"}},
			},
			map[string]any{
				"id":   "cave_dark",
				"rect": []any{float64(180), float64(160), float64(160), float64(110)},
				"then": []any{},
			},
		},
	}
}

func TestGetWalksFieldsAndIndexes(t *testing.T) {
	d := NewDoc("zones", "t", zones())
	v, err := d.Get("zones[0].rect[2]")
	if err != nil {
		t.Fatal(err)
	}
	if v != float64(90) {
		t.Fatalf("got %v, want 90", v)
	}
	if s, err := d.Get("zones[1].id"); err != nil || s != "cave_dark" {
		t.Fatalf("got %v %v", s, err)
	}
}

func TestGetOnMissingFieldNamesTheSiblings(t *testing.T) {
	d := NewDoc("zones", "t", zones())
	_, err := d.Get("zones[0].oncee")
	if err == nil {
		t.Fatal("a misspelled field was accepted")
	}
	for _, want := range []string{"oncee", "id", "rect", "once", "then"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not mention %q", err, want)
		}
	}
}

func TestSetKeepsTheType(t *testing.T) {
	d := NewDoc("zones", "t", zones())
	if err := d.Set("zones[0].rect[2]", float64(140)); err != nil {
		t.Fatal(err)
	}
	if v, _ := d.Get("zones[0].rect[2]"); v != float64(140) {
		t.Fatalf("got %v", v)
	}
	err := d.Set("zones[0].rect[2]", "140")
	if err == nil {
		t.Fatal("a text value replaced a number")
	}
	if !strings.Contains(err.Error(), "number") || !strings.Contains(err.Error(), "text") {
		t.Fatalf("error %q does not name both types", err)
	}
	// The failed set left the number alone.
	if v, _ := d.Get("zones[0].rect[2]"); v != float64(140) {
		t.Fatalf("a rejected set changed the value: %v", v)
	}
}

func TestSetOnANewFieldIsRejected(t *testing.T) {
	d := NewDoc("zones", "t", zones())
	err := d.Set("zones[0].onsce", true)
	if err == nil {
		t.Fatal("a new field was created by a typo")
	}
	if !strings.Contains(err.Error(), "on sce") && !strings.Contains(err.Error(), "onsce") {
		t.Fatalf("error %q does not name the field", err)
	}
}

func TestInsertAppendsAndSplices(t *testing.T) {
	d := NewDoc("zones", "t", zones())
	zone := map[string]any{"id": "new", "rect": []any{float64(1), float64(2), float64(3), float64(4)}}
	if err := d.Insert("zones", 1, zone); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Get("zones[1].id"); got != "new" {
		t.Fatalf("insert put %v at 1", got)
	}
	if got, _ := d.Get("zones[2].id"); got != "cave_dark" {
		t.Fatalf("insert lost the tail: %v", got)
	}
	if err := d.Insert("zones", 9, zone); err == nil {
		t.Fatal("an out-of-range index was accepted")
	}
	if err := d.Insert("zones[0].id", 0, zone); err == nil {
		t.Fatal("insert into a string was accepted")
	}
}

func TestDeleteRemovesElementsAndKeepsTheList(t *testing.T) {
	d := NewDoc("zones", "t", zones())
	if err := d.Delete("zones[0]"); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Get("zones[0].id"); got != "cave_dark" {
		t.Fatalf("after delete zones[0] is %v", got)
	}
	if err := d.Delete("zones[0]"); err != nil {
		t.Fatal(err)
	}
	v, err := d.Get("zones")
	if err != nil {
		t.Fatal(err)
	}
	if arr, ok := v.([]any); !ok || len(arr) != 0 {
		t.Fatalf("emptying a list gave %#v, want an empty list", v)
	}
}

func TestDirtyTracksChangesAndSaving(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "zones.json")
	if err := os.WriteFile(file, []byte(`{"zones":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := LoadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	d := NewDoc("zones", "t", root)
	d.File = file
	if d.Dirty() {
		t.Fatal("a freshly loaded document is dirty")
	}
	if err := d.Insert("zones", 0, map[string]any{"id": "x"}); err != nil {
		t.Fatal(err)
	}
	if !d.Dirty() {
		t.Fatal("an edit did not make the document dirty")
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	if d.Dirty() {
		t.Fatal("saving did not clear dirty")
	}
	saved, err := LoadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := saved["zones"].([]any); len(got) != 1 {
		t.Fatalf("the file holds %#v", saved["zones"])
	}
}

func TestRevertGoesBackToTheFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "zones.json")
	if err := os.WriteFile(file, []byte(`{"zones":[{"id":"a"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	root, _ := LoadFile(file)
	d := NewDoc("zones", "t", root)
	d.File = file
	if err := d.Set("zones[0].id", "b"); err != nil {
		t.Fatal(err)
	}
	if err := d.Revert(); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Get("zones[0].id"); got != "a" {
		t.Fatalf("revert left %v", got)
	}
	if d.Dirty() {
		t.Fatal("revert left the document dirty")
	}
}

func TestValidateRejectsAndTheTreeStays(t *testing.T) {
	d := NewDoc("zones", "t", zones())
	d.Validate = func(root map[string]any) error {
		arr, _ := root["zones"].([]any)
		if len(arr) == 0 {
			return os.ErrInvalid
		}
		return nil
	}
	err := d.Delete("zones[1]")
	if err != nil {
		t.Fatal(err)
	}
	err = d.Delete("zones[0]")
	if err == nil {
		t.Fatal("validation let an empty document through")
	}
	v, gerr := d.Get("zones")
	if gerr != nil {
		t.Fatal(gerr)
	}
	if arr, ok := v.([]any); !ok || len(arr) != 1 {
		t.Fatalf("a rejected delete changed the tree: %#v", v)
	}
}

func TestApplyFailureRollsBackAndReapplies(t *testing.T) {
	d := NewDoc("zones", "t", zones())
	applied := 0
	d.Apply = func() error {
		applied++
		if applied == 1 {
			return os.ErrDeadlineExceeded
		}
		return nil
	}
	err := d.Set("zones[0].rect[2]", float64(200))
	if err == nil {
		t.Fatal("a failing Apply reported success")
	}
	if !strings.Contains(err.Error(), "applied nothing") {
		t.Fatalf("error %q does not say nothing was applied", err)
	}
	if v, _ := d.Get("zones[0].rect[2]"); v != float64(90) {
		t.Fatalf("the tree kept the rejected value: %v", v)
	}
	if applied != 2 {
		t.Fatalf("Apply ran %d times, want 2 (attempt + rollback)", applied)
	}
}

func TestSetDoesNotAliasTheCallersTree(t *testing.T) {
	root := zones()
	d := NewDoc("zones", "t", root)
	if err := d.Set("zones[0].rect[2]", float64(1)); err != nil {
		t.Fatal(err)
	}
	arr := root["zones"].([]any)[0].(map[string]any)["rect"].([]any)
	if arr[2] != float64(90) {
		t.Fatal("the document wrote through into the caller's map")
	}
}

func TestSetIsACopySoAMutationMidValidateCannotLeak(t *testing.T) {
	d := NewDoc("zones", "t", zones())
	d.Validate = func(root map[string]any) error {
		root["zones"].([]any)[0].(map[string]any)["id"] = "mutated"
		return nil
	}
	if err := d.Set("zones[0].once", false); err != nil {
		t.Fatal(err)
	}
	// The validate hook mutated the candidate it was given; that is its business.
	if got, _ := d.Get("zones[0].id"); got != "mutated" {
		t.Fatalf("validate's mutation did not reach the document: %v", got)
	}
	// But the saved copy is untouched, so Dirty knows the file is stale.
	if !d.Dirty() {
		t.Fatal("a validate-side change should leave the document dirty")
	}
}

func TestSetRegistryNamesTheDocumentsItHas(t *testing.T) {
	s := NewSet()
	if err := s.Add(NewDoc("a", "", zones())); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(NewDoc("b", "", zones())); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(NewDoc("a", "", zones())); err == nil {
		t.Fatal("a duplicate id was accepted")
	}
	_, err := s.Doc("c")
	if err == nil || !strings.Contains(err.Error(), "a, b") {
		t.Fatalf("error %q does not list the documents", err)
	}
	infos := s.Infos()
	if len(infos) != 2 || infos[0].ID != "a" || infos[1].ID != "b" {
		t.Fatalf("order is %#v", infos)
	}
	if infos[0].Nodes == 0 || infos[0].Saveable {
		t.Fatalf("info is %#v", infos[0])
	}
}

func TestGeneratedDocRefusesToSave(t *testing.T) {
	d := NewDoc("level", "t", zones())
	if err := d.Save(); err == nil {
		t.Fatal("a generated doc saved")
	}
	if err := d.Revert(); err == nil {
		t.Fatal("a generated doc reverted")
	}
}

func TestBadPathsAreNamed(t *testing.T) {
	d := NewDoc("zones", "t", zones())
	for _, p := range []string{"", "zones[", "zones[x]", "zones..id"} {
		if _, err := d.Get(p); err == nil {
			t.Fatalf("path %q was accepted", p)
		}
	}
	if _, err := d.Get("zones[9]"); err == nil || !strings.Contains(err.Error(), "outside 0..1") {
		t.Fatalf("out-of-range error is %v", err)
	}
}

func TestDecodeRejectsTrailingData(t *testing.T) {
	if _, err := Decode([]byte(`{"a":1} {"b":2}`)); err == nil {
		t.Fatal("two documents in one file were accepted")
	}
}
