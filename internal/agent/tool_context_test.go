package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"myaaw/internal/agent/tools"
	"myaaw/internal/agentdir"
	"myaaw/internal/provider"
	"myaaw/internal/teams"
)

type contextProbeTool struct {
	callID string
	marker string
}

func (p *contextProbeTool) CallTool(arguments string, tctx *tools.ToolsContext) string {
	return p.CallToolContext(context.Background(), arguments, tctx)
}

func (p *contextProbeTool) CallToolContext(ctx context.Context, _ string, _ *tools.ToolsContext) string {
	p.callID = ToolCallIDFromContext(ctx)
	p.marker, _ = ctx.Value(probeMarkerKey{}).(string)
	return "probe ok"
}

func (p *contextProbeTool) ToolDefinition() []byte {
	return []byte(`{"type":"function","function":{"name":"context_probe","parameters":{"type":"object","properties":{"x":{"type":"string"}}}}}`)
}

type probeMarkerKey struct{}

func TestToolExecutionExposesTheCallIDInContext(t *testing.T) {
	probe := &contextProbeTool{}
	tools.Register("context_probe", probe)
	t.Cleanup(func() { tools.ClearRegistryKey("context_probe") })

	prov := &scriptedProvider{turns: []provider.Message{
		{
			Role:      "assistant",
			ToolCalls: []provider.ToolCall{toolCall("call_ctx", "context_probe", `{"x":"1"}`)},
		},
		{Role: "assistant", Content: "done"},
	}}

	a := NewAgent(prov)
	ctx := context.WithValue(context.Background(), probeMarkerKey{}, "kept")
	if _, err := a.RunEvents(ctx, RunConfig{Model: "test-model", MaxIterations: 3},
		[]provider.Message{{Role: "user", Content: "go"}}, nil); err != nil {
		t.Fatalf("run: %v", err)
	}

	if probe.callID != "call_ctx" {
		t.Fatalf("tool saw call id %q, want call_ctx", probe.callID)
	}
	if probe.marker != "kept" {
		t.Fatalf("tool ctx lost the caller's values: %q", probe.marker)
	}
}

func TestToolCallIDFromContextIsEmptyWithoutACall(t *testing.T) {
	if got := ToolCallIDFromContext(context.Background()); got != "" {
		t.Fatalf("call id = %q, want empty", got)
	}
	// A nil context is intentional: the helper must tolerate callers that pass one.
	var nilContext context.Context
	if got := ToolCallIDFromContext(nilContext); got != "" {
		t.Fatalf("call id = %q, want empty", got)
	}
}

type stubTeamsTool struct{}

func (s *stubTeamsTool) CallTool(_ string, _ *tools.ToolsContext) string { return "ok" }
func (s *stubTeamsTool) ToolDefinition() []byte {
	return []byte(`{"type":"function","function":{"name":"teams","parameters":{"type":"object","properties":{"action":{"type":"string"}}}}}`)
}

func TestBuildToolsGatesTeamsByRootPermission(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	prevActive := agentdir.Active()
	t.Cleanup(func() { agentdir.SetActive(prevActive) })

	tools.RegisterBuiltin("teams", &stubTeamsTool{})
	t.Cleanup(func() { tools.ClearRegistryKey("teams") })

	// A stale {"teams": false} in tools.json must not hide teams from an eligible Root-direct orchestrator.
	tools.ApplyBuiltinToolsFilter(map[string]bool{"teams": false})

	cpdbPath, err := agentdir.ControlPlaneDBPath()
	if err != nil {
		t.Fatalf("ControlPlaneDBPath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(cpdbPath), 0o700); err != nil {
		t.Fatalf("mkdir controlplane dir: %v", err)
	}
	st, err := teams.OpenDefault()
	if err != nil {
		t.Fatalf("teams.OpenDefault: %v", err)
	}
	st.SetAgentExistsValidator(func(string) bool { return true })
	if _, err := st.CreateEdge(teams.CreateEdgeInput{Parent: "user", Child: "orch", Label: "Lead"}); err != nil {
		st.Close()
		t.Fatalf("CreateEdge user->orch: %v", err)
	}
	if _, err := st.CreateEdge(teams.CreateEdgeInput{Parent: "orch", Child: "worker", Label: "Dev"}); err != nil {
		st.Close()
		t.Fatalf("CreateEdge orch->worker: %v", err)
	}
	st.Close()

	hasTeams := func(agentName string) bool {
		agentdir.SetActive(agentName)
		for _, tool := range buildTools(nil, &tools.ToolsContext{}) {
			if tool.Name() == "teams" {
				return true
			}
		}
		return false
	}

	if hasTeams("worker") {
		t.Fatal("non-root worker must not see teams tool in buildTools")
	}
	if !hasTeams("orch") {
		t.Fatal("root-direct orch with can_manage_team=1 should see teams tool in buildTools")
	}

	st, err = teams.OpenDefault()
	if err != nil {
		t.Fatalf("reopen teams store: %v", err)
	}
	st.SetAgentExistsValidator(func(string) bool { return true })
	fls := false
	if _, err := st.UpsertNode("orch", teams.NodePatch{CanManageTeam: &fls}); err != nil {
		st.Close()
		t.Fatalf("disable can_manage_team: %v", err)
	}
	st.Close()

	if hasTeams("orch") {
		t.Fatal("disabled orch must not see teams tool in buildTools")
	}
}
