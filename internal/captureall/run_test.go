package main

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRunKillableReturnsTheExitStatus(t *testing.T) {
	err := runKillable(exec.Command("sh", "-c", "exit 3"), time.Minute)
	if err == nil {
		t.Fatal("exit 3 must be an error")
	}
	if !strings.Contains(err.Error(), "exit status 3") {
		t.Fatalf("got %v, want an exit status error", err)
	}
}

func TestRunKillableKillsAHungChild(t *testing.T) {
	start := time.Now()
	err := runKillable(exec.Command("sh", "-c", "sleep 30"), 80*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "killed") {
		t.Fatalf("got %v, want a killed-by-timeout error", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("timeout took %s; the child was waited on instead of killed", took)
	}
}
