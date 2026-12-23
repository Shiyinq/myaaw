package teams

import (
	"strings"
	"testing"
)

func TestRenderContextTeamManagementPromptGating(t *testing.T) {
	graph := Graph{
		DiagramID:                 DefaultDiagramID,
		DefaultMaxConcurrentCards: DefaultMaxConcurrentCards,
		Nodes: []Node{
			{ID: UserActorID, DisplayName: "Owner"},
			{ID: "orch", CanManageTeam: true},
			{ID: "muted", CanManageTeam: false},
			// Defense in depth: even if CanManageTeam were true on a non-root node,
			// the team management instruction must NOT be rendered.
			{ID: "worker", CanManageTeam: true},
		},
		Edges: []Edge{
			{ID: "e1", Parent: UserActorID, Child: "orch", Label: "Orchestrator"},
			{ID: "e2", Parent: UserActorID, Child: "muted", Label: "Advisor"},
			{ID: "e3", Parent: "orch", Child: "worker", Label: "Coder"},
		},
	}

	// Root-direct + CanManageTeam=true gets the concise teams tool instruction
	// including the "swarm" alias for Cockpit Team management.
	orchCtx := RenderContextFromGraph(graph, "orch")
	if !strings.Contains(orchCtx, "Team management:") ||
		!strings.Contains(orchCtx, "`teams`") ||
		!strings.Contains(orchCtx, "SECURITY.md") ||
		!strings.Contains(orchCtx, "BOOTSTRAP.md") ||
		!strings.Contains(orchCtx, `"swarm"`) ||
		!strings.Contains(orchCtx, `"swarm agent"`) ||
		!strings.Contains(orchCtx, `"agent swarm"`) ||
		!strings.Contains(orchCtx, "Cockpit Team") {
		t.Fatalf("expected team management + swarm alias instruction for root-direct enabled agent, got:\n%s", orchCtx)
	}
	if !strings.HasPrefix(orchCtx, "<team>\n") || !strings.HasSuffix(orchCtx, "</team>") {
		t.Fatalf("malformed <team> block:\n%s", orchCtx)
	}

	// Root-direct with CanManageTeam=false gets zero extra tokens.
	mutedCtx := RenderContextFromGraph(graph, "muted")
	if strings.Contains(mutedCtx, "Team management:") || strings.Contains(mutedCtx, "`teams`") || strings.Contains(mutedCtx, "swarm") {
		t.Fatalf("disabled root-direct agent must not receive team management instruction, got:\n%s", mutedCtx)
	}

	// Non-root agent gets zero extra tokens even if CanManageTeam=true in struct.
	workerCtx := RenderContextFromGraph(graph, "worker")
	if strings.Contains(workerCtx, "Team management:") || strings.Contains(workerCtx, "`teams`") || strings.Contains(workerCtx, "swarm") {
		t.Fatalf("non-root agent must not receive team management instruction, got:\n%s", workerCtx)
	}

	// Outsider agent gets empty context (0 tokens).
	if outsiderCtx := RenderContextFromGraph(graph, "outsider"); outsiderCtx != "" {
		t.Fatalf("outsider must receive empty context, got:\n%s", outsiderCtx)
	}
}
