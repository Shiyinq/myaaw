package kanban

import "errors"

// Status represents a Kanban card's lifecycle column.
type Status string

const (
	StatusBacklog    Status = "backlog"
	StatusTodo       Status = "todo"
	StatusInProgress Status = "in_progress"
	StatusBlocked    Status = "blocked"
	StatusReview     Status = "review"
	StatusDone       Status = "done"
	StatusFailed     Status = "failed"
	StatusCancelled  Status = "cancelled"
)

func ValidStatus(s Status) bool {
	switch s {
	case StatusBacklog, StatusTodo, StatusInProgress, StatusBlocked, StatusReview, StatusDone, StatusFailed, StatusCancelled:
		return true
	default:
		return false
	}
}

func IsTerminalStatus(s Status) bool {
	return s == StatusDone || s == StatusFailed || s == StatusCancelled
}

// Priority represents the relative urgency of a Kanban card.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"

	DefaultPriority = PriorityMedium
)

func ValidPriority(p Priority) bool {
	switch p {
	case PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent:
		return true
	default:
		return false
	}
}

func NormalizePriority(p Priority) Priority {
	if ValidPriority(p) {
		return p
	}
	return DefaultPriority
}

// TriggerType describes why the Kanban Dispatcher should wake an agent.
const (
	TriggerAssigned               = "assigned"
	TriggerRevisionRequested      = "revision_requested"
	TriggerUnblocked              = "unblocked"
	TriggerSubtaskFailed          = "subtask_failed"
	TriggerSubtasksReadyForReview = "subtasks_ready_for_review"
	TriggerCardReadyForReview     = "card_ready_for_review"
	TriggerQuestion               = "question"
	TriggerOriginReport           = "origin_report"
)

// TriggerStatus describes the lifecycle of a durable outbox trigger row.
const (
	TriggerStatusPending   = "pending"
	TriggerStatusRunning   = "running"
	TriggerStatusDone      = "done"
	TriggerStatusFailed    = "failed"
	TriggerStatusStale     = "stale"
	TriggerStatusCancelled = "cancelled"
)

// CommentKind categorizes card discussion entries.
const (
	CommentNote     = "note"
	CommentQuestion = "question"
	CommentAnswer   = "answer"
	CommentSystem   = "system"
)

// ReviewDecision is the outcome of a reviewer inspecting a card in StatusReview.
const (
	ReviewApprove        = "approve"
	ReviewRequestChanges = "request_changes"
)

var (
	ErrProjectNotFound         = errors.New("kanban project not found")
	ErrDefaultProjectProtected = errors.New("default kanban project cannot be deleted")
	ErrCardNotFound            = errors.New("kanban card not found")
	ErrInvalidInput            = errors.New("invalid kanban request")
	ErrInvalidStatus           = errors.New("invalid kanban status")
	ErrForbidden               = errors.New("not allowed to modify this kanban card")
	ErrDelegationDenied        = errors.New("assignment is not allowed by the Team delegation graph")
	ErrCoordinationDenied      = errors.New("coordination target is not a direct manager, direct report, or peer")
	ErrDependencyCycle         = errors.New("card dependency would create a cycle")
	ErrMaxDepthExceeded        = errors.New("maximum delegation depth exceeded")
	ErrMaxSubtasksExceeded     = errors.New("maximum subtasks per card exceeded")
	ErrMaxReviewRoundsExceeded = errors.New("maximum review rounds exceeded")
	ErrInvalidWorkingDir       = errors.New("invalid working directory")
)

var ValidProjectColors = []string{"violet", "bleu", "vert", "ambre", "rose", "turquoise"}

func normalizeProjectColor(color string) string {
	for _, c := range ValidProjectColors {
		if c == color {
			return c
		}
	}
	return DefaultProjectColor
}

// OriginChatRef identifies the original user conversation so completed top-level
// work can be reported back without opening a new chat.
type OriginChatRef struct {
	Agent          string `json:"agent"`
	Channel        string `json:"channel"`
	ConversationID string `json:"conversation_id,omitempty"`
	To             string `json:"to,omitempty"`
	TopicID        string `json:"topic_id,omitempty"`
	ChatType       string `json:"chat_type,omitempty"`
	UserID         int    `json:"user_id,omitempty"`
}

// Project represents one Kanban project board (UUIDv4 id).
type Project struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	WorkingDir  string         `json:"working_dir,omitempty"`
	Color       string         `json:"color"`
	IsDefault   bool           `json:"is_default"`
	CardCounts  map[string]int `json:"card_counts,omitempty"`
	TotalCards  int            `json:"total_cards,omitempty"`
	Assignees   []string       `json:"assignees,omitempty"`
	CreatedAt   string         `json:"created_at"`
	UpdatedAt   string         `json:"updated_at"`
}

// Card is one persisted Kanban work item.
type Card struct {
	Seq             int64          `json:"seq"`
	ID              string         `json:"id"`
	ProjectID       string         `json:"project_id"`
	ParentID        string         `json:"parent_id,omitempty"`
	ParentSeq       *int64         `json:"parent_seq,omitempty"`
	Depth           int            `json:"depth"`
	Title           string         `json:"title"`
	Description     string         `json:"description"`
	Criteria        string         `json:"criteria"`
	Creator         string         `json:"creator"`
	Assignee        string         `json:"assignee"`
	Status          Status         `json:"status"`
	Priority        Priority       `json:"priority"`
	ProjectRef      string         `json:"project_ref,omitempty"`
	WorkingDir      string         `json:"working_dir,omitempty"`
	OriginChat       *OriginChatRef `json:"origin_chat,omitempty"`
	BlockedBy        []string       `json:"blocked_by"`
	OpenBlockedBy    []string       `json:"open_blocked_by,omitempty"`
	ResultSummary    string         `json:"result_summary"`
	Artifacts        []string       `json:"artifacts"`
	ArtifactCount    int            `json:"artifact_count,omitempty"`
	SubtaskCount     int            `json:"subtask_count,omitempty"`
	DoneSubtaskCount int            `json:"done_subtask_count,omitempty"`
	ReviewFeedback   string         `json:"review_feedback,omitempty"`
	ReviewRounds    int            `json:"review_rounds"`
	ExecutionConvID string         `json:"execution_conv_id,omitempty"`
	ExecutionAgent  string         `json:"execution_agent,omitempty"`
	AssignmentEpoch int            `json:"assignment_epoch"`
	Version         int            `json:"version"`
	CreatedAt       string         `json:"created_at"`
	UpdatedAt       string         `json:"updated_at"`
}

// CardDetail bundles a card with its subtasks, dependents, comments, status history, and triggers.
type CardDetail struct {
	Card          Card                 `json:"card"`
	Parent        *Card                `json:"parent,omitempty"`
	Subtasks      []Card               `json:"subtasks"`
	Blocks        []string             `json:"blocks"`
	Comments      []Comment            `json:"comments"`
	StatusHistory []StatusHistoryEntry `json:"status_history"`
	Triggers      []Trigger            `json:"triggers,omitempty"`
}

// StatusHistoryEntry records one timestamped status transition on a Kanban card.
type StatusHistoryEntry struct {
	ID         int64  `json:"id"`
	CardSeq    int64  `json:"card_seq"`
	CardID     string `json:"card_id"`
	FromStatus Status `json:"from_status,omitempty"`
	ToStatus   Status `json:"to_status"`
	Actor      string `json:"actor"`
	Note       string `json:"note,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// Comment represents one note, targeted question, answer, or system log entry.
type Comment struct {
	ID          string `json:"id"`
	CardSeq     int64  `json:"card_seq"`
	CardID      string `json:"card_id"`
	Author      string `json:"author"`
	TargetActor string `json:"target_actor,omitempty"`
	Kind        string `json:"kind"`
	Body        string `json:"body"`
	CreatedAt   string `json:"created_at"`
}

// Trigger is one durable outbox work item for the Control Plane Kanban Dispatcher.
type Trigger struct {
	ID              int64  `json:"id"`
	ProjectID       string `json:"project_id"`
	CardSeq         int64  `json:"card_seq"`
	CardID          string `json:"card_id"`
	TargetActor     string `json:"target_actor"`
	TriggerType     string `json:"trigger_type"`
	DedupeKey       string `json:"dedupe_key"`
	AssignmentEpoch int    `json:"assignment_epoch"`
	PayloadJSON     string `json:"payload_json,omitempty"`
	Status          string `json:"status"`
	Attempts        int    `json:"attempts"`
	MaxAttempts     int    `json:"max_attempts"`
	NextRunAt       string `json:"next_run_at"`
	LeaseUntil      string `json:"lease_until,omitempty"`
	LastError       string `json:"last_error,omitempty"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

// Event is one SSE change log entry persisted in kanban_events.
type Event struct {
	Seq         int64  `json:"seq"`
	Kind        string `json:"kind"`
	ProjectID   string `json:"project_id,omitempty"`
	CardSeq     int64  `json:"card_seq,omitempty"`
	CardID      string `json:"card_id,omitempty"`
	PayloadJSON string `json:"payload_json,omitempty"`
	CreatedAt   string `json:"created_at"`
}

// CreateProjectInput creates a new Kanban project board.
type CreateProjectInput struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	WorkingDir  string `json:"working_dir,omitempty"`
	Color       string `json:"color,omitempty"`
}

// UpdateProjectInput updates metadata on an existing Kanban project.
type UpdateProjectInput struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	WorkingDir  *string `json:"working_dir,omitempty"`
	Color       *string `json:"color,omitempty"`
}

// ProjectFilter filters and paginates Kanban projects returned by ListProjectsPage.
type ProjectFilter struct {
	Search    string
	Limit     int
	Offset    int
	IncludeID string
}

// ProjectPage bundles one page of projects with total count metadata.
type ProjectPage struct {
	Projects []Project `json:"projects"`
	Total    int       `json:"total"`
	Limit    int       `json:"limit,omitempty"`
	Offset   int       `json:"offset,omitempty"`
	HasMore  bool      `json:"has_more"`
}

// CardFilter filters, sorts, and paginates cards returned by ListCards / ListCardsPage.
type CardFilter struct {
	ProjectID       string
	Status          Status
	ExcludeOutcomes bool
	Priority        Priority
	Assignee        string
	Creator         string
	ParentSeq       *int64
	Search          string
	SortBy          string
	SortDir         string
	Limit           int
	Offset          int
	PerStatusLimit  int
	Compact         bool
}

// CardFacets holds server-computed cross-filtered counts for Sidebar and Table dropdowns.
type CardFacets struct {
	StatusCounts   map[string]int `json:"status_counts"`
	PriorityCounts map[string]int `json:"priority_counts"`
	AssigneeCounts map[string]int `json:"assignee_counts"`
}

// CardPagination describes the slice of cards returned for a query.
type CardPagination struct {
	Total          int  `json:"total"`
	Limit          int  `json:"limit,omitempty"`
	Offset         int  `json:"offset,omitempty"`
	PerStatusLimit int  `json:"per_status_limit,omitempty"`
	HasMore        bool `json:"has_more"`
}

// CardPage bundles cards, pagination metadata, and faceted counts.
type CardPage struct {
	Cards      []Card         `json:"cards"`
	Pagination CardPagination `json:"pagination"`
	Facets     CardFacets     `json:"facets"`
}

// OverviewCounts aggregates global project and card counters for Cockpit Overview.
type OverviewCounts struct {
	TotalProjects  int            `json:"total_projects"`
	TotalCards     int            `json:"total_cards"`
	ActiveCards    int            `json:"active_cards"`
	AttentionCards int            `json:"attention_cards"`
	StatusCounts   map[string]int `json:"status_counts"`
}

// CreateCardInput creates a new Kanban card.
type CreateCardInput struct {
	ProjectID   string         `json:"project_id,omitempty"`
	ParentID    string         `json:"parent_id,omitempty"`
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Criteria    string         `json:"criteria,omitempty"`
	Assignee    string         `json:"assignee,omitempty"`
	Status      Status         `json:"status,omitempty"`
	Priority    Priority       `json:"priority,omitempty"`
	ProjectRef  string         `json:"project_ref,omitempty"`
	WorkingDir  string         `json:"working_dir,omitempty"`
	OriginChat  *OriginChatRef `json:"origin_chat,omitempty"`
	BlockedBy   []string       `json:"blocked_by,omitempty"`
}

// UpdateCardInput mutates an existing Kanban card.
type UpdateCardInput struct {
	Title         *string   `json:"title,omitempty"`
	Description   *string   `json:"description,omitempty"`
	Criteria      *string   `json:"criteria,omitempty"`
	Assignee      *string   `json:"assignee,omitempty"`
	Status        *Status   `json:"status,omitempty"`
	Priority      *Priority `json:"priority,omitempty"`
	ProjectRef    *string   `json:"project_ref,omitempty"`
	WorkingDir    *string   `json:"working_dir,omitempty"`
	BlockedBy     *[]string `json:"blocked_by,omitempty"`
	ResultSummary *string   `json:"result_summary,omitempty"`
	Artifacts     *[]string `json:"artifacts,omitempty"`
}

// SubmitResultInput records execution output and moves a card to review/done/failed.
type SubmitResultInput struct {
	Status        Status   `json:"status"` // "done" (auto-routed to "review" when creator != assignee) or "failed"
	ResultSummary string   `json:"result_summary"`
	Artifacts     []string `json:"artifacts,omitempty"`
}

// ReviewCardInput records a reviewer's decision on a card in StatusReview.
type ReviewCardInput struct {
	Decision string `json:"decision"` // "approve" | "request_changes"
	Feedback string `json:"feedback,omitempty"`
}

// CreateCommentInput posts a note, targeted question, or answer on a card.
type CreateCommentInput struct {
	Kind        string `json:"kind,omitempty"` // note | question | answer | system
	TargetActor string `json:"target_actor,omitempty"`
	Body        string `json:"body"`
}
