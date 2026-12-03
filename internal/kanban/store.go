package kanban

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"myaaw/internal/agentdir"
	"myaaw/internal/teams"
	"myaaw/internal/workspaceguard"

	"github.com/google/uuid"
	_ "github.com/mattn/go-sqlite3"
)

// Store manages Kanban projects, cards, dependencies, comments, outbox
// triggers, and SSE events inside controlplane.db.
type Store struct {
	db            *sql.DB
	ownsDB        bool
	teams         *teams.Store
	mu            sync.Mutex
	validateDirFn func(agentName, rawDir string) (string, error)
}

// NewStore wraps an existing *sql.DB (such as ControlPlaneDB.DB()) and a
// *teams.Store sharing the same database.
func NewStore(db *sql.DB, teamStore *teams.Store) *Store {
	if teamStore == nil {
		teamStore = teams.NewStore(db)
	}
	return &Store{
		db:            db,
		ownsDB:        false,
		teams:         teamStore,
		validateDirFn: workspaceguard.ValidateDir,
	}
}

// SetWorkingDirValidator overrides working directory validation (ideal for tests).
func (s *Store) SetWorkingDirValidator(fn func(agentName, rawDir string) (string, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn == nil {
		s.validateDirFn = workspaceguard.ValidateDir
	} else {
		s.validateDirFn = fn
	}
}

// Teams returns the underlying Team store.
func (s *Store) Teams() *teams.Store {
	return s.teams
}

// OpenAt opens a SQLite database at path and ensures Team + Kanban tables exist
// (ideal for tests). Does not modify PRAGMA user_version.
func OpenAt(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create kanban db dir: %w", err)
		}
	}
	dsn := "file:" + path + "?_busy_timeout=5000&_journal_mode=WAL&_foreign_keys=on&_synchronous=NORMAL"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open kanban db: %w", err)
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
		db:            db,
		ownsDB:        true,
		teams:         teams.NewStore(db),
		validateDirFn: workspaceguard.ValidateDir,
	}, nil
}

// OpenDefault opens ~/.myaaw/controlplane/controlplane.db for cross-process
// agent tools (native and mcp-bridge). Does not alter PRAGMA user_version.
func OpenDefault() (*Store, error) {
	path, err := agentdir.ControlPlaneDBPath()
	if err != nil {
		return nil, err
	}
	return OpenAt(path)
}

// Close closes the underlying *sql.DB if owned by this Store.
func (s *Store) Close() error {
	if s != nil && s.ownsDB && s.db != nil {
		return s.db.Close()
	}
	return nil
}

// --- Projects ---

// ListProjects returns all projects with per-status card counts and active assignees.
func (s *Store) ListProjects() ([]Project, error) {
	page, err := s.ListProjectsPage(ProjectFilter{})
	if err != nil {
		return nil, err
	}
	return page.Projects, nil
}

// ListProjectsPage returns a filtered, optionally paginated slice of Kanban
// projects with per-status card counts and active assignees scoped only to the
// returned project IDs.
func (s *Store) ListProjectsPage(filter ProjectFilter) (ProjectPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Limit < 0 {
		filter.Limit = 0
	}
	if filter.Limit > 500 {
		filter.Limit = 500
	}

	var (
		conds []string
		args  []any
	)
	if q := strings.ToLower(strings.TrimSpace(filter.Search)); q != "" {
		pattern := "%" + q + "%"
		conds = append(conds, "(LOWER(name) LIKE ? OR LOWER(description) LIKE ? OR LOWER(working_dir) LIKE ?)")
		args = append(args, pattern, pattern, pattern)
	}
	whereClause := ""
	if len(conds) > 0 {
		whereClause = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM kanban_projects`+whereClause, args...).Scan(&total); err != nil {
		return ProjectPage{}, err
	}

	query := `
		SELECT id, name, description, working_dir, color, is_default, created_at, updated_at
		FROM kanban_projects` + whereClause + `
		ORDER BY is_default DESC, created_at ASC, id ASC`
	queryArgs := append([]any(nil), args...)
	if filter.Limit > 0 {
		query += ` LIMIT ? OFFSET ?`
		queryArgs = append(queryArgs, filter.Limit, filter.Offset)
	}

	rows, err := s.db.Query(query, queryArgs...)
	if err != nil {
		return ProjectPage{}, err
	}
	defer rows.Close()

	projects := make([]Project, 0)
	byID := make(map[string]int)
	for rows.Next() {
		var (
			p         Project
			isDefault int
		)
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.WorkingDir, &p.Color, &isDefault, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return ProjectPage{}, err
		}
		p.IsDefault = isDefault != 0
		p.CardCounts = map[string]int{}
		p.Assignees = []string{}
		byID[p.ID] = len(projects)
		projects = append(projects, p)
	}
	if err := rows.Err(); err != nil {
		return ProjectPage{}, err
	}

	pageCount := len(projects)
	if incID := strings.TrimSpace(filter.IncludeID); incID != "" && filter.Offset == 0 && strings.TrimSpace(filter.Search) == "" {
		if _, ok := byID[incID]; !ok {
			if incProject, incErr := loadProjectTx(s.db, incID); incErr == nil {
				incProject.CardCounts = map[string]int{}
				incProject.Assignees = []string{}
				byID[incProject.ID] = len(projects)
				projects = append(projects, incProject)
			}
		}
	}

	if len(projects) > 0 {
		const chunkSize = 400
		for start := 0; start < len(projects); start += chunkSize {
			end := start + chunkSize
			if end > len(projects) {
				end = len(projects)
			}
			chunk := projects[start:end]
			placeholders := make([]string, len(chunk))
			idArgs := make([]any, len(chunk))
			for i, p := range chunk {
				placeholders[i] = "?"
				idArgs[i] = p.ID
			}
			inClause := strings.Join(placeholders, ",")

			cRows, err := s.db.Query(`
				SELECT project_id, status, COUNT(*)
				FROM kanban_cards
				WHERE project_id IN (`+inClause+`)
				GROUP BY project_id, status`, idArgs...)
			if err != nil {
				return ProjectPage{}, err
			}
			for cRows.Next() {
				var (
					projectID string
					status    string
					count     int
				)
				if err := cRows.Scan(&projectID, &status, &count); err != nil {
					_ = cRows.Close()
					return ProjectPage{}, err
				}
				if idx, ok := byID[projectID]; ok {
					projects[idx].CardCounts[status] = count
					projects[idx].TotalCards += count
				}
			}
			cErr := cRows.Err()
			_ = cRows.Close()
			if cErr != nil {
				return ProjectPage{}, cErr
			}

			aRows, err := s.db.Query(`
				SELECT DISTINCT project_id, assignee
				FROM kanban_cards
				WHERE project_id IN (`+inClause+`) AND assignee != ''
				ORDER BY project_id ASC, assignee ASC`, idArgs...)
			if err != nil {
				return ProjectPage{}, err
			}
			for aRows.Next() {
				var projectID, assignee string
				if err := aRows.Scan(&projectID, &assignee); err != nil {
					_ = aRows.Close()
					return ProjectPage{}, err
				}
				if idx, ok := byID[projectID]; ok {
					projects[idx].Assignees = append(projects[idx].Assignees, assignee)
				}
			}
			aErr := aRows.Err()
			_ = aRows.Close()
			if aErr != nil {
				return ProjectPage{}, aErr
			}
		}
	}

	hasMore := filter.Limit > 0 && filter.Offset+pageCount < total
	return ProjectPage{
		Projects: projects,
		Total:    total,
		Limit:    filter.Limit,
		Offset:   filter.Offset,
		HasMore:  hasMore,
	}, nil
}

// GetProject returns one project by UUID with its summary card counts and assignees.
func (s *Store) GetProject(id string) (Project, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Project{}, ErrProjectNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := loadProjectTx(s.db, id)
	if err != nil {
		return Project{}, err
	}
	p.CardCounts = map[string]int{}
	p.Assignees = []string{}
	cRows, err := s.db.Query(`SELECT status, COUNT(*) FROM kanban_cards WHERE project_id = ? GROUP BY status`, p.ID)
	if err != nil {
		return Project{}, err
	}
	for cRows.Next() {
		var (
			st string
			n  int
		)
		if err := cRows.Scan(&st, &n); err != nil {
			_ = cRows.Close()
			return Project{}, err
		}
		p.CardCounts[st] = n
		p.TotalCards += n
	}
	cErr := cRows.Err()
	_ = cRows.Close()
	if cErr != nil {
		return Project{}, cErr
	}
	aRows, err := s.db.Query(`SELECT DISTINCT assignee FROM kanban_cards WHERE project_id = ? AND assignee != '' ORDER BY assignee ASC`, p.ID)
	if err != nil {
		return Project{}, err
	}
	for aRows.Next() {
		var assignee string
		if err := aRows.Scan(&assignee); err != nil {
			_ = aRows.Close()
			return Project{}, err
		}
		p.Assignees = append(p.Assignees, assignee)
	}
	aErr := aRows.Err()
	_ = aRows.Close()
	if aErr != nil {
		return Project{}, aErr
	}
	return p, nil
}

// DefaultProject returns the default "General" project (creating it if missing).
func (s *Store) DefaultProject() (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		p         Project
		isDefault int
	)
	err := s.db.QueryRow(`
		SELECT id, name, description, working_dir, color, is_default, created_at, updated_at
		FROM kanban_projects
		ORDER BY is_default DESC, created_at ASC
		LIMIT 1`,
	).Scan(&p.ID, &p.Name, &p.Description, &p.WorkingDir, &p.Color, &isDefault, &p.CreatedAt, &p.UpdatedAt)
	if err == nil {
		p.IsDefault = isDefault != 0
		return p, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Project{}, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return Project{}, err
	}
	if err := SeedDefaultsTx(tx, nowUTC()); err != nil {
		_ = tx.Rollback()
		return Project{}, err
	}
	if err := tx.Commit(); err != nil {
		return Project{}, err
	}

	err = s.db.QueryRow(`
		SELECT id, name, description, working_dir, color, is_default, created_at, updated_at
		FROM kanban_projects
		WHERE is_default = 1
		LIMIT 1`,
	).Scan(&p.ID, &p.Name, &p.Description, &p.WorkingDir, &p.Color, &isDefault, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return Project{}, err
	}
	p.IsDefault = isDefault != 0
	return p, nil
}

// CreateProject inserts a new UUIDv4 Kanban project board.
func (s *Store) CreateProject(in CreateProjectInput) (Project, error) {
	name := truncateRunes(strings.TrimSpace(in.Name), MaxProjectNameRunes)
	if name == "" {
		return Project{}, fmt.Errorf("%w: project name is required", ErrInvalidInput)
	}
	desc := truncateRunes(strings.TrimSpace(in.Description), MaxProjectDescRunes)
	color := normalizeProjectColor(strings.TrimSpace(in.Color))
	cleanWD, err := s.validateWorkingDir("", in.WorkingDir)
	if err != nil {
		return Project{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return Project{}, err
	}
	defer rollbackOnErr(tx, &err)

	now := nowUTC()
	p := Project{
		ID:          uuid.NewString(),
		Name:        name,
		Description: desc,
		WorkingDir:  cleanWD,
		Color:       color,
		IsDefault:   false,
		CardCounts:  map[string]int{},
		Assignees:   []string{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if _, err = tx.Exec(`
		INSERT INTO kanban_projects (id, name, description, working_dir, color, is_default, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 0, ?, ?)`,
		p.ID, p.Name, p.Description, p.WorkingDir, p.Color, p.CreatedAt, p.UpdatedAt,
	); err != nil {
		return Project{}, err
	}
	if err = appendEventTx(tx, "project.created", p.ID, 0, map[string]any{"project": p}, now); err != nil {
		return Project{}, err
	}
	if err = tx.Commit(); err != nil {
		return Project{}, err
	}
	return p, nil
}

// UpdateProject updates editable metadata on an existing project.
func (s *Store) UpdateProject(id string, in UpdateProjectInput) (Project, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Project{}, ErrProjectNotFound
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return Project{}, err
	}
	defer rollbackOnErr(tx, &err)

	p, err := loadProjectTx(tx, id)
	if err != nil {
		return Project{}, err
	}
	if in.Name != nil {
		name := truncateRunes(strings.TrimSpace(*in.Name), MaxProjectNameRunes)
		if name == "" {
			return Project{}, fmt.Errorf("%w: project name cannot be empty", ErrInvalidInput)
		}
		p.Name = name
	}
	if in.Description != nil {
		p.Description = truncateRunes(strings.TrimSpace(*in.Description), MaxProjectDescRunes)
	}
	if in.WorkingDir != nil {
		cleanWD, wdErr := s.validateWorkingDir("", *in.WorkingDir)
		if wdErr != nil {
			return Project{}, wdErr
		}
		p.WorkingDir = cleanWD
	}
	if in.Color != nil {
		p.Color = normalizeProjectColor(strings.TrimSpace(*in.Color))
	}
	now := nowUTC()
	p.UpdatedAt = now

	if _, err = tx.Exec(`
		UPDATE kanban_projects
		SET name = ?, description = ?, working_dir = ?, color = ?, updated_at = ?
		WHERE id = ?`,
		p.Name, p.Description, p.WorkingDir, p.Color, p.UpdatedAt, p.ID,
	); err != nil {
		return Project{}, err
	}
	if err = appendEventTx(tx, "project.updated", p.ID, 0, map[string]any{"project": p}, now); err != nil {
		return Project{}, err
	}
	if err = tx.Commit(); err != nil {
		return Project{}, err
	}
	return p, nil
}

// DeleteProject deletes a non-default project and all its cards.
func (s *Store) DeleteProject(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return ErrProjectNotFound
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer rollbackOnErr(tx, &err)

	p, err := loadProjectTx(tx, id)
	if err != nil {
		return err
	}
	if p.IsDefault {
		return ErrDefaultProjectProtected
	}

	if _, err = tx.Exec(`DELETE FROM kanban_projects WHERE id = ?`, id); err != nil {
		return err
	}
	if err = appendEventTx(tx, "project.deleted", id, 0, map[string]any{"project_id": id}, nowUTC()); err != nil {
		return err
	}
	err = tx.Commit()
	return err
}

// ResolveProjectID chooses the target project for an agent-created card:
//  1. explicitProjectID if given,
//  2. matching kanban_projects.working_dir if workingDir is non-empty,
//  3. default "General" project (is_default = 1).
func (s *Store) ResolveProjectID(explicitProjectID, workingDir string) (string, error) {
	explicitProjectID = strings.TrimSpace(explicitProjectID)
	if explicitProjectID != "" {
		p, err := s.GetProject(explicitProjectID)
		if err != nil {
			return "", err
		}
		return p.ID, nil
	}

	wd := strings.TrimSpace(workingDir)
	if wd != "" {
		s.mu.Lock()
		var matchedID string
		err := s.db.QueryRow(`
			SELECT id FROM kanban_projects
			WHERE working_dir != '' AND working_dir = ?
			ORDER BY is_default DESC, created_at ASC
			LIMIT 1`, wd,
		).Scan(&matchedID)
		s.mu.Unlock()
		if err == nil && matchedID != "" {
			return matchedID, nil
		}
	}

	def, err := s.DefaultProject()
	if err != nil {
		return "", err
	}
	return def.ID, nil
}

// --- Cards ---

// ListCards returns cards matching filter ordered by updated_at DESC, seq DESC
// (or the requested sort order).
func (s *Store) ListCards(filter CardFilter) ([]Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listCardsLocked(filter)
}

// ListCardsPage returns filtered, sorted, optionally paginated/compact cards
// along with server-computed cross-filtered facets and pagination metadata.
func (s *Store) ListCardsPage(filter CardFilter) (CardPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Limit < 0 {
		filter.Limit = 0
	}
	if filter.Limit > 500 {
		filter.Limit = 500
	}
	if filter.PerStatusLimit < 0 {
		filter.PerStatusLimit = 0
	}
	if filter.PerStatusLimit > 200 {
		filter.PerStatusLimit = 200
	}

	facets, err := s.queryCardFacetsLocked(filter)
	if err != nil {
		return CardPage{}, err
	}

	fullWhere, fullArgs := buildCardWhere(filter, true, true, true, true)
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM kanban_cards`+fullWhere, fullArgs...).Scan(&total); err != nil {
		return CardPage{}, err
	}

	cards, err := s.listCardsLocked(filter)
	if err != nil {
		return CardPage{}, err
	}

	hasMore := false
	if filter.PerStatusLimit > 0 {
		for st, count := range facets.StatusCounts {
			if filter.Status != "" && Status(st) != filter.Status {
				continue
			}
			if filter.Status == "" && filter.ExcludeOutcomes && (Status(st) == StatusFailed || Status(st) == StatusCancelled) {
				continue
			}
			if count > filter.PerStatusLimit {
				hasMore = true
				break
			}
		}
	} else if filter.Limit > 0 {
		hasMore = filter.Offset+len(cards) < total
	}

	return CardPage{
		Cards: cards,
		Pagination: CardPagination{
			Total:          total,
			Limit:          filter.Limit,
			Offset:         filter.Offset,
			PerStatusLimit: filter.PerStatusLimit,
			HasMore:        hasMore,
		},
		Facets: facets,
	}, nil
}

// GetOverview returns global Cockpit Kanban counts plus top compact spotlight
// cards (in_progress, blocked, review, failed) without loading entire boards.
func (s *Store) GetOverview(spotlightLimit int) (OverviewCounts, []Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if spotlightLimit <= 0 {
		spotlightLimit = 12
	}
	if spotlightLimit > 50 {
		spotlightLimit = 50
	}

	counts := OverviewCounts{
		StatusCounts: map[string]int{},
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM kanban_projects`).Scan(&counts.TotalProjects); err != nil {
		return OverviewCounts{}, nil, err
	}

	cRows, err := s.db.Query(`SELECT status, COUNT(*) FROM kanban_cards GROUP BY status`)
	if err != nil {
		return OverviewCounts{}, nil, err
	}
	defer cRows.Close()
	for cRows.Next() {
		var (
			st string
			n  int
		)
		if err := cRows.Scan(&st, &n); err != nil {
			return OverviewCounts{}, nil, err
		}
		counts.StatusCounts[st] = n
		counts.TotalCards += n
		switch Status(st) {
		case StatusBacklog, StatusTodo, StatusInProgress, StatusReview:
			counts.ActiveCards += n
		case StatusBlocked, StatusFailed:
			counts.AttentionCards += n
		}
	}
	if err := cRows.Err(); err != nil {
		return OverviewCounts{}, nil, err
	}

	rows, err := s.db.Query(`
		SELECT seq, project_id, parent_seq, depth, title, '', '',
		       creator, assignee, status, priority, project_ref, working_dir, '',
		       '', artifacts_json, '', review_rounds,
		       execution_conv_id, execution_agent, assignment_epoch, version,
		       created_at, updated_at
		FROM kanban_cards
		WHERE status IN ('in_progress', 'blocked', 'review', 'failed')
		ORDER BY
			CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 2 END ASC,
			updated_at DESC,
			seq DESC
		LIMIT ?`, spotlightLimit)
	if err != nil {
		return OverviewCounts{}, nil, err
	}
	defer rows.Close()

	spotlight := make([]Card, 0)
	bySeq := make(map[int64]int)
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			return OverviewCounts{}, nil, err
		}
		c.ArtifactCount = len(c.Artifacts)
		c.Artifacts = []string{}
		bySeq[c.Seq] = len(spotlight)
		spotlight = append(spotlight, c)
	}
	if err := rows.Err(); err != nil {
		return OverviewCounts{}, nil, err
	}
	if len(spotlight) > 0 {
		if err := hydrateCardSummaries(s.db, spotlight, bySeq); err != nil {
			return OverviewCounts{}, nil, err
		}
	}
	return counts, spotlight, nil
}

func buildCardWhere(
	filter CardFilter,
	includeStatus bool,
	includeExcludeOutcomes bool,
	includePriority bool,
	includeAssignee bool,
) (string, []any) {
	var (
		conds []string
		args  []any
	)
	if pid := strings.TrimSpace(filter.ProjectID); pid != "" {
		conds = append(conds, "project_id = ?")
		args = append(args, pid)
	}
	if includeStatus && filter.Status != "" {
		conds = append(conds, "status = ?")
		args = append(args, string(filter.Status))
	} else if includeExcludeOutcomes && filter.Status == "" && filter.ExcludeOutcomes {
		conds = append(conds, "status NOT IN ('failed', 'cancelled')")
	}
	if includePriority {
		if priority := Priority(strings.ToLower(strings.TrimSpace(string(filter.Priority)))); priority != "" {
			conds = append(conds, "priority = ?")
			args = append(args, string(priority))
		}
	}
	if includeAssignee {
		if assignee := strings.TrimSpace(filter.Assignee); assignee != "" {
			conds = append(conds, "assignee = ?")
			args = append(args, assignee)
		}
	}
	if creator := strings.TrimSpace(filter.Creator); creator != "" {
		conds = append(conds, "creator = ?")
		args = append(args, creator)
	}
	if filter.ParentSeq != nil {
		conds = append(conds, "parent_seq = ?")
		args = append(args, *filter.ParentSeq)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		pattern := "%" + strings.ToLower(q) + "%"
		if seq, err := ParseCardID(q); err == nil {
			conds = append(conds, "(seq = ? OR LOWER(title) LIKE ? OR LOWER(description) LIKE ? OR LOWER(criteria) LIKE ? OR LOWER(project_ref) LIKE ? OR LOWER(assignee) LIKE ?)")
			args = append(args, seq, pattern, pattern, pattern, pattern, pattern)
		} else {
			conds = append(conds, "(LOWER(title) LIKE ? OR LOWER(description) LIKE ? OR LOWER(criteria) LIKE ? OR LOWER(project_ref) LIKE ? OR LOWER(assignee) LIKE ?)")
			args = append(args, pattern, pattern, pattern, pattern, pattern)
		}
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func buildCardOrderBy(sortBy, sortDir string) string {
	dir := "DESC"
	if strings.EqualFold(strings.TrimSpace(sortDir), "asc") {
		dir = "ASC"
	}
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "seq", "id":
		return "seq " + dir
	case "title":
		return "LOWER(title) " + dir + ", seq DESC"
	case "status":
		return `CASE status
			WHEN 'backlog' THEN 0
			WHEN 'todo' THEN 1
			WHEN 'in_progress' THEN 2
			WHEN 'blocked' THEN 3
			WHEN 'review' THEN 4
			WHEN 'done' THEN 5
			WHEN 'failed' THEN 6
			WHEN 'cancelled' THEN 7
			ELSE 99 END ` + dir + `, updated_at DESC, seq DESC`
	case "priority":
		return `CASE priority
			WHEN 'urgent' THEN 0
			WHEN 'high' THEN 1
			WHEN 'medium' THEN 2
			WHEN 'low' THEN 3
			ELSE 2 END ` + dir + `, updated_at DESC, seq DESC`
	case "assignee":
		return "CASE WHEN assignee = '' THEN 1 ELSE 0 END ASC, LOWER(assignee) " + dir + ", seq DESC"
	case "created_at", "createdat":
		return "created_at " + dir + ", seq " + dir
	default:
		return "updated_at " + dir + ", seq " + dir
	}
}

func (s *Store) queryCardFacetsLocked(filter CardFilter) (CardFacets, error) {
	facets := CardFacets{
		StatusCounts:   map[string]int{},
		PriorityCounts: map[string]int{},
		AssigneeCounts: map[string]int{},
	}

	// 1. Status counts (filtered by search + assignee + priority, NOT status/exclude_outcomes).
	stWhere, stArgs := buildCardWhere(filter, false, false, true, true)
	stRows, err := s.db.Query(`SELECT status, COUNT(*) FROM kanban_cards`+stWhere+` GROUP BY status`, stArgs...)
	if err != nil {
		return CardFacets{}, err
	}
	defer stRows.Close()
	for stRows.Next() {
		var (
			st string
			n  int
		)
		if err := stRows.Scan(&st, &n); err != nil {
			return CardFacets{}, err
		}
		facets.StatusCounts[st] = n
	}
	if err := stRows.Err(); err != nil {
		return CardFacets{}, err
	}

	// 2. Priority counts (filtered by search + assignee + status, NOT priority/exclude_outcomes).
	prWhere, prArgs := buildCardWhere(filter, true, false, false, true)
	prRows, err := s.db.Query(`SELECT priority, COUNT(*) FROM kanban_cards`+prWhere+` GROUP BY priority`, prArgs...)
	if err != nil {
		return CardFacets{}, err
	}
	defer prRows.Close()
	for prRows.Next() {
		var (
			pr string
			n  int
		)
		if err := prRows.Scan(&pr, &n); err != nil {
			return CardFacets{}, err
		}
		facets.PriorityCounts[string(NormalizePriority(Priority(pr)))] += n
	}
	if err := prRows.Err(); err != nil {
		return CardFacets{}, err
	}

	// 3. Assignee counts (scoped to project + search so sidebar Assignees stays complete).
	asWhere, asArgs := buildCardWhere(filter, false, false, false, false)
	if asWhere == "" {
		asWhere = " WHERE assignee != ''"
	} else {
		asWhere += " AND assignee != ''"
	}
	asRows, err := s.db.Query(`SELECT assignee, COUNT(*) FROM kanban_cards`+asWhere+` GROUP BY assignee`, asArgs...)
	if err != nil {
		return CardFacets{}, err
	}
	defer asRows.Close()
	for asRows.Next() {
		var (
			assignee string
			n        int
		)
		if err := asRows.Scan(&assignee, &n); err != nil {
			return CardFacets{}, err
		}
		facets.AssigneeCounts[assignee] = n
	}
	if err := asRows.Err(); err != nil {
		return CardFacets{}, err
	}

	return facets, nil
}

func (s *Store) listCardsLocked(filter CardFilter) ([]Card, error) {
	whereClause, args := buildCardWhere(filter, true, true, true, true)
	selectCols := `seq, project_id, parent_seq, depth, title, description, criteria,
		       creator, assignee, status, priority, project_ref, working_dir, origin_chat_json,
		       result_summary, artifacts_json, review_feedback, review_rounds,
		       execution_conv_id, execution_agent, assignment_epoch, version,
		       created_at, updated_at`
	if filter.Compact {
		selectCols = `seq, project_id, parent_seq, depth, title, '', '',
		       creator, assignee, status, priority, project_ref, working_dir, '',
		       '', artifacts_json, '', review_rounds,
		       execution_conv_id, execution_agent, assignment_epoch, version,
		       created_at, updated_at`
	}

	var (
		query     string
		queryArgs []any
	)
	if filter.PerStatusLimit > 0 {
		query = `
			WITH ranked AS (
				SELECT ` + selectCols + `,
				       ROW_NUMBER() OVER (
				           PARTITION BY status
				           ORDER BY
				               CASE WHEN status IN ('done', 'failed', 'cancelled') THEN 0
				                    ELSE CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 2 END
				               END ASC,
				               updated_at DESC,
				               seq DESC
				       ) AS _rn
				FROM kanban_cards` + whereClause + `
			)
			SELECT seq, project_id, parent_seq, depth, title,
			       ` + func() string {
			if filter.Compact {
				return `'', ''`
			}
			return `description, criteria`
		}() + `,
			       creator, assignee, status, priority, project_ref, working_dir,
			       ` + func() string {
			if filter.Compact {
				return `'', '', artifacts_json, ''`
			}
			return `origin_chat_json, result_summary, artifacts_json, review_feedback`
		}() + `,
			       review_rounds, execution_conv_id, execution_agent, assignment_epoch, version,
			       created_at, updated_at
			FROM ranked
			WHERE _rn <= ?
			ORDER BY ` + buildCardOrderBy(filter.SortBy, filter.SortDir)
		queryArgs = append(append([]any(nil), args...), filter.PerStatusLimit)
	} else {
		query = `SELECT ` + selectCols + ` FROM kanban_cards` + whereClause + ` ORDER BY ` + buildCardOrderBy(filter.SortBy, filter.SortDir)
		queryArgs = append([]any(nil), args...)
		if filter.Limit > 0 {
			query += ` LIMIT ?`
			queryArgs = append(queryArgs, filter.Limit)
			if filter.Offset > 0 {
				query += ` OFFSET ?`
				queryArgs = append(queryArgs, filter.Offset)
			}
		}
	}

	rows, err := s.db.Query(query, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cards := make([]Card, 0)
	bySeq := make(map[int64]int)
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		c.ArtifactCount = len(c.Artifacts)
		if filter.Compact {
			c.Artifacts = []string{}
		}
		bySeq[c.Seq] = len(cards)
		cards = append(cards, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(cards) > 0 {
		if err := hydrateCardSummaries(s.db, cards, bySeq); err != nil {
			return nil, err
		}
	}
	return cards, nil
}

// GetCard returns one card by numeric sequence.
func (s *Store) GetCard(seq int64) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return loadCardWithDeps(s.db, seq)
}

// GetCardDetail returns full details for a card including parent, subtasks,
// dependents, comments, and recent triggers.
func (s *Store) GetCardDetail(seq int64) (CardDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	card, err := loadCardWithDeps(s.db, seq)
	if err != nil {
		return CardDetail{}, err
	}
	detail := CardDetail{
		Card:          card,
		Subtasks:      []Card{},
		Blocks:        []string{},
		Comments:      []Comment{},
		StatusHistory: []StatusHistoryEntry{},
		Triggers:      []Trigger{},
	}

	if card.ParentSeq != nil {
		if parent, pErr := loadCardWithDeps(s.db, *card.ParentSeq); pErr == nil {
			detail.Parent = &parent
		}
	}

	// Subtasks.
	subRows, err := s.db.Query(`
		SELECT seq, project_id, parent_seq, depth, title, description, criteria,
		       creator, assignee, status, priority, project_ref, working_dir, origin_chat_json,
		       result_summary, artifacts_json, review_feedback, review_rounds,
		       execution_conv_id, execution_agent, assignment_epoch, version,
		       created_at, updated_at
		FROM kanban_cards
		WHERE parent_seq = ?
		ORDER BY seq ASC`, seq,
	)
	if err != nil {
		return CardDetail{}, err
	}
	defer subRows.Close()
	subBySeq := make(map[int64]int)
	for subRows.Next() {
		sub, err := scanCard(subRows)
		if err != nil {
			return CardDetail{}, err
		}
		subBySeq[sub.Seq] = len(detail.Subtasks)
		detail.Subtasks = append(detail.Subtasks, sub)
	}
	if err := subRows.Err(); err != nil {
		return CardDetail{}, err
	}
	if len(detail.Subtasks) > 0 {
		if err := hydrateBlockedBy(s.db, detail.Subtasks, subBySeq); err != nil {
			return CardDetail{}, err
		}
	}

	// Cards blocked by this card.
	bRows, err := s.db.Query(`
		SELECT card_seq FROM kanban_card_dependencies
		WHERE blocked_by_seq = ?
		ORDER BY card_seq ASC`, seq,
	)
	if err != nil {
		return CardDetail{}, err
	}
	defer bRows.Close()
	for bRows.Next() {
		var depSeq int64
		if err := bRows.Scan(&depSeq); err != nil {
			return CardDetail{}, err
		}
		detail.Blocks = append(detail.Blocks, FormatCardID(depSeq))
	}
	if err := bRows.Err(); err != nil {
		return CardDetail{}, err
	}

	// Comments.
	cRows, err := s.db.Query(`
		SELECT id, card_seq, author, target_actor, kind, body, created_at
		FROM kanban_card_comments
		WHERE card_seq = ?
		ORDER BY created_at ASC, id ASC`, seq,
	)
	if err != nil {
		return CardDetail{}, err
	}
	defer cRows.Close()
	for cRows.Next() {
		var cm Comment
		if err := cRows.Scan(&cm.ID, &cm.CardSeq, &cm.Author, &cm.TargetActor, &cm.Kind, &cm.Body, &cm.CreatedAt); err != nil {
			return CardDetail{}, err
		}
		cm.CardID = FormatCardID(cm.CardSeq)
		detail.Comments = append(detail.Comments, cm)
	}
	if err := cRows.Err(); err != nil {
		return CardDetail{}, err
	}

	// Status history (chronological oldest -> newest).
	hRows, err := s.db.Query(`
		SELECT id, card_seq, from_status, to_status, actor, note, created_at
		FROM kanban_card_status_history
		WHERE card_seq = ?
		ORDER BY id ASC`, seq,
	)
	if err != nil {
		return CardDetail{}, err
	}
	defer hRows.Close()
	for hRows.Next() {
		var (
			entry       StatusHistoryEntry
			fromStr     string
			toStr       string
		)
		if err := hRows.Scan(&entry.ID, &entry.CardSeq, &fromStr, &toStr, &entry.Actor, &entry.Note, &entry.CreatedAt); err != nil {
			return CardDetail{}, err
		}
		entry.CardID = FormatCardID(entry.CardSeq)
		entry.FromStatus = Status(fromStr)
		entry.ToStatus = Status(toStr)
		detail.StatusHistory = append(detail.StatusHistory, entry)
	}
	if err := hRows.Err(); err != nil {
		return CardDetail{}, err
	}

	// Recent triggers.
	tRows, err := s.db.Query(`
		SELECT id, project_id, card_seq, target_actor, trigger_type, dedupe_key,
		       assignment_epoch, payload_json, status, attempts, max_attempts,
		       next_run_at, lease_until, last_error, created_at, updated_at
		FROM kanban_triggers
		WHERE card_seq = ?
		ORDER BY id DESC
		LIMIT 20`, seq,
	)
	if err != nil {
		return CardDetail{}, err
	}
	defer tRows.Close()
	for tRows.Next() {
		tr, err := scanTrigger(tRows)
		if err != nil {
			return CardDetail{}, err
		}
		detail.Triggers = append(detail.Triggers, tr)
	}
	if err := tRows.Err(); err != nil {
		return CardDetail{}, err
	}

	return detail, nil
}

// CreateCard creates a new card, validates Team delegation & dependency rules,
// and atomically enqueues an "assigned" wake-up trigger when actionable.
func (s *Store) CreateCard(caller string, in CreateCardInput) (Card, error) {
	caller = strings.TrimSpace(caller)
	if caller == "" {
		caller = teams.UserActorID
	}

	title := truncateRunes(strings.TrimSpace(in.Title), MaxCardTitleRunes)
	if title == "" {
		return Card{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}
	description := truncateRunes(strings.TrimSpace(in.Description), MaxCardDescRunes)
	criteria := truncateRunes(strings.TrimSpace(in.Criteria), MaxCriteriaRunes)
	assignee := strings.TrimSpace(in.Assignee)
	if assignee == teams.UserActorID {
		return Card{}, fmt.Errorf("%w: user cannot be assigned as an agent worker", ErrInvalidInput)
	}

	if assignee != "" {
		if err := s.checkDelegation(caller, assignee); err != nil {
			return Card{}, err
		}
	}

	var parentSeq *int64
	if strings.TrimSpace(in.ParentID) != "" {
		parsed, err := ParseCardID(in.ParentID)
		if err != nil {
			return Card{}, err
		}
		parentSeq = &parsed
	}

	blockedBySeqs, err := parseCardIDList(in.BlockedBy)
	if err != nil {
		return Card{}, err
	}

	status := in.Status
	if status == "" {
		if assignee != "" {
			status = StatusTodo
		} else {
			status = StatusBacklog
		}
	}
	if !ValidStatus(status) {
		return Card{}, fmt.Errorf("%w: %s", ErrInvalidStatus, status)
	}

	priority := Priority(strings.ToLower(strings.TrimSpace(string(in.Priority))))
	if priority == "" {
		priority = DefaultPriority
	} else if !ValidPriority(priority) {
		return Card{}, fmt.Errorf("%w: invalid priority %q", ErrInvalidInput, in.Priority)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return Card{}, err
	}
	defer rollbackOnErr(tx, &err)

	now := nowUTC()
	if err = SeedDefaultsTx(tx, now); err != nil {
		return Card{}, err
	}

	var (
		projectID  = strings.TrimSpace(in.ProjectID)
		workingDir = strings.TrimSpace(in.WorkingDir)
		projectRef = strings.TrimSpace(in.ProjectRef)
		originChat = in.OriginChat
		depth      = 0
	)

	if parentSeq != nil {
		parent, pErr := loadCardWithDeps(tx, *parentSeq)
		if pErr != nil {
			return Card{}, pErr
		}
		depth = parent.Depth + 1
		if depth > MaxDelegationDepth {
			return Card{}, fmt.Errorf("%w (limit %d)", ErrMaxDepthExceeded, MaxDelegationDepth)
		}
		var subCount int
		if err = tx.QueryRow(`SELECT COUNT(*) FROM kanban_cards WHERE parent_seq = ?`, *parentSeq).Scan(&subCount); err != nil {
			return Card{}, err
		}
		if subCount >= MaxSubtasksPerCard {
			return Card{}, fmt.Errorf("%w (limit %d)", ErrMaxSubtasksExceeded, MaxSubtasksPerCard)
		}
		if projectID == "" {
			projectID = parent.ProjectID
		}
		if workingDir == "" {
			workingDir = parent.WorkingDir
		}
		if projectRef == "" {
			projectRef = parent.ProjectRef
		}
		if originChat == nil {
			originChat = parent.OriginChat
		}
	}

	// Resolve project if still empty.
	var project Project
	if projectID != "" {
		project, err = loadProjectTx(tx, projectID)
		if err != nil {
			return Card{}, err
		}
	} else {
		project, err = resolveProjectTx(tx, workingDir)
		if err != nil {
			return Card{}, err
		}
		projectID = project.ID
	}

	if workingDir == "" {
		workingDir = project.WorkingDir
	}
	if workingDir != "" {
		cleanWD, wdErr := s.validateWorkingDir("", workingDir)
		if wdErr != nil {
			return Card{}, wdErr
		}
		workingDir = cleanWD
	}
	if projectRef == "" {
		projectRef = project.Name
	}

	// Verify all blocked_by targets exist and check if any are not yet done.
	hasUnfinishedBlocker := false
	for _, bSeq := range blockedBySeqs {
		bCard, bErr := loadCardBasic(tx, bSeq)
		if bErr != nil {
			return Card{}, fmt.Errorf("%w: blocker #%d not found", ErrInvalidInput, bSeq)
		}
		if bCard.Status != StatusDone {
			hasUnfinishedBlocker = true
		}
	}
	if hasUnfinishedBlocker && status == StatusTodo {
		status = StatusBlocked
	}

	originJSON := ""
	if originChat != nil {
		raw, _ := json.Marshal(originChat)
		originJSON = string(raw)
	}

	epoch := 0
	if assignee != "" {
		epoch = 1
	}

	var parentVal any
	if parentSeq != nil {
		parentVal = *parentSeq
	}

	res, err := tx.Exec(`
		INSERT INTO kanban_cards (
			project_id, parent_seq, depth, title, description, criteria,
			creator, assignee, status, priority, project_ref, working_dir, origin_chat_json,
			result_summary, artifacts_json, review_feedback, review_rounds,
			execution_conv_id, execution_agent, assignment_epoch, version,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '[]', '', 0, '', '', ?, 1, ?, ?)`,
		projectID, parentVal, depth, title, description, criteria,
		caller, assignee, string(status), string(priority), projectRef, workingDir, originJSON,
		epoch, now, now,
	)
	if err != nil {
		return Card{}, err
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return Card{}, err
	}

	if err = appendStatusHistoryTx(tx, seq, "", status, caller, "created", now); err != nil {
		return Card{}, err
	}

	for _, bSeq := range blockedBySeqs {
		if bSeq == seq {
			return Card{}, ErrDependencyCycle
		}
		if _, err = tx.Exec(`
			INSERT OR IGNORE INTO kanban_card_dependencies (card_seq, blocked_by_seq, created_at)
			VALUES (?, ?, ?)`,
			seq, bSeq, now,
		); err != nil {
			return Card{}, err
		}
	}

	if status == StatusTodo && assignee != "" {
		if err = enqueueTriggerTx(tx, projectID, seq, assignee, TriggerAssigned,
			fmt.Sprintf("assigned:%d:e%d", seq, epoch), epoch, map[string]any{"reason": "created"}, now); err != nil {
			return Card{}, err
		}
	}

	card, err := loadCardWithDeps(tx, seq)
	if err != nil {
		return Card{}, err
	}
	if err = appendEventTx(tx, "card.created", projectID, seq, map[string]any{"card": card}, now); err != nil {
		return Card{}, err
	}
	if err = tx.Commit(); err != nil {
		return Card{}, err
	}
	return card, nil
}

// UpdateCard mutates fields on an existing card, enforcing permissions,
// delegation links, dependency DAG, and wake-up triggers when actionable.
func (s *Store) UpdateCard(caller string, seq int64, in UpdateCardInput) (Card, error) {
	caller = strings.TrimSpace(caller)
	if caller == "" {
		caller = teams.UserActorID
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return Card{}, err
	}
	defer rollbackOnErr(tx, &err)

	cur, err := loadCardWithDeps(tx, seq)
	if err != nil {
		return Card{}, err
	}
	if err = s.checkCanMutate(caller, cur); err != nil {
		return Card{}, err
	}

	next := cur
	assigneeChanged := false
	statusChanged := false

	if in.Title != nil {
		t := truncateRunes(strings.TrimSpace(*in.Title), MaxCardTitleRunes)
		if t == "" {
			return Card{}, fmt.Errorf("%w: title cannot be empty", ErrInvalidInput)
		}
		next.Title = t
	}
	if in.Description != nil {
		next.Description = truncateRunes(strings.TrimSpace(*in.Description), MaxCardDescRunes)
	}
	if in.Criteria != nil {
		next.Criteria = truncateRunes(strings.TrimSpace(*in.Criteria), MaxCriteriaRunes)
	}
	if in.ProjectRef != nil {
		next.ProjectRef = strings.TrimSpace(*in.ProjectRef)
	}
	if in.WorkingDir != nil {
		cleanWD, wdErr := s.validateWorkingDir("", *in.WorkingDir)
		if wdErr != nil {
			return Card{}, wdErr
		}
		next.WorkingDir = cleanWD
	}
	if in.ResultSummary != nil {
		next.ResultSummary = truncateRunes(strings.TrimSpace(*in.ResultSummary), MaxResultRunes)
	}
	if in.Artifacts != nil {
		next.Artifacts = sanitizeArtifacts(*in.Artifacts)
	}

	if in.Assignee != nil {
		a := strings.TrimSpace(*in.Assignee)
		if a == teams.UserActorID {
			return Card{}, fmt.Errorf("%w: user cannot be assigned as an agent worker", ErrInvalidInput)
		}
		if a != cur.Assignee {
			if a != "" {
				if err = s.checkDelegation(caller, a); err != nil {
					return Card{}, err
				}
			}
			next.Assignee = a
			assigneeChanged = true
			next.AssignmentEpoch++
			next.ExecutionConvID = ""
			next.ExecutionAgent = ""
		}
	}

	if in.Status != nil {
		if !ValidStatus(*in.Status) {
			return Card{}, fmt.Errorf("%w: %s", ErrInvalidStatus, *in.Status)
		}
		if *in.Status != cur.Status {
			next.Status = *in.Status
			statusChanged = true
		}
	}
	if in.Priority != nil {
		p := Priority(strings.ToLower(strings.TrimSpace(string(*in.Priority))))
		if p == "" {
			p = DefaultPriority
		}
		if !ValidPriority(p) {
			return Card{}, fmt.Errorf("%w: invalid priority %q", ErrInvalidInput, *in.Priority)
		}
		next.Priority = p
	}

	now := nowUTC()

	// Update dependencies if provided, validating DAG acyclicity.
	var nextBlockers []int64
	if in.BlockedBy != nil {
		nextBlockers, err = parseCardIDList(*in.BlockedBy)
		if err != nil {
			return Card{}, err
		}
		if err = validateDependencyDAGTx(tx, seq, nextBlockers); err != nil {
			return Card{}, err
		}
		if _, err = tx.Exec(`DELETE FROM kanban_card_dependencies WHERE card_seq = ?`, seq); err != nil {
			return Card{}, err
		}
		for _, bSeq := range nextBlockers {
			if _, err = tx.Exec(`
				INSERT OR IGNORE INTO kanban_card_dependencies (card_seq, blocked_by_seq, created_at)
				VALUES (?, ?, ?)`,
				seq, bSeq, now,
			); err != nil {
				return Card{}, err
			}
		}
	} else {
		nextBlockers, _ = parseCardIDList(cur.BlockedBy)
	}

	// Check unfinished blockers when moving into todo.
	hasUnfinishedBlocker := false
	for _, bSeq := range nextBlockers {
		if bCard, bErr := loadCardBasic(tx, bSeq); bErr == nil && bCard.Status != StatusDone {
			hasUnfinishedBlocker = true
			break
		}
	}
	if hasUnfinishedBlocker && next.Status == StatusTodo {
		next.Status = StatusBlocked
		statusChanged = next.Status != cur.Status
	}
	// Race guard: if a caller sets status=blocked with explicit blocked_by
	// dependencies, but every referenced blocker already reached done before this
	// transaction committed, never strand the card in blocked — stay in_progress
	// (if mid-execution) or transition to todo so it proceeds immediately.
	if !hasUnfinishedBlocker && len(nextBlockers) > 0 && in.BlockedBy != nil && next.Status == StatusBlocked {
		if cur.Status == StatusInProgress {
			next.Status = StatusInProgress
		} else {
			next.Status = StatusTodo
		}
		statusChanged = next.Status != cur.Status
	}

	if assigneeChanged || (statusChanged && (next.Status == StatusBacklog || IsTerminalStatus(next.Status))) {
		if _, err = tx.Exec(`
			UPDATE kanban_triggers
			SET status = ?, updated_at = ?
			WHERE card_seq = ? AND status = ?`,
			TriggerStatusStale, now, seq, TriggerStatusPending,
		); err != nil {
			return Card{}, err
		}
	}

	next.Version++
	next.UpdatedAt = now
	artifactsJSON := marshalStringSlice(next.Artifacts)

	if _, err = tx.Exec(`
		UPDATE kanban_cards
		SET title = ?, description = ?, criteria = ?, assignee = ?, status = ?, priority = ?,
		    project_ref = ?, working_dir = ?, result_summary = ?, artifacts_json = ?,
		    execution_conv_id = ?, execution_agent = ?, assignment_epoch = ?,
		    version = ?, updated_at = ?
		WHERE seq = ?`,
		next.Title, next.Description, next.Criteria, next.Assignee, string(next.Status), string(NormalizePriority(next.Priority)),
		next.ProjectRef, next.WorkingDir, next.ResultSummary, artifactsJSON,
		next.ExecutionConvID, next.ExecutionAgent, next.AssignmentEpoch,
		next.Version, next.UpdatedAt, seq,
	); err != nil {
		return Card{}, err
	}

	if statusChanged {
		historyNote := ""
		if IsTerminalStatus(cur.Status) && !IsTerminalStatus(next.Status) {
			historyNote = "reopened"
		}
		if err = appendStatusHistoryTx(tx, seq, cur.Status, next.Status, caller, historyNote, now); err != nil {
			return Card{}, err
		}
	}

	// Enqueue wake-up trigger if card entered actionable todo state, was moved
	// directly into in_progress by a manager/user, or changed assignee while active.
	shouldWakeAssignee := false
	if next.Assignee != "" && !hasUnfinishedBlocker {
		if next.Status == StatusTodo && (assigneeChanged || cur.Status != StatusTodo) {
			shouldWakeAssignee = true
		} else if next.Status == StatusInProgress && (assigneeChanged || (cur.Status != StatusInProgress && caller != next.Assignee)) {
			shouldWakeAssignee = true
		}
	}
	if shouldWakeAssignee {
		if next.AssignmentEpoch == 0 {
			next.AssignmentEpoch = 1
			_, _ = tx.Exec(`UPDATE kanban_cards SET assignment_epoch = 1 WHERE seq = ?`, seq)
		}
		if err = enqueueTriggerTx(tx, next.ProjectID, seq, next.Assignee, TriggerAssigned,
			fmt.Sprintf("assigned:%d:e%d:v%d", seq, next.AssignmentEpoch, next.Version),
			next.AssignmentEpoch, map[string]any{"reason": "updated"}, now); err != nil {
			return Card{}, err
		}
	}

	// If moved to done (e.g. manually dragged by user), auto-unblock dependents & notify parent.
	if statusChanged && next.Status == StatusDone {
		if err = unblockDependentsTx(tx, seq, now); err != nil {
			return Card{}, err
		}
		if err = notifyAfterCardStateTx(tx, next, now); err != nil {
			return Card{}, err
		}
	} else if statusChanged && (next.Status == StatusReview || next.Status == StatusFailed || next.Status == StatusCancelled) {
		if err = notifyAfterCardStateTx(tx, next, now); err != nil {
			return Card{}, err
		}
	} else if statusChanged && next.Status == StatusBlocked && !hasUnfinishedBlocker && caller != next.Creator {
		if err = notifyAfterCardStateTx(tx, next, now); err != nil {
			return Card{}, err
		}
	}

	saved, err := loadCardWithDeps(tx, seq)
	if err != nil {
		return Card{}, err
	}
	if err = appendEventTx(tx, "card.updated", saved.ProjectID, seq, map[string]any{"card": saved}, now); err != nil {
		return Card{}, err
	}
	if err = tx.Commit(); err != nil {
		return Card{}, err
	}
	return saved, nil
}

// SubmitResult records execution output and transitions the card to:
//   - StatusReview when StatusDone is submitted on a card created by another actor,
//   - StatusDone when self-assigned (creator == assignee) or submitted by "user",
//   - StatusFailed when StatusFailed is submitted.
func (s *Store) SubmitResult(caller string, seq int64, in SubmitResultInput) (Card, error) {
	caller = strings.TrimSpace(caller)
	if caller == "" {
		caller = teams.UserActorID
	}
	if in.Status == "" {
		in.Status = StatusDone
	}
	if in.Status != StatusDone && in.Status != StatusFailed {
		return Card{}, fmt.Errorf("%w: submit_result status must be done or failed", ErrInvalidStatus)
	}
	summary := truncateRunes(strings.TrimSpace(in.ResultSummary), MaxResultRunes)
	if summary == "" {
		return Card{}, fmt.Errorf("%w: result_summary is required", ErrInvalidInput)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return Card{}, err
	}
	defer rollbackOnErr(tx, &err)

	cur, err := loadCardWithDeps(tx, seq)
	if err != nil {
		return Card{}, err
	}
	if err = s.checkCanMutate(caller, cur); err != nil {
		return Card{}, err
	}

	targetStatus := in.Status
	if in.Status == StatusDone && caller != teams.UserActorID && cur.Creator != "" && cur.Creator != cur.Assignee {
		targetStatus = StatusReview
	}

	now := nowUTC()
	next := cur
	next.Status = targetStatus
	next.ResultSummary = summary
	if len(in.Artifacts) > 0 {
		next.Artifacts = sanitizeArtifacts(in.Artifacts)
	}
	next.Version++
	next.UpdatedAt = now

	if _, err = tx.Exec(`
		UPDATE kanban_cards
		SET status = ?, result_summary = ?, artifacts_json = ?, version = ?, updated_at = ?
		WHERE seq = ?`,
		string(next.Status), next.ResultSummary, marshalStringSlice(next.Artifacts), next.Version, next.UpdatedAt, seq,
	); err != nil {
		return Card{}, err
	}

	if next.Status != cur.Status {
		if err = appendStatusHistoryTx(tx, seq, cur.Status, next.Status, caller, "submitted", now); err != nil {
			return Card{}, err
		}
	}

	// Cancel any lingering pending work triggers so stale retries cannot re-wake
	// the assignee after work has been submitted for review or completed.
	if _, err = tx.Exec(`
		UPDATE kanban_triggers
		SET status = ?, updated_at = ?
		WHERE card_seq = ? AND status = ? AND trigger_type IN (?, ?, ?)`,
		TriggerStatusStale, now, seq, TriggerStatusPending,
		TriggerAssigned, TriggerUnblocked, TriggerRevisionRequested,
	); err != nil {
		return Card{}, err
	}

	if next.Status == StatusDone {
		if err = unblockDependentsTx(tx, seq, now); err != nil {
			return Card{}, err
		}
	}
	if err = notifyAfterCardStateTx(tx, next, now); err != nil {
		return Card{}, err
	}

	saved, err := loadCardWithDeps(tx, seq)
	if err != nil {
		return Card{}, err
	}
	if err = appendEventTx(tx, "card.updated", saved.ProjectID, seq, map[string]any{"card": saved}, now); err != nil {
		return Card{}, err
	}
	if err = tx.Commit(); err != nil {
		return Card{}, err
	}
	return saved, nil
}

// ReviewCard lets a reviewer (creator, direct manager of assignee, or "user")
// approve a card in review (review -> done) or request changes (review -> todo).
func (s *Store) ReviewCard(caller string, seq int64, in ReviewCardInput) (Card, error) {
	caller = strings.TrimSpace(caller)
	if caller == "" {
		caller = teams.UserActorID
	}
	decision := strings.ToLower(strings.TrimSpace(in.Decision))
	if decision != ReviewApprove && decision != ReviewRequestChanges {
		return Card{}, fmt.Errorf("%w: decision must be %q or %q", ErrInvalidInput, ReviewApprove, ReviewRequestChanges)
	}
	feedback := truncateRunes(strings.TrimSpace(in.Feedback), MaxFeedbackRunes)

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return Card{}, err
	}
	defer rollbackOnErr(tx, &err)

	cur, err := loadCardWithDeps(tx, seq)
	if err != nil {
		return Card{}, err
	}
	if err = s.checkCanReview(caller, cur); err != nil {
		return Card{}, err
	}
	if cur.Status != StatusReview && !(caller == teams.UserActorID && cur.Status == StatusInProgress) {
		return Card{}, fmt.Errorf("%w: card #%d is in status %q, expected review", ErrInvalidStatus, seq, cur.Status)
	}

	now := nowUTC()
	next := cur
	next.Version++
	next.UpdatedAt = now

	switch decision {
	case ReviewApprove:
		next.Status = StatusDone
		next.ReviewFeedback = ""
		if _, err = tx.Exec(`
			UPDATE kanban_cards
			SET status = ?, review_feedback = '', version = ?, updated_at = ?
			WHERE seq = ?`,
			string(next.Status), next.Version, next.UpdatedAt, seq,
		); err != nil {
			return Card{}, err
		}
		if err = appendStatusHistoryTx(tx, seq, cur.Status, next.Status, caller, "approved", now); err != nil {
			return Card{}, err
		}
		// Expire any pre-approval pending triggers (work, review, or pre-completion
		// questions) before enqueuing any post-approval notifications.
		if _, err = tx.Exec(`
			UPDATE kanban_triggers
			SET status = ?, updated_at = ?
			WHERE card_seq = ? AND status = ?`,
			TriggerStatusStale, now, seq, TriggerStatusPending,
		); err != nil {
			return Card{}, err
		}
		if err = unblockDependentsTx(tx, seq, now); err != nil {
			return Card{}, err
		}
		if err = notifyAfterCardStateTx(tx, next, now); err != nil {
			return Card{}, err
		}

	case ReviewRequestChanges:
		next.ReviewRounds++
		next.ReviewFeedback = feedback
		if next.ReviewRounds > MaxReviewRounds {
			// Escalate to blocked so a human can step in instead of looping forever.
			next.Status = StatusBlocked
			if next.ReviewFeedback == "" {
				next.ReviewFeedback = fmt.Sprintf("Exceeded max review rounds (%d); needs user decision.", MaxReviewRounds)
			}
			if _, err = tx.Exec(`
				UPDATE kanban_cards
				SET status = ?, review_feedback = ?, review_rounds = ?, version = ?, updated_at = ?
				WHERE seq = ?`,
				string(next.Status), next.ReviewFeedback, next.ReviewRounds, next.Version, next.UpdatedAt, seq,
			); err != nil {
				return Card{}, err
			}
			if err = appendStatusHistoryTx(tx, seq, cur.Status, next.Status, caller, "max_review_rounds", now); err != nil {
				return Card{}, err
			}
		} else {
			next.Status = StatusTodo
			if _, err = tx.Exec(`
				UPDATE kanban_cards
				SET status = ?, review_feedback = ?, review_rounds = ?, version = ?, updated_at = ?
				WHERE seq = ?`,
				string(next.Status), next.ReviewFeedback, next.ReviewRounds, next.Version, next.UpdatedAt, seq,
			); err != nil {
				return Card{}, err
			}
			if err = appendStatusHistoryTx(tx, seq, cur.Status, next.Status, caller, "changes_requested", now); err != nil {
				return Card{}, err
			}
			if next.Assignee != "" {
				if err = enqueueTriggerTx(tx, next.ProjectID, seq, next.Assignee, TriggerRevisionRequested,
					fmt.Sprintf("revision:%d:r%d:v%d", seq, next.ReviewRounds, next.Version),
					next.AssignmentEpoch, map[string]any{"feedback": next.ReviewFeedback, "reviewer": caller}, now); err != nil {
					return Card{}, err
				}
			}
		}
	}

	if feedback != "" {
		noteKind := CommentAnswer
		if decision == ReviewRequestChanges {
			noteKind = CommentSystem
		}
		_, _ = tx.Exec(`
			INSERT INTO kanban_card_comments (id, card_seq, author, target_actor, kind, body, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), seq, caller, next.Assignee, noteKind,
			fmt.Sprintf("[review:%s] %s", decision, feedback), now,
		)
	}

	saved, err := loadCardWithDeps(tx, seq)
	if err != nil {
		return Card{}, err
	}
	if err = appendEventTx(tx, "card.updated", saved.ProjectID, seq, map[string]any{"card": saved}, now); err != nil {
		return Card{}, err
	}
	if err = tx.Commit(); err != nil {
		return Card{}, err
	}
	return saved, nil
}

// AddComment appends a note, targeted peer question, answer, or system message.
func (s *Store) AddComment(caller string, seq int64, in CreateCommentInput) (Comment, error) {
	caller = strings.TrimSpace(caller)
	if caller == "" {
		caller = teams.UserActorID
	}
	body := truncateRunes(strings.TrimSpace(in.Body), MaxCommentRunes)
	if body == "" {
		return Comment{}, fmt.Errorf("%w: comment body is required", ErrInvalidInput)
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = CommentNote
	}
	switch kind {
	case CommentNote, CommentQuestion, CommentAnswer, CommentSystem:
	default:
		return Comment{}, fmt.Errorf("%w: invalid comment kind %q", ErrInvalidInput, kind)
	}
	target := strings.TrimSpace(in.TargetActor)
	if kind == CommentQuestion && target != "" && caller != teams.UserActorID {
		ok, err := s.teams.CanCoordinate(caller, target)
		if err != nil {
			return Comment{}, err
		}
		if !ok {
			return Comment{}, fmt.Errorf("%w: %s cannot ask %s", ErrCoordinationDenied, caller, target)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return Comment{}, err
	}
	defer rollbackOnErr(tx, &err)

	card, err := loadCardBasic(tx, seq)
	if err != nil {
		return Comment{}, err
	}
	now := nowUTC()
	cm := Comment{
		ID:          uuid.NewString(),
		CardSeq:     seq,
		CardID:      FormatCardID(seq),
		Author:      caller,
		TargetActor: target,
		Kind:        kind,
		Body:        body,
		CreatedAt:   now,
	}
	if _, err = tx.Exec(`
		INSERT INTO kanban_card_comments (id, card_seq, author, target_actor, kind, body, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		cm.ID, cm.CardSeq, cm.Author, cm.TargetActor, cm.Kind, cm.Body, cm.CreatedAt,
	); err != nil {
		return Comment{}, err
	}

	if kind == CommentQuestion && target != "" && target != teams.UserActorID && target != caller {
		if err = enqueueTriggerTx(tx, card.ProjectID, seq, target, TriggerQuestion,
			"q:"+cm.ID, card.AssignmentEpoch, map[string]any{"comment_id": cm.ID, "author": caller, "body": body}, now); err != nil {
			return Comment{}, err
		}
	}
	if err = appendEventTx(tx, "card.commented", card.ProjectID, seq, map[string]any{"comment": cm}, now); err != nil {
		return Comment{}, err
	}
	if err = tx.Commit(); err != nil {
		return Comment{}, err
	}
	return cm, nil
}

// DeleteCard removes a card and emits a card.deleted event.
func (s *Store) DeleteCard(caller string, seq int64) (string, error) {
	caller = strings.TrimSpace(caller)
	if caller == "" {
		caller = teams.UserActorID
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer rollbackOnErr(tx, &err)

	cur, err := loadCardBasic(tx, seq)
	if err != nil {
		return "", err
	}
	if err = s.checkCanMutate(caller, cur); err != nil {
		return "", err
	}

	if _, err = tx.Exec(`DELETE FROM kanban_cards WHERE seq = ?`, seq); err != nil {
		return "", err
	}
	if err = appendEventTx(tx, "card.deleted", cur.ProjectID, seq, map[string]any{
		"project_id": cur.ProjectID,
		"card_seq":   seq,
		"card_id":    FormatCardID(seq),
	}, nowUTC()); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return cur.ProjectID, nil
}

// ForceDispatch manually enqueues a wake-up trigger for a card (used by UI Retry/Dispatch).
func (s *Store) ForceDispatch(caller string, seq int64) error {
	caller = strings.TrimSpace(caller)
	if caller == "" {
		caller = teams.UserActorID
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer rollbackOnErr(tx, &err)

	cur, err := loadCardWithDeps(tx, seq)
	if err != nil {
		return err
	}
	if err = s.checkCanMutate(caller, cur); err != nil {
		return err
	}
	if cur.Assignee == "" {
		return fmt.Errorf("%w: card #%d has no assignee", ErrInvalidInput, seq)
	}

	now := nowUTC()
	if cur.Status == StatusBacklog || cur.Status == StatusFailed || cur.Status == StatusBlocked {
		prevStatus := cur.Status
		cur.Status = StatusTodo
		cur.Version++
		if _, err = tx.Exec(`UPDATE kanban_cards SET status = ?, version = ?, updated_at = ? WHERE seq = ?`,
			string(cur.Status), cur.Version, now, seq); err != nil {
			return err
		}
		if err = appendStatusHistoryTx(tx, seq, prevStatus, cur.Status, caller, "manual_dispatch", now); err != nil {
			return err
		}
	}
	if cur.AssignmentEpoch == 0 {
		cur.AssignmentEpoch = 1
		_, _ = tx.Exec(`UPDATE kanban_cards SET assignment_epoch = 1 WHERE seq = ?`, seq)
	}

	// Cancel stale pending/failed triggers so manual retry runs immediately.
	_, _ = tx.Exec(`UPDATE kanban_triggers SET status = ?, updated_at = ? WHERE card_seq = ? AND status IN (?, ?)`,
		TriggerStatusStale, now, seq, TriggerStatusPending, TriggerStatusFailed)

	if err = enqueueTriggerTx(tx, cur.ProjectID, seq, cur.Assignee, TriggerAssigned,
		fmt.Sprintf("manual:%d:%s", seq, uuid.NewString()), cur.AssignmentEpoch,
		map[string]any{"reason": "manual_dispatch"}, now); err != nil {
		return err
	}
	if err = appendEventTx(tx, "card.updated", cur.ProjectID, seq, map[string]any{"card": cur}, now); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Dispatcher & Outbox Helpers ---

// DataVersion reads SQLite's O(1) PRAGMA data_version integer, which changes
// whenever another OS process commits a transaction to controlplane.db.
func (s *Store) DataVersion() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var v int64
	err := s.db.QueryRow(`PRAGMA data_version`).Scan(&v)
	return v, err
}

// LatestEventSeq returns the highest event seq currently stored (0 if empty).
func (s *Store) LatestEventSeq() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var seq int64
	err := s.db.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM kanban_events`).Scan(&seq)
	return seq, err
}

// PollEventsSince returns up to limit events with seq > lastSeq in ascending order.
func (s *Store) PollEventsSince(lastSeq int64, limit int) ([]Event, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT seq, kind, project_id, card_seq, payload_json, created_at
		FROM kanban_events
		WHERE seq > ?
		ORDER BY seq ASC
		LIMIT ?`, lastSeq, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]Event, 0)
	for rows.Next() {
		var ev Event
		if err := rows.Scan(&ev.Seq, &ev.Kind, &ev.ProjectID, &ev.CardSeq, &ev.PayloadJSON, &ev.CreatedAt); err != nil {
			return nil, err
		}
		if ev.CardSeq > 0 {
			ev.CardID = FormatCardID(ev.CardSeq)
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}

// EmitTeamUpdated records a team.updated event in kanban_events for SSE fan-out.
func (s *Store) EmitTeamUpdated() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := nowUTC()
	_, err := s.db.Exec(`
		INSERT INTO kanban_events (kind, project_id, card_seq, payload_json, created_at)
		VALUES ('team.updated', '', 0, '{}', ?)`, now)
	return err
}

// ReclaimExpiredLeases resets any triggers left in "running" state after a
// crash or restart back to "pending".
func (s *Store) ReclaimExpiredLeases() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := nowUTC()
	_, err := s.db.Exec(`
		UPDATE kanban_triggers
		SET status = ?, lease_until = '', updated_at = ?
		WHERE status = ? AND (lease_until = '' OR lease_until <= ?)`,
		TriggerStatusPending, now, TriggerStatusRunning, now,
	)
	return err
}

// ClaimReadyTriggers atomically leases up to limit due pending triggers.
func (s *Store) ClaimReadyTriggers(limit int, leaseDuration time.Duration) ([]Trigger, error) {
	if limit <= 0 {
		limit = 8
	}
	if leaseDuration <= 0 {
		leaseDuration = 5 * time.Minute
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer rollbackOnErr(tx, &err)

	nowTime := time.Now().UTC()
	now := nowTime.Format(time.RFC3339)
	leaseUntil := nowTime.Add(leaseDuration).Format(time.RFC3339)

	rows, err := tx.Query(`
		SELECT id, project_id, card_seq, target_actor, trigger_type, dedupe_key,
		       assignment_epoch, payload_json, status, attempts, max_attempts,
		       next_run_at, lease_until, last_error, created_at, updated_at
		FROM kanban_triggers
		WHERE status = ? AND next_run_at <= ?
		ORDER BY id ASC
		LIMIT ?`, TriggerStatusPending, now, limit,
	)
	if err != nil {
		return nil, err
	}
	claimed := make([]Trigger, 0)
	for rows.Next() {
		tr, scanErr := scanTrigger(rows)
		if scanErr != nil {
			rows.Close()
			return nil, scanErr
		}
		claimed = append(claimed, tr)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(claimed) == 0 {
		_ = tx.Rollback()
		return nil, nil
	}

	for i := range claimed {
		claimed[i].Status = TriggerStatusRunning
		claimed[i].Attempts++
		claimed[i].LeaseUntil = leaseUntil
		claimed[i].UpdatedAt = now
		if _, err = tx.Exec(`
			UPDATE kanban_triggers
			SET status = ?, attempts = ?, lease_until = ?, updated_at = ?
			WHERE id = ?`,
			TriggerStatusRunning, claimed[i].Attempts, leaseUntil, now, claimed[i].ID,
		); err != nil {
			return nil, err
		}
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return claimed, nil
}

// RenewTriggerLease extends the lease of a currently running trigger so
// long-running agent turns or approval waits are not reclaimed as abandoned.
func (s *Store) RenewTriggerLease(id int64, leaseDuration time.Duration) error {
	if leaseDuration <= 0 {
		leaseDuration = 5 * time.Minute
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	nowTime := time.Now().UTC()
	now := nowTime.Format(time.RFC3339)
	leaseUntil := nowTime.Add(leaseDuration).Format(time.RFC3339)
	_, err := s.db.Exec(`
		UPDATE kanban_triggers
		SET lease_until = ?, updated_at = ?
		WHERE id = ? AND status = ?`,
		leaseUntil, now, id, TriggerStatusRunning,
	)
	return err
}

// GetTriggerStatus returns the current status of a trigger row.
func (s *Store) GetTriggerStatus(id int64) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var status string
	err := s.db.QueryRow(`SELECT status FROM kanban_triggers WHERE id = ?`, id).Scan(&status)
	return status, err
}

// CompleteTrigger updates a leased trigger's status (done, pending with backoff,
// stale, failed, or cancelled).
func (s *Store) CompleteTrigger(id int64, status, lastError, nextRunAt string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := nowUTC()
	if nextRunAt == "" {
		nextRunAt = now
	}
	_, err := s.db.Exec(`
		UPDATE kanban_triggers
		SET status = ?, last_error = ?, next_run_at = ?, lease_until = '', updated_at = ?
		WHERE id = ?`,
		status, truncateRunes(strings.TrimSpace(lastError), 500), nextRunAt, now, id,
	)
	return err
}

// MarkCardInProgress transitions a card from todo -> in_progress (when starting
// execution) and optionally records execution_agent + execution_conv_id.
func (s *Store) MarkCardInProgress(seq int64, executionAgent, executionConvID string) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return Card{}, err
	}
	defer rollbackOnErr(tx, &err)

	cur, err := loadCardWithDeps(tx, seq)
	if err != nil {
		return Card{}, err
	}
	now := nowUTC()
	changed := false
	statusChanged := false
	if cur.Status == StatusTodo {
		cur.Status = StatusInProgress
		changed = true
		statusChanged = true
	}
	if executionAgent != "" && executionConvID != "" && (cur.ExecutionAgent != executionAgent || cur.ExecutionConvID != executionConvID) {
		cur.ExecutionAgent = executionAgent
		cur.ExecutionConvID = executionConvID
		changed = true
	}
	if changed {
		cur.Version++
		cur.UpdatedAt = now
		if _, err = tx.Exec(`
			UPDATE kanban_cards
			SET status = ?, execution_agent = ?, execution_conv_id = ?, version = ?, updated_at = ?
			WHERE seq = ?`,
			string(cur.Status), cur.ExecutionAgent, cur.ExecutionConvID, cur.Version, cur.UpdatedAt, seq,
		); err != nil {
			return Card{}, err
		}
		if statusChanged {
			actor := strings.TrimSpace(executionAgent)
			if actor == "" {
				actor = strings.TrimSpace(cur.Assignee)
			}
			if actor == "" {
				actor = "dispatcher"
			}
			if err = appendStatusHistoryTx(tx, seq, StatusTodo, StatusInProgress, actor, "execution_started", now); err != nil {
				return Card{}, err
			}
		}
		if err = appendEventTx(tx, "card.updated", cur.ProjectID, seq, map[string]any{"card": cur}, now); err != nil {
			return Card{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Card{}, err
	}
	return cur, nil
}

// SaveExecutionConversation persists the agent's internal Kanban conversation ID.
func (s *Store) SaveExecutionConversation(seq int64, agentName, convID string) error {
	if strings.TrimSpace(agentName) == "" || strings.TrimSpace(convID) == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`
		UPDATE kanban_cards
		SET execution_agent = ?, execution_conv_id = ?, updated_at = ?
		WHERE seq = ?`,
		strings.TrimSpace(agentName), strings.TrimSpace(convID), nowUTC(), seq,
	)
	return err
}

// HasActiveSubtasks reports whether card seq still has any child cards in
// backlog, todo, in_progress, or blocked.
func (s *Store) HasActiveSubtasks(seq int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int
	err := s.db.QueryRow(`
		SELECT COUNT(*) FROM kanban_cards
		WHERE parent_seq = ? AND status IN ('backlog', 'todo', 'in_progress', 'blocked')`,
		seq,
	).Scan(&count)
	return count > 0, err
}

// MarkNeedsAttention moves a stuck in_progress card (whose agent finished
// without calling submit_result even after nudge) to blocked with the assistant's
// last text captured in result_summary.
func (s *Store) MarkNeedsAttention(seq int64, summary, note string) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return Card{}, err
	}
	defer rollbackOnErr(tx, &err)

	cur, err := loadCardWithDeps(tx, seq)
	if err != nil {
		return Card{}, err
	}
	now := nowUTC()
	prevStatus := cur.Status
	cur.Status = StatusBlocked
	if strings.TrimSpace(summary) != "" && cur.ResultSummary == "" {
		cur.ResultSummary = truncateRunes(strings.TrimSpace(summary), MaxResultRunes)
	}
	cur.ReviewFeedback = truncateRunes(strings.TrimSpace(note), MaxFeedbackRunes)
	cur.Version++
	cur.UpdatedAt = now
	if _, err = tx.Exec(`
		UPDATE kanban_cards
		SET status = ?, result_summary = ?, review_feedback = ?, version = ?, updated_at = ?
		WHERE seq = ?`,
		string(cur.Status), cur.ResultSummary, cur.ReviewFeedback, cur.Version, cur.UpdatedAt, seq,
	); err != nil {
		return Card{}, err
	}
	if prevStatus != cur.Status {
		if err = appendStatusHistoryTx(tx, seq, prevStatus, cur.Status, "dispatcher", "needs_attention", now); err != nil {
			return Card{}, err
		}
	}
	if err = notifyAfterCardStateTx(tx, cur, now); err != nil {
		return Card{}, err
	}
	if err = appendEventTx(tx, "card.updated", cur.ProjectID, seq, map[string]any{"card": cur}, now); err != nil {
		return Card{}, err
	}
	if err = tx.Commit(); err != nil {
		return Card{}, err
	}
	return cur, nil
}

// --- Internal Helpers ---

func (s *Store) checkDelegation(caller, assignee string) error {
	if caller == teams.UserActorID || caller == assignee {
		return nil
	}
	allowed, directReports, err := s.teams.CanAssign(caller, assignee)
	if err != nil {
		return err
	}
	if !allowed {
		if len(directReports) == 0 {
			return fmt.Errorf("%w: agent %q has no direct reports in Team and cannot assign to %q", ErrDelegationDenied, caller, assignee)
		}
		return fmt.Errorf("%w: agent %q cannot assign to %q (allowed direct reports: %s)", ErrDelegationDenied, caller, assignee, strings.Join(directReports, ", "))
	}
	return nil
}

func (s *Store) checkCanMutate(caller string, card Card) error {
	if caller == teams.UserActorID || caller == card.Assignee || caller == card.Creator {
		return nil
	}
	if card.Assignee != "" {
		managers, err := s.teams.DirectManagers(card.Assignee)
		if err == nil {
			for _, m := range managers {
				if m == caller {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("%w: caller %q is not assignee, creator, or manager of card #%d", ErrForbidden, caller, card.Seq)
}

func (s *Store) checkCanReview(caller string, card Card) error {
	if caller == teams.UserActorID || caller == card.Creator {
		return nil
	}
	if card.Assignee != "" && caller != card.Assignee {
		managers, err := s.teams.DirectManagers(card.Assignee)
		if err == nil {
			for _, m := range managers {
				if m == caller {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("%w: caller %q is not allowed to review card #%d", ErrForbidden, caller, card.Seq)
}

func (s *Store) validateWorkingDir(agentName, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	fn := s.validateDirFn
	if fn == nil {
		fn = workspaceguard.ValidateDir
	}
	clean, err := fn(agentName, trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidWorkingDir, err)
	}
	return clean, nil
}

func unblockDependentsTx(tx *sql.Tx, doneSeq int64, now string) error {
	rows, err := tx.Query(`SELECT card_seq FROM kanban_card_dependencies WHERE blocked_by_seq = ?`, doneSeq)
	if err != nil {
		return err
	}
	var dependentSeqs []int64
	for rows.Next() {
		var depSeq int64
		if err := rows.Scan(&depSeq); err != nil {
			rows.Close()
			return err
		}
		dependentSeqs = append(dependentSeqs, depSeq)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, depSeq := range dependentSeqs {
		dep, err := loadCardWithDeps(tx, depSeq)
		if err != nil || dep.Status != StatusBlocked {
			continue
		}
		var remaining int
		if err := tx.QueryRow(`
			SELECT COUNT(*)
			FROM kanban_card_dependencies d
			JOIN kanban_cards c ON c.seq = d.blocked_by_seq
			WHERE d.card_seq = ? AND c.status != 'done'`,
			depSeq,
		).Scan(&remaining); err != nil {
			return err
		}
		if remaining > 0 {
			continue
		}
		dep.Status = StatusTodo
		dep.Version++
		dep.UpdatedAt = now
		if _, err := tx.Exec(`UPDATE kanban_cards SET status = ?, version = ?, updated_at = ? WHERE seq = ?`,
			string(dep.Status), dep.Version, now, depSeq); err != nil {
			return err
		}
		if err := appendStatusHistoryTx(tx, depSeq, StatusBlocked, StatusTodo, "system", fmt.Sprintf("unblocked_by:%s", FormatCardID(doneSeq)), now); err != nil {
			return err
		}
		if dep.Assignee != "" {
			if err := enqueueTriggerTx(tx, dep.ProjectID, depSeq, dep.Assignee, TriggerUnblocked,
				fmt.Sprintf("unblocked:%d:v%d", depSeq, dep.Version), dep.AssignmentEpoch,
				map[string]any{"unblocked_by": FormatCardID(doneSeq)}, now); err != nil {
				return err
			}
		}
		if err := appendEventTx(tx, "card.updated", dep.ProjectID, depSeq, map[string]any{"card": dep}, now); err != nil {
			return err
		}
	}
	return nil
}

// hasOpenDependenciesTx reports whether card seq still depends on at least one
// blocker card that is not done.
func hasOpenDependenciesTx(tx *sql.Tx, seq int64) (bool, error) {
	var open int
	if err := tx.QueryRow(`
		SELECT COUNT(*)
		FROM kanban_card_dependencies d
		JOIN kanban_cards c ON c.seq = d.blocked_by_seq
		WHERE d.card_seq = ? AND c.status != 'done'`,
		seq,
	).Scan(&open); err != nil {
		return false, err
	}
	return open > 0, nil
}

// notifyAfterCardStateTx enqueues parent/creator/origin-chat triggers when a
// card reaches review, done, failed, cancelled, or blocked without open
// dependency blockers (needs attention).
func notifyAfterCardStateTx(tx *sql.Tx, card Card, now string) error {
	needsAttentionBlocked := false
	if card.Status == StatusBlocked {
		hasOpen, err := hasOpenDependenciesTx(tx, card.Seq)
		if err != nil {
			return err
		}
		if hasOpen {
			// Card is intentionally waiting on unfinished dependency cards;
			// auto-unblock will wake its assignee once those finish.
			return nil
		}
		needsAttentionBlocked = true
	}

	if card.ParentSeq != nil {
		parent, err := loadCardBasic(tx, *card.ParentSeq)
		if err != nil {
			return nil
		}
		target := parent.Assignee
		if target == "" {
			target = parent.Creator
		}
		if target == "" || target == teams.UserActorID {
			return nil
		}

		if card.Status == StatusFailed || needsAttentionBlocked {
			return enqueueTriggerTx(tx, parent.ProjectID, parent.Seq, target, TriggerSubtaskFailed,
				fmt.Sprintf("subfail:%d:%d:v%d", parent.Seq, card.Seq, card.Version),
				parent.AssignmentEpoch, map[string]any{
					"subtask_id": FormatCardID(card.Seq),
					"status":     string(card.Status),
				}, now)
		}

		// Wake parent once all active subtasks have reached review/done/failed/cancelled.
		var activeCount int
		if err := tx.QueryRow(`
			SELECT COUNT(*) FROM kanban_cards
			WHERE parent_seq = ? AND status IN ('backlog', 'todo', 'in_progress', 'blocked')`,
			parent.Seq,
		).Scan(&activeCount); err != nil {
			return err
		}
		if activeCount == 0 {
			var maxChildVer int
			_ = tx.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM kanban_cards WHERE parent_seq = ?`, parent.Seq).Scan(&maxChildVer)
			return enqueueTriggerTx(tx, parent.ProjectID, parent.Seq, target, TriggerSubtasksReadyForReview,
				fmt.Sprintf("subreview:%d:v%d", parent.Seq, maxChildVer),
				parent.AssignmentEpoch, map[string]any{
					"last_subtask_id": FormatCardID(card.Seq),
				}, now)
		}
		return nil
	}

	// Top-level card (no parent).
	if card.Creator != "" && card.Creator != teams.UserActorID {
		if card.Status == StatusReview || card.Status == StatusFailed || needsAttentionBlocked {
			// When creator is also the origin chat's front-door agent, send one
			// unified origin_report trigger so it reviews, approves, or escalates
			// blockers in the user's original conversation in a single turn.
			if card.OriginChat != nil && card.OriginChat.Agent == card.Creator {
				return enqueueTriggerTx(tx, card.ProjectID, card.Seq, card.Creator, TriggerOriginReport,
					fmt.Sprintf("origin:%d:v%d", card.Seq, card.Version),
					card.AssignmentEpoch, map[string]any{"status": string(card.Status)}, now)
			}
			return enqueueTriggerTx(tx, card.ProjectID, card.Seq, card.Creator, TriggerCardReadyForReview,
				fmt.Sprintf("review:%d:v%d", card.Seq, card.Version),
				card.AssignmentEpoch, map[string]any{"status": string(card.Status)}, now)
		}
	}

	// Top-level card reached terminal done (or stuck blocked) with an origin chat owned by an agent.
	if (card.Status == StatusDone || needsAttentionBlocked) && card.OriginChat != nil && card.OriginChat.Agent != "" && card.Creator == teams.UserActorID {
		return enqueueTriggerTx(tx, card.ProjectID, card.Seq, card.OriginChat.Agent, TriggerOriginReport,
			fmt.Sprintf("origin:%d:%s:v%d", card.Seq, card.Status, card.Version),
			card.AssignmentEpoch, map[string]any{"status": string(card.Status)}, now)
	}
	return nil
}

func validateDependencyDAGTx(q sqlQueryer, cardSeq int64, blockers []int64) error {
	for _, b := range blockers {
		if b == cardSeq {
			return ErrDependencyCycle
		}
		if _, err := loadCardBasic(q, b); err != nil {
			return fmt.Errorf("%w: blocker #%d not found", ErrInvalidInput, b)
		}
	}
	if len(blockers) == 0 {
		return nil
	}
	rows, err := q.Query(`SELECT card_seq, blocked_by_seq FROM kanban_card_dependencies`)
	if err != nil {
		return err
	}
	defer rows.Close()

	adj := make(map[int64][]int64)
	for rows.Next() {
		var c, b int64
		if err := rows.Scan(&c, &b); err != nil {
			return err
		}
		if c == cardSeq {
			continue
		}
		adj[c] = append(adj[c], b)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	adj[cardSeq] = append([]int64(nil), blockers...)

	// Cycle exists iff cardSeq is reachable following blocked_by edges from any blocker.
	visited := make(map[int64]bool)
	stack := append([]int64(nil), blockers...)
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if cur == cardSeq {
			return ErrDependencyCycle
		}
		if visited[cur] {
			continue
		}
		visited[cur] = true
		stack = append(stack, adj[cur]...)
	}
	return nil
}

func enqueueTriggerTx(tx *sql.Tx, projectID string, cardSeq int64, targetActor, triggerType, dedupeKey string, epoch int, payload map[string]any, now string) error {
	targetActor = strings.TrimSpace(targetActor)
	if targetActor == "" || targetActor == teams.UserActorID {
		return nil
	}
	payloadJSON := "{}"
	if payload != nil {
		if raw, err := json.Marshal(payload); err == nil {
			payloadJSON = string(raw)
		}
	}
	_, err := tx.Exec(`
		INSERT OR IGNORE INTO kanban_triggers (
			project_id, card_seq, target_actor, trigger_type, dedupe_key,
			assignment_epoch, payload_json, status, attempts, max_attempts,
			next_run_at, lease_until, last_error, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, '', '', ?, ?)`,
		projectID, cardSeq, targetActor, triggerType, dedupeKey,
		epoch, payloadJSON, TriggerStatusPending, DefaultMaxAttempts,
		now, now, now,
	)
	return err
}

func appendStatusHistoryTx(tx *sql.Tx, cardSeq int64, fromStatus, toStatus Status, actor, note, now string) error {
	if now == "" {
		now = nowUTC()
	}
	_, err := tx.Exec(`
		INSERT INTO kanban_card_status_history (card_seq, from_status, to_status, actor, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		cardSeq, string(fromStatus), string(toStatus), strings.TrimSpace(actor), strings.TrimSpace(note), now,
	)
	return err
}

func appendEventTx(tx *sql.Tx, kind, projectID string, cardSeq int64, payload any, now string) error {
	payloadJSON := "{}"
	if payload != nil {
		if raw, err := json.Marshal(payload); err == nil {
			payloadJSON = string(raw)
		}
	}
	_, err := tx.Exec(`
		INSERT INTO kanban_events (kind, project_id, card_seq, payload_json, created_at)
		VALUES (?, ?, ?, ?, ?)`,
		kind, projectID, cardSeq, payloadJSON, now,
	)
	return err
}

type sqlQueryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

func loadProjectTx(q sqlQueryer, id string) (Project, error) {
	var (
		p         Project
		isDefault int
	)
	err := q.QueryRow(`
		SELECT id, name, description, working_dir, color, is_default, created_at, updated_at
		FROM kanban_projects
		WHERE id = ?`, id,
	).Scan(&p.ID, &p.Name, &p.Description, &p.WorkingDir, &p.Color, &isDefault, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrProjectNotFound
	}
	if err != nil {
		return Project{}, err
	}
	p.IsDefault = isDefault != 0
	return p, nil
}

func resolveProjectTx(q sqlQueryer, workingDir string) (Project, error) {
	if wd := strings.TrimSpace(workingDir); wd != "" {
		var (
			p         Project
			isDefault int
		)
		err := q.QueryRow(`
			SELECT id, name, description, working_dir, color, is_default, created_at, updated_at
			FROM kanban_projects
			WHERE working_dir != '' AND working_dir = ?
			ORDER BY is_default DESC, created_at ASC
			LIMIT 1`, wd,
		).Scan(&p.ID, &p.Name, &p.Description, &p.WorkingDir, &p.Color, &isDefault, &p.CreatedAt, &p.UpdatedAt)
		if err == nil {
			p.IsDefault = isDefault != 0
			return p, nil
		}
	}
	var (
		p         Project
		isDefault int
	)
	err := q.QueryRow(`
		SELECT id, name, description, working_dir, color, is_default, created_at, updated_at
		FROM kanban_projects
		ORDER BY is_default DESC, created_at ASC
		LIMIT 1`,
	).Scan(&p.ID, &p.Name, &p.Description, &p.WorkingDir, &p.Color, &isDefault, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrProjectNotFound
	}
	if err != nil {
		return Project{}, err
	}
	p.IsDefault = isDefault != 0
	return p, nil
}

func loadCardBasic(q sqlQueryer, seq int64) (Card, error) {
	row := q.QueryRow(`
		SELECT seq, project_id, parent_seq, depth, title, description, criteria,
		       creator, assignee, status, priority, project_ref, working_dir, origin_chat_json,
		       result_summary, artifacts_json, review_feedback, review_rounds,
		       execution_conv_id, execution_agent, assignment_epoch, version,
		       created_at, updated_at
		FROM kanban_cards
		WHERE seq = ?`, seq,
	)
	c, err := scanCard(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Card{}, ErrCardNotFound
	}
	return c, err
}

func loadCardWithDeps(q sqlQueryer, seq int64) (Card, error) {
	c, err := loadCardBasic(q, seq)
	if err != nil {
		return Card{}, err
	}
	rows, err := q.Query(`
		SELECT blocked_by_seq FROM kanban_card_dependencies
		WHERE card_seq = ?
		ORDER BY blocked_by_seq ASC`, seq,
	)
	if err != nil {
		return Card{}, err
	}
	defer rows.Close()
	c.BlockedBy = []string{}
	for rows.Next() {
		var bSeq int64
		if err := rows.Scan(&bSeq); err != nil {
			return Card{}, err
		}
		c.BlockedBy = append(c.BlockedBy, FormatCardID(bSeq))
	}
	return c, rows.Err()
}

func hydrateBlockedBy(q sqlQueryer, cards []Card, bySeq map[int64]int) error {
	return hydrateCardSummaries(q, cards, bySeq)
}

func hydrateCardSummaries(q sqlQueryer, cards []Card, bySeq map[int64]int) error {
	if len(cards) == 0 {
		return nil
	}
	const chunkSize = 400
	for start := 0; start < len(cards); start += chunkSize {
		end := start + chunkSize
		if end > len(cards) {
			end = len(cards)
		}
		chunk := cards[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, c := range chunk {
			placeholders[i] = "?"
			args[i] = c.Seq
		}
		inClause := strings.Join(placeholders, ",")

		// 1. Hydrate blocked_by and open_blocked_by (blockers whose status != 'done') for returned cards only.
		depRows, err := q.Query(`
			SELECT d.card_seq, d.blocked_by_seq, COALESCE(b.status, '')
			FROM kanban_card_dependencies d
			LEFT JOIN kanban_cards b ON b.seq = d.blocked_by_seq
			WHERE d.card_seq IN (`+inClause+`)
			ORDER BY d.card_seq ASC, d.blocked_by_seq ASC`, args...)
		if err != nil {
			return err
		}
		for depRows.Next() {
			var (
				cSeq, bSeq int64
				bStatus    string
			)
			if err := depRows.Scan(&cSeq, &bSeq, &bStatus); err != nil {
				_ = depRows.Close()
				return err
			}
			if idx, ok := bySeq[cSeq]; ok {
				bID := FormatCardID(bSeq)
				cards[idx].BlockedBy = append(cards[idx].BlockedBy, bID)
				if bStatus != "" && Status(bStatus) != StatusDone {
					cards[idx].OpenBlockedBy = append(cards[idx].OpenBlockedBy, bID)
				}
			}
		}
		depErr := depRows.Err()
		_ = depRows.Close()
		if depErr != nil {
			return depErr
		}

		// 2. Hydrate subtask_count and done_subtask_count for returned cards only.
		subRows, err := q.Query(`
			SELECT parent_seq, COUNT(*), SUM(CASE WHEN status = 'done' THEN 1 ELSE 0 END)
			FROM kanban_cards
			WHERE parent_seq IN (`+inClause+`)
			GROUP BY parent_seq`, args...)
		if err != nil {
			return err
		}
		for subRows.Next() {
			var (
				parentSeq int64
				total     int
				done      int
			)
			if err := subRows.Scan(&parentSeq, &total, &done); err != nil {
				_ = subRows.Close()
				return err
			}
			if idx, ok := bySeq[parentSeq]; ok {
				cards[idx].SubtaskCount = total
				cards[idx].DoneSubtaskCount = done
			}
		}
		subErr := subRows.Err()
		_ = subRows.Close()
		if subErr != nil {
			return subErr
		}
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCard(r rowScanner) (Card, error) {
	var (
		c             Card
		parentSeq     sql.NullInt64
		statusStr     string
		priorityStr   string
		originJSON    string
		artifactsJSON string
	)
	if err := r.Scan(
		&c.Seq, &c.ProjectID, &parentSeq, &c.Depth, &c.Title, &c.Description, &c.Criteria,
		&c.Creator, &c.Assignee, &statusStr, &priorityStr, &c.ProjectRef, &c.WorkingDir, &originJSON,
		&c.ResultSummary, &artifactsJSON, &c.ReviewFeedback, &c.ReviewRounds,
		&c.ExecutionConvID, &c.ExecutionAgent, &c.AssignmentEpoch, &c.Version,
		&c.CreatedAt, &c.UpdatedAt,
	); err != nil {
		return Card{}, err
	}
	c.ID = FormatCardID(c.Seq)
	c.Status = Status(statusStr)
	c.Priority = NormalizePriority(Priority(priorityStr))
	if parentSeq.Valid && parentSeq.Int64 > 0 {
		v := parentSeq.Int64
		c.ParentSeq = &v
		c.ParentID = FormatCardID(v)
	}
	if strings.TrimSpace(originJSON) != "" {
		var origin OriginChatRef
		if json.Unmarshal([]byte(originJSON), &origin) == nil && origin.Agent != "" {
			c.OriginChat = &origin
		}
	}
	c.Artifacts = []string{}
	if strings.TrimSpace(artifactsJSON) != "" {
		var arts []string
		if json.Unmarshal([]byte(artifactsJSON), &arts) == nil && arts != nil {
			c.Artifacts = arts
		}
	}
	c.BlockedBy = []string{}
	return c, nil
}

func scanTrigger(r rowScanner) (Trigger, error) {
	var tr Trigger
	if err := r.Scan(
		&tr.ID, &tr.ProjectID, &tr.CardSeq, &tr.TargetActor, &tr.TriggerType, &tr.DedupeKey,
		&tr.AssignmentEpoch, &tr.PayloadJSON, &tr.Status, &tr.Attempts, &tr.MaxAttempts,
		&tr.NextRunAt, &tr.LeaseUntil, &tr.LastError, &tr.CreatedAt, &tr.UpdatedAt,
	); err != nil {
		return Trigger{}, err
	}
	tr.CardID = FormatCardID(tr.CardSeq)
	return tr, nil
}

func parseCardIDList(items []string) ([]int64, error) {
	if len(items) == 0 {
		return nil, nil
	}
	seen := make(map[int64]bool, len(items))
	out := make([]int64, 0, len(items))
	for _, raw := range items {
		seq, err := ParseCardID(raw)
		if err != nil {
			return nil, err
		}
		if !seen[seq] {
			seen[seq] = true
			out = append(out, seq)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

func sanitizeArtifacts(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, raw := range items {
		s := strings.TrimSpace(raw)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
		if len(out) >= MaxArtifacts {
			break
		}
	}
	return out
}

func marshalStringSlice(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func rollbackOnErr(tx *sql.Tx, errp *error) {
	if errp != nil && *errp != nil {
		_ = tx.Rollback()
	}
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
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
