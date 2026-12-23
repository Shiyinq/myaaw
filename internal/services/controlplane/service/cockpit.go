package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"myaaw/internal/kanban"
	"myaaw/internal/teams"
)

// CockpitSSEEvent is broadcast over the multiplexed GET /events stream so
// Cockpit Teams, Agents, and Kanban views stay live across all open browser tabs.
type CockpitSSEEvent struct {
	Name string // "teams.updated" | "kanban.updated" | "agents.updated"
	Data any
}

// CardPendingApproval mirrors GroupPendingApproval for tool calls paused on
// user approval during an autonomous Kanban run.
type CardPendingApproval struct {
	ApprovalID     string `json:"approval_id"`
	CardID         string `json:"card_id"`
	ProjectID      string `json:"project_id"`
	Agent          string `json:"agent"`
	ConversationID string `json:"conversation_id,omitempty"`
	RunID          string `json:"run_id,omitempty"`
	ToolName       string `json:"tool_name"`
	Action         string `json:"action,omitempty"`
	ArgsSummary    string `json:"args_summary,omitempty"`
	Args           string `json:"args,omitempty"`
	SubAgent       string `json:"subagent,omitempty"`
}

// CardRunState tracks the live runtime execution status of a single Kanban card.
type CardRunState struct {
	Running          bool                  `json:"running"`
	Queued           bool                  `json:"queued,omitempty"`
	Agent            string                `json:"agent,omitempty"`
	ConversationID   string                `json:"conversation_id,omitempty"`
	TriggerType      string                `json:"trigger_type,omitempty"`
	RequestID        string                `json:"request_id,omitempty"`
	WaitingOffline   bool                  `json:"waiting_offline,omitempty"`
	RetryCount       int                   `json:"retry_count,omitempty"`
	MaxRetries       int                   `json:"max_retries,omitempty"`
	NextRetryAt      string                `json:"next_retry_at,omitempty"`
	LastError        string                `json:"last_error,omitempty"`
	PendingApprovals []CardPendingApproval `json:"pending_approvals,omitempty"`
}

// ProjectBoard is returned by GET /cockpit/kanban/projects/:projectId.
type ProjectBoard struct {
	Project    kanban.Project          `json:"project"`
	Cards      []kanban.Card           `json:"cards"`
	RunStates  map[string]CardRunState `json:"run_states"`
	Pagination *kanban.CardPagination  `json:"pagination,omitempty"`
	Facets     *kanban.CardFacets      `json:"facets,omitempty"`
}

// KanbanOverviewResponse is returned by GET /cockpit/kanban/overview.
type KanbanOverviewResponse struct {
	Counts         kanban.OverviewCounts   `json:"counts"`
	SpotlightCards []kanban.Card           `json:"spotlight_cards"`
	RunStates      map[string]CardRunState `json:"run_states"`
}

// CardDetailResponse is returned by GET /cockpit/kanban/cards/:cardId.
type CardDetailResponse struct {
	kanban.CardDetail
	RunState CardRunState `json:"run_state"`
}

type activeCardRun struct {
	projectID string
	cardSeq   int64
	agent     string
	requestID string
	cancel    context.CancelFunc
}

// CockpitService coordinates Team & Kanban persistence, live SSE fan-out, and
// the autonomous Kanban Dispatcher inside the control plane.
type CockpitService struct {
	teams      *teams.Store
	kanban     *kanban.Store
	agents     AgentDirectory
	ownerID    func() int
	httpClient *http.Client
	stopClient *http.Client

	wakeCh chan struct{}

	mu               sync.Mutex
	runStates        map[int64]CardRunState
	activeRuns       map[int64]*activeCardRun
	inFlightTriggers map[int64]struct{}
	cardLocks        map[int64]chan struct{}
	agentActive      map[string]int
	agentSlotWaiters map[string][]chan struct{}

	globalMu   sync.Mutex
	globalSubs map[chan CockpitSSEEvent]struct{}
}

// NewCockpitServiceWithDB creates a CockpitService sharing ControlPlaneDB.
func NewCockpitServiceWithDB(cpdb *ControlPlaneDB, agents AgentDirectory, auth *AuthService) *CockpitService {
	tStore := teams.NewStore(cpdb.DB())
	kStore := kanban.NewStore(cpdb.DB(), tStore)
	ownerFn := func() int {
		if auth == nil {
			return 0
		}
		return auth.UserID()
	}
	return NewCockpitServiceWithStores(tStore, kStore, agents, ownerFn, nil)
}

// NewCockpitServiceWithStores builds a CockpitService with explicit stores and
// HTTP client (ideal for tests).
func NewCockpitServiceWithStores(
	tStore *teams.Store,
	kStore *kanban.Store,
	agents AgentDirectory,
	ownerID func() int,
	httpClient *http.Client,
) *CockpitService {
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	stopClient := &http.Client{
		Timeout:   3 * time.Second,
		Transport: httpClient.Transport,
	}
	return &CockpitService{
		teams:      tStore,
		kanban:     kStore,
		agents:     agents,
		ownerID:    ownerID,
		httpClient: httpClient,
		stopClient: stopClient,
		wakeCh:     make(chan struct{}, 1),
		runStates:        make(map[int64]CardRunState),
		activeRuns:       make(map[int64]*activeCardRun),
		inFlightTriggers: make(map[int64]struct{}),
		cardLocks:        make(map[int64]chan struct{}),
		agentActive:      make(map[string]int),
		agentSlotWaiters: make(map[string][]chan struct{}),
		globalSubs: make(map[chan CockpitSSEEvent]struct{}),
	}
}

// Teams returns the underlying Team store.
func (s *CockpitService) Teams() *teams.Store { return s.teams }

// Kanban returns the underlying Kanban store.
func (s *CockpitService) Kanban() *kanban.Store { return s.kanban }

// SubscribeGlobal attaches an SSE listener for teams.updated, kanban.updated, and agents.updated events.
func (s *CockpitService) SubscribeGlobal() (<-chan CockpitSSEEvent, func()) {
	ch := make(chan CockpitSSEEvent, 64)
	s.globalMu.Lock()
	if s.globalSubs == nil {
		s.globalSubs = make(map[chan CockpitSSEEvent]struct{})
	}
	s.globalSubs[ch] = struct{}{}
	s.globalMu.Unlock()

	var once sync.Once
	unsub := func() {
		once.Do(func() {
			s.globalMu.Lock()
			if _, ok := s.globalSubs[ch]; ok {
				delete(s.globalSubs, ch)
				close(ch)
			}
			s.globalMu.Unlock()
		})
	}
	return ch, unsub
}

func (s *CockpitService) emitGlobal(ev CockpitSSEEvent) {
	s.globalMu.Lock()
	for ch := range s.globalSubs {
		select {
		case ch <- ev:
		default:
		}
	}
	s.globalMu.Unlock()
}

// Wake nudges the Kanban Dispatcher immediately after a mutation.
func (s *CockpitService) Wake() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

// --- Team Operations ---

func (s *CockpitService) GetTeam() (teams.Graph, error) {
	return s.teams.GetGraph()
}

func (s *CockpitService) UpdateTeamSettings(patch teams.SettingsPatch) (teams.Settings, error) {
	settings, err := s.teams.UpdateSettings(patch)
	if err != nil {
		return teams.Settings{}, err
	}
	s.notifyAgentSlotChange("")
	s.broadcastTeamUpdated()
	return settings, nil
}

func (s *CockpitService) UpsertTeamNode(nodeID string, patch teams.NodePatch) (teams.Node, error) {
	n, err := s.teams.UpsertNode(nodeID, patch)
	if err != nil {
		return teams.Node{}, err
	}
	s.notifyAgentSlotChange(n.ID)
	s.broadcastTeamUpdated()
	return n, nil
}

func (s *CockpitService) RemoveTeamNode(nodeID string) error {
	if err := s.teams.RemoveNode(nodeID); err != nil {
		return err
	}
	s.broadcastTeamUpdated()
	return nil
}

func (s *CockpitService) SaveTeamLayout(items []teams.LayoutItem) error {
	if err := s.teams.SaveLayout(items); err != nil {
		return err
	}
	s.broadcastTeamUpdated()
	return nil
}

func (s *CockpitService) CreateTeamEdge(in teams.CreateEdgeInput) (teams.Edge, error) {
	e, err := s.teams.CreateEdge(in)
	if err != nil {
		return teams.Edge{}, err
	}
	s.broadcastTeamUpdated()
	return e, nil
}

func (s *CockpitService) UpdateTeamEdge(edgeID string, in teams.UpdateEdgeInput) (teams.Edge, error) {
	e, err := s.teams.UpdateEdge(edgeID, in)
	if err != nil {
		return teams.Edge{}, err
	}
	s.broadcastTeamUpdated()
	return e, nil
}

func (s *CockpitService) DeleteTeamEdge(edgeID string) error {
	if err := s.teams.DeleteEdge(edgeID); err != nil {
		return err
	}
	s.broadcastTeamUpdated()
	return nil
}

func (s *CockpitService) RemoveAgent(agentName string) error {
	if err := s.teams.RemoveAgent(agentName); err != nil {
		return err
	}
	s.broadcastTeamUpdated()
	return nil
}

func (s *CockpitService) broadcastTeamUpdated() {
	s.emitGlobal(CockpitSSEEvent{
		Name: "teams.updated",
		Data: map[string]any{"kind": "team.updated"},
	})
}

// EmitAgentsUpdated broadcasts an agents.updated SSE event to global subscribers
// so WebUI sidebars and agent lists refresh immediately.
func (s *CockpitService) EmitAgentsUpdated() {
	s.emitGlobal(CockpitSSEEvent{
		Name: "agents.updated",
		Data: map[string]any{"kind": "agent.updated"},
	})
}

// --- Kanban Operations ---

func (s *CockpitService) ListProjects() ([]kanban.Project, error) {
	return s.kanban.ListProjects()
}

func (s *CockpitService) ListProjectsPage(filter kanban.ProjectFilter) (kanban.ProjectPage, error) {
	return s.kanban.ListProjectsPage(filter)
}

func (s *CockpitService) GetKanbanOverview(spotlightLimit int) (KanbanOverviewResponse, error) {
	counts, spotlight, err := s.kanban.GetOverview(spotlightLimit)
	if err != nil {
		return KanbanOverviewResponse{}, err
	}
	runStates := make(map[string]CardRunState)
	s.mu.Lock()
	for seq, st := range s.runStates {
		runStates[kanban.FormatCardID(seq)] = cloneCardRunState(st)
	}
	s.mu.Unlock()
	return KanbanOverviewResponse{
		Counts:         counts,
		SpotlightCards: spotlight,
		RunStates:      runStates,
	}, nil
}

func (s *CockpitService) CreateProject(in kanban.CreateProjectInput) (kanban.Project, error) {
	p, err := s.kanban.CreateProject(in)
	if err != nil {
		return kanban.Project{}, err
	}
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{"kind": "project.created", "project_id": p.ID},
	})
	return p, nil
}

func (s *CockpitService) GetProjectBoard(projectID string, filter kanban.CardFilter) (ProjectBoard, error) {
	p, err := s.kanban.GetProject(projectID)
	if err != nil {
		return ProjectBoard{}, err
	}
	filter.ProjectID = p.ID
	page, err := s.kanban.ListCardsPage(filter)
	if err != nil {
		return ProjectBoard{}, err
	}
	runStates := make(map[string]CardRunState)
	s.mu.Lock()
	for _, c := range page.Cards {
		if st, ok := s.runStates[c.Seq]; ok {
			runStates[c.ID] = cloneCardRunState(st)
		}
	}
	// Also include active pending-approval states belonging to this project even
	// if their cards sit outside the currently paginated slice.
	for seq, st := range s.runStates {
		if len(st.PendingApprovals) == 0 {
			continue
		}
		for _, pa := range st.PendingApprovals {
			if pa.ProjectID == p.ID {
				runStates[kanban.FormatCardID(seq)] = cloneCardRunState(st)
				break
			}
		}
	}
	s.mu.Unlock()
	pagination := page.Pagination
	facets := page.Facets
	return ProjectBoard{
		Project:    p,
		Cards:      page.Cards,
		RunStates:  runStates,
		Pagination: &pagination,
		Facets:     &facets,
	}, nil
}

func (s *CockpitService) UpdateProject(projectID string, in kanban.UpdateProjectInput) (kanban.Project, error) {
	p, err := s.kanban.UpdateProject(projectID, in)
	if err != nil {
		return kanban.Project{}, err
	}
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{"kind": "project.updated", "project_id": p.ID},
	})
	return p, nil
}

func (s *CockpitService) DeleteProject(projectID string) error {
	// Cancel any live runs belonging to this project before deleting.
	s.stopRunsForProject(projectID)
	if err := s.kanban.DeleteProject(projectID); err != nil {
		return err
	}
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{"kind": "project.deleted", "project_id": projectID},
	})
	return nil
}

func (s *CockpitService) CreateCard(projectID string, in kanban.CreateCardInput) (kanban.Card, error) {
	in.ProjectID = strings.TrimSpace(projectID)
	card, err := s.kanban.CreateCard(teams.UserActorID, in)
	if err != nil {
		return kanban.Card{}, err
	}
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{"kind": "card.created", "project_id": card.ProjectID, "card_id": card.ID},
	})
	s.Wake()
	return card, nil
}

func (s *CockpitService) GetCardDetail(cardID string) (CardDetailResponse, error) {
	seq, err := kanban.ParseCardID(cardID)
	if err != nil {
		return CardDetailResponse{}, err
	}
	detail, err := s.kanban.GetCardDetail(seq)
	if err != nil {
		return CardDetailResponse{}, err
	}
	return CardDetailResponse{
		CardDetail: detail,
		RunState:   s.cardRunState(seq),
	}, nil
}

func (s *CockpitService) UpdateCard(cardID string, in kanban.UpdateCardInput) (kanban.Card, error) {
	seq, err := kanban.ParseCardID(cardID)
	if err != nil {
		return kanban.Card{}, err
	}
	card, err := s.kanban.UpdateCard(teams.UserActorID, seq, in)
	if err != nil {
		return kanban.Card{}, err
	}
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{"kind": "card.updated", "project_id": card.ProjectID, "card_id": card.ID},
	})
	s.Wake()
	return card, nil
}

func (s *CockpitService) DeleteCard(cardID string) error {
	seq, err := kanban.ParseCardID(cardID)
	if err != nil {
		return err
	}
	_, _ = s.StopCardRun(cardID)
	projectID, err := s.kanban.DeleteCard(teams.UserActorID, seq)
	if err != nil {
		return err
	}
	s.clearCardRunState(seq)
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{"kind": "card.deleted", "project_id": projectID, "card_id": kanban.FormatCardID(seq)},
	})
	return nil
}

func (s *CockpitService) ReviewCard(cardID string, in kanban.ReviewCardInput) (kanban.Card, error) {
	seq, err := kanban.ParseCardID(cardID)
	if err != nil {
		return kanban.Card{}, err
	}
	card, err := s.kanban.ReviewCard(teams.UserActorID, seq, in)
	if err != nil {
		return kanban.Card{}, err
	}
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{"kind": "card.updated", "project_id": card.ProjectID, "card_id": card.ID},
	})
	s.Wake()
	return card, nil
}

func (s *CockpitService) AddCardComment(cardID string, in kanban.CreateCommentInput) (kanban.Comment, error) {
	seq, err := kanban.ParseCardID(cardID)
	if err != nil {
		return kanban.Comment{}, err
	}
	cm, err := s.kanban.AddComment(teams.UserActorID, seq, in)
	if err != nil {
		return kanban.Comment{}, err
	}
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{"kind": "card.commented", "card_id": cm.CardID},
	})
	s.Wake()
	return cm, nil
}

func (s *CockpitService) DispatchCard(cardID string) error {
	seq, err := kanban.ParseCardID(cardID)
	if err != nil {
		return err
	}
	if err := s.kanban.ForceDispatch(teams.UserActorID, seq); err != nil {
		return err
	}
	s.clearOfflineState(seq)
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{"kind": "card.dispatched", "card_id": kanban.FormatCardID(seq)},
	})
	s.Wake()
	return nil
}

// StopCardRun cancels any active autonomous run executing on cardID.
func (s *CockpitService) StopCardRun(cardID string) (bool, error) {
	seq, err := kanban.ParseCardID(cardID)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	run, ok := s.activeRuns[seq]
	s.mu.Unlock()
	if !ok || run == nil {
		return false, nil
	}
	if run.cancel != nil {
		run.cancel()
	}
	s.postAgentStop(run.agent, run.requestID)
	return true, nil
}

func (s *CockpitService) stopRunsForProject(projectID string) {
	s.mu.Lock()
	var targets []*activeCardRun
	for _, r := range s.activeRuns {
		if r.projectID == projectID {
			targets = append(targets, r)
		}
	}
	s.mu.Unlock()
	for _, r := range targets {
		if r.cancel != nil {
			r.cancel()
		}
		s.postAgentStop(r.agent, r.requestID)
	}
}

func (s *CockpitService) postAgentStop(agentName, requestID string) {
	if s.agents == nil || agentName == "" || requestID == "" {
		return
	}
	baseURL, _, err := s.agents.BaseURL(agentName)
	if err != nil || strings.TrimSpace(baseURL) == "" {
		return
	}
	body, _ := json.Marshal(map[string]string{"request_id": requestID})
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/chat/stop", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if resp, err := s.stopClient.Do(req); err == nil {
		_ = resp.Body.Close()
	}
}

func (s *CockpitService) cardRunState(seq int64) CardRunState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneCardRunState(s.runStates[seq])
}

func (s *CockpitService) setCardRunState(projectID string, seq int64, state CardRunState) {
	s.mu.Lock()
	s.runStates[seq] = cloneCardRunState(state)
	s.mu.Unlock()
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{
			"kind":       "card.run_state",
			"project_id": projectID,
			"card_id":    kanban.FormatCardID(seq),
			"run_state":  state,
		},
	})
}

func (s *CockpitService) clearCardRunState(seq int64) {
	s.mu.Lock()
	delete(s.runStates, seq)
	s.mu.Unlock()
}

func (s *CockpitService) clearOfflineState(seq int64) {
	s.mu.Lock()
	if st, ok := s.runStates[seq]; ok && st.WaitingOffline {
		st.WaitingOffline = false
		st.LastError = ""
		s.runStates[seq] = st
	}
	s.mu.Unlock()
}

func (s *CockpitService) setCardConversationID(projectID string, seq int64, convID string) {
	convID = strings.TrimSpace(convID)
	if convID == "" {
		return
	}
	s.mu.Lock()
	st := cloneCardRunState(s.runStates[seq])
	if st.ConversationID == convID {
		s.mu.Unlock()
		return
	}
	st.ConversationID = convID
	s.runStates[seq] = st
	s.mu.Unlock()
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{
			"kind":       "card.run_state",
			"project_id": projectID,
			"card_id":    kanban.FormatCardID(seq),
			"run_state":  st,
		},
	})
}

func (s *CockpitService) upsertCardApproval(projectID string, seq int64, approval CardPendingApproval) {
	s.mu.Lock()
	st := cloneCardRunState(s.runStates[seq])
	replaced := false
	for i := range st.PendingApprovals {
		if st.PendingApprovals[i].ApprovalID == approval.ApprovalID {
			st.PendingApprovals[i] = approval
			replaced = true
			break
		}
	}
	if !replaced {
		st.PendingApprovals = append(st.PendingApprovals, approval)
	}
	s.runStates[seq] = st
	s.mu.Unlock()
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{
			"kind":       "card.run_state",
			"project_id": projectID,
			"card_id":    kanban.FormatCardID(seq),
			"run_state":  st,
		},
	})
}

func (s *CockpitService) removeCardApproval(projectID string, seq int64, approvalID string) {
	s.mu.Lock()
	st := cloneCardRunState(s.runStates[seq])
	if len(st.PendingApprovals) == 0 {
		s.mu.Unlock()
		return
	}
	next := st.PendingApprovals[:0]
	for _, existing := range st.PendingApprovals {
		if existing.ApprovalID != approvalID {
			next = append(next, existing)
		}
	}
	if len(next) == 0 {
		st.PendingApprovals = nil
	} else {
		st.PendingApprovals = next
	}
	s.runStates[seq] = st
	s.mu.Unlock()
	s.emitGlobal(CockpitSSEEvent{
		Name: "kanban.updated",
		Data: map[string]any{
			"kind":       "card.run_state",
			"project_id": projectID,
			"card_id":    kanban.FormatCardID(seq),
			"run_state":  st,
		},
	})
}

func cloneCardRunState(st CardRunState) CardRunState {
	if len(st.PendingApprovals) > 0 {
		st.PendingApprovals = append([]CardPendingApproval(nil), st.PendingApprovals...)
	} else {
		st.PendingApprovals = nil
	}
	return st
}

// CockpitStatusSummary is a tiny debug helper.
func (s *CockpitService) String() string {
	return fmt.Sprintf("CockpitService{teams=%v, kanban=%v}", s.teams != nil, s.kanban != nil)
}
