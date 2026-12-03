package workspacegit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRevertRestoresModifiedAddedAndDeletedFiles(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "keep.txt", "one\n")
	writeFile(t, dir, "edit.txt", "one\n")
	writeFile(t, dir, "gone.txt", "one\n")
	commitAll(t, dir, "initial")

	before := Snapshot(dir)
	writeFile(t, dir, "edit.txt", "one\ntwo\n")
	writeFile(t, dir, "new/deep.txt", "hello\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	_, after := Changes(dir, before)
	if after == "" {
		t.Fatal("after tree is empty")
	}

	result, err := Revert(dir, before, after, nil)
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if len(result.Reverted) != 3 {
		t.Fatalf("reverted = %v, want 3 files", result.Reverted)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "edit.txt")); string(data) != "one\n" {
		t.Fatalf("edit.txt = %q, want restored content", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "new/deep.txt")); !os.IsNotExist(err) {
		t.Fatalf("created file still exists: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "gone.txt")); string(data) != "one\n" {
		t.Fatalf("gone.txt = %q, want restored content", data)
	}
}

func TestRevertSkipsFilesEditedAfterTheTurn(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	commitAll(t, dir, "initial")

	before := Snapshot(dir)
	writeFile(t, dir, "a.txt", "agent\n")
	_, after := Changes(dir, before)

	// The user edits the same file again after the turn finished.
	writeFile(t, dir, "a.txt", "user\n")

	result, err := Revert(dir, before, after, []string{"a.txt"})
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if len(result.Reverted) != 0 || len(result.Skipped) != 1 {
		t.Fatalf("result = %+v, want the file skipped", result)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(data) != "user\n" {
		t.Fatalf("a.txt = %q, want the later edit kept", data)
	}
}

func TestRevertRestoresPreTurnDirtyContent(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "a.txt", "committed\n")
	commitAll(t, dir, "initial")

	// The user had uncommitted work before the turn.
	writeFile(t, dir, "a.txt", "user draft\n")
	before := Snapshot(dir)
	writeFile(t, dir, "a.txt", "agent draft\n")
	_, after := Changes(dir, before)

	if _, err := Revert(dir, before, after, []string{"a.txt"}); err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(data) != "user draft\n" {
		t.Fatalf("a.txt = %q, want the pre-turn dirty content", data)
	}
}

func TestRevertUnstagesEditsTheTurnStaged(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	commitAll(t, dir, "initial")

	before := Snapshot(dir)
	writeFile(t, dir, "a.txt", "agent\n")
	cmd := exec.Command("git", "-C", dir, "add", "-A")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v: %s", err, out)
	}
	_, after := Changes(dir, before)

	if _, err := Revert(dir, before, after, []string{"a.txt"}); err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(data) != "one\n" {
		t.Fatalf("a.txt = %q, want restored content", data)
	}
	status := exec.Command("git", "-C", dir, "status", "--porcelain")
	out, err := status.CombinedOutput()
	if err != nil {
		t.Fatalf("git status: %v: %s", err, out)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Fatalf("status = %q, want a clean tree after reverting a staged edit", out)
	}
}

func TestRevertRejectsInvalidTreesAndPaths(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	commitAll(t, dir, "initial")
	before := Snapshot(dir)
	writeFile(t, dir, "a.txt", "two\n")
	_, after := Changes(dir, before)

	if _, err := Revert(dir, "nope", after, []string{"a.txt"}); err == nil {
		t.Fatal("want an error for an invalid tree")
	}
	if _, err := Revert(dir, before, "f000000000000000000000000000000000000000", []string{"a.txt"}); err == nil {
		t.Fatal("want an error for a missing tree")
	}
	result, err := Revert(dir, before, after, []string{"../outside.txt"})
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if len(result.Reverted) != 0 || len(result.Skipped) != 1 {
		t.Fatalf("result = %+v, want the path skipped", result)
	}
}
