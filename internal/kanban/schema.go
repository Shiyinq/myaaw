// Package kanban owns the Cockpit multi-project Kanban store, workflow state
// machine (including Review), transactional wake-up outbox, and SSE change log
// stored inside ~/.myaaw/controlplane/controlplane.db.
package kanban

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"myaaw/internal/teams"

	"github.com/google/uuid"
)

const (
	DefaultProjectName  = "General"
	DefaultProjectColor = "violet"

	MaxProjectNameRunes = 100
	MaxProjectDescRunes = 1000
	MaxCardTitleRunes   = 200
	MaxCardDescRunes    = 20000
	MaxCriteriaRunes    = 4000
	MaxResultRunes      = 12000
	MaxFeedbackRunes    = 4000
	MaxCommentRunes     = 4000
	MaxArtifacts        = 50

	MaxDelegationDepth = 4
	MaxSubtasksPerCard = 12
	MaxReviewRounds    = 3
	DefaultMaxAttempts = 5
)

// CardScope builds the canonical conversation scope for an isolated Kanban run:
// "kanban:<project_id>:<card_seq>".
func CardScope(projectID string, cardSeq int64) string {
	return fmt.Sprintf("kanban:%s:%d", strings.TrimSpace(projectID), cardSeq)
}

// ParseCardScope extracts (projectID, cardSeq, true) from a Kanban scope string
// of the form "kanban:<project_id>:<card_seq>".
func ParseCardScope(scope string) (string, int64, bool) {
	scope = strings.TrimSpace(scope)
	if !strings.HasPrefix(scope, "kanban:") {
		return "", 0, false
	}
	rest := strings.TrimPrefix(scope, "kanban:")
	idx := strings.LastIndex(rest, ":")
	if idx <= 0 || idx >= len(rest)-1 {
		return "", 0, false
	}
	projectID := strings.TrimSpace(rest[:idx])
	seqStr := strings.TrimSpace(rest[idx+1:])
	if projectID == "" {
		return "", 0, false
	}
	seq, err := strconv.ParseInt(seqStr, 10, 64)
	if err != nil || seq <= 0 {
		return "", 0, false
	}
	return projectID, seq, true
}

// FormatCardID formats a numeric card sequence as "#42".
func FormatCardID(seq int64) string {
	return fmt.Sprintf("#%d", seq)
}

// ParseCardID parses either "#42" or "42" into a positive int64 sequence number.
func ParseCardID(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "#")
	if trimmed == "" {
		return 0, ErrInvalidInput
	}
	seq, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || seq <= 0 {
		return 0, fmt.Errorf("%w: invalid card id %q", ErrInvalidInput, raw)
	}
	return seq, nil
}

// SchemaStatements returns the idempotent SQL DDL statements for Kanban tables.
// Applied in controlplane.db migration v8 and in test stores.
func SchemaStatements() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS kanban_projects (
			id          TEXT    PRIMARY KEY,
			name        TEXT    NOT NULL,
			description TEXT    NOT NULL DEFAULT '',
			working_dir TEXT    NOT NULL DEFAULT '',
			color       TEXT    NOT NULL DEFAULT 'violet',
			is_default  INTEGER NOT NULL DEFAULT 0,
			created_at  TEXT    NOT NULL,
			updated_at  TEXT    NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS kanban_cards (
			seq                INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id         TEXT    NOT NULL REFERENCES kanban_projects(id) ON DELETE CASCADE,
			parent_seq         INTEGER REFERENCES kanban_cards(seq) ON DELETE SET NULL,
			depth              INTEGER NOT NULL DEFAULT 0,
			title              TEXT    NOT NULL,
			description        TEXT    NOT NULL DEFAULT '',
			criteria           TEXT    NOT NULL DEFAULT '',
			creator            TEXT    NOT NULL,
			assignee           TEXT    NOT NULL DEFAULT '',
			status             TEXT    NOT NULL DEFAULT 'backlog',
			priority           TEXT    NOT NULL DEFAULT 'medium',
			project_ref        TEXT    NOT NULL DEFAULT '',
			working_dir        TEXT    NOT NULL DEFAULT '',
			origin_chat_json   TEXT    NOT NULL DEFAULT '',
			result_summary     TEXT    NOT NULL DEFAULT '',
			artifacts_json     TEXT    NOT NULL DEFAULT '[]',
			review_feedback    TEXT    NOT NULL DEFAULT '',
			review_rounds      INTEGER NOT NULL DEFAULT 0,
			execution_conv_id  TEXT    NOT NULL DEFAULT '',
			execution_agent    TEXT    NOT NULL DEFAULT '',
			assignment_epoch   INTEGER NOT NULL DEFAULT 0,
			version            INTEGER NOT NULL DEFAULT 1,
			created_at         TEXT    NOT NULL,
			updated_at         TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_cards_project_status
			ON kanban_cards(project_id, status, updated_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_cards_project_updated
			ON kanban_cards(project_id, updated_at DESC, seq DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_cards_project_priority
			ON kanban_cards(project_id, priority, updated_at DESC, seq DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_cards_project_assignee
			ON kanban_cards(project_id, assignee, updated_at DESC, seq DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_projects_order
			ON kanban_projects(is_default DESC, created_at ASC, id ASC)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_cards_assignee_status
			ON kanban_cards(assignee, status)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_cards_parent
			ON kanban_cards(parent_seq)`,
		`CREATE TABLE IF NOT EXISTS kanban_card_dependencies (
			card_seq       INTEGER NOT NULL REFERENCES kanban_cards(seq) ON DELETE CASCADE,
			blocked_by_seq INTEGER NOT NULL REFERENCES kanban_cards(seq) ON DELETE CASCADE,
			created_at     TEXT    NOT NULL,
			PRIMARY KEY (card_seq, blocked_by_seq),
			CHECK (card_seq != blocked_by_seq)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_deps_blocker
			ON kanban_card_dependencies(blocked_by_seq)`,
		`CREATE TABLE IF NOT EXISTS kanban_card_comments (
			id           TEXT    PRIMARY KEY,
			card_seq     INTEGER NOT NULL REFERENCES kanban_cards(seq) ON DELETE CASCADE,
			author       TEXT    NOT NULL,
			target_actor TEXT    NOT NULL DEFAULT '',
			kind         TEXT    NOT NULL DEFAULT 'note',
			body         TEXT    NOT NULL,
			created_at   TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_comments_card
			ON kanban_card_comments(card_seq, created_at ASC)`,
		`CREATE TABLE IF NOT EXISTS kanban_card_status_history (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			card_seq    INTEGER NOT NULL REFERENCES kanban_cards(seq) ON DELETE CASCADE,
			from_status TEXT    NOT NULL DEFAULT '',
			to_status   TEXT    NOT NULL,
			actor       TEXT    NOT NULL DEFAULT '',
			note        TEXT    NOT NULL DEFAULT '',
			created_at  TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_status_history_card
			ON kanban_card_status_history(card_seq, id ASC)`,
		`CREATE TABLE IF NOT EXISTS kanban_triggers (
			id               INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id       TEXT    NOT NULL REFERENCES kanban_projects(id) ON DELETE CASCADE,
			card_seq         INTEGER NOT NULL REFERENCES kanban_cards(seq) ON DELETE CASCADE,
			target_actor     TEXT    NOT NULL,
			trigger_type     TEXT    NOT NULL,
			dedupe_key       TEXT    NOT NULL UNIQUE,
			assignment_epoch INTEGER NOT NULL DEFAULT 0,
			payload_json     TEXT    NOT NULL DEFAULT '{}',
			status           TEXT    NOT NULL DEFAULT 'pending',
			attempts         INTEGER NOT NULL DEFAULT 0,
			max_attempts     INTEGER NOT NULL DEFAULT 5,
			next_run_at      TEXT    NOT NULL,
			lease_until      TEXT    NOT NULL DEFAULT '',
			last_error       TEXT    NOT NULL DEFAULT '',
			created_at       TEXT    NOT NULL,
			updated_at       TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_triggers_ready
			ON kanban_triggers(status, next_run_at ASC)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_triggers_target
			ON kanban_triggers(target_actor, status)`,
		`CREATE TABLE IF NOT EXISTS kanban_events (
			seq          INTEGER PRIMARY KEY AUTOINCREMENT,
			kind         TEXT    NOT NULL,
			project_id   TEXT    NOT NULL DEFAULT '',
			card_seq     INTEGER NOT NULL DEFAULT 0,
			payload_json TEXT    NOT NULL DEFAULT '{}',
			created_at   TEXT    NOT NULL
		)`,
	}
}

// SeedDefaultsTx ensures the default "General" Kanban project exists.
func SeedDefaultsTx(tx *sql.Tx, now string) error {
	if now == "" {
		now = time.Now().UTC().Format(time.RFC3339)
	}
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM kanban_projects WHERE is_default = 1`).Scan(&count); err != nil {
		return fmt.Errorf("check default kanban project: %w", err)
	}
	if count > 0 {
		return nil
	}
	if _, err := tx.Exec(`
		INSERT INTO kanban_projects (id, name, description, working_dir, color, is_default, created_at, updated_at)
		VALUES (?, ?, '', '', ?, 1, ?, ?)`,
		uuid.NewString(), DefaultProjectName, DefaultProjectColor, now, now,
	); err != nil {
		return fmt.Errorf("seed default kanban project: %w", err)
	}
	return nil
}

// EnsurePriorityAndStatusHistoryTx idempotently upgrades pre-v11 controlplane
// databases by adding kanban_cards.priority, creating kanban_card_status_history,
// and backfilling an initial creation status entry for pre-existing cards.
func EnsurePriorityAndStatusHistoryTx(tx *sql.Tx) error {
	hasPriority, err := tableHasColumnTx(tx, "kanban_cards", "priority")
	if err != nil {
		return err
	}
	if !hasPriority {
		if _, err := tx.Exec(`ALTER TABLE kanban_cards ADD COLUMN priority TEXT NOT NULL DEFAULT 'medium'`); err != nil {
			return fmt.Errorf("add kanban_cards.priority: %w", err)
		}
	}
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS kanban_card_status_history (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			card_seq    INTEGER NOT NULL REFERENCES kanban_cards(seq) ON DELETE CASCADE,
			from_status TEXT    NOT NULL DEFAULT '',
			to_status   TEXT    NOT NULL,
			actor       TEXT    NOT NULL DEFAULT '',
			note        TEXT    NOT NULL DEFAULT '',
			created_at  TEXT    NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_status_history_card
			ON kanban_card_status_history(card_seq, id ASC)`,
		`INSERT INTO kanban_card_status_history (card_seq, from_status, to_status, actor, note, created_at)
		 SELECT c.seq, '', c.status, c.creator, 'created', c.created_at
		 FROM kanban_cards c
		 WHERE NOT EXISTS (
		     SELECT 1 FROM kanban_card_status_history h WHERE h.card_seq = c.seq
		 )`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("apply kanban priority/status_history migration: %w", err)
		}
	}
	return nil
}

func tableHasColumnTx(tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return false, fmt.Errorf("inspect %s columns: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid        int
			name, ctyp string
			notnull    int
			dflt       sql.NullString
			pk         int
		)
		if err := rows.Scan(&cid, &name, &ctyp, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if strings.EqualFold(name, column) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// EnsurePerformanceIndexesTx idempotently adds composite indexes used by
// paginated project lists, filtered/sorted board queries, and facet counts
// (controlplane.db schema v12).
func EnsurePerformanceIndexesTx(tx *sql.Tx) error {
	for _, stmt := range []string{
		`CREATE INDEX IF NOT EXISTS idx_kanban_cards_project_updated
			ON kanban_cards(project_id, updated_at DESC, seq DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_cards_project_priority
			ON kanban_cards(project_id, priority, updated_at DESC, seq DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_cards_project_assignee
			ON kanban_cards(project_id, assignee, updated_at DESC, seq DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_kanban_projects_order
			ON kanban_projects(is_default DESC, created_at ASC, id ASC)`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("apply kanban performance indexes: %w", err)
		}
	}
	return nil
}

// EnsureSchema initializes both Team and Kanban tables and default rows on db
// (used by standalone test stores).
func EnsureSchema(db *sql.DB) error {
	if err := teams.EnsureSchema(db); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	for _, stmt := range SchemaStatements() {
		if _, err := tx.Exec(stmt); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply kanban schema: %w", err)
		}
	}
	if err := EnsurePriorityAndStatusHistoryTx(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := EnsurePerformanceIndexesTx(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := SeedDefaultsTx(tx, time.Now().UTC().Format(time.RFC3339)); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
