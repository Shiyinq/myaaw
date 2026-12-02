# Kanban Tool

The Kanban tool (`kanban`) lets both native Myaaw agents and external CLI runtimes (via `myaaw mcp-bridge`) manage Cockpit Kanban projects and task cards for Team delegation, subtask decomposition, parallel execution, review gates, and lateral coordination.

Caller identity, active chat origin (`origin_chat_ref`), and attached working directory are captured automatically from the runtime session and enforced server-side against the active Team graph in `~/.myaaw/controlplane/controlplane.db`.

For architecture, lifecycle diagrams, dispatcher guardrails, and Cockpit UI details, see [Multi-Agent Teams & Kanban](../../../../docs/agents/teams-and-kanban.md).

## Function Name

`kanban` (exposed as `mcp:myaaw:kanban` over `myaaw mcp-bridge`; both inherit the `"kanban"` approval allow/deny rule).

## Actions

| Action | Purpose | Required parameters |
| :--- | :--- | :--- |
| `list_projects` | List Kanban projects (including the default `General` project) and their `working_dir` | - |
| `list_cards` | List compact card summaries (with `priority` and `created_at`) filtered by project, status, priority, assignee, parent, or keyword | - |
| `get_card` | Fetch full card details including `priority`, `created_at`/`updated_at`, parent, subtasks, `blocked_by`, `blocks`, comments, timestamped `status_history`, and triggers | `card_id` |
| `create_card` | Create a top-level card or a subtask (`parent_id`), with optional `priority` | `title` |
| `update_card` | Patch card metadata, assignee, status, `priority`, dependencies, summary, or artifacts | `card_id` |
| `move_status` | Transition a card's status (optionally updating `blocked_by`, e.g. self-blocking on a sibling card) | `card_id`, `status` |
| `submit_result` | Submit execution output (`done` or `failed`) with `result_summary` and `artifacts` | `card_id`, `result_summary` |
| `review_card` | Approve (`review -> done`) or request changes (`review -> todo`) on a card in review | `card_id`, `decision` |
| `comment` | Append a `note`, targeted `question` (wakes an adjacent teammate), or `answer` | `card_id`, `body` |

## Parameters

| Parameter | Type | Used by | Description |
| :--- | :--- | :--- | :--- |
| `action` | `string` | **All (required)** | One of `list_projects`, `list_cards`, `get_card`, `create_card`, `update_card`, `move_status`, `submit_result`, `review_card`, `comment`. |
| `project_id` | `string` | `list_cards`, `create_card` | Project UUID. On `create_card`, omitted values inherit from `parent_id` or the active `kanban:<project_id>:<seq>` scope, match by `working_dir`, or default to `General`. |
| `card_id` | `string` | `get_card`, `update_card`, `move_status`, `submit_result`, `review_card`, `comment` | Card identifier such as `"#42"` or `"42"`. |
| `parent_id` | `string` | `list_cards`, `create_card` | Parent card ID (e.g. `"#42"`) to filter or create a subtask. Auto-inferred when `create_card` runs inside an active Kanban card session. |
| `title` | `string` | `create_card`, `update_card` | Concise task title (required for `create_card`). |
| `description` | `string` | `create_card`, `update_card` | Markdown task details, context, and boundaries. |
| `criteria` | `string` | `create_card`, `update_card` | Clear acceptance / completion criteria for the assignee. |
| `assignee` | `string` | `list_cards`, `create_card`, `update_card` | Target agent name (`"me"` resolves to the calling agent). Assignment requires `caller == assignee` or a direct manager edge in `<team>`. |
| `status` | `string` | `list_cards`, `create_card`, `update_card`, `move_status`, `submit_result` | One of `backlog`, `todo`, `in_progress`, `blocked`, `review`, `done`, `failed`, `cancelled`. Defaults to `todo` on `create_card` when `assignee` is set (`backlog` otherwise). For `submit_result`, accepts `done` (routed to `review` for delegated cards) or `failed`. |
| `priority` | `string` | `list_cards`, `create_card`, `update_card` | One of `low`, `medium` (default), `high`, `urgent`. Filters results on `list_cards` or sets/updates card priority. |
| `blocked_by` | `string[]` | `create_card`, `update_card`, `move_status` | Card IDs (e.g. `["#41"]`) that must reach `done` before this card runs. DAG cycles are rejected server-side. |
| `result_summary` | `string` | `submit_result`, `update_card` | Concise Markdown summary of the outcome or failure reason (required for `submit_result`). |
| `artifacts` | `string[]` | `submit_result`, `update_card` | File paths, commit hashes, or output references produced for the card. |
| `decision` | `string` | `review_card` | `"approve"` (`review -> done` + auto-unblock dependents) or `"request_changes"` (`review -> todo` with feedback; escalates to `blocked` after 3 rounds). |
| `feedback` | `string` | `review_card` | Actionable review notes (recommended for `request_changes`, optional for `approve`). |
| `body` | `string` | `comment` | Comment text. |
| `kind` | `string` | `comment` | `"note"` (default), `"question"`, or `"answer"`. |
| `target_actor` | `string` | `comment` | Adjacent teammate (direct manager, direct report, or sibling peer) to wake when `kind` is `"question"`. |
| `search` | `string` | `list_cards` | Keyword filter across title/description. |
| `limit` | `integer` | `list_cards` | Max results returned (default `30`, max `100`). |

## Usage Examples

### List Your Active Cards

```json
{
  "action": "list_cards",
  "assignee": "me",
  "status": "in_progress"
}
```

### Delegate a Card (Parallel by Default)

Independent cards assigned to the same agent run in parallel (up to the team default of 8 concurrent cards or the agent's per-node override in Cockpit Teams):

```json
{
  "action": "create_card",
  "title": "Build landing page",
  "description": "Create a responsive single-file profile landing page in landing/index.html.",
  "criteria": "Renders cleanly at 320px-1366px with no external network requests.",
  "assignee": "coder"
}
```

### Create a Subtask Under an Existing Card

```json
{
  "action": "create_card",
  "parent_id": "#12",
  "title": "Write API integration tests",
  "assignee": "qa"
}
```

### Self-Block on a Conflicting In-Progress Card

If a worker receives a parallel card that edits the same repository/files as another `in_progress` card assigned to it, it calls `move_status` to wait safely until the conflicting card finishes:

```json
{
  "action": "move_status",
  "card_id": "#15",
  "status": "blocked",
  "blocked_by": ["#14"]
}
```

If `#14` already reached `done` before the call commits, the store keeps `#15` active (`in_progress` or `todo`) and returns `"blockers_already_done": true` with a `note` instructing the agent to continue immediately instead of stopping.

### Submit Execution Results

```json
{
  "action": "submit_result",
  "card_id": "#15",
  "status": "done",
  "result_summary": "Implemented calculator in calculator/index.html and verified all arithmetic operations.",
  "artifacts": ["calculator/index.html"]
}
```

### Review a Delegated Card

```json
{
  "action": "review_card",
  "card_id": "#15",
  "decision": "approve",
  "feedback": "Matches all criteria and passes responsive checks."
}
```

### Ask a Peer or Manager a Question

```json
{
  "action": "comment",
  "card_id": "#15",
  "kind": "question",
  "target_actor": "lead",
  "body": "Should the calculator support keyboard shortcuts as well?"
}
```

## Context Auto-Capture & Guardrails

- **Automatic session context**: `create_card` automatically captures `origin_chat_ref` (for non-Kanban DM/Telegram/Discord/CLI turns) so the Control Plane reports review/completion back to the user's original conversation, and inherits `project_id`, `parent_id`, and `working_dir` when called inside an existing `kanban:<project_id>:<seq>` run.
- **Shared working directory fallback**: When neither the project nor the card specifies a `working_dir`, `create_card` lazily provisions `~/.myaaw/shared/kanban/<project_id>` and returns it as `working_dir`.
- **Permission enforcement**:
  - `create_card` / reassigning `assignee`: caller must be `user`, self, or a direct manager (`teams.CanAssign`).
  - `review_card`: caller must be `user`, card `creator`, or a direct manager of the assignee (assignees cannot self-approve delegated cards).
  - `comment` (`kind: "question"`): caller and `target_actor` must share a 1-hop relationship (`teams.CanCoordinate`).
- **Trigger cleanup**: `submit_result` expires lingering pending work triggers on the card, and `review_card(approve)` expires pre-approval pending triggers before unblocking downstream dependents.
