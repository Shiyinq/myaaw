# Myaaw Docs Tool

The Myaaw Docs tool (`myaaw_docs`) lets any Myaaw agent — both native `myaaw` agents and external CLI runtimes (via `myaaw mcp-bridge`), including pure orchestrators without `filesystem` or `bash` — browse, search, and read the official Myaaw documentation embedded directly inside the `myaaw` binary (`myaaw.DocsFS`).

It is **100% read-only**, runs in parallel (`ExecutionParallel`), works completely offline, stays automatically in sync with the installed `myaaw` binary version, and never touches host files, `.env`, or `~/.myaaw/` internals.

## Function Name

`myaaw_docs` (exposed as `mcp:myaaw:myaaw_docs` over `myaaw mcp-bridge`; both inherit `"myaaw_docs"` approval allow/deny rules and are included in `defaultApprovalsAllow`).

- **Standard toggleable built-in tool:** Enabled by default, toggleable per agent in `/app/tools` (`builtin_tools.myaaw_docs`), listed in `GET /capabilities` and `teams(action="list_capabilities")`, exposed over `myaaw mcp-bridge` when enabled, and available to `subagent` runs.
- **Embedded `DocsFS` scope:** Embeds root `README.md` (`path: "README.md"`, category `root`), `webui/README.md` (`path: "webui/README.md"`, category `ui`), `docs/README.md` (kept distinct as `path: "docs/README.md"`, category `root`), `docs/agents`, `docs/api`, `docs/channels`, `docs/cli`, `docs/mascot/*.md`, `docs/provider`, and `docs/ui` at compile time — excluding binary images (`docs/mascot/image/`, `docs/images/`) and generated Swagger packages (`internal/swagger/`). Official mascot artwork URLs are cataloged in `mascot/image.md` for direct use with `extra_messages`.

## Actions

| Action | Purpose | Required parameters |
| :--- | :--- | :--- |
| `list` | List embedded documentation files (`path`, `category`, `title`, `lines`) and available `categories` (`root`, `agents`, `api`, `channels`, `cli`, `mascot`, `provider`, `ui`), optionally filtered by `category` | - |
| `search` | Weighted BM25-lite full-text search across embedded docs returning ranked sections (`path`, `category`, `title`, `heading`, `start_line`, `end_line`, `match_line`, `score`, `snippet`), deduplicated to at most 2 sections per document | `query` |
| `read` | Read a line-windowed slice of one embedded `.md` document (`path`, `title`, `start_line`, `end_line`, `total_lines`, `has_more`, `next_start_line`, `content`) with a 24 KB byte cap on clean line boundaries | `path` |

## Parameters

| Parameter | Type | Used by | Description |
| :--- | :--- | :--- | :--- |
| `action` | `string` | **All (required)** | One of `"list"`, `"search"`, or `"read"`. |
| `query` | `string` | `search` | Keywords or phrase to search (e.g. `"telegram webhook"`, `"can_manage_team"`, `"extra_messages"`, `"codex mcp-bridge"`, `"ulvio mascot image"`). Supports compound & sub-token matching (`extra_messages` and `extra messages`), light plural normalization, and phrase boosting. |
| `category` | `string` | `list`, `search` | Optional category filter: `"agents"`, `"api"`, `"channels"`, `"cli"`, `"mascot"`, `"provider"`, `"ui"`, or `"root"`. |
| `path` | `string` | `read` | Document path such as `"README.md"` (root), `"docs/README.md"`, `"webui/README.md"`, or a path relative to `docs/` (e.g. `"agents/team-management.md"`, `"cli/webhook.md"`, `"mascot/image.md"`). Exact paths match first, then leading `docs/` or `/` prefixes are normalized automatically; path traversal (`..`) and non-`.md` paths are rejected. |
| `start_line` | `integer` | `read` | 1-indexed first line to read (default `1`). |
| `end_line` | `integer` | `read` | 1-indexed inclusive last line to read (default `start_line + 199`, capped at 24 KB per call). |
| `limit` | `integer` | `search` | Maximum number of ranked section results to return (default `8`, max `20`). |

## Usage Examples

### List Documents in a Category

```json
{
  "action": "list",
  "category": "agents"
}
```

### Search Embedded Documentation

```json
{
  "action": "search",
  "query": "telegram webhook",
  "limit": 5
}
```

### Read a Specific Section Range

```json
{
  "action": "read",
  "path": "agents/team-management.md",
  "start_line": 1,
  "end_line": 120
}
```

### Look Up Official Mascot Image URLs

```json
{
  "action": "search",
  "query": "ulvio mascot image",
  "category": "mascot"
}
```

## External Runtimes & `mcp:myaaw:myaaw_docs`

External CLI runtimes (Claude Code, Codex, Google Antigravity, OpenCode, DeepSeek Harness, Pi, ACP) access `myaaw_docs` automatically through `myaaw --agent <name> mcp-bridge` as **`mcp:myaaw:myaaw_docs`** whenever `builtin_tools.myaaw_docs` is enabled for that agent. Both `"myaaw_docs"` and `"mcp:myaaw:myaaw_docs"` are included in `defaultApprovalsAllow` so read-only documentation lookups run without approval prompts.
