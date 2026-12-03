// Package kanban registers the built-in "kanban" Myaaw tool so both native
// Myaaw agents and external CLI runtimes (via myaaw mcp-bridge) can delegate,
// execute, review, and track Cockpit Kanban cards automatically.
package kanban

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"myaaw/internal/agent/tools"
	"myaaw/internal/agentdir"
	kstore "myaaw/internal/kanban"
)

const toolSchema = `{
    "type": "function",
    "function": {
        "name": "kanban",
        "description": "Manage Cockpit Kanban projects and task cards for Team delegation, subtasks (via create_card with parent_id), parallel execution, review, and coordination. Caller identity, active chat origin, and working directory are captured automatically from the runtime session.",
        "parameters": {
            "type": "object",
            "properties": {
                "action": {
                    "type": "string",
                    "enum": [
                        "list_projects",
                        "list_cards",
                        "get_card",
                        "create_card",
                        "update_card",
                        "move_status",
                        "submit_result",
                        "review_card",
                        "comment"
                    ],
                    "description": "The Kanban action to perform. Note: get_card returns full card details including priority, created_at/updated_at timestamps, comments, and timestamped status_history."
                },
                "project_id": {
                    "type": "string",
                    "description": "UUID of the Kanban project. Optional on create_card (auto-inherited from parent card / active kanban scope, matched by working_dir, or defaults to General)."
                },
                "card_id": {
                    "type": "string",
                    "description": "Card identifier such as '#42' or '42'. Required for get_card, update_card, move_status, submit_result, review_card, and comment."
                },
                "parent_id": {
                    "type": "string",
                    "description": "Parent card identifier (e.g. '#42') when creating a subtask. Automatically inferred when called inside a Kanban card run."
                },
                "title": {
                    "type": "string",
                    "description": "Concise task title (required for create_card)."
                },
                "description": {
                    "type": "string",
                    "description": "Markdown task details, relevant context, and boundaries."
                },
                "criteria": {
                    "type": "string",
                    "description": "Clear acceptance / completion criteria for the assignee."
                },
                "assignee": {
                    "type": "string",
                    "description": "Target agent name (must be one of your direct reports in <team>, or yourself). For list_cards, pass 'me' to filter your own cards."
                },
                "status": {
                    "type": "string",
                    "enum": [
                        "backlog",
                        "todo",
                        "in_progress",
                        "blocked",
                        "review",
                        "done",
                        "failed",
                        "cancelled"
                    ],
                    "description": "Card status. For create_card defaults to 'todo' when assignee is set (or 'backlog' for drafts). For submit_result use 'done' (automatically routed to 'review' for delegated cards) or 'failed'."
                },
                "priority": {
                    "type": "string",
                    "enum": ["low", "medium", "high", "urgent"],
                    "description": "Card priority level (default 'medium' on create_card). Also accepted by update_card and as a filter on list_cards."
                },
                "blocked_by": {
                    "type": "array",
                    "items": { "type": "string" },
                    "description": "List of card IDs (e.g. ['#43']) that must reach 'done' before this card can proceed."
                },
                "result_summary": {
                    "type": "string",
                    "description": "Concise Markdown summary of what was completed or why it failed (required for submit_result)."
                },
                "artifacts": {
                    "type": "array",
                    "items": { "type": "string" },
                    "description": "List of changed file paths, commit hashes, or output links produced for this card."
                },
                "decision": {
                    "type": "string",
                    "enum": ["approve", "request_changes"],
                    "description": "Reviewer decision for review_card: 'approve' moves review -> done; 'request_changes' returns review -> todo with feedback."
                },
                "feedback": {
                    "type": "string",
                    "description": "Actionable review notes when calling review_card with decision='request_changes' (optional on approve)."
                },
                "body": {
                    "type": "string",
                    "description": "Comment text for action='comment'."
                },
                "kind": {
                    "type": "string",
                    "enum": ["note", "question", "answer"],
                    "description": "Comment kind (default 'note'). Use 'question' with target_actor to ask a peer/manager/assignee."
                },
                "target_actor": {
                    "type": "string",
                    "description": "Agent name to wake for a targeted question comment (must be a peer, manager, or direct report)."
                },
                "search": {
                    "type": "string",
                    "description": "Optional search keyword for list_cards."
                },
                "limit": {
                    "type": "integer",
                    "description": "Maximum cards returned by list_cards (default 30)."
                }
            },
            "required": ["action"]
        }
    }
}`

func init() {
	tools.RegisterBuiltin("kanban", NewKanbanTool())
}

// KanbanTool executes Cockpit Kanban actions directly against the shared
// internal/kanban store (in ~/.myaaw/controlplane/controlplane.db).
type KanbanTool struct {
	openStore func() (*kstore.Store, error)
	callerFn  func() string
}

func NewKanbanTool() *KanbanTool {
	return &KanbanTool{
		openStore: kstore.OpenDefault,
		callerFn:  agentdir.Active,
	}
}

func (t *KanbanTool) ToolDefinition() []byte {
	return []byte(toolSchema)
}

type kanbanArgs struct {
	Action        string   `json:"action"`
	ProjectID     string   `json:"project_id"`
	CardID        string   `json:"card_id"`
	ParentID      string   `json:"parent_id"`
	Title         *string  `json:"title"`
	Description   *string  `json:"description"`
	Criteria      *string  `json:"criteria"`
	Assignee      *string  `json:"assignee"`
	Status        *string  `json:"status"`
	Priority      *string  `json:"priority"`
	BlockedBy     []string `json:"blocked_by"`
	HasBlockedBy  bool     `json:"-"`
	ResultSummary *string  `json:"result_summary"`
	Artifacts     []string `json:"artifacts"`
	HasArtifacts  bool     `json:"-"`
	Decision      string   `json:"decision"`
	Feedback      string   `json:"feedback"`
	Body          string   `json:"body"`
	Kind          string   `json:"kind"`
	TargetActor   string   `json:"target_actor"`
	Search        string   `json:"search"`
	Limit         int      `json:"limit"`
}

func (t *KanbanTool) CallTool(arguments string, tctx *tools.ToolsContext) string {
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal([]byte(arguments), &rawMap); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}
	var args kanbanArgs
	if err := json.Unmarshal([]byte(arguments), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}
	_, args.HasBlockedBy = rawMap["blocked_by"]
	_, args.HasArtifacts = rawMap["artifacts"]

	action := strings.ToLower(strings.TrimSpace(args.Action))
	if action == "" {
		return "Error: action is required"
	}

	caller := strings.TrimSpace(t.callerFn())
	if caller == "" {
		caller = agentdir.Active()
	}

	st, err := t.openStore()
	if err != nil {
		return fmt.Sprintf("Error opening kanban store: %v", err)
	}
	defer st.Close()

	switch action {
	case "list_projects":
		projects, err := st.ListProjects()
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		return marshalJSON(map[string]any{"projects": projects})

	case "list_cards":
		filter := kstore.CardFilter{
			ProjectID: strings.TrimSpace(args.ProjectID),
			Search:    strings.TrimSpace(args.Search),
			Limit:     args.Limit,
		}
		if filter.Limit <= 0 || filter.Limit > 100 {
			filter.Limit = 30
		}
		if args.Status != nil && strings.TrimSpace(*args.Status) != "" {
			filter.Status = kstore.Status(strings.TrimSpace(*args.Status))
		}
		if args.Priority != nil && strings.TrimSpace(*args.Priority) != "" {
			filter.Priority = kstore.Priority(strings.ToLower(strings.TrimSpace(*args.Priority)))
		}
		if args.Assignee != nil && strings.TrimSpace(*args.Assignee) != "" {
			a := strings.TrimSpace(*args.Assignee)
			if strings.EqualFold(a, "me") {
				a = caller
			}
			filter.Assignee = a
		}
		if strings.TrimSpace(args.ParentID) != "" {
			seq, err := kstore.ParseCardID(args.ParentID)
			if err != nil {
				return fmt.Sprintf("Error: %v", err)
			}
			filter.ParentSeq = &seq
		}
		cards, err := st.ListCards(filter)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		// Return compact summaries to keep tool output lean.
		type cardSummary struct {
			ID        string          `json:"id"`
			ProjectID string          `json:"project_id"`
			ParentID  string          `json:"parent_id,omitempty"`
			Title     string          `json:"title"`
			Status    kstore.Status   `json:"status"`
			Priority  kstore.Priority `json:"priority"`
			Creator   string          `json:"creator"`
			Assignee  string          `json:"assignee"`
			BlockedBy []string        `json:"blocked_by,omitempty"`
			CreatedAt string          `json:"created_at"`
			UpdatedAt string          `json:"updated_at"`
		}
		out := make([]cardSummary, 0, len(cards))
		for _, c := range cards {
			out = append(out, cardSummary{
				ID:        c.ID,
				ProjectID: c.ProjectID,
				ParentID:  c.ParentID,
				Title:     c.Title,
				Status:    c.Status,
				Priority:  c.Priority,
				Creator:   c.Creator,
				Assignee:  c.Assignee,
				BlockedBy: c.BlockedBy,
				CreatedAt: c.CreatedAt,
				UpdatedAt: c.UpdatedAt,
			})
		}
		return marshalJSON(map[string]any{"cards": out})

	case "get_card":
		seq, err := kstore.ParseCardID(args.CardID)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		detail, err := st.GetCardDetail(seq)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		return marshalJSON(detail)

	case "create_card":
		in := kstore.CreateCardInput{
			ProjectID: strings.TrimSpace(args.ProjectID),
			ParentID:  strings.TrimSpace(args.ParentID),
			BlockedBy: args.BlockedBy,
		}
		if args.Title != nil {
			in.Title = *args.Title
		}
		if args.Description != nil {
			in.Description = *args.Description
		}
		if args.Criteria != nil {
			in.Criteria = *args.Criteria
		}
		if args.Assignee != nil {
			a := strings.TrimSpace(*args.Assignee)
			if strings.EqualFold(a, "me") {
				a = caller
			}
			in.Assignee = a
		}
		if args.Status != nil && strings.TrimSpace(*args.Status) != "" {
			in.Status = kstore.Status(strings.TrimSpace(*args.Status))
		}
		if args.Priority != nil && strings.TrimSpace(*args.Priority) != "" {
			in.Priority = kstore.Priority(strings.ToLower(strings.TrimSpace(*args.Priority)))
		}

		// Auto-capture context from the active turn (never trusting LLM input).
		if tctx != nil {
			if scopeProjID, scopeSeq, ok := kstore.ParseCardScope(tctx.Scope); ok {
				if in.ProjectID == "" {
					in.ProjectID = scopeProjID
				}
				if in.ParentID == "" {
					in.ParentID = kstore.FormatCardID(scopeSeq)
				}
			} else if in.ParentID == "" {
				in.OriginChat = originChatFromContext(caller, tctx)
			}
			if in.WorkingDir == "" && strings.TrimSpace(tctx.WorkingDir) != "" {
				in.WorkingDir = strings.TrimSpace(tctx.WorkingDir)
			}
		}

		card, err := st.CreateCard(caller, in)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		effectiveWD := strings.TrimSpace(card.WorkingDir)
		if effectiveWD == "" {
			if shared, sErr := agentdir.EnsureKanbanProjectSharedDir(card.ProjectID); sErr == nil {
				effectiveWD = shared
			}
		}
		return marshalJSON(map[string]any{
			"ok":          true,
			"card_id":     card.ID,
			"project_id":  card.ProjectID,
			"status":      card.Status,
			"priority":    card.Priority,
			"assignee":    card.Assignee,
			"parent_id":   card.ParentID,
			"working_dir": effectiveWD,
			"created_at":  card.CreatedAt,
		})

	case "update_card":
		seq, err := kstore.ParseCardID(args.CardID)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		patch := kstore.UpdateCardInput{
			Title:         args.Title,
			Description:   args.Description,
			Criteria:      args.Criteria,
			ResultSummary: args.ResultSummary,
		}
		if args.Assignee != nil {
			a := strings.TrimSpace(*args.Assignee)
			if strings.EqualFold(a, "me") {
				a = caller
			}
			patch.Assignee = &a
		}
		if args.Status != nil {
			s := kstore.Status(strings.TrimSpace(*args.Status))
			patch.Status = &s
		}
		if args.Priority != nil {
			p := kstore.Priority(strings.ToLower(strings.TrimSpace(*args.Priority)))
			patch.Priority = &p
		}
		if args.HasBlockedBy {
			b := args.BlockedBy
			patch.BlockedBy = &b
		}
		if args.HasArtifacts {
			a := args.Artifacts
			patch.Artifacts = &a
		}
		card, err := st.UpdateCard(caller, seq, patch)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		return marshalJSON(map[string]any{
			"ok":       true,
			"card_id":  card.ID,
			"status":   card.Status,
			"priority": card.Priority,
			"assignee": card.Assignee,
		})

	case "move_status":
		seq, err := kstore.ParseCardID(args.CardID)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		if args.Status == nil || strings.TrimSpace(*args.Status) == "" {
			return "Error: status is required for move_status"
		}
		s := kstore.Status(strings.TrimSpace(*args.Status))
		patch := kstore.UpdateCardInput{Status: &s}
		if args.HasBlockedBy {
			b := args.BlockedBy
			patch.BlockedBy = &b
		}
		card, err := st.UpdateCard(caller, seq, patch)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		resp := map[string]any{
			"ok":         true,
			"card_id":    card.ID,
			"status":     card.Status,
			"blocked_by": card.BlockedBy,
		}
		if s == kstore.StatusBlocked && args.HasBlockedBy && len(args.BlockedBy) > 0 && card.Status != kstore.StatusBlocked {
			resp["blockers_already_done"] = true
			resp["note"] = "All referenced blocked_by cards are already done — do not stop; continue working on this card now."
		}
		return marshalJSON(resp)

	case "submit_result":
		seq, err := kstore.ParseCardID(args.CardID)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		status := kstore.StatusDone
		if args.Status != nil && strings.TrimSpace(*args.Status) != "" {
			status = kstore.Status(strings.TrimSpace(*args.Status))
		}
		summary := ""
		if args.ResultSummary != nil {
			summary = *args.ResultSummary
		}
		card, err := st.SubmitResult(caller, seq, kstore.SubmitResultInput{
			Status:        status,
			ResultSummary: summary,
			Artifacts:     args.Artifacts,
		})
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		return marshalJSON(map[string]any{
			"ok":      true,
			"card_id": card.ID,
			"status":  card.Status,
		})

	case "review_card":
		seq, err := kstore.ParseCardID(args.CardID)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		card, err := st.ReviewCard(caller, seq, kstore.ReviewCardInput{
			Decision: args.Decision,
			Feedback: args.Feedback,
		})
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		return marshalJSON(map[string]any{
			"ok":            true,
			"card_id":       card.ID,
			"status":        card.Status,
			"review_rounds": card.ReviewRounds,
		})

	case "comment":
		seq, err := kstore.ParseCardID(args.CardID)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		cm, err := st.AddComment(caller, seq, kstore.CreateCommentInput{
			Kind:        args.Kind,
			TargetActor: args.TargetActor,
			Body:        args.Body,
		})
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		return marshalJSON(map[string]any{
			"ok":         true,
			"comment_id": cm.ID,
			"card_id":    cm.CardID,
			"kind":       cm.Kind,
		})

	default:
		return fmt.Sprintf("Error: unknown kanban action %q", action)
	}
}

func originChatFromContext(agentName string, tctx *tools.ToolsContext) *kstore.OriginChatRef {
	if tctx == nil {
		return nil
	}
	ch := strings.ToLower(strings.TrimSpace(tctx.Channel))
	if ch == "" || ch == "subagent" || ch == "a2a" {
		return nil
	}
	userID, _ := strconv.Atoi(strings.TrimSpace(tctx.UserID))
	to := strings.TrimSpace(tctx.ChatID)
	if to == "" {
		to = strings.TrimSpace(tctx.UserID)
	}
	convID := strings.TrimSpace(tctx.ConversationID)
	if convID == "NEW" {
		convID = ""
	}
	return &kstore.OriginChatRef{
		Agent:          agentName,
		Channel:        ch,
		ConversationID: convID,
		To:             to,
		TopicID:        strings.TrimSpace(tctx.TopicID),
		ChatType:       strings.TrimSpace(tctx.ChatType),
		UserID:         userID,
	}
}

func marshalJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("Error encoding response: %v", err)
	}
	return string(raw)
}
