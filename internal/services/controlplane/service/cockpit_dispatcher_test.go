package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"myaaw/internal/kanban"
	"myaaw/internal/teams"
)

type fakeAgentDir struct {
	mu     sync.Mutex
	agents map[string]AgentInfo
}

func (f *fakeAgentDir) Get(name string) (AgentInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	info, ok := f.agents[name]
	if !ok {
		return AgentInfo{}, ErrAgentNotFound
	}
	return info, nil
}

func (f *fakeAgentDir) BaseURL(name string) (string, int, error) {
	info, err := f.Get(name)
	if err != nil {
		return "", 0, err
	}
	return info.BaseURL, info.Port, nil
}

func TestKanbanDispatcherParallelExecutionAndOriginDelivery(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "controlplane.db")
	cpdb, err := OpenControlPlaneDBAt(dbPath)
	if err != nil {
		t.Fatalf("OpenControlPlaneDBAt: %v", err)
	}
	t.Cleanup(func() { _ = cpdb.Close() })

	tStore := teams.NewStore(cpdb.DB())
	tStore.SetAgentExistsValidator(func(string) bool { return true })
	kStore := kanban.NewStore(cpdb.DB(), tStore)
	kStore.SetWorkingDirValidator(func(_, dir string) (string, error) { return dir, nil })

	_, _ = tStore.CreateEdge(teams.CreateEdgeInput{Parent: "user", Child: "main"})
	_, _ = tStore.CreateEdge(teams.CreateEdgeInput{Parent: "main", Child: "be"})
	_, _ = tStore.CreateEdge(teams.CreateEdgeInput{Parent: "main", Child: "fe"})

	// Track concurrent execution across be & fe to prove true parallelism.
	var (
		activeWorkers  atomic.Int32
		maxConcurrency atomic.Int32
		heartbeatMu    sync.Mutex
		heartbeatReqs  []map[string]any
		scopesMu       sync.Mutex
		seenScopes     []string
	)

	makeAgentServer := func(agentName string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/chat/stream":
				var body kanbanChatStreamRequest
				_ = json.NewDecoder(r.Body).Decode(&body)
				scopesMu.Lock()
				seenScopes = append(seenScopes, body.Scope)
				scopesMu.Unlock()

				cur := activeWorkers.Add(1)
				for {
					prev := maxConcurrency.Load()
					if cur <= prev || maxConcurrency.CompareAndSwap(prev, cur) {
						break
					}
				}
				time.Sleep(120 * time.Millisecond)
				activeWorkers.Add(-1)

				// Simulate agent calling kanban(submit_result) before finishing turn.
				if _, seq, ok := kanban.ParseCardScope(body.Scope); ok {
					_, _ = kStore.SubmitResult(agentName, seq, kanban.SubmitResultInput{
						Status:        kanban.StatusDone,
						ResultSummary: "Completed by " + agentName,
					})
				}

				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintf(w, "event: conversation\ndata: {\"conversation_id\":\"conv-%s\"}\n\n", agentName)
				fmt.Fprintf(w, "event: done\ndata: {\"ok\":true,\"text\":\"done\",\"conversation_id\":\"conv-%s\"}\n\n", agentName)

			case "/heartbeat":
				var hb map[string]any
				_ = json.NewDecoder(r.Body).Decode(&hb)
				heartbeatMu.Lock()
				heartbeatReqs = append(heartbeatReqs, hb)
				heartbeatMu.Unlock()
				w.WriteHeader(http.StatusOK)
			}
		}))
	}

	srvMain := makeAgentServer("main")
	defer srvMain.Close()
	srvBE := makeAgentServer("be")
	defer srvBE.Close()
	srvFE := makeAgentServer("fe")
	defer srvFE.Close()

	dir := &fakeAgentDir{
		agents: map[string]AgentInfo{
			"main": {Name: "main", Running: true, BaseURL: srvMain.URL},
			"be":   {Name: "be", Running: true, BaseURL: srvBE.URL},
			"fe":   {Name: "fe", Running: true, BaseURL: srvFE.URL},
		},
	}

	svc := NewCockpitServiceWithStores(tStore, kStore, dir, func() int { return 99 }, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.startDispatcherWithIntervals(ctx, 25*time.Millisecond, 500*time.Millisecond)

	// Create two top-level cards assigned to be & fe (origin_chat points to main).
	cBE, err := kStore.CreateCard("main", kanban.CreateCardInput{
		Title:    "BE task",
		Assignee: "be",
		OriginChat: &kanban.OriginChatRef{
			Agent:          "main",
			Channel:        "api",
			ConversationID: "conv-user-dm",
			UserID:         99,
		},
	})
	if err != nil {
		t.Fatalf("CreateCard be: %v", err)
	}
	cFE, err := kStore.CreateCard("main", kanban.CreateCardInput{
		Title:    "FE task",
		Assignee: "fe",
		OriginChat: &kanban.OriginChatRef{
			Agent:          "main",
			Channel:        "api",
			ConversationID: "conv-user-dm",
			UserID:         99,
		},
	})
	if err != nil {
		t.Fatalf("CreateCard fe: %v", err)
	}
	svc.Wake()

	// Wait for both cards to reach review and main to receive origin_report heartbeats.
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		b, _ := kStore.GetCard(cBE.Seq)
		f, _ := kStore.GetCard(cFE.Seq)
		heartbeatMu.Lock()
		hbCount := len(heartbeatReqs)
		heartbeatMu.Unlock()
		if b.Status == kanban.StatusReview && f.Status == kanban.StatusReview && hbCount >= 2 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}

	if maxConcurrency.Load() < 2 {
		t.Fatalf("expected be and fe to execute in parallel (maxConcurrency >= 2), got %d", maxConcurrency.Load())
	}

	// Verify scopes carried project_id + card_seq.
	scopesMu.Lock()
	expectedBEScope := kanban.CardScope(cBE.ProjectID, cBE.Seq)
	expectedFEScope := kanban.CardScope(cFE.ProjectID, cFE.Seq)
	foundBE, foundFE := false, false
	for _, sc := range seenScopes {
		if sc == expectedBEScope {
			foundBE = true
		}
		if sc == expectedFEScope {
			foundFE = true
		}
	}
	scopesMu.Unlock()
	if !foundBE || !foundFE {
		t.Fatalf("expected kanban:<project_id>:<seq> scopes, saw %v", seenScopes)
	}

	// Verify origin_report delivered to main's /heartbeat targeting conv-user-dm with trigger=kanban.
	heartbeatMu.Lock()
	defer heartbeatMu.Unlock()
	if len(heartbeatReqs) < 2 {
		t.Fatalf("expected at least 2 origin_report heartbeats, got %d", len(heartbeatReqs))
	}
	for _, hb := range heartbeatReqs {
		if hb["session_id"] != "conv-user-dm" || hb["trigger"] != "kanban" {
			t.Fatalf("unexpected origin heartbeat payload: %+v", hb)
		}
	}
}

func TestKanbanDispatcherNudgeFallbackAndOfflineState(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "controlplane.db")
	cpdb, err := OpenControlPlaneDBAt(dbPath)
	if err != nil {
		t.Fatalf("OpenControlPlaneDBAt: %v", err)
	}
	t.Cleanup(func() { _ = cpdb.Close() })

	tStore := teams.NewStore(cpdb.DB())
	kStore := kanban.NewStore(cpdb.DB(), tStore)

	var callCount atomic.Int32
	forgetful := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: conversation\ndata: {\"conversation_id\":\"conv-forgetful\"}\n\n")
		fmt.Fprint(w, "event: done\ndata: {\"ok\":true,\"text\":\"I forgot to call submit_result\",\"conversation_id\":\"conv-forgetful\"}\n\n")
	}))
	defer forgetful.Close()

	dir := &fakeAgentDir{
		agents: map[string]AgentInfo{
			"lazy":    {Name: "lazy", Running: true, BaseURL: forgetful.URL},
			"offline": {Name: "offline", Running: false},
		},
	}

	svc := NewCockpitServiceWithStores(tStore, kStore, dir, func() int { return 1 }, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.startDispatcherWithIntervals(ctx, 25*time.Millisecond, 500*time.Millisecond)

	cLazy, err := svc.CreateCard("", kanban.CreateCardInput{Title: "Lazy task", Assignee: "lazy"})
	if err != nil {
		t.Fatalf("CreateCard lazy: %v", err)
	}
	cOff, err := svc.CreateCard("", kanban.CreateCardInput{Title: "Offline task", Assignee: "offline"})
	if err != nil {
		t.Fatalf("CreateCard offline: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		reloaded, _ := kStore.GetCard(cLazy.Seq)
		offState := svc.cardRunState(cOff.Seq)
		if reloaded.Status == kanban.StatusBlocked && offState.WaitingOffline {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}

	if callCount.Load() != 2 {
		t.Fatalf("expected 1 initial turn + 1 nudge = 2 calls, got %d", callCount.Load())
	}
	reloaded, _ := kStore.GetCard(cLazy.Seq)
	if reloaded.Status != kanban.StatusBlocked || !strings.Contains(reloaded.ResultSummary, "I forgot to call submit_result") {
		t.Fatalf("expected fallback blocked with captured summary, got %+v", reloaded)
	}
	if !svc.cardRunState(cOff.Seq).WaitingOffline {
		t.Fatal("expected offline card to expose WaitingOffline=true")
	}
}

func TestEffectiveCardWorkingDirRespectsExplicitAndFallsBackToShared(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)

	explicit := kanban.Card{ProjectID: "proj-a", WorkingDir: "/tmp/custom-repo"}
	if got := effectiveCardWorkingDir(explicit); got != "/tmp/custom-repo" {
		t.Fatalf("explicit working_dir should not be overwritten, got %q", got)
	}

	fallback := kanban.Card{ProjectID: "proj-b", WorkingDir: ""}
	got := effectiveCardWorkingDir(fallback)
	wantSuffix := filepath.Join(".myaaw", "shared", "kanban", "proj-b")
	if !strings.HasSuffix(got, wantSuffix) {
		t.Fatalf("fallback working_dir = %q, want suffix %q", got, wantSuffix)
	}
}

func TestKanbanDispatcherParallelPerAgentPromptContextAndErrorState(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "controlplane.db")
	cpdb, err := OpenControlPlaneDBAt(dbPath)
	if err != nil {
		t.Fatalf("OpenControlPlaneDBAt: %v", err)
	}
	t.Cleanup(func() { _ = cpdb.Close() })

	tStore := teams.NewStore(cpdb.DB())
	kStore := kanban.NewStore(cpdb.DB(), tStore)

	// Gate so we can prove TWO cards execute simultaneously on the SAME agent "coder".
	var (
		inflight    atomic.Int32
		maxInflight atomic.Int32
		bothStarted = make(chan struct{})
		releaseBoth = make(chan struct{})
		onceBoth    sync.Once
		promptMu    sync.Mutex
		prompts     []string
	)

	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body kanbanChatStreamRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		promptMu.Lock()
		prompts = append(prompts, body.Text)
		promptMu.Unlock()

		cur := inflight.Add(1)
		for {
			prev := maxInflight.Load()
			if cur <= prev || maxInflight.CompareAndSwap(prev, cur) {
				break
			}
		}
		if cur >= 2 {
			onceBoth.Do(func() { close(bothStarted) })
		}

		// Emit conversation immediately so live ConversationID persistence is verified too.
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		convID := "conv-" + body.RequestID
		fmt.Fprintf(w, "event: conversation\ndata: {\"conversation_id\":%q}\n\n", convID)
		if flusher != nil {
			flusher.Flush()
		}

		<-releaseBoth
		inflight.Add(-1)

		_, seq, ok := kanban.ParseCardScope(body.Scope)
		if ok {
			_, _ = kStore.SubmitResult("coder", seq, kanban.SubmitResultInput{
				Status:        kanban.StatusDone,
				ResultSummary: "parallel ok",
			})
		}
		fmt.Fprintf(w, "event: done\ndata: {\"ok\":true,\"text\":\"done\",\"conversation_id\":%q}\n\n", convID)
	}))
	defer worker.Close()

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream rate limited", http.StatusTooManyRequests)
	}))
	defer failing.Close()

	dir := &fakeAgentDir{
		agents: map[string]AgentInfo{
			"coder": {Name: "coder", Running: true, BaseURL: worker.URL},
			"flaky": {Name: "flaky", Running: true, BaseURL: failing.URL},
		},
	}

	svc := NewCockpitServiceWithStores(tStore, kStore, dir, func() int { return 1 }, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.startDispatcherWithIntervals(ctx, 25*time.Millisecond, 500*time.Millisecond)

	c1, err := svc.CreateCard("", kanban.CreateCardInput{Title: "Parallel card 1", Assignee: "coder"})
	if err != nil {
		t.Fatalf("CreateCard c1: %v", err)
	}
	c2, err := svc.CreateCard("", kanban.CreateCardInput{Title: "Parallel card 2", Assignee: "coder"})
	if err != nil {
		t.Fatalf("CreateCard c2: %v", err)
	}
	cFlaky, err := svc.CreateCard("", kanban.CreateCardInput{Title: "Flaky card", Assignee: "flaky"})
	if err != nil {
		t.Fatalf("CreateCard flaky: %v", err)
	}

	select {
	case <-bothStarted:
	case <-time.After(3 * time.Second):
		close(releaseBoth)
		t.Fatalf("expected 2 cards on same agent to run in parallel, maxInflight=%d", maxInflight.Load())
	}

	// While both are still streaming, live ConversationID must already be populated on CardRunState.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st1 := svc.cardRunState(c1.Seq)
		st2 := svc.cardRunState(c2.Seq)
		if st1.ConversationID != "" && st2.ConversationID != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if svc.cardRunState(c1.Seq).ConversationID == "" || svc.cardRunState(c2.Seq).ConversationID == "" {
		close(releaseBoth)
		t.Fatalf("expected live ConversationID while running: st1=%+v st2=%+v", svc.cardRunState(c1.Seq), svc.cardRunState(c2.Seq))
	}

	close(releaseBoth)

	// Wait for flaky error/retry state to be preserved (not wiped by defer).
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st := svc.cardRunState(cFlaky.Seq)
		if st.LastError != "" && st.NextRetryAt != "" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	flakyState := svc.cardRunState(cFlaky.Seq)
	if !strings.Contains(flakyState.LastError, "429") || flakyState.NextRetryAt == "" || flakyState.RetryCount < 1 {
		t.Fatalf("expected preserved error & retry metadata on flaky card, got %+v", flakyState)
	}

	// Verify buildCardTriggerPrompt injects other active in_progress cards and parallelism instructions.
	other := []kanban.Card{{ID: "#99", Seq: 99, ProjectID: "proj-x", Title: "Refactor auth", WorkingDir: "/repo/a"}}
	rendered := buildCardTriggerPrompt(
		kanban.Trigger{TriggerType: kanban.TriggerAssigned, TargetActor: "coder"},
		kanban.CardDetail{Card: kanban.Card{ID: "#100", Seq: 100, ProjectID: "proj-x", Title: "Add OAuth", Status: kanban.StatusInProgress, Creator: "lead", Assignee: "coder"}},
		"/repo/a",
		other,
	)
	if !strings.Contains(rendered, "Other cards currently in_progress assigned to you") || !strings.Contains(rendered, "#99") || !strings.Contains(rendered, "Parallelism check:") {
		t.Fatalf("expected peer active cards & parallelism instruction in trigger prompt, got:\n%s", rendered)
	}
}

func TestIsTriggerStaleForTerminalQuestionsAndSupersededReviewReports(t *testing.T) {
	doneCard := kanban.Card{
		Seq:       13,
		ID:        "#13",
		Status:    kanban.StatusDone,
		Assignee:  "be",
		UpdatedAt: "2026-12-02T06:16:41Z",
	}

	preDoneQuestion := kanban.Trigger{
		TriggerType: kanban.TriggerQuestion,
		TargetActor: "be",
		CreatedAt:   "2026-12-02T06:04:40Z",
	}
	if !isTriggerStale(preDoneQuestion, doneCard) {
		t.Fatal("expected pre-completion question on a done card to be stale")
	}

	postDoneQuestion := kanban.Trigger{
		TriggerType: kanban.TriggerQuestion,
		TargetActor: "be",
		CreatedAt:   "2026-12-02T06:20:00Z",
	}
	if isTriggerStale(postDoneQuestion, doneCard) {
		t.Fatal("expected post-completion follow-up question to remain active")
	}

	oldReviewReport := kanban.Trigger{
		TriggerType: kanban.TriggerOriginReport,
		TargetActor: "lead",
		PayloadJSON: `{"status":"review"}`,
	}
	if !isTriggerStale(oldReviewReport, doneCard) {
		t.Fatal("expected review origin_report to be stale once card is done")
	}
}

func TestDynamicAgentConcurrencyCapAndLiveWake(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "controlplane.db")
	cpdb, err := OpenControlPlaneDBAt(dbPath)
	if err != nil {
		t.Fatalf("OpenControlPlaneDBAt: %v", err)
	}
	t.Cleanup(func() { _ = cpdb.Close() })

	tStore := teams.NewStore(cpdb.DB())
	tStore.SetAgentExistsValidator(func(string) bool { return true })
	kStore := kanban.NewStore(cpdb.DB(), tStore)
	svc := NewCockpitServiceWithStores(tStore, kStore, &fakeAgentDir{}, func() int { return 0 }, nil)

	// Cap "be" to 1 concurrent card.
	one := 1
	if _, err := svc.UpsertTeamNode("be", teams.NodePatch{MaxConcurrentCards: &one}); err != nil {
		t.Fatalf("UpsertTeamNode(be, 1): %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Acquire first slot immediately.
	release1, ok := svc.acquireAgentSlot(ctx, kanban.Trigger{
		ProjectID:   "proj-1",
		CardSeq:     1,
		TargetActor: "be",
		TriggerType: kanban.TriggerAssigned,
	})
	if !ok {
		t.Fatal("expected first slot acquisition to succeed")
	}
	defer release1()

	// Second card must block in Queued state while cap is 1.
	acquired2 := make(chan func(), 1)
	go func() {
		rel, got := svc.acquireAgentSlot(ctx, kanban.Trigger{
			ProjectID:   "proj-1",
			CardSeq:     2,
			TargetActor: "be",
			TriggerType: kanban.TriggerAssigned,
		})
		if got {
			acquired2 <- rel
		}
	}()

	// Wait briefly for Queued run state to be emitted.
	deadline := time.Now().Add(time.Second)
	queuedSeen := false
	for time.Now().Before(deadline) {
		svc.mu.Lock()
		st := svc.runStates[2]
		svc.mu.Unlock()
		if st.Queued && !st.Running && st.Agent == "be" {
			queuedSeen = true
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !queuedSeen {
		svc.mu.Lock()
		st := svc.runStates[2]
		svc.mu.Unlock()
		t.Fatalf("expected card #2 to surface Queued state while cap=1, got %+v", st)
	}

	// Raising "be" override to 2 must immediately wake card #2 without releasing card #1.
	two := 2
	if _, err := svc.UpsertTeamNode("be", teams.NodePatch{MaxConcurrentCards: &two}); err != nil {
		t.Fatalf("UpsertTeamNode(be, 2): %v", err)
	}

	select {
	case release2 := <-acquired2:
		release2()
	case <-time.After(2 * time.Second):
		t.Fatal("expected queued card #2 to wake immediately after raising per-agent limit to 2")
	}
}

func TestDrainExternalEventsEmitsAgentsAndTeamsUpdated(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "controlplane.db")
	cpdb, err := OpenControlPlaneDBAt(dbPath)
	if err != nil {
		t.Fatalf("OpenControlPlaneDBAt: %v", err)
	}
	t.Cleanup(func() { _ = cpdb.Close() })

	tStore := teams.NewStore(cpdb.DB())
	kStore := kanban.NewStore(cpdb.DB(), tStore)
	svc := NewCockpitServiceWithStores(tStore, kStore, &fakeAgentDir{}, func() int { return 0 }, nil)

	subCh, unsub := svc.SubscribeGlobal()
	defer unsub()

	lastSeq, err := kStore.LatestEventSeq()
	if err != nil {
		t.Fatalf("LatestEventSeq: %v", err)
	}

	if err := teams.EmitExternalEvent(cpdb.DB(), "agent.updated"); err != nil {
		t.Fatalf("EmitExternalEvent(agent.updated): %v", err)
	}
	if err := teams.EmitExternalEvent(cpdb.DB(), "team.updated"); err != nil {
		t.Fatalf("EmitExternalEvent(team.updated): %v", err)
	}

	nextSeq := svc.drainExternalEvents(lastSeq)
	if nextSeq <= lastSeq {
		t.Fatalf("expected nextSeq > lastSeq, got %d <= %d", nextSeq, lastSeq)
	}

	var seen []CockpitSSEEvent
	for len(seen) < 2 {
		select {
		case ev := <-subCh:
			seen = append(seen, ev)
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for SSE events, got %+v", seen)
		}
	}

	if seen[0].Name != "agents.updated" {
		t.Fatalf("first event name = %q, want agents.updated", seen[0].Name)
	}
	if data, ok := seen[0].Data.(map[string]any); !ok || data["kind"] != "agent.updated" {
		t.Fatalf("first event data = %#v, want kind=agent.updated", seen[0].Data)
	}
	if seen[1].Name != "teams.updated" {
		t.Fatalf("second event name = %q, want teams.updated", seen[1].Name)
	}
	if data, ok := seen[1].Data.(map[string]any); !ok || data["kind"] != "team.updated" {
		t.Fatalf("second event data = %#v, want kind=team.updated", seen[1].Data)
	}
}
