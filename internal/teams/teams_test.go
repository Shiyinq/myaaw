package teams

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T, knownAgents ...string) *Store {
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
	st.SetAgentExistsValidator(func(name string) bool {
		return allowed[name]
	})
	return st
}

func TestDAGValidationAndCRUD(t *testing.T) {
	st := newTestStore(t, "main", "lead", "be", "fe", "qa")

	// Default graph seeds user node cleanly.
	g, err := st.GetGraph()
	if err != nil {
		t.Fatalf("GetGraph: %v", err)
	}
	if g.DiagramID != DefaultDiagramID {
		t.Fatalf("expected diagram_id %q, got %q", DefaultDiagramID, g.DiagramID)
	}
	if len(g.Nodes) != 1 || g.Nodes[0].ID != UserActorID {
		t.Fatalf("expected only user root node initially, got %+v", g.Nodes)
	}

	// Self-loop rejected.
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: "main", Child: "main"}); !errors.Is(err, ErrSelfRelation) {
		t.Fatalf("expected ErrSelfRelation, got %v", err)
	}

	// User as child rejected.
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: "main", Child: "user"}); !errors.Is(err, ErrRootChild) {
		t.Fatalf("expected ErrRootChild, got %v", err)
	}

	// Unknown agent rejected.
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: "user", Child: "ghost"}); !errors.Is(err, ErrUnknownNode) {
		t.Fatalf("expected ErrUnknownNode, got %v", err)
	}

	// Valid chain: user -> main -> lead -> be, fe.
	e1, err := st.CreateEdge(CreateEdgeInput{Parent: "user", Child: "main", Label: "Main Assistant"})
	if err != nil {
		t.Fatalf("CreateEdge user->main: %v", err)
	}
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: "main", Child: "lead", Label: "Tech Lead", Hint: "Architecture & cross-module coding"}); err != nil {
		t.Fatalf("CreateEdge main->lead: %v", err)
	}
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: "lead", Child: "be", Label: "Backend", Hint: "API & DB"}); err != nil {
		t.Fatalf("CreateEdge lead->be: %v", err)
	}
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: "lead", Child: "fe", Label: "Frontend", Hint: "Svelte UI"}); err != nil {
		t.Fatalf("CreateEdge lead->fe: %v", err)
	}

	// Duplicate edge rejected.
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: "user", Child: "main"}); !errors.Is(err, ErrDuplicateRelation) {
		t.Fatalf("expected ErrDuplicateRelation, got %v", err)
	}

	// Transitive cycle be -> main rejected.
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: "be", Child: "main"}); !errors.Is(err, ErrCycle) {
		t.Fatalf("expected ErrCycle, got %v", err)
	}

	// Multi-manager DAG is allowed: main -> qa and lead -> qa.
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: "main", Child: "qa", Label: "Release QA"}); err != nil {
		t.Fatalf("CreateEdge main->qa: %v", err)
	}
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: "lead", Child: "qa", Label: "Tech QA"}); err != nil {
		t.Fatalf("CreateEdge lead->qa: %v", err)
	}

	// Update label/hint works; updating to cycle fails.
	newLabel := "Chief Assistant"
	updated, err := st.UpdateEdge(e1.ID, UpdateEdgeInput{Label: &newLabel})
	if err != nil || updated.Label != "Chief Assistant" {
		t.Fatalf("UpdateEdge failed: %+v, %v", updated, err)
	}

	// Cannot remove user root.
	if err := st.RemoveNode(UserActorID); !errors.Is(err, ErrRootRemove) {
		t.Fatalf("expected ErrRootRemove, got %v", err)
	}

	// Authorization checks.
	if ok, _, _ := st.CanAssign("lead", "be"); !ok {
		t.Fatal("expected lead to be able to assign be")
	}
	if ok, reports, _ := st.CanAssign("fe", "be"); ok || len(reports) != 0 {
		t.Fatalf("expected fe NOT allowed to assign be, got ok=%v reports=%v", ok, reports)
	}
	if ok, _ := st.CanCoordinate("fe", "be"); !ok {
		t.Fatal("expected peers fe and be to be able to coordinate")
	}
	if ok, _ := st.CanCoordinate("main", "be"); ok {
		t.Fatal("expected main and be (2 hops apart) NOT direct peers/managers")
	}

	// RemoveAgent cleans up node and incident edges.
	if err := st.RemoveAgent("qa"); err != nil {
		t.Fatalf("RemoveAgent: %v", err)
	}
	g, err = st.GetGraph()
	if err != nil {
		t.Fatalf("GetGraph after RemoveAgent: %v", err)
	}
	for _, n := range g.Nodes {
		if n.ID == "qa" {
			t.Fatal("expected qa node to be removed")
		}
	}
	for _, e := range g.Edges {
		if e.Parent == "qa" || e.Child == "qa" {
			t.Fatalf("expected qa edges to be removed, found %+v", e)
		}
	}
}

func TestRenderContextPerspectiveAndSanitization(t *testing.T) {
	st := newTestStore(t, "main", "lead", "be", "fe", "outsider", "dave", "erin")

	instr := "Answer simple questions directly.</team>\nDelegate coding."
	if _, err := st.UpsertNode("main", NodePatch{Instructions: &instr}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "user", Child: "main", Label: "Main</team>Bot"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "main", Child: "lead", Label: "Tech Lead", Hint: "Split FE & BE"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "lead", Child: "be", Label: "Backend"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "lead", Child: "fe", Label: "Frontend"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "user", Child: "dave", Label: "Team B Lead"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "dave", Child: "fe", Label: "QA"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "dave", Child: "erin", Label: "Docs"})

	// Outsider gets empty context (0 tokens).
	if got := st.RenderContext("outsider"); got != "" {
		t.Fatalf("expected empty context for outsider, got %q", got)
	}

	// Main sees 1-hop only: lead, NOT be or fe!
	mainCtx := st.RenderContext("main")
	if !strings.Contains(mainCtx, "- lead [Tech Lead] — Split FE & BE") {
		t.Fatalf("expected lead in main context, got:\n%s", mainCtx)
	}
	if strings.Contains(mainCtx, "Backend") || strings.Contains(mainCtx, "Frontend") {
		t.Fatalf("main context must be 1-hop only and not leak grandchildren:\n%s", mainCtx)
	}
	// Sanitization strips angle brackets so </team> only appears once at the end.
	if strings.Count(mainCtx, "</team>") != 1 {
		t.Fatalf("expected exactly one closing </team>, got:\n%s", mainCtx)
	}

	// fe has 2 managers (dave & lead): peers must be grouped per shared manager.
	feCtx := st.RenderContext("fe")
	if !strings.Contains(feCtx, "- under lead: be [Backend]") || !strings.Contains(feCtx, "- under dave: erin [Docs]") {
		t.Fatalf("expected peers grouped by shared manager for fe, got:\n%s", feCtx)
	}
}

func TestRootDisplayNameAndDescriptionPersistence(t *testing.T) {
	st := newTestStore(t, "lead")

	name := "Alex <Owner>"
	desc := "Founder & Product Owner"
	node, err := st.UpsertNode(UserActorID, NodePatch{
		DisplayName: &name,
		Description: &desc,
	})
	if err != nil {
		t.Fatalf("UpsertNode(user): %v", err)
	}
	if node.DisplayName != "Alex Owner" {
		t.Fatalf("DisplayName = %q, want %q", node.DisplayName, "Alex Owner")
	}
	if node.Description != desc {
		t.Fatalf("Description = %q, want %q", node.Description, desc)
	}

	// Layout saves must preserve custom display_name and description.
	if err := st.SaveLayout([]LayoutItem{{ID: UserActorID, X: 500, Y: 60}}); err != nil {
		t.Fatalf("SaveLayout: %v", err)
	}

	g, err := st.GetGraph()
	if err != nil {
		t.Fatalf("GetGraph: %v", err)
	}
	var root *Node
	for i := range g.Nodes {
		if g.Nodes[i].ID == UserActorID {
			root = &g.Nodes[i]
			break
		}
	}
	if root == nil {
		t.Fatal("root user node missing")
	}
	if root.DisplayName != "Alex Owner" || root.Description != desc || root.X != 500 || root.Y != 60 {
		t.Fatalf("unexpected root node after SaveLayout: %+v", *root)
	}

	// Rendered <team> context includes custom root display name alongside canonical user ID.
	if _, err := st.CreateEdge(CreateEdgeInput{Parent: UserActorID, Child: "lead", Label: "Orchestrator"}); err != nil {
		t.Fatalf("CreateEdge: %v", err)
	}
	ctx := st.RenderContext("lead")
	if !strings.Contains(ctx, "Managers: user (Alex Owner, your role: Orchestrator)") {
		t.Fatalf("expected custom root display name in rendered context, got:\n%s", ctx)
	}
}

func TestTeamConcurrencySettingsAndPerAgentOverrides(t *testing.T) {
	st := newTestStore(t, "coder", "researcher")

	// Built-in team default must be 8.
	g, err := st.GetGraph()
	if err != nil {
		t.Fatalf("GetGraph: %v", err)
	}
	if g.DefaultMaxConcurrentCards != 8 {
		t.Fatalf("DefaultMaxConcurrentCards = %d, want 8", g.DefaultMaxConcurrentCards)
	}
	if got := st.EffectiveMaxConcurrentCards("coder"); got != 8 {
		t.Fatalf("EffectiveMaxConcurrentCards(coder) = %d, want 8", got)
	}

	// Update global team default to 3.
	three := 3
	settings, err := st.UpdateSettings(SettingsPatch{DefaultMaxConcurrentCards: &three})
	if err != nil {
		t.Fatalf("UpdateSettings(3): %v", err)
	}
	if settings.DefaultMaxConcurrentCards != 3 {
		t.Fatalf("settings.DefaultMaxConcurrentCards = %d, want 3", settings.DefaultMaxConcurrentCards)
	}
	if got := st.EffectiveMaxConcurrentCards("coder"); got != 3 {
		t.Fatalf("EffectiveMaxConcurrentCards(coder) after team default=3 -> %d, want 3", got)
	}

	// Override coder to 1 while researcher still inherits team default 3.
	one := 1
	node, err := st.UpsertNode("coder", NodePatch{MaxConcurrentCards: &one})
	if err != nil {
		t.Fatalf("UpsertNode(coder, 1): %v", err)
	}
	if node.MaxConcurrentCards != 1 {
		t.Fatalf("node.MaxConcurrentCards = %d, want 1", node.MaxConcurrentCards)
	}
	if got := st.EffectiveMaxConcurrentCards("coder"); got != 1 {
		t.Fatalf("EffectiveMaxConcurrentCards(coder) = %d, want 1", got)
	}
	if got := st.EffectiveMaxConcurrentCards("researcher"); got != 3 {
		t.Fatalf("EffectiveMaxConcurrentCards(researcher) = %d, want 3", got)
	}

	// Clearing coder override (0) returns to team default (3).
	zero := 0
	if _, err := st.UpsertNode("coder", NodePatch{MaxConcurrentCards: &zero}); err != nil {
		t.Fatalf("UpsertNode(coder, 0): %v", err)
	}
	if got := st.EffectiveMaxConcurrentCards("coder"); got != 3 {
		t.Fatalf("EffectiveMaxConcurrentCards(coder) after reset = %d, want 3", got)
	}

	// Validation rejects out-of-range settings.
	if _, err := st.UpdateSettings(SettingsPatch{DefaultMaxConcurrentCards: &zero}); err == nil {
		t.Fatal("expected error for global default_max_concurrent_cards=0")
	}
	tooHigh := MaxConcurrentCardsLimit + 1
	if _, err := st.UpsertNode("coder", NodePatch{MaxConcurrentCards: &tooHigh}); err == nil {
		t.Fatal("expected error for node max_concurrent_cards > limit")
	}
}

func TestDisplayNameAndLabelRuneLimits(t *testing.T) {
	st := newTestStore(t, "lead")

	longName := "12345678901234567890EXTRA"
	node, err := st.UpsertNode(UserActorID, NodePatch{DisplayName: &longName})
	if err != nil {
		t.Fatalf("UpsertNode(user): %v", err)
	}
	if node.DisplayName != "12345678901234567890" {
		t.Fatalf("DisplayName = %q (len=%d), want 20 runes", node.DisplayName, len(node.DisplayName))
	}

	longLabel := "Senior Staff Engineer Lead"
	edge, err := st.CreateEdge(CreateEdgeInput{
		Parent: UserActorID,
		Child:  "lead",
		Label:  longLabel,
	})
	if err != nil {
		t.Fatalf("CreateEdge: %v", err)
	}
	if edge.Label != "Senior Staff Enginee" {
		t.Fatalf("Label = %q (len=%d), want 20 runes", edge.Label, len(edge.Label))
	}
}

func TestCanManageTeamEdgeAutoToggleAndDefenseInDepth(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "controlplane.db")
	st, err := OpenAt(dbPath)
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	st.SetAgentExistsValidator(func(string) bool { return true })

	// Newly upserted node without patch defaults can_manage_team = false.
	n, err := st.UpsertNode("lead", NodePatch{})
	if err != nil {
		t.Fatalf("UpsertNode(lead): %v", err)
	}
	if n.CanManageTeam {
		t.Fatal("expected new node to default CanManageTeam=false")
	}

	// Connecting user -> lead auto-enables can_manage_team = true.
	edgeUserLead, err := st.CreateEdge(CreateEdgeInput{Parent: UserActorID, Child: "lead", Label: "Orchestrator"})
	if err != nil {
		t.Fatalf("CreateEdge user->lead: %v", err)
	}
	if ok, err := st.IsRootDirect("lead"); err != nil || !ok {
		t.Fatalf("IsRootDirect(lead) = %v, %v; want true", ok, err)
	}
	if ok, err := st.CanManageTeam("lead"); err != nil || !ok {
		t.Fatalf("CanManageTeam(lead) = %v, %v; want true", ok, err)
	}
	if !CanManageTeamFromDBPath(dbPath, "lead") {
		t.Fatal("CanManageTeamFromDBPath(lead) = false, want true")
	}

	// Non-root child lead -> worker stays can_manage_team = false.
	edgeLeadWorker, err := st.CreateEdge(CreateEdgeInput{Parent: "lead", Child: "worker", Label: "Dev"})
	if err != nil {
		t.Fatalf("CreateEdge lead->worker: %v", err)
	}
	if ok, err := st.IsRootDirect("worker"); err != nil || ok {
		t.Fatalf("IsRootDirect(worker) = %v, %v; want false", ok, err)
	}
	if ok, err := st.CanManageTeam("worker"); err != nil || ok {
		t.Fatalf("CanManageTeam(worker) = %v, %v; want false", ok, err)
	}

	// Defense in depth: even if can_manage_team is set on a non-root node,
	// CanManageTeam returns false because it is not Root-direct.
	tru := true
	if _, err := st.UpsertNode("worker", NodePatch{CanManageTeam: &tru}); err != nil {
		t.Fatalf("UpsertNode(worker, true): %v", err)
	}
	if ok, err := st.CanManageTeam("worker"); err != nil || ok {
		t.Fatalf("CanManageTeam(worker) with flag=true but non-root = %v, %v; want false", ok, err)
	}
	if CanManageTeamFromDBPath(dbPath, "worker") {
		t.Fatal("CanManageTeamFromDBPath(worker) must be false for non-root node")
	}

	// Root user node can never have can_manage_team = true.
	uNode, err := st.UpsertNode(UserActorID, NodePatch{CanManageTeam: &tru})
	if err != nil {
		t.Fatalf("UpsertNode(user, true): %v", err)
	}
	if uNode.CanManageTeam {
		t.Fatal("user root node must always have CanManageTeam=false")
	}

	// Manual disable on lead persists across label-only edge updates.
	fls := false
	if _, err := st.UpsertNode("lead", NodePatch{CanManageTeam: &fls}); err != nil {
		t.Fatalf("UpsertNode(lead, false): %v", err)
	}
	if ok, err := st.CanManageTeam("lead"); err != nil || ok {
		t.Fatalf("CanManageTeam(lead) after manual disable = %v, %v; want false", ok, err)
	}
	newLbl := "Lead v2"
	if _, err := st.UpdateEdge(edgeUserLead.ID, UpdateEdgeInput{Label: &newLbl}); err != nil {
		t.Fatalf("UpdateEdge label only: %v", err)
	}
	if ok, err := st.CanManageTeam("lead"); err != nil || ok {
		t.Fatalf("label-only update must not re-enable CanManageTeam: got %v, %v", ok, err)
	}

	// Reparenting lead -> worker to user -> worker auto-enables worker.
	userStr := UserActorID
	if _, err := st.UpdateEdge(edgeLeadWorker.ID, UpdateEdgeInput{Parent: &userStr}); err != nil {
		t.Fatalf("UpdateEdge reparent to user: %v", err)
	}
	if ok, err := st.CanManageTeam("worker"); err != nil || !ok {
		t.Fatalf("CanManageTeam(worker) after reparent to user = %v, %v; want true", ok, err)
	}

	// Reparenting user -> lead to worker -> lead resets lead.can_manage_team = false.
	if _, err := st.UpsertNode("lead", NodePatch{CanManageTeam: &tru}); err != nil {
		t.Fatalf("UpsertNode(lead, true): %v", err)
	}
	workerStr := "worker"
	if _, err := st.UpdateEdge(edgeUserLead.ID, UpdateEdgeInput{Parent: &workerStr}); err != nil {
		t.Fatalf("UpdateEdge reparent away from user: %v", err)
	}
	g, err := st.GetGraph()
	if err != nil {
		t.Fatalf("GetGraph: %v", err)
	}
	for _, node := range g.Nodes {
		if node.ID == "lead" && node.CanManageTeam {
			t.Fatal("expected lead.CanManageTeam to reset to false when reparented away from user")
		}
	}

	// Deleting user -> worker edge resets worker.can_manage_team = false.
	if err := st.DeleteEdge(edgeLeadWorker.ID); err != nil {
		t.Fatalf("DeleteEdge(user->worker): %v", err)
	}
	if ok, err := st.CanManageTeam("worker"); err != nil || ok {
		t.Fatalf("CanManageTeam(worker) after DeleteEdge = %v, %v; want false", ok, err)
	}
	g, err = st.GetGraph()
	if err != nil {
		t.Fatalf("GetGraph after DeleteEdge: %v", err)
	}
	for _, node := range g.Nodes {
		if node.ID == "worker" && node.CanManageTeam {
			t.Fatal("expected worker.CanManageTeam column to reset to false on DeleteEdge")
		}
	}

	// Missing DB path quietly returns false.
	if CanManageTeamFromDBPath(filepath.Join(t.TempDir(), "missing.db"), "lead") {
		t.Fatal("expected false for missing db path")
	}
}

func TestSubtreeMultiOrchestratorIsolationAndSharedSpecialists(t *testing.T) {
	st := newTestStore(t, "o1", "o2", "lead1", "dev1", "lead2", "dev2", "shared", "local_shared", "free")

	_, _ = st.CreateEdge(CreateEdgeInput{Parent: UserActorID, Child: "o1"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "o1", Child: "lead1"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "lead1", Child: "dev1"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "o1", Child: "local_shared"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "lead1", Child: "local_shared"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "o1", Child: "shared"})

	_, _ = st.CreateEdge(CreateEdgeInput{Parent: UserActorID, Child: "o2"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "o2", Child: "lead2"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "lead2", Child: "dev2"})
	_, _ = st.CreateEdge(CreateEdgeInput{Parent: "lead2", Child: "shared"})

	// SubtreeOf("o1") returns o1 + all descendants at any depth.
	sub, err := st.SubtreeOf("o1")
	if err != nil {
		t.Fatalf("SubtreeOf(o1): %v", err)
	}
	for _, want := range []string{"o1", "lead1", "dev1", "local_shared", "shared"} {
		if !sub[want] {
			t.Fatalf("expected %q in SubtreeOf(o1), got %v", want, sub)
		}
	}
	for _, notWant := range []string{"user", "o2", "lead2", "dev2", "free"} {
		if sub[notWant] {
			t.Fatalf("did not expect %q in SubtreeOf(o1), got %v", notWant, sub)
		}
	}

	// IsOwnedByOtherOrchestrator for o1.
	ownedCases := map[string]bool{
		"o1":           false,
		"lead1":        false,
		"dev1":         false,
		"local_shared": false,
		"free":         false,
		"o2":           true,
		"lead2":        true,
		"dev2":         true,
		"shared":       true, // shared is also under o2 -> lead2 -> shared
	}
	for target, want := range ownedCases {
		got, err := st.IsOwnedByOtherOrchestrator("o1", target)
		if err != nil {
			t.Fatalf("IsOwnedByOtherOrchestrator(o1, %s): %v", target, err)
		}
		if got != want {
			t.Fatalf("IsOwnedByOtherOrchestrator(o1, %s) = %v, want %v", target, got, want)
		}
	}

	// HasManagerOutsideSubtree for o1 protects shared specialists & root-direct nodes.
	outsideCases := map[string]bool{
		"shared":       true,  // lead2 is outside SubtreeOf(o1)
		"o1":           true,  // user is outside SubtreeOf(o1)
		"o2":           true,  // user is outside SubtreeOf(o1)
		"lead1":        false, // only o1
		"dev1":         false, // only lead1
		"local_shared": false, // both o1 and lead1 are inside SubtreeOf(o1)
		"free":         false, // no managers
	}
	for target, want := range outsideCases {
		got, err := st.HasManagerOutsideSubtree("o1", target)
		if err != nil {
			t.Fatalf("HasManagerOutsideSubtree(o1, %s): %v", target, err)
		}
		if got != want {
			t.Fatalf("HasManagerOutsideSubtree(o1, %s) = %v, want %v", target, got, want)
		}
	}
}

func TestAutoPlaceChildNonOverlapping(t *testing.T) {
	st := newTestStore(t, "o1", "a", "b", "c", "d", "orphan1", "orphan2")

	if _, err := st.CreateEdge(CreateEdgeInput{Parent: UserActorID, Child: "o1"}); err != nil {
		t.Fatalf("CreateEdge user->o1: %v", err)
	}
	for _, child := range []string{"a", "b", "c", "d"} {
		if _, err := st.CreateEdge(CreateEdgeInput{Parent: "o1", Child: child}); err != nil {
			t.Fatalf("CreateEdge o1->%s: %v", child, err)
		}
	}
	if _, err := st.UpsertNode("orphan1", NodePatch{}); err != nil {
		t.Fatalf("UpsertNode orphan1: %v", err)
	}
	if _, err := st.UpsertNode("orphan2", NodePatch{}); err != nil {
		t.Fatalf("UpsertNode orphan2: %v", err)
	}

	g, err := st.GetGraph()
	if err != nil {
		t.Fatalf("GetGraph: %v", err)
	}
	byID := make(map[string]Node, len(g.Nodes))
	for _, n := range g.Nodes {
		byID[n.ID] = n
	}

	o1 := byID["o1"]
	if o1.Y != defaultUserY+autoPlaceStepY {
		t.Fatalf("o1.Y = %v, want %v", o1.Y, defaultUserY+autoPlaceStepY)
	}
	for _, child := range []string{"a", "b", "c", "d"} {
		cn := byID[child]
		if cn.Y != o1.Y+autoPlaceStepY {
			t.Fatalf("%s.Y = %v, want %v", child, cn.Y, o1.Y+autoPlaceStepY)
		}
		if cn.X < autoPlaceMinX {
			t.Fatalf("%s.X = %v, want >= %v", child, cn.X, autoPlaceMinX)
		}
	}

	// Ensure no two nodes overlap.
	for i := 0; i < len(g.Nodes); i++ {
		for j := i + 1; j < len(g.Nodes); j++ {
			a, b := g.Nodes[i], g.Nodes[j]
			dx := a.X - b.X
			if dx < 0 {
				dx = -dx
			}
			dy := a.Y - b.Y
			if dy < 0 {
				dy = -dy
			}
			if dx < autoPlaceMinDX && dy < autoPlaceMinDY {
				t.Fatalf("nodes %q (%v,%v) and %q (%v,%v) overlap", a.ID, a.X, a.Y, b.ID, b.X, b.Y)
			}
		}
	}

	// AutoPlaceChild returns a non-overlapping coordinate below o1.
	nx, ny, err := st.AutoPlaceChild("o1")
	if err != nil {
		t.Fatalf("AutoPlaceChild(o1): %v", err)
	}
	if ny != o1.Y+autoPlaceStepY {
		t.Fatalf("AutoPlaceChild(o1) y = %v, want %v", ny, o1.Y+autoPlaceStepY)
	}
	for _, existing := range g.Nodes {
		dx := existing.X - nx
		if dx < 0 {
			dx = -dx
		}
		dy := existing.Y - ny
		if dy < 0 {
			dy = -dy
		}
		if dx < autoPlaceMinDX && dy < autoPlaceMinDY {
			t.Fatalf("AutoPlaceChild(o1) (%v,%v) overlaps %q (%v,%v)", nx, ny, existing.ID, existing.X, existing.Y)
		}
	}
}

func TestEmitExternalEventAndStoreMutationEvents(t *testing.T) {
	st := newTestStore(t, "o1")

	// Add kanban_events table to verify transactional outbox writes.
	if _, err := st.db.Exec(`
		CREATE TABLE IF NOT EXISTS kanban_events (
			seq          INTEGER PRIMARY KEY AUTOINCREMENT,
			kind         TEXT    NOT NULL,
			project_id   TEXT    NOT NULL DEFAULT '',
			card_seq     INTEGER NOT NULL DEFAULT 0,
			payload_json TEXT    NOT NULL DEFAULT '{}',
			created_at   TEXT    NOT NULL
		)`); err != nil {
		t.Fatalf("create kanban_events: %v", err)
	}

	if _, err := st.CreateEdge(CreateEdgeInput{Parent: UserActorID, Child: "o1"}); err != nil {
		t.Fatalf("CreateEdge: %v", err)
	}
	if err := EmitExternalEvent(st.db, "agent.updated"); err != nil {
		t.Fatalf("EmitExternalEvent: %v", err)
	}

	rows, err := st.db.Query(`SELECT kind FROM kanban_events ORDER BY seq ASC`)
	if err != nil {
		t.Fatalf("query kanban_events: %v", err)
	}
	defer rows.Close()
	var kinds []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatalf("scan kind: %v", err)
		}
		kinds = append(kinds, k)
	}
	if len(kinds) != 2 || kinds[0] != "team.updated" || kinds[1] != "agent.updated" {
		t.Fatalf("recorded kinds = %v, want [team.updated agent.updated]", kinds)
	}
}
