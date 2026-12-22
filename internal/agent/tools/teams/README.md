# Teams Tool

The Teams tool (`teams`) lets eligible **Root-direct orchestrator agents** (agents connected directly under `user` in Cockpit Teams with `can_manage_team = 1`) inspect registered agents and host runtimes, provision and configure specialist agents, manage safe `.md` context files, control agent daemons, and edit their own team delegation subtree.

Both native Myaaw agents and external CLI runtimes (via `myaaw mcp-bridge`) call the same `teams` tool. It executes locally against the shared Control Plane services, `internal/onboard`, and `~/.myaaw/controlplane/controlplane.db` (SQLite WAL), emitting transactional `team.updated` and `agent.updated` events so the WebUI Cockpit refreshes live within 500 ms.

For architecture diagrams, single-source `can_manage_team` eligibility, subtree isolation, and live SSE sync details, see [Team & Agent Management](../../../../docs/agents/team-management.md) and [Multi-Agent Teams & Kanban](../../../../docs/agents/teams-and-kanban.md).

## Function Name

`teams` (exposed as `mcp:myaaw:teams` over `myaaw mcp-bridge`; both inherit `"teams"` approval allow/deny rules and support per-action rules such as `teams:delete_agent`).

- **Single-source dynamic exposure:** Controlled exclusively via `team_nodes.can_manage_team` (**Root Manager Permissions** in Cockpit Teams). Hidden from LLM tool definitions (both native and `mcp-bridge`) unless `teams.CanManageTeam(caller)` is true (`user -> caller` edge exists **and** `team_nodes.can_manage_team = 1`). Always hidden from `/app/tools` (`ToolsService.List`) and `GET /capabilities`, rejected by `ToggleBuiltin`, and unaffected by `tools/tools.json`.
- **Sub-agents:** Permanently excluded from `subagent` runs.
- **Swarm alias:** Both the `teams` tool description and the Root-direct `<team>` prompt treat `"swarm"` / `"agent swarm"` / `"swarm agent"` as an alias for Cockpit Team management so requests to build or manage a swarm route directly to `teams`.

## Actions

| Category | Action | Access | Purpose | Required parameters |
| :--- | :--- | :--- | :--- | :--- |
| **Inspect Agents** | `list_agents` | Read | List all registered agents with runtime status (`idle`/`busy`/`stopped`), port, runtime preset/model, masked `providers[]` summary, color, tool/skill counts, team membership, managers, direct reports, and active card counts | - |
| | `get_agent` | Read | Fetch detailed masked config for one agent (runtime, model/thinking, masked providers, enabled/disabled built-in tools, installed skills, daemon status, and team position) | `name` |
| | `list_capabilities` | Read | Return available runtimes (`installed`, version, `auth` status, masked `defaults`, `used_by_agents`), selectable built-in tools (excluding `teams` & `computer`, with `core_coding_tools`), embedded built-in skills with `SKILL.md` descriptions, native provider presets, and valid `agent_colors` | - |
| | `probe_runtime_options` | Read | Dynamically probe live `models` and `thinking_levels` supported by an external runtime preset | `preset` |
| **Manage Agents** | `create_agent` | Mutate | Provision a new isolated agent via `onboard.Initialize` + `onboard.Apply` (auto-allocates `PORT`, generates `A2A_TOKEN`, syncs bidirectional `contacts.json`, optionally writes `.md` files, adds to team, and starts daemon) | `name` |
| | `update_agent` | Mutate | Patch non-secret agent settings (`agent_color`, `runtime`, `provider`, or `clone_provider_from`); returns `restart_required` | `name` |
| | `update_agent_tools` | Mutate | Set built-in tools allowlist (`enable_tools`) or partial patch (`builtin_tools`); rejects `teams` and `computer`; live-reloaded via `fsnotify` | `name` |
| | `update_agent_skills` | Mutate | Set built-in skills allowlist (`enable_skills`) or install/enable/disable individual skills (`skill_states` or polymorphic `skills`) | `name` |
| | `start_agent` | Mutate | Start the target agent's daemon (idempotent if already running) | `name` |
| | `stop_agent` | Mutate | Stop the target agent's daemon (cannot stop self) | `name` |
| | `restart_agent` | Mutate | Restart the target agent's daemon (cannot restart self) | `name` |
| | `delete_agent` | Mutate | Permanently delete an agent via `service.AgentService.Delete` (parity with CLI & WebUI; protected targets rejected) | `name` |
| **Context `.md`** | `list_agent_context` | Read | List allowed `.md` context files on the target agent with size and `mod_time` | `name` |
| | `read_agent_context` | Read | Read one allowed `.md` context file on the target agent (rejects `SECURITY.md` and `BOOTSTRAP.md`) | `name`, `path` |
| | `write_agent_context` | Mutate | Write or append one allowed `.md` context file (`SOUL.md`, `AGENTS.md`, `TOOLS.md`, `IDENTITY.md`, `USER.md`, `HEARTBEAT.md`, `MEMORY.md`, `memory/*.md`); hard-blocks `SECURITY.md` and `BOOTSTRAP.md` | `name`, `path`, `content` |
| **Manage Team** | `get_team_graph` | Read | Return the active Team graph (`diagram_id`, `default_max_concurrent_cards`, `nodes` with `can_manage_team`, and `edges`) | - |
| | `add_team_node` | Mutate | Place a registered agent on the Team canvas with automatic `(x, y)` placement | `agent_name` |
| | `update_team_node` | Mutate | Update `instructions` and/or `max_concurrent_cards` on a node in caller's subtree (cannot touch `user` or `can_manage_team`) | `agent_name` |
| | `remove_team_node` | Mutate | Remove a node in caller's subtree and its incident edges (warns if active Kanban cards exist; rejects `user`, self, Root-direct peers, or specialists shared with another orchestrator) | `agent_name` |
| | `add_team_edge` | Mutate | Add a directed delegation edge `parent -> child` with `label` and `hint` (DAG-validated, auto-adds/places missing nodes, forbids `user` as parent or child) | `parent`, `child` |
| | `update_team_edge` | Mutate | Update `label`, `hint`, or reparent a non-Root edge within caller's subtree | `edge_id` |
| | `remove_team_edge` | Mutate | Remove a non-Root delegation edge within caller's subtree (cannot remove `user -> *` edges) | `edge_id` |

## Parameters

| Parameter | Type | Used by | Description |
| :--- | :--- | :--- | :--- |
| `action` | `string` | **All (required)** | One of the 22 actions listed above. |
| `name` | `string` | `get_agent`, `create_agent`, `update_agent`, `update_agent_tools`, `update_agent_skills`, `start_agent`, `stop_agent`, `restart_agent`, `delete_agent`, `list_agent_context`, `read_agent_context`, `write_agent_context` | Target agent name (`^[A-Za-z0-9][A-Za-z0-9_-]*$`, max 64 chars). |
| `preset` | `string` | `probe_runtime_options` | External runtime preset ID (e.g. `"codex"`, `"antigravity"`, `"claude_code"`, `"opencode"`, `"deepseek_harness"`, `"pi"`, `"omp"`). |
| `command` | `string` | `probe_runtime_options` | Optional custom CLI binary override when probing runtime options. |
| `args` | `string[]` | `probe_runtime_options` | Optional custom CLI arguments override when probing runtime options. |
| `runtime` | `object` | `create_agent`, `update_agent` | Runtime engine configuration (`type`, `preset`, `working_dir`, `additional_dirs`, `model`, `thinking_level`, `session_mode`, `auth_source`, `api_key_env`, `mcp_bridge`, `idle_timeout_seconds`; `command`, `args`, `permission_mode`, and raw `api_key` are rejected and inherited from preset/global `runtime_defaults`). |
| `clone_provider_from` | `string` | `create_agent`, `update_agent` | Source agent name to clone **only** one native LLM provider config from (server-side; never exposes API keys and never copies Telegram/Discord channels, heartbeat, cron, or `.env`). |
| `clone_provider_name` | `string` | `create_agent`, `update_agent` | Optional provider name when the `clone_provider_from` source agent has more than one native provider configured. |
| `provider` | `object` | `create_agent`, `update_agent` | Non-secret provider overrides (`name`, `type`, `default_provider`, `model`, `default_model`, `thinking_level`, `auth_mode`, `credential_id`). Raw `api_key` values are rejected. |
| `agent_color` | `string` | `create_agent`, `update_agent` | Myaaw mascot/palette color key for the agent (valid keys returned in `list_capabilities` as `agent_colors`). |
| `enable_tools` | `string[]` | `create_agent`, `update_agent_tools` | Least-privilege whitelist of built-in tools to enable (all other selectable built-in tools are disabled automatically; `teams` and `computer` are rejected). |
| `disable_tools` | `string[]` | `create_agent` | Alternative list of built-in tools to disable (prefer `enable_tools` for least-privilege provisioning). |
| `builtin_tools` | `map[string]bool` | `update_agent_tools` | Partial patch toggling specific built-in tools on or off (`teams` and `computer` are rejected). |
| `skills` | `string[]` \| `map[string]bool` | `create_agent`, `update_agent_skills` | Schema-declared as `string[]` whitelist of embedded built-in skills to install on `create_agent` (`[]` = none). On `update_agent_skills`, the tool also accepts polymorphic `skills` (`string[]` or `map[string]bool`) alongside `skill_states` for compatibility. |
| `enable_skills` | `string[]` | `update_agent_skills`, `create_agent` | Full whitelist of embedded built-in skills to synchronize via `onboard.SyncSkills` (also accepted on `create_agent`). |
| `skill_states` | `map[string]bool` | `update_agent_skills` | Schema-preferred per-skill install/enable/disable boolean map for `update_agent_skills` (e.g. `{"weather": true}`), avoiding strict schema conflicts with `skills: string[]`. |
| `context_files` | `map[string]string` | `create_agent` | Optional initial content for allowed `.md` context files (e.g. `{"SOUL.md": "...", "AGENTS.md": "..."}`). Rejects `SECURITY.md` and `BOOTSTRAP.md`. |
| `auto_start` | `boolean` | `create_agent` | Start the newly created agent daemon immediately after onboarding (default `false`). |
| `add_to_team` | `object` | `create_agent` | Optional one-shot team placement `{parent, label?, hint?, instructions?, max_concurrent_cards?}` (`parent` defaults to caller; cannot be `"user"`). |
| `path` | `string` | `read_agent_context`, `write_agent_context` | Relative path inside target agent's `home/`: one of `SOUL.md`, `AGENTS.md`, `TOOLS.md`, `IDENTITY.md`, `USER.md`, `HEARTBEAT.md`, `MEMORY.md`, or `memory/*.md`. |
| `content` | `string` | `write_agent_context` | Markdown content to write or append (max 128 KB). |
| `mode` | `string` | `write_agent_context` | `"replace"` (default) or `"append"`. |
| `agent_name` | `string` | `add_team_node`, `update_team_node`, `remove_team_node` | Registered agent name on the Team canvas (cannot be `"user"`). |
| `instructions` | `string` | `add_team_node`, `update_team_node` | Role-specific guidance layered into `<team>` (max 2000 chars). |
| `max_concurrent_cards` | `integer` | `add_team_node`, `update_team_node` | Per-agent Kanban parallel card cap (`0` = inherit team default, `1`–`50` = custom override). |
| `edge_id` | `string` | `update_team_edge`, `remove_team_edge` | Team edge UUID from `get_team_graph`. |
| `parent` | `string` | `add_team_edge`, `update_team_edge` | Delegating manager agent name (must be inside `SubtreeOf(caller)`; `"user"` is forbidden). |
| `child` | `string` | `add_team_edge`, `update_team_edge` | Report agent name (must be inside `SubtreeOf(caller)` or unattached; `"user"` and other Root-direct orchestrators are forbidden). |
| `label` | `string` | `add_team_edge`, `update_team_edge` | Role nickname displayed on the Team edge and `<team>` block (max 20 chars). |
| `hint` | `string` | `add_team_edge`, `update_team_edge` | Routing hint telling the parent when to delegate to `child` (max 280 chars). |

## Usage Examples

### Discover Host Runtimes, Tools, and Skills

```json
{
  "action": "list_capabilities"
}
```

### Probe Live Models for an External CLI Runtime

```json
{
  "action": "probe_runtime_options",
  "preset": "codex"
}
```

### Create a Native Specialist Agent (One-Shot + Safe Provider Clone + Team Attachment)

```json
{
  "action": "create_agent",
  "name": "researcher",
  "clone_provider_from": "orch",
  "provider": {
    "model": "deepseek-chat"
  },
  "agent_color": "mint",
  "enable_tools": ["filesystem", "python", "kanban", "extra_messages"],
  "skills": [],
  "context_files": {
    "SOUL.md": "# Soul\n\nConcise, evidence-driven technical researcher.",
    "AGENTS.md": "# Instructions\n\nVerify sources before reporting and write findings into the card working directory."
  },
  "auto_start": true,
  "add_to_team": {
    "parent": "orch",
    "label": "Researcher",
    "hint": "Literature review, competitor analysis, and asset collection"
  }
}
```

### Create an External CLI Coding Agent (Inheriting Global Runtime Defaults)

```json
{
  "action": "create_agent",
  "name": "coder-codex",
  "runtime": {
    "preset": "codex",
    "model": "gpt-5.4",
    "thinking_level": "medium",
    "mcp_bridge": true
  },
  "enable_tools": ["kanban", "extra_messages"],
  "skills": [],
  "auto_start": true,
  "add_to_team": {
    "parent": "orch",
    "label": "Engineer",
    "hint": "Backend/frontend implementation and automated tests"
  }
}
```

### Patch Tools or Skills on an Existing Agent

```json
{
  "action": "update_agent_tools",
  "name": "researcher",
  "builtin_tools": {
    "bash": false,
    "python": true
  }
}
```

```json
{
  "action": "update_agent_skills",
  "name": "researcher",
  "enable_skills": ["weather"]
}
```

```json
{
  "action": "update_agent_skills",
  "name": "researcher",
  "skill_states": {
    "weather": true,
    "notes": false
  }
}
```

### Read and Update an Agent's `.md` Context

```json
{
  "action": "read_agent_context",
  "name": "researcher",
  "path": "AGENTS.md"
}
```

```json
{
  "action": "write_agent_context",
  "name": "researcher",
  "path": "AGENTS.md",
  "mode": "append",
  "content": "\n- Always cite file paths and line numbers in Kanban result summaries.\n"
}
```

### Manage Team Graph Edges & Node Settings

```json
{
  "action": "add_team_edge",
  "parent": "orch",
  "child": "qa-bot",
  "label": "QA",
  "hint": "End-to-end verification and regression testing"
}
```

```json
{
  "action": "update_team_node",
  "agent_name": "coder-codex",
  "max_concurrent_cards": 4,
  "instructions": "Run go test before calling kanban submit_result."
}
```

### Lifecycle Control & Deletion

```json
{
  "action": "restart_agent",
  "name": "researcher"
}
```

```json
{
  "action": "delete_agent",
  "name": "temp-worker"
}
```

## Security Guardrails

- **Execution-time re-verification:** Every `CallTool` call re-checks `IsRootDirect(caller) && CanManageTeam(caller)` against `~/.myaaw/controlplane/controlplane.db`. Toggling off **Allow creating agents & editing team** in Teams Inspector (or removing `user -> caller`) takes effect immediately even for active sessions.
- **Multi-orchestrator subtree isolation:** Mutations are scoped strictly to `SubtreeOf(caller)` (all descendants under `caller`) plus unattached agents. Callers cannot modify `user`, any `user -> *` edge, other Root-direct orchestrators, or agents belonging to another orchestrator's subtree.
- **Protected targets & no self-mutation:** Self-mutation (`name == caller` / `agent_name == caller`) is rejected across **all** agent and node mutation actions (`update_agent`, `update_agent_tools`, `update_agent_skills`, `start_agent`, `stop_agent`, `restart_agent`, `delete_agent`, `write_agent_context`, `add_team_node`, `update_team_node`, `remove_team_node`). `delete_agent` also unconditionally protects `"default"`, `registry.Default`, and other Root-direct orchestrators.
- **No privilege escalation:** Callers cannot toggle `can_manage_team`, `builtin_tools.teams`, or `builtin_tools.computer`, cannot override `runtime.command`, `runtime.args`, or `runtime.permission_mode`, and cannot modify `approvals`, `.env`, raw API keys, or channel tokens (Telegram/Discord/ngrok).
- **Context file protection:** `write_agent_context` (and `read_agent_context` / `create_agent.context_files`) hard-blocks `SECURITY.md`, `BOOTSTRAP.md`, path traversal, and files outside the allowlist (`SOUL.md`, `AGENTS.md`, `TOOLS.md`, `IDENTITY.md`, `USER.md`, `HEARTBEAT.md`, `MEMORY.md`, `memory/*.md`; max 128 KB).
- **Provider cloning isolation:** `clone_provider_from` copies only a single native LLM provider configuration server-side; secrets are never returned to the LLM, and channels, heartbeat, cron, approvals, tools, and skills are never copied.

## External Runtimes & `mcp:myaaw:teams`

External CLI runtimes (Codex, Claude Code, Google Antigravity, OpenCode, DeepSeek Harness, Pi, ACP) access `teams` automatically through `myaaw --agent <name> mcp-bridge` as **`mcp:myaaw:teams`** whenever the agent is an eligible Root-direct orchestrator (`user -> agent` edge and `can_manage_team = 1` in Cockpit Teams).

- **Approval inheritance:** `"teams"` and `"mcp:myaaw:teams"` are included in `defaultApprovalsAllow` (matching `kanban`). Any per-orchestrator approval override — such as denying `teams:delete_agent` or removing `"teams"` from `approvals.allow` — applies identically to both native `teams` and `mcp:myaaw:teams`.
- **Live WebUI updates:** Mutations committed from either a native agent daemon or `mcp-bridge` record transactional `team.updated` / `agent.updated` outbox rows in `kanban_events`, which the Control Plane broadcasts on `GET /events` (`teams.updated` / `agents.updated`) within 500 ms.
