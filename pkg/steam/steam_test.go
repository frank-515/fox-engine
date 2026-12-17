package steam

import "testing"

func TestCatalogIsUniqueAndWellFormed(t *testing.T) {
	if len(Achievements) != 24 {
		t.Fatalf("catalogue has %d entries, want 24", len(Achievements))
	}
	seen := map[string]bool{}
	for _, a := range Achievements {
		if a.API == "" || a.Title == "" || a.Desc == "" {
			t.Fatalf("incomplete achievement %+v", a)
		}
		if len(a.API) > 32 {
			t.Fatalf("API name %q longer than Steamworks' 32-char limit", a.API)
		}
		if seen[a.API] {
			t.Fatalf("duplicate API name %q", a.API)
		}
		seen[a.API] = true
	}
}

func TestNoopBehaviour(t *testing.T) {
	n := NewNoop()
	if n.Available() {
		t.Fatal("noop must report unavailable")
	}
	if !n.Unlock("ACH_FIRST_BREAK") {
		t.Fatal("first unlock must report true")
	}
	if n.Unlock("ACH_FIRST_BREAK") {
		t.Fatal("second unlock must report false")
	}
	n.SetStat("STAT_PANES", 42)
	if n.GetStat("STAT_PANES") != 42 {
		t.Fatal("stat not stored")
	}
	if n.Store() != nil {
		t.Fatal("noop store must succeed")
	}
	if n.UploadScore("endless", 120) {
		t.Fatal("noop cannot upload; score must stay queued")
	}
	if len(n.Scores) != 1 || n.Scores[0].Board != "endless" || n.Scores[0].Score != 120 {
		t.Fatalf("queued scores = %+v", n.Scores)
	}
	n.RunCallbacks()
	n.Shutdown()
	if platformOpen(0) == nil {
		t.Fatal("platformOpen returned nil")
	}
}
