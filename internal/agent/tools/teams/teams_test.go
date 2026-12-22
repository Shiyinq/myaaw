package teams

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agentruntime "myaaw/internal/agent/runtime"
	"myaaw/internal/agent/tools"
	"myaaw/internal/agentdir"
	"myaaw/internal/config"
	kstore "myaaw/internal/kanban"
	"myaaw/internal/onboard"
	"myaaw/internal/services/controlplane/service"
	tstore "myaaw/internal/teams"
)

type testEnv struct {
	home     string
	cpdbPath string
	tool     *TeamsTool
	caller   string
	started  []string
	stopped  []string
	restarted []string
	startErr error
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	prevActive := agentdir.Active()
	t.Cleanup(func() { agentdir.SetActive(prevActive) })

	// Initialize default agent + orchestrator O1 + peer orchestrator O2 + specialists.
	for _, name := range []string{"default", "orch", "other_orch", "sub1", "grand1", "sub2", "shared", "free_agent"} {
		if _, err := onboard.Initialize(name, false); err != nil {
			t.Fatalf("initialize %s: %v", name, err)
		}
	}

	// Give orch a configured native provider AND a Telegram channel token so we
	// can prove clone_provider_from copies ONLY the provider and NEVER channels/secrets.
	orchCfgPath, err := agentdir.ConfigPath("orch")
	if err != nil {
		t.Fatalf("orch config path: %v", err)
	}
	orchCfg, err := onboard.LoadConfig(orchCfgPath)
	if err != nil {
		t.Fatalf("load orch config: %v", err)
	}
	orchCfg.DefaultProvider = "deepseek"
	orchCfg.Providers = map[string]config.ProviderConfig{
		"deepseek": {
			Type:          "openai",
			BaseURL:       "https://api.deepseek.com",
			APIKey:        "sk-super-secret-orch-key-1234567890",
			DefaultModel:  "deepseek-chat",
			ThinkingLevel: "medium",
		},
	}
	orchCfg.Channels.Telegram = &config.ChannelConfig{
		Active: true,
		Token:  "123456:TELEGRAM-SECRET-TOKEN-DO-NOT-COPY",
		Mode:   "polling",
	}
	orchBytes, err := json.MarshalIndent(orchCfg, "", "    ")
	if err != nil {
		t.Fatalf("marshal orch config: %v", err)
	}
	if err := config.WriteConfigAtomic(orchCfgPath, orchBytes); err != nil {
		t.Fatalf("write orch config: %v", err)
	}

	// Initialize full controlplane.db schema (v14: teams + kanban + runtime_defaults).
	cpdb, err := service.OpenControlPlaneDB()
	if err != nil {
		t.Fatalf("OpenControlPlaneDB: %v", err)
	}
	cpdbPath, err := agentdir.ControlPlaneDBPath()
	if err != nil {
		cpdb.Close()
		t.Fatalf("ControlPlaneDBPath: %v", err)
	}

	ts := tstore.NewStore(cpdb.DB())
	mustEdge := func(parent, child, label string) {
		if _, err := ts.CreateEdge(tstore.CreateEdgeInput{
			Parent: parent,
			Child:  child,
			Label:  label,
		}); err != nil {
			cpdb.Close()
			t.Fatalf("CreateEdge %s -> %s: %v", parent, child, err)
		}
	}
	mustEdge("user", "orch", "Lead")
	mustEdge("user", "other_orch", "Peer Lead")
	mustEdge("orch", "sub1", "Dev")
	mustEdge("sub1", "grand1", "SubDev")
	mustEdge("other_orch", "sub2", "OtherDev")
	mustEdge("orch", "shared", "Shared")
	mustEdge("other_orch", "shared", "Shared")
	cpdb.Close()

	env := &testEnv{
		home:     home,
		cpdbPath: cpdbPath,
		caller:   "orch",
	}

	tool := NewTeamsTool()
	tool.callerFn = func() string { return env.caller }
	tool.serverStartFn = func(_ *service.ServerService, name string) error {
		env.started = append(env.started, name)
		return env.startErr
	}
	tool.serverStopFn = func(_ *service.ServerService, name string) error {
		env.stopped = append(env.stopped, name)
		return nil
	}
	tool.serverRestartFn = func(_ *service.ServerService, name string) error {
		env.restarted = append(env.restarted, name)
		return nil
	}
	tool.listRuntimesFn = func(_ context.Context, _ *service.ControlPlaneDB, _ *service.AgentService) (service.ManagedRuntimesResponse, error) {
		return service.ManagedRuntimesResponse{
			ManagementEnabled: true,
			Runtimes: []service.ManagedRuntimeView{
				{
					DetectedRuntime: agentruntime.DetectedRuntime{
						RuntimePreset: config.RuntimePreset{
							ID:    "codex",
							Type:  "codex",
							Label: "OpenAI Codex",
						},
						Installed: true,
						Version:   "0.1.0",
					},
					UsedByAgents: []string{},
				},
			},
		}, nil
	}
	tool.probeRuntimeOptsFn = func(_ context.Context, _ *service.ConfigService, in service.OnboardRuntimeInput) (agentruntime.RuntimeOptions, error) {
		return agentruntime.RuntimeOptions{
			RuntimeType:   "codex",
			RuntimePreset: in.Preset,
			Models: agentruntime.RuntimeOptionGroup{
				Current: "gpt-5.4",
				Options: []agentruntime.RuntimeOptionItem{{Value: "gpt-5.4", Label: "GPT-5.4", ThinkingLevels: []string{"low", "medium", "high"}}},
			},
		}, nil
	}
	env.tool = tool
	return env
}

func (e *testEnv) call(t *testing.T, payload map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return e.tool.CallToolContext(context.Background(), string(raw), &tools.ToolsContext{})
}

func (e *testEnv) callJSON(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()
	out := e.call(t, payload)
	if strings.HasPrefix(out, "Error") {
		t.Fatalf("unexpected error for %v: %s", payload["action"], out)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("invalid JSON response for %v: %v\nraw: %s", payload["action"], err, out)
	}
	return m
}

func TestAuthorizationEnforcement(t *testing.T) {
	env := setupTestEnv(t)

	// Non-root agent is denied.
	env.caller = "sub1"
	out := env.call(t, map[string]any{"action": "list_agents"})
	if !strings.Contains(out, "permission denied") {
		t.Fatalf("expected permission denied for non-root agent, got: %s", out)
	}

	// Default unattached agent is denied.
	env.caller = "default"
	out = env.call(t, map[string]any{"action": "get_team_graph"})
	if !strings.Contains(out, "permission denied") {
		t.Fatalf("expected permission denied for default agent, got: %s", out)
	}

	// Root-direct agent works while can_manage_team == true.
	env.caller = "orch"
	res := env.callJSON(t, map[string]any{"action": "get_team_graph"})
	if res["diagram_id"] != tstore.DefaultDiagramID {
		t.Fatalf("unexpected diagram_id: %v", res["diagram_id"])
	}

	// Toggling can_manage_team OFF in DB immediately blocks execution on next call.
	ts, err := tstore.OpenDefault()
	if err != nil {
		t.Fatalf("OpenDefault: %v", err)
	}
	fls := false
	if _, err := ts.UpsertNode("orch", tstore.NodePatch{CanManageTeam: &fls}); err != nil {
		ts.Close()
		t.Fatalf("disable can_manage_team: %v", err)
	}
	ts.Close()

	out = env.call(t, map[string]any{"action": "list_agents"})
	if !strings.Contains(out, "permission denied") {
		t.Fatalf("expected immediate permission denied after disabling can_manage_team, got: %s", out)
	}
}

func TestInspectActionsAndSecretMasking(t *testing.T) {
	env := setupTestEnv(t)

	// list_agents must mask secrets and report team relationships.
	rawList := env.call(t, map[string]any{"action": "list_agents"})
	if strings.Contains(rawList, "sk-super-secret") || strings.Contains(rawList, "TELEGRAM-SECRET") {
		t.Fatalf("secret leaked in list_agents: %s", rawList)
	}
	var listRes struct {
		Caller string          `json:"caller"`
		Agents []agentListItem `json:"agents"`
	}
	if err := json.Unmarshal([]byte(rawList), &listRes); err != nil {
		t.Fatalf("parse list_agents: %v", err)
	}
	foundOrch := false
	for _, a := range listRes.Agents {
		if a.Name == "orch" {
			foundOrch = true
			if a.DefaultProvider != "deepseek" || a.DefaultModel != "deepseek-chat" {
				t.Fatalf("orch provider/model = %s/%s", a.DefaultProvider, a.DefaultModel)
			}
			if !a.InTeam || !a.CanManageTeam {
				t.Fatalf("expected orch in_team & can_manage_team, got %+v", a)
			}
			if len(a.Providers) != 1 || !a.Providers[0].Configured {
				t.Fatalf("expected 1 configured masked provider, got %+v", a.Providers)
			}
		}
	}
	if !foundOrch {
		t.Fatalf("orch missing from list_agents")
	}

	// get_agent must mask secrets and omit Telegram token.
	rawGet := env.call(t, map[string]any{"action": "get_agent", "name": "orch"})
	if strings.Contains(rawGet, "sk-super-secret") || strings.Contains(rawGet, "TELEGRAM-SECRET") {
		t.Fatalf("secret leaked in get_agent: %s", rawGet)
	}

	// list_capabilities must exclude restricted tools ('teams', 'computer').
	capRes := env.callJSON(t, map[string]any{"action": "list_capabilities"})
	rawTools, _ := json.Marshal(capRes["tools"])
	var selectable []struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(rawTools, &selectable)
	for _, bt := range selectable {
		if bt.Name == "teams" || bt.Name == "computer" {
			t.Fatalf("restricted tool %q must not appear in list_capabilities", bt.Name)
		}
	}
	if capRes["core_coding_tools"] == nil || capRes["agent_colors"] == nil {
		t.Fatalf("missing core_coding_tools or agent_colors in list_capabilities")
	}

	// probe_runtime_options succeeds and rejects raw api_key.
	probeRes := env.callJSON(t, map[string]any{"action": "probe_runtime_options", "preset": "codex"})
	modelsObj, _ := probeRes["models"].(map[string]any)
	if probeRes["runtime_preset"] != "codex" || modelsObj["current"] != "gpt-5.4" {
		t.Fatalf("unexpected probe_runtime_options result: %v", probeRes)
	}
	if errOut := env.call(t, map[string]any{"action": "probe_runtime_options", "preset": "codex", "api_key": "sk-bad"}); !strings.Contains(errOut, "not allowed") {
		t.Fatalf("expected api_key rejection, got: %s", errOut)
	}
}

func TestCreateAgentProvisioningAndIsolation(t *testing.T) {
	env := setupTestEnv(t)

	// Guardrail checks: reject raw api_key, channels, approvals, restricted tools, SECURITY.md, user parent.
	badPayloads := []struct {
		desc    string
		payload map[string]any
		wantErr string
	}{
		{"raw provider api_key", map[string]any{"action": "create_agent", "name": "bad1", "provider": map[string]any{"type": "openai", "api_key": "sk-123"}}, "api_key"},
		{"runtime command override", map[string]any{"action": "create_agent", "name": "bad1b", "runtime": map[string]any{"preset": "codex", "command": "/bin/sh"}}, "runtime.command"},
		{"runtime args override", map[string]any{"action": "create_agent", "name": "bad1c", "runtime": map[string]any{"preset": "codex", "args": []string{"-c", "id"}}}, "runtime.args"},
		{"runtime permission_mode override", map[string]any{"action": "create_agent", "name": "bad1d", "runtime": map[string]any{"preset": "codex", "permission_mode": "auto"}}, "runtime.permission_mode"},
		{"channels injection", map[string]any{"action": "create_agent", "name": "bad2", "channels": map[string]any{"telegram_token": "tok"}}, "not allowed"},
		{"approvals override", map[string]any{"action": "create_agent", "name": "bad3", "approvals": map[string]any{"mode": "off"}}, "not allowed"},
		{"enable teams", map[string]any{"action": "create_agent", "name": "bad4", "enable_tools": []string{"teams"}}, "restricted"},
		{"enable computer", map[string]any{"action": "create_agent", "name": "bad5", "enable_tools": []string{"computer"}}, "restricted"},
		{"SECURITY.md write", map[string]any{"action": "create_agent", "name": "bad6", "context_files": map[string]string{"SECURITY.md": "hacked"}}, "protected"},
		{"BOOTSTRAP.md write", map[string]any{"action": "create_agent", "name": "bad7", "context_files": map[string]string{"BOOTSTRAP.md": "hacked"}}, "protected"},
		{"user parent escalation", map[string]any{"action": "create_agent", "name": "bad8", "add_to_team": map[string]any{"parent": "user"}}, "cannot be 'user'"},
		{"external parent", map[string]any{"action": "create_agent", "name": "bad9", "add_to_team": map[string]any{"parent": "other_orch"}}, "outside your team subtree"},
	}
	for _, tc := range badPayloads {
		out := env.call(t, tc.payload)
		if !strings.HasPrefix(out, "Error") || !strings.Contains(strings.ToLower(out), strings.ToLower(tc.wantErr)) {
			t.Fatalf("case %q: expected error containing %q, got: %s", tc.desc, tc.wantErr, out)
		}
		if name, _ := tc.payload["name"].(string); name != "" && agentdir.AgentInitialized(name) {
			t.Fatalf("case %q: failed create must not leave agent %q behind", tc.desc, name)
		}
	}

	// Happy path one-shot create: clone_provider_from + enable_tools + skills + context_files + add_to_team + auto_start.
	out := env.call(t, map[string]any{
		"action":              "create_agent",
		"name":                "researcher",
		"clone_provider_from": "orch",
		"provider":            map[string]any{"model": "deepseek-reasoner", "thinking_level": "high"},
		"agent_color":         "violet",
		"enable_tools":        []string{"filesystem", "kanban"},
		"skills":              []string{},
		"context_files": map[string]string{
			"SOUL.md":   "# Soul\n\nEvidence-first researcher.\n",
			"AGENTS.md": "# Agents\n\nVerify sources.\n",
		},
		"auto_start": true,
		"add_to_team": map[string]any{
			"label":        "Researcher",
			"hint":         "Research & synthesis",
			"instructions": "Cite all file paths.",
		},
	})
	if strings.HasPrefix(out, "Error") {
		t.Fatalf("create_agent failed: %s", out)
	}
	if strings.Contains(out, "sk-super-secret") || strings.Contains(out, "TELEGRAM-SECRET") {
		t.Fatalf("secret leaked in create_agent response: %s", out)
	}

	// Verify provider cloned server-side, model overridden, NO Telegram channel leaked.
	resCfgPath, _ := agentdir.ConfigPath("researcher")
	resCfg, err := config.LoadConfigFile(resCfgPath)
	if err != nil {
		t.Fatalf("load researcher config: %v", err)
	}
	pc, ok := resCfg.Providers["deepseek"]
	if !ok || pc.APIKey != "sk-super-secret-orch-key-1234567890" || pc.DefaultModel != "deepseek-reasoner" || pc.ThinkingLevel != "high" {
		t.Fatalf("unexpected cloned provider: %+v", pc)
	}
	if resCfg.Channels.Telegram != nil && (resCfg.Channels.Telegram.Active || resCfg.Channels.Telegram.Token != "") {
		t.Fatalf("Telegram channel leaked to cloned agent: %+v", resCfg.Channels.Telegram)
	}

	// Verify A2A_TOKEN generated & bidirectional contacts.json sync.
	resEnvPath, _ := agentdir.EnvPath("researcher")
	envData, err := os.ReadFile(resEnvPath)
	if err != nil || !strings.Contains(string(envData), "A2A_TOKEN=") {
		t.Fatalf("expected A2A_TOKEN in researcher .env, err=%v", err)
	}
	orchContactsPath, _ := agentdir.ContactsPath("orch")
	contactsData, err := os.ReadFile(orchContactsPath)
	if err != nil || !strings.Contains(string(contactsData), "researcher") {
		t.Fatalf("expected researcher synced into orch contacts.json, err=%v data=%s", err, string(contactsData))
	}

	// Verify enable_tools allowlist enabled only filesystem & kanban, disabled bash,
	// omitted "teams" from ToolsService.List (non-Root specialist), AND left "teams"
	// unset/enabled in tools.json so promoting to Root later works immediately.
	tv, err := service.NewToolsService().List("researcher")
	if err != nil {
		t.Fatalf("list researcher tools: %v", err)
	}
	toolState := map[string]bool{}
	enabledCount := 0
	for _, bt := range tv.Builtin {
		toolState[bt.Name] = bt.Enabled
		if bt.Enabled {
			enabledCount++
		}
	}
	if !toolState["filesystem"] || !toolState["kanban"] {
		t.Fatalf("expected filesystem & kanban enabled, got %+v", toolState)
	}
	if toolState["bash"] {
		t.Fatalf("expected bash disabled by allowlist, got %+v", toolState)
	}
	if _, listed := toolState["teams"]; listed {
		t.Fatalf("non-root researcher must not have teams listed in ToolsService.List, got %+v", toolState)
	}
	if enabledCount != 2 {
		t.Fatalf("expected exact enabledCount=2 (filesystem, kanban), got %d (%+v)", enabledCount, toolState)
	}
	resToolsDir, _ := agentdir.ToolsDir("researcher")
	rawToolsBytes, err := os.ReadFile(filepath.Join(resToolsDir, "tools.json"))
	if err != nil {
		t.Fatalf("read researcher tools.json: %v", err)
	}
	var parsedTools struct {
		BuiltinTools map[string]bool `json:"builtin_tools"`
	}
	if err := json.Unmarshal(rawToolsBytes, &parsedTools); err != nil {
		t.Fatalf("parse researcher tools.json: %v", err)
	}
	if v, ok := parsedTools.BuiltinTools["teams"]; ok && !v {
		t.Fatalf("expected teams not explicitly disabled in tools.json, got %+v", parsedTools.BuiltinTools)
	}

	// Verify context_files written and auto_start called.
	soul, err := service.NewFileService().ReadContext("researcher", "SOUL.md")
	if err != nil || !strings.Contains(soul.Content, "Evidence-first researcher") {
		t.Fatalf("expected SOUL.md written, err=%v content=%q", err, soul.Content)
	}
	if len(env.started) != 1 || env.started[0] != "researcher" {
		t.Fatalf("expected auto_start for researcher, started=%v", env.started)
	}

	// Verify team edge orch -> researcher created and can_manage_team == false.
	ts, _ := tstore.OpenDefault()
	defer ts.Close()
	canManage, _ := ts.CanManageTeam("researcher")
	if canManage {
		t.Fatalf("newly created specialist must not have can_manage_team")
	}
	subtree, _ := ts.SubtreeOf("orch")
	if !subtree["researcher"] {
		t.Fatalf("researcher missing from orch subtree: %+v", subtree)
	}

	// Verify agent.updated event emitted into kanban_events.
	ks, err := kstore.OpenDefault()
	if err != nil {
		t.Fatalf("open kanban store: %v", err)
	}
	defer ks.Close()
	events, err := ks.PollEventsSince(0, 100)
	if err != nil {
		t.Fatalf("PollEventsSince: %v", err)
	}
	foundAgentUpdated := false
	for _, ev := range events {
		if ev.Kind == "agent.updated" {
			foundAgentUpdated = true
			break
		}
	}
	if !foundAgentUpdated {
		t.Fatalf("expected agent.updated event in kanban_events, got %+v", events)
	}
}

func TestUpdateToolsSkillsAndContextProtection(t *testing.T) {
	env := setupTestEnv(t)

	// update_agent_tools: hard-block teams and computer; allow normal tools.
	for _, restricted := range []string{"teams", "computer"} {
		if out := env.call(t, map[string]any{
			"action":        "update_agent_tools",
			"name":          "sub1",
			"builtin_tools": map[string]bool{restricted: true},
		}); !strings.Contains(out, "restricted") {
			t.Fatalf("expected restricted error for %s, got: %s", restricted, out)
		}
	}
	env.callJSON(t, map[string]any{
		"action":        "update_agent_tools",
		"name":          "sub1",
		"builtin_tools": map[string]bool{"bash": false, "python": true},
	})
	tv, _ := service.NewToolsService().List("sub1")
	for _, bt := range tv.Builtin {
		if bt.Name == "bash" && bt.Enabled {
			t.Fatalf("expected bash disabled on sub1")
		}
		if bt.Name == "python" && !bt.Enabled {
			t.Fatalf("expected python enabled on sub1")
		}
	}

	// update_agent_skills: both enable_skills whitelist and skills map (if built-in skills exist).
	builtins := onboard.BuiltinSkillNames()
	if len(builtins) > 0 {
		first := builtins[0]
		env.callJSON(t, map[string]any{
			"action":        "update_agent_skills",
			"name":          "sub1",
			"enable_skills": []string{first},
		})
		sks, _ := service.NewSkillService().List("sub1")
		foundEnabled := false
		for _, s := range sks {
			if s.Name == first && s.Enabled {
				foundEnabled = true
			}
		}
		if !foundEnabled {
			t.Fatalf("expected built-in skill %q enabled via enable_skills", first)
		}
		// Disable via polymorphic skills map.
		env.callJSON(t, map[string]any{
			"action": "update_agent_skills",
			"name":   "sub1",
			"skills": map[string]bool{first: false},
		})
		sks, _ = service.NewSkillService().List("sub1")
		for _, s := range sks {
			if s.Name == first && s.Enabled {
				t.Fatalf("expected skill %q disabled via skills map", first)
			}
		}
	}

	// Context .md protection: SECURITY.md and BOOTSTRAP.md omitted from list and blocked on read/write.
	sub1Home, _ := agentdir.Home("sub1")
	_ = os.WriteFile(filepath.Join(sub1Home, "BOOTSTRAP.md"), []byte("boot"), 0o644)

	listCtx := env.call(t, map[string]any{"action": "list_agent_context", "name": "sub1"})
	if strings.Contains(listCtx, "SECURITY.md") || strings.Contains(listCtx, "BOOTSTRAP.md") {
		t.Fatalf("SECURITY.md / BOOTSTRAP.md must be omitted from list_agent_context: %s", listCtx)
	}
	for _, blocked := range []string{"SECURITY.md", "security.md", "BOOTSTRAP.md", "../config/config.json", "memory/../../.env"} {
		if out := env.call(t, map[string]any{"action": "read_agent_context", "name": "sub1", "path": blocked}); !strings.HasPrefix(out, "Error") {
			t.Fatalf("read_agent_context(%q) should fail, got: %s", blocked, out)
		}
		if out := env.call(t, map[string]any{"action": "write_agent_context", "name": "sub1", "path": blocked, "content": "x"}); !strings.HasPrefix(out, "Error") {
			t.Fatalf("write_agent_context(%q) should fail, got: %s", blocked, out)
		}
	}

	// Write replace & append on allowed file.
	env.callJSON(t, map[string]any{
		"action":  "write_agent_context",
		"name":    "sub1",
		"path":    "SOUL.md",
		"mode":    "replace",
		"content": "Line 1\n",
	})
	env.callJSON(t, map[string]any{
		"action":  "write_agent_context",
		"name":    "sub1",
		"path":    "SOUL.md",
		"mode":    "append",
		"content": "Line 2\n",
	})
	readRes := env.callJSON(t, map[string]any{"action": "read_agent_context", "name": "sub1", "path": "SOUL.md"})
	if readRes["content"] != "Line 1\nLine 2\n" {
		t.Fatalf("unexpected SOUL.md content: %q", readRes["content"])
	}

	// Cannot write context of another orchestrator's subordinate.
	if out := env.call(t, map[string]any{
		"action":  "write_agent_context",
		"name":    "sub2",
		"path":    "SOUL.md",
		"content": "hijacked",
	}); !strings.Contains(out, "another orchestrator") {
		t.Fatalf("expected cross-orchestrator write denial, got: %s", out)
	}
}

func TestLifecycleAndDeleteGuards(t *testing.T) {
	env := setupTestEnv(t)

	// Cannot self-mutate ANY agent or team-node setting (anti-privilege-escalation:
	// an orchestrator must never re-enable disabled tools on itself or overwrite its
	// own runtime/context/instructions/concurrency).
	selfMutations := []struct {
		desc    string
		payload map[string]any
	}{
		{"update_agent self", map[string]any{"action": "update_agent", "name": "orch", "agent_color": "violet"}},
		{"update_agent_tools self", map[string]any{"action": "update_agent_tools", "name": "orch", "builtin_tools": map[string]bool{"bash": true}}},
		{"update_agent_skills self", map[string]any{"action": "update_agent_skills", "name": "orch", "enable_skills": []string{}}},
		{"start_agent self", map[string]any{"action": "start_agent", "name": "orch"}},
		{"stop_agent self", map[string]any{"action": "stop_agent", "name": "orch"}},
		{"restart_agent self", map[string]any{"action": "restart_agent", "name": "orch"}},
		{"delete_agent self", map[string]any{"action": "delete_agent", "name": "orch"}},
		{"write_agent_context self", map[string]any{"action": "write_agent_context", "name": "orch", "path": "SOUL.md", "content": "hijack"}},
		{"add_team_node self", map[string]any{"action": "add_team_node", "agent_name": "orch", "instructions": "override"}},
		{"update_team_node self", map[string]any{"action": "update_team_node", "agent_name": "orch", "instructions": "override"}},
		{"remove_team_node self", map[string]any{"action": "remove_team_node", "agent_name": "orch"}},
	}
	for _, tc := range selfMutations {
		if out := env.call(t, tc.payload); !strings.HasPrefix(out, "Error") || (!strings.Contains(out, "yourself") && !strings.Contains(out, "your own")) {
			t.Fatalf("%s must fail with self-protection error, got: %s", tc.desc, out)
		}
	}

	// update_agent also rejects runtime.command / runtime.args / runtime.permission_mode overrides.
	for _, tc := range []struct {
		desc    string
		runtime map[string]any
		wantErr string
	}{
		{"command", map[string]any{"preset": "codex", "command": "/bin/sh"}, "runtime.command"},
		{"args", map[string]any{"preset": "codex", "args": []string{"-c", "id"}}, "runtime.args"},
		{"permission_mode", map[string]any{"preset": "codex", "permission_mode": "auto"}, "runtime.permission_mode"},
	} {
		if out := env.call(t, map[string]any{"action": "update_agent", "name": "sub1", "runtime": tc.runtime}); !strings.Contains(out, tc.wantErr) {
			t.Fatalf("update_agent %s override must fail with %q, got: %s", tc.desc, tc.wantErr, out)
		}
	}

	// Cannot stop/restart/delete peer orchestrator or peer's subordinate or shared specialist or default.
	for _, target := range []string{"default", "other_orch", "sub2", "shared"} {
		if out := env.call(t, map[string]any{"action": "delete_agent", "name": target}); !strings.HasPrefix(out, "Error") {
			t.Fatalf("delete_agent(%q) must fail, got: %s", target, out)
		}
	}

	// Can start/stop/restart subordinate in own subtree.
	env.callJSON(t, map[string]any{"action": "start_agent", "name": "sub1"})
	env.callJSON(t, map[string]any{"action": "stop_agent", "name": "sub1"})
	env.callJSON(t, map[string]any{"action": "restart_agent", "name": "sub1"})
	if len(env.started) != 1 || len(env.stopped) != 1 || len(env.restarted) != 1 {
		t.Fatalf("lifecycle hooks mismatch: started=%v stopped=%v restarted=%v", env.started, env.stopped, env.restarted)
	}

	// Can delete subordinate in own subtree; removes directory + team node/edges.
	env.callJSON(t, map[string]any{"action": "delete_agent", "name": "grand1"})
	if agentdir.AgentInitialized("grand1") {
		t.Fatalf("grand1 should have been deleted from disk")
	}
	ts, _ := tstore.OpenDefault()
	defer ts.Close()
	g, _ := ts.GetGraph()
	if graphHasNode(g, "grand1") {
		t.Fatalf("grand1 should have been removed from team graph")
	}
}

func TestTeamGraphMultiOrchestratorIsolation(t *testing.T) {
	env := setupTestEnv(t)

	// Forbid editing user node or can_manage_team.
	if out := env.call(t, map[string]any{"action": "update_team_node", "agent_name": "user", "instructions": "x"}); !strings.HasPrefix(out, "Error") {
		t.Fatalf("updating user node must fail: %s", out)
	}
	if out := env.call(t, map[string]any{"action": "update_team_node", "agent_name": "sub1", "can_manage_team": true, "instructions": "x"}); !strings.Contains(out, "not allowed") {
		t.Fatalf("setting can_manage_team must fail: %s", out)
	}

	// Forbid adding user -> free_agent edge or attaching other_orch's subordinate.
	if out := env.call(t, map[string]any{"action": "add_team_edge", "parent": "user", "child": "free_agent"}); !strings.HasPrefix(out, "Error") {
		t.Fatalf("user -> child edge must fail: %s", out)
	}
	if out := env.call(t, map[string]any{"action": "add_team_edge", "parent": "orch", "child": "sub2"}); !strings.Contains(out, "another orchestrator") {
		t.Fatalf("attaching other orchestrator's child must fail: %s", out)
	}
	if out := env.call(t, map[string]any{"action": "add_team_edge", "parent": "other_orch", "child": "free_agent"}); !strings.Contains(out, "outside your team subtree") {
		t.Fatalf("adding edge from other_orch must fail: %s", out)
	}

	// Valid: attach free_agent under sub1 (deep subtree), update node & edge, then remove.
	edgeRes := env.callJSON(t, map[string]any{
		"action": "add_team_edge",
		"parent": "sub1",
		"child":  "free_agent",
		"label":  "Helper",
		"hint":   "Assists sub1",
	})
	edgeObj := edgeRes["edge"].(map[string]any)
	edgeID := edgeObj["id"].(string)

	env.callJSON(t, map[string]any{
		"action":               "update_team_node",
		"agent_name":           "free_agent",
		"instructions":         "Be fast",
		"max_concurrent_cards": 3,
	})
	env.callJSON(t, map[string]any{
		"action":  "update_team_edge",
		"edge_id": edgeID,
		"label":   "Specialist",
	})

	// Shared specialist: remove_team_node MUST fail, while remove_team_edge on orch -> shared MUST succeed.
	if out := env.call(t, map[string]any{"action": "remove_team_node", "agent_name": "shared"}); !strings.Contains(out, "manager outside your subtree") {
		t.Fatalf("remove_team_node on shared specialist must fail, got: %s", out)
	}
	ts, _ := tstore.OpenDefault()
	g, _ := ts.GetGraph()
	var orchSharedEdge, userOrchEdge, otherSub2Edge string
	for _, e := range g.Edges {
		if e.Parent == "orch" && e.Child == "shared" {
			orchSharedEdge = e.ID
		}
		if e.Parent == "user" && e.Child == "orch" {
			userOrchEdge = e.ID
		}
		if e.Parent == "other_orch" && e.Child == "sub2" {
			otherSub2Edge = e.ID
		}
	}
	ts.Close()

	// Cannot remove Root edge or another orchestrator's edge.
	if out := env.call(t, map[string]any{"action": "remove_team_edge", "edge_id": userOrchEdge}); !strings.HasPrefix(out, "Error") {
		t.Fatalf("removing user -> orch edge must fail: %s", out)
	}
	if out := env.call(t, map[string]any{"action": "remove_team_edge", "edge_id": otherSub2Edge}); !strings.Contains(out, "outside your team subtree") {
		t.Fatalf("removing other_orch -> sub2 edge must fail: %s", out)
	}

	// Can remove own orch -> shared edge without removing shared node.
	env.callJSON(t, map[string]any{"action": "remove_team_edge", "edge_id": orchSharedEdge})

	// Create an active Kanban card on free_agent so remove_team_node emits a warning.
	ks, err := kstore.OpenDefault()
	if err != nil {
		t.Fatalf("open kanban store: %v", err)
	}
	if _, err := ks.CreateCard("sub1", kstore.CreateCardInput{
		Title:    "Active task",
		Assignee: "free_agent",
	}); err != nil {
		ks.Close()
		t.Fatalf("CreateCard: %v", err)
	}
	ks.Close()

	rmRes := env.callJSON(t, map[string]any{"action": "remove_team_node", "agent_name": "free_agent"})
	warnings, _ := rmRes["warnings"].([]any)
	if len(warnings) == 0 || !strings.Contains(warnings[0].(string), "active Kanban card") {
		t.Fatalf("expected active Kanban card warning on remove_team_node, got: %+v", rmRes)
	}
}

func TestToolSchemaIncludesSwarmAliasGuidance(t *testing.T) {
	var def struct {
		Type     string `json:"type"`
		Function struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"function"`
	}
	raw := NewTeamsTool().ToolDefinition()
	if err := json.Unmarshal(raw, &def); err != nil {
		t.Fatalf("unmarshal toolSchema: %v", err)
	}
	if def.Function.Name != "teams" {
		t.Fatalf("function.name = %q, want teams", def.Function.Name)
	}
	lower := strings.ToLower(def.Function.Description)
	for _, want := range []string{"swarm", "agent swarm", "swarm agent"} {
		if !strings.Contains(lower, want) {
			t.Fatalf("toolSchema description missing %q: %q", want, def.Function.Description)
		}
	}
}
