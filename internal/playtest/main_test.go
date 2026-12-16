package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/frank-515/fox-engine/pkg/playtest"
)

// TestReportFromTheDemoFixture checks the exact shape the demo writes, so the tool
// and the game cannot drift apart into "the file parses but nothing is checked".
func TestReportFromTheDemoFixture(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "playtest.json")
	body := `{
  "frames": 300,
  "duration": 5,
  "fps": 48.1,
  "distance": 534.7,
  "shots": 34,
  "bullets": 5,
  "damage_dealt": 13,
  "broken": 6,
  "peak_entities": 209,
  "peak_contacts": 3,
  "worst_step_ms": 0.45,
  "non_finite": 0,
  "out_of_world": 0,
  "stuck": 0,
  "scene": "level"
}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rep playtest.Report
	if err := json.Unmarshal(data, &rep); err != nil {
		t.Fatalf("the demo's own report does not parse: %v", err)
	}
	min := playtest.Minimums{Frames: 280, Distance: 300, Shots: 20, Broken: 1, DamageDealt: 5, PeakEntities: 100, FramesPerSec: 20}
	if v := playtest.Check(rep, min); len(v) != 0 {
		t.Fatalf("the demo's own numbers fail the defaults: %v", v)
	}
	if rep.Scene != "level" || rep.PeakContacts != 3 || rep.WorstStepMs != 0.45 {
		t.Errorf("fields lost in decoding: %+v", rep)
	}
}
