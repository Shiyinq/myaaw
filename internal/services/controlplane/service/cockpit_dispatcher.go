package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"myaaw/internal/agentdir"
	"myaaw/internal/kanban"
	"myaaw/internal/teams"

	"github.com/google/uuid"
)

const (
	cockpitDataVersionInterval = 500 * time.Millisecond
	cockpitSweepInterval       = 10 * time.Second
	cockpitTriggerLease        = 10 * time.Minute
	cockpitClaimBatchSize      = 50
)

// StartDispatcher launches the background Kanban Dispatcher inside Control
// Plane. It watches for both in-memory WebUI mutations (0ms) and cross-process
// SQLite writes from agent tools / mcp-bridge via O(1) PRAGMA data_version
// checks (500ms), fans out live SSE events, and executes ready card triggers
// concurrently (up to each agent's configured parallel limit, defaulting to
// teams.DefaultMaxConcurrentCards, serially per individual card).
func (s *CockpitService) StartDispatcher(ctx context.Context) {
	s.startDispatcherWithIntervals(ctx, cockpitDataVersionInterval, cockpitSweepInterval)
}

func (s *CockpitService) startDispatcherWithIntervals(ctx context.Context, watchInterval, sweepInterval time.Duration) {
	if watchInterval <= 0 {
		watchInterval = cockpitDataVersionInterval
	}
	if sweepInterval <= 0 {
		sweepInterval = cockpitSweepInterval
	}

	if err := s.kanban.ReclaimExpiredLeases(); err != nil {
		log.Printf("[cockpit] failed to reclaim expired leases: %v", err)
	}
	lastEventSeq, _ := s.kanban.LatestEventSeq()
	lastDataVersion, _ := s.kanban.DataVersion()

	go func() {
		watchTicker := time.NewTicker(watchInterval)
		sweepTicker := time.NewTicker(sweepInterval)
		defer watchTicker.Stop()
		defer sweepTicker.Stop()

		// Initial sweep on boot in case triggers were queued while control plane was down.
		s.drainTriggers(ctx)

		for {
			select {
			case <-ctx.Done():
				return
			case <-s.wakeCh:
				lastEventSeq = s.drainExternalEvents(lastEventSeq)
				s.drainTriggers(ctx)
			case <-watchTicker.C:
				v, err := s.kanban.DataVersion()
				if err != nil {
					continue
				}
				if v != lastDataVersion {
					lastDataVersion = v
					lastEventSeq = s.drainExternalEvents(lastEventSeq)
					s.drainTriggers(ctx)
				}
			case <-sweepTicker.C:
				_ = s.kanban.ReclaimExpiredLeases()
				lastEventSeq = s.drainExternalEvents(lastEventSeq)
				s.drainTriggers(ctx)
			}
		}
	}()
}

// drainExternalEvents reads any kanban_events written by agent/mcp-bridge
// processes since lastSeq and broadcasts them to global SSE subscribers.
func (s *CockpitService) drainExternalEvents(lastSeq int64) int64 {
	events, err := s.kanban.PollEventsSince(lastSeq, 100)
	if err != nil || len(events) == 0 {
		return lastSeq
	}
	for _, ev := range events {
		if ev.Seq > lastSeq {
			lastSeq = ev.Seq
		}
		if ev.Kind == "team.updated" {
			s.emitGlobal(CockpitSSEEvent{
				Name: "teams.updated",
				Data: map[string]any{"kind": ev.Kind},
			})
			continue
		}
		if ev.Kind == "agent.updated" {
			s.emitGlobal(CockpitSSEEvent{
				Name: "agents.updated",
				Data: map[string]any{"kind": ev.Kind},
			})
			continue
		}
		s.emitGlobal(CockpitSSEEvent{
			Name: "kanban.updated",
			Data: map[string]any{
				"kind":       ev.Kind,
				"project_id": ev.ProjectID,
				"card_id":    ev.CardID,
			},
		})
	}
	return lastSeq
}

func (s *CockpitService) drainTriggers(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	triggers, err := s.kanban.ClaimReadyTriggers(cockpitClaimBatchSize, cockpitTriggerLease)
	if err != nil || len(triggers) == 0 {
		return
	}
	for _, tr := range triggers {
		trigger := tr
		go s.executeTrigger(ctx, trigger)
	}
}

func (s *CockpitService) cardSlot(cardSeq int64) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cardLocks == nil {
		s.cardLocks = make(map[int64]chan struct{})
	}
	slot, ok := s.cardLocks[cardSeq]
	if !ok {
		slot = make(chan struct{}, 1)
		s.cardLocks[cardSeq] = slot
	}
	return slot
}

func (s *CockpitService) agentConcurrencyLimit(agentName string) int {
	if s.teams != nil {
		return s.teams.EffectiveMaxConcurrentCards(agentName)
	}
	return teams.DefaultMaxConcurrentCards
}

func (s *CockpitService) wakeAgentSlotWaitersLocked(agentName string) {
	waiters := s.agentSlotWaiters[agentName]
	for _, ch := range waiters {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *CockpitService) notifyAgentSlotChange(agentName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if agentName == "" {
		for name := range s.agentSlotWaiters {
			s.wakeAgentSlotWaitersLocked(name)
		}
		return
	}
	s.wakeAgentSlotWaitersLocked(agentName)
}

func (s *CockpitService) removeAgentSlotWaiterLocked(agentName string, target chan struct{}) {
	waiters := s.agentSlotWaiters[agentName]
	for i, ch := range waiters {
		if ch == target {
			waiters = append(waiters[:i], waiters[i+1:]...)
			break
		}
	}
	if len(waiters) == 0 {
		delete(s.agentSlotWaiters, agentName)
	} else {
		s.agentSlotWaiters[agentName] = waiters
	}
}

func (s *CockpitService) releaseAgentSlot(agentName string) {
	s.mu.Lock()
	if s.agentActive[agentName] > 0 {
		s.agentActive[agentName]--
	}
	if s.agentActive[agentName] == 0 {
		delete(s.agentActive, agentName)
	}
	s.wakeAgentSlotWaitersLocked(agentName)
	s.mu.Unlock()
}

func (s *CockpitService) acquireCardSlot(ctx context.Context, cardSeq int64) (func(), bool) {
	slot := s.cardSlot(cardSeq)
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, true
	case <-ctx.Done():
		return nil, false
	}
}

func (s *CockpitService) acquireAgentSlot(ctx context.Context, tr kanban.Trigger) (func(), bool) {
	agent := tr.TargetActor
	queuedEmitted := false

	for {
		limit := s.agentConcurrencyLimit(agent)
		s.mu.Lock()
		if s.agentActive == nil {
			s.agentActive = make(map[string]int)
		}
		if s.agentActive[agent] < limit {
			s.agentActive[agent]++
			s.mu.Unlock()
			var once sync.Once
			return func() {
				once.Do(func() { s.releaseAgentSlot(agent) })
			}, true
		}
		if s.agentSlotWaiters == nil {
			s.agentSlotWaiters = make(map[string][]chan struct{})
		}
		ch := make(chan struct{}, 1)
		s.agentSlotWaiters[agent] = append(s.agentSlotWaiters[agent], ch)
		s.mu.Unlock()

		// Surface Queued state once while waiting behind the agent's parallel cap.
		if !queuedEmitted {
			queuedEmitted = true
			s.setCardRunState(tr.ProjectID, tr.CardSeq, CardRunState{
				Running:     false,
				Queued:      true,
				Agent:       agent,
				TriggerType: tr.TriggerType,
			})
		}

		select {
		case <-ch:
			s.mu.Lock()
			s.removeAgentSlotWaiterLocked(agent, ch)
			s.mu.Unlock()
		case <-ctx.Done():
			s.mu.Lock()
			s.removeAgentSlotWaiterLocked(agent, ch)
			s.mu.Unlock()
			s.setCardRunState(tr.ProjectID, tr.CardSeq, CardRunState{Running: false})
			return nil, false
		}
	}
}

func (s *CockpitService) beginInFlightTrigger(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inFlightTriggers == nil {
		s.inFlightTriggers = make(map[int64]struct{})
	}
	if _, exists := s.inFlightTriggers[id]; exists {
		return false
	}
	s.inFlightTriggers[id] = struct{}{}
	return true
}

func (s *CockpitService) endInFlightTrigger(id int64) {
	s.mu.Lock()
	delete(s.inFlightTriggers, id)
	s.mu.Unlock()
}

func (s *CockpitService) startTriggerLeaseHeartbeat(ctx context.Context, triggerID int64) func() {
	interval := cockpitTriggerLease / 3
	if interval < time.Second {
		interval = time.Second
	}
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = s.kanban.RenewTriggerLease(triggerID, cockpitTriggerLease)
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(done) })
	}
}

func (s *CockpitService) executeTrigger(ctx context.Context, tr kanban.Trigger) {
	if !s.beginInFlightTrigger(tr.ID) {
		return
	}
	defer s.endInFlightTrigger(tr.ID)

	stopHeartbeat := s.startTriggerLeaseHeartbeat(ctx, tr.ID)
	defer stopHeartbeat()

	releaseCard, ok := s.acquireCardSlot(ctx, tr.CardSeq)
	if !ok {
		_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusPending, "context cancelled before start", nowRFC3339())
		return
	}
	defer releaseCard()

	releaseAgent, ok := s.acquireAgentSlot(ctx, tr)
	if !ok {
		_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusPending, "context cancelled before start", nowRFC3339())
		return
	}
	defer releaseAgent()

	// Re-verify the trigger is still leased/running in SQLite after waiting in
	// per-card or per-agent queues (it may have been marked stale or done).
	if status, err := s.kanban.GetTriggerStatus(tr.ID); err == nil && status != kanban.TriggerStatusRunning {
		return
	}

	detail, err := s.kanban.GetCardDetail(tr.CardSeq)
	if err != nil {
		_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusStale, "card not found", nowRFC3339())
		return
	}
	card := detail.Card

	// Stale check before calling any LLM.
	if isTriggerStale(tr, card) {
		_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusStale, "card state superseded", nowRFC3339())
		return
	}

	// Check agent reachability (do not auto-start stopped daemons silently).
	if s.agents == nil {
		_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusFailed, "agent directory unavailable", nowRFC3339())
		return
	}
	info, getErr := s.agents.Get(tr.TargetActor)
	if getErr != nil || !info.Running || strings.TrimSpace(info.BaseURL) == "" {
		nextAt := time.Now().UTC().Add(offlineBackoff(tr.Attempts)).Format(time.RFC3339)
		s.setCardRunState(card.ProjectID, card.Seq, CardRunState{
			Running:        false,
			Agent:          tr.TargetActor,
			TriggerType:    tr.TriggerType,
			WaitingOffline: true,
			RetryCount:     tr.Attempts,
			MaxRetries:     tr.MaxAttempts,
			NextRetryAt:    nextAt,
			LastError:      fmt.Sprintf("agent %q is offline", tr.TargetActor),
		})
		_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusPending, fmt.Sprintf("agent %q is offline", tr.TargetActor), nextAt)
		return
	}

	// Origin chat report uses POST /heartbeat so the summary lands directly in
	// the user's original DM / Telegram / Discord / CLI conversation.
	if tr.TriggerType == kanban.TriggerOriginReport && card.OriginChat != nil && card.OriginChat.Agent != "" {
		s.runOriginReportTrigger(ctx, tr, detail, info.BaseURL)
		return
	}

	// Standard isolated Kanban execution via POST /api/chat/stream.
	s.runIsolatedCardTrigger(ctx, tr, detail, info.BaseURL)
}

func (s *CockpitService) runOriginReportTrigger(ctx context.Context, tr kanban.Trigger, detail kanban.CardDetail, baseURL string) {
	card := detail.Card
	origin := card.OriginChat

	s.setCardRunState(card.ProjectID, card.Seq, CardRunState{
		Running:        true,
		Agent:          tr.TargetActor,
		ConversationID: origin.ConversationID,
		TriggerType:    tr.TriggerType,
	})
	keepState := false
	defer func() {
		if !keepState {
			s.setCardRunState(card.ProjectID, card.Seq, CardRunState{Running: false})
		}
	}()

	prompt := buildOriginReportPrompt(detail)
	reqBody := map[string]any{
		"prompt":     prompt,
		"channel":    origin.Channel,
		"to":         origin.To,
		"thread_id":  origin.TopicID,
		"session_id": origin.ConversationID,
		"chat_type":  origin.ChatType,
		"trigger":    "kanban",
	}
	if reqBody["channel"] == "" {
		reqBody["channel"] = "api"
	}

	raw, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/heartbeat", bytes.NewReader(raw))
	if err != nil {
		keepState = true
		s.failOrRetryTrigger(tr, card, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		keepState = true
		s.failOrRetryTrigger(tr, card, err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		keepState = true
		s.failOrRetryTrigger(tr, card, fmt.Errorf("heartbeat HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
		return
	}

	_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusDone, "", nowRFC3339())
}

func (s *CockpitService) otherInProgressCardsForAgent(agentName string, excludeSeq int64) []kanban.Card {
	if s.kanban == nil || strings.TrimSpace(agentName) == "" {
		return nil
	}
	cards, err := s.kanban.ListCards(kanban.CardFilter{
		Assignee: agentName,
		Status:   kanban.StatusInProgress,
		Limit:    20,
	})
	if err != nil || len(cards) == 0 {
		return nil
	}
	out := make([]kanban.Card, 0, len(cards))
	for _, c := range cards {
		if c.Seq == excludeSeq {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (s *CockpitService) runIsolatedCardTrigger(ctx context.Context, tr kanban.Trigger, detail kanban.CardDetail, baseURL string) {
	card := detail.Card

	// Capture peer in_progress cards assigned to this same agent BEFORE marking
	// the current card in_progress so the agent knows what else it is running.
	otherActive := s.otherInProgressCardsForAgent(tr.TargetActor, card.Seq)

	// Transition todo -> in_progress automatically for work triggers.
	if tr.TriggerType == kanban.TriggerAssigned || tr.TriggerType == kanban.TriggerRevisionRequested || tr.TriggerType == kanban.TriggerUnblocked {
		if updated, err := s.kanban.MarkCardInProgress(card.Seq, "", ""); err == nil {
			card = updated
			detail.Card = updated
		}
	}

	requestID := uuid.NewString()
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	convID := ""
	saveConv := tr.TriggerType != kanban.TriggerQuestion
	if card.ExecutionAgent == tr.TargetActor && card.ExecutionConvID != "" && saveConv {
		convID = card.ExecutionConvID
	}

	s.mu.Lock()
	s.activeRuns[card.Seq] = &activeCardRun{
		projectID: card.ProjectID,
		cardSeq:   card.Seq,
		agent:     tr.TargetActor,
		requestID: requestID,
		cancel:    cancel,
	}
	s.mu.Unlock()
	keepState := false
	defer func() {
		s.mu.Lock()
		if cur, ok := s.activeRuns[card.Seq]; ok && cur.requestID == requestID {
			delete(s.activeRuns, card.Seq)
		}
		s.mu.Unlock()
		if !keepState {
			s.setCardRunState(card.ProjectID, card.Seq, CardRunState{Running: false})
		}
	}()

	s.setCardRunState(card.ProjectID, card.Seq, CardRunState{
		Running:        true,
		Agent:          tr.TargetActor,
		ConversationID: convID,
		TriggerType:    tr.TriggerType,
		RequestID:      requestID,
	})

	effectiveWD := effectiveCardWorkingDir(card)
	prompt := buildCardTriggerPrompt(tr, detail, effectiveWD, otherActive)
	res, err := s.streamKanbanTurn(runCtx, card, effectiveWD, tr.TargetActor, baseURL, requestID, convID, prompt, saveConv)
	if err != nil {
		if errors.Is(err, errAgentConversationNotFound) && convID != "" {
			// Stale conversation ID on agent: retry cleanly with a fresh session.
			res, err = s.streamKanbanTurn(runCtx, card, effectiveWD, tr.TargetActor, baseURL, requestID, "", prompt, saveConv)
		}
	}
	if err != nil {
		if runCtx.Err() != nil {
			_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusCancelled, "stopped", nowRFC3339())
			return
		}
		keepState = true
		s.failOrRetryTrigger(tr, card, err)
		return
	}

	if res.ConversationID != "" && saveConv {
		_ = s.kanban.SaveExecutionConversation(card.Seq, tr.TargetActor, res.ConversationID)
	}

	// 1x Nudge guardrail: if an execution turn ended cleanly without calling
	// kanban(submit_result) and without creating active subtasks, nudge once.
	if !res.Stopped && (tr.TriggerType == kanban.TriggerAssigned || tr.TriggerType == kanban.TriggerRevisionRequested || tr.TriggerType == kanban.TriggerUnblocked) {
		latest, reloadErr := s.kanban.GetCard(card.Seq)
		if reloadErr == nil && latest.Status == kanban.StatusInProgress {
			hasSubtasks, _ := s.kanban.HasActiveSubtasks(card.Seq)
			if !hasSubtasks {
				nudgeReqID := uuid.NewString()
				nudgePrompt := fmt.Sprintf(
					"You completed your turn for card %s without updating its Kanban status. "+
						"Call the `kanban` tool now: use `action=\"submit_result\"` with `card_id=\"%s\"`, `status=\"done\"` (or `\"failed\"`), and a concise `result_summary` (or call `move_status` to `blocked` if you cannot proceed).",
					card.ID, card.ID,
				)
				nudgeRes, nudgeErr := s.streamKanbanTurn(runCtx, card, effectiveWD, tr.TargetActor, baseURL, nudgeReqID, res.ConversationID, nudgePrompt, saveConv)
				if nudgeErr == nil && strings.TrimSpace(nudgeRes.Text) != "" {
					res.Text = nudgeRes.Text
				}
				afterNudge, afterErr := s.kanban.GetCard(card.Seq)
				if afterErr == nil && afterNudge.Status == kanban.StatusInProgress {
					stillActiveSubs, _ := s.kanban.HasActiveSubtasks(card.Seq)
					if !stillActiveSubs {
						if _, err := s.kanban.MarkNeedsAttention(card.Seq, res.Text, "Agent finished without calling kanban submit_result — review needed."); err == nil {
							s.Wake()
						}
					}
				}
			}
		}
	}

	_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusDone, "", nowRFC3339())
}

type kanbanTurnResult struct {
	Text           string
	ConversationID string
	Stopped        bool
}

type kanbanChatStreamRequest struct {
	UserID         int    `json:"user_id"`
	Text           string `json:"text"`
	RequestID      string `json:"request_id"`
	ConversationID string `json:"conversation_id,omitempty"`
	WorkingDir     string `json:"working_dir,omitempty"`
	Scope          string `json:"scope"`
	TriggerType    string `json:"trigger_type"`
}

// effectiveCardWorkingDir returns the explicit working directory configured on
// the card/project when set, or lazily provisions ~/.myaaw/shared/kanban/<project_id>
// as a shared cross-agent project directory when none was configured. It never
// replaces an agent's own home/workspace.
func effectiveCardWorkingDir(card kanban.Card) string {
	if wd := strings.TrimSpace(card.WorkingDir); wd != "" {
		return wd
	}
	if shared, err := agentdir.EnsureKanbanProjectSharedDir(card.ProjectID); err == nil {
		return shared
	}
	return ""
}

func (s *CockpitService) streamKanbanTurn(
	ctx context.Context,
	card kanban.Card,
	workingDir, agentName, baseURL, requestID, conversationID, prompt string,
	saveConv bool,
) (kanbanTurnResult, error) {
	var result kanbanTurnResult

	userID := 0
	if s.ownerID != nil {
		userID = s.ownerID()
	}

	payload, err := json.Marshal(kanbanChatStreamRequest{
		UserID:         userID,
		Text:           prompt,
		RequestID:      requestID,
		ConversationID: conversationID,
		WorkingDir:     strings.TrimSpace(workingDir),
		Scope:          kanban.CardScope(card.ProjectID, card.Seq),
		TriggerType:    "kanban",
	})
	if err != nil {
		return result, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/chat/stream", bytes.NewReader(payload))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound && conversationID != "" {
		_, _ = io.Copy(io.Discard, resp.Body)
		return result, errAgentConversationNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return result, fmt.Errorf("agent returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var (
		streamedText strings.Builder
		finalText    string
		streamErr    error
	)

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var (
		eventName string
		dataLines []string
	)
	flush := func() {
		if len(dataLines) == 0 {
			eventName = ""
			return
		}
		raw := strings.TrimSpace(strings.Join(dataLines, "\n"))
		name := eventName
		eventName = ""
		dataLines = nil
		if raw == "" {
			return
		}
		switch name {
		case "conversation":
			var ev struct {
				ConversationID string `json:"conversation_id"`
			}
			if json.Unmarshal([]byte(raw), &ev) == nil && ev.ConversationID != "" {
				result.ConversationID = ev.ConversationID
				if saveConv {
					_ = s.kanban.SaveExecutionConversation(card.Seq, agentName, ev.ConversationID)
				}
				s.setCardConversationID(card.ProjectID, card.Seq, ev.ConversationID)
			}
		case "chunk":
			var ev struct {
				Text string `json:"text"`
			}
			if json.Unmarshal([]byte(raw), &ev) == nil && ev.Text != "" {
				streamedText.WriteString(ev.Text)
			}
		case "approval_required":
			var ev struct {
				ApprovalID  string `json:"approval_id"`
				ToolName    string `json:"tool_name"`
				Action      string `json:"action"`
				ArgsSummary string `json:"args_summary"`
				Args        string `json:"args"`
				SubAgent    string `json:"subagent"`
			}
			if json.Unmarshal([]byte(raw), &ev) == nil && ev.ApprovalID != "" {
				s.upsertCardApproval(card.ProjectID, card.Seq, CardPendingApproval{
					ApprovalID:     ev.ApprovalID,
					CardID:         card.ID,
					ProjectID:      card.ProjectID,
					Agent:          agentName,
					ConversationID: result.ConversationID,
					RunID:          requestID,
					ToolName:       ev.ToolName,
					Action:         ev.Action,
					ArgsSummary:    ev.ArgsSummary,
					Args:           ev.Args,
					SubAgent:       ev.SubAgent,
				})
			}
		case "approval_resolved":
			var ev struct {
				ApprovalID string `json:"approval_id"`
			}
			if json.Unmarshal([]byte(raw), &ev) == nil && ev.ApprovalID != "" {
				s.removeCardApproval(card.ProjectID, card.Seq, ev.ApprovalID)
			}
		case "done":
			var ev struct {
				Text           string `json:"text"`
				ConversationID string `json:"conversation_id"`
				Stopped        bool   `json:"stopped"`
			}
			if json.Unmarshal([]byte(raw), &ev) == nil {
				if ev.Text != "" {
					finalText = ev.Text
				}
				if ev.ConversationID != "" {
					result.ConversationID = ev.ConversationID
				}
				result.Stopped = ev.Stopped
			}
		case "error":
			var ev struct {
				Error string `json:"error"`
			}
			if json.Unmarshal([]byte(raw), &ev) == nil && ev.Error != "" {
				streamErr = errors.New(ev.Error)
			}
		}
	}

	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	flush()

	if finalText != "" {
		result.Text = finalText
	} else {
		result.Text = streamedText.String()
	}
	if streamErr != nil {
		return result, streamErr
	}
	if scanErr := scanner.Err(); scanErr != nil && ctx.Err() == nil {
		return result, scanErr
	}
	return result, nil
}

func (s *CockpitService) failOrRetryTrigger(tr kanban.Trigger, card kanban.Card, runErr error) {
	msg := runErr.Error()
	if tr.Attempts >= tr.MaxAttempts {
		s.setCardRunState(card.ProjectID, card.Seq, CardRunState{
			Running:     false,
			Agent:       tr.TargetActor,
			TriggerType: tr.TriggerType,
			RetryCount:  tr.Attempts,
			MaxRetries:  tr.MaxAttempts,
			LastError:   msg,
		})
		_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusFailed, msg, nowRFC3339())
		return
	}
	nextAt := time.Now().UTC().Add(offlineBackoff(tr.Attempts)).Format(time.RFC3339)
	s.setCardRunState(card.ProjectID, card.Seq, CardRunState{
		Running:     false,
		Agent:       tr.TargetActor,
		TriggerType: tr.TriggerType,
		RetryCount:  tr.Attempts,
		MaxRetries:  tr.MaxAttempts,
		NextRetryAt: nextAt,
		LastError:   msg,
	})
	_ = s.kanban.CompleteTrigger(tr.ID, kanban.TriggerStatusPending, msg, nextAt)
}

func isTriggerStale(tr kanban.Trigger, card kanban.Card) bool {
	switch tr.TriggerType {
	case kanban.TriggerAssigned, kanban.TriggerRevisionRequested, kanban.TriggerUnblocked:
		if card.Assignee != tr.TargetActor {
			return true
		}
		if tr.AssignmentEpoch > 0 && card.AssignmentEpoch != tr.AssignmentEpoch {
			return true
		}
		if card.Status == kanban.StatusBacklog || card.Status == kanban.StatusReview || kanban.IsTerminalStatus(card.Status) {
			return true
		}
	case kanban.TriggerCardReadyForReview:
		if card.Status != kanban.StatusReview && card.Status != kanban.StatusFailed && card.Status != kanban.StatusBlocked {
			return true
		}
	case kanban.TriggerOriginReport:
		// A "review" origin report becomes obsolete once the card is already
		// approved (done) or cancelled.
		if tr.PayloadJSON != "" {
			var payload struct {
				Status string `json:"status"`
			}
			if json.Unmarshal([]byte(tr.PayloadJSON), &payload) == nil && payload.Status == string(kanban.StatusReview) {
				if card.Status == kanban.StatusDone || card.Status == kanban.StatusCancelled {
					return true
				}
			}
		}
	case kanban.TriggerQuestion:
		// Pre-completion questions queued before a card closed (done/failed/cancelled)
		// must not wake the agent back up after the card is already finished.
		if kanban.IsTerminalStatus(card.Status) && tr.CreatedAt != "" && card.UpdatedAt != "" && tr.CreatedAt <= card.UpdatedAt {
			return true
		}
	}
	return false
}

func offlineBackoff(attempts int) time.Duration {
	switch {
	case attempts <= 1:
		return 10 * time.Second
	case attempts == 2:
		return 30 * time.Second
	case attempts == 3:
		return 60 * time.Second
	case attempts == 4:
		return 3 * time.Minute
	default:
		return 5 * time.Minute
	}
}

func nowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func buildCardTriggerPrompt(tr kanban.Trigger, detail kanban.CardDetail, effectiveWorkingDir string, otherActive []kanban.Card) string {
	card := detail.Card
	var b strings.Builder

	fmt.Fprintf(&b, "Kanban Event: %s\n", tr.TriggerType)
	fmt.Fprintf(&b, "Card: %s — %s\n", card.ID, card.Title)
	fmt.Fprintf(&b, "Project ID: %s", card.ProjectID)
	if card.ProjectRef != "" {
		fmt.Fprintf(&b, " (%s)", card.ProjectRef)
	}
	b.WriteByte('\n')
	fmt.Fprintf(&b, "Status: %s | Priority: %s | Creator: %s | Assignee: %s | Created: %s\n",
		card.Status, kanban.NormalizePriority(card.Priority), card.Creator, card.Assignee, card.CreatedAt)
	if wd := strings.TrimSpace(effectiveWorkingDir); wd != "" {
		fmt.Fprintf(&b, "Working directory: %s\n", wd)
	}
	if detail.Parent != nil {
		fmt.Fprintf(&b, "Parent card: %s — %s\n", detail.Parent.ID, detail.Parent.Title)
	}
	if len(otherActive) > 0 && (tr.TriggerType == kanban.TriggerAssigned || tr.TriggerType == kanban.TriggerUnblocked || tr.TriggerType == kanban.TriggerRevisionRequested) {
		b.WriteString("\nOther cards currently in_progress assigned to you in parallel sessions:\n")
		for _, other := range otherActive {
			otherWD := strings.TrimSpace(other.WorkingDir)
			if otherWD == "" {
				if shared, err := agentdir.EnsureKanbanProjectSharedDir(other.ProjectID); err == nil {
					otherWD = shared
				}
			}
			if otherWD != "" {
				fmt.Fprintf(&b, "- %s [in_progress] (working_dir: %s) — %s\n", other.ID, otherWD, other.Title)
			} else {
				fmt.Fprintf(&b, "- %s [in_progress] — %s\n", other.ID, other.Title)
			}
		}
	}
	if card.Description != "" {
		fmt.Fprintf(&b, "\nDescription:\n%s\n", card.Description)
	}
	if card.Criteria != "" {
		fmt.Fprintf(&b, "\nResult Criteria:\n%s\n", card.Criteria)
	}
	if card.ReviewFeedback != "" && tr.TriggerType == kanban.TriggerRevisionRequested {
		fmt.Fprintf(&b, "\nReviewer Feedback (Revision Round %d):\n%s\n", card.ReviewRounds, card.ReviewFeedback)
	}

	if len(detail.Subtasks) > 0 && (tr.TriggerType == kanban.TriggerSubtasksReadyForReview || tr.TriggerType == kanban.TriggerSubtaskFailed) {
		b.WriteString("\nSubtasks:\n")
		for _, sub := range detail.Subtasks {
			fmt.Fprintf(&b, "- %s [%s] (assignee: %s) — %s\n", sub.ID, sub.Status, sub.Assignee, sub.Title)
			if sub.ResultSummary != "" {
				fmt.Fprintf(&b, "  Result: %s\n", sub.ResultSummary)
			}
			if len(sub.Artifacts) > 0 {
				fmt.Fprintf(&b, "  Artifacts: %s\n", strings.Join(sub.Artifacts, ", "))
			}
		}
	}

	if tr.TriggerType == kanban.TriggerQuestion && tr.PayloadJSON != "" {
		var q struct {
			Author string `json:"author"`
			Body   string `json:"body"`
		}
		if json.Unmarshal([]byte(tr.PayloadJSON), &q) == nil && q.Body != "" {
			fmt.Fprintf(&b, "\nQuestion from %s:\n%s\n", q.Author, q.Body)
		}
	}

	b.WriteString("\nInstructions:\n")
	switch tr.TriggerType {
	case kanban.TriggerAssigned, kanban.TriggerUnblocked:
		if len(otherActive) > 0 {
			fmt.Fprintf(&b, "- Parallelism check: You already have other `in_progress` card(s) listed above running in separate sessions. If card %s edits the same repository/files or depends on one of those cards, DO NOT edit conflicting files in parallel — immediately call `kanban` with `action=\"move_status\"`, `card_id=\"%s\"`, `status=\"blocked\"`, and `blocked_by` set to the conflicting card ID(s) (you will be woken automatically when it reaches `done`). Otherwise, proceed in parallel.\n", card.ID, card.ID)
		}
		fmt.Fprintf(&b, "- Complete card %s (or break it into subtasks for your direct reports via `kanban` `create_card` with `parent_id=\"%s\"`).\n", card.ID, card.ID)
		if wd := strings.TrimSpace(effectiveWorkingDir); wd != "" {
			fmt.Fprintf(&b, "- Store and exchange shared project files/deliverables inside the working directory above (`%s`) — never read or write inside another agent's `~/.myaaw/agents/<other>/` folder.\n", wd)
		}
		fmt.Fprintf(&b, "- When your own work is finished, call `kanban` with `action=\"submit_result\"`, `card_id=\"%s\"`, `status=\"done\"` (or `\"failed\"`), `result_summary`, and `artifacts`.\n", card.ID)
		fmt.Fprintf(&b, "- If blocked by another card, call `kanban` with `action=\"move_status\"`, `status=\"blocked\"`, and `blocked_by`.\n")
	case kanban.TriggerRevisionRequested:
		fmt.Fprintf(&b, "- Address the reviewer feedback on card %s.\n", card.ID)
		fmt.Fprintf(&b, "- When fixed, call `kanban` with `action=\"submit_result\"`, `card_id=\"%s\"`, `status=\"done\"`, and updated `result_summary`.\n", card.ID)
	case kanban.TriggerSubtasksReadyForReview, kanban.TriggerSubtaskFailed:
		fmt.Fprintf(&b, "- Review each subtask above. For each subtask in `review`, call `kanban` with `action=\"review_card\"` (`decision=\"approve\"` or `\"request_changes\"` with `feedback`).\n")
		fmt.Fprintf(&b, "- Once all subtasks are approved and integrated, call `kanban` with `action=\"submit_result\"`, `card_id=\"%s\"`, `status=\"done\"`, and a consolidated `result_summary`.\n", card.ID)
	case kanban.TriggerCardReadyForReview:
		if card.Status == kanban.StatusBlocked {
			if card.ReviewFeedback != "" {
				fmt.Fprintf(&b, "- Card %s is blocked and needs attention (%s).\n", card.ID, card.ReviewFeedback)
			} else {
				fmt.Fprintf(&b, "- Card %s is blocked and needs attention.\n", card.ID)
			}
			if card.ResultSummary != "" {
				fmt.Fprintf(&b, "- Last assignee output: %s\n", card.ResultSummary)
			}
			fmt.Fprintf(&b, "- Inspect the issue: either resolve/re-dispatch via `kanban` (`update_card` / `move_status`) or summarize the blocker clearly.\n")
		} else {
			fmt.Fprintf(&b, "- Review card %s (Result: %s).\n", card.ID, card.ResultSummary)
			fmt.Fprintf(&b, "- Call `kanban` with `action=\"review_card\"`, `card_id=\"%s\"`, `decision=\"approve\"` (or `\"request_changes\"` with `feedback`).\n", card.ID)
		}
	case kanban.TriggerQuestion:
		fmt.Fprintf(&b, "- Answer the peer/team question on card %s concisely using `kanban` with `action=\"comment\"`, `card_id=\"%s\"`, `kind=\"answer\"`.\n", card.ID, card.ID)
	}
	return b.String()
}

func buildOriginReportPrompt(detail kanban.CardDetail) string {
	card := detail.Card
	var b strings.Builder
	fmt.Fprintf(&b, "Delegated Kanban card %s (%s) [priority: %s] is now in status `%s`.\n",
		card.ID, card.Title, kanban.NormalizePriority(card.Priority), card.Status)
	if card.Assignee != "" {
		if card.Status == kanban.StatusBlocked {
			fmt.Fprintf(&b, "Assigned to: %s\n", card.Assignee)
		} else {
			fmt.Fprintf(&b, "Completed by: %s\n", card.Assignee)
		}
	}
	if card.ReviewFeedback != "" && (card.Status == kanban.StatusBlocked || card.Status == kanban.StatusFailed) {
		fmt.Fprintf(&b, "\nBlocker / Attention Note:\n%s\n", card.ReviewFeedback)
	}
	if card.ResultSummary != "" {
		fmt.Fprintf(&b, "\nResult Summary:\n%s\n", card.ResultSummary)
	}
	if len(card.Artifacts) > 0 {
		fmt.Fprintf(&b, "\nArtifacts:\n- %s\n", strings.Join(card.Artifacts, "\n- "))
	}
	if len(detail.Blocks) > 0 {
		fmt.Fprintf(&b, "\nDownstream cards waiting on %s: %s (approving %s automatically unblocks them to `todo` and wakes their assignee — do not manually move them).\n",
			card.ID, strings.Join(detail.Blocks, ", "), card.ID)
	}
	switch card.Status {
	case kanban.StatusReview:
		fmt.Fprintf(&b, "\nIf this satisfies the user's original request, first call `kanban` with `action=\"review_card\"`, `card_id=\"%s\"`, `decision=\"approve\"`, then deliver a clear, concise summary to the user in this chat. If anything is missing, call `review_card` with `decision=\"request_changes\"` and let the user know.\n", card.ID)
	case kanban.StatusBlocked:
		fmt.Fprintf(&b, "\nCard %s is blocked and needs attention. Inspect the note and assignee output above — if you can unblock or verify it yourself via `kanban`, do so; otherwise explain clearly to the user in this chat what blocked %s and what decision/action is needed next.\n", card.ID, card.ID)
	default:
		b.WriteString("\nDeliver a clear, concise summary of this outcome to the user in this chat.\n")
	}
	return b.String()
}
