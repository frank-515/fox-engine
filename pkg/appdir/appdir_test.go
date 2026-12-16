package appdir

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The overrides exist so a tool can point the mess at a scratch directory; if
// they stop working, every test run starts writing to the user's real folders.
func TestEnvOverridesWin(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv(EnvSupport, filepath.Join(scratch, "support"))
	t.Setenv(EnvLogs, filepath.Join(scratch, "logs"))
	t.Setenv(EnvRes, filepath.Join(scratch, "res"))

	sup, err := Support("Fox")
	if err != nil || sup != filepath.Join(scratch, "support") {
		t.Fatalf("Support = %q, %v", sup, err)
	}
	if _, err := os.Stat(sup); err != nil {
		t.Fatalf("Support directory was not created: %v", err)
	}
	logs, err := Logs("Fox")
	if err != nil || logs != filepath.Join(scratch, "logs") {
		t.Fatalf("Logs = %q, %v", logs, err)
	}
	if got := Resources(); got != filepath.Join(scratch, "res") {
		t.Fatalf("Resources = %q", got)
	}
}

// Two crashes must never land in the same folder, and the folder name must be
// readable by a human looking for "last night's".
func TestCrashDirIsTimestampedUnderSupport(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv(EnvSupport, scratch)

	now := time.Date(2026, 12, 17, 1, 30, 45, 0, time.UTC)
	got, err := CrashDir("Fox", now)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(scratch, "crash", "2026-12-17-013045")
	if got != want {
		t.Fatalf("CrashDir = %q, want %q", got, want)
	}
	if st, err := os.Stat(got); err != nil || !st.IsDir() {
		t.Fatalf("crash directory was not created: %v", err)
	}
}

// A binary outside a .app must still answer, and the answer must be the
// "Resources" directory beside it — the caller checks whether it exists.
func TestResourcesIsNextToTheExecutable(t *testing.T) {
	t.Setenv(EnvRes, "")
	exe, err := os.Executable()
	if err != nil {
		t.Skip("no executable path on this platform")
	}
	want := filepath.Join(filepath.Dir(filepath.Dir(exe)), "Resources")
	if got := Resources(); got != want {
		t.Fatalf("Resources = %q, want %q", got, want)
	}
}

// Without the env var the macOS answer is the Library folder; on other systems a
// test runner still has to get a usable path, not an error.
func TestDefaultPathsAreUnderHome(t *testing.T) {
	t.Setenv(EnvSupport, "")
	t.Setenv(EnvLogs, "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	sup, err := Support("FoxTest")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sup, home) {
		t.Fatalf("Support = %q, not under %q", sup, home)
	}
	if runtime.GOOS == "darwin" && !strings.Contains(sup, "Library/Application Support") {
		t.Fatalf("macOS path is not the Library one: %q", sup)
	}
	_ = os.Remove(sup)
}

// A log file that never rotates fills a disk; one that rotates wrong loses the
// line right before the crash.
func TestOpenLogRotatesAndKeepsTheTail(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv(EnvLogs, scratch)

	first, err := OpenLog("Fox", "fox", 3)
	if err != nil {
		t.Fatal(err)
	}
	first.Write([]byte("line from run 1\n"))
	first.Close()

	second, err := OpenLog("Fox", "fox", 3)
	if err != nil {
		t.Fatal(err)
	}
	second.Write([]byte("line from run 2\n"))
	second.Close()

	// Run 2 is the live file; run 1 moved to .1.
	live, err := os.ReadFile(filepath.Join(scratch, "fox.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(live), "run 2") {
		t.Fatalf("live log = %q", live)
	}
	old, err := os.ReadFile(filepath.Join(scratch, "fox.log.1"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(old), "run 1") {
		t.Fatalf("rotated log = %q", old)
	}

	// keep=1 means the previous session is dropped, not appended to.
	third, err := OpenLog("Fox", "fox", 1)
	if err != nil {
		t.Fatal(err)
	}
	third.Close()
	if _, err := os.Stat(filepath.Join(scratch, "fox.log.1")); err == nil {
		t.Fatal("keep=1 left a rotated file behind")
	}
}
