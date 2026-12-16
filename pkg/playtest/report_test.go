package playtest

import (
	"encoding/json"
	"strings"
	"testing"
)

func good() Report {
	return Report{
		Frames: 600, Duration: 10, FramesPerSecond: 60,
		Distance: 412.5, Jumps: 4, Dashes: 3, Shots: 120, Bullets: 8,
		DamageDealt: 96, DamageTaken: 12, Broken: 5, Deaths: 0,
		PeakEntities: 214, PeakContacts: 17, WorstStepMs: 1.9,
		Scene: "level", Build: "v0.9.0",
	}
}

func TestGoodRunHasNoViolations(t *testing.T) {
	min := Minimums{Frames: 300, Distance: 100, Shots: 50, Broken: 1, DamageDealt: 10, PeakEntities: 100, FramesPerSec: 30}
	if v := Check(good(), min); len(v) != 0 {
		t.Fatalf("a healthy run was rejected: %v", v)
	}
}

func TestSilentFailuresAreCaught(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*Report)
		want string
	}{
		{"no frames", func(r *Report) { r.Frames = 0 }, "frames"},
		{"nan position", func(r *Report) { r.NonFinite = 1 }, "non_finite"},
		{"escaped the level", func(r *Report) { r.OutOfWorld = 2 }, "out_of_world"},
		{"player froze", func(r *Report) { r.Stuck = 30 }, "stuck"},
	}
	for _, c := range cases {
		r := good()
		c.mut(&r)
		if v := Check(r, Minimums{}); len(v) == 0 || v[0].Field != c.want {
			t.Errorf("%s: violations = %v, want %s first", c.name, v, c.want)
		}
	}
}

func TestMinimumsAreEnforced(t *testing.T) {
	r := good()
	min := Minimums{Frames: 10000, Distance: 1000, Shots: 1000, Broken: 100, DamageDealt: 1000, PeakEntities: 1000, FramesPerSec: 120}
	got := map[string]bool{}
	for _, v := range Check(r, min) {
		got[v.Field] = true
	}
	for _, field := range []string{"frames", "distance", "shots", "broken", "damage_dealt", "peak_entities", "fps"} {
		if !got[field] {
			t.Errorf("%s was not enforced", field)
		}
	}
}

func TestZeroMinimumsAreNotChecks(t *testing.T) {
	r := good()
	r.Distance, r.Shots, r.Broken, r.DamageDealt = 0, 0, 0, 0
	if v := Check(r, Minimums{}); len(v) != 0 {
		t.Errorf("zero minimums rejected an otherwise clean run: %v", v)
	}
}

func TestViolationReadsLikeASentence(t *testing.T) {
	v := Violation{"distance", ">= 300", "12.5"}
	if v.String() != "distance: want >= 300, got 12.5" {
		t.Errorf("String() = %q", v.String())
	}
}

func TestReportJSONRoundTrips(t *testing.T) {
	in := good()
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	// The tool reads this file from another process: field names are a contract.
	for _, key := range []string{`"frames"`, `"distance"`, `"peak_entities"`, `"non_finite"`, `"out_of_world"`} {
		if !strings.Contains(string(data), key) {
			t.Errorf("report JSON is missing %s", key)
		}
	}
	var out Report
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out.Frames != in.Frames || out.Distance != in.Distance || out.Broken != in.Broken {
		t.Errorf("round trip lost data: %+v", out)
	}
}

func TestFloatFormattingIsShort(t *testing.T) {
	if ftoa(1.0/3.0) != "0.333" {
		t.Errorf("ftoa = %q", ftoa(1.0/3.0))
	}
	if ftoa(60) != "60" {
		t.Errorf("ftoa of an integer = %q", ftoa(60))
	}
}
