package kanban

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"myaaw/internal/teams"
)

func newTestKanbanStore(t *testing.T, knownAgents ...string) *Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "controlplane.db")
	st, err := OpenAt(dbPath)
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	allowed := make(map[string]bool, len(knownAgents))
	for _, a := range knownAgents {
		allowed[a] = true
	}
	st.Teams().SetAgentExistsValidator(func(name string) bool { return allowed[name] })
	st.SetWorkingDirValidator(func(_, dir string) (string, error) { return strings.TrimSpace(dir), nil })
	return st
}

func TestDefaultGeneralProjectAndScopeRoundTrip(t *testing.T) {
	st := newTestKanbanStore(t, "main", "lead")

	projects, err := st.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 1 || projects[0].Name != DefaultProjectName || !projects[0].IsDefault {
		t.Fatalf("expected seeded default General project, got %+v", projects)
	}

	// Default project cannot be deleted.
	if err := st.DeleteProject(projects[0].ID); !errors.Is(err, ErrDefaultProjectProtected) {
		t.Fatalf("expected ErrDefaultProjectProtected, got %v", err)
	}

	// Scope round-trip includes project_id and card_seq.
	scope := CardScope(projects[0].ID, 42)
	pid, seq, ok := ParseCardScope(scope)
	if !ok || pid != projects[0].ID || seq != 42 {
		t.Fatalf("ParseCardScope(%q) = (%q, %d, %v)", scope, pid, seq, ok)
	}
}

func TestDelegationReviewUnblockAndOriginWorkflow(t *testing.T) {
	st := newTestKanbanStore(t, "main", "lead", "be", "fe")

	// Set up Team: user -> main -> lead -> (be, fe)
	_, _ = st.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "user", Child: "main", Label: "Main"})
	_, _ = st.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "main", Child: "lead", Label: "Tech Lead"})
	_, _ = st.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "lead", Child: "be", Label: "Backend"})
	_, _ = st.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "lead", Child: "fe", Label: "Frontend"})

	// Create a project with optional working_dir.
	proj, err := st.CreateProject(CreateProjectInput{
		Name:       "Auth Repo",
		WorkingDir: "/tmp/auth-repo",
		Color:      "bleu",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	// Agent main cannot bypass lead to assign directly to be.
	if _, err := st.CreateCard("main", CreateCardInput{
		Title:    "Skip lead",
		Assignee: "be",
	}); !errors.Is(err, ErrDelegationDenied) {
		t.Fatalf("expected ErrDelegationDenied, got %v", err)
	}

	// Main delegates #1 to lead with origin_chat_ref and matching working_dir -> auto-resolves Auth Repo!
	parent, err := st.CreateCard("main", CreateCardInput{
		Title:       "Fix login bug across FE and BE",
		Description: "Investigate token refresh race condition.",
		Criteria:    "Both API and UI tests pass.",
		Assignee:    "lead",
		WorkingDir:  "/tmp/auth-repo",
		OriginChat: &OriginChatRef{
			Agent:          "main",
			Channel:        "api",
			ConversationID: "conv-dm-1",
			UserID:         100,
		},
	})
	if err != nil {
		t.Fatalf("CreateCard parent: %v", err)
	}
	if parent.ProjectID != proj.ID || parent.Status != StatusTodo {
		t.Fatalf("expected auto-resolved project %s and todo status, got %+v", proj.ID, parent)
	}

	// Lead creates subtasks #2 (be) and #3 (fe blocked by #2); inherits project_id, working_dir, origin_chat.
	beCard, err := st.CreateCard("lead", CreateCardInput{
		ParentID: parent.ID,
		Title:    "Fix refresh endpoint",
		Assignee: "be",
	})
	if err != nil {
		t.Fatalf("CreateCard be: %v", err)
	}
	if beCard.ProjectID != proj.ID || beCard.WorkingDir != "/tmp/auth-repo" || beCard.Depth != 1 {
		t.Fatalf("expected subtask inheritance, got %+v", beCard)
	}

	feCard, err := st.CreateCard("lead", CreateCardInput{
		ParentID:  parent.ID,
		Title:     "Update login UI",
		Assignee:  "fe",
		BlockedBy: []string{beCard.ID},
	})
	if err != nil {
		t.Fatalf("CreateCard fe: %v", err)
	}
	if feCard.Status != StatusBlocked {
		t.Fatalf("expected fe card with unfinished blocker to start in blocked, got %s", feCard.Status)
	}

	// Dependency cycle check: beCard cannot be blocked by feCard.
	blockers := []string{feCard.ID}
	if _, err := st.UpdateCard("lead", beCard.Seq, UpdateCardInput{BlockedBy: &blockers}); !errors.Is(err, ErrDependencyCycle) {
		t.Fatalf("expected ErrDependencyCycle, got %v", err)
	}

	// BE submits result -> moves to review (NOT done directly, assignee remains be).
	beCard, err = st.SubmitResult("be", beCard.Seq, SubmitResultInput{
		Status:        StatusDone,
		ResultSummary: "Fixed token lock in auth handler.",
		Artifacts:     []string{"internal/auth/refresh.go"},
	})
	if err != nil {
		t.Fatalf("SubmitResult be: %v", err)
	}
	if beCard.Status != StatusReview || beCard.Assignee != "be" {
		t.Fatalf("expected review status keeping assignee=be, got status=%s assignee=%s", beCard.Status, beCard.Assignee)
	}

	// BE cannot approve its own card created by lead.
	if _, err := st.ReviewCard("be", beCard.Seq, ReviewCardInput{Decision: ReviewApprove}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for self-approve, got %v", err)
	}

	// Lead requests changes on BE -> back to todo, revision_requested trigger queued!
	beCard, err = st.ReviewCard("lead", beCard.Seq, ReviewCardInput{
		Decision: ReviewRequestChanges,
		Feedback: "Please add a regression test.",
	})
	if err != nil {
		t.Fatalf("ReviewCard request_changes: %v", err)
	}
	if beCard.Status != StatusTodo || beCard.ReviewRounds != 1 || beCard.ReviewFeedback == "" {
		t.Fatalf("unexpected state after request_changes: %+v", beCard)
	}

	// BE resubmits -> review; Lead approves -> done -> automatically unblocks FE to todo!
	beCard, err = st.SubmitResult("be", beCard.Seq, SubmitResultInput{
		Status:        StatusDone,
		ResultSummary: "Added regression test and verified pass.",
	})
	if err != nil {
		t.Fatalf("SubmitResult be #2: %v", err)
	}
	beCard, err = st.ReviewCard("lead", beCard.Seq, ReviewCardInput{Decision: ReviewApprove})
	if err != nil {
		t.Fatalf("ReviewCard approve be: %v", err)
	}
	if beCard.Status != StatusDone {
		t.Fatalf("expected beCard done, got %s", beCard.Status)
	}

	feReloaded, err := st.GetCard(feCard.Seq)
	if err != nil {
		t.Fatalf("GetCard fe: %v", err)
	}
	if feReloaded.Status != StatusTodo {
		t.Fatalf("expected feCard auto-unblocked to todo once beCard approved done, got %s", feReloaded.Status)
	}

	// FE finishes -> review -> triggers subtasks_ready_for_review for lead on parent #1!
	feCard, err = st.SubmitResult("fe", feCard.Seq, SubmitResultInput{
		Status:        StatusDone,
		ResultSummary: "Updated Svelte login retry handling.",
	})
	if err != nil {
		t.Fatalf("SubmitResult fe: %v", err)
	}
	if feCard.Status != StatusReview {
		t.Fatalf("expected feCard review, got %s", feCard.Status)
	}

	// Approve FE, then Lead submits parent #1 -> review + origin_report queued for main!
	if _, err := st.ReviewCard("lead", feCard.Seq, ReviewCardInput{Decision: ReviewApprove}); err != nil {
		t.Fatalf("ReviewCard approve fe: %v", err)
	}
	parent, err = st.SubmitResult("lead", parent.Seq, SubmitResultInput{
		Status:        StatusDone,
		ResultSummary: "Both BE and FE fixes verified.",
	})
	if err != nil {
		t.Fatalf("SubmitResult parent: %v", err)
	}
	if parent.Status != StatusReview {
		t.Fatalf("expected parent in review for main, got %s", parent.Status)
	}

	// Verify origin_report trigger exists for main.
	triggers, err := st.ClaimReadyTriggers(20, time.Minute)
	if err != nil {
		t.Fatalf("ClaimReadyTriggers: %v", err)
	}
	foundOrigin := false
	foundSubReview := false
	for _, tr := range triggers {
		if tr.TriggerType == TriggerOriginReport && tr.TargetActor == "main" && tr.CardSeq == parent.Seq {
			foundOrigin = true
		}
		if tr.TriggerType == TriggerSubtasksReadyForReview && tr.TargetActor == "lead" && tr.CardSeq == parent.Seq {
			foundSubReview = true
		}
	}
	if !foundSubReview || !foundOrigin {
		t.Fatalf("expected subtasks_ready_for_review and origin_report triggers, got %+v", triggers)
	}

	// Peer coordination: fe can ask be a targeted question; main cannot ask be directly.
	if _, err := st.AddComment("fe", feCard.Seq, CreateCommentInput{
		Kind:        CommentQuestion,
		TargetActor: "be",
		Body:        "Does /refresh return expires_in?",
	}); err != nil {
		t.Fatalf("expected peer question fe->be allowed, got %v", err)
	}
	if _, err := st.AddComment("main", feCard.Seq, CreateCommentInput{
		Kind:        CommentQuestion,
		TargetActor: "be",
		Body:        "Direct ping",
	}); !errors.Is(err, ErrCoordinationDenied) {
		t.Fatalf("expected ErrCoordinationDenied for non-adjacent main->be, got %v", err)
	}
}

func TestBlockedNeedsAttentionNotifiesOriginChat(t *testing.T) {
	st := newTestKanbanStore(t, "main", "lead")
	_, _ = st.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "user", Child: "main", Label: "Orchestrator"})
	_, _ = st.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "main", Child: "lead", Label: "Coder"})

	// Create card #1 and #2 (blocked by #1) from "main" with origin chat.
	c1, err := st.CreateCard("main", CreateCardInput{
		Title:    "Download photos",
		Assignee: "lead",
		OriginChat: &OriginChatRef{
			Agent:          "main",
			Channel:        "api",
			ConversationID: "conv-origin",
		},
	})
	if err != nil {
		t.Fatalf("CreateCard #1: %v", err)
	}
	c2, err := st.CreateCard("main", CreateCardInput{
		Title:     "Build gallery",
		Assignee:  "lead",
		BlockedBy: []string{c1.ID},
		OriginChat: &OriginChatRef{
			Agent:          "main",
			Channel:        "api",
			ConversationID: "conv-origin",
		},
	})
	if err != nil {
		t.Fatalf("CreateCard #2: %v", err)
	}
	if c2.Status != StatusBlocked {
		t.Fatalf("expected #2 blocked by #1, got %s", c2.Status)
	}

	// Drain initial triggers: #2 waiting on #1 must NOT produce origin_report for main.
	initial, err := st.ClaimReadyTriggers(20, time.Minute)
	if err != nil {
		t.Fatalf("ClaimReadyTriggers initial: %v", err)
	}
	for _, tr := range initial {
		if tr.TriggerType == TriggerOriginReport && tr.CardSeq == c2.Seq {
			t.Fatalf("card waiting on dependency must not emit origin_report: %+v", tr)
		}
		_ = st.CompleteTrigger(tr.ID, TriggerStatusDone, "", nowUTC())
	}

	// Simulate MarkNeedsAttention on #1 (agent finished without submit_result).
	blockedCard, err := st.MarkNeedsAttention(c1.Seq, "Done creating files but forgot tool call.", "Agent finished without calling kanban submit_result — review needed.")
	if err != nil {
		t.Fatalf("MarkNeedsAttention: %v", err)
	}
	if blockedCard.Status != StatusBlocked {
		t.Fatalf("expected blocked status, got %s", blockedCard.Status)
	}

	triggers, err := st.ClaimReadyTriggers(20, time.Minute)
	if err != nil {
		t.Fatalf("ClaimReadyTriggers after MarkNeedsAttention: %v", err)
	}
	found := false
	for _, tr := range triggers {
		if tr.TriggerType == TriggerOriginReport && tr.TargetActor == "main" && tr.CardSeq == c1.Seq {
			found = true
		}
		_ = st.CompleteTrigger(tr.ID, TriggerStatusDone, "", nowUTC())
	}
	if !found {
		t.Fatalf("expected origin_report trigger for main after MarkNeedsAttention, got %+v", triggers)
	}

	// Also verify explicit assignee move_status("blocked") without dependency blockers wakes main.
	c3, err := st.CreateCard("main", CreateCardInput{
		Title:    "Deploy gallery",
		Assignee: "lead",
		OriginChat: &OriginChatRef{
			Agent:          "main",
			Channel:        "api",
			ConversationID: "conv-origin",
		},
	})
	if err != nil {
		t.Fatalf("CreateCard #3: %v", err)
	}
	if drained, err := st.ClaimReadyTriggers(20, time.Minute); err == nil {
		for _, tr := range drained {
			_ = st.CompleteTrigger(tr.ID, TriggerStatusDone, "", nowUTC())
		}
	}
	blockedStatus := StatusBlocked
	if _, err := st.UpdateCard("lead", c3.Seq, UpdateCardInput{Status: &blockedStatus}); err != nil {
		t.Fatalf("UpdateCard blocked: %v", err)
	}
	triggers, err = st.ClaimReadyTriggers(20, time.Minute)
	if err != nil {
		t.Fatalf("ClaimReadyTriggers after MoveStatus blocked: %v", err)
	}
	found = false
	for _, tr := range triggers {
		if tr.TriggerType == TriggerOriginReport && tr.TargetActor == "main" && tr.CardSeq == c3.Seq {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected origin_report trigger for main after assignee moved card to blocked, got %+v", triggers)
	}
}

func TestMoveBlockedRaceGuardWhenBlockersAlreadyDone(t *testing.T) {
	st := newTestKanbanStore(t)

	c1, err := st.CreateCard("user", CreateCardInput{Title: "First task", Assignee: "be"})
	if err != nil {
		t.Fatalf("CreateCard c1: %v", err)
	}
	if _, err := st.SubmitResult("be", c1.Seq, SubmitResultInput{Status: StatusDone, ResultSummary: "done"}); err != nil {
		t.Fatalf("SubmitResult c1: %v", err)
	}
	doneC1, err := st.ReviewCard("user", c1.Seq, ReviewCardInput{Decision: "approve"})
	if err != nil {
		t.Fatalf("ReviewCard c1: %v", err)
	}
	if doneC1.Status != StatusDone {
		t.Fatalf("expected c1 status=done after review approval, got %s", doneC1.Status)
	}

	c2, err := st.CreateCard("user", CreateCardInput{Title: "Second task", Assignee: "be"})
	if err != nil {
		t.Fatalf("CreateCard c2: %v", err)
	}
	if _, err := st.MarkCardInProgress(c2.Seq, "be", "conv-2"); err != nil {
		t.Fatalf("MarkCardInProgress c2: %v", err)
	}

	// Simulate race: c2 tries to self-block on c1 right after c1 already reached done.
	blocked := StatusBlocked
	blockers := []string{c1.ID}
	updated, err := st.UpdateCard("be", c2.Seq, UpdateCardInput{
		Status:    &blocked,
		BlockedBy: &blockers,
	})
	if err != nil {
		t.Fatalf("UpdateCard c2: %v", err)
	}
	if updated.Status != StatusInProgress {
		t.Fatalf("expected c2 to remain in_progress when all blockers are done, got %s", updated.Status)
	}
}

func TestManagerMoveToInProgressWakesAssignee(t *testing.T) {
	st := newTestKanbanStore(t)

	// Draft card in backlog has no trigger yet.
	c, err := st.CreateCard("user", CreateCardInput{
		Title:    "Parallel web task",
		Assignee: "be",
		Status:   StatusBacklog,
	})
	if err != nil {
		t.Fatalf("CreateCard: %v", err)
	}

	// Manager/user moves card directly from backlog -> in_progress without changing assignee.
	inProg := StatusInProgress
	if _, err := st.UpdateCard("user", c.Seq, UpdateCardInput{Status: &inProg}); err != nil {
		t.Fatalf("UpdateCard in_progress: %v", err)
	}

	triggers, err := st.ClaimReadyTriggers(10, time.Minute)
	if err != nil {
		t.Fatalf("ClaimReadyTriggers: %v", err)
	}
	found := false
	for _, tr := range triggers {
		if tr.CardSeq == c.Seq && tr.TargetActor == "be" && tr.TriggerType == TriggerAssigned {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected TriggerAssigned for be when moved to in_progress, got %+v", triggers)
	}
}

func TestSubmitAndApproveExpirePendingTriggersAndLeaseRenews(t *testing.T) {
	st := newTestKanbanStore(t)

	c, err := st.CreateCard("user", CreateCardInput{
		Title:    "Build landing page",
		Assignee: "be",
		Status:   StatusTodo,
	})
	if err != nil {
		t.Fatalf("CreateCard: %v", err)
	}

	// SubmitResult moves the card to review and must expire any lingering pending work triggers.
	rev, err := st.SubmitResult("be", c.Seq, SubmitResultInput{
		Status:        StatusDone,
		ResultSummary: "Done",
	})
	if err != nil {
		t.Fatalf("SubmitResult: %v", err)
	}
	if rev.Status != StatusReview {
		t.Fatalf("expected review, got %s", rev.Status)
	}

	// Enqueue a question while in review, then approve the card to done.
	if _, err := st.AddComment("user", c.Seq, CreateCommentInput{
		Kind:        CommentQuestion,
		TargetActor: "be",
		Body:        "Any update?",
	}); err != nil {
		t.Fatalf("AddComment: %v", err)
	}
	doneCard, err := st.ReviewCard("user", c.Seq, ReviewCardInput{Decision: ReviewApprove})
	if err != nil {
		t.Fatalf("ReviewCard: %v", err)
	}
	if doneCard.Status != StatusDone {
		t.Fatalf("expected done, got %s", doneCard.Status)
	}

	// No pending work or pre-approval question triggers should remain claimable.
	claimed, err := st.ClaimReadyTriggers(10, time.Minute)
	if err != nil {
		t.Fatalf("ClaimReadyTriggers: %v", err)
	}
	for _, tr := range claimed {
		if tr.CardSeq == c.Seq && (tr.TriggerType == TriggerAssigned || tr.TriggerType == TriggerQuestion) {
			t.Fatalf("expected stale pre-completion trigger %s to not be claimed after done", tr.TriggerType)
		}
	}

	// Verify RenewTriggerLease and GetTriggerStatus work on an active running trigger.
	c2, err := st.CreateCard("user", CreateCardInput{
		Title:    "Long running card",
		Assignee: "be",
		Status:   StatusTodo,
	})
	if err != nil {
		t.Fatalf("CreateCard c2: %v", err)
	}
	batch, err := st.ClaimReadyTriggers(10, 5*time.Second)
	if err != nil || len(batch) == 0 {
		t.Fatalf("ClaimReadyTriggers c2: err=%v len=%d", err, len(batch))
	}
	var activeID int64
	for _, tr := range batch {
		if tr.CardSeq == c2.Seq {
			activeID = tr.ID
		}
	}
	if activeID == 0 {
		t.Fatalf("did not claim trigger for c2: %+v", batch)
	}
	if err := st.RenewTriggerLease(activeID, 15*time.Minute); err != nil {
		t.Fatalf("RenewTriggerLease: %v", err)
	}
	status, err := st.GetTriggerStatus(activeID)
	if err != nil || status != TriggerStatusRunning {
		t.Fatalf("GetTriggerStatus = %q err=%v, want running", status, err)
	}
}

func TestPriorityAndFullStatusHistoryLifecycle(t *testing.T) {
	st := newTestKanbanStore(t, "lead", "be")
	_, _ = st.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "user", Child: "lead"})
	_, _ = st.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "lead", Child: "be"})

	// 1. Default priority is medium; custom priority & invalid priority validation work.
	defaultCard, err := st.CreateCard("user", CreateCardInput{
		Title:  "Default priority card",
		Status: StatusBacklog,
	})
	if err != nil {
		t.Fatalf("CreateCard default: %v", err)
	}
	if defaultCard.Priority != PriorityMedium {
		t.Fatalf("default priority = %q, want %q", defaultCard.Priority, PriorityMedium)
	}

	if _, err := st.CreateCard("user", CreateCardInput{
		Title:    "Bad priority",
		Priority: Priority("p0"),
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad priority, got %v", err)
	}

	card, err := st.CreateCard("lead", CreateCardInput{
		Title:    "Critical billing fix",
		Assignee: "be",
		Status:   StatusBacklog,
		Priority: PriorityUrgent,
	})
	if err != nil {
		t.Fatalf("CreateCard urgent: %v", err)
	}
	if card.Priority != PriorityUrgent {
		t.Fatalf("card.Priority = %q, want urgent", card.Priority)
	}

	// Filtering by priority returns only matching cards.
	urgentOnly, err := st.ListCards(CardFilter{Priority: PriorityUrgent})
	if err != nil {
		t.Fatalf("ListCards(urgent): %v", err)
	}
	if len(urgentOnly) != 1 || urgentOnly[0].Seq != card.Seq {
		t.Fatalf("expected only card #%d for urgent filter, got %+v", card.Seq, urgentOnly)
	}

	// Updating priority persists cleanly.
	high := PriorityHigh
	card, err = st.UpdateCard("user", card.Seq, UpdateCardInput{Priority: &high})
	if err != nil || card.Priority != PriorityHigh {
		t.Fatalf("UpdateCard priority -> high: card=%+v err=%v", card, err)
	}

	// 2. Drive the full status lifecycle including reopening after done:
	// created(backlog) -> todo -> in_progress -> review -> done -> todo (reopened).
	todo := StatusTodo
	if _, err := st.UpdateCard("user", card.Seq, UpdateCardInput{Status: &todo}); err != nil {
		t.Fatalf("backlog -> todo: %v", err)
	}
	if _, err := st.MarkCardInProgress(card.Seq, "", ""); err != nil {
		t.Fatalf("todo -> in_progress: %v", err)
	}
	if _, err := st.SubmitResult("be", card.Seq, SubmitResultInput{
		Status:        StatusDone,
		ResultSummary: "Fixed billing calculation.",
	}); err != nil {
		t.Fatalf("in_progress -> review: %v", err)
	}
	if _, err := st.ReviewCard("lead", card.Seq, ReviewCardInput{Decision: ReviewApprove}); err != nil {
		t.Fatalf("review -> done: %v", err)
	}
	// Re-open done -> todo!
	if _, err := st.UpdateCard("user", card.Seq, UpdateCardInput{Status: &todo}); err != nil {
		t.Fatalf("done -> todo reopen: %v", err)
	}

	detail, err := st.GetCardDetail(card.Seq)
	if err != nil {
		t.Fatalf("GetCardDetail: %v", err)
	}

	type wantStep struct {
		from  Status
		to    Status
		actor string
		note  string
	}
	want := []wantStep{
		{from: "", to: StatusBacklog, actor: "lead", note: "created"},
		{from: StatusBacklog, to: StatusTodo, actor: "user", note: ""},
		{from: StatusTodo, to: StatusInProgress, actor: "be", note: "execution_started"},
		{from: StatusInProgress, to: StatusReview, actor: "be", note: "submitted"},
		{from: StatusReview, to: StatusDone, actor: "lead", note: "approved"},
		{from: StatusDone, to: StatusTodo, actor: "user", note: "reopened"},
	}
	if len(detail.StatusHistory) != len(want) {
		t.Fatalf("status_history len = %d, want %d: %+v", len(detail.StatusHistory), len(want), detail.StatusHistory)
	}
	for i, w := range want {
		got := detail.StatusHistory[i]
		if got.FromStatus != w.from || got.ToStatus != w.to || got.Actor != w.actor || got.Note != w.note {
			t.Errorf("history[%d] = %+v, want {from:%q to:%q actor:%q note:%q}", i, got, w.from, w.to, w.actor, w.note)
		}
		if got.CreatedAt == "" {
			t.Errorf("history[%d] missing CreatedAt timestamp", i)
		}
	}
}

func TestProjectsPaginationSearchAndIncludeID(t *testing.T) {
	st := newTestKanbanStore(t, "be")
	var lastCreated Project
	for i := 1; i <= 30; i++ {
		p, err := st.CreateProject(CreateProjectInput{
			Name:        fmt.Sprintf("Project %02d", i),
			Description: fmt.Sprintf("Desc for proj-%02d", i),
		})
		if err != nil {
			t.Fatalf("CreateProject %d: %v", i, err)
		}
		lastCreated = p
	}
	// Seed 2 cards on the last project so IncludeID card count is verified.
	for i := 0; i < 2; i++ {
		if _, err := st.CreateCard("user", CreateCardInput{
			ProjectID: lastCreated.ID,
			Title:     fmt.Sprintf("Card %d", i),
			Status:    StatusTodo,
		}); err != nil {
			t.Fatalf("CreateCard: %v", err)
		}
	}

	// Default General + 30 created = 31 total.
	page0, err := st.ListProjectsPage(ProjectFilter{Limit: 10, Offset: 0})
	if err != nil {
		t.Fatalf("ListProjectsPage(0): %v", err)
	}
	if page0.Total != 31 || len(page0.Projects) != 10 || !page0.HasMore {
		t.Fatalf("page0 = {total:%d len:%d hasMore:%v}, want {31, 10, true}", page0.Total, len(page0.Projects), page0.HasMore)
	}
	if !page0.Projects[0].IsDefault {
		t.Fatalf("expected default project first, got %+v", page0.Projects[0])
	}

	// IncludeID outside page 0 must be appended on page 0 with accurate card counts.
	pageWithInc, err := st.ListProjectsPage(ProjectFilter{Limit: 10, Offset: 0, IncludeID: lastCreated.ID})
	if err != nil {
		t.Fatalf("ListProjectsPage(include): %v", err)
	}
	var found *Project
	for i := range pageWithInc.Projects {
		if pageWithInc.Projects[i].ID == lastCreated.ID {
			found = &pageWithInc.Projects[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected IncludeID %s to be present in page 0", lastCreated.ID)
	}
	if found.TotalCards != 2 || found.CardCounts[string(StatusTodo)] != 2 {
		t.Fatalf("included project counts = total:%d todo:%d, want 2/2", found.TotalCards, found.CardCounts[string(StatusTodo)])
	}

	// Search filters by description/name accurately.
	searched, err := st.ListProjectsPage(ProjectFilter{Search: "proj-25", Limit: 10})
	if err != nil {
		t.Fatalf("ListProjectsPage(search): %v", err)
	}
	if searched.Total != 1 || len(searched.Projects) != 1 || searched.Projects[0].Name != "Project 25" || searched.HasMore {
		t.Fatalf("unexpected search page: %+v", searched)
	}
}

func TestCardsPageCompactFacetsSortingPerStatusLimitAndOverview(t *testing.T) {
	st := newTestKanbanStore(t, "be", "fe")
	if _, err := st.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "user", Child: "be"}); err != nil {
		t.Fatalf("edge user->be: %v", err)
	}
	if _, err := st.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "user", Child: "fe"}); err != nil {
		t.Fatalf("edge user->fe: %v", err)
	}
	proj, err := st.CreateProject(CreateProjectInput{Name: "Scale Board"})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	heavyDesc := strings.Repeat("Detailed technical specification paragraph. ", 80)

	// Blocker cards: 1 open (todo), 1 done.
	openBlocker, err := st.CreateCard("user", CreateCardInput{
		ProjectID: proj.ID,
		Title:     "Open Blocker",
		Status:    StatusTodo,
		Priority:  PriorityUrgent,
		Assignee:  "be",
	})
	if err != nil {
		t.Fatalf("CreateCard openBlocker: %v", err)
	}
	doneBlocker, err := st.CreateCard("user", CreateCardInput{
		ProjectID: proj.ID,
		Title:     "Done Blocker",
		Status:    StatusDone,
		Priority:  PriorityLow,
		Assignee:  "fe",
	})
	if err != nil {
		t.Fatalf("CreateCard doneBlocker: %v", err)
	}

	// Parent card with blockers, heavy description, artifacts, and 2 subtasks (1 done, 1 todo).
	parent, err := st.CreateCard("user", CreateCardInput{
		ProjectID:   proj.ID,
		Title:       "Alpha Parent Card",
		Description: heavyDesc,
		Criteria:    "Must pass all checks",
		Status:      StatusBlocked,
		Priority:    PriorityHigh,
		Assignee:    "be",
		BlockedBy:   []string{openBlocker.ID, doneBlocker.ID},
	})
	if err != nil {
		t.Fatalf("CreateCard parent: %v", err)
	}
	arts := []string{"report.md", "trace.log"}
	if _, err := st.UpdateCard("user", parent.Seq, UpdateCardInput{Artifacts: &arts}); err != nil {
		t.Fatalf("UpdateCard artifacts: %v", err)
	}
	if _, err := st.CreateCard("user", CreateCardInput{
		ProjectID: proj.ID,
		ParentID:  parent.ID,
		Title:     "Subtask Done",
		Status:    StatusDone,
		Priority:  PriorityMedium,
		Assignee:  "be",
	}); err != nil {
		t.Fatalf("CreateCard subtask 1: %v", err)
	}
	if _, err := st.CreateCard("user", CreateCardInput{
		ProjectID: proj.ID,
		ParentID:  parent.ID,
		Title:     "Subtask Todo",
		Status:    StatusTodo,
		Priority:  PriorityMedium,
		Assignee:  "fe",
	}); err != nil {
		t.Fatalf("CreateCard subtask 2: %v", err)
	}

	// Seed 40 done cards + 5 in_progress + 3 cancelled + 2 failed.
	for i := 0; i < 40; i++ {
		if _, err := st.CreateCard("user", CreateCardInput{
			ProjectID:   proj.ID,
			Title:       fmt.Sprintf("Completed Task %02d", i),
			Description: heavyDesc,
			Status:      StatusDone,
			Priority:    PriorityMedium,
			Assignee:    "be",
		}); err != nil {
			t.Fatalf("CreateCard done %d: %v", i, err)
		}
	}
	for i := 0; i < 5; i++ {
		if _, err := st.CreateCard("user", CreateCardInput{
			ProjectID: proj.ID,
			Title:     fmt.Sprintf("Active Task %02d", i),
			Status:    StatusInProgress,
			Priority:  PriorityHigh,
			Assignee:  "fe",
		}); err != nil {
			t.Fatalf("CreateCard in_progress %d: %v", i, err)
		}
	}
	for i := 0; i < 3; i++ {
		if _, err := st.CreateCard("user", CreateCardInput{
			ProjectID: proj.ID,
			Title:     fmt.Sprintf("Cancelled Task %02d", i),
			Status:    StatusCancelled,
			Priority:  PriorityLow,
		}); err != nil {
			t.Fatalf("CreateCard cancelled %d: %v", i, err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := st.CreateCard("user", CreateCardInput{
			ProjectID: proj.ID,
			Title:     fmt.Sprintf("Failed Task %02d", i),
			Status:    StatusFailed,
			Priority:  PriorityUrgent,
		}); err != nil {
			t.Fatalf("CreateCard failed %d: %v", i, err)
		}
	}
	// Total cards in proj = 5 + 40 + 5 + 3 + 2 = 55 (50 core, 5 outcome).

	// 1. Compact table page with ExcludeOutcomes=true, Limit=20, SortBy=title ASC.
	page, err := st.ListCardsPage(CardFilter{
		ProjectID:       proj.ID,
		ExcludeOutcomes: true,
		SortBy:          "title",
		SortDir:         "asc",
		Limit:           20,
		Offset:          0,
		Compact:         true,
	})
	if err != nil {
		t.Fatalf("ListCardsPage compact: %v", err)
	}
	if page.Pagination.Total != 50 || len(page.Cards) != 20 || !page.Pagination.HasMore {
		t.Fatalf("pagination = %+v len=%d, want total=50 len=20 hasMore=true", page.Pagination, len(page.Cards))
	}
	// Facets must still include outcome counts (cancelled=3, failed=2) for dropdown badges.
	if page.Facets.StatusCounts[string(StatusDone)] != 42 ||
		page.Facets.StatusCounts[string(StatusCancelled)] != 3 ||
		page.Facets.StatusCounts[string(StatusFailed)] != 2 {
		t.Fatalf("unexpected status facets: %+v", page.Facets.StatusCounts)
	}
	if page.Facets.PriorityCounts[string(PriorityUrgent)] != 3 ||
		page.Facets.PriorityCounts[string(PriorityHigh)] != 6 {
		t.Fatalf("unexpected priority facets: %+v", page.Facets.PriorityCounts)
	}

	// Verify parent card (sorted first alphabetically as "Active Task 00"... wait: "Alpha Parent Card" is within first 20).
	var foundParent *Card
	for i := range page.Cards {
		if page.Cards[i].Description != "" || page.Cards[i].Criteria != "" || page.Cards[i].ResultSummary != "" {
			t.Fatalf("compact card #%d leaked heavy text fields", page.Cards[i].Seq)
		}
		if page.Cards[i].Seq == parent.Seq {
			foundParent = &page.Cards[i]
		}
	}
	if foundParent == nil {
		t.Fatalf("expected Alpha Parent Card on page 0 sorted by title ASC")
	}
	if foundParent.ArtifactCount != 2 || len(foundParent.Artifacts) != 0 {
		t.Fatalf("compact artifacts = count:%d len:%d, want count:2 len:0", foundParent.ArtifactCount, len(foundParent.Artifacts))
	}
	if foundParent.SubtaskCount != 2 || foundParent.DoneSubtaskCount != 1 {
		t.Fatalf("compact subtasks = %d/%d, want 1/2", foundParent.DoneSubtaskCount, foundParent.SubtaskCount)
	}
	if len(foundParent.BlockedBy) != 2 || len(foundParent.OpenBlockedBy) != 1 || foundParent.OpenBlockedBy[0] != openBlocker.ID {
		t.Fatalf("compact blockers = all:%v open:%v, want open:[%s]", foundParent.BlockedBy, foundParent.OpenBlockedBy, openBlocker.ID)
	}

	// 2. PerStatusLimit=10 for Board view caps done column at 10 while keeping HasMore=true.
	boardPage, err := st.ListCardsPage(CardFilter{
		ProjectID:       proj.ID,
		ExcludeOutcomes: true,
		PerStatusLimit:  10,
		Compact:         true,
	})
	if err != nil {
		t.Fatalf("ListCardsPage PerStatusLimit: %v", err)
	}
	doneReturned := 0
	for _, c := range boardPage.Cards {
		if c.Status == StatusDone {
			doneReturned++
		}
	}
	if doneReturned != 10 || !boardPage.Pagination.HasMore {
		t.Fatalf("per_status_limit doneReturned=%d hasMore=%v, want 10 / true", doneReturned, boardPage.Pagination.HasMore)
	}

	// 3. GetOverview returns exact counts and capped compact spotlight cards.
	counts, spotlight, err := st.GetOverview(4)
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	if counts.TotalProjects != 2 || counts.TotalCards != 55 {
		t.Fatalf("overview counts = %+v, want projects=2 cards=55", counts)
	}
	// Active = backlog(0) + todo(2) + in_progress(5) + review(0) = 7; Attention = blocked(1) + failed(2) = 3.
	if counts.ActiveCards != 7 || counts.AttentionCards != 3 {
		t.Fatalf("overview active=%d attention=%d, want 7 / 3", counts.ActiveCards, counts.AttentionCards)
	}
	if len(spotlight) != 4 {
		t.Fatalf("overview spotlight len = %d, want 4", len(spotlight))
	}
	// First spotlight card must be urgent priority (failed urgent tasks come before high in_progress/blocked).
	if spotlight[0].Priority != PriorityUrgent {
		t.Fatalf("expected urgent card first in spotlight, got %+v", spotlight[0])
	}
}
