// Package teams owns the Cockpit Team delegation graph stored in
// ~/.myaaw/controlplane/controlplane.db (tables team_diagrams, team_nodes,
// team_edges).
//
// While the schema includes team_diagrams (seeded with "default-team") so
// future multi-team support needs no migration, the current API and runtime
// operate strictly on DefaultDiagramID.
package teams

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"myaaw/internal/agentdir"

	"github.com/google/uuid"
	_ "github.com/mattn/go-sqlite3"
)

const (
	DefaultDiagramID          = "default-team"
	DefaultDiagramName        = "Default Team"
	UserActorID               = "user"
	MaxDisplayNameRunes       = 20
	MaxDescriptionRunes       = 160
	MaxLabelRunes             = 20
	MaxHintRunes              = 280
	MaxInstructionsRunes      = 2000
	DefaultMaxConcurrentCards = 8
	MinConcurrentCards        = 1
	MaxConcurrentCardsLimit   = 50

	defaultUserX   = 420.0
	defaultUserY   = 48.0
	autoPlaceStepX = 240.0
	autoPlaceStepY = 220.0
	autoPlaceMinDX = 180.0
	autoPlaceMinDY = 120.0
	autoPlaceMinX  = 40.0
)

var (
	ErrSelfRelation      = errors.New("an agent cannot relate to itself")
	ErrRootChild         = errors.New("user cannot be assigned as a subordinate")
	ErrDuplicateRelation = errors.New("relationship already exists")
	ErrCycle             = errors.New("relationship would create a cycle")
	ErrUnknownNode       = errors.New("unknown agent node")
	ErrRootRemove        = errors.New("user root node cannot be removed")
	ErrEdgeNotFound      = errors.New("relationship not found")
	ErrInvalidInput      = errors.New("invalid team request")
)

// ErrorCode maps typed teams validation errors to stable frontend error keys.
func ErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrSelfRelation):
		return "err_self_relation"
	case errors.Is(err, ErrRootChild):
		return "err_root_child"
	case errors.Is(err, ErrDuplicateRelation):
		return "err_duplicate_relation"
	case errors.Is(err, ErrCycle):
		return "err_cycle"
	case errors.Is(err, ErrUnknownNode):
		return "err_unknown_node"
	case errors.Is(err, ErrRootRemove):
		return "err_root_remove"
	case errors.Is(err, ErrEdgeNotFound):
		return "err_edge_not_found"
	case errors.Is(err, ErrInvalidInput):
		return "err_invalid_input"
	default:
		return ""
	}
}

// Node represents one actor placed on the Team canvas ("user" or a registered agent).
type Node struct {
	ID                 string  `json:"id"`
	DisplayName        string  `json:"display_name,omitempty"`
	Description        string  `json:"description,omitempty"`
	X                  float64 `json:"x"`
	Y                  float64 `json:"y"`
	Instructions       string  `json:"instructions,omitempty"`
	MaxConcurrentCards int     `json:"max_concurrent_cards,omitempty"`
	CanManageTeam      bool    `json:"can_manage_team"`
	UpdatedAt          string  `json:"updated_at,omitempty"`
}

// Edge represents a directed delegation link parent -> child.
type Edge struct {
	ID        string `json:"id"`
	Parent    string `json:"parent"`
	Child     string `json:"child"`
	Label     string `json:"label"`
	Hint      string `json:"hint,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// Graph is the complete single-team canvas state returned to clients.
type Graph struct {
	DiagramID                 string `json:"diagram_id"`
	DefaultMaxConcurrentCards int    `json:"default_max_concurrent_cards"`
	Nodes                     []Node `json:"nodes"`
	Edges                     []Edge `json:"edges"`
}

// Settings holds diagram-wide Cockpit Team settings.
type Settings struct {
	DiagramID                 string `json:"diagram_id"`
	DefaultMaxConcurrentCards int    `json:"default_max_concurrent_cards"`
	UpdatedAt                 string `json:"updated_at,omitempty"`
}

// SettingsPatch updates diagram-wide Cockpit Team settings.
type SettingsPatch struct {
	DefaultMaxConcurrentCards *int `json:"default_max_concurrent_cards,omitempty"`
}

// NodePatch updates position, display metadata, concurrency limit, team management permission, and/or instructions for a Team node.
type NodePatch struct {
	DisplayName        *string  `json:"display_name,omitempty"`
	Description        *string  `json:"description,omitempty"`
	X                  *float64 `json:"x,omitempty"`
	Y                  *float64 `json:"y,omitempty"`
	Instructions       *string  `json:"instructions,omitempty"`
	MaxConcurrentCards *int     `json:"max_concurrent_cards,omitempty"`
	CanManageTeam      *bool    `json:"can_manage_team,omitempty"`
}

// LayoutItem updates one node's canvas coordinates in a batch layout save.
type LayoutItem struct {
	ID string  `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

// CreateEdgeInput adds a directed delegation link parent -> child.
type CreateEdgeInput struct {
	Parent string `json:"parent"`
	Child  string `json:"child"`
	Label  string `json:"label"`
	Hint   string `json:"hint,omitempty"`
}

// UpdateEdgeInput modifies fields on an existing delegation link.
type UpdateEdgeInput struct {
	Parent *string `json:"parent,omitempty"`
	Child  *string `json:"child,omitempty"`
	Label  *string `json:"label,omitempty"`
	Hint   *string `json:"hint,omitempty"`
}

// SchemaStatements returns the idempotent SQL DDL statements for Team tables.
// Used by controlplane.db migration v8 and standalone test stores.
func SchemaStatements() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS team_diagrams (
			id                           TEXT    PRIMARY KEY,
			name                         TEXT    NOT NULL,
			is_default                   INTEGER NOT NULL DEFAULT 0,
			default_max_concurrent_cards INTEGER NOT NULL DEFAULT 8,
			created_at                   TEXT    NOT NULL,
			updated_at                   TEXT    NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS team_nodes (
			diagram_id           TEXT    NOT NULL DEFAULT 'default-team' REFERENCES team_diagrams(id) ON DELETE CASCADE,
			node_id              TEXT    NOT NULL,
			display_name         TEXT    NOT NULL DEFAULT '',
			description          TEXT    NOT NULL DEFAULT '',
			x                    REAL    NOT NULL DEFAULT 0,
			y                    REAL    NOT NULL DEFAULT 0,
			instructions         TEXT    NOT NULL DEFAULT '',
			max_concurrent_cards INTEGER NOT NULL DEFAULT 0,
			can_manage_team      INTEGER NOT NULL DEFAULT 0,
			updated_at           TEXT    NOT NULL,
			PRIMARY KEY (diagram_id, node_id)
		)`,
		`CREATE TABLE IF NOT EXISTS team_edges (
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
		`CREATE INDEX IF NOT EXISTS idx_team_edges_diagram_parent
			ON team_edges(diagram_id, parent)`,
		`CREATE INDEX IF NOT EXISTS idx_team_edges_diagram_child
			ON team_edges(diagram_id, child)`,
	}
}

// SeedDefaultsTx ensures the single default diagram ('default-team') and its
// root 'user' node exist inside an active transaction.
func SeedDefaultsTx(tx *sql.Tx, now string) error {
	if now == "" {
		now = nowUTC()
	}
	if _, err := tx.Exec(`
		INSERT OR IGNORE INTO team_diagrams (id, name, is_default, created_at, updated_at)
		VALUES (?, ?, 1, ?, ?)`,
		DefaultDiagramID, DefaultDiagramName, now, now,
	); err != nil {
		return fmt.Errorf("seed default team diagram: %w", err)
	}
	if _, err := tx.Exec(`
		INSERT OR IGNORE INTO team_nodes (diagram_id, node_id, x, y, instructions, updated_at)
		VALUES (?, ?, ?, ?, '', ?)`,
		DefaultDiagramID, UserActorID, defaultUserX, defaultUserY, now,
	); err != nil {
		return fmt.Errorf("seed default user team node: %w", err)
	}
	return nil
}

// EnsureNodeProfileColumnsTx idempotently adds display_name and description
// columns to team_nodes when migrating existing controlplane.db databases.
func EnsureNodeProfileColumnsTx(tx *sql.Tx) error {
	rows, err := tx.Query(`PRAGMA table_info(team_nodes)`)
	if err != nil {
		return fmt.Errorf("inspect team_nodes columns: %w", err)
	}
	cols := make(map[string]bool)
	for rows.Next() {
		var (
			cid       int
			name      string
			colType   string
			notNull   int
			dfltValue sql.NullString
			pk        int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan team_nodes column: %w", err)
		}
		cols[strings.ToLower(name)] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	if !cols["display_name"] {
		if _, err := tx.Exec(`ALTER TABLE team_nodes ADD COLUMN display_name TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("add team_nodes.display_name: %w", err)
		}
	}
	if !cols["description"] {
		if _, err := tx.Exec(`ALTER TABLE team_nodes ADD COLUMN description TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("add team_nodes.description: %w", err)
		}
	}
	return nil
}

// EnsureConcurrencyColumnsTx idempotently adds default_max_concurrent_cards to
// team_diagrams and max_concurrent_cards to team_nodes when migrating existing
// controlplane.db databases (schema v10).
func EnsureConcurrencyColumnsTx(tx *sql.Tx) error {
	checkCols := func(table string) (map[string]bool, error) {
		rows, err := tx.Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			return nil, fmt.Errorf("inspect %s columns: %w", table, err)
		}
		cols := make(map[string]bool)
		for rows.Next() {
			var (
				cid       int
				name      string
				colType   string
				notNull   int
				dfltValue sql.NullString
				pk        int
			)
			if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("scan %s column: %w", table, err)
			}
			cols[strings.ToLower(name)] = true
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
		return cols, nil
	}

	diagCols, err := checkCols("team_diagrams")
	if err != nil {
		return err
	}
	if !diagCols["default_max_concurrent_cards"] {
		if _, err := tx.Exec(fmt.Sprintf(
			`ALTER TABLE team_diagrams ADD COLUMN default_max_concurrent_cards INTEGER NOT NULL DEFAULT %d`,
			DefaultMaxConcurrentCards,
		)); err != nil {
			return fmt.Errorf("add team_diagrams.default_max_concurrent_cards: %w", err)
		}
	}

	nodeCols, err := checkCols("team_nodes")
	if err != nil {
		return err
	}
	if !nodeCols["max_concurrent_cards"] {
		if _, err := tx.Exec(`ALTER TABLE team_nodes ADD COLUMN max_concurrent_cards INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("add team_nodes.max_concurrent_cards: %w", err)
		}
	}
	return nil
}

// EnsureNodeManageColumnTx idempotently adds can_manage_team to team_nodes
// (controlplane.db schema v14) and backfills can_manage_team = 1 ONLY for
// existing non-user nodes directly connected below the Root ('user') node.
func EnsureNodeManageColumnTx(tx *sql.Tx) error {
	rows, err := tx.Query(`PRAGMA table_info(team_nodes)`)
	if err != nil {
		return fmt.Errorf("inspect team_nodes columns: %w", err)
	}
	cols := make(map[string]bool)
	for rows.Next() {
		var (
			cid       int
			name      string
			colType   string
			notNull   int
			dfltValue sql.NullString
			pk        int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan team_nodes column: %w", err)
		}
		cols[strings.ToLower(name)] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	if len(cols) == 0 {
		return nil
	}
	if !cols["can_manage_team"] {
		if _, err := tx.Exec(`ALTER TABLE team_nodes ADD COLUMN can_manage_team INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("add team_nodes.can_manage_team: %w", err)
		}
		if _, err := tx.Exec(`
			UPDATE team_nodes
			SET can_manage_team = 1
			WHERE node_id != ?
			  AND EXISTS (
				SELECT 1 FROM team_edges e
				WHERE e.diagram_id = team_nodes.diagram_id
				  AND e.parent = ?
				  AND e.child = team_nodes.node_id
			  )`, UserActorID, UserActorID); err != nil {
			return fmt.Errorf("backfill team_nodes.can_manage_team: %w", err)
		}
	}
	return nil
}

// EnsureSchema applies Team DDL statements and seeds defaults on db.
func EnsureSchema(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	for _, stmt := range SchemaStatements() {
		if _, err := tx.Exec(stmt); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply team schema: %w", err)
		}
	}
	if err := EnsureNodeProfileColumnsTx(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := EnsureConcurrencyColumnsTx(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := EnsureNodeManageColumnTx(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := SeedDefaultsTx(tx, nowUTC()); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Store provides validated CRUD, DAG checks, authorization queries, and 1-hop
// context rendering backed by controlplane.db.
type Store struct {
	db          *sql.DB
	ownsDB      bool
	mu          sync.Mutex
	agentExists func(string) bool
}

// NewStore wraps an existing *sql.DB (such as ControlPlaneDB.DB()).
func NewStore(db *sql.DB) *Store {
	return &Store{
		db:          db,
		ownsDB:      false,
		agentExists: agentdir.AgentInitialized,
	}
}

// SetAgentExistsValidator overrides agent existence checks (useful in tests).
func (s *Store) SetAgentExistsValidator(fn func(string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn == nil {
		s.agentExists = agentdir.AgentInitialized
	} else {
		s.agentExists = fn
	}
}

// OpenAt opens a SQLite database at path for Team operations and initializes
// Team tables (ideal for tests). It does not alter PRAGMA user_version.
func OpenAt(path string) (*Store, error) {
	dsn := "file:" + path + "?_busy_timeout=5000&_journal_mode=WAL&_foreign_keys=on&_synchronous=NORMAL"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open teams db: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	for _, pragma := range []string{
		`PRAGMA busy_timeout = 5000`,
		`PRAGMA journal_mode = WAL`,
		`PRAGMA foreign_keys = ON`,
		`PRAGMA synchronous = NORMAL`,
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if err := EnsureSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{
		db:          db,
		ownsDB:      true,
		agentExists: agentdir.AgentInitialized,
	}, nil
}

// OpenDefault opens ~/.myaaw/controlplane/controlplane.db for Team operations.
func OpenDefault() (*Store, error) {
	path, err := agentdir.ControlPlaneDBPath()
	if err != nil {
		return nil, err
	}
	return OpenAt(path)
}

// ActiveDiagramID returns the currently active team diagram ID.
func ActiveDiagramID() string {
	return DefaultDiagramID
}

func normalizeDiagramID(diagramID string) string {
	diagramID = strings.TrimSpace(diagramID)
	if diagramID == "" {
		return DefaultDiagramID
	}
	return diagramID
}

// Close closes the underlying *sql.DB if owned by this Store.
func (s *Store) Close() error {
	if s != nil && s.ownsDB && s.db != nil {
		return s.db.Close()
	}
	return nil
}

// GetGraph returns the single active Team graph ('default-team').
func (s *Store) GetGraph() (Graph, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadGraphLocked(s.db)
}

func clampConcurrency(v int) int {
	if v < MinConcurrentCards {
		return DefaultMaxConcurrentCards
	}
	if v > MaxConcurrentCardsLimit {
		return MaxConcurrentCardsLimit
	}
	return v
}

func (s *Store) loadGraphLocked(q sqlQueryer) (Graph, error) {
	graph := Graph{
		DiagramID:                 DefaultDiagramID,
		DefaultMaxConcurrentCards: DefaultMaxConcurrentCards,
		Nodes:                     []Node{},
		Edges:                     []Edge{},
	}

	var defaultMax int
	if err := q.QueryRow(`SELECT default_max_concurrent_cards FROM team_diagrams WHERE id = ?`, DefaultDiagramID).Scan(&defaultMax); err == nil && defaultMax > 0 {
		graph.DefaultMaxConcurrentCards = clampConcurrency(defaultMax)
	}

	nRows, err := q.Query(`
		SELECT node_id, display_name, description, x, y, instructions, max_concurrent_cards, can_manage_team, updated_at
		FROM team_nodes
		WHERE diagram_id = ?
		ORDER BY CASE WHEN node_id = 'user' THEN 0 ELSE 1 END, node_id ASC`,
		DefaultDiagramID,
	)
	if err != nil {
		if isMissingTableErr(err) {
			return graph, nil
		}
		return Graph{}, err
	}
	defer nRows.Close()

	hasUser := false
	for nRows.Next() {
		var (
			n         Node
			canManage int
		)
		if err := nRows.Scan(&n.ID, &n.DisplayName, &n.Description, &n.X, &n.Y, &n.Instructions, &n.MaxConcurrentCards, &canManage, &n.UpdatedAt); err != nil {
			return Graph{}, err
		}
		n.CanManageTeam = canManage != 0
		if n.ID == UserActorID {
			hasUser = true
			n.MaxConcurrentCards = 0
			n.CanManageTeam = false
		}
		graph.Nodes = append(graph.Nodes, n)
	}
	if err := nRows.Err(); err != nil {
		return Graph{}, err
	}
	if !hasUser {
		graph.Nodes = append([]Node{{
			ID: UserActorID,
			X:  defaultUserX,
			Y:  defaultUserY,
		}}, graph.Nodes...)
	}

	eRows, err := q.Query(`
		SELECT id, parent, child, label, hint, created_at, updated_at
		FROM team_edges
		WHERE diagram_id = ?
		ORDER BY created_at ASC, id ASC`,
		DefaultDiagramID,
	)
	if err != nil {
		if isMissingTableErr(err) {
			return graph, nil
		}
		return Graph{}, err
	}
	defer eRows.Close()

	for eRows.Next() {
		var e Edge
		if err := eRows.Scan(&e.ID, &e.Parent, &e.Child, &e.Label, &e.Hint, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return Graph{}, err
		}
		graph.Edges = append(graph.Edges, e)
	}
	if err := eRows.Err(); err != nil {
		return Graph{}, err
	}
	return graph, nil
}

// UpsertNode creates or updates one node's position and/or instructions.
func (s *Store) UpsertNode(nodeID string, patch NodePatch) (Node, error) {
	nodeID = strings.TrimSpace(nodeID)
	if err := s.validateActorID(nodeID, true); err != nil {
		return Node{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.beginImmediate()
	if err != nil {
		return Node{}, err
	}
	defer rollbackOnErr(tx, &err)

	now := nowUTC()
	if err = SeedDefaultsTx(tx, now); err != nil {
		return Node{}, err
	}

	cur, found, err := loadNodeTx(tx, nodeID)
	if err != nil {
		return Node{}, err
	}
	if !found {
		x, y := defaultUserX, defaultUserY
		if nodeID != UserActorID && (patch.X == nil || patch.Y == nil) {
			ax, ay, placeErr := autoPlaceChildTx(tx, DefaultDiagramID, "")
			if placeErr == nil {
				x, y = ax, ay
			}
		}
		cur = Node{ID: nodeID, X: x, Y: y, CanManageTeam: false}
	}
	if patch.DisplayName != nil {
		cur.DisplayName = sanitizeSingleLine(*patch.DisplayName, MaxDisplayNameRunes)
	}
	if patch.Description != nil {
		cur.Description = sanitizeSingleLine(*patch.Description, MaxDescriptionRunes)
	}
	if patch.X != nil {
		cur.X = *patch.X
	}
	if patch.Y != nil {
		cur.Y = *patch.Y
	}
	if patch.Instructions != nil {
		cur.Instructions = sanitizeMultiline(*patch.Instructions, MaxInstructionsRunes)
	}
	if patch.MaxConcurrentCards != nil {
		v := *patch.MaxConcurrentCards
		if v < 0 || v > MaxConcurrentCardsLimit {
			return Node{}, fmt.Errorf("%w: max_concurrent_cards must be between 0 and %d", ErrInvalidInput, MaxConcurrentCardsLimit)
		}
		if nodeID == UserActorID {
			cur.MaxConcurrentCards = 0
		} else {
			cur.MaxConcurrentCards = v
		}
	}
	if patch.CanManageTeam != nil {
		if nodeID == UserActorID {
			cur.CanManageTeam = false
		} else {
			cur.CanManageTeam = *patch.CanManageTeam
		}
	}
	if nodeID == UserActorID {
		cur.CanManageTeam = false
	}
	cur.UpdatedAt = now

	if _, err = tx.Exec(`
		INSERT INTO team_nodes (diagram_id, node_id, display_name, description, x, y, instructions, max_concurrent_cards, can_manage_team, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(diagram_id, node_id) DO UPDATE SET
			display_name = excluded.display_name,
			description = excluded.description,
			x = excluded.x,
			y = excluded.y,
			instructions = excluded.instructions,
			max_concurrent_cards = excluded.max_concurrent_cards,
			can_manage_team = excluded.can_manage_team,
			updated_at = excluded.updated_at`,
		DefaultDiagramID, cur.ID, cur.DisplayName, cur.Description, cur.X, cur.Y, cur.Instructions, cur.MaxConcurrentCards, boolToInt(cur.CanManageTeam), cur.UpdatedAt,
	); err != nil {
		return Node{}, err
	}
	if err = recordTeamEventTx(tx, "team.updated", now); err != nil {
		return Node{}, err
	}

	if err = tx.Commit(); err != nil {
		return Node{}, err
	}
	return cur, nil
}

// UpdateSettings updates team-wide settings on the active Team diagram.
func (s *Store) UpdateSettings(patch SettingsPatch) (Settings, error) {
	if patch.DefaultMaxConcurrentCards != nil {
		v := *patch.DefaultMaxConcurrentCards
		if v < MinConcurrentCards || v > MaxConcurrentCardsLimit {
			return Settings{}, fmt.Errorf("%w: default_max_concurrent_cards must be between %d and %d", ErrInvalidInput, MinConcurrentCards, MaxConcurrentCardsLimit)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.beginImmediate()
	if err != nil {
		return Settings{}, err
	}
	defer rollbackOnErr(tx, &err)

	now := nowUTC()
	if err = SeedDefaultsTx(tx, now); err != nil {
		return Settings{}, err
	}

	var curDefault int
	if err = tx.QueryRow(`SELECT default_max_concurrent_cards FROM team_diagrams WHERE id = ?`, DefaultDiagramID).Scan(&curDefault); err != nil {
		return Settings{}, err
	}
	nextDefault := clampConcurrency(curDefault)
	if patch.DefaultMaxConcurrentCards != nil {
		nextDefault = *patch.DefaultMaxConcurrentCards
	}

	if _, err = tx.Exec(`
		UPDATE team_diagrams
		SET default_max_concurrent_cards = ?, updated_at = ?
		WHERE id = ?`,
		nextDefault, now, DefaultDiagramID,
	); err != nil {
		return Settings{}, err
	}
	if err = recordTeamEventTx(tx, "team.updated", now); err != nil {
		return Settings{}, err
	}
	if err = tx.Commit(); err != nil {
		return Settings{}, err
	}
	return Settings{
		DiagramID:                 DefaultDiagramID,
		DefaultMaxConcurrentCards: nextDefault,
		UpdatedAt:                 now,
	}, nil
}

// EffectiveMaxConcurrentCards resolves the active parallel Kanban card cap for
// agentName: node override (team_nodes.max_concurrent_cards > 0), falling back
// to the team diagram default (team_diagrams.default_max_concurrent_cards),
// falling back to DefaultMaxConcurrentCards (8).
func (s *Store) EffectiveMaxConcurrentCards(agentName string) int {
	if s == nil || s.db == nil {
		return DefaultMaxConcurrentCards
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	agentName = strings.TrimSpace(agentName)
	if agentName != "" && agentName != UserActorID {
		var nodeCap int
		if err := s.db.QueryRow(`
			SELECT max_concurrent_cards
			FROM team_nodes
			WHERE diagram_id = ? AND node_id = ?`,
			DefaultDiagramID, agentName,
		).Scan(&nodeCap); err == nil && nodeCap > 0 {
			return clampConcurrency(nodeCap)
		}
	}

	var diagCap int
	if err := s.db.QueryRow(`
		SELECT default_max_concurrent_cards
		FROM team_diagrams
		WHERE id = ?`,
		DefaultDiagramID,
	).Scan(&diagCap); err == nil && diagCap > 0 {
		return clampConcurrency(diagCap)
	}
	return DefaultMaxConcurrentCards
}

// RemoveNode removes an agent node from the Team canvas along with all incident edges.
func (s *Store) RemoveNode(nodeID string) error {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return ErrInvalidInput
	}
	if nodeID == UserActorID {
		return ErrRootRemove
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.beginImmediate()
	if err != nil {
		return err
	}
	defer rollbackOnErr(tx, &err)

	if _, err = tx.Exec(`
		DELETE FROM team_edges
		WHERE diagram_id = ? AND (parent = ? OR child = ?)`,
		DefaultDiagramID, nodeID, nodeID,
	); err != nil {
		return err
	}
	if _, err = tx.Exec(`
		DELETE FROM team_nodes
		WHERE diagram_id = ? AND node_id = ?`,
		DefaultDiagramID, nodeID,
	); err != nil {
		return err
	}
	if err = recordTeamEventTx(tx, "team.updated", nowUTC()); err != nil {
		return err
	}

	err = tx.Commit()
	return err
}

// SaveLayout batch-updates canvas coordinates for existing/valid nodes in one transaction.
func (s *Store) SaveLayout(items []LayoutItem) error {
	if len(items) == 0 {
		return nil
	}
	for _, item := range items {
		if err := s.validateActorID(strings.TrimSpace(item.ID), true); err != nil {
			return err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.beginImmediate()
	if err != nil {
		return err
	}
	defer rollbackOnErr(tx, &err)

	now := nowUTC()
	if err = SeedDefaultsTx(tx, now); err != nil {
		return err
	}

	for _, item := range items {
		id := strings.TrimSpace(item.ID)
		if _, err = tx.Exec(`
			INSERT INTO team_nodes (diagram_id, node_id, x, y, instructions, updated_at)
			VALUES (?, ?, ?, ?, '', ?)
			ON CONFLICT(diagram_id, node_id) DO UPDATE SET
				x = excluded.x,
				y = excluded.y,
				updated_at = excluded.updated_at`,
			DefaultDiagramID, id, item.X, item.Y, now,
		); err != nil {
			return err
		}
	}

	if err = recordTeamEventTx(tx, "team.updated", now); err != nil {
		return err
	}

	err = tx.Commit()
	return err
}

// CreateEdge validates DAG constraints and inserts a new parent -> child link.
func (s *Store) CreateEdge(in CreateEdgeInput) (Edge, error) {
	parent := strings.TrimSpace(in.Parent)
	child := strings.TrimSpace(in.Child)
	if err := s.validateEdgeActors(parent, child); err != nil {
		return Edge{}, err
	}

	label := sanitizeSingleLine(in.Label, MaxLabelRunes)
	hint := sanitizeSingleLine(in.Hint, MaxHintRunes)

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.beginImmediate()
	if err != nil {
		return Edge{}, err
	}
	defer rollbackOnErr(tx, &err)

	now := nowUTC()
	if err = SeedDefaultsTx(tx, now); err != nil {
		return Edge{}, err
	}

	edges, err := loadEdgesTx(tx)
	if err != nil {
		return Edge{}, err
	}
	if err = validateDAGCandidate(edges, "", parent, child); err != nil {
		return Edge{}, err
	}

	// Auto-ensure both endpoints exist on the canvas, auto-placing child below parent.
	if err = ensureNodeExistsWithParentTx(tx, DefaultDiagramID, parent, "", now); err != nil {
		return Edge{}, err
	}
	if err = ensureNodeExistsWithParentTx(tx, DefaultDiagramID, child, parent, now); err != nil {
		return Edge{}, err
	}

	edge := Edge{
		ID:        uuid.NewString(),
		Parent:    parent,
		Child:     child,
		Label:     label,
		Hint:      hint,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if _, err = tx.Exec(`
		INSERT INTO team_edges (id, diagram_id, parent, child, label, hint, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		edge.ID, DefaultDiagramID, edge.Parent, edge.Child, edge.Label, edge.Hint, edge.CreatedAt, edge.UpdatedAt,
	); err != nil {
		return Edge{}, err
	}

	// Auto-enable team management when an agent is connected directly under Root ('user').
	if parent == UserActorID {
		if _, err = tx.Exec(`
			UPDATE team_nodes
			SET can_manage_team = 1, updated_at = ?
			WHERE diagram_id = ? AND node_id = ?`,
			now, DefaultDiagramID, child,
		); err != nil {
			return Edge{}, err
		}
	}
	if err = recordTeamEventTx(tx, "team.updated", now); err != nil {
		return Edge{}, err
	}

	if err = tx.Commit(); err != nil {
		return Edge{}, err
	}
	return edge, nil
}

// UpdateEdge edits label/hint/parent/child on an existing link with DAG validation.
func (s *Store) UpdateEdge(edgeID string, in UpdateEdgeInput) (Edge, error) {
	edgeID = strings.TrimSpace(edgeID)
	if edgeID == "" {
		return Edge{}, ErrEdgeNotFound
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.beginImmediate()
	if err != nil {
		return Edge{}, err
	}
	defer rollbackOnErr(tx, &err)

	edges, err := loadEdgesTx(tx)
	if err != nil {
		return Edge{}, err
	}
	var current *Edge
	for i := range edges {
		if edges[i].ID == edgeID {
			e := edges[i]
			current = &e
			break
		}
	}
	if current == nil {
		return Edge{}, ErrEdgeNotFound
	}

	oldParent := current.Parent
	oldChild := current.Child
	nextParent := current.Parent
	nextChild := current.Child
	nextLabel := current.Label
	nextHint := current.Hint
	if in.Parent != nil {
		nextParent = strings.TrimSpace(*in.Parent)
	}
	if in.Child != nil {
		nextChild = strings.TrimSpace(*in.Child)
	}
	if in.Label != nil {
		nextLabel = sanitizeSingleLine(*in.Label, MaxLabelRunes)
	}
	if in.Hint != nil {
		nextHint = sanitizeSingleLine(*in.Hint, MaxHintRunes)
	}

	if err = s.validateEdgeActors(nextParent, nextChild); err != nil {
		return Edge{}, err
	}
	if err = validateDAGCandidate(edges, edgeID, nextParent, nextChild); err != nil {
		return Edge{}, err
	}

	now := nowUTC()
	if err = ensureNodeExistsWithParentTx(tx, DefaultDiagramID, nextParent, "", now); err != nil {
		return Edge{}, err
	}
	if err = ensureNodeExistsWithParentTx(tx, DefaultDiagramID, nextChild, nextParent, now); err != nil {
		return Edge{}, err
	}

	if _, err = tx.Exec(`
		UPDATE team_edges
		SET parent = ?, child = ?, label = ?, hint = ?, updated_at = ?
		WHERE diagram_id = ? AND id = ?`,
		nextParent, nextChild, nextLabel, nextHint, now, DefaultDiagramID, edgeID,
	); err != nil {
		return Edge{}, err
	}

	// Sync can_manage_team only when the user -> child relationship changes.
	if oldParent == UserActorID && (nextParent != UserActorID || nextChild != oldChild) {
		if err = resetManageIfNoRootEdgeTx(tx, DefaultDiagramID, oldChild, now); err != nil {
			return Edge{}, err
		}
	}
	if nextParent == UserActorID && (oldParent != UserActorID || nextChild != oldChild) {
		if _, err = tx.Exec(`
			UPDATE team_nodes
			SET can_manage_team = 1, updated_at = ?
			WHERE diagram_id = ? AND node_id = ?`,
			now, DefaultDiagramID, nextChild,
		); err != nil {
			return Edge{}, err
		}
	}
	if err = recordTeamEventTx(tx, "team.updated", now); err != nil {
		return Edge{}, err
	}

	if err = tx.Commit(); err != nil {
		return Edge{}, err
	}
	current.Parent = nextParent
	current.Child = nextChild
	current.Label = nextLabel
	current.Hint = nextHint
	current.UpdatedAt = now
	return *current, nil
}

// DeleteEdge deletes one delegation link by id.
func (s *Store) DeleteEdge(edgeID string) error {
	edgeID = strings.TrimSpace(edgeID)
	if edgeID == "" {
		return ErrEdgeNotFound
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.beginImmediate()
	if err != nil {
		return err
	}
	defer rollbackOnErr(tx, &err)

	var parent, child string
	err = tx.QueryRow(`
		SELECT parent, child
		FROM team_edges
		WHERE diagram_id = ? AND id = ?`,
		DefaultDiagramID, edgeID,
	).Scan(&parent, &child)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEdgeNotFound
	}
	if err != nil {
		return err
	}

	if _, err = tx.Exec(`DELETE FROM team_edges WHERE diagram_id = ? AND id = ?`, DefaultDiagramID, edgeID); err != nil {
		return err
	}

	now := nowUTC()
	if parent == UserActorID {
		if err = resetManageIfNoRootEdgeTx(tx, DefaultDiagramID, child, now); err != nil {
			return err
		}
	}
	if err = recordTeamEventTx(tx, "team.updated", now); err != nil {
		return err
	}

	err = tx.Commit()
	return err
}

// RemoveAgent strips a deleted agent from all Team nodes and edges.
func (s *Store) RemoveAgent(agentName string) error {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" || agentName == UserActorID {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.beginImmediate()
	if err != nil {
		return err
	}
	defer rollbackOnErr(tx, &err)

	if _, err = tx.Exec(`DELETE FROM team_edges WHERE parent = ? OR child = ?`, agentName, agentName); err != nil {
		if isMissingTableErr(err) {
			return nil
		}
		return err
	}
	if _, err = tx.Exec(`DELETE FROM team_nodes WHERE node_id = ?`, agentName); err != nil {
		if isMissingTableErr(err) {
			return nil
		}
		return err
	}
	if err = recordTeamEventTx(tx, "team.updated", nowUTC()); err != nil {
		return err
	}
	err = tx.Commit()
	return err
}

// IsRootDirect reports whether agentName is connected directly below Root ('user')
// in the default team diagram.
func (s *Store) IsRootDirect(agentName string) (bool, error) {
	return s.IsRootDirectIn(DefaultDiagramID, agentName)
}

// IsRootDirectIn reports whether agentName is connected directly below Root ('user')
// in diagramID (defaults to DefaultDiagramID when empty).
func (s *Store) IsRootDirectIn(diagramID, agentName string) (bool, error) {
	if s == nil || s.db == nil {
		return false, nil
	}
	agentName = strings.TrimSpace(agentName)
	if agentName == "" || agentName == UserActorID {
		return false, nil
	}
	diagramID = normalizeDiagramID(diagramID)

	s.mu.Lock()
	defer s.mu.Unlock()

	var exists int
	err := s.db.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM team_edges
			WHERE diagram_id = ? AND parent = ? AND child = ?
		)`,
		diagramID, UserActorID, agentName,
	).Scan(&exists)
	if err != nil {
		if isMissingTableErr(err) {
			return false, nil
		}
		return false, err
	}
	return exists != 0, nil
}

// CanManageTeam reports whether agentName is allowed to manage agents and its
// team subtree in the default diagram: true ONLY when BOTH can_manage_team != 0
// AND an edge user -> agentName exists (defense in depth).
func (s *Store) CanManageTeam(agentName string) (bool, error) {
	return s.CanManageTeamIn(DefaultDiagramID, agentName)
}

// CanManageTeamIn reports whether agentName may manage agents and its team
// subtree in diagramID (defaults to DefaultDiagramID when empty).
func (s *Store) CanManageTeamIn(diagramID, agentName string) (bool, error) {
	if s == nil || s.db == nil {
		return false, nil
	}
	agentName = strings.TrimSpace(agentName)
	if agentName == "" || agentName == UserActorID {
		return false, nil
	}
	diagramID = normalizeDiagramID(diagramID)

	s.mu.Lock()
	defer s.mu.Unlock()

	var allowed int
	err := s.db.QueryRow(`
		SELECT EXISTS(
			SELECT 1
			FROM team_nodes n
			JOIN team_edges e
			  ON e.diagram_id = n.diagram_id
			 AND e.parent = ?
			 AND e.child = n.node_id
			WHERE n.diagram_id = ?
			  AND n.node_id = ?
			  AND n.can_manage_team != 0
		)`,
		UserActorID, diagramID, agentName,
	).Scan(&allowed)
	if err != nil {
		if isMissingTableErr(err) || isMissingColumnErr(err) {
			return false, nil
		}
		return false, err
	}
	return allowed != 0, nil
}

// CanManageTeamForAgent opens ~/.myaaw/controlplane/controlplane.db read-only
// and checks whether agentName has active Root-direct team management permission.
// Errors or a missing database quietly return false.
func CanManageTeamForAgent(agentName string) bool {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" || agentName == UserActorID {
		return false
	}
	path, err := agentdir.ControlPlaneDBPath()
	if err != nil || path == "" {
		return false
	}
	return CanManageTeamFromDBPath(path, agentName)
}

// CanManageTeamFromDBPath opens path read-only and checks CanManageTeam(agentName).
func CanManageTeamFromDBPath(path, agentName string) bool {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" || agentName == UserActorID || strings.TrimSpace(path) == "" {
		return false
	}
	if _, err := os.Stat(path); err != nil {
		return false
	}
	dsn := "file:" + path + "?mode=ro&_busy_timeout=2000"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return false
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	st := NewStore(db)
	ok, err := st.CanManageTeam(agentName)
	if err != nil {
		return false
	}
	return ok
}

// SubtreeOf returns a set containing agentName and all its descendants at any
// depth in the default team diagram via BFS.
func (s *Store) SubtreeOf(agentName string) (map[string]bool, error) {
	return s.SubtreeOfIn(DefaultDiagramID, agentName)
}

// SubtreeOfIn returns a set containing agentName and all its descendants at any
// depth in diagramID (defaults to DefaultDiagramID when empty) via BFS.
func (s *Store) SubtreeOfIn(diagramID, agentName string) (map[string]bool, error) {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" {
		return map[string]bool{}, nil
	}
	if s == nil || s.db == nil {
		return map[string]bool{agentName: true}, nil
	}
	diagramID = normalizeDiagramID(diagramID)

	s.mu.Lock()
	defer s.mu.Unlock()

	edges, err := loadEdgesInTx(s.db, diagramID)
	if err != nil {
		if isMissingTableErr(err) {
			return map[string]bool{agentName: true}, nil
		}
		return nil, err
	}
	return computeSubtree(edges, agentName), nil
}

// IsOwnedByOtherOrchestrator reports whether target is another Root-direct agent
// (target != caller) or lies within the subtree of another Root-direct agent
// O != caller in the default team diagram.
func (s *Store) IsOwnedByOtherOrchestrator(caller, target string) (bool, error) {
	return s.IsOwnedByOtherOrchestratorIn(DefaultDiagramID, caller, target)
}

// IsOwnedByOtherOrchestratorIn reports whether target is another Root-direct
// agent (target != caller) or lies within the subtree of another Root-direct
// agent O != caller in diagramID (defaults to DefaultDiagramID when empty).
func (s *Store) IsOwnedByOtherOrchestratorIn(diagramID, caller, target string) (bool, error) {
	caller = strings.TrimSpace(caller)
	target = strings.TrimSpace(target)
	if target == "" || target == caller {
		return false, nil
	}
	if s == nil || s.db == nil {
		return false, nil
	}
	diagramID = normalizeDiagramID(diagramID)

	s.mu.Lock()
	defer s.mu.Unlock()

	edges, err := loadEdgesInTx(s.db, diagramID)
	if err != nil {
		if isMissingTableErr(err) {
			return false, nil
		}
		return false, err
	}

	adj := make(map[string][]string, len(edges))
	var otherRoots []string
	for _, e := range edges {
		adj[e.Parent] = append(adj[e.Parent], e.Child)
		if e.Parent == UserActorID && e.Child != caller {
			otherRoots = append(otherRoots, e.Child)
		}
	}
	if len(otherRoots) == 0 {
		return false, nil
	}

	visited := make(map[string]bool, len(otherRoots))
	queue := make([]string, 0, len(otherRoots))
	for _, root := range otherRoots {
		if root == target {
			return true, nil
		}
		if !visited[root] {
			visited[root] = true
			queue = append(queue, root)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, child := range adj[cur] {
			if child == target {
				return true, nil
			}
			if !visited[child] {
				visited[child] = true
				queue = append(queue, child)
			}
		}
	}
	return false, nil
}

// HasManagerOutsideSubtree reports whether target has any direct manager
// (incoming edge parent -> target) whose parent is NOT inside SubtreeOf(caller).
// Used to prevent remove_team_node from removing a shared specialist managed by
// Root or another orchestrator's subtree.
func (s *Store) HasManagerOutsideSubtree(caller, target string) (bool, error) {
	return s.HasManagerOutsideSubtreeIn(DefaultDiagramID, caller, target)
}

// HasManagerOutsideSubtreeIn reports whether target has any direct manager
// outside SubtreeOfIn(diagramID, caller).
func (s *Store) HasManagerOutsideSubtreeIn(diagramID, caller, target string) (bool, error) {
	caller = strings.TrimSpace(caller)
	target = strings.TrimSpace(target)
	if target == "" {
		return false, nil
	}
	if s == nil || s.db == nil {
		return false, nil
	}
	diagramID = normalizeDiagramID(diagramID)

	s.mu.Lock()
	defer s.mu.Unlock()

	edges, err := loadEdgesInTx(s.db, diagramID)
	if err != nil {
		if isMissingTableErr(err) {
			return false, nil
		}
		return false, err
	}

	subtree := computeSubtree(edges, caller)
	for _, e := range edges {
		if e.Child == target && !subtree[e.Parent] {
			return true, nil
		}
	}
	return false, nil
}

// AutoPlaceChild computes tidy, non-overlapping canvas coordinates below parentID
// in the default team diagram.
func (s *Store) AutoPlaceChild(parentID string) (x, y float64, err error) {
	return s.AutoPlaceChildIn(DefaultDiagramID, parentID)
}

// AutoPlaceChildIn computes tidy, non-overlapping canvas coordinates below parentID
// in diagramID (defaults to DefaultDiagramID when empty).
func (s *Store) AutoPlaceChildIn(diagramID, parentID string) (x, y float64, err error) {
	if s == nil || s.db == nil {
		return defaultUserX, defaultUserY + autoPlaceStepY, nil
	}
	diagramID = normalizeDiagramID(diagramID)

	s.mu.Lock()
	defer s.mu.Unlock()

	return autoPlaceChildTx(s.db, diagramID, strings.TrimSpace(parentID))
}

// EmitExternalEvent inserts a lightweight change-log row into kanban_events so
// cross-process writes (e.g. from agent daemons or mcp-bridge) trigger Control
// Plane SSE fan-out (teams.updated / agents.updated) within 500ms.
func EmitExternalEvent(db *sql.DB, kind string) error {
	if db == nil {
		return ErrInvalidInput
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return ErrInvalidInput
	}
	_, err := db.Exec(`
		INSERT INTO kanban_events (kind, project_id, card_seq, payload_json, created_at)
		VALUES (?, '', 0, '{}', ?)`,
		kind, nowUTC(),
	)
	return err
}

// EmitExternalEvent records an external SSE event on this Store's database.
func (s *Store) EmitExternalEvent(kind string) error {
	if s == nil || s.db == nil {
		return ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return EmitExternalEvent(s.db, kind)
}

// EmitExternalEventDefault opens ~/.myaaw/controlplane/controlplane.db and
// records a cross-process SSE event (e.g. "agent.updated" or "team.updated").
func EmitExternalEventDefault(kind string) error {
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return ErrInvalidInput
	}
	path, err := agentdir.ControlPlaneDBPath()
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
		return nil
	}
	dsn := "file:" + path + "?_busy_timeout=5000&_journal_mode=WAL&_foreign_keys=on&_synchronous=NORMAL"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := EmitExternalEvent(db, kind); err != nil {
		if isMissingTableErr(err) {
			return nil
		}
		return err
	}
	return nil
}

// RecordEventTx inserts a change-log row into kanban_events inside tx.
func RecordEventTx(tx *sql.Tx, kind string) error {
	kind = strings.TrimSpace(kind)
	if tx == nil || kind == "" {
		return ErrInvalidInput
	}
	_, err := tx.Exec(`
		INSERT INTO kanban_events (kind, project_id, card_seq, payload_json, created_at)
		VALUES (?, '', 0, '{}', ?)`,
		kind, nowUTC(),
	)
	return err
}

// CanAssign reports whether caller may delegate a Kanban card to assignee
// according to the Team graph. It also returns caller's valid direct reports
// so error messages can guide the calling LLM.
func (s *Store) CanAssign(caller, assignee string) (bool, []string, error) {
	caller = strings.TrimSpace(caller)
	assignee = strings.TrimSpace(assignee)
	if caller == "" || assignee == "" {
		return false, nil, nil
	}
	if caller == UserActorID || caller == assignee {
		return true, nil, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT child FROM team_edges
		WHERE diagram_id = ? AND parent = ?
		ORDER BY child ASC`,
		DefaultDiagramID, caller,
	)
	if err != nil {
		if isMissingTableErr(err) {
			return false, nil, nil
		}
		return false, nil, err
	}
	defer rows.Close()

	var reports []string
	allowed := false
	for rows.Next() {
		var child string
		if err := rows.Scan(&child); err != nil {
			return false, nil, err
		}
		reports = append(reports, child)
		if child == assignee {
			allowed = true
		}
	}
	if err := rows.Err(); err != nil {
		return false, nil, err
	}
	return allowed, reports, nil
}

// DirectManagers returns the sorted direct parent actors of agentName.
func (s *Store) DirectManagers(agentName string) ([]string, error) {
	agentName = strings.TrimSpace(agentName)
	if agentName == "" {
		return nil, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT parent FROM team_edges
		WHERE diagram_id = ? AND child = ?
		ORDER BY parent ASC`,
		DefaultDiagramID, agentName,
	)
	if err != nil {
		if isMissingTableErr(err) {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()

	var managers []string
	for rows.Next() {
		var parent string
		if err := rows.Scan(&parent); err != nil {
			return nil, err
		}
		managers = append(managers, parent)
	}
	return managers, rows.Err()
}

// CanCoordinate reports whether caller may send a targeted question/comment to
// target: true when target is caller's direct manager, direct report, or peer
// sharing at least one direct manager.
func (s *Store) CanCoordinate(caller, target string) (bool, error) {
	caller = strings.TrimSpace(caller)
	target = strings.TrimSpace(target)
	if caller == "" || target == "" {
		return false, nil
	}
	if caller == UserActorID || target == UserActorID || caller == target {
		return true, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	graph, err := s.loadGraphLocked(s.db)
	if err != nil {
		return false, err
	}

	callerManagers := make(map[string]struct{})
	for _, e := range graph.Edges {
		if (e.Parent == caller && e.Child == target) || (e.Parent == target && e.Child == caller) {
			return true, nil
		}
		if e.Child == caller {
			callerManagers[e.Parent] = struct{}{}
		}
	}
	for _, e := range graph.Edges {
		if e.Child == target {
			if _, shared := callerManagers[e.Parent]; shared {
				return true, nil
			}
		}
	}
	return false, nil
}

// RemoveAgentFromDefaultDB is a convenience hook for AgentService.Delete when
// called without an explicit Store handle.
func RemoveAgentFromDefaultDB(agentName string) error {
	path, err := agentdir.ControlPlaneDBPath()
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
		return nil
	}
	st, err := OpenAt(path)
	if err != nil {
		return err
	}
	defer st.Close()
	return st.RemoveAgent(agentName)
}

func (s *Store) validateActorID(id string, allowUser bool) error {
	if id == "" {
		return ErrInvalidInput
	}
	if id == UserActorID {
		if allowUser {
			return nil
		}
		return ErrRootChild
	}
	if err := agentdir.ValidateName(id); err != nil {
		return fmt.Errorf("%w: %v", ErrUnknownNode, err)
	}
	exists := s.agentExists
	if exists == nil {
		exists = agentdir.AgentInitialized
	}
	if !exists(id) {
		return fmt.Errorf("%w: %s", ErrUnknownNode, id)
	}
	return nil
}

func (s *Store) validateEdgeActors(parent, child string) error {
	if parent == "" || child == "" {
		return ErrInvalidInput
	}
	if child == UserActorID {
		return ErrRootChild
	}
	if parent == child {
		return ErrSelfRelation
	}
	if err := s.validateActorID(parent, true); err != nil {
		return err
	}
	if err := s.validateActorID(child, false); err != nil {
		return err
	}
	return nil
}

func validateDAGCandidate(existing []Edge, ignoreEdgeID, parent, child string) error {
	if child == UserActorID {
		return ErrRootChild
	}
	if parent == child {
		return ErrSelfRelation
	}
	adj := make(map[string][]string, len(existing))
	for _, e := range existing {
		if ignoreEdgeID != "" && e.ID == ignoreEdgeID {
			continue
		}
		if e.Parent == parent && e.Child == child {
			return ErrDuplicateRelation
		}
		adj[e.Parent] = append(adj[e.Parent], e.Child)
	}
	// Adding parent -> child creates a cycle iff parent is reachable from child.
	visited := make(map[string]bool)
	stack := []string{child}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if cur == parent {
			return ErrCycle
		}
		if visited[cur] {
			continue
		}
		visited[cur] = true
		for _, next := range adj[cur] {
			if !visited[next] {
				stack = append(stack, next)
			}
		}
	}
	return nil
}

type sqlQueryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

func loadNodeTx(q sqlQueryer, nodeID string) (Node, bool, error) {
	var (
		n         Node
		canManage int
	)
	err := q.QueryRow(`
		SELECT node_id, display_name, description, x, y, instructions, max_concurrent_cards, can_manage_team, updated_at
		FROM team_nodes
		WHERE diagram_id = ? AND node_id = ?`,
		DefaultDiagramID, nodeID,
	).Scan(&n.ID, &n.DisplayName, &n.Description, &n.X, &n.Y, &n.Instructions, &n.MaxConcurrentCards, &canManage, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Node{}, false, nil
	}
	if err != nil {
		return Node{}, false, err
	}
	n.CanManageTeam = canManage != 0 && n.ID != UserActorID
	return n, true, nil
}

func loadEdgesTx(q sqlQueryer) ([]Edge, error) {
	return loadEdgesInTx(q, DefaultDiagramID)
}

func loadEdgesInTx(q sqlQueryer, diagramID string) ([]Edge, error) {
	rows, err := q.Query(`
		SELECT id, parent, child, label, hint, created_at, updated_at
		FROM team_edges
		WHERE diagram_id = ?
		ORDER BY created_at ASC, id ASC`,
		normalizeDiagramID(diagramID),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var edges []Edge
	for rows.Next() {
		var e Edge
		if err := rows.Scan(&e.ID, &e.Parent, &e.Child, &e.Label, &e.Hint, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		edges = append(edges, e)
	}
	return edges, rows.Err()
}

func computeSubtree(edges []Edge, root string) map[string]bool {
	root = strings.TrimSpace(root)
	if root == "" {
		return map[string]bool{}
	}
	adj := make(map[string][]string, len(edges))
	for _, e := range edges {
		adj[e.Parent] = append(adj[e.Parent], e.Child)
	}
	visited := map[string]bool{root: true}
	queue := []string{root}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, child := range adj[cur] {
			if !visited[child] {
				visited[child] = true
				queue = append(queue, child)
			}
		}
	}
	return visited
}

func resetManageIfNoRootEdgeTx(tx *sql.Tx, diagramID, nodeID, now string) error {
	var remaining int
	if err := tx.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM team_edges
			WHERE diagram_id = ? AND parent = ? AND child = ?
		)`,
		diagramID, UserActorID, nodeID,
	).Scan(&remaining); err != nil {
		return err
	}
	if remaining == 0 {
		if _, err := tx.Exec(`
			UPDATE team_nodes
			SET can_manage_team = 0, updated_at = ?
			WHERE diagram_id = ? AND node_id = ?`,
			now, diagramID, nodeID,
		); err != nil {
			return err
		}
	}
	return nil
}

type nodePos struct {
	id string
	x  float64
	y  float64
}

func autoPlaceChildTx(q sqlQueryer, diagramID, parentID string) (float64, float64, error) {
	diagramID = normalizeDiagramID(diagramID)
	rows, err := q.Query(`
		SELECT node_id, x, y
		FROM team_nodes
		WHERE diagram_id = ?`,
		diagramID,
	)
	if err != nil {
		if isMissingTableErr(err) {
			return defaultUserX, defaultUserY + autoPlaceStepY, nil
		}
		return 0, 0, err
	}
	defer rows.Close()

	var (
		nodes      []nodePos
		anchorX    = defaultUserX
		anchorY    = defaultUserY
		haveParent = false
		haveUser   = false
		userX      = defaultUserX
		userY      = defaultUserY
	)
	for rows.Next() {
		var p nodePos
		if err := rows.Scan(&p.id, &p.x, &p.y); err != nil {
			return 0, 0, err
		}
		nodes = append(nodes, p)
		if parentID != "" && p.id == parentID {
			anchorX, anchorY = p.x, p.y
			haveParent = true
		}
		if p.id == UserActorID {
			userX, userY = p.x, p.y
			haveUser = true
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	if !haveParent && haveUser {
		anchorX, anchorY = userX, userY
	}

	overlaps := func(cx, cy float64) bool {
		for _, n := range nodes {
			if math.Abs(n.x-cx) < autoPlaceMinDX && math.Abs(n.y-cy) < autoPlaceMinDY {
				return true
			}
		}
		return false
	}

	targetY := anchorY + autoPlaceStepY
	// Search symmetrical slots around anchorX: 0, +1, -1, +2, -2, ...
	for step := 0; step < 64; step++ {
		var offsets []int
		if step == 0 {
			offsets = []int{0}
		} else {
			offsets = []int{step, -step}
		}
		for _, off := range offsets {
			cx := anchorX + float64(off)*autoPlaceStepX
			if cx < autoPlaceMinX {
				continue
			}
			if !overlaps(cx, targetY) {
				return cx, targetY, nil
			}
		}
	}

	// Fallback: shift down one row if the entire band was saturated.
	return anchorX, targetY + autoPlaceStepY, nil
}

func ensureNodeExistsWithParentTx(tx *sql.Tx, diagramID, nodeID, parentID, now string) error {
	diagramID = normalizeDiagramID(diagramID)
	var exists int
	err := tx.QueryRow(`SELECT 1 FROM team_nodes WHERE diagram_id = ? AND node_id = ?`, diagramID, nodeID).Scan(&exists)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	x, y := defaultUserX, defaultUserY
	if nodeID != UserActorID {
		x, y, err = autoPlaceChildTx(tx, diagramID, parentID)
		if err != nil {
			return err
		}
	}
	_, err = tx.Exec(`
		INSERT OR IGNORE INTO team_nodes (diagram_id, node_id, x, y, instructions, can_manage_team, updated_at)
		VALUES (?, ?, ?, ?, '', 0, ?)`,
		diagramID, nodeID, x, y, now,
	)
	return err
}

func recordTeamEventTx(tx *sql.Tx, kind, now string) error {
	if _, err := tx.Exec(`
		INSERT INTO kanban_events (kind, project_id, card_seq, payload_json, created_at)
		VALUES (?, '', 0, '{}', ?)`,
		kind, now,
	); err != nil {
		if isMissingTableErr(err) {
			return nil
		}
		return err
	}
	return nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func isMissingColumnErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "no such column")
}

func (s *Store) beginImmediate() (*sql.Tx, error) {
	return s.db.Begin()
}

func rollbackOnErr(tx *sql.Tx, errp *error) {
	if errp != nil && *errp != nil {
		_ = tx.Rollback()
	}
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func isMissingTableErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "no such table")
}

// sanitizeSingleLine keeps a user-authored label or hint on one safe line and
// prevents early closing of the <team> XML block.
func sanitizeSingleLine(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	var b strings.Builder
	lastSpace := false
	for _, r := range value {
		if r == '<' || r == '>' {
			continue
		}
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			if !lastSpace && b.Len() > 0 {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return truncateRunes(strings.TrimSpace(b.String()), maxRunes)
}

// sanitizeMultiline preserves intentional line breaks in node instructions
// while neutralizing <team> / </team> tags and control characters.
func sanitizeMultiline(value string, maxRunes int) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range value {
		if r == '<' || r == '>' {
			continue
		}
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return truncateRunes(strings.TrimSpace(b.String()), maxRunes)
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= max {
			break
		}
		b.WriteRune(r)
		count++
	}
	return strings.TrimSpace(b.String())
}

// sortedKeys returns keys of a string map in ascending alphabetical order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
