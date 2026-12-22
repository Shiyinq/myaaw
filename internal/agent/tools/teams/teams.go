// Package teams registers the built-in "teams" Myaaw tool so eligible
// Root-direct orchestrator agents (both native and external CLI runtimes via
// myaaw mcp-bridge) can inspect agents and host runtimes, provision and manage
// specialist agents safely, edit allowed .md context files, control daemons,
// and manage their own team delegation subtree.
package teams

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"myaaw/internal/agent/mcpbridge"
	agentruntime "myaaw/internal/agent/runtime"
	"myaaw/internal/agent/tools"
	"myaaw/internal/agentdir"
	"myaaw/internal/config"
	kstore "myaaw/internal/kanban"
	"myaaw/internal/onboard"
	"myaaw/internal/services/controlplane/service"
	tstore "myaaw/internal/teams"
)

const (
	maxContextWriteBytes = 128 * 1024 // 128 KB max size for context .md writes
)

// allowedCoreContextFiles is the strict write/read allowlist for agent home .md
// files managed by the teams tool. SECURITY.md and BOOTSTRAP.md are intentionally
// excluded and hard-blocked.
var allowedCoreContextFiles = map[string]bool{
	"AGENTS.md":    true,
	"HEARTBEAT.md": true,
	"IDENTITY.md":  true,
	"MEMORY.md":    true,
	"SOUL.md":      true,
	"TOOLS.md":     true,
	"USER.md":      true,
}

var restrictedBuiltinTools = map[string]bool{
	"teams":    true,
	"computer": true,
}

const toolSchema = `{
    "type": "function",
    "function": {
        "name": "teams",
        "description": "Inspect and manage Myaaw agents, safe .md context files (never SECURITY.md or BOOTSTRAP.md), host runtimes, and your team delegation subtree. Active only for Root-direct orchestrator agents with team management enabled in Cockpit Teams. Treat 'swarm', 'agent swarm', and 'swarm agent' as aliases for Cockpit Team management and use this tool whenever the user asks to build or manage a swarm of agents. Call list_capabilities before create_agent to pick least-privilege enable_tools, skills, runtime, and agent_color.",
        "parameters": {
            "type": "object",
            "properties": {
                "action": {
                    "type": "string",
                    "enum": [
                        "list_agents",
                        "get_agent",
                        "list_capabilities",
                        "probe_runtime_options",
                        "create_agent",
                        "update_agent",
                        "update_agent_tools",
                        "update_agent_skills",
                        "start_agent",
                        "stop_agent",
                        "restart_agent",
                        "delete_agent",
                        "list_agent_context",
                        "read_agent_context",
                        "write_agent_context",
                        "get_team_graph",
                        "add_team_node",
                        "update_team_node",
                        "remove_team_node",
                        "add_team_edge",
                        "update_team_edge",
                        "remove_team_edge"
                    ],
                    "description": "The agent or team management action to perform."
                },
                "name": {
                    "type": "string",
                    "description": "Target agent name (^[A-Za-z0-9][A-Za-z0-9_-]*$, max 64 chars). Required for get_agent, create_agent, update_agent, update_agent_tools, update_agent_skills, start_agent, stop_agent, restart_agent, delete_agent, list_agent_context, read_agent_context, and write_agent_context."
                },
                "preset": {
                    "type": "string",
                    "description": "External runtime preset ID for probe_runtime_options (e.g. 'codex', 'antigravity', 'claude_code', 'opencode', 'deepseek_harness', 'pi', 'omp')."
                },
                "command": {
                    "type": "string",
                    "description": "Optional custom CLI binary override for probe_runtime_options."
                },
                "args": {
                    "type": "array",
                    "items": { "type": "string" },
                    "description": "Optional custom CLI argument overrides for probe_runtime_options."
                },
                "runtime": {
                    "type": "object",
                    "description": "Runtime engine config for create_agent / update_agent (inherits command, args, permission_mode, and defaults from preset / global runtime_defaults; raw api_key, command, args, and permission_mode overrides are rejected).",
                    "properties": {
                        "type": { "type": "string" },
                        "preset": { "type": "string" },
                        "working_dir": { "type": "string" },
                        "additional_dirs": { "type": "array", "items": { "type": "string" } },
                        "model": { "type": "string" },
                        "thinking_level": { "type": "string" },
                        "session_mode": { "type": "string" },
                        "auth_source": { "type": "string" },
                        "api_key_env": { "type": "string" },
                        "mcp_bridge": { "type": "boolean" },
                        "idle_timeout_seconds": { "type": "integer" }
                    }
                },
                "clone_provider_from": {
                    "type": "string",
                    "description": "Source agent name to server-side clone ONLY one configured native LLM provider from (for create_agent / update_agent). Never exposes API keys and never copies channels, heartbeat, cron, approvals, tools, skills, or .env."
                },
                "clone_provider_name": {
                    "type": "string",
                    "description": "Optional provider name when clone_provider_from has multiple native providers configured."
                },
                "provider": {
                    "type": "object",
                    "description": "Non-secret native provider settings/overrides for create_agent / update_agent (raw api_key is rejected).",
                    "properties": {
                        "name": { "type": "string" },
                        "type": { "type": "string" },
                        "default_provider": { "type": "string" },
                        "model": { "type": "string" },
                        "default_model": { "type": "string" },
                        "thinking_level": { "type": "string" },
                        "auth_mode": { "type": "string" },
                        "credential_id": { "type": "string" }
                    }
                },
                "agent_color": {
                    "type": "string",
                    "description": "Myaaw palette color key for create_agent / update_agent (see agent_colors in list_capabilities)."
                },
                "enable_tools": {
                    "type": "array",
                    "items": { "type": "string" },
                    "description": "Least-privilege allowlist of built-in tools to enable on create_agent or update_agent_tools (all other selectable built-in tools are disabled automatically; 'teams' and 'computer' are rejected). For external CLI runtimes (codex/claude_code/etc.), core coding tools are native so usually only Myaaw ecosystem tools like ['kanban', 'extra_messages'] are needed."
                },
                "disable_tools": {
                    "type": "array",
                    "items": { "type": "string" },
                    "description": "Alternative denylist of built-in tools to disable on create_agent (prefer enable_tools for least-privilege provisioning)."
                },
                "builtin_tools": {
                    "type": "object",
                    "description": "Partial patch map of built-in tool name -> boolean for update_agent_tools ('teams' and 'computer' are rejected)."
                },
                "skills": {
                    "type": "array",
                    "items": { "type": "string" },
                    "description": "Whitelist of embedded built-in skills to install on create_agent ([] installs none)."
                },
                "enable_skills": {
                    "type": "array",
                    "items": { "type": "string" },
                    "description": "Full whitelist of embedded built-in skills to sync via onboard.SyncSkills on update_agent_skills (also accepted on create_agent)."
                },
                "skill_states": {
                    "type": "object",
                    "description": "Per-skill install/enable/disable boolean map for update_agent_skills (e.g. {\"weather\": true})."
                },
                "context_files": {
                    "type": "object",
                    "description": "Optional map of relative .md path -> content for create_agent (e.g. {\"SOUL.md\": \"...\", \"AGENTS.md\": \"...\"}). SECURITY.md and BOOTSTRAP.md are blocked."
                },
                "auto_start": {
                    "type": "boolean",
                    "description": "Start the newly created agent daemon immediately after create_agent (default false)."
                },
                "add_to_team": {
                    "type": "object",
                    "description": "Optional one-shot team placement on create_agent (parent defaults to caller; 'user' is forbidden).",
                    "properties": {
                        "parent": { "type": "string" },
                        "label": { "type": "string" },
                        "hint": { "type": "string" },
                        "instructions": { "type": "string" },
                        "max_concurrent_cards": { "type": "integer" }
                    }
                },
                "path": {
                    "type": "string",
                    "description": "Relative .md path inside target agent home/ for read_agent_context / write_agent_context: SOUL.md, AGENTS.md, TOOLS.md, IDENTITY.md, USER.md, HEARTBEAT.md, MEMORY.md, or memory/*.md (SECURITY.md and BOOTSTRAP.md are blocked)."
                },
                "content": {
                    "type": "string",
                    "description": "Markdown content for write_agent_context (max 128 KB)."
                },
                "mode": {
                    "type": "string",
                    "enum": ["replace", "append"],
                    "description": "Write mode for write_agent_context: 'replace' (default) or 'append'."
                },
                "agent_name": {
                    "type": "string",
                    "description": "Registered agent name for add_team_node, update_team_node, or remove_team_node ('user' is forbidden)."
                },
                "instructions": {
                    "type": "string",
                    "description": "Role-specific team guidance layered into <team> for add_team_node / update_team_node (max 2000 chars)."
                },
                "max_concurrent_cards": {
                    "type": "integer",
                    "description": "Per-agent Kanban parallel card cap for add_team_node / update_team_node (0 = inherit team default, 1-50 = custom override)."
                },
                "edge_id": {
                    "type": "string",
                    "description": "Team edge UUID from get_team_graph for update_team_edge / remove_team_edge."
                },
                "parent": {
                    "type": "string",
                    "description": "Delegating manager agent name for add_team_edge / update_team_edge (must be inside caller's subtree; 'user' is forbidden)."
                },
                "child": {
                    "type": "string",
                    "description": "Report agent name for add_team_edge / update_team_edge (must be inside caller's subtree or unattached; 'user' and other orchestrators are forbidden)."
                },
                "label": {
                    "type": "string",
                    "description": "Role nickname on the Team edge for add_team_edge / update_team_edge (max 20 chars)."
                },
                "hint": {
                    "type": "string",
                    "description": "Routing hint telling parent when to delegate to child for add_team_edge / update_team_edge (max 280 chars)."
                }
            },
            "required": ["action"]
        }
    }
}`

func init() {
	tools.RegisterBuiltin("teams", NewTeamsTool())
}

// TeamsTool executes agent and team management actions locally against
// controlplane services, internal/onboard, and controlplane.db.
type TeamsTool struct {
	openTeamsStore     func() (*tstore.Store, error)
	openKanbanStore    func() (*kstore.Store, error)
	openCPDB           func() (*service.ControlPlaneDB, error)
	callerFn           func() string
	serverStartFn      func(srv *service.ServerService, name string) error
	serverStopFn       func(srv *service.ServerService, name string) error
	serverRestartFn    func(srv *service.ServerService, name string) error
	listRuntimesFn     func(ctx context.Context, cpdb *service.ControlPlaneDB, agents *service.AgentService) (service.ManagedRuntimesResponse, error)
	probeRuntimeOptsFn func(ctx context.Context, cfgSvc *service.ConfigService, in service.OnboardRuntimeInput) (agentruntime.RuntimeOptions, error)
}

func NewTeamsTool() *TeamsTool {
	return &TeamsTool{
		openTeamsStore:  tstore.OpenDefault,
		openKanbanStore: kstore.OpenDefault,
		openCPDB:        service.OpenControlPlaneDB,
		callerFn:        agentdir.Active,
		serverStartFn: func(srv *service.ServerService, name string) error {
			return srv.Start(name)
		},
		serverStopFn: func(srv *service.ServerService, name string) error {
			return srv.Stop(name)
		},
		serverRestartFn: func(srv *service.ServerService, name string) error {
			return srv.Restart(name)
		},
		listRuntimesFn: func(ctx context.Context, cpdb *service.ControlPlaneDB, agents *service.AgentService) (service.ManagedRuntimesResponse, error) {
			mgr := service.NewRuntimeManageService(cpdb, agents)
			return mgr.List(ctx, true, false)
		},
		probeRuntimeOptsFn: func(ctx context.Context, cfgSvc *service.ConfigService, in service.OnboardRuntimeInput) (agentruntime.RuntimeOptions, error) {
			return cfgSvc.ProbeRuntimeOptions(ctx, in, false)
		},
	}
}

func (t *TeamsTool) ToolDefinition() []byte {
	return []byte(toolSchema)
}

func (t *TeamsTool) ExecutionMode() tools.ExecutionMode {
	return tools.ExecutionSequential
}

func (t *TeamsTool) CallTool(arguments string, tctx *tools.ToolsContext) string {
	return t.CallToolContext(context.Background(), arguments, tctx)
}

type providerArg struct {
	Name            string `json:"name"`
	Type            string `json:"type"`
	BaseURL         string `json:"base_url"`
	APIKey          string `json:"api_key"`
	DefaultProvider string `json:"default_provider"`
	Model           string `json:"model"`
	DefaultModel    string `json:"default_model"`
	ThinkingLevel   string `json:"thinking_level"`
	AuthMode        string `json:"auth_mode"`
	CredentialID    string `json:"credential_id"`
}

func (p *providerArg) resolvedModel() string {
	if m := strings.TrimSpace(p.Model); m != "" {
		return m
	}
	return strings.TrimSpace(p.DefaultModel)
}

type addToTeamArg struct {
	Parent             string `json:"parent"`
	Label              string `json:"label"`
	Hint               string `json:"hint"`
	Instructions       string `json:"instructions"`
	MaxConcurrentCards *int   `json:"max_concurrent_cards"`
}

type teamsArgs struct {
	Action             string                       `json:"action"`
	Name               string                       `json:"name"`
	Preset             string                       `json:"preset"`
	Command            string                       `json:"command"`
	Args               []string                     `json:"args"`
	Runtime            *service.OnboardRuntimeInput `json:"runtime"`
	CloneProviderFrom  string                       `json:"clone_provider_from"`
	CloneProviderName  string                       `json:"clone_provider_name"`
	Provider           *providerArg                 `json:"provider"`
	AgentColor         *string                      `json:"agent_color"`
	EnableTools        []string                     `json:"enable_tools"`
	DisableTools       []string                     `json:"disable_tools"`
	BuiltinTools       map[string]bool              `json:"builtin_tools"`
	EnableSkills       []string                     `json:"enable_skills"`
	SkillStates        map[string]bool              `json:"skill_states"`
	ContextFiles       map[string]string            `json:"context_files"`
	AutoStart          bool                         `json:"auto_start"`
	AddToTeam          *addToTeamArg                `json:"add_to_team"`
	Path               string                       `json:"path"`
	Content            string                       `json:"content"`
	Mode               string                       `json:"mode"`
	AgentName          string                       `json:"agent_name"`
	Instructions       *string                      `json:"instructions"`
	MaxConcurrentCards *int                         `json:"max_concurrent_cards"`
	EdgeID             string                       `json:"edge_id"`
	Parent             *string                      `json:"parent"`
	Child              *string                      `json:"child"`
	Label              *string                      `json:"label"`
	Hint               *string                      `json:"hint"`
}

func (t *TeamsTool) CallToolContext(ctx context.Context, arguments string, _ *tools.ToolsContext) string {
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal([]byte(arguments), &rawMap); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}
	// Strip polymorphic "skills" before decoding teamsArgs so either []string
	// (create_agent) or map[string]bool (update_agent_skills) parses cleanly.
	rawSkills, hasSkills := rawMap["skills"]
	decodeMap := make(map[string]json.RawMessage, len(rawMap))
	for k, v := range rawMap {
		if k == "skills" {
			continue
		}
		decodeMap[k] = v
	}
	reencoded, err := json.Marshal(decodeMap)
	if err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}
	var args teamsArgs
	if err := json.Unmarshal(reencoded, &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}

	action := strings.ToLower(strings.TrimSpace(args.Action))
	if action == "" {
		return "Error: action is required"
	}

	caller := strings.TrimSpace(t.callerFn())
	if caller == "" {
		caller = strings.TrimSpace(agentdir.Active())
	}
	if caller == "" {
		return "Error: permission denied — unable to resolve active agent"
	}

	ts, err := t.openTeamsStore()
	if err != nil {
		return fmt.Sprintf("Error opening teams store: %v", err)
	}
	defer ts.Close()

	// Execution-time authorization on EVERY call (never rely only on exposure gating).
	allowed, err := ts.CanManageTeam(caller)
	if err != nil {
		return fmt.Sprintf("Error checking team management permission: %v", err)
	}
	if !allowed {
		return fmt.Sprintf("Error: permission denied — agent %q is not authorized to use the teams tool (requires a direct user -> %s edge and can_manage_team enabled in Cockpit Teams)", caller, caller)
	}

	switch action {
	case "list_agents":
		return t.handleListAgents(ts, caller)
	case "get_agent":
		return t.handleGetAgent(ts, caller, args.Name)
	case "list_capabilities":
		return t.handleListCapabilities(ctx)
	case "probe_runtime_options":
		return t.handleProbeRuntimeOptions(ctx, args, rawMap)
	case "create_agent":
		return t.handleCreateAgent(ts, caller, args, rawMap, rawSkills, hasSkills)
	case "update_agent":
		return t.handleUpdateAgent(ts, caller, args, rawMap)
	case "update_agent_tools":
		return t.handleUpdateAgentTools(ts, caller, args, rawMap)
	case "update_agent_skills":
		return t.handleUpdateAgentSkills(ts, caller, args, rawMap, rawSkills, hasSkills)
	case "start_agent":
		return t.handleStartAgent(ts, caller, args.Name)
	case "stop_agent":
		return t.handleStopAgent(ts, caller, args.Name)
	case "restart_agent":
		return t.handleRestartAgent(ts, caller, args.Name)
	case "delete_agent":
		return t.handleDeleteAgent(ts, caller, args.Name)
	case "list_agent_context":
		return t.handleListAgentContext(args.Name)
	case "read_agent_context":
		return t.handleReadAgentContext(args.Name, args.Path)
	case "write_agent_context":
		return t.handleWriteAgentContext(ts, caller, args)
	case "get_team_graph":
		return t.handleGetTeamGraph(ts)
	case "add_team_node":
		return t.handleAddTeamNode(ts, caller, args, rawMap)
	case "update_team_node":
		return t.handleUpdateTeamNode(ts, caller, args, rawMap)
	case "remove_team_node":
		return t.handleRemoveTeamNode(ts, caller, args.AgentName)
	case "add_team_edge":
		return t.handleAddTeamEdge(ts, caller, args)
	case "update_team_edge":
		return t.handleUpdateTeamEdge(ts, caller, args)
	case "remove_team_edge":
		return t.handleRemoveTeamEdge(ts, caller, args.EdgeID)
	default:
		return fmt.Sprintf("Error: unknown action %q", action)
	}
}

// --- Inspect Agents ---

type maskedProviderSummary struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	BaseURL       string `json:"base_url,omitempty"`
	DefaultModel  string `json:"default_model,omitempty"`
	ThinkingLevel string `json:"thinking_level,omitempty"`
	AuthMode      string `json:"auth_mode,omitempty"`
	CredentialID  string `json:"credential_id,omitempty"`
	Configured    bool   `json:"configured"`
}

func toMaskedProviderSummaries(views []service.ProviderView) []maskedProviderSummary {
	out := make([]maskedProviderSummary, 0, len(views))
	for _, pv := range views {
		configured := pv.APIKey.Configured || strings.TrimSpace(pv.CredentialID) != ""
		out = append(out, maskedProviderSummary{
			Name:          pv.Name,
			Type:          pv.Type,
			BaseURL:       pv.BaseURL,
			DefaultModel:  pv.DefaultModel,
			ThinkingLevel: pv.ThinkingLevel,
			AuthMode:      pv.AuthMode,
			CredentialID:  pv.CredentialID,
			Configured:    configured,
		})
	}
	return out
}

type agentListItem struct {
	Name                     string                  `json:"name"`
	Default                  bool                    `json:"default"`
	Running                  bool                    `json:"running"`
	Status                   string                  `json:"status"`
	Port                     int                     `json:"port,omitempty"`
	RuntimeType              string                  `json:"runtime_type"`
	RuntimePreset            string                  `json:"runtime_preset"`
	RuntimeModel             string                  `json:"runtime_model,omitempty"`
	DefaultProvider          string                  `json:"default_provider,omitempty"`
	DefaultModel             string                  `json:"default_model,omitempty"`
	Providers                []maskedProviderSummary `json:"providers"`
	AgentColor               string                  `json:"agent_color"`
	ToolsCount               int                     `json:"tools_count"`
	SkillsCount              int                     `json:"skills_count"`
	InTeam                   bool                    `json:"in_team"`
	CanManageTeam            bool                    `json:"can_manage_team,omitempty"`
	Managers                 []string                `json:"managers"`
	DirectReports            []string                `json:"direct_reports"`
	ActiveCards              int                     `json:"active_cards"`
	OwnedByOtherOrchestrator bool                    `json:"owned_by_other_orchestrator,omitempty"`
}

func (t *TeamsTool) handleListAgents(ts *tstore.Store, caller string) string {
	agentSvc := service.NewAgentService()
	cfgSvc := service.NewConfigService()
	toolsSvc := service.NewToolsService()
	skillSvc := service.NewSkillService()

	infos, err := agentSvc.List()
	if err != nil {
		return fmt.Sprintf("Error listing agents: %v", err)
	}
	graph, err := ts.GetGraph()
	if err != nil {
		return fmt.Sprintf("Error loading team graph: %v", err)
	}

	nodeByID := make(map[string]tstore.Node, len(graph.Nodes))
	for _, n := range graph.Nodes {
		nodeByID[n.ID] = n
	}
	managersByAgent := make(map[string][]string)
	reportsByAgent := make(map[string][]string)
	for _, e := range graph.Edges {
		managersByAgent[e.Child] = append(managersByAgent[e.Child], e.Parent)
		reportsByAgent[e.Parent] = append(reportsByAgent[e.Parent], e.Child)
	}

	activeCardsByAgent, inProgressByAgent := t.countCardsByAgent()

	items := make([]agentListItem, 0, len(infos))
	for _, info := range infos {
		item := agentListItem{
			Name:          info.Name,
			Default:       info.Default,
			Running:       info.Running,
			Port:          info.Port,
			RuntimeType:   info.RuntimeType,
			RuntimePreset: info.RuntimePreset,
			AgentColor:    info.AgentColor,
			Providers:     []maskedProviderSummary{},
			Managers:      nonNilSorted(managersByAgent[info.Name]),
			DirectReports: nonNilSorted(reportsByAgent[info.Name]),
			ActiveCards:   activeCardsByAgent[info.Name],
		}
		if !info.Running {
			item.Status = "stopped"
		} else if inProgressByAgent[info.Name] > 0 {
			item.Status = "busy"
		} else {
			item.Status = "idle"
		}

		if node, ok := nodeByID[info.Name]; ok {
			item.InTeam = true
			item.CanManageTeam = node.CanManageTeam
		}
		if owned, ownErr := ts.IsOwnedByOtherOrchestrator(caller, info.Name); ownErr == nil {
			item.OwnedByOtherOrchestrator = owned
		}

		if cfgView, cfgErr := cfgSvc.Config(info.Name); cfgErr == nil {
			item.RuntimeType = cfgView.Runtime.Type
			item.RuntimePreset = cfgView.Runtime.Preset
			item.RuntimeModel = cfgView.Runtime.Model
			item.DefaultProvider = cfgView.DefaultProvider
			item.Providers = toMaskedProviderSummaries(cfgView.Providers)
			if cfgView.Runtime.Type != "" && cfgView.Runtime.Type != config.RuntimeTypeMyaaw {
				item.DefaultModel = cfgView.Runtime.Model
			} else {
				for _, pv := range cfgView.Providers {
					if pv.Name == cfgView.DefaultProvider {
						item.DefaultModel = pv.DefaultModel
						break
					}
				}
			}
		}

		if tv, tErr := toolsSvc.List(info.Name); tErr == nil {
			count := 0
			for _, bt := range tv.Builtin {
				if bt.Enabled {
					count++
				}
			}
			for _, ct := range tv.Custom {
				if ct.Enabled {
					count++
				}
			}
			for _, ms := range tv.MCPServers {
				if ms.Enabled {
					count++
				}
			}
			item.ToolsCount = count
		}
		if skList, sErr := skillSvc.List(info.Name); sErr == nil {
			count := 0
			for _, sk := range skList {
				if sk.Enabled {
					count++
				}
			}
			item.SkillsCount = count
		}
		items = append(items, item)
	}

	return marshalJSON(map[string]any{
		"caller": caller,
		"agents": items,
	})
}

func (t *TeamsTool) handleGetAgent(ts *tstore.Store, caller, rawName string) string {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return "Error: name is required"
	}
	if name == tstore.UserActorID {
		return "Error: 'user' is the Root actor, not an agent"
	}

	agentSvc := service.NewAgentService()
	cfgSvc := service.NewConfigService()
	toolsSvc := service.NewToolsService()
	skillSvc := service.NewSkillService()
	serverSvc := service.NewServerService(agentSvc)

	info, err := agentSvc.Get(name)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	cfgView, err := cfgSvc.Config(name)
	if err != nil {
		return fmt.Sprintf("Error reading agent config: %v", err)
	}
	toolsView, _ := toolsSvc.List(name)
	skillsList, _ := skillSvc.List(name)
	daemonStatus, _ := serverSvc.Status(name)
	graph, _ := ts.GetGraph()
	subtree, _ := ts.SubtreeOf(caller)
	ownedByOther, _ := ts.IsOwnedByOtherOrchestrator(caller, name)

	var (
		inTeam        bool
		teamNode      *tstore.Node
		managers      []string
		directReports []string
	)
	for i := range graph.Nodes {
		if graph.Nodes[i].ID == name {
			inTeam = true
			n := graph.Nodes[i]
			teamNode = &n
			break
		}
	}
	for _, e := range graph.Edges {
		if e.Child == name {
			managers = append(managers, e.Parent)
		}
		if e.Parent == name {
			directReports = append(directReports, e.Child)
		}
	}

	activeCardsByAgent, inProgressByAgent := t.countCardsByAgent()
	status := "stopped"
	if info.Running {
		if inProgressByAgent[name] > 0 {
			status = "busy"
		} else {
			status = "idle"
		}
	}

	type skillSummary struct {
		Name        string `json:"name"`
		DisplayName string `json:"display_name"`
		Description string `json:"description,omitempty"`
		Enabled     bool   `json:"enabled"`
		Source      string `json:"source,omitempty"`
	}
	skOut := make([]skillSummary, 0, len(skillsList))
	for _, sk := range skillsList {
		skOut = append(skOut, skillSummary{
			Name:        sk.Name,
			DisplayName: sk.DisplayName,
			Description: sk.Description,
			Enabled:     sk.Enabled,
			Source:      sk.Source,
		})
	}

	teamInfo := map[string]any{
		"in_team":                     inTeam,
		"managers":                    nonNilSorted(managers),
		"direct_reports":              nonNilSorted(directReports),
		"in_caller_subtree":           subtree[name],
		"owned_by_other_orchestrator": ownedByOther,
	}
	if teamNode != nil {
		teamInfo["can_manage_team"] = teamNode.CanManageTeam
		teamInfo["instructions"] = teamNode.Instructions
		teamInfo["max_concurrent_cards"] = teamNode.MaxConcurrentCards
	}

	// Build strictly masked runtime view (no raw secrets, no channel tokens).
	rtSummary := map[string]any{
		"type":                 cfgView.Runtime.Type,
		"preset":               cfgView.Runtime.Preset,
		"command":              cfgView.Runtime.Command,
		"args":                 cfgView.Runtime.Args,
		"working_dir":          cfgView.Runtime.WorkingDir,
		"additional_dirs":      cfgView.Runtime.AdditionalDirs,
		"model":                cfgView.Runtime.Model,
		"thinking_level":       cfgView.Runtime.ThinkingLevel,
		"session_mode":         cfgView.Runtime.SessionMode,
		"auth_source":          cfgView.Runtime.AuthSource,
		"api_key_env":          cfgView.Runtime.APIKeyEnv,
		"api_key_configured":   cfgView.Runtime.APIKey.Configured,
		"permission_mode":      cfgView.Runtime.PermissionMode,
		"mcp_bridge":           cfgView.Runtime.MCPBridge,
		"idle_timeout_seconds": cfgView.Runtime.IdleTimeoutSeconds,
		"capabilities":         cfgView.Runtime.Capabilities,
	}

	return marshalJSON(map[string]any{
		"name":               info.Name,
		"default":            info.Default,
		"running":            info.Running,
		"status":             status,
		"port":               info.Port,
		"base_url":           info.BaseURL,
		"created_at":         info.CreatedAt,
		"agent_color":        info.AgentColor,
		"daemon":             daemonStatus,
		"runtime":            rtSummary,
		"default_provider":   cfgView.DefaultProvider,
		"providers":          toMaskedProviderSummaries(cfgView.Providers),
		"builtin_tools":      toolsView.Builtin,
		"custom_tools_count": len(toolsView.Custom),
		"mcp_servers_count":  len(toolsView.MCPServers),
		"skills":             skOut,
		"team":               teamInfo,
		"active_cards":       activeCardsByAgent[name],
	})
}

func (t *TeamsTool) handleListCapabilities(ctx context.Context) string {
	caps := service.BuiltinCapabilities()

	coreSet := make(map[string]bool, len(mcpbridge.CoreCodingTools))
	for _, name := range mcpbridge.CoreCodingTools {
		coreSet[name] = true
	}

	type selectableTool struct {
		Name           string `json:"name"`
		Description    string `json:"description,omitempty"`
		CoreCodingTool bool   `json:"core_coding_tool,omitempty"`
	}
	selectableTools := make([]selectableTool, 0, len(caps.Tools))
	for _, bt := range caps.Tools {
		if restrictedBuiltinTools[bt.Name] {
			continue
		}
		selectableTools = append(selectableTools, selectableTool{
			Name:           bt.Name,
			Description:    bt.Description,
			CoreCodingTool: coreSet[bt.Name],
		})
	}

	agentSvc := service.NewAgentService()
	var runtimes []any
	// Always include native myaaw runtime first.
	runtimes = append(runtimes, map[string]any{
		"id":          config.RuntimeTypeMyaaw,
		"type":        config.RuntimeTypeMyaaw,
		"label":       "Myaaw Native",
		"installed":   true,
		"description": "Built-in Myaaw agent engine using configured LLM providers (use clone_provider_from or credential_id).",
	})

	var warnings []string
	if cpdb, err := t.openCPDB(); err == nil {
		defer cpdb.Close()
		if resp, lErr := t.listRuntimesFn(ctx, cpdb, agentSvc); lErr == nil {
			for _, rt := range resp.Runtimes {
				runtimes = append(runtimes, rt)
			}
		} else {
			warnings = append(warnings, fmt.Sprintf("could not list external runtimes: %v", lErr))
		}
	} else {
		warnings = append(warnings, fmt.Sprintf("could not open controlplane db for runtime defaults: %v", err))
	}

	out := map[string]any{
		"runtimes":          runtimes,
		"providers":         caps.Providers,
		"tools":             selectableTools,
		"core_coding_tools": append([]string(nil), mcpbridge.CoreCodingTools...),
		"skills":            caps.Skills,
		"agent_colors":      append([]string(nil), agentdir.AgentColors...),
	}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	return marshalJSON(out)
}

func (t *TeamsTool) handleProbeRuntimeOptions(ctx context.Context, args teamsArgs, rawMap map[string]json.RawMessage) string {
	if err := rejectForbiddenKeys(rawMap, "api_key"); err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	preset := strings.TrimSpace(args.Preset)
	if preset == "" {
		return "Error: preset is required for probe_runtime_options"
	}

	cfgSvc := service.NewConfigService()
	if cpdb, err := t.openCPDB(); err == nil {
		defer cpdb.Close()
		rtMgr := service.NewRuntimeManageService(cpdb, service.NewAgentService())
		cfgSvc.SetRuntimeManager(rtMgr)
	}

	in := service.OnboardRuntimeInput{
		Preset:  preset,
		Command: strings.TrimSpace(args.Command),
		Args:    args.Args,
	}
	opts, err := t.probeRuntimeOptsFn(ctx, cfgSvc, in)
	if err != nil {
		return fmt.Sprintf("Error probing runtime options: %v", err)
	}
	return marshalJSON(opts)
}

// --- Manage Agents ---

func (t *TeamsTool) handleCreateAgent(
	ts *tstore.Store,
	caller string,
	args teamsArgs,
	rawMap map[string]json.RawMessage,
	rawSkills json.RawMessage,
	hasSkills bool,
) string {
	if err := rejectForbiddenKeys(rawMap, "channels", "approvals", "heartbeat", "cron", "bot", "can_manage_team"); err != nil {
		return fmt.Sprintf("Error: %v", err)
	}

	name := strings.TrimSpace(args.Name)
	if name == "" {
		return "Error: name is required"
	}
	if name == tstore.UserActorID {
		return "Error: 'user' is a reserved actor name"
	}
	if err := agentdir.ValidateName(name); err != nil {
		return fmt.Sprintf("Error: invalid agent name: %v", err)
	}
	if agentdir.AgentInitialized(name) {
		return fmt.Sprintf("Error: agent %q already exists (use update_agent to modify an existing agent)", name)
	}

	// Reject raw secrets and privileged runtime binary/permission overrides from LLM.
	if err := validateSafeRuntimeInput(args.Runtime); err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	if args.Provider != nil && strings.TrimSpace(args.Provider.APIKey) != "" {
		return "Error: raw provider.api_key cannot be supplied via teams tool; use clone_provider_from, an existing credential_id, or an external runtime preset instead"
	}

	// Validate enable_tools / disable_tools (never allow enabling 'teams' or 'computer').
	_, hasEnableTools := rawMap["enable_tools"]
	_, hasDisableTools := rawMap["disable_tools"]
	if hasEnableTools && hasDisableTools {
		return "Error: specify either enable_tools or disable_tools, not both"
	}
	var disableToolsPtr *[]string
	if hasEnableTools {
		disabled, err := computeDisabledToolsFromAllowlist(args.EnableTools)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		disableToolsPtr = &disabled
	} else if hasDisableTools {
		disabled, err := validateDisableToolsList(args.DisableTools)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		disableToolsPtr = &disabled
	}

	// Parse skills whitelist ([]string) from "skills" or "enable_skills".
	var skillsWhitelist []string
	skillsSet := false
	if hasSkills {
		var list []string
		if err := json.Unmarshal(rawSkills, &list); err != nil {
			return fmt.Sprintf("Error: skills on create_agent must be an array of skill names: %v", err)
		}
		skillsWhitelist = list
		skillsSet = true
	} else if _, hasEnableSkills := rawMap["enable_skills"]; hasEnableSkills {
		skillsWhitelist = args.EnableSkills
		skillsSet = true
	}

	// Pre-validate context_files BEFORE onboarding so invalid paths fail fast.
	validatedContextFiles := make(map[string]string, len(args.ContextFiles))
	for relPath, content := range args.ContextFiles {
		cleaned, err := validateSafeContextPath(relPath)
		if err != nil {
			return fmt.Sprintf("Error in context_files[%q]: %v", relPath, err)
		}
		if len(content) > maxContextWriteBytes {
			return fmt.Sprintf("Error in context_files[%q]: content exceeds maximum size of %d bytes", relPath, maxContextWriteBytes)
		}
		validatedContextFiles[cleaned] = content
	}

	// Pre-validate add_to_team BEFORE onboarding so bad parent fails fast.
	var teamParent string
	if args.AddToTeam != nil {
		teamParent = strings.TrimSpace(args.AddToTeam.Parent)
		if teamParent == "" {
			teamParent = caller
		}
		if teamParent == tstore.UserActorID {
			return "Error: add_to_team.parent cannot be 'user' (only the user can attach agents directly under Root)"
		}
		subtree, err := ts.SubtreeOf(caller)
		if err != nil {
			return fmt.Sprintf("Error checking caller subtree: %v", err)
		}
		if !subtree[teamParent] {
			return fmt.Sprintf("Error: add_to_team.parent %q is outside your team subtree", teamParent)
		}
	}

	// Build service.OnboardRequest reusing the exact same core as CLI & WebUI.
	onboardReq := service.OnboardRequest{
		Runtime:           args.Runtime,
		CloneProviderFrom: strings.TrimSpace(args.CloneProviderFrom),
		CloneProviderName: strings.TrimSpace(args.CloneProviderName),
		DisableTools:      disableToolsPtr,
		AgentColor:        args.AgentColor,
	}
	if skillsSet {
		if skillsWhitelist == nil {
			skillsWhitelist = []string{}
		}
		onboardReq.Skills = skillsWhitelist
	}
	if args.Provider != nil {
		onboardReq.Provider = &service.OnboardProviderInput{
			Name:          strings.TrimSpace(args.Provider.Name),
			Type:          strings.TrimSpace(args.Provider.Type),
			BaseURL:       strings.TrimSpace(args.Provider.BaseURL),
			AuthMode:      strings.TrimSpace(args.Provider.AuthMode),
			CredentialID:  strings.TrimSpace(args.Provider.CredentialID),
			DefaultModel:  args.Provider.resolvedModel(),
			ThinkingLevel: strings.TrimSpace(args.Provider.ThinkingLevel),
		}
	}

	agentSvc := service.NewAgentService()
	if cpdb, err := t.openCPDB(); err == nil {
		defer cpdb.Close()
		rtMgr := service.NewRuntimeManageService(cpdb, agentSvc)
		agentSvc.SetRuntimeManager(rtMgr)
	}

	res, err := agentSvc.Onboard(name, onboardReq)
	if err != nil {
		return fmt.Sprintf("Error creating agent %q: %v", name, err)
	}

	warnings := append([]string(nil), res.Warnings...)

	// Write optional initial .md context files.
	if len(validatedContextFiles) > 0 {
		fileSvc := service.NewFileService()
		paths := make([]string, 0, len(validatedContextFiles))
		for p := range validatedContextFiles {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			if _, wErr := fileSvc.WriteContext(name, p, validatedContextFiles[p]); wErr != nil {
				warnings = append(warnings, fmt.Sprintf("failed to write context file %s: %v", p, wErr))
			}
		}
	}

	// Optional one-shot team attachment.
	var teamEdge *tstore.Edge
	if args.AddToTeam != nil {
		edge, eErr := ts.CreateEdge(tstore.CreateEdgeInput{
			Parent: teamParent,
			Child:  name,
			Label:  strings.TrimSpace(args.AddToTeam.Label),
			Hint:   strings.TrimSpace(args.AddToTeam.Hint),
		})
		if eErr != nil {
			warnings = append(warnings, fmt.Sprintf("agent created but failed to attach to team: %v", eErr))
		} else {
			teamEdge = &edge
			if strings.TrimSpace(args.AddToTeam.Instructions) != "" || args.AddToTeam.MaxConcurrentCards != nil {
				patch := tstore.NodePatch{
					MaxConcurrentCards: args.AddToTeam.MaxConcurrentCards,
				}
				if strings.TrimSpace(args.AddToTeam.Instructions) != "" {
					ins := args.AddToTeam.Instructions
					patch.Instructions = &ins
				}
				if _, nErr := ts.UpsertNode(name, patch); nErr != nil {
					warnings = append(warnings, fmt.Sprintf("failed to set team node settings: %v", nErr))
				}
			}
		}
	}

	started := false
	if args.AutoStart {
		serverSvc := service.NewServerService(agentSvc)
		if sErr := t.serverStartFn(serverSvc, name); sErr != nil && !errors.Is(sErr, service.ErrServerRunning) {
			warnings = append(warnings, fmt.Sprintf("agent created but auto_start failed: %v", sErr))
		} else {
			started = true
		}
	}

	_ = ts.EmitExternalEvent("agent.updated")

	out := map[string]any{
		"created":          res.Created,
		"name":             name,
		"started":          started,
		"runtime":          res.Config.Runtime,
		"default_provider": res.Config.DefaultProvider,
		"providers":        toMaskedProviderSummaries(res.Config.Providers),
	}
	if teamEdge != nil {
		out["team_edge"] = teamEdge
	}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	return marshalJSON(out)
}

func (t *TeamsTool) handleUpdateAgent(ts *tstore.Store, caller string, args teamsArgs, rawMap map[string]json.RawMessage) string {
	if err := rejectForbiddenKeys(rawMap, "channels", "approvals", "heartbeat", "cron", "bot", "can_manage_team"); err != nil {
		return fmt.Sprintf("Error: %v", err)
	}

	name, err := t.checkMutableAgentTarget(ts, caller, args.Name)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	if err := validateSafeRuntimeInput(args.Runtime); err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	if args.Provider != nil && strings.TrimSpace(args.Provider.APIKey) != "" {
		return "Error: raw provider.api_key cannot be supplied via teams tool; use clone_provider_from or an existing credential_id"
	}

	hasRuntime := args.Runtime != nil
	hasClone := strings.TrimSpace(args.CloneProviderFrom) != ""
	hasProvider := args.Provider != nil
	hasColor := args.AgentColor != nil
	if !hasRuntime && !hasClone && !hasProvider && !hasColor {
		return "Error: update_agent requires at least one of agent_color, runtime, provider, or clone_provider_from"
	}

	agentSvc := service.NewAgentService()
	cfgSvc := service.NewConfigService()
	serverSvc := service.NewServerService(agentSvc)
	if cpdb, cpErr := t.openCPDB(); cpErr == nil {
		defer cpdb.Close()
		rtMgr := service.NewRuntimeManageService(cpdb, agentSvc)
		agentSvc.SetRuntimeManager(rtMgr)
		cfgSvc.SetRuntimeManager(rtMgr)
	}

	configChanged := false
	var warnings []string

	// Validate agent_color upfront before applying any changes.
	if hasColor {
		colorKey := strings.TrimSpace(*args.AgentColor)
		if !agentdir.ValidAgentColor(colorKey) {
			return fmt.Sprintf("Error: invalid agent_color %q", colorKey)
		}
	}

	// Route runtime and/or clone_provider_from through service.AgentService.Onboard.
	if hasRuntime || hasClone {
		req := service.OnboardRequest{
			Runtime:           args.Runtime,
			CloneProviderFrom: strings.TrimSpace(args.CloneProviderFrom),
			CloneProviderName: strings.TrimSpace(args.CloneProviderName),
			AgentColor:        args.AgentColor,
		}
		if hasClone && hasProvider {
			req.Provider = &service.OnboardProviderInput{
				Name:          strings.TrimSpace(args.Provider.Name),
				Type:          strings.TrimSpace(args.Provider.Type),
				BaseURL:       strings.TrimSpace(args.Provider.BaseURL),
				AuthMode:      strings.TrimSpace(args.Provider.AuthMode),
				CredentialID:  strings.TrimSpace(args.Provider.CredentialID),
				DefaultModel:  args.Provider.resolvedModel(),
				ThinkingLevel: strings.TrimSpace(args.Provider.ThinkingLevel),
			}
		}
		res, oErr := agentSvc.Onboard(name, req)
		if oErr != nil {
			return fmt.Sprintf("Error updating agent %q: %v", name, oErr)
		}
		warnings = append(warnings, res.Warnings...)
		configChanged = true
		// Color was already applied by Onboard.
		hasColor = false
	}

	// Handle non-clone provider updates (default_provider switch, model/thinking_level/credential_id patch).
	if hasProvider && !hasClone {
		p := args.Provider
		curCfg, cErr := cfgSvc.Config(name)
		if cErr != nil {
			return fmt.Sprintf("Error reading agent config: %v", cErr)
		}
		if dp := strings.TrimSpace(p.DefaultProvider); dp != "" {
			if err := cfgSvc.SetDefaultProvider(name, dp); err != nil {
				return fmt.Sprintf("Error setting default_provider: %v", err)
			}
			configChanged = true
		}
		targetProv := strings.TrimSpace(p.Name)
		if targetProv == "" {
			targetProv = strings.TrimSpace(p.DefaultProvider)
		}
		if targetProv == "" {
			targetProv = strings.TrimSpace(curCfg.DefaultProvider)
		}
		model := p.resolvedModel()
		thinking := strings.TrimSpace(p.ThinkingLevel)
		credID := strings.TrimSpace(p.CredentialID)
		authMode := strings.TrimSpace(p.AuthMode)
		pType := strings.TrimSpace(p.Type)

		if model != "" || thinking != "" || credID != "" || authMode != "" || pType != "" {
			// Check if targetProv already exists on the agent.
			exists := false
			for _, pv := range curCfg.Providers {
				if pv.Name == targetProv {
					exists = true
					break
				}
			}
			if exists {
				patch := service.ProviderPatch{}
				if model != "" {
					patch.DefaultModel = &model
				}
				if thinking != "" {
					patch.ThinkingLevel = &thinking
				}
				if credID != "" {
					patch.CredentialID = &credID
				}
				if authMode != "" {
					patch.AuthMode = &authMode
				}
				if pType != "" {
					patch.Type = &pType
				}
				if _, uErr := cfgSvc.UpdateProvider(name, targetProv, patch); uErr != nil {
					return fmt.Sprintf("Error updating provider %q: %v", targetProv, uErr)
				}
				configChanged = true
			} else if strings.EqualFold(pType, "openai_chatgpt") && credID != "" {
				// Allow creating an OAuth ChatGPT provider referencing an existing credential_id.
				_, oErr := agentSvc.Onboard(name, service.OnboardRequest{
					Provider: &service.OnboardProviderInput{
						Name:          targetProv,
						Type:          pType,
						AuthMode:      authMode,
						CredentialID:  credID,
						DefaultModel:  model,
						ThinkingLevel: thinking,
					},
				})
				if oErr != nil {
					return fmt.Sprintf("Error configuring OAuth provider: %v", oErr)
				}
				configChanged = true
			} else {
				return fmt.Sprintf("Error: provider %q not found on agent %q (use clone_provider_from to copy a native provider from another agent)", targetProv, name)
			}
		}
	}

	if hasColor {
		if err := agentdir.SetAgentColor(name, strings.TrimSpace(*args.AgentColor)); err != nil {
			return fmt.Sprintf("Error setting agent_color: %v", err)
		}
	}

	view, err := cfgSvc.Config(name)
	if err != nil {
		return fmt.Sprintf("Error reloading agent config: %v", err)
	}
	status, _ := serverSvc.Status(name)
	restartRequired := status.Running && configChanged

	_ = ts.EmitExternalEvent("agent.updated")

	out := map[string]any{
		"updated":          true,
		"name":             name,
		"restart_required": restartRequired,
		"running":          status.Running,
		"runtime":          view.Runtime,
		"default_provider": view.DefaultProvider,
		"providers":        toMaskedProviderSummaries(view.Providers),
	}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	return marshalJSON(out)
}

func (t *TeamsTool) handleUpdateAgentTools(ts *tstore.Store, caller string, args teamsArgs, rawMap map[string]json.RawMessage) string {
	name, err := t.checkMutableAgentTarget(ts, caller, args.Name)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}

	_, hasEnable := rawMap["enable_tools"]
	_, hasBuiltin := rawMap["builtin_tools"]
	if hasEnable && hasBuiltin {
		return "Error: specify either enable_tools or builtin_tools, not both"
	}
	if !hasEnable && !hasBuiltin {
		return "Error: update_agent_tools requires either enable_tools or builtin_tools"
	}

	toolsSvc := service.NewToolsService()

	if hasEnable {
		allowSet := make(map[string]bool, len(args.EnableTools))
		known := knownBuiltinToolSet()
		for _, raw := range args.EnableTools {
			canonical := onboard.CanonicalToolName(strings.TrimSpace(raw))
			if canonical == "" {
				continue
			}
			if restrictedBuiltinTools[canonical] {
				return fmt.Sprintf("Error: cannot modify restricted built-in tool %q via teams tool", canonical)
			}
			if !known[canonical] {
				return fmt.Sprintf("Error: unknown built-in tool %q", raw)
			}
			allowSet[canonical] = true
		}
		for _, toolName := range onboard.BuiltinToolNames() {
			if restrictedBuiltinTools[toolName] {
				continue
			}
			if err := toolsSvc.ToggleBuiltin(name, toolName, allowSet[toolName]); err != nil {
				return fmt.Sprintf("Error updating tool %q: %v", toolName, err)
			}
		}
	} else {
		if len(args.BuiltinTools) == 0 {
			return "Error: builtin_tools map cannot be empty"
		}
		known := knownBuiltinToolSet()
		// Validate all keys before mutating anything.
		keys := make([]string, 0, len(args.BuiltinTools))
		for rawName := range args.BuiltinTools {
			canonical := onboard.CanonicalToolName(strings.TrimSpace(rawName))
			if restrictedBuiltinTools[canonical] {
				return fmt.Sprintf("Error: cannot modify restricted built-in tool %q via teams tool", canonical)
			}
			if !known[canonical] {
				return fmt.Sprintf("Error: unknown built-in tool %q", rawName)
			}
			keys = append(keys, rawName)
		}
		sort.Strings(keys)
		for _, rawName := range keys {
			canonical := onboard.CanonicalToolName(strings.TrimSpace(rawName))
			if err := toolsSvc.ToggleBuiltin(name, canonical, args.BuiltinTools[rawName]); err != nil {
				return fmt.Sprintf("Error updating tool %q: %v", canonical, err)
			}
		}
	}

	tv, err := toolsSvc.List(name)
	if err != nil {
		return fmt.Sprintf("Error listing updated tools: %v", err)
	}
	_ = ts.EmitExternalEvent("agent.updated")

	return marshalJSON(map[string]any{
		"updated":       true,
		"name":          name,
		"builtin_tools": tv.Builtin,
	})
}

func (t *TeamsTool) handleUpdateAgentSkills(
	ts *tstore.Store,
	caller string,
	args teamsArgs,
	rawMap map[string]json.RawMessage,
	rawSkills json.RawMessage,
	hasSkills bool,
) string {
	name, err := t.checkMutableAgentTarget(ts, caller, args.Name)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}

	_, hasEnableSkills := rawMap["enable_skills"]
	_, hasSkillStates := rawMap["skill_states"]

	var (
		whitelist []string
		patchMap  map[string]bool
	)

	if hasEnableSkills {
		whitelist = args.EnableSkills
	}
	if hasSkillStates {
		patchMap = args.SkillStates
	}
	if hasSkills {
		// Accept either map[string]bool (per README) or []string on update_agent_skills.
		var asMap map[string]bool
		if err := json.Unmarshal(rawSkills, &asMap); err == nil {
			if patchMap != nil {
				return "Error: specify either skill_states or skills, not both"
			}
			patchMap = asMap
		} else {
			var asList []string
			if err2 := json.Unmarshal(rawSkills, &asList); err2 == nil {
				if hasEnableSkills {
					return "Error: specify either enable_skills or skills, not both"
				}
				hasEnableSkills = true
				whitelist = asList
			} else {
				return "Error: skills on update_agent_skills must be an object map (skill -> bool) or array of built-in skill names"
			}
		}
	}

	if hasEnableSkills && patchMap != nil {
		return "Error: specify either enable_skills (whitelist) or skills/skill_states (map), not both"
	}
	if !hasEnableSkills && patchMap == nil {
		return "Error: update_agent_skills requires either enable_skills or skills/skill_states"
	}

	skillSvc := service.NewSkillService()

	if hasEnableSkills {
		selected, err := onboard.ParseOnboardSelection(strings.Join(whitelist, ","), onboard.BuiltinSkillNames(), "enable_skills")
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		if err := onboard.SyncSkills(name, selected); err != nil {
			return fmt.Sprintf("Error syncing skills: %v", err)
		}
	} else {
		if len(patchMap) == 0 {
			return "Error: skills map cannot be empty"
		}
		installed, err := skillSvc.List(name)
		if err != nil {
			return fmt.Sprintf("Error listing installed skills: %v", err)
		}
		installedSet := make(map[string]bool, len(installed))
		for _, sk := range installed {
			installedSet[sk.Name] = true
		}
		builtinSet := make(map[string]bool)
		for _, b := range onboard.BuiltinSkillNames() {
			builtinSet[b] = true
		}

		keys := make([]string, 0, len(patchMap))
		for k := range patchMap {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, skName := range keys {
			enabled := patchMap[skName]
			if enabled {
				if installedSet[skName] {
					if err := skillSvc.SetEnabled(name, skName, true); err != nil {
						return fmt.Sprintf("Error enabling skill %q: %v", skName, err)
					}
				} else if builtinSet[skName] {
					if _, err := skillSvc.Install(name, skName); err != nil {
						return fmt.Sprintf("Error installing built-in skill %q: %v", skName, err)
					}
				} else {
					return fmt.Sprintf("Error: skill %q is neither installed on %q nor a built-in skill", skName, name)
				}
			} else {
				if installedSet[skName] {
					if err := skillSvc.SetEnabled(name, skName, false); err != nil {
						return fmt.Sprintf("Error disabling skill %q: %v", skName, err)
					}
				} else if !builtinSet[skName] {
					return fmt.Sprintf("Error: skill %q is not installed on %q", skName, name)
				}
			}
		}
	}

	updated, err := skillSvc.List(name)
	if err != nil {
		return fmt.Sprintf("Error listing updated skills: %v", err)
	}
	_ = ts.EmitExternalEvent("agent.updated")

	return marshalJSON(map[string]any{
		"updated": true,
		"name":    name,
		"skills":  updated,
	})
}

func (t *TeamsTool) handleStartAgent(ts *tstore.Store, caller, rawName string) string {
	name, err := t.checkMutableAgentTarget(ts, caller, rawName)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	agentSvc := service.NewAgentService()
	serverSvc := service.NewServerService(agentSvc)

	alreadyRunning := false
	if err := t.serverStartFn(serverSvc, name); err != nil {
		if errors.Is(err, service.ErrServerRunning) {
			alreadyRunning = true
		} else {
			return fmt.Sprintf("Error starting agent %q: %v", name, err)
		}
	}
	status, _ := serverSvc.Status(name)
	_ = ts.EmitExternalEvent("agent.updated")

	return marshalJSON(map[string]any{
		"started":         true,
		"already_running": alreadyRunning,
		"name":            name,
		"status":          status,
	})
}

func (t *TeamsTool) handleStopAgent(ts *tstore.Store, caller, rawName string) string {
	name, err := t.checkMutableAgentTarget(ts, caller, rawName)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	agentSvc := service.NewAgentService()
	serverSvc := service.NewServerService(agentSvc)

	if err := t.serverStopFn(serverSvc, name); err != nil {
		return fmt.Sprintf("Error stopping agent %q: %v", name, err)
	}
	status, _ := serverSvc.Status(name)
	_ = ts.EmitExternalEvent("agent.updated")

	return marshalJSON(map[string]any{
		"stopped": true,
		"name":    name,
		"status":  status,
	})
}

func (t *TeamsTool) handleRestartAgent(ts *tstore.Store, caller, rawName string) string {
	name, err := t.checkMutableAgentTarget(ts, caller, rawName)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	agentSvc := service.NewAgentService()
	serverSvc := service.NewServerService(agentSvc)

	if err := t.serverRestartFn(serverSvc, name); err != nil {
		return fmt.Sprintf("Error restarting agent %q: %v", name, err)
	}
	status, _ := serverSvc.Status(name)
	_ = ts.EmitExternalEvent("agent.updated")

	return marshalJSON(map[string]any{
		"restarted": true,
		"name":      name,
		"status":    status,
	})
}

func (t *TeamsTool) handleDeleteAgent(ts *tstore.Store, caller, rawName string) string {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return "Error: name is required"
	}
	if name == tstore.UserActorID {
		return "Error: cannot delete 'user' root actor"
	}
	if name == caller {
		return fmt.Sprintf("Error: cannot delete yourself (%q)", caller)
	}
	if name == agentdir.DefaultAgentName {
		return "Error: default agent cannot be deleted"
	}
	if reg, err := agentdir.LoadRegistry(); err == nil && reg.Default == name {
		return fmt.Sprintf("Error: registry default agent %q cannot be deleted", name)
	}
	if err := agentdir.ValidateName(name); err != nil {
		return fmt.Sprintf("Error: invalid agent name: %v", err)
	}
	if !agentdir.AgentInitialized(name) {
		return fmt.Sprintf("Error: agent %q not found", name)
	}

	if isRoot, err := ts.IsRootDirect(name); err != nil {
		return fmt.Sprintf("Error checking target role: %v", err)
	} else if isRoot {
		return fmt.Sprintf("Error: cannot delete Root-direct orchestrator %q", name)
	}
	if owned, err := ts.IsOwnedByOtherOrchestrator(caller, name); err != nil {
		return fmt.Sprintf("Error checking target ownership: %v", err)
	} else if owned {
		return fmt.Sprintf("Error: cannot delete agent %q because it belongs to another orchestrator's subtree", name)
	}
	if hasExtMgr, err := ts.HasManagerOutsideSubtree(caller, name); err != nil {
		return fmt.Sprintf("Error checking target managers: %v", err)
	} else if hasExtMgr {
		return fmt.Sprintf("Error: cannot delete agent %q because it has a manager outside your subtree", name)
	}

	agentSvc := service.NewAgentService()
	agentSvc.SetOnDelete(func(deleted string) {
		_ = ts.RemoveAgent(deleted)
	})
	if err := agentSvc.Delete(name); err != nil {
		return fmt.Sprintf("Error deleting agent %q: %v", name, err)
	}
	_ = ts.EmitExternalEvent("agent.updated")

	return marshalJSON(map[string]any{
		"deleted": true,
		"name":    name,
	})
}

// --- Context .md Files ---

func (t *TeamsTool) handleListAgentContext(rawName string) string {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return "Error: name is required"
	}
	if name == tstore.UserActorID {
		return "Error: 'user' is not an agent"
	}

	fileSvc := service.NewFileService()
	files, err := fileSvc.ListContext(name)
	if err != nil {
		return fmt.Sprintf("Error listing context files: %v", err)
	}

	filtered := make([]service.ContextFile, 0, len(files))
	for _, f := range files {
		if isBlockedContextFile(f.Path) {
			continue
		}
		filtered = append(filtered, f)
	}

	return marshalJSON(map[string]any{
		"name":  name,
		"files": filtered,
	})
}

func (t *TeamsTool) handleReadAgentContext(rawName, rawPath string) string {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return "Error: name is required"
	}
	if name == tstore.UserActorID {
		return "Error: 'user' is not an agent"
	}
	cleaned, err := validateSafeContextPath(rawPath)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}

	fileSvc := service.NewFileService()
	content, err := fileSvc.ReadContext(name, cleaned)
	if err != nil {
		return fmt.Sprintf("Error reading context file: %v", err)
	}
	return marshalJSON(content)
}

func (t *TeamsTool) handleWriteAgentContext(ts *tstore.Store, caller string, args teamsArgs) string {
	name, err := t.checkMutableAgentTarget(ts, caller, args.Name)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	cleaned, err := validateSafeContextPath(args.Path)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}

	mode := strings.ToLower(strings.TrimSpace(args.Mode))
	if mode == "" {
		mode = "replace"
	}
	if mode != "replace" && mode != "append" {
		return fmt.Sprintf("Error: mode must be 'replace' or 'append', got %q", args.Mode)
	}

	fileSvc := service.NewFileService()
	finalContent := args.Content
	if mode == "append" {
		existing, rErr := fileSvc.ReadContext(name, cleaned)
		if rErr != nil && !errors.Is(rErr, service.ErrPathNotFound) {
			return fmt.Sprintf("Error reading existing context file for append: %v", rErr)
		}
		finalContent = existing.Content + args.Content
	}
	if len(finalContent) > maxContextWriteBytes {
		return fmt.Sprintf("Error: resulting context file exceeds maximum allowed size of %d bytes", maxContextWriteBytes)
	}

	written, err := fileSvc.WriteContext(name, cleaned, finalContent)
	if err != nil {
		return fmt.Sprintf("Error writing context file: %v", err)
	}
	return marshalJSON(map[string]any{
		"written":  true,
		"name":     name,
		"path":     written.Path,
		"mode":     mode,
		"size":     written.Size,
		"mod_time": written.ModTime,
	})
}

// --- Team Graph ---

func (t *TeamsTool) handleGetTeamGraph(ts *tstore.Store) string {
	graph, err := ts.GetGraph()
	if err != nil {
		return fmt.Sprintf("Error loading team graph: %v", err)
	}
	return marshalJSON(graph)
}

func (t *TeamsTool) handleAddTeamNode(ts *tstore.Store, caller string, args teamsArgs, rawMap map[string]json.RawMessage) string {
	if err := rejectForbiddenKeys(rawMap, "can_manage_team"); err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	agentName := strings.TrimSpace(args.AgentName)
	if agentName == "" {
		return "Error: agent_name is required"
	}
	if agentName == tstore.UserActorID {
		return "Error: cannot modify the Root 'user' node"
	}
	if agentName == caller {
		return fmt.Sprintf("Error: cannot modify your own team node (%q)", caller)
	}
	if err := agentdir.ValidateName(agentName); err != nil {
		return fmt.Sprintf("Error: invalid agent_name: %v", err)
	}
	if !agentdir.AgentInitialized(agentName) {
		return fmt.Sprintf("Error: agent %q is not registered", agentName)
	}
	if owned, err := ts.IsOwnedByOtherOrchestrator(caller, agentName); err != nil {
		return fmt.Sprintf("Error checking ownership: %v", err)
	} else if owned {
		return fmt.Sprintf("Error: cannot modify node %q because it belongs to another orchestrator's subtree", agentName)
	}

	node, err := ts.UpsertNode(agentName, tstore.NodePatch{
		Instructions:       args.Instructions,
		MaxConcurrentCards: args.MaxConcurrentCards,
	})
	if err != nil {
		return fmt.Sprintf("Error adding team node: %v", err)
	}
	return marshalJSON(map[string]any{"node": node})
}

func (t *TeamsTool) handleUpdateTeamNode(ts *tstore.Store, caller string, args teamsArgs, rawMap map[string]json.RawMessage) string {
	if err := rejectForbiddenKeys(rawMap, "can_manage_team"); err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	agentName := strings.TrimSpace(args.AgentName)
	if agentName == "" {
		return "Error: agent_name is required"
	}
	if agentName == tstore.UserActorID {
		return "Error: cannot modify the Root 'user' node"
	}
	if agentName == caller {
		return fmt.Sprintf("Error: cannot modify your own team node (%q)", caller)
	}
	if args.Instructions == nil && args.MaxConcurrentCards == nil {
		return "Error: update_team_node requires instructions and/or max_concurrent_cards"
	}

	graph, err := ts.GetGraph()
	if err != nil {
		return fmt.Sprintf("Error loading team graph: %v", err)
	}
	if !graphHasNode(graph, agentName) {
		return fmt.Sprintf("Error: node %q is not on the team canvas (use add_team_node or add_team_edge first)", agentName)
	}
	if owned, err := ts.IsOwnedByOtherOrchestrator(caller, agentName); err != nil {
		return fmt.Sprintf("Error checking ownership: %v", err)
	} else if owned {
		return fmt.Sprintf("Error: cannot update node %q because it belongs to another orchestrator's subtree", agentName)
	}
	subtree, err := ts.SubtreeOf(caller)
	if err != nil {
		return fmt.Sprintf("Error checking caller subtree: %v", err)
	}
	if !subtree[agentName] && graphHasIncomingEdge(graph, agentName) {
		return fmt.Sprintf("Error: node %q is outside your team subtree", agentName)
	}

	node, err := ts.UpsertNode(agentName, tstore.NodePatch{
		Instructions:       args.Instructions,
		MaxConcurrentCards: args.MaxConcurrentCards,
	})
	if err != nil {
		return fmt.Sprintf("Error updating team node: %v", err)
	}
	return marshalJSON(map[string]any{"node": node})
}

func (t *TeamsTool) handleRemoveTeamNode(ts *tstore.Store, caller, rawAgentName string) string {
	agentName := strings.TrimSpace(rawAgentName)
	if agentName == "" {
		return "Error: agent_name is required"
	}
	if agentName == tstore.UserActorID {
		return "Error: cannot remove the Root 'user' node"
	}
	if agentName == caller {
		return fmt.Sprintf("Error: cannot remove yourself (%q) from the team", caller)
	}

	graph, err := ts.GetGraph()
	if err != nil {
		return fmt.Sprintf("Error loading team graph: %v", err)
	}
	if !graphHasNode(graph, agentName) {
		return fmt.Sprintf("Error: node %q is not on the team canvas", agentName)
	}
	if isRoot, err := ts.IsRootDirect(agentName); err != nil {
		return fmt.Sprintf("Error checking target role: %v", err)
	} else if isRoot {
		return fmt.Sprintf("Error: cannot remove Root-direct orchestrator %q from the team", agentName)
	}
	if hasExtMgr, err := ts.HasManagerOutsideSubtree(caller, agentName); err != nil {
		return fmt.Sprintf("Error checking node managers: %v", err)
	} else if hasExtMgr {
		return fmt.Sprintf("Error: cannot remove node %q because it has a manager outside your subtree; use remove_team_edge to detach your own edge instead", agentName)
	}
	if owned, err := ts.IsOwnedByOtherOrchestrator(caller, agentName); err != nil {
		return fmt.Sprintf("Error checking ownership: %v", err)
	} else if owned {
		return fmt.Sprintf("Error: cannot remove node %q because it belongs to another orchestrator's subtree", agentName)
	}

	activeCards, _ := t.countCardsByAgent()
	var warnings []string
	if n := activeCards[agentName]; n > 0 {
		warnings = append(warnings, fmt.Sprintf("agent %q still has %d active Kanban card(s) assigned", agentName, n))
	}

	if err := ts.RemoveNode(agentName); err != nil {
		return fmt.Sprintf("Error removing team node: %v", err)
	}

	out := map[string]any{
		"removed":    true,
		"agent_name": agentName,
	}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	return marshalJSON(out)
}

func (t *TeamsTool) handleAddTeamEdge(ts *tstore.Store, caller string, args teamsArgs) string {
	parent := ""
	child := ""
	label := ""
	hint := ""
	if args.Parent != nil {
		parent = strings.TrimSpace(*args.Parent)
	}
	if args.Child != nil {
		child = strings.TrimSpace(*args.Child)
	}
	if args.Label != nil {
		label = strings.TrimSpace(*args.Label)
	}
	if args.Hint != nil {
		hint = strings.TrimSpace(*args.Hint)
	}

	if parent == "" || child == "" {
		return "Error: parent and child are required"
	}
	if parent == tstore.UserActorID || child == tstore.UserActorID {
		return "Error: edges connected to Root ('user') cannot be created by agents"
	}

	subtree, err := ts.SubtreeOf(caller)
	if err != nil {
		return fmt.Sprintf("Error checking caller subtree: %v", err)
	}
	if !subtree[parent] {
		return fmt.Sprintf("Error: parent %q is outside your team subtree", parent)
	}
	if owned, err := ts.IsOwnedByOtherOrchestrator(caller, child); err != nil {
		return fmt.Sprintf("Error checking child ownership: %v", err)
	} else if owned {
		return fmt.Sprintf("Error: child %q belongs to another orchestrator's subtree and cannot be attached", child)
	}

	edge, err := ts.CreateEdge(tstore.CreateEdgeInput{
		Parent: parent,
		Child:  child,
		Label:  label,
		Hint:   hint,
	})
	if err != nil {
		return fmt.Sprintf("Error adding team edge: %v", err)
	}
	return marshalJSON(map[string]any{"edge": edge})
}

func (t *TeamsTool) handleUpdateTeamEdge(ts *tstore.Store, caller string, args teamsArgs) string {
	edgeID := strings.TrimSpace(args.EdgeID)
	if edgeID == "" {
		return "Error: edge_id is required"
	}

	graph, err := ts.GetGraph()
	if err != nil {
		return fmt.Sprintf("Error loading team graph: %v", err)
	}
	existing, found := findEdge(graph, edgeID)
	if !found {
		return fmt.Sprintf("Error: team edge %q not found", edgeID)
	}
	if existing.Parent == tstore.UserActorID || existing.Child == tstore.UserActorID {
		return "Error: Root ('user') edges cannot be modified by agents"
	}

	subtree, err := ts.SubtreeOf(caller)
	if err != nil {
		return fmt.Sprintf("Error checking caller subtree: %v", err)
	}
	if !subtree[existing.Parent] {
		return fmt.Sprintf("Error: edge %q originates outside your team subtree", edgeID)
	}

	nextParent := existing.Parent
	nextChild := existing.Child
	if args.Parent != nil {
		nextParent = strings.TrimSpace(*args.Parent)
	}
	if args.Child != nil {
		nextChild = strings.TrimSpace(*args.Child)
	}
	if nextParent == tstore.UserActorID || nextChild == tstore.UserActorID {
		return "Error: edges cannot be reparented to or from Root ('user') by agents"
	}
	if !subtree[nextParent] {
		return fmt.Sprintf("Error: parent %q is outside your team subtree", nextParent)
	}
	if nextChild != existing.Child {
		if owned, err := ts.IsOwnedByOtherOrchestrator(caller, nextChild); err != nil {
			return fmt.Sprintf("Error checking child ownership: %v", err)
		} else if owned {
			return fmt.Sprintf("Error: child %q belongs to another orchestrator's subtree", nextChild)
		}
	}

	edge, err := ts.UpdateEdge(edgeID, tstore.UpdateEdgeInput{
		Parent: args.Parent,
		Child:  args.Child,
		Label:  args.Label,
		Hint:   args.Hint,
	})
	if err != nil {
		return fmt.Sprintf("Error updating team edge: %v", err)
	}
	return marshalJSON(map[string]any{"edge": edge})
}

func (t *TeamsTool) handleRemoveTeamEdge(ts *tstore.Store, caller, rawEdgeID string) string {
	edgeID := strings.TrimSpace(rawEdgeID)
	if edgeID == "" {
		return "Error: edge_id is required"
	}

	graph, err := ts.GetGraph()
	if err != nil {
		return fmt.Sprintf("Error loading team graph: %v", err)
	}
	existing, found := findEdge(graph, edgeID)
	if !found {
		return fmt.Sprintf("Error: team edge %q not found", edgeID)
	}
	if existing.Parent == tstore.UserActorID {
		return "Error: Root ('user') edges cannot be removed by agents"
	}

	subtree, err := ts.SubtreeOf(caller)
	if err != nil {
		return fmt.Sprintf("Error checking caller subtree: %v", err)
	}
	if !subtree[existing.Parent] {
		return fmt.Sprintf("Error: edge %q originates outside your team subtree", edgeID)
	}

	if err := ts.DeleteEdge(edgeID); err != nil {
		return fmt.Sprintf("Error removing team edge: %v", err)
	}
	return marshalJSON(map[string]any{
		"removed": true,
		"edge_id": edgeID,
	})
}

// --- Guardrails & Helpers ---

func (t *TeamsTool) checkMutableAgentTarget(ts *tstore.Store, caller, rawName string) (string, error) {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return "", errors.New("name is required")
	}
	if name == tstore.UserActorID {
		return "", errors.New("'user' is the Root actor, not a manageable agent")
	}
	if name == caller {
		return "", fmt.Errorf("cannot perform this action on yourself (%q)", caller)
	}
	if err := agentdir.ValidateName(name); err != nil {
		return "", fmt.Errorf("invalid agent name: %w", err)
	}
	if !agentdir.AgentInitialized(name) {
		return "", fmt.Errorf("agent %q not found", name)
	}
	if owned, err := ts.IsOwnedByOtherOrchestrator(caller, name); err != nil {
		return "", fmt.Errorf("check ownership: %w", err)
	} else if owned {
		return "", fmt.Errorf("agent %q belongs to another orchestrator's subtree", name)
	}
	return name, nil
}

func validateSafeRuntimeInput(rt *service.OnboardRuntimeInput) error {
	if rt == nil {
		return nil
	}
	if strings.TrimSpace(rt.APIKey) != "" {
		return errors.New("raw runtime.api_key cannot be supplied via teams tool; configure runtime defaults or CLI login instead")
	}
	if strings.TrimSpace(rt.Command) != "" {
		return errors.New("runtime.command override is not allowed via teams tool; use preset defaults or global runtime_defaults instead")
	}
	if len(rt.Args) > 0 {
		return errors.New("runtime.args override is not allowed via teams tool; use preset defaults or global runtime_defaults instead")
	}
	if strings.TrimSpace(rt.PermissionMode) != "" {
		return errors.New("runtime.permission_mode override is not allowed via teams tool; it inherits preset or global runtime_defaults")
	}
	return nil
}

func rejectForbiddenKeys(rawMap map[string]json.RawMessage, forbidden ...string) error {
	for _, key := range forbidden {
		if _, exists := rawMap[key]; exists {
			return fmt.Errorf("parameter %q is not allowed via the teams tool for security reasons", key)
		}
	}
	return nil
}

func isBlockedContextFile(relPath string) bool {
	cleaned := strings.TrimSpace(relPath)
	cleaned = strings.TrimPrefix(cleaned, "/")
	cleaned = strings.TrimPrefix(cleaned, "home/")
	cleaned = path.Clean(cleaned)
	base := strings.ToUpper(path.Base(cleaned))
	return base == "SECURITY.MD" || base == "BOOTSTRAP.MD"
}

func validateSafeContextPath(relPath string) (string, error) {
	rel := strings.TrimSpace(relPath)
	rel = strings.TrimPrefix(rel, "/")
	rel = strings.TrimPrefix(rel, "home/")
	if rel == "" {
		return "", errors.New("path is required")
	}
	if strings.ContainsAny(rel, "\\:\x00") {
		return "", errors.New("path contains unsupported characters")
	}
	cleaned := path.Clean(rel)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", errors.New("path traversal is not allowed")
	}
	if isBlockedContextFile(cleaned) {
		return "", fmt.Errorf("%s is protected and cannot be accessed or modified via teams tool", path.Base(cleaned))
	}
	if !strings.EqualFold(path.Ext(cleaned), ".md") {
		return "", errors.New("only .md files are allowed")
	}
	if strings.Contains(cleaned, "/") {
		if !strings.HasPrefix(cleaned, "memory/") {
			return "", errors.New("only root context .md files or memory/*.md files are allowed")
		}
		return cleaned, nil
	}
	if !allowedCoreContextFiles[cleaned] {
		return "", fmt.Errorf("%s is not in the allowed context file list (allowed: AGENTS.md, HEARTBEAT.md, IDENTITY.md, MEMORY.md, SOUL.md, TOOLS.md, USER.md, or memory/*.md)", cleaned)
	}
	return cleaned, nil
}

func knownBuiltinToolSet() map[string]bool {
	names := onboard.BuiltinToolNames()
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	return set
}

func computeDisabledToolsFromAllowlist(enableTools []string) ([]string, error) {
	known := knownBuiltinToolSet()
	allowSet := make(map[string]bool, len(enableTools))
	for _, raw := range enableTools {
		canonical := onboard.CanonicalToolName(strings.TrimSpace(raw))
		if canonical == "" {
			continue
		}
		if restrictedBuiltinTools[canonical] {
			return nil, fmt.Errorf("cannot enable restricted built-in tool %q via teams tool", canonical)
		}
		if !known[canonical] {
			return nil, fmt.Errorf("unknown built-in tool %q", raw)
		}
		allowSet[canonical] = true
	}
	disabled := make([]string, 0, len(known))
	for _, name := range onboard.BuiltinToolNames() {
		// Leave "teams" untouched in tools.json (non-Root agents are already gated
		// by can_manage_team == 0 at exposure & execution time; keeping it unset
		// ensures promoting the agent to Root in Teams Inspector works immediately).
		if name == "teams" {
			continue
		}
		if !allowSet[name] {
			disabled = append(disabled, name)
		}
	}
	return disabled, nil
}

func validateDisableToolsList(disableTools []string) ([]string, error) {
	known := knownBuiltinToolSet()
	out := make([]string, 0, len(disableTools))
	seen := make(map[string]bool, len(disableTools))
	for _, raw := range disableTools {
		canonical := onboard.CanonicalToolName(strings.TrimSpace(raw))
		if canonical == "" {
			continue
		}
		if !known[canonical] {
			return nil, fmt.Errorf("unknown built-in tool %q", raw)
		}
		if !seen[canonical] {
			seen[canonical] = true
			out = append(out, canonical)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (t *TeamsTool) countCardsByAgent() (active map[string]int, inProgress map[string]int) {
	active = make(map[string]int)
	inProgress = make(map[string]int)
	if t.openKanbanStore == nil {
		return active, inProgress
	}
	ks, err := t.openKanbanStore()
	if err != nil {
		return active, inProgress
	}
	defer ks.Close()

	cards, err := ks.ListCards(kstore.CardFilter{Limit: 500})
	if err != nil {
		return active, inProgress
	}
	for _, c := range cards {
		assignee := strings.TrimSpace(c.Assignee)
		if assignee == "" {
			continue
		}
		switch c.Status {
		case kstore.StatusTodo, kstore.StatusInProgress, kstore.StatusBlocked, kstore.StatusReview:
			active[assignee]++
		}
		if c.Status == kstore.StatusInProgress {
			inProgress[assignee]++
		}
	}
	return active, inProgress
}

func graphHasNode(g tstore.Graph, id string) bool {
	for _, n := range g.Nodes {
		if n.ID == id {
			return true
		}
	}
	return false
}

func graphHasIncomingEdge(g tstore.Graph, id string) bool {
	for _, e := range g.Edges {
		if e.Child == id {
			return true
		}
	}
	return false
}

func findEdge(g tstore.Graph, edgeID string) (tstore.Edge, bool) {
	for _, e := range g.Edges {
		if e.ID == edgeID {
			return e, true
		}
	}
	return tstore.Edge{}, false
}

func nonNilSorted(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	out := append([]string(nil), items...)
	sort.Strings(out)
	return out
}

func marshalJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("Error formatting response: %v", err)
	}
	return string(data)
}
