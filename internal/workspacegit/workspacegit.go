// Package workspacegit snapshots a project working tree before an agent turn
// and reports the files that changed during it.
//
// The snapshot is a Git tree object built through a scratch index, so it never
// touches the real index, the working tree, or any ref. Diffing the tree
// afterwards is runtime-agnostic: it catches edits made by the native
// filesystem tool, shell commands, and external agent runtimes (Codex, Claude,
// ACP) alike, because they all change the same working tree.
package workspacegit

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"myaaw/internal/provider"
	"myaaw/internal/workspaceguard"
)

const (
	// snapshotTimeout bounds `git add -A` on a large tree. A timeout just means
	// the turn reports no file changes.
	snapshotTimeout = 30 * time.Second
	commandTimeout  = 10 * time.Second
	// maxChanges caps how many files one turn reports.
	maxChanges = 500
)

var treeHashRe = regexp.MustCompile(`^[0-9a-fA-F]{40,64}$`)

// Snapshot records the current working tree as a Git tree object and returns
// its hash. It returns "" when dir is not a Git repository, the tree cannot be
// read, or Git fails; callers then simply skip the change summary.
func Snapshot(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" || !workspaceguard.HasGit(dir) {
		return ""
	}
	return treeForWorktree(dir)
}

// Changes lists the files whose content differs from the snapshot tree, with
// line counts per file, and returns the tree of the current worktree so a
// client can revert the turn later. Paths are repository-relative, matching
// the Git diff API the dashboard uses to review them.
func Changes(dir, snapshot string) ([]provider.FileChange, string) {
	dir = strings.TrimSpace(dir)
	snapshot = strings.TrimSpace(snapshot)
	if dir == "" || snapshot == "" {
		return nil, ""
	}

	current := treeForWorktree(dir)
	if current == "" {
		return nil, ""
	}

	// Diffing two trees (instead of a tree against the worktree) also reports
	// files that are still untracked in the real index, which `git diff <tree>`
	// would silently skip. NUL-separated records keep paths with spaces or
	// non-ASCII characters unquoted.
	numstat, err := runGit(dir, nil, commandTimeout,
		"diff", "--numstat", "--no-renames", "--no-color", "-z", snapshot, current, "--", ".")
	if err != nil {
		return nil, ""
	}
	// Renames are reported as a delete plus an add, so paths stay unambiguous.
	statusRaw, err := runGit(dir, nil, commandTimeout,
		"diff", "--name-status", "--no-renames", "--no-color", "-z", snapshot, current, "--", ".")
	if err != nil {
		statusRaw = ""
	}
	kinds := parseNameStatus(statusRaw)

	changes := make([]provider.FileChange, 0, 8)
	for _, record := range strings.Split(numstat, "\x00") {
		fields := strings.SplitN(record, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		path := fields[2]
		if path == "" {
			continue
		}
		additions, deletions := 0, 0
		if fields[0] != "-" {
			additions, _ = strconv.Atoi(fields[0])
		}
		if fields[1] != "-" {
			deletions, _ = strconv.Atoi(fields[1])
		}
		kind := kinds[path]
		if kind == "" {
			kind = "modified"
		}
		changes = append(changes, provider.FileChange{
			Path:      path,
			Additions: additions,
			Deletions: deletions,
			Kind:      kind,
		})
		if len(changes) >= maxChanges {
			break
		}
	}
	return changes, current
}

// treeForWorktree writes the current working tree into a scratch index and
// returns the resulting tree object. The real index, the working tree, and the
// refs are never modified.
func treeForWorktree(dir string) string {
	// Seed the scratch index from the real one so `git add` only hashes files
	// whose stat entry changed instead of the whole tree.
	tmp, err := os.CreateTemp("", "myaaw-tree-snapshot-*")
	if err != nil {
		return ""
	}
	indexPath := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(indexPath)
	defer func() { _ = os.Remove(indexPath) }()

	if gitDir, err := runGit(dir, nil, commandTimeout, "rev-parse", "--absolute-git-dir"); err == nil {
		realIndex := filepath.Join(strings.TrimSpace(gitDir), "index")
		if data, err := os.ReadFile(realIndex); err == nil {
			_ = os.WriteFile(indexPath, data, 0o600)
		}
	}

	env := []string{"GIT_INDEX_FILE=" + indexPath}
	if _, err := runGit(dir, env, snapshotTimeout, "add", "-A", "--", "."); err != nil {
		return ""
	}
	tree, err := runGit(dir, env, commandTimeout, "write-tree")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(tree)
}

// parseNameStatus maps a path to added, modified, or deleted from
// NUL-separated `status\0path\0` records.
func parseNameStatus(raw string) map[string]string {
	kinds := make(map[string]string)
	fields := strings.Split(strings.TrimRight(raw, "\x00"), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		status := fields[i]
		path := fields[i+1]
		if path == "" {
			continue
		}
		switch {
		case strings.HasPrefix(status, "A"):
			kinds[path] = "added"
		case strings.HasPrefix(status, "D"):
			kinds[path] = "deleted"
		default:
			kinds[path] = "modified"
		}
	}
	return kinds
}

func runGit(dir string, extraEnv []string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	command := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	command.Env = gitEnv(extraEnv)

	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// gitEnv inherits the server environment without Git variables that would
// redirect operations away from -C dir: an inherited GIT_DIR, GIT_WORK_TREE, or
// GIT_INDEX_FILE (from a hook or the user's shell) must not win over ours.
func gitEnv(extra []string) []string {
	inherited := os.Environ()
	env := make([]string, 0, len(inherited)+len(extra)+1)
	for _, entry := range inherited {
		switch {
		case strings.HasPrefix(entry, "GIT_DIR="),
			strings.HasPrefix(entry, "GIT_WORK_TREE="),
			strings.HasPrefix(entry, "GIT_INDEX_FILE="),
			strings.HasPrefix(entry, "GIT_TERMINAL_PROMPT="):
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0")
	return append(env, extra...)
}
