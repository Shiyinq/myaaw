package kanban

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"myaaw/internal/agent/tools"
	kstore "myaaw/internal/kanban"
	"myaaw/internal/teams"
)

func TestKanbanToolRegisteredAndAutoCapturesContext(t *testing.T) {
	// Verify built-in registration (which also guarantees mcpbridge exposure).
	found := false
	for _, nf := range tools.GetFactories() {
		if nf.Name == "kanban" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected built-in tool 'kanban' to be registered")
	}

	dbPath := filepath.Join(t.TempDir(), "controlplane.db")
	setupStore, err := kstore.OpenAt(dbPath)
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	setupStore.Teams().SetAgentExistsValidator(func(name string) bool {
		return name == "main" || name == "lead" || name == "be"
	})
	setupStore.SetWorkingDirValidator(func(_, dir string) (string, error) { return dir, nil })
	_, _ = setupStore.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "user", Child: "main"})
	_, _ = setupStore.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "main", Child: "lead"})
	_, _ = setupStore.Teams().CreateEdge(teams.CreateEdgeInput{Parent: "lead", Child: "be"})
	_ = setupStore.Close()

	activeCaller := "main"
	tool := &KanbanTool{
		openStore: func() (*kstore.Store, error) {
			st, err := kstore.OpenAt(dbPath)
			if err != nil {
				return nil, err
			}
			st.SetWorkingDirValidator(func(_, dir string) (string, error) { return dir, nil })
			return st, nil
		},
		callerFn: func() string { return activeCaller },
	}

	// 1. Main creates card from DM chat -> auto-captures origin_chat & working_dir!
	dmCtx := &tools.ToolsContext{
		UserID:         "77",
		Channel:        "api",
		ConversationID: "conv-dm-77",
		WorkingDir:     "/tmp/demo",
	}
	out := tool.CallTool(`{"action":"create_card","title":"Fix auth","assignee":"lead","criteria":"Tests pass"}`, dmCtx)
	if strings.HasPrefix(out, "Error") {
		t.Fatalf("create_card failed: %s", out)
	}
	var created struct {
		OK        bool   `json:"ok"`
		CardID    string `json:"card_id"`
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal([]byte(out), &created); err != nil || !created.OK {
		t.Fatalf("unexpected create_card output: %s", out)
	}

	// 2. Main tries to assign directly to be -> denied by Team Delegation Map!
	denied := tool.CallTool(`{"action":"create_card","title":"Skip lead","assignee":"be"}`, dmCtx)
	if !strings.HasPrefix(denied, "Error:") || !strings.Contains(denied, "allowed direct reports: lead") {
		t.Fatalf("expected delegation denial listing lead, got: %s", denied)
	}

	// 3. Lead running inside scope kanban:<project_id>:1 creates subtask without passing project_id or parent_id!
	activeCaller = "lead"
	kanbanCtx := &tools.ToolsContext{
		Scope: kstore.CardScope(created.ProjectID, 1),
	}
	subOut := tool.CallTool(`{"action":"create_card","title":"BE fix","assignee":"be"}`, kanbanCtx)
	if strings.HasPrefix(subOut, "Error") {
		t.Fatalf("subtask create_card failed: %s", subOut)
	}
	var sub struct {
		CardID    string `json:"card_id"`
		ProjectID string `json:"project_id"`
		ParentID  string `json:"parent_id"`
	}
	_ = json.Unmarshal([]byte(subOut), &sub)
	if sub.ProjectID != created.ProjectID || sub.ParentID != "#1" {
		t.Fatalf("expected auto-inherited project_id & parent_id=#1, got %+v", sub)
	}

	// 4. BE submits result -> moves to review; Lead approves -> done!
	activeCaller = "be"
	resOut := tool.CallTool(`{"action":"submit_result","card_id":"#2","status":"done","result_summary":"Fixed it"}`, nil)
	if !strings.Contains(resOut, `"status":"review"`) {
		t.Fatalf("expected review status on submit_result, got: %s", resOut)
	}
	activeCaller = "lead"
	appOut := tool.CallTool(`{"action":"review_card","card_id":"#2","decision":"approve"}`, nil)
	if !strings.Contains(appOut, `"status":"done"`) {
		t.Fatalf("expected done status after approve, got: %s", appOut)
	}

	// 5. Priority setting/filtering + get_card exposes full status_history & created_at.
	urgentOut := tool.CallTool(`{"action":"create_card","title":"Hotfix","assignee":"be","priority":"urgent"}`, kanbanCtx)
	if !strings.Contains(urgentOut, `"priority":"urgent"`) || !strings.Contains(urgentOut, `"created_at":"`) {
		t.Fatalf("expected priority=urgent and created_at on create_card, got: %s", urgentOut)
	}
	listUrgent := tool.CallTool(`{"action":"list_cards","priority":"urgent"}`, nil)
	if !strings.Contains(listUrgent, `"title":"Hotfix"`) || !strings.Contains(listUrgent, `"created_at":"`) {
		t.Fatalf("expected list_cards(priority=urgent) to include Hotfix & created_at, got: %s", listUrgent)
	}
	detailOut := tool.CallTool(`{"action":"get_card","card_id":"#2"}`, nil)
	var detail struct {
		Card struct {
			Priority  string `json:"priority"`
			CreatedAt string `json:"created_at"`
		} `json:"card"`
		StatusHistory []struct {
			FromStatus string `json:"from_status"`
			ToStatus   string `json:"to_status"`
			Actor      string `json:"actor"`
			Note       string `json:"note"`
			CreatedAt  string `json:"created_at"`
		} `json:"status_history"`
	}
	if err := json.Unmarshal([]byte(detailOut), &detail); err != nil {
		t.Fatalf("unmarshal get_card detail: %v (%s)", err, detailOut)
	}
	if detail.Card.Priority != "medium" || detail.Card.CreatedAt == "" {
		t.Fatalf("expected default priority=medium and created_at on #2, got: %+v", detail.Card)
	}
	if len(detail.StatusHistory) < 3 {
		t.Fatalf("expected >=3 status_history entries (created, review, done), got %d: %+v", len(detail.StatusHistory), detail.StatusHistory)
	}
	last := detail.StatusHistory[len(detail.StatusHistory)-1]
	if last.FromStatus != "review" || last.ToStatus != "done" || last.Actor != "lead" || last.CreatedAt == "" {
		t.Fatalf("unexpected final status_history entry: %+v", last)
	}
}
