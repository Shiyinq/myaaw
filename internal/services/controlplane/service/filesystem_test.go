package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func setupFileAgent(t *testing.T) (string, string) {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	agentRoot := filepath.Join(home, ".myaaw", "agents", "myfriend")
	for _, dir := range []string{
		filepath.Join(agentRoot, "home", "notes"),
		filepath.Join(agentRoot, "user", "uploads", "conv-1", "msg-1"),
		filepath.Join(agentRoot, "skills"),
		filepath.Join(agentRoot, "jobs"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(agentRoot, "user", "uploads", "conv-1", "msg-1", "notes.txt"), []byte("uploaded"), 0o600); err != nil {
		t.Fatalf("write notes.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(agentRoot, "home", "AGENTS.md"), []byte("# Agents"), 0o644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(agentRoot, "home", "notes", "todo.md"), []byte("buy milk\nwalk cat"), 0o644); err != nil {
		t.Fatalf("write todo.md: %v", err)
	}

	return home, agentRoot
}

func TestFileServiceListsVirtualRoots(t *testing.T) {
	_, agentRoot := setupFileAgent(t)
	files := NewFileService()

	entries, err := files.List("myfriend", "")
	if err != nil {
		t.Fatalf("List roots: %v", err)
	}
	if len(entries) != 4 {
		t.Fatalf("roots = %+v", entries)
	}
	if entries[0].Path != "/home" || entries[1].Path != "/user" || entries[2].Path != "/skills" || entries[3].Path != "/jobs" {
		t.Fatalf("roots = %+v", entries)
	}
	if entries[0].HostPath != filepath.Join(agentRoot, "home") || entries[1].HostPath != filepath.Join(agentRoot, "user") {
		t.Fatalf("root host paths = %+v", entries)
	}
}

func TestFileServiceListsUserUploads(t *testing.T) {
	_, agentRoot := setupFileAgent(t)
	files := NewFileService()

	uploads, err := files.List("myfriend", "/user/uploads")
	if err != nil {
		t.Fatalf("List /user/uploads: %v", err)
	}
	if len(uploads) != 1 || uploads[0].Name != "conv-1" || !uploads[0].IsDir {
		t.Fatalf("uploads = %+v", uploads)
	}
	wantHostDir := filepath.Join(agentRoot, "user", "uploads", "conv-1")
	if uploads[0].HostPath != wantHostDir {
		t.Fatalf("uploads[0].HostPath = %q, want %q", uploads[0].HostPath, wantHostDir)
	}

	nested, err := files.List("myfriend", "/user/uploads/conv-1/msg-1")
	if err != nil {
		t.Fatalf("List nested upload: %v", err)
	}
	wantHostFile := filepath.Join(agentRoot, "user", "uploads", "conv-1", "msg-1", "notes.txt")
	if len(nested) != 1 || nested[0].HostPath != wantHostFile {
		t.Fatalf("nested = %+v, want HostPath %q", nested, wantHostFile)
	}

	file, err := files.Read("myfriend", "/user/uploads/conv-1/msg-1/notes.txt")
	if err != nil {
		t.Fatalf("Read upload: %v", err)
	}
	if file.Content != "uploaded" {
		t.Fatalf("content = %q", file.Content)
	}
}

func TestFileServiceListsMissingRootAsEmpty(t *testing.T) {
	_, agentRoot := setupFileAgent(t)

	// Remove the user dir so the root exists only virtually.
	if err := os.RemoveAll(filepath.Join(agentRoot, "user")); err != nil {
		t.Fatalf("remove user dir: %v", err)
	}

	entries, err := NewFileService().List("myfriend", "/user")
	if err != nil {
		t.Fatalf("List /user: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("entries = %+v, want empty", entries)
	}
}

func TestFileServiceReadsAndWrites(t *testing.T) {
	setupFileAgent(t)
	files := NewFileService()

	written, err := files.Write("myfriend", "/home/AGENTS.md", "# Updated")
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if written.Path != "/home/AGENTS.md" {
		t.Fatalf("written = %+v", written)
	}

	read, err := files.Read("myfriend", "/home/AGENTS.md")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if read.Content != "# Updated" {
		t.Fatalf("content = %q", read.Content)
	}
}

func TestFileServiceListsDirectory(t *testing.T) {
	setupFileAgent(t)
	files := NewFileService()

	entries, err := files.List("myfriend", "/home")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) < 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[0].Name != "notes" || !entries[0].IsDir {
		t.Fatalf("first entry = %+v", entries[0])
	}
}

func TestFileServiceRejectsTraversalAndForeignPaths(t *testing.T) {
	setupFileAgent(t)
	files := NewFileService()

	for _, virtualPath := range []string{
		"/home/../../etc/passwd",
		"/etc/passwd",
		"/home/../config",
		"../../etc/passwd",
	} {
		if _, err := files.Read("myfriend", virtualPath); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Read(%q) err = %v, want ErrInvalidPath", virtualPath, err)
		}
	}
}

func TestFileServiceRejectsSymlinkEscape(t *testing.T) {
	home, agentRoot := setupFileAgent(t)
	outside := filepath.Join(home, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatalf("write secret: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(agentRoot, "home", "link")); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}

	files := NewFileService()
	if _, err := files.Read("myfriend", "/home/link/secret.txt"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("err = %v, want ErrInvalidPath", err)
	}
}

func TestFileServiceProtectsRoots(t *testing.T) {
	setupFileAgent(t)
	files := NewFileService()

	if err := files.Delete("myfriend", "/home", true); !errors.Is(err, ErrRootProtected) {
		t.Fatalf("delete root err = %v, want ErrRootProtected", err)
	}
	if err := files.Rename("myfriend", "/home", "/home2"); !errors.Is(err, ErrRootProtected) {
		t.Fatalf("rename root err = %v, want ErrRootProtected", err)
	}
	if err := files.Delete("myfriend", "/user", true); !errors.Is(err, ErrRootProtected) {
		t.Fatalf("delete /user err = %v, want ErrRootProtected", err)
	}
}

func TestFileServiceRenameAndDelete(t *testing.T) {
	setupFileAgent(t)
	files := NewFileService()

	if err := files.Rename("myfriend", "/home/notes/todo.md", "/home/notes/done.md"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if _, err := files.Read("myfriend", "/home/notes/todo.md"); !errors.Is(err, ErrPathNotFound) {
		t.Fatalf("old path err = %v, want ErrPathNotFound", err)
	}
	if _, err := files.Read("myfriend", "/home/notes/done.md"); err != nil {
		t.Fatalf("new path: %v", err)
	}
	if err := files.Delete("myfriend", "/home/notes/done.md", false); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}

func TestFileServiceSearch(t *testing.T) {
	setupFileAgent(t)
	files := NewFileService()

	matches, err := files.Search("myfriend", "/home", "milk")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("matches = %+v", matches)
	}
	if matches[0].Path != "/home/notes/todo.md" || matches[0].Line != 1 {
		t.Fatalf("match = %+v", matches[0])
	}
}

func TestFileServiceSearchNamesRecursiveProject(t *testing.T) {
	home, _ := setupFileAgent(t)
	files := NewFileService()

	projectRoot := filepath.Join(home, "sample-project")
	createFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(projectRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	// Deeply nested files inside unexpanded folders + ranking candidates.
	createFile("deep/nested/folder/router", "exact match")
	createFile("internal/services/controlplane/router.go", "package controlplane")
	createFile("internal/services/controlplane/router_test.go", "package controlplane")
	createFile("src/components/my_router.svelte", "<script></script>")
	createFile("router/sub/index.ts", "export {}")

	// Heavy/noisy directories that MUST be skipped.
	for _, skipped := range []string{
		".git/hooks/router.go",
		"node_modules/pkg/router.js",
		".venv/lib/router.py",
		"venv/lib/router.py",
		"__pycache__/router.pyc",
		".svelte-kit/generated/router.js",
		"dist/router.js",
		"target/debug/router.rs",
		".next/server/router.js",
	} {
		createFile(skipped, "ignored")
	}

	// Symlink inside project pointing outside MUST be skipped.
	outsideDir := filepath.Join(home, "outside-dir")
	if err := os.MkdirAll(outsideDir, 0o755); err == nil {
		_ = os.WriteFile(filepath.Join(outsideDir, "router-secret.txt"), []byte("secret"), 0o644)
		_ = os.Symlink(outsideDir, filepath.Join(projectRoot, "linked-outside"))
	}

	// Case-insensitive search across /project (default root when projectRoot is set).
	matches, truncated, err := files.SearchNamesInProject("myfriend", "", "ROUTER", projectRoot, 200)
	if err != nil {
		t.Fatalf("SearchNamesInProject: %v", err)
	}
	if truncated {
		t.Fatalf("expected truncated=false, got true")
	}

	// Verify none of the skipped directories or symlinks appeared.
	for _, m := range matches {
		for _, forbidden := range []string{
			".git/", "node_modules/", ".venv/", "venv/", "__pycache__/",
			".svelte-kit/", "dist/", "target/", ".next/", "linked-outside",
		} {
			if filepath.ToSlash(m.RelPath) == forbidden || len(m.RelPath) >= len(forbidden) && m.RelPath[:len(forbidden)] == forbidden {
				t.Fatalf("unexpected skipped path in results: %+v", m)
			}
		}
	}

	// Verify ranking order:
	// Rank 0 (exact basename): "router" (dir, depth 0) and "deep/nested/folder/router" (file, depth 3)
	// Rank 1 (basename prefix): "internal/services/controlplane/router.go", "internal/services/controlplane/router_test.go"
	// Rank 2 (basename substring): "src/components/my_router.svelte"
	// Rank 3 (rel path substring): "router/sub" (dir), "router/sub/index.ts" (file)
	if len(matches) < 6 {
		t.Fatalf("expected at least 6 matches, got %d: %+v", len(matches), matches)
	}
	if matches[0].RelPath != "router" || !matches[0].IsDir {
		t.Fatalf("matches[0] = %+v, want exact basename dir 'router'", matches[0])
	}
	if matches[1].RelPath != "deep/nested/folder/router" || matches[1].Path != "/project/deep/nested/folder/router" || matches[1].IsDir || matches[1].Size != int64(len("exact match")) {
		t.Fatalf("matches[1] = %+v, want exact basename file 'deep/nested/folder/router'", matches[1])
	}
	if matches[2].RelPath != "internal/services/controlplane/router.go" {
		t.Fatalf("matches[2] = %+v, want prefix 'internal/services/controlplane/router.go'", matches[2])
	}
	if matches[3].RelPath != "internal/services/controlplane/router_test.go" {
		t.Fatalf("matches[3] = %+v, want prefix 'internal/services/controlplane/router_test.go'", matches[3])
	}
	if matches[4].RelPath != "src/components/my_router.svelte" {
		t.Fatalf("matches[4] = %+v, want substring 'src/components/my_router.svelte'", matches[4])
	}

	// Relative path substring search finds deeply nested file.
	pathMatches, _, err := files.SearchNamesInProject("myfriend", "/project", "nested/folder/router", projectRoot, 50)
	if err != nil {
		t.Fatalf("SearchNamesInProject path query: %v", err)
	}
	if len(pathMatches) != 1 || pathMatches[0].RelPath != "deep/nested/folder/router" {
		t.Fatalf("pathMatches = %+v", pathMatches)
	}

	// Limit capping sets truncated=true.
	limited, isTrunc, err := files.SearchNamesInProject("myfriend", "/project", "router", projectRoot, 2)
	if err != nil {
		t.Fatalf("SearchNamesInProject limited: %v", err)
	}
	if len(limited) != 2 || !isTrunc {
		t.Fatalf("limited len=%d truncated=%v, want 2/true", len(limited), isTrunc)
	}

	// Agent workspace (/home) recursive name search also works without projectRoot.
	homeMatches, _, err := files.SearchNames("myfriend", "/home", "todo", 50)
	if err != nil {
		t.Fatalf("SearchNames /home: %v", err)
	}
	if len(homeMatches) != 1 || homeMatches[0].Path != "/home/notes/todo.md" || homeMatches[0].Name != "todo.md" {
		t.Fatalf("homeMatches = %+v", homeMatches)
	}
}

func TestFileServiceUnknownAgent(t *testing.T) {
	setupFileAgent(t)
	files := NewFileService()

	if _, err := files.List("missing", "/home"); !errors.Is(err, ErrAgentNotFound) {
		t.Fatalf("err = %v, want ErrAgentNotFound", err)
	}
	if _, err := files.ListContext("missing"); !errors.Is(err, ErrAgentNotFound) {
		t.Fatalf("context err = %v, want ErrAgentNotFound", err)
	}
}

func TestFileServiceContextListReadWrite(t *testing.T) {
	_, agentRoot := setupFileAgent(t)
	home := filepath.Join(agentRoot, "home")
	for _, dir := range []string{
		filepath.Join(home, "memory", "2026"),
		filepath.Join(home, "workspace"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	for path, content := range map[string]string{
		filepath.Join(home, "memory", "RULES.md"):       "# Rules",
		filepath.Join(home, "memory", "2026", "jan.md"): "# January",
		filepath.Join(home, "memory", "notes.txt"):      "not markdown",
		filepath.Join(home, "workspace", "README.md"):   "excluded",
		filepath.Join(home, "notes", "nested.md"):       "excluded too",
		filepath.Join(home, "NOTES.md"):                 "not a core file",
		filepath.Join(home, "BOOTSTRAP.md"):             "not in the allowlist",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	files := NewFileService()
	list, err := files.ListContext("myfriend")
	if err != nil {
		t.Fatalf("ListContext: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("list = %+v", list)
	}
	if list[0].Path != "AGENTS.md" || list[0].Folder != "root" {
		t.Fatalf("first file = %+v", list[0])
	}
	if list[1].Path != "memory/2026/jan.md" || list[1].Folder != "memory" {
		t.Fatalf("second file = %+v", list[1])
	}
	if list[2].Path != "memory/RULES.md" {
		t.Fatalf("third file = %+v", list[2])
	}

	read, err := files.ReadContext("myfriend", "/home/memory/RULES.md")
	if err != nil {
		t.Fatalf("ReadContext: %v", err)
	}
	if read.Path != "memory/RULES.md" || read.Folder != "memory" || read.Content != "# Rules" {
		t.Fatalf("read = %+v", read)
	}

	written, err := files.WriteContext("myfriend", "memory/2026/feb.md", "# February")
	if err != nil {
		t.Fatalf("WriteContext: %v", err)
	}
	if written.Path != "memory/2026/feb.md" || written.Content != "# February" {
		t.Fatalf("written = %+v", written)
	}

	updated, err := files.WriteContext("myfriend", "AGENTS.md", "# Updated agents")
	if err != nil {
		t.Fatalf("WriteContext root: %v", err)
	}
	if updated.Folder != "root" || updated.Content != "# Updated agents" {
		t.Fatalf("updated = %+v", updated)
	}
}

func TestFileServiceContextRejectsUnsupportedPaths(t *testing.T) {
	setupFileAgent(t)
	files := NewFileService()

	for _, path := range []string{
		"",
		"notes/todo.md",
		"workspace/README.md",
		"../secret.md",
		"memory/../../AGENTS.md",
		"/etc/passwd.md",
		"AGENTS.txt",
		"memory",
		"NOTES.md",
		"BOOTSTRAP.md",
		"agents.md",
	} {
		if _, err := files.ReadContext("myfriend", path); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("ReadContext(%q) err = %v, want ErrInvalidPath", path, err)
		}
		if _, err := files.WriteContext("myfriend", path, "x"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("WriteContext(%q) err = %v, want ErrInvalidPath", path, err)
		}
	}
}
