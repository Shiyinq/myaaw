package workspacegit

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"myaaw/internal/workspaceguard"
)

// RevertResult reports which paths a revert restored and which it left alone
// because their content no longer matched the turn's result.
type RevertResult struct {
	Reverted []string `json:"reverted"`
	Skipped  []string `json:"skipped"`
}

// Revert restores files to their state before the turn identified by
// beforeTree, using afterTree (the worktree right after the turn) as the
// safety baseline: a file that was edited afterwards is skipped instead of
// being overwritten.
//
// An empty paths list reverts everything the turn changed. Removed files are
// restored and files the turn created are deleted.
func Revert(dir, beforeTree, afterTree string, paths []string) (RevertResult, error) {
	result := RevertResult{Reverted: []string{}, Skipped: []string{}}
	dir = strings.TrimSpace(dir)
	if dir == "" || !workspaceguard.HasGit(dir) {
		return result, fmt.Errorf("not a git repository")
	}
	beforeTree = strings.TrimSpace(beforeTree)
	afterTree = strings.TrimSpace(afterTree)
	if !treeHashRe.MatchString(beforeTree) || !treeHashRe.MatchString(afterTree) {
		return result, fmt.Errorf("invalid snapshot tree")
	}
	if err := requireTreeObject(dir, beforeTree); err != nil {
		return result, err
	}
	if err := requireTreeObject(dir, afterTree); err != nil {
		return result, err
	}

	targets := append([]string(nil), paths...)
	if len(targets) == 0 {
		out, err := runGit(dir, nil, commandTimeout,
			"diff", "--name-only", "--no-renames", "-z", beforeTree, afterTree, "--", ".")
		if err != nil {
			return result, err
		}
		for _, entry := range strings.Split(out, "\x00") {
			if strings.TrimSpace(entry) != "" {
				targets = append(targets, entry)
			}
		}
	}

	for _, raw := range targets {
		rel, ok := cleanRepoRelPath(raw)
		if !ok {
			result.Skipped = append(result.Skipped, raw)
			continue
		}

		afterBlob, afterExists := treeBlob(dir, afterTree, rel)
		currentBlob, currentExists := worktreeBlob(dir, rel)
		unchanged := false
		if afterExists {
			unchanged = currentExists && currentBlob == afterBlob
		} else {
			// The turn removed this file; only restore it while it is still gone.
			unchanged = !currentExists
		}
		if !unchanged {
			result.Skipped = append(result.Skipped, rel)
			continue
		}

		beforeBlob, beforeExists := treeBlob(dir, beforeTree, rel)
		if beforeExists && beforeBlob != "" {
			// If the turn also staged this path, restore the index too so Source
			// Control does not keep showing the reverted edit as staged.
			args := []string{"restore", "--source=" + beforeTree}
			if stagedBlob, ok := indexBlob(dir, rel); ok && afterExists && stagedBlob == afterBlob {
				args = append(args, "--staged")
			}
			args = append(args, "--worktree", "--", rel)
			if _, err := runGit(dir, nil, commandTimeout, args...); err != nil {
				return result, err
			}
		} else {
			abs := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
				return result, err
			}
			// Clean any index entry the turn may have staged for a new file.
			if _, err := runGit(dir, nil, commandTimeout,
				"rm", "--cached", "--ignore-unmatch", "-q", "--", rel); err != nil {
				return result, err
			}
		}
		result.Reverted = append(result.Reverted, rel)
	}
	return result, nil
}

func requireTreeObject(dir, hash string) error {
	out, err := runGit(dir, nil, commandTimeout, "cat-file", "-t", hash)
	if err != nil {
		return fmt.Errorf("snapshot is not available any more: %w", err)
	}
	if strings.TrimSpace(out) != "tree" {
		return fmt.Errorf("snapshot is not a tree")
	}
	return nil
}

// treeBlob returns the blob hash of rel inside tree, or false when the path is
// absent from that tree.
func treeBlob(dir, tree, rel string) (string, bool) {
	out, err := runGit(dir, nil, commandTimeout, "rev-parse", "--verify", "--quiet", tree+":"+rel)
	if err != nil {
		return "", false
	}
	hash := strings.TrimSpace(out)
	return hash, hash != ""
}

// worktreeBlob returns the blob hash of the file on disk, applying the same
// conversion filters `git add` would, or false when it is missing.
func worktreeBlob(dir, rel string) (string, bool) {
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() {
		return "", false
	}
	out, err := runGit(dir, nil, commandTimeout, "hash-object", "--path="+rel, "--", rel)
	if err != nil {
		return "", false
	}
	hash := strings.TrimSpace(out)
	return hash, hash != ""
}

// indexBlob returns the staged blob hash of rel, or false when the path has no
// index entry.
func indexBlob(dir, rel string) (string, bool) {
	out, err := runGit(dir, nil, commandTimeout, "rev-parse", "--verify", "--quiet", ":"+rel)
	if err != nil {
		return "", false
	}
	hash := strings.TrimSpace(out)
	return hash, hash != ""
}

// cleanRepoRelPath accepts a repository-relative path and rejects absolute
// paths or traversal components.
func cleanRepoRelPath(raw string) (string, bool) {
	candidate := strings.TrimSpace(raw)
	if candidate == "" || strings.ContainsRune(candidate, 0) {
		return "", false
	}
	candidate = strings.ReplaceAll(candidate, "\\", "/")
	candidate = strings.TrimPrefix(candidate, "./")
	if path.IsAbs(candidate) || strings.HasPrefix(candidate, "/") {
		return "", false
	}
	for _, part := range strings.Split(candidate, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return candidate, true
}
