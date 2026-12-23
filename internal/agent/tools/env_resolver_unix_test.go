//go:build !windows

package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func resetUserPathState(t *testing.T) {
	t.Helper()
	origProbe := probeLoginShellPathFn
	origNow := nowFunc
	t.Cleanup(func() {
		userPathMu.Lock()
		userPath = ""
		userPathResolved = false
		userPathLastAttempt = time.Time{}
		probeLoginShellPathFn = origProbe
		nowFunc = origNow
		userPathMu.Unlock()
	})

	userPathMu.Lock()
	userPath = ""
	userPathResolved = false
	userPathLastAttempt = time.Time{}
	userPathMu.Unlock()
}

func TestResolveUserPathRetriesAfterCooldownAndCachesSuccess(t *testing.T) {
	resetUserPathState(t)

	home := t.TempDir()
	nvmBin := filepath.Join(home, ".nvm", "versions", "node", "v24.14.1", "bin")
	if err := os.MkdirAll(nvmBin, 0o755); err != nil {
		t.Fatalf("mkdir nvm bin: %v", err)
	}
	npxPath := filepath.Join(nvmBin, "npx")
	if err := os.WriteFile(npxPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake npx: %v", err)
	}

	t.Setenv("HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")

	now := time.Date(2026, 12, 23, 14, 56, 52, 0, time.UTC)
	nowFunc = func() time.Time { return now }

	probeCalls := 0
	shouldSucceed := false
	probeLoginShellPathFn = func() (string, bool) {
		probeCalls++
		if !shouldSucceed {
			return "", false
		}
		return "/custom/login/bin:" + nvmBin + ":/usr/bin:/bin", true
	}

	// 1. First probe fails: fallback PATH still includes ~/.nvm/.../bin so npx resolves immediately.
	first := resolveUserPath()
	if probeCalls != 1 {
		t.Fatalf("expected 1 probe call, got %d", probeCalls)
	}
	if !strings.Contains(first, nvmBin) {
		t.Fatalf("expected fallback PATH to contain %q, got %q", nvmBin, first)
	}
	if got := ResolveCommand("npx"); got != npxPath {
		t.Fatalf("expected ResolveCommand(npx)=%q via fallback PATH, got %q", npxPath, got)
	}

	// 2. Within cooldown window: should not re-probe shell.
	now = now.Add(userPathRetryCooldown - time.Second)
	_ = resolveUserPath()
	if probeCalls != 1 {
		t.Fatalf("expected cooldown to skip re-probe, got %d probe calls", probeCalls)
	}

	// 3. After cooldown window: retries and succeeds, then caches permanently.
	shouldSucceed = true
	now = now.Add(2 * time.Second)
	recovered := resolveUserPath()
	if probeCalls != 2 {
		t.Fatalf("expected retry probe after cooldown, got %d calls", probeCalls)
	}
	if !strings.HasPrefix(recovered, "/custom/login/bin:") {
		t.Fatalf("expected probed PATH after retry, got %q", recovered)
	}

	// 4. Subsequent calls far in the future stay cached without probing again.
	now = now.Add(24 * time.Hour)
	again := resolveUserPath()
	if probeCalls != 2 {
		t.Fatalf("expected cached PATH after success, got %d probe calls", probeCalls)
	}
	if again != recovered {
		t.Fatalf("expected stable cached PATH %q, got %q", recovered, again)
	}
}

func TestResolveNvmNodeBinHonorsDefaultAliasAndSemverOrder(t *testing.T) {
	home := t.TempDir()
	for _, ver := range []string{"v8.17.0", "v20.11.0", "v22.9.0", "v22.14.0", "v24.14.1"} {
		if err := os.MkdirAll(filepath.Join(home, ".nvm", "versions", "node", ver, "bin"), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", ver, err)
		}
	}

	// Without alias: picks highest semver (v24.14.1, not v8.17.0).
	got := resolveNvmNodeBin(home)
	wantHighest := filepath.Join(home, ".nvm", "versions", "node", "v24.14.1", "bin")
	if got != wantHighest {
		t.Fatalf("without alias: got %q, want %q", got, wantHighest)
	}

	// With default alias "22": picks highest v22.x (v22.14.0 > v22.9.0).
	aliasDir := filepath.Join(home, ".nvm", "alias")
	if err := os.MkdirAll(aliasDir, 0o755); err != nil {
		t.Fatalf("mkdir alias dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(aliasDir, "default"), []byte("22\n"), 0o644); err != nil {
		t.Fatalf("write default alias: %v", err)
	}
	got = resolveNvmNodeBin(home)
	want22 := filepath.Join(home, ".nvm", "versions", "node", "v22.14.0", "bin")
	if got != want22 {
		t.Fatalf("with alias 22: got %q, want %q", got, want22)
	}

	// With nested lts alias: "lts/jod" -> "v22".
	if err := os.MkdirAll(filepath.Join(aliasDir, "lts"), 0o755); err != nil {
		t.Fatalf("mkdir lts dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(aliasDir, "default"), []byte("lts/jod\n"), 0o644); err != nil {
		t.Fatalf("write lts default: %v", err)
	}
	if err := os.WriteFile(filepath.Join(aliasDir, "lts", "jod"), []byte("v22.9.0\n"), 0o644); err != nil {
		t.Fatalf("write lts/jod: %v", err)
	}
	got = resolveNvmNodeBin(home)
	wantLTS := filepath.Join(home, ".nvm", "versions", "node", "v22.9.0", "bin")
	if got != wantLTS {
		t.Fatalf("with lts/jod alias: got %q, want %q", got, wantLTS)
	}
}

func TestBuildFallbackPathOrdersNvmBeforeSystemDirs(t *testing.T) {
	home := t.TempDir()
	nvmBin := filepath.Join(home, ".nvm", "versions", "node", "v24.14.1", "bin")
	localBin := filepath.Join(home, ".local", "bin")
	for _, dir := range []string{nvmBin, localBin} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	t.Setenv("HOME", home)

	fallback := buildFallbackPath("/usr/bin:/bin:/usr/sbin:/sbin")
	parts := filepath.SplitList(fallback)
	indexOf := func(target string) int {
		for i, p := range parts {
			if p == target {
				return i
			}
		}
		return -1
	}

	nvmIdx := indexOf(nvmBin)
	usrBinIdx := indexOf("/usr/bin")
	if nvmIdx < 0 || usrBinIdx < 0 {
		t.Fatalf("expected nvm (%d) and /usr/bin (%d) in %q", nvmIdx, usrBinIdx, fallback)
	}
	if nvmIdx >= usrBinIdx {
		t.Fatalf("expected nvm (%d) before /usr/bin (%d) in %q", nvmIdx, usrBinIdx, fallback)
	}
	if usrLocalIdx := indexOf("/usr/local/bin"); usrLocalIdx >= 0 && nvmIdx >= usrLocalIdx {
		t.Fatalf("expected nvm (%d) before /usr/local/bin (%d) in %q", nvmIdx, usrLocalIdx, fallback)
	}
}

func TestResolveUserPathUsesInteractivePathDirectly(t *testing.T) {
	resetUserPathState(t)

	interactivePath := "/opt/homebrew/bin:/usr/bin:/bin"
	t.Setenv("PATH", interactivePath)

	probeCalls := 0
	probeLoginShellPathFn = func() (string, bool) {
		probeCalls++
		return "/should/not/be/used", true
	}

	got := resolveUserPath()
	if got != interactivePath {
		t.Fatalf("got %q, want %q", got, interactivePath)
	}
	if probeCalls != 0 {
		t.Fatalf("expected 0 probe calls for interactive PATH, got %d", probeCalls)
	}
}
