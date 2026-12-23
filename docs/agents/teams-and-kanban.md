# Multi-Agent Teams & Kanban (Cockpit)

Cockpit **Teams & Kanban** lets multiple isolated Myaaw agents work together asynchronously as a structured hierarchy. You draw a delegation graph from **You** (Root) down to entry-point leads and specialist agents in **Teams**, then let agents decompose, delegate, execute in parallel, review, and report back on **Kanban** cards — while every agent keeps its own isolated process, identity, memory, tools, runtime (native or external CLI), and database.

---

## 1. Overview & Comparison

Myaaw offers four multi-agent collaboration mechanisms. Pick the one that matches how structured and asynchronous the work needs to be:

| Mechanism | Who orchestrates | Execution model | Visibility to user | Best for |
| :--- | :--- | :--- | :--- | :--- |
| **Teams & Kanban** (`cockpit`) | Control Plane (`CockpitService` + Kanban Dispatcher) + agents via built-in `kanban` tool | Asynchronous & parallel across agents **and per agent** (configurable team default of 8 concurrent cards + per-agent overrides); agentic ordering/self-blocking + dependency DAG + review gate + origin-chat reporting | Cockpit Overview, Teams graph (`Working · N` + per-card live session links + concurrency settings), Kanban board/inspector (collapsible/auto-minimizing empty columns, 1-click live transcript, queue/retry banners), plus full transcripts in Chat History (`Kanban #<seq>`) | End-to-end delegated engineering/research workflows: break down tasks, run independent cards in parallel, let agents self-block conflicting edits, enforce review before done, unblock downstream cards automatically |
| **Group Chat** (`groups`) | Control Plane (`GroupService`) | Sequential turn-based discussion in one shared room via `@mentions` | Shared multi-speaker chat room (`/app/groups/:id`) | Brainstorming, design debates, multi-perspective reviews where you want to watch and steer every reply |
| **A2A / Contacts** (`a2a_contact`) | Calling agent over HTTP (A2A v1.0) | Direct request/response to a local or remote agent | Tool call inside a 1-on-1 chat | Point-to-point handoff across local or remote hosts without a board or shared room |
| **Subagents** (`subagent`) | Parent agent spawns an internal worker run | Background child run inside the same agent | `<trigger kind="subagent">` completion notice | Splitting short background subtasks within a single agent's own identity and tools |

---

## 2. Architecture

Teams & Kanban preserves Myaaw's core isolation invariant (**one process = one isolated agent**, see [Multi-Agent Guide](multi-agent.md)). Agents never read another agent's private database or `~/.myaaw/agents/<other>/` directory directly. All Team topology (including per-node `can_manage_team` permissions), Kanban cards (including priorities and status transition history), dependencies, comments, trigger queues, and SSE event logs live in the Control Plane's SQLite database (`~/.myaaw/controlplane/controlplane.db`, schema v14 with composite Kanban indexes), which is automatically included in `myaaw backup`.

```mermaid
flowchart LR
    UI["WebUI Cockpit (/app/cockpit, /teams, /kanban, /chat)"]
    CP["Control Plane (CockpitService + Kanban Dispatcher)"]
    DB[("~/.myaaw/controlplane/controlplane.db (WAL)")]
    Shared[("~/.myaaw/shared/kanban/<project_id>/")]
    Lead["Entry / Lead Agent (Native or External CLI)"]
    WorkerA["Worker A Daemon (e.g. Native)"]
    WorkerB["Worker B Daemon (e.g. Codex via mcp-bridge)"]

    UI <-->|"REST + /api/events SSE (teams.updated, agents.updated, kanban.updated)"| CP
    CP <-->|"0ms Wake() + 500ms PRAGMA data_version"| DB
    Lead -->|"built-in kanban tool (direct SQLite WAL)"| DB
    WorkerA -->|"built-in kanban tool (direct SQLite WAL)"| DB
    WorkerB -->|"myaaw mcp-bridge -> kanban tool"| DB
    CP -->|"POST /api/chat/stream (scope: kanban:<proj>:<seq>)"| WorkerA
    CP -->|"POST /api/chat/stream (scope: kanban:<proj>:<seq>)"| WorkerB
    CP -->|"POST /heartbeat (origin_report)"| Lead
    WorkerA <-->|"Active Project WorkingDir"| Shared
    WorkerB <-->|"Active Project WorkingDir"| Shared
```

### How Mutations Stay in Sync Across Processes

- **Built-in `kanban` tool (`internal/agent/tools/kanban`)**: Both native Myaaw agents and external CLI runtimes (Claude Code, Codex, Pi, OMP, ACP via `myaaw mcp-bridge`) call the same `kanban` tool, which executes directly against `controlplane.db` (SQLite WAL with busy timeout) using the shared `internal/teams` and `internal/kanban` packages.
- **Transactional outbox (`kanban_triggers` & `kanban_events`)**: Every state transition atomically inserts wake-up triggers and SSE change events in the same SQLite transaction as the card update.
- **Zero-lag + cross-process watcher**:
  - WebUI mutations trigger `CockpitService.Wake()` in **0 ms**.
  - External writes from agent daemons or `mcp-bridge` are detected by a lightweight `PRAGMA data_version` watcher every **500 ms**, draining new `kanban_events` to the WebUI SSE stream and claiming ready `kanban_triggers`.

---

## 3. Team Delegation Map (`internal/teams`)

The Team graph defines who can delegate to whom and who can coordinate laterally.

```mermaid
flowchart TD
    User["You (Root: user)"]
    Lead["lead [Orchestrator]"]
    Res["researcher [Generalist]"]
    Coder["coder [Engineer]"]

    User -->|"Orchestrator"| Lead
    Lead -->|"Generalist — Research & asset collection"| Res
    Lead -->|"Engineer — Web & software implementation"| Coder
```

### Topology Rules

- **Single active team**: Stored in `team_diagrams` (seeded with `default-team`), `team_nodes`, and `team_edges`.
- **Root node (`user`)**: Always exists and cannot be deleted or targeted as a child. Agents connected directly from `user` are the team's entry leads and automatically appear under **Kanban** in the Cockpit sidebar (`/app/cockpit/chat`).
- **Directed Acyclic Graph (DAG)**: Multi-tier hierarchies and shared specialists (an agent reporting to multiple leads) are allowed, while self-loops and cycles are rejected server-side.
- **Metadata**:
  - **Root profile (`display_name` & `description`)**: Optional custom display name (max `20` chars) and subtitle (max `160` chars) shown on the Root `user` card.
  - **Edge `label` (Nickname / Role)**: Shown on the diagram and injected into the agent's `<team>` block (e.g., `Orchestrator`, `Coder`; max `20` chars).
  - **Edge `hint` (Delegation hint)**: Optional routing note shown to the parent agent so it knows *when* to delegate to that child (applies to `agent → agent` edges; max `280` chars).
  - **Node `instructions`**: Optional role-specific guidance layered on top of the agent's own `SOUL.md` and `AGENTS.md` (max `2000` chars).
  - **Parallel card limits**: Team-wide `default_max_concurrent_cards` (stored on `team_diagrams`, default **`8`**, range `1–50`, editable on the Root node in Teams Inspector) plus optional per-agent `max_concurrent_cards` overrides on `team_nodes` (`0` = follow team default, `1–50` = custom cap, e.g. `1` for `computer_use` or strict rate-limit agents). Changes take effect immediately without restarting the Control Plane or agent daemons.
  - **Root Manager Permissions (`can_manage_team`)**: `team_nodes.can_manage_team` is the **sole switch** for the built-in `teams` tool (it is hidden from `/app/tools`, rejected by `ToggleBuiltin`, and ignores `tools.json` so state never desyncs). It defaults to `0` for non-Root agents and is automatically set to `1` when an agent is connected directly under `user` (and reset to `0` if disconnected or moved beneath another agent). When enabled, the Root-direct orchestrator can use `teams` to inspect/create/update/delete agents, edit safe `.md` context files (blocking `SECURITY.md` and `BOOTSTRAP.md`), and manage its own delegation subtree. You can toggle this off per Root-direct node in the **Teams Inspector** without removing the `user -> agent` edge. See [Team & Agent Management](team-management.md).

### 1-Hop `<team>` Context Injection

To preserve provider prompt caching and avoid bloating context with irrelevant branches, each agent receives only its **1-hop neighborhood** inside `<team>…</team>` (injected by `teams.RenderContextForAgent`):

- Its own `Role instructions` (if configured).
- Its direct `Managers` (with the agent's role label).
- Its `Direct reports` (agents it may assign cards to via `kanban`, with role labels and delegation hints).
- Its sibling `Peers` grouped by shared manager (agents it may coordinate with on shared cards via comments/questions, but **cannot** assign new cards to).
- When `IsRootDirect(agentName) && node.CanManageTeam` is true, a concise note describing its `teams` tool permissions for agent/context/subtree management (adds zero tokens for all other agents).

### Server-Side Permission Matrix

Delegation and review boundaries are enforced by the `kanban` store regardless of what an LLM attempts:

| Action | Allowed callers |
| :--- | :--- |
| `create_card` / reassign `assignee` | `user`, self (`caller == assignee`), or a **direct manager** (`teams.CanAssign(caller, assignee)`) |
| `update_card` / `move_status` / `submit_result` | `user`, card `assignee`, card `creator`, or a direct manager of the assignee |
| `review_card` (`approve` / `request_changes`) | `user`, card `creator`, or a direct manager of the assignee (never the assignee self-approving a delegated card) |
| `comment` (`kind: "question"`) | `user` or 1-hop related teammates (`teams.CanCoordinate`: direct manager, direct report, or sibling peer) |
| `teams` tool mutations (`create_agent`, `update_agent`, `delete_agent`, `write_agent_context`, `*_team_*`) | Eligible Root-direct orchestrators (`IsRootDirect(caller) && CanManageTeam(caller)`) scoped strictly to `SubtreeOf(caller)` + unattached agents; never `user`, `user -> *` edges, or other orchestrators' subtrees (see [Team & Agent Management](team-management.md)) |

---

## 4. Card Lifecycle, Dependencies & Review Flow

### Card State Machine

```mermaid
stateDiagram-v2
    [*] --> backlog : create_card (explicit backlog)
    [*] --> todo : create_card (actionable, no open blockers)
    [*] --> blocked : create_card (has unfinished blocked_by)

    backlog --> todo : move_status / drag
    todo --> in_progress : Dispatcher wakes assignee
    in_progress --> review : submit_result(done) on delegated card
    in_progress --> done : submit_result(done) when self-assigned or user
    in_progress --> failed : submit_result(failed)
    in_progress --> blocked : move_status(blocked) or MarkNeedsAttention

    blocked --> todo : All blocked_by cards become done (auto-unblock)
    review --> done : review_card(approve)
    review --> todo : review_card(request_changes) (rounds <= 3)
    review --> blocked : review_card(request_changes) (rounds > 3)

    failed --> todo : Manual re-dispatch / edit
    todo --> cancelled : move_status(cancelled)
    in_progress --> cancelled : move_status(cancelled)
    blocked --> cancelled : move_status(cancelled)
```

### End-to-End Autonomous Execution Sequence

```mermaid
sequenceDiagram
    actor User
    participant Lead as Entry Agent (lead)
    participant DB as Control Plane DB + Dispatcher
    participant W1 as Worker 1 (researcher)
    participant W2 as Worker 2 (coder)

    User->>Lead: "Collect sample assets, then build a web gallery"
    Lead->>DB: kanban(create_card #1 -> researcher)
    Lead->>DB: kanban(create_card #2 -> coder, blocked_by: [#1])
    Lead-->>User: Brief confirmation (does not block waiting)

    DB->>W1: POST /api/chat/stream (scope: kanban:<proj>:1, working_dir: shared)
    W1->>W1: Saves assets into ~/.myaaw/shared/kanban/<proj>/
    W1->>DB: kanban(submit_result #1, status: done, artifacts: [...])
    Note over DB: Card #1 -> review, enqueues origin_report for lead

    DB->>Lead: POST /heartbeat (trigger: kanban, origin_report for #1)
    Lead->>DB: kanban(review_card #1, decision: approve)
    Note over DB: Card #1 -> done -> auto-unblocks #2 (blocked -> todo)
    Lead-->>User: "#1 approved, #2 unblocked and assigned to coder"

    DB->>W2: POST /api/chat/stream (scope: kanban:<proj>:2, working_dir: shared)
    Note over W2: If a gated tool runs, SSE approval_required surfaces in Cockpit
    W2->>W2: Builds gallery in ~/.myaaw/shared/kanban/<proj>/
    W2->>DB: kanban(submit_result #2, status: done, artifacts: [...])
    Note over DB: Card #2 -> review, enqueues origin_report for lead

    DB->>Lead: POST /heartbeat (trigger: kanban, origin_report for #2)
    Lead->>DB: kanban(review_card #2, decision: approve)
    Lead-->>User: Final summary + artifacts delivered in original chat
```

### Dispatcher Guardrails & Agentic Parallelism

- **Parallel by default per agent (configurable global default `8` + per-agent overrides, serial per individual card)**:
  - Distinct agents (`researcher`, `coder`) run simultaneously, **and** a single agent executes multiple cards concurrently in isolated conversations (`scope: kanban:<project_id>:<seq>`) up to its effective limit (`team_nodes.max_concurrent_cards` if `> 0`, otherwise `team_diagrams.default_max_concurrent_cards`, defaulting to **`8`**). Only triggers targeting the exact same card are serialized via a per-card lock (`cardLocks`).
  - If an agent exceeds its concurrent cap, extra cards wait in a visible **`Queued`** state (`run_state.queued: true`) until a slot frees up — and raising either the global team default or that agent's override wakes queued cards immediately in real time.
- **Agentic ordering & conflict avoidance (`blocked_by` + self-blocking)**:
  - **Manager / Lead decides upfront**: When delegating dependent work (or cards that edit overlapping files in the same repository), the manager sets `blocked_by` on `create_card` so downstream cards start in `blocked` and auto-unblock when their prerequisites reach `done`. Independent cards without `blocked_by` run in parallel automatically.
  - **Worker decides at runtime**: When the dispatcher wakes an agent for a work trigger (`assigned`, `unblocked`, `revision_requested`), it injects a list of all other `in_progress` cards currently assigned to that same agent (including each card's `working_dir`) along with a `Parallelism check:` instruction. If the new card edits conflicting files or depends on a sibling in-flight card, the worker immediately calls `kanban(action="move_status", status="blocked", blocked_by=[...])` to wait safely until that sibling reaches `done`; otherwise it proceeds in parallel.
  - **Race guard**: If a worker tries to self-block on a blocker that already reached `done` before the transaction commits, the store keeps the card `in_progress` (or moves it to `todo`) and reports `blockers_already_done: true` so the card never strands in `blocked`.
- **Lease heartbeat & stale-trigger protection**:
  - Active triggers renew their SQLite lease periodically while queued, executing, or waiting on tool approvals, and are deduplicated in memory (`inFlightTriggers`) so long-running turns are never reclaimed and re-run mid-flight.
  - `submit_result` expires lingering pending work triggers (`assigned`, `unblocked`, `revision_requested`) once a card enters `review`/`done`/`failed`, and `review_card(approve)` expires all remaining pre-approval pending triggers (including pre-completion questions) so closed cards never spuriously re-wake agents.
- **1× Nudge + `MarkNeedsAttention` Escalation**: If an agent finishes an execution turn cleanly without calling `kanban(submit_result)` (and without spawning active subtasks), the dispatcher sends one reminder nudge on the same card conversation. If the card is still `in_progress`, `MarkNeedsAttention` moves it to `blocked`, captures the agent's final reply in `result_summary`, records a blocker note in `review_feedback`, and immediately wakes the creator / `origin_report` so the lead agent reports the issue back to the user.
- **Unblocked vs. Attention-Needed `blocked`**:
  - A card in `blocked` with open `blocked_by` dependencies stays quiet until its blockers reach `done` (then auto-unblocks to `todo` and wakes its assignee).
  - A card moved to `blocked` **without** open dependencies (via `MarkNeedsAttention`, explicit assignee `move_status("blocked")`, or exceeding max review rounds) immediately notifies its parent/creator/origin chat.
- **Priority & Timestamped Status History (`kanban_card_status_history`)**:
  - Every card carries a **priority** (`urgent`, `high`, `medium` default, `low`), editable from the Create Dialog, Kanban Inspector, Table inline dropdown, REST API, or `kanban` tool (`create_card`, `update_card`, `list_cards`). Active board columns sort higher priorities first, and both Board and Table views support priority & status filtering via `KanbanSidebar` (plus paired Status/Priority dropdowns with live counts in Table view).
  - Every card displays its **creation date & time** (`created_at`) cleanly in the card footer and Inspector metadata, and every status transition — initial creation, `backlog → todo`, dispatcher `todo → in_progress`, `in_progress → review`, `review → done`, auto-unblocks, manual dispatches, and re-opens (`done → todo`) — is durably logged in `kanban_card_status_history` with `from_status`, `to_status`, `actor`, `note`, and RFC3339 `created_at`.
  - In the WebUI, timestamps and a **collapsible Status history timeline** live in the Inspector's metadata sidebar (collapsed by default so main card content stays uncluttered). Agents can inspect the full `status_history` on demand via `kanban(action="get_card")`.
- **Offline Agent & Retry Backoff**: If a target agent daemon is stopped, the dispatcher does **not** silently auto-start it. It marks the card with `WaitingOffline`, retries on exponential backoff (`10s → 30s → 60s → 3m → 5m`), and shows a one-click **Start agent** button in the Kanban Inspector. Transient execution errors also surface `retry_count`, `max_retries`, `next_retry_at`, and `last_error` in `run_state` with a manual **Retry now** action.

---

## 5. Working Directories & Cross-Agent Shared Workspace

Every agent keeps its own private `home/` and `home/workspace/`. Cross-agent collaboration files are exchanged through the card's attached **Active Project Working Directory**:

1. **Explicit Project / Card `working_dir`**: If a Kanban project (or card) specifies a directory such as `~/Development/my-app`, every agent working on cards in that project attaches to that directory.
2. **Automatic Shared Fallback (`~/.myaaw/shared/kanban/<project_id>`)**: If no custom `working_dir` is set on the project or card, the dispatcher lazily creates and attaches `~/.myaaw/shared/kanban/<project_id>` for that card's conversation.
   - **Never replaces the agent's own workspace**: Just like "Add Folder" in DM/Group Chat, native agents retain both `## Workspace` (`~/.myaaw/agents/<name>/home/workspace`) and `## Active Project Working Directory` (`working_dir`); external CLI runtimes spawn with `cwd = working_dir` while keeping `## Agent Home` and `## Workspace` pointing to their own home.
   - **Automatic Project Sidebar**: Because `working_dir` is saved on the card's conversation, opening that Kanban session in Chat History automatically activates the Files / Git / Terminal sidebar on that folder.
   - **Security boundaries**: `workspaceguard`, the native `filesystem` tool, and `.myaaw/home/SECURITY.md` explicitly allow `~/.myaaw/shared/**` while continuing to block `~/.myaaw/agents/<other>/`, `~/.myaaw/controlplane/`, `~/.myaaw/config/`, `~/.myaaw/pids/`, and `~/.myaaw/backups/`.

---

## 6. Tool Approvals, External Runtimes & Cockpit UI

### Parallel Tool Approvals

Isolated Kanban runs stream over `POST /api/chat/stream`, which attaches Myaaw's interactive `sseApprovalRequester`:

- When multiple distinct agents (`be`, `fe`, `researcher`) hit gated tools simultaneously (e.g., `bash`, `filesystem:write_file`, or Codex `codex:command`), all pending approvals surface **in parallel**:
  - **Cockpit Sidebar**: Yellow counter badge on **Kanban** (and per-project counter in `KanbanSidebar`).
  - **Cockpit Overview (`/app/cockpit`)**: **Pending tool approvals** section displays every waiting approval inline (`PendingApprovalCard`) with **Allow once / session / always / Deny** and an **Open card** shortcut, and updates the **Needs attention** KPI.
  - **Teams Graph & Inspector (`/app/cockpit/teams`)**: Active agents display live `Working` / `Working · N` badges and animated delegation edges; selecting an agent lists every parallel active card with one-click shortcuts to both the Kanban card and its live chat transcript.
  - **Kanban Board, Table & Inspector**: Switch between **Board** (collapsible/auto-minimizing empty columns with drag-and-drop and per-column incremental infinite scroll of 25 cards at a time that preserves expanded column depth across live SSE refreshes) and hybrid **Table** view (server-backed sorting, filtering, faceted counts, pagination with 25/50/100 rows per page, lazy-mounted inline Status/Priority/Assignee dropdowns, paired **Status** and **Priority** dropdown filters with live per-option counts, optional **Group by** All/Status/Priority/Assignee, single-DOM desktop/mobile rendering; view preferences persisted in `localStorage`). Both views share clickable **Board status**, **Priorities**, and **Assignees** filters in `KanbanSidebar`, fetch compact list DTOs (`compact=true`) with full card hydration on demand when opening the Inspector, and coalesce bursts of SSE updates. Amber approval banner above the view, amber card border/badge, `Queued` / `Retrying` / `Error` / `<agent> · Reviewing` status pills, inline `PendingApprovalCard`, and a 1-click **Live transcript** / **Open session** button linked to the card's exact `(agent, conversation_id)` session.
  - **Agent Chat History**: Kanban runs (`scope: kanban:<project_id>:<seq>`) appear live in the agent's Chat History with a **`Kanban #<seq>`** badge, `<trigger kind="kanban">` rendering, and synced pending-approval resolution.
- **Unattended `origin_report` runs & `kanban` allowlist**: `POST /heartbeat` turns with `trigger: "kanban"` are classified under `isUnattendedRun` so front-door agents can review cards and report results without hitting `"no interactive channel is attached"`. Both `"kanban"` and `"mcp:myaaw:kanban"` are in `defaultApprovalsAllow`, and Myaaw's approval matcher automatically applies bare tool rules (such as `"kanban"`) to Myaaw's internal MCP bridge (`mcp:myaaw:<tool>`) so external runtimes do not pause on `kanban` tool calls.

### External CLI Runtimes

- External CLI runtimes (Codex, Claude Code, Pi, OMP, ACP) access the `kanban` tool automatically over `myaaw mcp-bridge`.
- For **Codex (`codex app-server`)**, Myaaw maps `runtime.permission_mode` to both `approvalPolicy` and Codex's `sandbox` / `sandboxPolicy`:
  - `auto` (**Full Access**) → `approvalPolicy: "never"`, `sandbox: "danger-full-access"`
  - `bridge` (**Approval**) → `approvalPolicy: "on-request"`, `sandbox: "workspace-write"`
  - `read_only` (**Read Only**) → `approvalPolicy: "on-request"`, `sandbox: "read-only"`

### Direct Chat from Cockpit

Agents connected directly under Root (`You`) in the Team graph appear automatically below **Kanban** in `CockpitSidebar` with online status, unread message counters, and pending approval badges. Clicking an entry opens `/app/cockpit/chat/[[conversation]]` — reusing the full DM Chat view (including the right-hand History / Projects / Files / Context sidebar) while keeping the Cockpit left sidebar anchored.

---

## 7. Reference: `kanban` Tool & Control Plane Endpoints

### Built-in `kanban` Tool Actions

| Action | Purpose |
| :--- | :--- |
| `list_projects` | List Kanban projects (including `General` default project) and their `working_dir` |
| `list_cards` | Filter cards by `project_id`, `status`, `priority`, `assignee`, or `parent_id` (returns compact summaries with `priority` and `created_at`) |
| `get_card` | Fetch full card details, dependencies, subtasks, comments, timestamped `status_history`, and triggers |
| `create_card` | Create a card or subtask — pass `parent_id` (e.g. `"#42"`) to create a subtask under an existing card, plus optional `priority` (`low` \| `medium` \| `high` \| `urgent`) (`assignee` checked via `CanAssign`; auto-captures `origin_chat_ref` and `working_dir`) |
| `update_card` | Update title, description, criteria, assignee, status, `priority`, `blocked_by`, or artifacts |
| `move_status` | Move a card between statuses (with optional `blocked_by` list) |
| `submit_result` | Submit `done` or `failed` with `result_summary` and `artifacts` (routes delegated cards to `review`) |
| `review_card` | Submit `approve` (`review → done` + auto-unblock) or `request_changes` (`review → todo` with feedback) |
| `comment` | Post a `note`, targeted `question` (wakes adjacent teammate), or `answer` |

### Control Plane API (`/cockpit/...`)

| Endpoint | Description |
| :--- | :--- |
| `GET /cockpit/teams` | Read the active Team diagram (`default-team`), including `default_max_concurrent_cards` and per-node `can_manage_team` |
| `PATCH /cockpit/teams/settings` | Update team-wide settings (`default_max_concurrent_cards`, `1–50`, default `8`) |
| `PUT /cockpit/teams/nodes/:nodeId`, `DELETE /cockpit/teams/nodes/:nodeId` | Upsert node profile/position/instructions/`max_concurrent_cards` (`0` = inherit team default)/`can_manage_team` (Root-direct agents only) or remove an agent from the Team |
| `PATCH /cockpit/teams/layout` | Bulk-save canvas coordinates for Team nodes |
| `POST /cockpit/teams/edges`, `PATCH /cockpit/teams/edges/:edgeId`, `DELETE /cockpit/teams/edges/:edgeId` | Create, edit (`label`, `hint`), or delete delegation links |
| `GET /cockpit/kanban/overview` | Lightweight global KPI counts (`total_projects`, `active_cards`, `attention_cards`, `status_counts`), top compact `spotlight_cards` (`?spotlight_limit=`), and active `run_states` |
| `GET /cockpit/kanban/projects`, `POST /cockpit/kanban/projects` | List (supports `?q=`, `?limit=`, `?offset=`, `?include_id=`, returning `{projects, total, limit, offset, has_more}`) or create Kanban projects (optional `working_dir`) |
| `GET /cockpit/kanban/projects/:projectId`, `PATCH ...`, `DELETE ...` | Fetch project board (`project`, `cards`, `pagination`, cross-filtered `facets`, and live `run_states`; supports `?status=`, `?exclude_outcomes=`, `?priority=`, `?assignee=`, `?q=`, `?sort=`, `?dir=`, `?limit=`, `?offset=`, `?per_status_limit=`, `?compact=`), update, or delete non-default project |
| `POST /cockpit/kanban/projects/:projectId/cards` | Create a card inside a project |
| `GET /cockpit/kanban/cards/:cardId`, `PATCH ...`, `DELETE ...` | Inspect, update, or delete a card |
| `POST /cockpit/kanban/cards/:cardId/review` | Approve or request changes on a card in `review` |
| `POST /cockpit/kanban/cards/:cardId/comments` | Add a note, question, or answer comment |
| `POST /cockpit/kanban/cards/:cardId/dispatch`, `POST .../stop` | Manually trigger/re-run or cancel an active card run |
| `GET /events` (SSE) | Emits `teams.updated`, `agents.updated`, and `kanban.updated` alongside chat, group, and approval events |

---

## 8. Current Limitations

Keep the following boundaries in mind for the current release:

1. **Single team only**: The schema uses `team_diagrams` (seeded with `default-team`) and keys `team_nodes` by `(diagram_id, node_id)` for future multi-team compatibility, but the API, `teams` tool, and WebUI currently manage one active team rather than multiple switchable teams.
2. **Local single-host Control Plane only**: Every agent on the Team graph must be a local agent managed by the same Control Plane. Remote A2A peers cannot yet be assigned Kanban cards directly (use `a2a_contact` for cross-host calls).
3. **WebUI-only interactive tool approvals**: Isolated Kanban card runs execute over `/api/chat/stream` (`channel: "api"`). Tool approval prompts surface in the WebUI (Cockpit Overview, Kanban board/inspector, and Chat History), **not** as inline buttons in Telegram or Discord. If you trigger multi-agent Kanban workflows from Telegram/Discord without the WebUI open, configure worker agents with `approvals.mode: "off"`, `runtime.permission_mode: "auto"`, or explicit `approvals.allow` entries.
4. **No silent auto-start for stopped agents**: If an assignee daemon is offline, its trigger enters backoff (`WaitingOffline`) rather than spawning the daemon automatically; start the agent manually from the Kanban Inspector or Bots roster.
5. **Review round cap (`MaxReviewRounds = 3`)**: After 3 `request_changes` cycles on the same card, the card escalates to `blocked` for human intervention instead of looping indefinitely.
6. **Existing agents need updated `SECURITY.md`**: Newly onboarded agents inherit the updated `.myaaw/home/SECURITY.md` automatically, but agents created before this feature must update/reset their `home/SECURITY.md` so strict runtimes (such as Codex) recognize `<team>`, `<trigger kind="kanban">`, `<reverted_changes>`, `~/.myaaw/shared/`, and the narrow `teams` tool exception for Root-direct orchestrators.
7. **Up to 500 ms cross-process wake latency**: Mutations triggered by the WebUI wake the dispatcher immediately (`0 ms`), while direct SQLite writes from agent tools or `myaaw mcp-bridge` are picked up by the `PRAGMA data_version` watcher within `500 ms`.
8. **No inline file/diff preview inside the Kanban modal**: Card artifacts are listed as paths; to browse files, view git diffs, or run commands in the card's working directory, open the card's `Kanban #<seq>` session in Chat History to use the Project Sidebar.
