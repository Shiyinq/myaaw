package workspacegit

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
	} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return dir
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, dir, message string) {
	t.Helper()
	cmd := exec.Command("git", "-C", dir, "add", "-A")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v: %s", err, out)
	}
	cmd = exec.Command("git", "-C", dir, "commit", "-m", message)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v: %s", err, out)
	}
}

func TestSnapshotAndChanges(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "index.html", "<html>\n<body>\n</body>\n</html>\n")
	writeFile(t, dir, "remove.txt", "one\ntwo\nthree\n")
	commitAll(t, dir, "initial")

	snapshot := Snapshot(dir)
	if snapshot == "" {
		t.Fatal("Snapshot returned empty tree")
	}

	// The run edits a file, creates one, and removes one.
	writeFile(t, dir, "index.html", "<html>\n<head></head>\n<body>\n</body>\n</html>\n")
	writeFile(t, dir, "css/style.css", "body { margin: 0; }\n")
	if err := os.Remove(filepath.Join(dir, "remove.txt")); err != nil {
		t.Fatal(err)
	}

	changes, _ := Changes(dir, snapshot)
	byPath := make(map[string]struct {
		add, del int
		kind     string
	}, len(changes))
	for _, change := range changes {
		byPath[change.Path] = struct {
			add, del int
			kind     string
		}{change.Additions, change.Deletions, change.Kind}
	}

	edited, ok := byPath["index.html"]
	if !ok {
		t.Fatalf("index.html missing from changes: %+v", changes)
	}
	if edited.kind != "modified" || edited.add != 1 || edited.del != 0 {
		t.Fatalf("index.html change = %+v, want modified +1 -0", edited)
	}

	created, ok := byPath["css/style.css"]
	if !ok {
		t.Fatalf("css/style.css missing from changes: %+v", changes)
	}
	if created.kind != "added" || created.add != 1 {
		t.Fatalf("css/style.css change = %+v, want added +1", created)
	}

	removed, ok := byPath["remove.txt"]
	if !ok {
		t.Fatalf("remove.txt missing from changes: %+v", changes)
	}
	if removed.kind != "deleted" || removed.del != 3 {
		t.Fatalf("remove.txt change = %+v, want deleted -3", removed)
	}
}

func TestSnapshotIgnoresPreExistingChanges(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	writeFile(t, dir, "b.txt", "two\n")
	commitAll(t, dir, "initial")

	// Uncommitted work the user made before the turn.
	writeFile(t, dir, "a.txt", "one\nuno\n")

	snapshot := Snapshot(dir)
	// The turn touches only b.txt.
	writeFile(t, dir, "b.txt", "two\ndos\n")

	changes, _ := Changes(dir, snapshot)
	if len(changes) != 1 || changes[0].Path != "b.txt" {
		t.Fatalf("changes = %+v, want only b.txt", changes)
	}
}

func TestSnapshotUnbornRepository(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "index.html", "<html></html>\n")

	snapshot := Snapshot(dir)
	if snapshot == "" {
		t.Fatal("Snapshot returned empty tree for an unborn repository")
	}
	writeFile(t, dir, "app.js", "console.log('hi');\n")

	changes, _ := Changes(dir, snapshot)
	if len(changes) != 1 || changes[0].Path != "app.js" || changes[0].Kind != "added" {
		t.Fatalf("changes = %+v, want app.js added", changes)
	}
}

func TestSnapshotHandlesPathsWithSpacesAndUnicode(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "README.md", "# docs\n")
	commitAll(t, dir, "initial")

	snapshot := Snapshot(dir)
	writeFile(t, dir, "docs/héllo world.md", "bonjour\n")

	changes, _ := Changes(dir, snapshot)
	if len(changes) != 1 || changes[0].Path != "docs/héllo world.md" || changes[0].Kind != "added" {
		t.Fatalf("changes = %+v, want the unicode path added", changes)
	}
}

func TestSnapshotWithoutGit(t *testing.T) {
	dir := t.TempDir()
	if snapshot := Snapshot(dir); snapshot != "" {
		t.Fatalf("Snapshot = %q, want empty outside a repository", snapshot)
	}
	if changes, _ := Changes(dir, "deadbeef"); changes != nil {
		t.Fatalf("Changes = %+v, want nil", changes)
	}
}

func TestChangesWhenAgentCommitsDuringTurn(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "a.txt", "one\n")
	commitAll(t, dir, "initial")

	snapshot := Snapshot(dir)
	writeFile(t, dir, "a.txt", "one\ntwo\n")
	commitAll(t, dir, "agent commit")

	changes, _ := Changes(dir, snapshot)
	if len(changes) != 1 || changes[0].Path != "a.txt" || changes[0].Additions != 1 {
		t.Fatalf("changes = %+v, want a.txt +1 even after the turn committed", changes)
	}
}
