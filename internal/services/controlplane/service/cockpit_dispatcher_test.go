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
