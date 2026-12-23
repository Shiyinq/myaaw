package service

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"myaaw/internal/teams"
)

func TestOpenControlPlaneDBSchemaPermsCascadeAndConcurrency(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "controlplane")
	path := filepath.Join(dir, "controlplane.db")

	cpdb, err := OpenControlPlaneDBAt(path)
	if err != nil {
		t.Fatalf("OpenControlPlaneDBAt: %v", err)
	}
	defer cpdb.Close()

	if runtime.GOOS != "windows" {
		if info, err := os.Stat(dir); err != nil {
			t.Fatalf("stat dir: %v", err)
		} else if info.Mode().Perm() != 0o700 {
			t.Fatalf("dir mode = %o, want 700", info.Mode().Perm())
		}
		if info, err := os.Stat(path); err != nil {
			t.Fatalf("stat db: %v", err)
		} else if info.Mode().Perm() != 0o600 {
			t.Fatalf("db mode = %o, want 600", info.Mode().Perm())
		}
	}

	var version int
	if err := cpdb.DB().QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if version != controlPlaneSchemaVersion {
		t.Fatalf("user_version = %d, want %d", version, controlPlaneSchemaVersion)
	}

	var fk int
	if err := cpdb.DB().QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, err = %v, want 1", fk, err)
	}

	// Verify ON DELETE CASCADE removes group_members and group_messages.
	if _, err := cpdb.DB().Exec(
		`INSERT INTO groups (id, name, created_at, updated_at) VALUES ('g1', 'Room', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
	); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	if _, err := cpdb.DB().Exec(
		`INSERT INTO group_members (group_id, name, position) VALUES ('g1', 'alice', 0)`,
	); err != nil {
		t.Fatalf("insert member: %v", err)
	}
	if _, err := cpdb.DB().Exec(
		`INSERT INTO group_messages (id, group_id, sender_type, sender_name, content, created_at) VALUES ('m1', 'g1', 'user', 'User', 'hi', '2026-01-01T00:00:00Z')`,
	); err != nil {
		t.Fatalf("insert message: %v", err)
	}
	if _, err := cpdb.DB().Exec(`DELETE FROM groups WHERE id = 'g1'`); err != nil {
		t.Fatalf("delete group: %v", err)
	}

	var memberCount, msgCount int
	_ = cpdb.DB().QueryRow(`SELECT COUNT(*) FROM group_members`).Scan(&memberCount)
	_ = cpdb.DB().QueryRow(`SELECT COUNT(*) FROM group_messages`).Scan(&msgCount)
	if memberCount != 0 || msgCount != 0 {
		t.Fatalf("cascade failed: members=%d messages=%d", memberCount, msgCount)
	}

	// Verify concurrent AuthService + GroupStore writes on shared handle never hit SQLITE_BUSY.
	auth, err := NewAuthServiceWithDB(cpdb)
	if err != nil {
		t.Fatalf("NewAuthServiceWithDB: %v", err)
	}
	store := NewGroupStoreWithDB(cpdb)

	var wg sync.WaitGroup
	errCh := make(chan error, 20)
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if _, err := auth.UpdateSettings(SettingsPatch{ThemeMode: strPtr("dark")}); err != nil {
				errCh <- err
			}
		}()
		go func(idx int) {
			defer wg.Done()
			id := "grp-" + string(rune('a'+idx))
			if err := store.Create(&storedGroup{
				Group: Group{
					ID:        id,
					Name:      id,
					Members:   []GroupMember{{Name: "alice"}},
					CreatedAt: "2026-01-01T00:00:00Z",
					UpdatedAt: "2026-01-01T00:00:00Z",
				},
			}); err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent write error: %v", err)
	}
}

func TestControlPlaneDBV13FreshAndIncrementalMigration(t *testing.T) {
	// Fresh DB has auth_logins + auth_refresh_tokens with ON DELETE CASCADE.
	freshPath := filepath.Join(t.TempDir(), "fresh.db")
	fresh, err := OpenControlPlaneDBAt(freshPath)
	if err != nil {
		t.Fatalf("OpenControlPlaneDBAt(fresh): %v", err)
	}
	defer fresh.Close()

	if _, err := fresh.DB().Exec(`
		INSERT INTO auth_logins (id, account_id, client, created_at, last_seen_at, expires_at, absolute_expires_at)
		VALUES ('lg_test1', 1, 'web', 100, 100, 200, 300)`); err != nil {
		t.Fatalf("insert auth_logins: %v", err)
	}
	if _, err := fresh.DB().Exec(`
		INSERT INTO auth_refresh_tokens (token_hash, login_id, created_at, expires_at)
		VALUES ('hash1', 'lg_test1', 100, 200)`); err != nil {
		t.Fatalf("insert auth_refresh_tokens: %v", err)
	}
	if _, err := fresh.DB().Exec(`DELETE FROM auth_logins WHERE id = 'lg_test1'`); err != nil {
		t.Fatalf("delete auth_logins: %v", err)
	}
	var tokenCount int
	if err := fresh.DB().QueryRow(`SELECT COUNT(*) FROM auth_refresh_tokens`).Scan(&tokenCount); err != nil || tokenCount != 0 {
		t.Fatalf("cascade delete failed: count=%d err=%v", tokenCount, err)
	}

	// Incremental migration from v12 -> v13.
	incPath := filepath.Join(t.TempDir(), "v12.db")
	raw, err := sql.Open("sqlite3", incPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	for _, stmt := range controlPlaneSchemaV1 {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("seed v1 table: %v", err)
		}
	}
	if _, err := raw.Exec(`PRAGMA user_version = 12`); err != nil {
		t.Fatalf("set user_version 12: %v", err)
	}
	_ = raw.Close()

	upgraded, err := OpenControlPlaneDBAt(incPath)
	if err != nil {
		t.Fatalf("OpenControlPlaneDBAt(v12): %v", err)
	}
	defer upgraded.Close()

	var version int
	if err := upgraded.DB().QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != controlPlaneSchemaVersion {
		t.Fatalf("upgraded user_version = %d, err = %v, want %d", version, err, controlPlaneSchemaVersion)
	}
	for _, tbl := range []string{"auth_logins", "auth_refresh_tokens"} {
		var name string
		if err := upgraded.DB().QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, tbl).Scan(&name); err != nil || name != tbl {
			t.Fatalf("table %s missing after v12->v13 migration: err=%v", tbl, err)
		}
	}
}

func TestControlPlaneDBV14MigrationAndBackfill(t *testing.T) {
	incPath := filepath.Join(t.TempDir(), "v13.db")
	raw, err := sql.Open("sqlite3", incPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}

	// Seed a v13 schema where team_nodes does NOT have can_manage_team yet.
	v13Stmts := append([]string{}, controlPlaneSchemaV1...)
	v13Stmts = append(v13Stmts,
		`CREATE TABLE team_diagrams (
			id                           TEXT    PRIMARY KEY,
			name                         TEXT    NOT NULL,
			is_default                   INTEGER NOT NULL DEFAULT 0,
			default_max_concurrent_cards INTEGER NOT NULL DEFAULT 8,
			created_at                   TEXT    NOT NULL,
			updated_at                   TEXT    NOT NULL
		)`,
		`CREATE TABLE team_nodes (
			diagram_id           TEXT    NOT NULL DEFAULT 'default-team' REFERENCES team_diagrams(id) ON DELETE CASCADE,
			node_id              TEXT    NOT NULL,
			display_name         TEXT    NOT NULL DEFAULT '',
			description          TEXT    NOT NULL DEFAULT '',
			x                    REAL    NOT NULL DEFAULT 0,
			y                    REAL    NOT NULL DEFAULT 0,
			instructions         TEXT    NOT NULL DEFAULT '',
			max_concurrent_cards INTEGER NOT NULL DEFAULT 0,
			updated_at           TEXT    NOT NULL,
			PRIMARY KEY (diagram_id, node_id)
		)`,
		`CREATE TABLE team_edges (
			id          TEXT    PRIMARY KEY,
			diagram_id  TEXT    NOT NULL DEFAULT 'default-team' REFERENCES team_diagrams(id) ON DELETE CASCADE,
			parent      TEXT    NOT NULL,
			child       TEXT    NOT NULL,
			label       TEXT    NOT NULL DEFAULT '',
			hint        TEXT    NOT NULL DEFAULT '',
			created_at  TEXT    NOT NULL,
			updated_at  TEXT    NOT NULL,
			UNIQUE (diagram_id, parent, child),
			CHECK (parent != child),
			CHECK (child != 'user')
		)`,
		`INSERT INTO team_diagrams (id, name, is_default, created_at, updated_at)
		 VALUES ('default-team', 'Default Team', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO team_nodes (diagram_id, node_id, updated_at) VALUES
		 ('default-team', 'user',   '2026-01-01T00:00:00Z'),
		 ('default-team', 'orch',  '2026-01-01T00:00:00Z'),
		 ('default-team', 'lead',   '2026-01-01T00:00:00Z'),
		 ('default-team', 'worker', '2026-01-01T00:00:00Z'),
		 ('default-team', 'orphan', '2026-01-01T00:00:00Z')`,
		`INSERT INTO team_edges (id, diagram_id, parent, child, created_at, updated_at) VALUES
		 ('e1', 'default-team', 'user',  'orch',  '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
		 ('e2', 'default-team', 'orch', 'lead',   '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
		 ('e3', 'default-team', 'lead',  'worker', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`PRAGMA user_version = 13`,
	)
	for _, stmt := range v13Stmts {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("seed v13 stmt: %v", err)
		}
	}
	_ = raw.Close()

	upgraded, err := OpenControlPlaneDBAt(incPath)
	if err != nil {
		t.Fatalf("OpenControlPlaneDBAt(v13): %v", err)
	}
	defer upgraded.Close()

	var version int
	if err := upgraded.DB().QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 14 {
		t.Fatalf("upgraded user_version = %d, err = %v, want 14", version, err)
	}

	tStore := teams.NewStore(upgraded.DB())
	tStore.SetAgentExistsValidator(func(string) bool { return true })
	g, err := tStore.GetGraph()
	if err != nil {
		t.Fatalf("GetGraph after v14 migration: %v", err)
	}
	wantManage := map[string]bool{
		"user":   false,
		"orch":  true,
		"lead":   false,
		"worker": false,
		"orphan": false,
	}
	for _, n := range g.Nodes {
		if n.CanManageTeam != wantManage[n.ID] {
			t.Fatalf("node %q CanManageTeam = %v, want %v", n.ID, n.CanManageTeam, wantManage[n.ID])
		}
	}

	// Idempotency: disabling orch manually and re-running EnsureNodeManageColumnTx
	// must NOT re-enable orch.
	fls := false
	if _, err := tStore.UpsertNode("orch", teams.NodePatch{CanManageTeam: &fls}); err != nil {
		t.Fatalf("UpsertNode(orch, false): %v", err)
	}
	tx, err := upgraded.DB().Begin()
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if err := teams.EnsureNodeManageColumnTx(tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("EnsureNodeManageColumnTx (idempotent): %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if ok, err := tStore.CanManageTeam("orch"); err != nil || ok {
		t.Fatalf("idempotent migration re-enabled manually disabled orch: got %v, %v", ok, err)
	}
}
