//go:build !windows

package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// userPathResolveTimeout bounds the login-shell probe so a slow .zshrc
	// (nvm, conda, gvm, plugin managers) can finish during startup/boot load
	// without stalling tool calls indefinitely.
	userPathResolveTimeout = 10 * time.Second

	// userPathRetryCooldown prevents back-to-back tool calls from repeatedly
	// spawning a failing or timing-out login shell while still allowing later
	// calls to recover once system load settles.
	userPathRetryCooldown = 30 * time.Second
)

var (
	userPathMu          sync.Mutex
	userPath            string
	userPathResolved    bool
	userPathLastAttempt time.Time

	// Package-level seams for deterministic unit tests.
	probeLoginShellPathFn = probeLoginShellPath
	nowFunc               = time.Now
)

func hasUserPathDirs(currentPath string) bool {
	return strings.Contains(currentPath, "/opt/homebrew") ||
		strings.Contains(currentPath, "/usr/local/bin") ||
		strings.Contains(currentPath, ".nvm") ||
		strings.Contains(currentPath, ".cargo") ||
		len(filepath.SplitList(currentPath)) > 4
}

// resolveUserPath detects the user's full $PATH from their login shell.
// This is critical for background services (LaunchAgent/systemd) which
// don't inherit the user's shell environment (NVM, Homebrew, GVM, etc.).
//
// Successful probes are cached for the lifetime of the process. Failed or
// timed-out probes fall back to scanning common toolchain directories (nvm,
// Homebrew, ~/.local/bin, etc.) and retry after userPathRetryCooldown so a
// transient slow boot never permanently breaks MCP servers or CLI tools.
func resolveUserPath() string {
	userPathMu.Lock()
	defer userPathMu.Unlock()

	if userPathResolved {
		return userPath
	}

	currentPath := os.Getenv("PATH")
	// If PATH already contains user directories (Homebrew, /usr/local/bin, nvm, etc.), use it directly.
	if hasUserPathDirs(currentPath) {
		userPath = currentPath
		userPathResolved = true
		return userPath
	}

	now := nowFunc()
	if !userPathLastAttempt.IsZero() && now.Sub(userPathLastAttempt) < userPathRetryCooldown {
		return userPath
	}

	userPathLastAttempt = now
	if probed, ok := probeLoginShellPathFn(); ok && probed != "" {
		userPath = probed
		userPathResolved = true
		return userPath
	}

	userPath = buildFallbackPath(currentPath)
	return userPath
}

func probeLoginShellPath() (string, bool) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		if _, err := os.Stat("/bin/zsh"); err == nil {
			shell = "/bin/zsh"
		} else {
			shell = "/bin/sh"
		}
	}

	// Use -ilc (interactive + login) to source .zshrc/.bashrc which often contain nvm/npx paths.
	// cmd.Stdin = strings.NewReader("") prevents SIGTTIN (suspended tty input) hangs.
	marker := "__MYAAW_PATH__"
	ctx, cancel := context.WithTimeout(context.Background(), userPathResolveTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-ilc", "echo "+marker+"=$PATH")
	cmd.Stdin = strings.NewReader("")

	out, err := cmd.Output()
	if err != nil {
		ToolsLogger.Printf("[WARN] Failed to resolve user PATH from %s: %v (using fallback toolchain paths)", shell, err)
		return "", false
	}

	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, marker+"=") {
			if probed := strings.TrimSpace(strings.TrimPrefix(line, marker+"=")); probed != "" {
				return probed, true
			}
		}
	}

	ToolsLogger.Printf("[WARN] Failed to extract user PATH from %s output (using fallback toolchain paths)", shell)
	return "", false
}

// buildFallbackPath augments a minimal daemon PATH with existing common user
// toolchain directories so tools like npx/node/uv/go remain resolvable even if
// the login-shell probe fails or times out. User version managers precede
// system-wide locations (like /usr/local/bin) so modern managed runtimes win
// over stale global shims.
func buildFallbackPath(currentPath string) string {
	home, _ := os.UserHomeDir()
	var candidates []string
	if home != "" {
		candidates = append(candidates, filepath.Join(home, ".local", "bin"))
		if nvmBin := resolveNvmNodeBin(home); nvmBin != "" {
			candidates = append(candidates, nvmBin)
		}
		candidates = append(candidates,
			filepath.Join(home, ".volta", "bin"),
			filepath.Join(home, ".fnm", "current", "bin"),
			filepath.Join(home, ".local", "share", "fnm", "aliases", "default", "bin"),
			filepath.Join(home, ".asdf", "shims"),
			filepath.Join(home, ".mise", "shims"),
			filepath.Join(home, ".local", "share", "mise", "shims"),
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, ".cargo", "bin"),
			filepath.Join(home, "go", "bin"),
		)
	}
	candidates = append(candidates,
		"/opt/homebrew/bin",
		"/opt/homebrew/sbin",
		"/usr/local/bin",
		"/usr/local/sbin",
	)

	seen := make(map[string]struct{})
	var dirs []string
	addDir := func(dir string, requireExists bool) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		clean := filepath.Clean(dir)
		if _, dup := seen[clean]; dup {
			return
		}
		if requireExists {
			info, err := os.Stat(clean)
			if err != nil || !info.IsDir() {
				return
			}
		}
		seen[clean] = struct{}{}
		dirs = append(dirs, clean)
	}

	for _, dir := range candidates {
		addDir(dir, true)
	}
	for _, dir := range filepath.SplitList(currentPath) {
		addDir(dir, false)
	}

	return strings.Join(dirs, string(os.PathListSeparator))
}

// resolveNvmNodeBin locates the user's preferred Node.js bin directory under
// ~/.nvm/versions/node, honoring ~/.nvm/alias/default when present and falling
// back to the highest installed semver version.
func resolveNvmNodeBin(home string) string {
	nvmDir := filepath.Join(home, ".nvm")
	versionsDir := filepath.Join(nvmDir, "versions", "node")
	entries, err := os.ReadDir(versionsDir)
	if err != nil {
		return ""
	}

	var versions []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		binDir := filepath.Join(versionsDir, entry.Name(), "bin")
		if info, err := os.Stat(binDir); err == nil && info.IsDir() {
			versions = append(versions, entry.Name())
		}
	}
	if len(versions) == 0 {
		return ""
	}

	alias := resolveNvmAlias(nvmDir, "default", 4)
	if alias != "" && alias != "node" && !strings.HasSuffix(alias, "/*") {
		prefix := "v" + strings.TrimPrefix(alias, "v")
		var matched []string
		for _, v := range versions {
			if v == prefix || strings.HasPrefix(v, prefix+".") {
				matched = append(matched, v)
			}
		}
		if len(matched) > 0 {
			return filepath.Join(versionsDir, highestSemverDir(matched), "bin")
		}
	}

	return filepath.Join(versionsDir, highestSemverDir(versions), "bin")
}

func resolveNvmAlias(nvmDir, name string, maxDepth int) string {
	current := name
	resolvedAny := false
	for range maxDepth {
		data, err := os.ReadFile(filepath.Join(nvmDir, "alias", filepath.FromSlash(current)))
		if err != nil {
			if !resolvedAny {
				return ""
			}
			return strings.TrimSpace(current)
		}
		resolvedAny = true
		next := strings.TrimSpace(string(data))
		if next == "" || next == current {
			return next
		}
		// Follow nested aliases such as "lts/jod" -> "v22.x".
		if strings.HasPrefix(next, "lts/") && !strings.HasSuffix(next, "/*") {
			current = next
			continue
		}
		return next
	}
	return strings.TrimSpace(current)
}

func highestSemverDir(versions []string) string {
	best := versions[0]
	bestParts := parseSemverParts(best)
	for _, v := range versions[1:] {
		parts := parseSemverParts(v)
		if compareSemverParts(parts, bestParts) > 0 {
			best = v
			bestParts = parts
		}
	}
	return best
}

func parseSemverParts(version string) [3]int {
	trimmed := strings.TrimPrefix(version, "v")
	if idx := strings.IndexAny(trimmed, "-+"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	segments := strings.Split(trimmed, ".")
	var parts [3]int
	for i := 0; i < len(segments) && i < 3; i++ {
		if n, err := strconv.Atoi(segments[i]); err == nil {
			parts[i] = n
		}
	}
	return parts
}

func compareSemverParts(a, b [3]int) int {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			if a[i] > b[i] {
				return 1
			}
			return -1
		}
	}
	return 0
}

// ResolveCommand resolves a command name to its absolute path using the user's
// full login-shell PATH. If the command is already an absolute path, it is
// returned as-is, and an unresolvable name is returned unchanged so exec.Command
// can report the usual error.
func ResolveCommand(command string) string {
	if filepath.IsAbs(command) {
		return command
	}

	fullPath := resolveUserPath()
	for _, dir := range filepath.SplitList(fullPath) {
		candidate := filepath.Join(dir, command)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0111 != 0 {
			return candidate
		}
	}

	// Fallback: return original, let exec.Command handle the error
	return command
}

// UserEnv returns the current process environment with PATH replaced by the
// user's full login-shell PATH. Daemons started by launchd/systemd inherit a
// minimal PATH, so tools that spawn shells, scripts, or CLIs must use this
// instead of os.Environ() directly.
func UserEnv() []string {
	fullPath := resolveUserPath()
	env := os.Environ()

	found := false
	for i, e := range env {
		if strings.HasPrefix(e, "PATH=") {
			env[i] = "PATH=" + fullPath
			found = true
			break
		}
	}
	if !found {
		env = append(env, "PATH="+fullPath)
	}

	return env
}
