package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestRunningAgents(t *testing.T) {
	names := []string{"default", "agent-b", "agent-c"}
	running := map[string]bool{"agent-b": true}

	got := runningAgents(names, func(name string) bool { return running[name] })
	want := []string{"agent-b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("runningAgents = %v, want %v", got, want)
	}

	if got := runningAgents(names, func(string) bool { return false }); len(got) != 0 {
		t.Fatalf("runningAgents with nothing running = %v", got)
	}
}

func TestWebuiVersionLabel(t *testing.T) {
	if got := webuiVersionLabel("v2026.11.10.4"); got != "v2026.11.10.4" {
		t.Fatalf("label = %q", got)
	}
	if got := webuiVersionLabel("  "); got != "unknown" {
		t.Fatalf("empty label = %q, want unknown", got)
	}
}

func TestProgressWriterDesktopMode(t *testing.T) {
	var buf bytes.Buffer
	pw := &progressWriter{
		Total:       1024 * 1024,
		Out:         &buf,
		DesktopMode: true,
		lastPercent: -1,
	}
	chunk := make([]byte, 64*1024)
	for i := 0; i < 16; i++ {
		if _, err := pw.Write(chunk); err != nil {
			t.Fatalf("Write %d: %v", i, err)
		}
	}
	pw.Finish()

	out := buf.String()
	if strings.Contains(out, "\r") {
		t.Fatalf("desktop mode should not emit carriage returns: %q", out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) == 0 {
		t.Fatal("expected structured progress lines")
	}
	last := lines[len(lines)-1]
	wantLast := "MYAAW_PROGRESS 1048576 1048576"
	if last != wantLast {
		t.Fatalf("last line = %q, want %q", last, wantLast)
	}
}

func TestProgressWriterTerminalModeThrottled(t *testing.T) {
	var buf bytes.Buffer
	pw := &progressWriter{
		Total:       1000 * 100,
		Out:         &buf,
		DesktopMode: false,
		lastPercent: -1,
	}
	// Write 1000 small chunks (10 per 1%); integer percent should print at most 101 times.
	chunk := make([]byte, 100)
	for i := 0; i < 1000; i++ {
		if _, err := pw.Write(chunk); err != nil {
			t.Fatalf("Write %d: %v", i, err)
		}
	}
	pw.Finish()

	out := buf.String()
	crCount := strings.Count(out, "\r")
	if crCount > 101 || crCount < 100 {
		t.Fatalf("carriage return count = %d, want 100..101", crCount)
	}
	if !strings.HasSuffix(out, "\n") {
		t.Fatalf("expected trailing newline from Finish(), got %q", out[len(out)-20:])
	}
}

func TestUpgradeRestartMarkerLifecycle(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if hasUpgradeRestartPending() {
		t.Fatal("marker should not exist initially")
	}
	markUpgradeRestartPending()
	if !hasUpgradeRestartPending() {
		t.Fatal("marker should exist after markUpgradeRestartPending")
	}
	clearUpgradeRestartPending()
	if hasUpgradeRestartPending() {
		t.Fatal("marker should be removed after clearUpgradeRestartPending")
	}
}
