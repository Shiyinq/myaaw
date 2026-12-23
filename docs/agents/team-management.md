# Team & Agent Management (`teams`)

Myaaw lets **Root-direct orchestrator agents** — agents connected directly under **You** (`user -> <agent>`) in Cockpit **Teams** — inspect the local agent fleet, provision and configure specialist agents, edit safe `.md` context files, control agent daemons, and manage their own delegation subtree through the built-in **`teams`** tool.

Everything preserves Myaaw's core isolation model (**one process = one isolated agent**), prevents secret leakage and privilege escalation server-side, works identically across native `myaaw` agents and external CLI runtimes (`myaaw mcp-bridge`), and streams live updates to the WebUI Cockpit without a page reload.

> **Current scope:** The API, tool, and WebUI currently operate on the single active team (`default-team`). Multi-team management and preset switching are out of scope for this release, though `team_nodes (diagram_id, node_id)` and `internal/teams` helpers remain parameterized by `diagram_id` for forward compatibility.

For the complete tool action/parameter reference and JSON examples, see the [`teams` Tool README](../../internal/agent/tools/teams/README.md). For Kanban task delegation and card lifecycles, see [Multi-Agent Teams & Kanban](teams-and-kanban.md).

---

## 1. Architecture Overview

Like the built-in `kanban` tool, `teams` executes locally inside the calling agent process (or its `myaaw mcp-bridge` child process for external CLI runtimes). Instead of duplicating onboarding, lifecycle, or graph logic, `teams` acts as a thin authorization and validation adapter over the exact same Go services used by the CLI (`myaaw onboard` / `myaaw agent`) and Control Plane REST API.

```mermaid
flowchart LR
    Orch["Root-Direct Orchestrator\n(Native Engine or External CLI)"]
    Bridge["myaaw mcp-bridge\n(mcp:myaaw:teams)"]
    Tool["Built-in teams Tool\n(Eligibility + Subtree Guard)"]
    Svc["Control Plane Services\n(AgentService, ConfigService, FileService,\nToolsService, SkillService, ServerService,\nRuntimeManageService)"]
    Onboard["onboard.Initialize & Apply\n(PORT, A2A_TOKEN, contacts.json, .md)"]
    DB[("~/.myaaw/controlplane/controlplane.db\n(SQLite WAL: team_nodes, team_edges,\nruntime_defaults, kanban_events)")]
    CP["Control Plane\n(CockpitService + 500ms data_version watcher)"]
    UI["WebUI Cockpit\n(Teams Canvas & Agents Sidebar)"]

    Orch -->|"native teams tool"| Tool
    Orch -->|"stdio MCP"| Bridge --> Tool
    Tool -->|"re-checks CanManageTeam(caller)\n& SubtreeOf(caller)"| DB
    Tool --> Svc
    Svc --> Onboard
    Tool -->|"teams.Store + EmitExternalEvent\n(team.updated / agent.updated)"| DB
    DB -->|"PRAGMA data_version (≤500ms)"| CP
    CP -->|"GET /events SSE\n(teams.updated, agents.updated)"| UI
```

### Zero-Duplication Dependency Graph

To keep one source of truth across the CLI, WebUI, and `teams` tool without introducing Go import cycles, `internal/agent/tools/teams` is registered via blank import in `cmd/myaaw/main.go` only (never in `internal/onboard/registry.go`):

```text
cmd/myaaw/main.go → internal/agent/tools/teams → internal/services/controlplane/service → internal/onboard → internal/agent/tools
```

| `teams` Capability | Reused Core Implementation |
| :--- | :--- |
| `create_agent`, `update_agent` | `service.AgentService.Onboard(...)` → `onboard.Initialize` + `onboard.Apply` |
| `delete_agent` | `service.AgentService.Delete(...)` (identical to `myaaw agent delete` & `DELETE /agents/:name`) |
| `list_agents`, `get_agent` | `service.AgentService.List()` / `Get()` + `ConfigService.Config()` (masked) + `ToolsService.List()` + `SkillService.List()` |
| `list_capabilities` | `service.BuiltinCapabilities()` + `service.RuntimeManageService.List(ctx, true, false)` |
| `probe_runtime_options` | `service.ConfigService.ProbeRuntimeOptions(ctx, req, false)` |
| `start_agent`, `stop_agent`, `restart_agent` | `service.ServerService.Start()` / `Stop()` / `Restart()` / `Status()` |
| `list/read/write_agent_context` | `service.FileService.ListContext()` / `ReadContext()` / `WriteContext()` (+ `SECURITY.md` & `BOOTSTRAP.md` hard block) |
| `update_agent_tools`, `update_agent_skills` | `service.ToolsService.ToggleBuiltin()` / `onboard.SaveToolSelection()` + `service.SkillService` / `onboard.SyncSkills()` |
| Team graph mutations (`*_team_*`) | `internal/teams.Store` (same store as `CockpitService`) |

---

## 2. Single-Source Eligibility & Enable/Disable (`can_manage_team`)

In Myaaw, built-in tools omitted from `tools/tools.json` default to enabled (`true`). Rather than splitting control between `tools.json` and the Team graph (where stale `tools.json` entries could desync from the hierarchy), `teams` uses a **single source of truth** — `team_nodes.can_manage_team` in `controlplane.db` (controlled via **Root Manager Permissions** in Cockpit Teams) — enforced at both **exposure time** and **execution time**.

### Dynamic Team Eligibility (`controlplane.db` Schema v14)

The `team_nodes` table includes a boolean column with a safe default of `0`:

```sql
ALTER TABLE team_nodes ADD COLUMN can_manage_team INTEGER NOT NULL DEFAULT 0;
```

- **Clean non-Root default (`0`):** Every agent that is not directly under `user` (as well as the `user` root node itself) has `can_manage_team = 0`.
- **Automatic schema v14 backfill:** On upgrade from v13 to v14, only existing nodes with a direct `user -> node_id` edge are backfilled to `can_manage_team = 1`.
- **Automatic sync on topology changes:**
  - Creating a `user -> child` edge (or reparenting `child` directly under `user`) automatically sets `can_manage_team = 1` on `child`.
  - Deleting a `user -> child` edge (or moving `child` under another agent) automatically resets `can_manage_team = 0` on `child`.
- **Manual opt-out in Teams Inspector:** Selecting a Root-direct agent in `/app/cockpit/teams` displays the **Root Manager Permissions** toggle (**Allow creating agents & editing team**). Turning it off sets `can_manage_team = 0` while leaving the `user -> agent` edge intact; it stays `0` until you turn it back on.
- **Defense in depth:** `teams.CanManageTeam(caller)` verifies **both** conditions against `controlplane.db`:
  1. `team_nodes.can_manage_team != 0`, **and**
  2. `teams.IsRootDirect(caller)` (`EXISTS` edge `user -> caller` in `team_edges`).

### Hidden from `/app/tools` & `tools.json`

To prevent duplicate switches or stale `tools.json` state from drifting out of sync with Cockpit Teams:

- **`ToolsService.List` (`/app/tools`)** always omits `teams` for every agent (both non-Root and Root-direct), so it never appears in `/app/tools` or inflates agent tool counts.
- **`ToolsService.ToggleBuiltin`** rejects toggling `teams` (`ErrInvalidToolConfig`), directing callers to Cockpit Teams (**Root Manager Permissions**).
- **`BuiltinCapabilities()` (`GET /capabilities`)** omits `teams` from the new-agent onboarding wizard.
- **`internal/agent/tools/tools.go` (`isBuiltinEnabled`)** ignores any legacy/stale `builtin_tools.teams` entries in `tools/tools.json`, leaving `team_nodes.can_manage_team` as the sole switch.

### Dual Enforcement (Exposure Time + Execution Time)

| Enforcement Point | Behavior |
| :--- | :--- |
| **Tools & Capabilities API** (`ToolsService.List`, `ToggleBuiltin`, `BuiltinCapabilities`) | Always omits `teams` from `/app/tools`, agent tool counts, and `GET /capabilities`; rejects `ToggleBuiltin(..., "teams", ...)` so `can_manage_team` stays the single switch. |
| **Native engine tool list** (`internal/agent/tool.go` → `buildTools`) | Hides `teams` from the model's tool definitions whenever `!teams.CanManageTeamForAgent(activeAgent)` (ignoring `tools.json`). |
| **External CLI MCP bridge** (`internal/agent/mcpbridge/bridge.go`) | Hides `mcp:myaaw:teams` from `tools/list` and blocks `tools/call` whenever `!teams.CanManageTeamForAgent(activeAgent)`. |
| **Spawned sub-agents** (`internal/agent/tools/subagent`) | Permanently excludes `teams` so background child workers can never mutate agents or team topology. |
| **Every `CallTool` invocation** (`internal/agent/tools/teams`) | Re-queries `IsRootDirect(caller) && CanManageTeam(caller)` against `controlplane.db` before executing any action, ensuring cached sessions or stale prompt context can never bypass a toggle the user just turned off. |

---

## 3. Multi-Orchestrator Subtree Isolation & Security Guardrails

When multiple lead orchestrators report directly to **You** (`user`), each orchestrator is strictly confined to **its own subtree** (`SubtreeOf(caller)`, computed via BFS across all descendants at any depth) plus **unattached agents** (registered agents that do not currently belong to any other orchestrator's subtree).

```mermaid
flowchart TD
    User["You (Root: user)\nHuman-only control"]
    O1["orch-eng [Root-Direct]\ncan_manage_team = 1"]
    O2["orch-ops [Root-Direct]\ncan_manage_team = 1"]
    Free["unassigned-agent\n(Free / Unattached)"]

    subgraph Sub1["SubtreeOf(orch-eng) — Mutable by orch-eng"]
        Lead1["tech-lead"]
        Dev1["coder"]
        QA1["qa"]
        Lead1 --> Dev1
        Lead1 --> QA1
    end

    subgraph Sub2["SubtreeOf(orch-ops) — Mutable by orch-ops"]
        Ops1["sre"]
        Docs2["writer"]
    end

    User -->|"locked edge"| O1
    User -->|"locked edge"| O2
    O1 --> Lead1
    O2 --> Ops1
    O2 --> Docs2

    O1 -.->|"may adopt / configure / delete"| Free
    O2 -.->|"may adopt / configure / delete"| Free
```

### Mutation vs. Read-Only Scope

| Operation Category | Allowed Scope for Caller `C` |
| :--- | :--- |
| **Read-only inspection** (`list_agents`, `get_agent`, `get_team_graph`, `list_capabilities`, `probe_runtime_options`) | All registered agents and the full Team graph (with all secrets masked) so `C` can see which agents are free versus already managed by another orchestrator. |
| **Team edges** (`add_team_edge`, `update_team_edge`, `remove_team_edge`) | Edge `P -> X` where `P ∈ SubtreeOf(C)` and `X` is in `SubtreeOf(C)` or unattached, and `X` is neither `user` nor another Root-direct orchestrator. DAG cycles and self-loops are rejected. |
| **Team nodes** (`add_team_node`, `update_team_node`, `remove_team_node`) | `update_team_node` and `remove_team_node` apply to `N ∈ SubtreeOf(C) \ {C}`. If a shared specialist reports to more than one orchestrator, `remove_team_node` is rejected — `C` must remove only its own subtree edge via `remove_team_edge`. |
| **Agent lifecycle & configuration** (`update_agent`, `update_agent_tools`, `update_agent_skills`, `write_agent_context`, `start/stop/restart_agent`, `delete_agent`) | Targets in `SubtreeOf(C) \ {C}` or unattached agents (subject to protected-target rules below). |

### Hard Server-Side Anti-Privilege-Escalation Blocks

Regardless of prompt instructions, the `teams` tool unconditionally rejects attempts to:

1. **Touch Root (`user`) or any `user -> *` edge:** An agent can never edit or delete `user`, promote another agent to Root-direct admin (`user -> new_agent`), or disconnect a peer Root-direct orchestrator. Only the human user in Cockpit UI/API can grant or revoke Root-direct status.
2. **Escalate privileged capabilities:** An agent can never toggle `can_manage_team`, `builtin_tools.teams`, or `builtin_tools.computer` (`computer_use`), override `runtime.command`/`runtime.args`/`runtime.permission_mode` on `create_agent`/`update_agent` (inherited from preset/global `runtime_defaults`), nor modify any agent's `approvals` policy.
3. **Touch secrets or external channels:** An agent can never read or write `.env`, raw API keys, OAuth tokens, or channel tokens (Telegram, Discord, ngrok).
4. **Mutate itself:** An agent cannot target itself (`caller`) on any agent or node mutation action (`update_agent`, `update_agent_tools`, `update_agent_skills`, `start_agent`, `stop_agent`, `restart_agent`, `delete_agent`, `write_agent_context`, `add_team_node`, `update_team_node`, `remove_team_node`).

---

## 4. Provisioning Agents Safely Without Secret Leakage

`SECURITY.md` forbids agents from inspecting `.env` or handling raw API keys. `teams` solves agent provisioning through three server-side paths backed by `service.AgentService.Onboard` (`onboard.Initialize` + `onboard.Apply`).

### Automatic Wiring on `create_agent`

Every agent created through `teams` goes through the exact same initialization pipeline as `myaaw agent create` and `POST /agents/:name/onboard`:

1. Creates `~/.myaaw/agents/<name>/` and copies the embedded `home/*.md` templates and `home/workspace/`.
2. Registers the agent in `~/.myaaw/config/agents.json`.
3. Allocates the next free `PORT` (serialized via `~/.myaaw/.ports.lock`) and writes `.env` (`PORT`, `MYAAW_BASE_URL`).
4. Auto-generates a unique `A2A_TOKEN=` and synchronizes `contacts.json` **bidirectionally** across all initialized agents via `agentdir.EnsureA2AContacts`.
5. Optionally writes initial safe `.md` context files (`context_files`), attaches the agent to the Team graph with automatic `(x, y)` placement (`add_to_team`), and starts the daemon (`auto_start: true`).

### Three Safe Provider / Runtime Paths

1. **`clone_provider_from` (+ optional `clone_provider_name`) for native `myaaw` agents:**
   - Copies **only one native LLM provider entry** (`type`, `base_url`, `api_key`, `auth_mode`, `credential_id`, `default_model`, `thinking_level`) from the source agent directly inside Go without ever returning the API key to the LLM.
   - Allows overriding `model` or `thinking_level` via the `provider` parameter.
   - **Hard isolation guarantee:** **Never** copies `channels` (Telegram/Discord tokens, modes, webhooks, ngrok), `heartbeat`, `cron`, `bot.owner_ids`, `approvals`, `tools`, `skills`, or `.env`. Newly created agents never collide with another agent's Telegram polling or Discord bot token.
   - If the source agent has no native LLM provider (for example, it uses `codex` or `antigravity`), the backend rejects `clone_provider_from` with an explicit error directing the orchestrator to use `runtime` instead.
   - Before cloning, `list_agents` and `get_agent` expose each agent's `runtime_type`, `runtime_preset`, `runtime_model`, `default_provider`, and masked `providers[]` metadata (`name`, `type`, `base_url`, `default_model`, `thinking_level`, `auth_mode`, `configured`) so the orchestrator knows which source agent carries which provider.
2. **Global Runtime Defaults (`runtime_defaults` in `controlplane.db`) for external CLIs:**
   - Specifying `runtime: { preset: "codex" | "antigravity" | "claude_code" | "opencode" | "deepseek_harness" | "pi" | "omp" }` automatically inherits global defaults configured in **Settings → External Runtimes** (matching `POST /agents/:name/onboard`).
3. **Existing OAuth `credential_id`:**
   - References an already-registered ChatGPT Subscription OAuth session by ID; tokens stay on disk in `~/.myaaw/credentials/`.

### Runtime & Capability Discovery (`list_capabilities` & `probe_runtime_options`)

Before creating or reconfiguring a specialist, an orchestrator inspects what is installed and ready on the host:

- **`list_capabilities`**: Combines `service.BuiltinCapabilities()` and `service.RuntimeManageService.List(ctx, true, false)` to return:
  - Every supported runtime (`myaaw` + all external CLI presets) with live `installed` status, binary version, `auth` readiness, masked global `defaults`, and `used_by_agents`.
  - Every selectable built-in tool and its description (excluding `teams` and `computer`, and noting which `CoreCodingTools` are handled natively by external CLI runtimes).
  - Every embedded built-in skill with its `SKILL.md` description.
  - Native provider presets (`openai`, `deepseek`, `gemini`, `openai_chatgpt`) and valid `agent_colors`.
- **`probe_runtime_options`**: Calls `service.ConfigService.ProbeRuntimeOptions` for a specific `preset` (with optional `command`/`args`) to return live `models` and `thinking_levels` supported by that CLI binary — identical to the WebUI model dropdown.

### Least-Privilege Tool & Skill Selection

Rather than leaving every built-in tool enabled on every specialist (which wastes context window tokens and widens attack surface), `create_agent` promotes **allowlist-first** selection:

- **`enable_tools: string[]`**: Enables **only** the listed built-in tools and writes the remainder as disabled in `tools/tools.json` (`disable_tools` is also supported as an alternative).
- **`skills: string[]`**: Installs only the listed embedded built-in skills (`[]` installs no built-in skills).
- **Post-create updates:** `update_agent_tools` supports full allowlist replacement (`enable_tools`) or partial patches (`builtin_tools: map[string]bool`) with instant live-reload via `fsnotify`; `update_agent_skills` updates installed/enabled skills via `enable_skills` (`onboard.SyncSkills`) or per-skill toggles via `skill_states: map[string]bool` (also accepting polymorphic `skills` via `service.SkillService`).

| Specialist Archetype | Recommended `enable_tools` | Recommended `skills` |
| :--- | :--- | :--- |
| **Native Coding Agent** (`myaaw`) | `["filesystem", "bash", "python", "kanban", "extra_messages"]` | Coding / dev skills only |
| **External CLI Coding Agent** (`codex`, `claude_code`, `antigravity`, `pi`, etc.) | `["kanban", "extra_messages"]` *(CLI provides native file/shell tools)* | Relevant workflow skills only |
| **Research / Analyst Agent** | `["filesystem", "python", "kanban", "extra_messages"]` | Relevant research/search skills |
| **Pure Orchestrator / Coordinator** | `["kanban", "extra_messages"]` | `[]` |

### Daemon Lifecycle (`start_agent`, `stop_agent`, `restart_agent`)

Newly created agents start **Stopped** unless `create_agent` is called with `auto_start: true` (preventing Kanban cards from immediately entering `waiting_offline` backoff). Updating `config.json` (provider, model, or runtime) on a running agent returns `restart_required: true` so the orchestrator knows to call `restart_agent`. In contrast, `.md` context edits apply on the next turn (`SystemPromptBuilder.Build()`) and `tools.json` changes hot-reload via `fsnotify` without a restart.

---

## 5. Safe `.md` Context Management & Prompt Integration

Orchestrators can inspect and customize specialist personas and operating instructions without ever touching host files directly:

- **Read first, then write:** `list_agent_context` lists allowed files with size and `mod_time`; `read_agent_context` fetches file content; `write_agent_context` updates a file in `"replace"` or `"append"` mode (128 KB max, path-traversal protected).
- **Allowed files:** `SOUL.md`, `AGENTS.md`, `TOOLS.md`, `IDENTITY.md`, `USER.md`, `HEARTBEAT.md`, `MEMORY.md`, and `memory/*.md`.
- **Hard-blocked files:** `SECURITY.md` and `BOOTSTRAP.md` are unconditionally blocked from writes (and rejected by `teams` context actions) so an agent can never weaken prompt-injection defenses or directory boundaries on itself or another agent.

### `SECURITY.md` Exception & `<team>` Context

- **`SECURITY.md`** includes a narrow exception clarifying that managing other agents and the Team graph is permitted **strictly through the `teams` tool when available**. Direct access to `~/.myaaw/controlplane/` or `~/.myaaw/agents/<other>/` via `filesystem`, `bash`, or `python` remains strictly forbidden.
- **`<team>` context (`internal/teams/render.go`)**: When `IsRootDirect(agentName) && node.CanManageTeam` is true, `RenderContextFromGraph` adds a concise note inside `<team>…</team>` informing the agent that it has `teams` management permissions — and both the `teams` tool description and `<team>` prompt treat `"swarm"` / `"agent swarm"` / `"swarm agent"` as an alias for Cockpit Team management so requests to build or manage a swarm route directly to `teams`. Non-Root agents and disabled Root-direct agents incur **zero extra prompt tokens**.

---

## 6. Agent Deletion (`delete_agent`) & Approval Policy

### Full Parity with CLI & WebUI

`delete_agent` calls `service.AgentService.Delete(name)` directly, matching `myaaw agent delete` and `DELETE /agents/:name`:

1. Stops the target agent daemon if running.
2. Removes the target agent from every other agent's `contacts.json`.
3. Deletes `~/.myaaw/agents/<name>/` and unregisters it from `~/.myaaw/config/agents.json`.
4. Removes its Team node and incident edges from `controlplane.db`.
5. Emits both `team.updated` and `agent.updated` outbox events for live WebUI sync.

**Protected targets:** `delete_agent` always rejects `"default"`, the current `registry.Default` agent, `caller` (self), any other Root-direct orchestrator, and any agent inside another orchestrator's subtree.

### Approval Policy

Just like `kanban`, both `"teams"` and `"mcp:myaaw:teams"` are included in `defaultApprovalsAllow` (`internal/config/config.go` and `.myaaw/config/config.json`):

- **Default behavior:** Root-direct orchestrators with `can_manage_team = 1` can run `teams` actions without interactive approval prompts. `LoadBaseConfig` and `MergeApprovals` seed `"teams"` and `"mcp:myaaw:teams"` both when `approvals.allow` is unset **and** for pre-existing agents whose `config.json` still holds an untouched legacy shipped default `approvals.allow` list (unless explicitly denied in `approvals.deny`), while preserving explicit user edits, empty lists, and removals.
- **Granular per-action control:** Because `approvals.Key(toolName, args)` extracts `"action"` as `teams:<action>` (and `mcp:myaaw:teams:<action>` inherits `teams` rules), you can customize approval behavior per orchestrator at any time:
  - Block deletion completely: `myaaw --agent <orch> config approvals deny add teams:delete_agent`
  - Require interactive confirmation for all `teams` mutations: remove `"teams"` from `approvals.allow` (and optionally add read-only actions such as `teams:list_agents`, `teams:get_agent`, `teams:get_team_graph`, `teams:list_capabilities` back to `approvals.allow`).

See [Tool Approvals](approvals.md) for full policy precedence and CLI/API commands.

---

## 7. Live Sync to WebUI Cockpit (`teams.updated` & `agents.updated`)

Because `teams` can mutate `controlplane.db` and `~/.myaaw/agents/` from an agent daemon or `myaaw mcp-bridge` subprocess (outside the Control Plane process), every team or agent mutation writes a transactional outbox event into `kanban_events`:

- `kind = "team.updated"` → drained by `CockpitService.drainExternalEvents` (`PRAGMA data_version` every 500 ms) → broadcast on `GET /events` as SSE **`teams.updated`** → Teams canvas auto-reloads with auto-placed node coordinates `(x, y)`.
- `kind = "agent.updated"` → drained by `CockpitService.drainExternalEvents` → broadcast on `GET /events` as SSE **`agents.updated`** → Cockpit sidebar, Bots roster, and Teams **Available agents** list (including live `Idle` / `Stopped` status) update within ≤500 ms without refreshing the browser.

---

## 8. Action Summary

| Category | Actions | Access |
| :--- | :--- | :--- |
| **Inspect Agents & Capabilities** | `list_agents`, `get_agent`, `list_capabilities`, `probe_runtime_options` | Read |
| **Manage Agents & Lifecycle** | `create_agent`, `update_agent`, `update_agent_tools`, `update_agent_skills`, `start_agent`, `stop_agent`, `restart_agent`, `delete_agent` | Mutate |
| **Context `.md` Files** | `list_agent_context`, `read_agent_context`, `write_agent_context` | Read / Mutate |
| **Manage Team Graph** | `get_team_graph`, `add_team_node`, `update_team_node`, `remove_team_node`, `add_team_edge`, `update_team_edge`, `remove_team_edge` | Read / Mutate |

See [`internal/agent/tools/teams/README.md`](../../internal/agent/tools/teams/README.md) for full parameter schemas and JSON payloads.
