# Control Plane API Guide

`myaaw api` exposes one unified HTTP API for web, desktop, and mobile clients. A client only needs one base URL and one token; every operation is scoped to an agent through the path, so switching agents means switching the `:name` segment.

```text
GET  /agents                          → agent picker data
POST /agents/myfriend/chat            → chat with agent myfriend
GET  /agents/myfriend/fs?path=/home   → browse that agent's home
GET  /agents/myfriend/logs/stream     → tail that agent's logs
```

## 1. Runtime model

```text
myaaw server --agent default     → agent server :26369
myaaw server --agent myfriend    → agent server :26370
myaaw api start --host 127.0.0.1 --port 16369  → control plane :16369 (daemon)
```

- Agent servers keep running chat, tools, SQLite, channels, and the agent loop.
- The control plane handles auth, management, filesystem, logs, and proxies chat to the agent server.
- `--host` defaults to `127.0.0.1` (loopback). Use a tunnel or SSH to reach it remotely; see [Remote WebUI Connection](../ui/remote-connection.md).
- Swagger UI: `http://localhost:16369/docs/`.

## 2. Quick start

```bash
# Start the agents you want to use
myaaw server --agent default start
myaaw server --agent myfriend start

# Start the unified API in the background
myaaw api start --port 16369
myaaw api status

# Or run it in the foreground
myaaw api run --port 16369

# Login (first run seeds these credentials)
curl -X POST http://localhost:16369/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"myaaw","password":"myaawadmin"}'
```

The API daemon uses:

```text
PID:  ~/.myaaw/pids/myaaw-api.pid
Log:  ~/.myaaw/logs/myaaw-api.log
```

Management commands: `myaaw api start`, `myaaw api stop`, `myaaw api restart`, `myaaw api status`. Running `myaaw api` without a subcommand is equivalent to `myaaw api run` and starts the API in the foreground.

Store the returned `token` and send it on every other request:

```bash
Authorization: Bearer <token>
```

Credentials, persistent login sessions (`auth_logins`, `auth_refresh_tokens`), synced dashboard settings, global external runtime defaults (`runtime_defaults`), Cockpit teams/Kanban boards, and multi-agent group chats live in the SQLite database `~/.myaaw/controlplane/controlplane.db` (`0700` directory, `0600` database file, WAL mode, schema v14). The `auth_account` table stores the username, bcrypt password hash (never plaintext), `role` (defaults to `"admin"`), and agent `user_id` (default `0`). Clients do not need to send `user_id`.

## 3. Authentication

The control plane uses a split-token model so browser and desktop logins survive `myaaw api restart` without storing raw bearer tokens in `localStorage` or SQLite:

| Token | Format | Default TTL | Storage |
| :--- | :--- | :--- | :--- |
| **Access token** | 32 random bytes (hex, opaque) | 15 minutes (`MYAAW_AUTH_ACCESS_TTL`) | Server memory (swept every 5 minutes) & client memory only |
| **Refresh token** | 32 random bytes (hex, opaque) | 30 days sliding (`MYAAW_AUTH_REFRESH_TTL`), capped at 90 days absolute (`MYAAW_AUTH_REFRESH_ABSOLUTE_TTL`) | SHA-256 hash in SQLite (`auth_refresh_tokens`); plaintext only in `HttpOnly` cookie `myaaw_refresh` |

### Auth routes

| Visibility | Method | Path | Purpose |
| :--- | :--- | :--- | :--- |
| Public | `POST` | `/auth/login` | `{username, password}` → `200` `{token, expires_at, user_id, role, must_change_password}` (+ `Set-Cookie: myaaw_refresh` for `web`/`desktop` once password is changed) |
| Public | `POST` | `/auth/refresh` | Rotate `myaaw_refresh` cookie → `200` `{token, expires_at, user_id, role, must_change_password}`. Requires `X-Myaaw-Client: web\|desktop` (`403` otherwise) |
| Public | `POST` | `/auth/logout` | Revoke the current login (from refresh cookie and/or bearer token) and clear `myaaw_refresh` → `204`. Requires `X-Myaaw-Client: web\|desktop` when the cookie is present (`403` otherwise) |
| `RequireAuth` | `GET` | `/auth/me` | Current `{username, user_id, role, must_change_password}` |
| `RequireAuth` | `GET` | `/auth/logins` | Paginated login list (`?status=active\|history\|all&limit=50&cursor=...`) → `{logins, next_cursor?}` |
| `RequireAuth` | `GET` | `/auth/logins/:id` | Detailed metadata for one login (adds `created_ip` and `user_agent`) |
| `RequireAuth` | `DELETE` | `/auth/logins/:id` | Revoke one login and evict its in-memory access tokens (clears cookie if `current`) → `204` |
| `RequireAuth` | `POST` | `/auth/logout-all` | Revoke every active login for the account, evict all access tokens, and clear cookie → `200 {"revoked": N}` |
| `RequireAuth` | `POST` | `/auth/change-password` | `{current_password, new_password}` (min 8 chars) → atomically updates hash, revokes all logins/tokens, clears cookie → `200 {"ok": true}` |
| `RequireAuth` | `PUT` | `/auth/username` | `{password, new_username}` → updates username while keeping active logins → `200 {"ok": true, "username": "..."}` |

### Route protection & signed media URLs

- **Public routes (before `RequireAuth`)**: `GET /health`, `GET /docs`, `GET /docs/*`, `POST /auth/login`, `POST /auth/refresh`, and `POST /auth/logout`. Keeping `/auth/refresh` and `/auth/logout` outside `RequireAuth` ensures clients can refresh or sign out cleanly even after `myaaw api restart` or after the 15-minute access token has expired.
- **Bearer header only (no `?token=` fallback)**: `RequireAuth` reads the access token exclusively from the `Authorization` header (`Authorization: Bearer <token>`, or raw `<token>` for Swagger UI). Query-string `?token=` authentication is **not** accepted.
- **Signed media/preview exceptions**: browser media elements and iframes that cannot attach `Authorization` headers authenticate with short-lived HMAC-SHA256 signatures (10-minute default `MEDIA_URL_TTL`, key at `~/.myaaw/config/media.key`):
  - `GET /agents/:name/fs/raw` via `POST /agents/:name/fs/sign` (`?exp=...&sig=...`, see [Filesystem](#6-filesystem)).
  - `GET /groups/:id/uploads/:msgId/:file` via `POST /groups/:id/uploads/sign` (`?exp=...&sig=...`, see [Groups](#23-groups)).
  - `GET /agents/:name/project/preview/:token/*` (path-embedded signed preview token).

### Client headers, CSRF, and `must_change_password`

- **`X-Myaaw-Client`**: identifies the caller (`web` or `desktop`).
  - On `POST /auth/login`: requests with `X-Myaaw-Client: web` or `desktop` receive a persistent `myaaw_refresh` cookie (unless `must_change_password` is `true`). Callers omitting the header (CLI, `curl`, Swagger UI) are recorded as `client: "api"` and receive only the short-lived bearer access token without creating orphan rows in `auth_refresh_tokens`.
  - On `POST /auth/refresh` (always) and `POST /auth/logout` (whenever `myaaw_refresh` is sent): a valid `X-Myaaw-Client` (`web` or `desktop`) is **required** as CSRF defense-in-depth alongside `SameSite=Strict`; missing or invalid values return `403 Forbidden`.
- **`X-Myaaw-Device`**: optional display label accepted only when `client` is `desktop` (control characters stripped, trimmed, max 64 runes; never used for authorization). The Myaaw desktop proxy populates it from `os.Hostname()`, while `myaaw webui` strips it on web requests.
- **`must_change_password`**: `true` on a fresh install until the seeded `myaaw` / `myaawadmin` password is changed. While `must_change_password` is `true`, `POST /auth/login` does **not** issue a persistent refresh token/cookie and `POST /auth/refresh` rejects requests (`401`). The dashboard routes first-time logins to the profile page until the password is updated.
- **Timing & error hygiene**: `POST /auth/login` runs a dummy bcrypt check when the username does not match to equalize timing, and auth handlers return generic `"internal server error"` messages on HTTP `500` without leaking raw error details.

### Login & refresh response

`POST /auth/login` and `POST /auth/refresh` return the same JSON payload:

```json
{
  "token": "...",
  "expires_at": "2026-10-20T20:15:00Z",
  "user_id": 0,
  "role": "admin",
  "must_change_password": false
}
```

Chat and conversation endpoints use `user_id` automatically. Clients do not need to send `user_id` at all.

### Refresh cookie, rotation & reuse detection

The control plane sets `myaaw_refresh` with `HttpOnly`, `SameSite=Strict`, host-only scope (no `Domain`), `Path=/` (rewritten by `myaaw webui` / desktop proxy to `/api/` or `/_webui/proxy/<scheme>/<host>/`), `Max-Age` clamped to `min(refreshTTL, absolute_expires_at - now)`, and `Secure` whenever the request arrived over HTTPS (direct TLS or `X-Forwarded-Proto: https` from a trusted proxy).

Every `POST /auth/refresh` runs inside a SQLite `BEGIN IMMEDIATE` transaction:

1. **Single-use atomic rotation**: marks the old token hash `rotated_at = now` conditionally (`WHERE rotated_at IS NULL AND revoked_at IS NULL`), inserts a new SHA-256 token hash for the same `login_id`, and advances `auth_logins.expires_at` (`min(now + refreshTTL, absolute_expires_at)`), `last_seen_at`, and `last_ip`.
2. **10-second grace window**: if a rotated token is presented again within **10 seconds** (for example, a multi-tab race), the server returns `401` with `{"error":"refresh_in_progress","code":"refresh_in_progress"}` **without** clearing the cookie or revoking the login.
3. **Reuse detection**: if a rotated token is presented **after** the 10-second grace window, the server revokes the entire login (`revoked_reason: "reuse"`), revokes all of its refresh tokens, immediately evicts all of its in-memory access tokens, clears the cookie, and returns `401`.
4. **Automatic maintenance**: on startup and every 24 hours, the control plane prunes historical `auth_logins` (and cascading `auth_refresh_tokens`) older than 90 days past their `revoked_at` or `absolute_expires_at`, and sweeps expired in-memory access tokens every 5 minutes.

### Login management (`/auth/logins`, `/auth/logout-all`)

`GET /auth/logins` accepts `status=active` (default), `history` (revoked or expired), or `all`, `limit` (default `50`, max `100`), and an opaque `cursor` ordered newest-first by `(created_at DESC, id DESC)`:

```json
{
  "logins": [
    {
      "id": "lg_0123456789abcdef0123456789abcdef",
      "client": "web",
      "browser": "Chrome",
      "os": "macOS",
      "device_name": null,
      "last_ip": "Lokal",
      "is_local": true,
      "created_at": "2026-12-11T10:00:00Z",
      "last_seen_at": "2026-12-11T18:00:00Z",
      "expires_at": "2027-01-10T18:00:00Z",
      "absolute_expires_at": "2027-03-11T10:00:00Z",
      "status": "active",
      "current": true
    }
  ],
  "next_cursor": "..."
}
```

- `status` is `"revoked"` (`revoked_at` set, with `revoked_reason` in `logout | logout_all | reuse | password_change`), `"expired"` (`expires_at <= now`, reflecting both sliding and absolute expiry), or `"active"`.
- Loopback IPs (`127.0.0.0/8`, `::1`) are formatted as `last_ip: "Lokal"` with `is_local: true` so clients can localize the label.
- `GET /auth/logins/:id` returns the same object plus `created_ip` and `user_agent` (omitted from the list endpoint).
- Revoking a login (`DELETE /auth/logins/:id`, `POST /auth/logout-all`, or `POST /auth/change-password`) immediately removes its in-memory access tokens so subsequent API calls fail with `401` and closes active group SSE streams (`GET /groups/:id/stream`) subscribed to that `login_id`.

### Auth environment variables & rate limits

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `MYAAW_TRUSTED_PROXIES` | `127.0.0.1/32,::1/128` | Comma-separated IPs/CIDRs trusted to supply `X-Forwarded-For`, `X-Real-IP`, and `X-Forwarded-Proto`. Forwarded headers from untrusted peers are ignored. Never set `0.0.0.0/0` or `::/0`. See [Auth Reverse Proxy & nginx Guide](../ui/auth-proxy-nginx.md). |
| `MYAAW_AUTH_ACCESS_TTL` | `15m` | Access token lifetime (Go duration). |
| `MYAAW_AUTH_REFRESH_TTL` | `720h` (30d) | Sliding refresh token lifetime (Go duration). |
| `MYAAW_AUTH_REFRESH_ABSOLUTE_TTL` | `2160h` (90d) | Absolute maximum login lifetime across rotations (Go duration). |
| `MYAAW_AUTH_LOGIN_RPM` | `15` | Per-IP rate limit (requests/minute) for `POST /auth/login`. |
| `MYAAW_AUTH_LOGIN_GLOBAL_RPM` | `60` | Global rate limit (requests/minute) across all IPs for `POST /auth/login`. |
| `MYAAW_AUTH_REFRESH_RPM` | `60` | Per-IP rate limit (requests/minute) for `POST /auth/refresh`. |

Rate limiters use a bounded 4,096-key table with expired/LRU eviction and return `429 Too Many Requests` with a `Retry-After` header (seconds).

## 4. Agents

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents` | list agents with `default`, `running`, `port`, `base_url`, `agent_color`, `runtime_type`, `runtime_preset` |
| `GET` | `/capabilities` | provider presets, embedded skills and built-in tools for the onboarding form |
| `GET` | `/runtimes` | supported agent runtimes (built-in `myaaw` + external CLI presets) with live host binary discovery |
| `GET` | `/runtimes/manage` | external runtime management view (install status, official install/update recipes, non-intrusive CLI auth status, masked global defaults, and agents using each runtime) |
| `GET` | `/runtimes/:id/manage` | refresh install, auth, and global defaults for one external runtime preset |
| `PUT` | `/runtimes/:id/defaults` | save global default configuration (and optional masked global API key) for an external runtime preset |
| `POST` | `/runtimes/:id/install` | SSE stream running a compiled-in official vendor installer (`official_script`, `npm`, `bun`, `brew`) |
| `POST` | `/runtimes/:id/update` | SSE stream running the official update command for an installed external runtime |
| `POST` | `/runtimes/:id/auth/session` | open a scoped interactive PTY running the official CLI `login` or `logout` command (`stream`, `input`, `resize`, `DELETE` under `/runtimes/:id/auth/session/:sid`) |
| `POST` | `/runtime/options` | live dynamic discovery for an unsaved runtime selection (used by the New Agent form before the agent exists; `?refresh=1` bypasses 60s cache) |
| `GET` | `/agents/:name/runtime/options` | live dynamic discovery of models, thinking levels, native CLI session modes, and Myaaw approval modes (`?refresh=1` bypasses 60s cache) |
| `GET` | `/agents/:name` | one agent |
| `POST` | `/agents/:name/onboard` | create or reconfigure an agent with the full setup in one call |
| `DELETE` | `/agents/:name` | delete agent data (default agent is protected) |
| `POST` | `/agents/:name/default` | set registry default |

A frontend keeps one `selectedAgent` value and prefixes every request:

```js
const api = (path) => `http://localhost:16369/agents/${selectedAgent}${path}`;
```

Creating an agent assigns the next free port, writes `.env`, creates the workspace, and registers it. The control plane has no separate create call: `POST /agents/:name/onboard` is the only way to add an agent, so a dashboard never has to chain create + configure.

`POST /agents/:name/onboard` is the dashboard-friendly path: it **creates the agent when the name is free and reconfigures it otherwise**, using the same core as `myaaw onboard` (layout, port, A2A contacts, config, skills, tools, webhook). Omitting a section keeps its current value; on a new agent the omitted parts fall back to the template defaults. Omitted `disable_tools` leaves `tools/tools.json` untouched, and skills are only ever installed, never deleted.

```bash
curl -X POST http://localhost:16369/agents/myfriend/onboard \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "provider": {"type":"openai","name":"deepseek","base_url":"https://api.deepseek.com","api_key":"sk-...","model":"deepseek-chat"},
    "skills": ["time", "notes"],
    "disable_tools": ["bash"],
    "channels": {"telegram_token":"123:abc","telegram_mode":"polling"},
    "heartbeat": {"active":true,"channel":"telegram","to":"-1001234567890","thread_id":"77","every":"30m"},
    "bot": {"type":"private","owner_ids":["123456789"]}
  }'
```

`201` means the agent was created, `200` means it was reconfigured. The body is `{created, config, warnings}`; `warnings` carries non-fatal issues such as a failed Telegram webhook registration or a high-frequency heartbeat warning on a `cli_login` external runtime.

`POST /agents/:name/onboard` also accepts optional `clone_provider_from` (and optional `clone_provider_name` when the source agent has multiple providers) to copy **only** one native LLM provider configuration (`type`, `base_url`, `api_key`, `auth_mode`, `credential_id`, `default_model`, `thinking_level`) server-side from an existing agent without returning raw secrets or copying `channels`, `heartbeat`, `cron`, `bot.owner_ids`, `approvals`, `tools`, `skills`, or `.env`. You may combine `clone_provider_from` with a `provider` block to override `model` or `thinking_level`; cloning from an agent without a native provider (such as an external CLI runtime agent) returns `400`.

`POST /agents/:name/onboard` also accepts an optional `runtime` object (`preset`, `type`, `command`, `args`, `working_dir`, `additional_dirs`, `model`, `thinking_level`, `session_mode`, `auth_source`, `api_key_env`, `api_key`, `permission_mode`, `mcp_bridge`, `idle_timeout_seconds`) to create or switch an agent to an external CLI engine such as Claude Code (`claude_code`), OpenAI Codex CLI (`codex`), Google Antigravity (`antigravity`), OpenCode (`opencode`), DeepSeek Harness (`deepseek_harness`), Pi (`pi`), Oh My Pi (`omp`), or `custom_acp`. Unspecified fields on new agents automatically inherit saved global defaults from `PUT /runtimes/:id/defaults`. When an external runtime is selected, `provider` is optional; `bot.type: "public"` is rejected when `auth_source` is `"cli_login"`. See [External Agent Runtimes](../agents/external-agents.md).

```bash
curl -X POST http://localhost:16369/agents/coder-agy/onboard \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "runtime": {
      "preset": "antigravity",
      "auth_source": "cli_login",
      "permission_mode": "bridge",
      "mcp_bridge": true
    },
    "bot": {"type": "private", "owner_ids": ["123456789"]}
  }'
```

### Runtimes catalog & Global Management (`GET /runtimes`, `/runtimes/manage`)

`GET /runtimes` is not scoped to an agent: it returns every built-in runtime preset (ordered from built-in `myaaw`, popular official vendor CLIs, open-source CLIs, to `custom_acp`) alongside live host binary discovery (searching the process `PATH` plus common user/package-manager directories such as `~/.local/bin`, Homebrew, `nvm`, `fnm`, `bun`, etc.) so onboarding forms can show which CLIs are installed and their detected versions.

`/runtimes/manage` and `/runtimes/:id/{manage,defaults,install,update,auth/session}` back **Settings → External Runtimes (`/app/settings#runtimes`)**:
- `POST /runtimes/:id/install` and `POST /runtimes/:id/update` execute only compiled-in official vendor recipes (never arbitrary user shell strings) and stream logs over SSE.
- `POST /runtimes/:id/auth/session` launches only allowlisted official CLI `login`/`logout` subcommands in a scoped PTY (never a general interactive shell). Set `MYAAW_RUNTIME_MANAGEMENT=0` to disable host install/update/login actions (`403`) while keeping read-only status and global defaults enabled.
- `PUT /runtimes/:id/defaults` stores per-runtime defaults and a write-only masked global `api_key` in `controlplane.db` (`runtime_defaults`), with optional `apply_to_agents: true` to propagate changes to existing agents using that runtime.

```bash
curl http://localhost:16369/runtimes -H "Authorization: Bearer $TOKEN"
```

```json
{
  "runtimes": [
    {
      "id": "myaaw",
      "type": "myaaw",
      "label": "Myaaw (Built-in)",
      "installed": true,
      "version": "built-in"
    },
    {
      "id": "antigravity",
      "type": "acp",
      "label": "Google Antigravity (agy)",
      "default_command": "agy",
      "default_args": ["acp"],
      "installed": true,
      "binary_path": "/Users/you/.local/bin/agy",
      "version": "1.5.17"
    }
  ]
}
```

### Capabilities catalog

`GET /capabilities` is the only catalog route that is not scoped to an agent: an agent that does not exist yet has no skills or tools directory to read. It returns the same catalog as `myaaw onboard --list-capabilities --json`, so a wizard can build the create form before calling `POST /agents/:name/onboard`.

```bash
curl http://localhost:16369/capabilities -H "Authorization: Bearer $TOKEN"
```

```json
{
  "providers": [
    {
      "id": "deepseek",
      "type": "openai",
      "label": "DeepSeek",
      "default_base_url": "https://api.deepseek.com",
      "default_model": "deepseek-chat"
    }
  ],
  "skills": [{"name": "weather", "description": "Fetch a weather forecast"}],
  "tools": [{"name": "bash", "description": "Run shell commands"}]
}
```

- `providers[].id` is the preset the wizard shows; `type` is the wire type the provider config needs. `default_base_url` and `default_model` are omitted when the preset has none.
- `skills[].name` is the value `POST /agents/:name/onboard` accepts in `skills`, and the name `POST /agents/:name/skills/:skill/install` copies.
- `tools[].name` matches the built-in tool names in `GET /agents/:name/tools`, so a wizard can send `disable_tools`. The built-in `teams` tool is omitted from both `GET /capabilities` and `GET /agents/:name/tools` because it is managed exclusively via `can_manage_team` on `PUT /cockpit/teams/nodes/:nodeId` (Cockpit Teams Root Manager Permissions).

## 5. Chat

Chat is proxied to the selected agent server, so it uses that agent's config, SQLite, tools, and `home/`.

Both endpoints record one trace run per message (channel `api`) when
[observability](../agents/observability.md) is enabled on the agent. Read the
traces through `/agents/:name/observability/runs`.

### Non-streaming

```bash
curl -X POST http://localhost:16369/agents/myfriend/chat \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"text":"Check my workspace"}'
```

`user_id` is ignored in the request body. The control plane always sends the ID from `~/.myaaw/controlplane/controlplane.db` (default `0`), so chat and conversation endpoints stay in the same scope. Direct calls to the agent server's `/api/chat` still default a missing `user_id` to `0`.

To continue an existing conversation, pass its `conversation_id`. Omit it to start a **new conversation** every time; `"NEW"` also forces a new conversation. An explicit ID that does not exist returns `404`; an ID owned by another user returns `403`.

```json
{
  "text": "And the downloads folder?",
  "conversation_id": "conv-id-from-a-previous-response"
}
```

### Attaching files

```bash
curl -X POST http://localhost:16369/agents/myfriend/chat \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"text":"Summarize the report","files":[{"name":"report.csv","mime_type":"text/csv","data_base64":"cmV2ZW51ZQoxMDAK"}]}'
```

`files` accepts `name`, `mime_type`, and `data_base64`: up to 8 documents per request, 10 MB each and 20 MB in total (base64-encoded). The agent writes them to `~/.myaaw/agents/<agent>/user/uploads/<conversation_id>/<message_id>/` and prepends their absolute paths to the user turn inside an `<attached>` block, so the model reads the files with its tools instead of receiving their bytes. The dashboard hides that block and renders the files as chips; `GET /agents/:name/fs?path=/user` browses the same folder.

Response:

```json
{
  "text": "There are 3 files.",
  "conversation_id": "conv-id",
  "run_id": "run_2240477b6447ff48",
  "timeline": [
    {"kind": "thought", "text": "I should list the workspace first."},
    {"kind": "tool", "id": "call_1", "name": "bash", "arguments": "{\"command\":\"ls\"}", "result": "a.txt\nb.txt\nc.txt"},
    {"kind": "text", "text": "There are 3 files."}
  ],
  "usage": {"prompt_tokens": 120, "completion_tokens": 30, "total_tokens": 150}
}
```

- `text` is the authoritative final answer.
- `timeline` is the ordered thought/tool/retry/compaction/text/notice sequence; the last `text` item equals `text` (or, when the run ends with a terminal warning marker, `text` equals that `notice` item's text).
- `tool_result` results are attached to their `tool` item.
- A retried request adds a `{"kind":"retry","attempt":2}` item; a trimmed transcript adds `{"kind":"compaction","tokens_before","tokens_after","dropped_messages"}`. Both are also persisted as `retries` and `compaction` metadata on the assistant message produced by that request, so they are rebuilt after a reload.
- A terminal marker adds `{"kind":"notice","text":"...","notice":"run_timeout"|"stream_timeout"|"run_aborted"|"max_iterations"|"output_truncated"|"provider_error"}`. The marker is persisted on the assistant message in the transcript (`notice` field) and survives a reload. `provider_error` carries the provider/stream failure text; the others are guardrail warnings.
- `run_id` is the recorded trace; `GET /agents/:name/observability/runs/:id` reads it. It is absent when observability is disabled, and the streaming `done` event carries the same field.

### Streaming (SSE)

Streaming is per request here, not a setting: `bot.stream` / `STREAM_RESPONSE` only switches the webhook channels and the one-shot CLI, and never these endpoints. The dashboard always streams because its thinking/tool timeline, the Stop button, runs that survive navigation, and re-attaching after a reload all read from these events; `POST /agents/{name}/chat` is the non-streaming alternative for clients that only want the finished answer. See [agent loop §11](../agents/agent-loop.md#11-configuration) for the full reasoning.

```bash
curl -N -X POST http://localhost:16369/agents/myfriend/chat/stream \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"text":"Check my workspace"}'
```

| Event | Data |
|---|---|
| `thought` | `{"text":"..."}` |
| `run` | `{"request_id":"..."}` — first event; the id used to re-attach |
| `conversation` | `{"conversation_id":"..."}` — emitted before the provider call, so a client knows the id even when the run is stopped |
| `chunk` | `{"text":"..."}` (answer delta) |
| `tool` | `{"id","name","arguments"}` |
| `tool_result` | `{"id","name","result","is_error"}` |
| `notice` | `{"text":"...","notice":"run_timeout"|"stream_timeout"|"run_aborted"|"max_iterations"|"output_truncated"|"provider_error"}` — terminal marker; persisted on the assistant transcript message |
| `retry` | `{"attempt":2}` — a provider request was retried; persisted as `retries` on the assistant message |
| `approval_required` | `{"approval_id","tool_name","action","args_summary","subagent"?}` — a gated tool is waiting; `subagent` names the child task when relevant |
| `approval_resolved` | `{"approval_id","decision","reason"}` |
| `compaction` | `{"tokens_before","tokens_after","dropped_messages"}` — the transcript was trimmed; persisted as `compaction` on the assistant message |
| `context` | `{"tokens","window","system_tokens","tool_tokens","message_tokens"}` — the newest request against the model's context window |
| `done` | `{"ok":true,"text","conversation_id"?,"run_id"?,"usage"?,"attachments"?,"stopped"?}` |
| `error` | `{"error":"..."}` followed by `done {"ok":false}` |

Merge consecutive deltas per kind. On `done`, use `done.text` as the authoritative final answer; it can differ from the accumulated deltas when the run stops without normal output. `done.attachments` entries are `{file_name, mime_type, path, kind, size}` and carry only a virtual path: fetch the bytes with `GET /agents/:name/fs/raw?path=...`. See [Agent Attachments](../agents/attachments.md) for the delivery contract and per-surface behavior.

For streaming requests, an invalid `conversation_id` is reported as an `error` event because the HTTP status is already `200` once the stream starts.

### Stopping a run

```bash
curl -X POST http://localhost:16369/agents/myfriend/chat/stop \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"request_id":"3f0c6b0e-9a51-4e7f-b2f4-4f0f2c1f9a11"}'
# {"stopped":true}
```

Pass the same `request_id` you sent with the chat request. The agent cancels the provider call instead of finishing in the background, keeps the text produced so far as a normal transcript entry (not an error), and ends the stream with `done` carrying `"stopped":true`.

Closing the connection does **not** stop a run. A reload, a closed tab, or a logout leaves the agent answering, and the dashboard re-attaches when it comes back:

```bash
# Runs still in flight (newest first)
curl "http://localhost:16369/agents/myfriend/chat/runs" \
  -H "Authorization: Bearer $TOKEN"

# Replay a run and keep streaming it
curl -N "http://localhost:16369/agents/myfriend/chat/run/3f0c6b0e-9a51-4e7f-b2f4-4f0f2c1f9a11/stream?after=0" \
  -H "Authorization: Bearer $TOKEN"
```

`after` skips events the client already has. The replay buffer is capped, a finished run stays attachable for 15 minutes, and runs live in the agent process (restarting the agent drops them). Every run announces itself with a `run` event carrying its request id.

### Conversation events: `GET /events` & `GET /agents/:name/events`

A cron, heartbeat, or sub-agent turn is started by the agent, so a client that
only listens to its own chat stream would never see it. The agent publishes
`conversation.updated` once such a turn is saved, and these routes relay that
stream.

Prefer the **multiplexed** endpoint `GET /events` for browser clients so the
dashboard consumes only **one** HTTP/1.1 connection regardless of how many
agents are running (avoiding the browser 6-connection-per-origin limit). Pass
`?agents=a,b` to subscribe to specific agents, or omit it to subscribe to all
currently running agents:

```bash
# Multiplexed stream for multiple (or all running) agents
curl -N "http://localhost:16369/events?agents=default,myfriend" \
  -H "Authorization: Bearer $TOKEN"

# Single-agent stream
curl -N "http://localhost:16369/agents/myfriend/events" \
  -H "Authorization: Bearer $TOKEN"
```

```text
event: conversation.updated
data: {"agent":"myfriend","conversation_id":"af53cc52-…","trigger":"cron","at":"2026-11-06T18:00:01Z"}
```

The event is a signal: read `GET /agents/:name/conversations/:id` for the
transcript. A `HEARTBEAT_OK` turn is not stored and emits nothing. On the
multiplexed `GET /events` stream, the control plane also emits `group.updated`
(carrying `group_id` with `run_state` or `message`), `teams.updated`,
`agents.updated` (when an agent is created, updated, started/stopped, or deleted
by an external process such as the `teams` tool), and `kanban.updated` so group
sidebars, the Agents roster, and Cockpit views stay live even while viewing
another agent. Keep one multiplexed `/events` stream open across agent switches,
expect a `: keepalive` comment every 20 seconds, and abort active SSE
controllers on `beforeunload` / `pagehide` so page reloads release HTTP/1.1
sockets immediately.

The same stream also relays `approval.required` and `approval.resolved`, so a
dashboard can surface a tool approval raised outside the chat it is viewing (a
background sub-agent, or another conversation):

```text
event: approval.required
data: {"agent":"myfriend","approval_id":"5f1c…","run_id":"3f0c…","conversation_id":"af53cc52-…","tool_name":"bash","args_summary":"{\"command\":\"ls\"}","args":"{\"command\":\"ls\"}","at":"2026-11-06T18:02:11.231Z"}

event: approval.resolved
data: {"agent":"myfriend","approval_id":"5f1c…","conversation_id":"af53cc52-…","decision":"allow_once","resolved":true,"at":"2026-11-06T18:02:19.004Z"}
```

`subagent` is present when a spawned sub-agent made the call. `args_summary` is
the 200-character preview and `args` the full raw JSON. Answer with
`POST /agents/:name/approvals/:id/decision`; the endpoint works for requests
raised by a sub-agent even after the originating chat stream closed.

Each running agent also emits `agent.activity` immediately upon connecting (as
an initial snapshot) and whenever any turn starts or finishes across chat,
Kanban, group, Telegram, Discord, or cron — powering live working/idle status
indicators (e.g. on the Cockpit Teams diagram):

```text
event: agent.activity
data: {"agent":"myfriend","active_runs":1,"busy":true,"channel":"api","scope":"kanban:proj-1:12","trigger":"kanban","at":"2026-11-06T18:03:00.120Z"}
```

`EventSource` cannot send a POST body, so use `fetch` with `ReadableStream`:

```js
const response = await fetch(`http://localhost:16369/agents/${selectedAgent}/chat/stream`, {
  method: "POST",
  headers: {
    "Content-Type": "application/json",
    "Authorization": `Bearer ${token}`,
  },
  body: JSON.stringify({ text: "Check my workspace" }),
});

const reader = response.body.getReader();
const decoder = new TextDecoder();
let buffer = "";

const handleEvent = (block) => {
  const lines = block.split(/\r?\n/);
  let event = "message";
  const data = [];
  for (const line of lines) {
    if (line.startsWith("event:")) event = line.slice(6).trim();
    else if (line.startsWith("data:")) data.push(line.slice(5).trimStart());
  }
  if (data.length > 0) console.log(event, JSON.parse(data.join("\n")));
};

while (true) {
  const { value, done } = await reader.read();
  if (done) break;
  buffer += decoder.decode(value, { stream: true });

  const blocks = buffer.split(/\r?\n\r?\n/);
  buffer = blocks.pop() ?? "";
  blocks.forEach(handleEvent);
}
buffer += decoder.decode();
if (buffer.trim() !== "") handleEvent(buffer);
```

### Tool approvals

Approval prompts ride the same run. Streaming chat emits `approval_required`
and `approval_resolved`; non-streaming chat returns
`{"status":"approval_required","approval":{...}}`. Answer with:

```bash
curl -X POST http://localhost:16369/agents/myfriend/approvals/<id>/decision \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"decision":"allow_once"}'
```

The proxy adds `X-Myaaw-User-ID` from your login, so the agent only accepts the
decision if it belongs to the user who started the chat (`403` otherwise).

`approvals.timeout_seconds` defaults to `0`, which means a pending prompt never
expires: it waits until it is answered or the run is stopped. Set a positive
number (1–3600) to bound it.

Management endpoints:

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/approvals` | effective policy + scoped grants |
| `PATCH` | `/agents/:name/config` | update the `approvals` policy (validated) |
| `DELETE` | `/agents/:name/approvals/grants/:key` | revoke every grant for a key (or `?channel=&user=` for one actor) |
| `DELETE` | `/agents/:name/approvals/grants/:key/sessions/:conversation` | revoke one session grant (optional `?channel=&user=`) |
| `DELETE` | `/agents/:name/approvals/grants` | clear all grants |

`GET /agents/:name/approvals` now returns `always` as a list of
`{channel,user_id}` scopes (it was a boolean before the hardening change), and
session entries carry their `channel`/`user_id` plus `id` (the conversation) and
`created_at`. Every field is always present, so an empty `grants` list means the
file is empty rather than the response being incomplete.

See [Tool Approvals](../agents/approvals.md) for fields, grant scopes, and per-channel behaviour.

## 6. Filesystem

Virtual roots are `/home`, `/user`, `/skills`, and `/jobs` — plus `/project` when `conversation_id` is passed and that conversation has an attached host working directory (see [Section 24](#24-workspace-and-source-control)). `/user` holds content the person using the agent provided, such as files and images attached in chat (`/user/uploads/<conversation>/<message>/`). Paths outside those roots, other agents, traversal, symlink escapes, cross-root renames, and mutations inside `/project/.git` are rejected.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/fs?path=/home&conversation_id=` | list a directory (`path` empty → the virtual roots); each entry includes `host_path` (resolved absolute path on the host, read-only) |
| `GET` | `/agents/:name/fs/read?path=/home/AGENTS.md&conversation_id=` | read a text file |
| `POST` | `/agents/:name/fs/write` | write `{path, content, conversation_id?}` |
| `POST` | `/agents/:name/fs/mkdir` | create `{path, conversation_id?}` |
| `POST` | `/agents/:name/fs/rename` | `{from, to, conversation_id?}` |
| `DELETE` | `/agents/:name/fs?path=...&recursive=true&conversation_id=` | delete a file or directory |
| `GET` | `/agents/:name/fs/raw?path=...&conversation_id=` | stream the raw bytes (images, video, audio, PDF, any binary) |
| `POST` | `/agents/:name/fs/sign` | sign up to 200 media paths for a short-lived `/fs/raw` URL: `{"paths":[...], "conversation_id?":""}` → `{expires_at, urls:{path:"exp=…&sig=…"}}` |
| `GET` | `/agents/:name/fs/search?q=milk&path=/home&conversation_id=&mode=&limit=` | search file contents (`mode=content`, default) or recursively search filenames/paths (`mode=name`, optional `limit` default/max `200`) |

Editing an agent's instructions:

```bash
# Read
curl "http://localhost:16369/agents/myfriend/fs/read?path=/home/AGENTS.md" \
  -H "Authorization: Bearer $TOKEN"

# Write
curl -X POST "http://localhost:16369/agents/myfriend/fs/write" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"path":"/home/AGENTS.md","content":"# Updated instructions\n"}'
```

Limits: reads and writes are capped at 2 MiB, binary files return `415`, and the virtual roots cannot be deleted or renamed.

`GET /agents/:name/fs/search` supports two modes via `mode`:

- **`mode=content` (default when omitted):** case-insensitive substring scan across text file contents (capped at `50` matches), returning `{"matches": [{"path", "line", "text"}]}`.
- **`mode=name`:** fast, case-insensitive recursive filename and relative-path search across `/project` (default when `conversation_id` — including `group:<id>` — has an attached working directory) or any agent root (`/home`, `/user`, `/skills`, `/jobs`). Skips `.git`, `node_modules`, `.venv`, `venv`, `__pycache__`, `.svelte-kit`, `dist`, `target`, `.next`, and symlinks; bounds depth (`20`), visited entries (`100,000`), traversal time (`2s`), and `limit` (default/max `200`); ranks exact basename > basename prefix > basename substring > relative-path substring. Returns `{"matches": [{"path", "rel_path", "name", "is_dir", "size", "line", "text"}], "truncated"?: true}` (`truncated` omitted when `false`). Unsupported `mode` values return `400`.

`fs/raw` bypasses the text limits: it streams the file with its real `Content-Type`, supports `Range` (so `<video>` can seek), sends `X-Content-Type-Options: nosniff`, and adds `Content-Security-Policy: sandbox` for `svg`/`html`/`xml`. Pass `download=1` for `Content-Disposition: attachment`, e.g. `curl -OJ "http://localhost:16369/agents/myfriend/fs/raw?path=/home/pixel.png&download=1" -H "Authorization: Bearer $TOKEN"`.

Browser media elements cannot send an `Authorization` header, so clients may sign a path first and then load it without the session token:

1. `POST /agents/:name/fs/sign` with the bearer token and `{"paths":["/home/a.png"]}`.
2. Use the returned suffix: `GET /agents/:name/fs/raw?path=/home/a.png&exp=…&sig=…`.

Signatures are `HMAC-SHA256` over agent, path, and expiry, last 10 minutes (`MEDIA_URL_TTL`), and are only accepted on `GET /fs/raw`. An expired or invalid pair returns `401 {"error":"invalid or expired media signature"}`. The signing key is `~/.myaaw/config/media.key`, created when the control plane starts. See [Agent Attachments](../agents/attachments.md) for the client-side caching and re-sign behaviour.

### Context files

Dedicated endpoints for the agent's identity and memory files. The only allowed root files are:

```text
AGENTS.md  HEARTBEAT.md  IDENTITY.md  MEMORY.md  SECURITY.md  SOUL.md  TOOLS.md  USER.md
```

Any `.md` file under `home/memory/` (including nested folders) is also allowed. Other `.md` files, such as `BOOTSTRAP.md`, `NOTES.md`, `workspace/README.md`, or `notes/todo.md`, are never listed and cannot be read or updated through this API. Use `/fs` for arbitrary files.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/context` | list allowed context files |
| `GET` | `/agents/:name/context/file?path=AGENTS.md` | read one file |
| `PUT` | `/agents/:name/context/file` | create or update `{path, content}` |

```bash
# List the allowlisted root files plus every .md file under memory/
curl "http://localhost:16369/agents/myfriend/context" \
  -H "Authorization: Bearer $TOKEN"

# Read memory/RULES.md
curl "http://localhost:16369/agents/myfriend/context/file?path=memory/RULES.md" \
  -H "Authorization: Bearer $TOKEN"

# Update it (missing parent folders under memory/ are created)
curl -X PUT "http://localhost:16369/agents/myfriend/context/file" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"path":"memory/RULES.md","content":"# Updated rules\n"}'
```

List response:

```json
{
  "files": [
    {"name": "AGENTS.md", "path": "AGENTS.md", "folder": "root", "size": 1234, "mod_time": "2026-10-20T00:00:00Z"},
    {"name": "RULES.md", "path": "memory/RULES.md", "folder": "memory", "size": 456, "mod_time": "2026-10-20T00:00:00Z"}
  ]
}
```

Read and write responses add `content`:

```json
{
  "name": "RULES.md",
  "path": "memory/RULES.md",
  "folder": "memory",
  "content": "# Updated rules\n",
  "size": 16,
  "mod_time": "2026-10-20T00:00:00Z"
}
```

Path rules:

- Root files must be one of the seven allowlisted names, exactly.
- `memory/2026/notes.md` is valid; nested memory folders are supported.
- Any other root `.md` file, non-`.md` files, traversal, and absolute paths return `400`.
- A missing allowlisted root file returns `404`; it can still be created with `PUT`.
- Writes create missing parent folders under `memory/` and overwrite existing files.

The same 2 MiB limit applies. Reads still reject binary content with `415`.

## 7. Skills

Skills live in `~/.myaaw/agents/<agent>/skills/<skill>/SKILL.md`. The enabled state follows `skills.json`, then the `SKILL.md` frontmatter, then defaults to enabled. The list is read fresh from disk on every request, so skills added or removed through the terminal appear immediately.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/skills` | list every skill directory with its state |
| `GET` | `/agents/:name/skills/:skill` | skill detail: `SKILL.md` content + file listing |
| `GET` | `/agents/:name/skills/:skill/file?path=scripts/weather.py` | read one file in the skill (base64 for binary) |
| `PATCH` | `/agents/:name/skills/:skill` | `{enabled}` → writes `skills.json` |
| `POST` | `/agents/:name/skills/:skill/install` | copy an embedded built-in skill into the agent |
| `GET` | `/skills/builtin/:skill` | preview an embedded skill without installing it |
| `GET` | `/skills/builtin/:skill/file?path=SKILL.md` | read one file from the embedded template |
| `DELETE` | `/agents/:name/skills/:skill` | remove the skill folder and its `skills.json` key (idempotent) |
| `DELETE` | `/agents/:name/skills/:skill/config` | remove only the `skills.json` override (folder untouched, idempotent) |

```bash
curl "http://localhost:16369/agents/myfriend/skills" \
  -H "Authorization: Bearer $TOKEN"

curl -X PATCH "http://localhost:16369/agents/myfriend/skills/weather" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"enabled": false}'

curl -X DELETE "http://localhost:16369/agents/myfriend/skills/weather" \
  -H "Authorization: Bearer $TOKEN"
```

List response:

```json
{
  "skills": [
    {"name": "weather", "display_name": "Weather", "description": "Fetch weather", "enabled": false, "source": "config", "parse_ok": true}
  ]
}
```

- `source` is `config` (skills.json), `frontmatter`, or `default`.
- A directory without a parseable `SKILL.md` still appears with `parse_ok: false` so it can be deleted.
- There is no create endpoint: the agent creates skills itself; the list picks them up automatically.
- Empty or missing directories return an empty list. A missing or invalid `skills.json` behaves like the agent loader: everything defaults to enabled, and the next write replaces the file.
- A stale `skills.json` key left behind by a manual folder deletion is ignored by the list (no ghost skills) and can be cleaned with `DELETE`, which succeeds as long as the folder or the key exists.
- `DELETE /skills/:skill/config` clears a toggle written by `PATCH` without deleting the skill. After that, the enabled state falls back to the `SKILL.md` frontmatter `enabled` field, or to the default (enabled) when the frontmatter does not specify one. The skill folder must exist; a missing key still returns `200`.

### Installing and previewing built-in skills

`POST /agents/:name/skills/:skill/install` copies one of the templates embedded in the binary — the names listed in `GET /capabilities` — into the agent's `skills/` directory, records it as enabled in `skills.json`, and returns the same detail as `GET /agents/:name/skills/:skill`. An existing folder is never overwritten, so repeating the call is safe (`200`). A name that is not embedded returns `400`, because the route only installs built-ins; use the filesystem routes for a skill shipped some other way. `POST /agents/:name/onboard` uses the same installer for the `skills` list.

```bash
curl -X POST http://localhost:16369/agents/myfriend/skills/weather/install \
  -H "Authorization: Bearer $TOKEN"
```

`GET /skills/builtin/:skill` and `GET /skills/builtin/:skill/file?path=...` read the template inside the binary without touching the agent, so a wizard can preview what an installation would add. The response shapes match the agent-scoped routes; `source` is `"builtin"` and `enabled` is `false`. A name outside the embedded set returns `404`.

Skill detail:

```bash
curl "http://localhost:16369/agents/myfriend/skills/weather" \
  -H "Authorization: Bearer $TOKEN"
```

```json
{
  "name": "weather",
  "display_name": "Weather",
  "description": "Fetch weather",
  "enabled": true,
  "source": "default",
  "parse_ok": true,
  "content": "---\nname: Weather\n...\n---\n",
  "files": [
    {"path": "SKILL.md", "size": 123, "mod_time": "..."},
    {"path": "assets/icon.png", "size": 456, "mod_time": "..."},
    {"path": "scripts/weather.py", "size": 789, "mod_time": "..."}
  ]
}
```

- `content` is the raw `SKILL.md` text (capped at 2 MiB, `413` when larger).
- `files` lists every file in the skill directory recursively — scripts, images, and nested folders — sorted by path, capped at 1000 entries. Symlinks are skipped.
- Requesting a deleted skill cleans its stale `skills.json` key automatically and returns `404`.

Reading a file inside a skill:

```bash
curl "http://localhost:16369/agents/myfriend/skills/weather/file?path=scripts/weather.py" \
  -H "Authorization: Bearer $TOKEN"
```

```json
{
  "path": "scripts/weather.py",
  "size": 789,
  "mod_time": "...",
  "binary": false,
  "content": "print('hi')"
}
```

Text files return as plain text. Binary files (images, compiled scripts) return `"binary": true` with base64 content. Paths are relative to the skill directory, capped at 2 MiB (`413`), and cannot escape the skill (`400`).

## 8. Tools

Tools are configured in `~/.myaaw/agents/<agent>/tools/tools.json` with three sections: `builtin_tools`, `custom_tools`, and `mcp_servers`. This API manages only the `tools.json` entries, and their command may point anywhere on disk. Note: the agent server also has a zero-config loader that auto-registers executable files placed directly in the tools folder; those files are not listed or managed by this API. The agent server hot-reloads `tools.json` via a file watcher.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/tools` | built-in + custom + MCP tools |
| `POST` | `/agents/:name/tools/custom` | register a custom tool |
| `POST` | `/agents/:name/tools/mcp` | register an MCP server |
| `PATCH` | `/agents/:name/tools/builtin/:tool` | `{enabled}` only |
| `PATCH` | `/agents/:name/tools/custom/:tool` | `{enabled?, command?, args?, schema?}` |
| `PATCH` | `/agents/:name/tools/mcp/:tool` | `{enabled?, command?, args?, env?}` |
| `DELETE` | `/agents/:name/tools/custom/:tool` | remove the config entry |
| `DELETE` | `/agents/:name/tools/mcp/:tool` | remove the config entry |

Create a custom tool:

```bash
curl -X POST "http://localhost:16369/agents/myfriend/tools/custom" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"hello_helper","command":"node","args":["/path/script.js"],"enabled":true}'
```

Create an MCP server:

```bash
curl -X POST "http://localhost:16369/agents/myfriend/tools/mcp" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"playwright","command":"npx","args":["-y","@playwright/mcp"],"env":{"TOKEN":"secret"}}'
```

List response:

```json
{
  "builtin": [
    {"name": "bash", "description": "Execute system shell commands", "enabled": true}
  ],
  "custom": [
    {"name": "hello_helper", "command": "node", "args": ["/path/script.js"], "enabled": true}
  ],
  "mcp_servers": [
    {"name": "playwright", "command": "npx", "args": ["-y", "@playwright/mcp"], "enabled": true, "env": {"configured": true, "masked": "********"}}
  ]
}
```

Rules:

- Built-in tools (`a2a_auth_request`, `a2a_contact` with alias `contact`, `a2a_input`, `bash`, `computer`, `cron`, `extra_messages`, `filesystem`, `kanban`, `myaaw_docs`, `provider`, `python` with alias `execute_python`, `subagent`) can only be enabled or disabled.
- The built-in `teams` tool is always omitted from `GET /agents/:name/tools`, and `PATCH /agents/:name/tools/builtin/teams` returns `400` because `teams` is managed exclusively via `can_manage_team` on `PUT /cockpit/teams/nodes/:nodeId` (Cockpit Teams Root Manager Permissions; see [Team & Agent Management](../agents/team-management.md)).
- Custom tool `name` and MCP server `name` must be unique; duplicates return `409`.
- `schema` is optional for custom tools; omit it to let the loader discover it via `--schema`. Sending `"schema": null` on `PATCH` removes an inline schema. A present inline schema is returned in list/create/patch responses.
- A provided schema must follow the OpenAI function format from the tools docs: valid JSON, `"type": "function"`, and a `function.name` matching the tool name.
- Duplicate names are rejected case-insensitively (`409`), and a custom tool name may not start with a registered MCP server name plus `_` (and vice versa) because the loader prefixes MCP tools as `<server>_<tool>`.
- `PATCH` requires at least one field; an empty body `{}` returns `400`. Deletion has its own endpoints.
- MCP `env` values are accepted on input and always masked on output.
- `DELETE` removes the `tools.json` entry only; it never touches files in the tools folder, and it does not stop a running MCP process (the agent server closes it on reload or restart).
- Missing or invalid `tools.json` behaves like the agent loader: all built-ins enabled and no custom tools or MCP servers. Writes create the file automatically.

## 9. Contacts (A2A)

Contacts are other A2A agents this agent may delegate tasks to. They live in `~/.myaaw/agents/<agent>/contacts.json`; tokens are masked in responses. See [A2A Guide](../agents/protocol/a2a.md) for the protocol details.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/contacts` | list contacts (tokens masked) |
| `POST` | `/agents/:name/contacts` | add `{name, url, token?, description?}` |
| `DELETE` | `/agents/:name/contacts/:contact` | remove a contact |

```bash
curl -X POST http://localhost:16369/agents/myfriend/contacts \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"research","url":"https://other-host/a2a","token":"remote-token"}'
```

- `name` must be unique (case-insensitive) and free of path separators.
- `url` must be an absolute `http(s)` URL.
- `token` is the remote agent's `A2A_TOKEN`; an empty token means the remote agent is open.
- Contacts are read fresh from disk, so manual edits appear immediately.

## 10. Providers

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/providers` | list providers and the default |
| `POST` | `/agents/:name/providers` | create |
| `PUT` | `/agents/:name/providers/:id` | update fields |
| `DELETE` | `/agents/:name/providers/:id` | delete |
| `POST` | `/agents/:name/providers/default` | set default `{name}` |
| `POST` | `/providers/models` | list models for a provider that is not saved yet |
| `GET` | `/agents/:name/providers/:id/models` | list models for a saved provider (uses its stored key) |
| `GET` | `/models/capabilities` | global model capability catalog |

```json
{
  "name": "openai",
  "type": "openai",
  "base_url": "https://api.openai.com",
  "api_key": "sk-...",
  "default_model": "gpt-4o",
  "thinking_level": "high"
}
```

Rules:

- API keys are write-only. Responses contain `{"configured": true, "masked": "********"}`.
- An empty `api_key` on update keeps the existing key.
- Deleting the default provider moves the default to another provider when one remains.
- `thinking_level` is the reasoning effort for this provider: `low`, `medium`, `high`, `xhigh`, `max`, `off`, or empty for the model default. It is resolved against `~/.myaaw/config/model_capabilities.json` at request time, so an unsupported value degrades to the model default instead of failing. See [Thinking Levels](../agents/thinking.md).

### Discovering models

There is no agent yet while the create wizard runs, so the model lookup is not scoped to an agent:

```bash
# before the agent exists
curl -X POST http://localhost:16369/providers/models \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"type":"openai","base_url":"https://api.deepseek.com","api_key":"sk-..."}'

# for a provider that is already saved (key stays server-side)
curl http://localhost:16369/agents/myfriend/providers/openai/models \
  -H "Authorization: Bearer $TOKEN"
```

Both return `{"models": [...], "source": "live"|"default", "warning": "..."}`. For API-key providers, if the live call fails or times out, `source` is `default`, `models` contains the built-in default model, and `warning` explains why. ChatGPT Subscription instead requires a connected credential and live discovery; failures return an error, never a fabricated fallback model.

### Model capabilities

`GET /models/capabilities` returns the global catalog read from `~/.myaaw/config/model_capabilities.json`. The endpoint is not agent-scoped and has no per-agent override: the embedded template seeds the global file once, then the dashboard reads that file. Each model entry carries `provider`, `status`, `capabilities` (boolean or `null` when unverified), `thinking` (`can_disable`, `effort_values`), modalities, `context_window_tokens`, and `builtin_tools`.

```bash
curl http://localhost:16369/models/capabilities -H "Authorization: Bearer $TOKEN"
```

The response shape is `{"version": 1, "models": {"<model-id>": {...}}, "warning": "..."}`. Gemini API ids use the `models/` prefix while catalog keys do not; clients should try the exact key first and then the id without the prefix.

### ChatGPT Subscription

All routes below require the normal bearer authentication. Browser-login routes additionally require a loopback socket peer, raw Host, and (when supplied) loopback HTTP(S) Origin and Referer. The frontend proxy rewrites Host but preserves browser headers: POST/DELETE origins remain checked, and polling GETs with no Origin must have a local Referer. Browser-marked requests without either are rejected; native clients without browser metadata may omit both. Forwarded headers do not establish locality. Remote clients receive `403` with instructions to sign in on the API host. Responses use `Cache-Control: no-store`; never log authorization URLs, which can contain identity-token hints.

| Method | Path | Request / response |
|---|---|---|
| `POST` | `/agents/:name/providers/chatgpt/connect` | `{ "credential_id"?: "local-id" }` → `{ "session_id", "authorization_url", "expires_at" }` |
| `GET` | `/agents/:name/providers/chatgpt/connect/:session` | `{ "status": "pending"\|"connected"\|"failed"\|"expired", "credential_id", "email", "error" }` |
| `DELETE` | `/agents/:name/providers/chatgpt/connect/:session` | Cancel; `{ "ok": true }` |
| `POST` | `/agents/:name/providers/:id/disconnect` | Detach this provider only; `{ "ok": true }` |

Sessions are scoped to a validated agent name, including a not-yet-created name for the onboarding wizard. Creating a session does not create the agent. An attempt lives at most ten minutes; its status is retained for two more minutes, after which it returns `404`. Unknown and cross-agent sessions both return `404`. One pending attempt per agent and at most 32 retained sessions per control-plane instance are allowed (`429` on limit). Restarting the control plane loses sessions, not saved host credentials or pending registration bindings.

An empty credential ID starts a new registration. Pass a saved ID to reauthorize that exact binding. A failed initial attempt's status ID can resume its retained pending registration after restart; do not create another registration merely because token exchange failed. A pending-only ID cannot be saved as a provider reference until authorization succeeds.

After status becomes `connected`, save a provider using the returned credential ID:

```json
{
  "name": "personal",
  "type": "openai_chatgpt",
  "auth_mode": "oauth",
  "credential_id": "verified-local-credential-id",
  "default_model": "model-from-live-discovery"
}
```

Create/update validates the credential exists locally. API keys and custom base URLs are rejected; only the fixed official endpoint is allowed, and its default need not be supplied. Switching from an API-key type to `openai_chatgpt` clears the old API key/endpoint and requires a credential. Switching to a non-OAuth type clears OAuth fields. Existing API-key DTOs and the empty-key-means-keep rule are unchanged.

Provider views add `auth_mode`, `credential_id`, and a metadata-only `connection` object: `{ "configured", "status", "account_label", "expires_at" }`. Expiry is RFC3339 or `null`. Status values are `disconnected`, `unavailable`, `connected`, `refresh_required`, or `reauthorization_required`. These are local snapshots; status reads never refresh tokens or claim to detect remote revocation in real time. Token fields are never serialized.

Use `POST /providers/models` with `{ "type": "openai_chatgpt", "auth_mode": "oauth", "credential_id": "..." }` before saving, or the saved-provider models route afterward. Both use config-aware OAuth discovery and return live models only. Onboard accepts the same auth fields in `provider`, with `model` rather than `default_model` as before; an explicit/saved subscription model is required.

**Disconnect clears only the selected provider's reference.** It does not delete a host credential used by other providers or agents and does not revoke remote app access. Provider deletion also preserves the shared credential. Manage remote app grants in ChatGPT Settings. Host credentials live outside agent backups, so restored references on another host need a new local sign-in. Plan quotas apply; no API-key/account fallback is performed. See [ChatGPT Subscription setup and privacy](../cli/chatgpt-subscription.md).

## 11. Channels

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/channels` | list Telegram/Discord status |
| `PUT` | `/agents/:name/channels/:channel` | create or update |
| `DELETE` | `/agents/:name/channels/:channel` | disable |

```json
{
  "active": true,
  "token": "BOT_TOKEN",
  "mode": "polling",
  "ngrok_active": false,
  "ngrok_auth_token": ""
}
```

- `channel` must be `telegram` or `discord`.
- Tokens are masked in responses; an empty token keeps the current one.
- `DELETE` disables the channel and keeps its token, matching the CLI.
- Restart the agent server after changing tokens.

## 12. Config

`GET /agents/:name/config` returns `runtime`, providers, channels, bot settings, heartbeat, cron, transcriber, synthesizer, observability, and approvals with all secrets masked.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/config` | read the full config (secrets masked) |
| `PATCH` | `/agents/:name/config` | partial update: only the fields sent change, no key is removed |
| `POST` | `/agents/:name/config/reset` | restore the whole `config.json` to the template (resets providers and channels too) |
| `PATCH` | `/agents/:name/config/reset` | reset only the named bot fields and sections |

`PATCH /config` covers `runtime`, `bot` (`type`, `owner_ids`, and every tuning field), `heartbeat` (`active`, `channel`, `to`, `thread_id`, `session_id`, `chat_type`, `every`), `cron.active`, `transcriber`, `synthesizer`, `observability`, and `approvals`. Omitted fields are left untouched, so a key is never deleted:

```bash
curl -X PATCH http://localhost:16369/agents/myfriend/config \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"bot":{"type":"public","max_iterations":50},"heartbeat":{"active":false}}'
```

Bot tuning fields:

| Field | Default | Meaning / validation |
|---|---:|---|
| `max_iterations` | `100` | Agent loop safety cap. Values `< 1` fall back to `100` when the agent loads its config. |
| `warning_iterations` | `90` | Starts injecting the step-remaining warning into the prompt from this iteration. **Must be lower than `max_iterations`**: `PATCH /config` returns `400 {"error":"Invalid config: warning_iterations must be lower than max_iterations"}` when `warning_iterations >= max_iterations`. On config load, values `< 1` or `>= max_iterations` fall back to `max_iterations - 10` (minimum `1`). In practice `max_iterations` needs to be at least `2`. |
| `context_max_tokens` | `64000` | Compaction budget before a request; `< 0` → `0` and `0` disables. |
| `max_tool_output_bytes` | `32768` | Tool output truncation cap; `<= 0` falls back to `32768`. |
| `repeat_tool_call_limit` | `3` | Warns the model after this many identical tool calls; `< 0` → `0` and `0` disables. |
| `tool_timeout_seconds` | `300` | Per-tool deadline; `< 0` → `0` and `0` disables the outer tool deadline. |
| `run_timeout_seconds` | `900` | Whole-run deadline; `<= 0` falls back to `900`. When it expires, the tool result and `notice` marker name this setting. |
| `stream_timeout_seconds` | `180` | One provider request/stream; `<= 0` falls back to `180`. When it expires, the `stream_timeout` notice names this setting. |
| `request_retries` | `1` | Additional provider request retries; `< 0` → `0`. |
| `queue_workers` | `4` | Concurrent inbound chats, clamped to `1–16`; requires `POST /agents/:name/server/restart`. |
| `blocked_tools` | `[]` | Tool names denied by policy. |
| `stream` | `true` | Webhook channels and one-shot CLI only; dashboard chat always streams. |
| `watermark` | `false` | Final-answer watermark. |
| `computer_use.enabled` | `false` | Registers the desktop `computer` tool. |

### Runtime settings

`GET /agents/:name/config` always includes a merged `runtime` view (`type`, `preset`, `command`, `args`, `working_dir`, `additional_dirs`, `model`, `thinking_level`, `session_mode`, `auth_source`, `api_key_env`, masked `api_key`, `permission_mode`, `mcp_bridge`, `idle_timeout_seconds`, and `capabilities`). `PATCH /agents/:name/config` validates the updated `runtime` block against `bot.type` (for example rejecting `bot.type: "public"` with `auth_source: "cli_login"`). Sending an empty `runtime.api_key` keeps any stored key. See [External Agent Runtimes](../agents/external-agents.md).

`PATCH /config/reset` takes the same section names and restores them from the template. Every section accepts `true` for the whole section, `[]` for the same thing, or a list of field names; `false` leaves it alone. So `{"bot": []}` resets the whole bot section, `{"bot": ["type"]}` resets one bot field, and `{"heartbeat": ["every"], "approvals": ["mode"]}` resets two fields in two sections. The heartbeat fields are `active`, `channel`, `to`, `thread_id`, `session_id`, `chat_type`, and `every`. Providers and channels are not touched by this variant.

`bot.queue_workers` (1–16) sets how many inbound chats the agent processes at once; messages from the same user stay in order. It takes effect after `POST /agents/:name/server/restart`.

### Observability settings

`GET /config` fills in the shipped defaults for any `observability` field the
agent's `config.json` omits, so the response shows what the agent actually runs
with. Overrides in the agent's `.env` (`OBS_*`) are not visible to the control
plane and are not reflected.

| Field | Meaning |
|---|---|
| `enabled` | Record traces at all. |
| `retention_days` | Delete traces older than this when the database opens. `0` keeps everything; omit the field to use the default 30. |
| `max_content_chars` | Byte cap for every stored content blob (default 16384). |
| `store_content` | Store prompts, answers, and tool payloads. `false` keeps metadata and token counts only. |
| `redact_patterns` | Regular expressions masked as `[redacted]` before content is stored or exported. An empty list disables redaction. |
| `tool_prices` | Per-call prices for tools, as `{"<tool>": {"per_call": 0.008}}`. Failed calls are not charged. Merged per tool over the shared `~/.myaaw/config/tool_prices.json`; persisted as a per-agent override in `agents/<name>/config/tool_prices.json`. |
| `model_prices` | Per-model prices. Merged per model over the shared table in `~/.myaaw/config/model_prices.json`; persisted as a per-agent override in `agents/<name>/config/model_prices.json`. |

Price maps are written to those files, never back into `config.json`. `GET` merges
the per-agent file over any legacy inline map, so the response shows that agent's
own entries only: the shared `~/.myaaw/config/` tables are **not** merged into the
view, they are applied by the runtime on top of it.

`PATCH` keeps only the entries that differ from the shared table, so a value
identical to `~/.myaaw/config/model_prices.json` is not persisted as an override. A
table copied from the shared file is therefore pruned back to the real differences,
and sending `{}` (or only shared values) removes the override file. The override
applies to that agent alone; `model_capabilities.json` is global only and has no
per-agent layer.

```bash
curl -X PATCH http://localhost:16369/agents/myfriend/config \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "observability": {
      "max_content_chars": 16384,
      "model_prices": {"gemini-3.1-pro-preview": {"input": 1.25, "output": 10}}
    }
  }'
```

The agent reads observability settings when its process starts, so restart it
(`POST /agents/:name/server/restart`) after changing them. This matters most when
turning recording on: the trace database is opened once per process.

## 13. Conversations

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/conversations?search=&limit=&offset=&working_dir=` | paginated conversation list (`pinned`, `unfiled`, `folder`, `channel`, `working_dir` filters) |
| `POST` | `/agents/:name/conversations` | create an empty conversation `{title?, working_dir?, folder_id?}` |
| `GET` | `/agents/:name/conversations/activity?from=&to=` | per-day conversation counts for the dashboard activity map |
| `GET` | `/agents/:name/conversations/projects?search=&limit=&offset=` | paginated list of unique attached `working_dir` projects `{projects, total, limit, offset, has_more}` with chat count, latest session, `exists`, and `has_git` |
| `GET` | `/agents/:name/conversations/:id?limit=&offset=` | conversation with a page of messages (includes `working_dir`, `working_dir_exists`, `has_git`, `git_branch`) |
| `GET` | `/agents/:name/conversations/:id/attachments?limit=&offset=&kind=` | every file in the conversation, deduplicated by path |
| `PATCH` | `/agents/:name/conversations/:id` | update `{title?, working_dir?}` (`working_dir` can only be attached once; changing or clearing an already-attached folder returns `409 Conflict` — start a new chat instead) |
| `DELETE` | `/agents/:name/conversations/:id` | delete a conversation |
| `PUT` | `/agents/:name/conversations/:id/pin` | pin or unpin `{pinned}` |
| `PUT` | `/agents/:name/conversations/:id/folder` | move into a folder, or to Recents with `{"folder_id": null}` |
| `POST` | `/agents/:name/conversations/:id/read` | record the newest acknowledged turn `{at}` (shared unread watermark) |
| `POST` | `/agents/:name/conversations/:id/interactions` | atomically record an interactive `extra_messages` response (`409` if already submitted) and return `{ok, block_id, state, interaction_text}` |
| `GET` | `/agents/:name/chat-folders` | the user's chat folders with a chat count each |
| `POST` | `/agents/:name/chat-folders` | create a folder `{name}` |
| `PATCH` | `/agents/:name/chat-folders/:folder` | rename a folder `{name}` |
| `DELETE` | `/agents/:name/chat-folders/:folder` | delete a folder and every chat inside it |

**User scoping.** List, detail, attachments, rename, delete, pin, move, and every folder route use the `user_id` from `~/.myaaw/controlplane/controlplane.db` (default `0`). An explicit `?user_id=` query parameter overrides it for administration. A conversation owned by another user returns `403`; a missing ID returns `404`.

**Search.** `search` matches the **title only**, case-insensitive for ASCII, and is applied before pagination. `total` reflects the filtered count.

**Filters.** `pinned=1` returns pinned chats newest-pinned first; `unfiled=1` returns Recents (not pinned, not in a folder); `folder=<id>` returns one folder. The three filters are mutually exclusive (`400`).

**Fields.** Every conversation row carries `pinned`, `pinned_at`, and `folder_id` (`null` outside a folder); the list never sorts pinned chats into Recents.

**Channel scopes.** `scope` says which chat target owns the session, and the
list/detail also carry the display names learned from that channel:

| Field | Meaning |
|---|---|
| `scope` | `""` for DM/CLI/API (per-user session), `tg:<chatID>` for a Telegram group or its General topic, `tg:<chatID>:<threadID>` for a forum topic |
| `chat_name` | group/server name, when known |
| `topic_name` | forum topic name, when known |
| `is_forum` | the chat has topics, so its chat-level scope is the default topic |

`chat_name`, `topic_name`, and `is_forum` are omitted when empty or false. Names
are best-effort: a topic learns its name on creation, rename, or when someone
replies to its first message. Messages from group/topic chats also carry
`sender_id`, `sender_name`, and `sender_username` for display; they are never
sent to the model.

Scopes do not change ownership: a shared topic session is owned by the
`user_id` that created it. Conversation routes accept `?user_id=` for
administration, but a chat run always uses the configured control-plane user,
so the agent's ownership check can still return `403` for a session created by
someone else.

**Create.** Call `POST /agents/:name/conversations` to pre-create a conversation (for example, to attach a `working_dir` before the first message), or call chat without `conversation_id` and use the `conversation_id` returned in the response. Every conversation summary and detail row also includes optional `working_dir`, `working_dir_exists`, and `has_git` fields when a project folder is attached; conversation detail and create responses additionally include `git_branch` (branch name or 7-character detached HEAD hash) when `has_git` is true.

### List

```bash
curl "http://localhost:16369/agents/myfriend/conversations?limit=20&search=report" \
  -H "Authorization: Bearer $TOKEN"
```

```json
{
  "conversations": [],
  "total": 42,
  "limit": 50,
  "offset": 0,
  "has_more": false
}
```

`limit` defaults to 50; values above 200 fall back to 50. `offset` defaults to 0.

All timestamps in these responses (`created_at`, `updated_at`, `pinned_at`,
`read_at`) are UTC, sent as RFC3339 with a `Z` offset; a client formats them in
the reader's zone. The list orders by `updated_at`, so the stored column is kept
in UTC too — that is what lets SQLite's text ordering match chronological order.

`channel=telegram|discord|api|cli` keeps only sessions owned by that platform.
Each summary carries the same `channel` value, which lets a form offer past web
sessions when it needs a `session_id`. Sessions created before the column existed
have an empty `channel` and are omitted by the filter. Any other value is a
`400`.

Every summary also carries `read_at`: the newest turn this user has acknowledged,
stored on the server so the read state is shared by every device. It is `null` for
a conversation created after read tracking shipped that was never opened, which a
client reads as unread. `updated_at > read_at` is the unread rule — see
[Mark read](#mark-read).

### Detail

```bash
curl "http://localhost:16369/agents/myfriend/conversations/conv-id?limit=20&offset=0" \
  -H "Authorization: Bearer $TOKEN"
```

The detail response adds `messages`, `total_messages`, `limit`, `offset`, and `has_more`. `limit=0` returns all messages; otherwise the maximum page size is 500.

### Attachments

`GET /agents/:name/conversations/:id/attachments` lists the files of one
conversation, oldest first, one entry per path. It reads the stored transcript
and combines:

- files the agent delivered (`attachments`: `path`, `kind`, `mime_type`, `size`);
- files the user uploaded (`uploads`). The transcript stores their absolute host
  path, while the response exposes the virtual path from `/user/uploads/` on, so
  the dashboard can fetch them through `/fs/raw`.

Entries without a fetchable path are skipped: byte-only legacy attachments, and
uploads outside `/user/uploads/` (which would also leak host paths). The same
path appearing in several turns collapses to the first turn it appeared in.

```bash
curl "http://localhost:16369/agents/myfriend/conversations/conv-id/attachments?limit=50&offset=0&kind=image,video" \
  -H "Authorization: Bearer $TOKEN"
```

```json
{
  "items": [
    {
      "path": "/home/workspace/out/report.pdf",
      "file_name": "report.pdf",
      "mime_type": "application/pdf",
      "kind": "pdf",
      "size": 1048576,
      "origin": "agent",
      "message_id": "…",
      "message_index": 12,
      "created_at": "2026-11-12T18:00:00Z"
    }
  ],
  "total": 42,
  "offset": 0,
  "has_more": true
}
```

| Field | Meaning |
|---|---|
| `path` | virtual path (`/home/…` for agent files, `/user/uploads/…` for user uploads) |
| `kind` | rendering kind: `image`, `video`, `audio`, `pdf`, `file`, or `project`; derived from the MIME type or extension when an older entry has none |
| `origin` | `agent` for delivered files, `user` for uploads |
| `message_id` | transcript entry id that carried the file, when stored |
| `message_index` | position of that entry in the whole transcript, used by "Show in chat" |
| `created_at` | UTC timestamp of the carrying turn; omitted for turns written before timestamps existed |

- `limit` defaults to 50 and never exceeds 200; `offset` walks the deduplicated
  list from the oldest entry. Pages never overlap because the order is stable
  (`created_at`, then `message_index`).
- `kind` is a comma-separated filter over the rendering kinds (`image`, `video`,
  `audio`, `pdf`, `file`, `project`). `documents` expands to `pdf,file`, and
  `projects` aliases `project`; any unknown value is a `400`.
- `total` counts every file after deduplication **and** kind filtering, not the
  size of this page. A client can request `limit=1` just to read `total` (the
  dashboard badge does this) and still get the full count; `has_more` only says
  whether the returned page has another page after it.
- Ownership matches the detail route: another user's conversation is `403`, a
  missing id is `404`.

### Rename

```bash
curl -X PATCH http://localhost:16369/agents/myfriend/conversations/conv-id \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"title":"Workspace cleanup"}'
```

```json
{"ok": true, "id": "conv-id", "title": "Workspace cleanup"}
```

The title is trimmed and must not be empty (`400`).

### Delete

```bash
curl -X DELETE http://localhost:16369/agents/myfriend/conversations/conv-id \
  -H "Authorization: Bearer $TOKEN"
```

```json
{"ok": true}
```

Conversations come from the agent's own SQLite database. Legacy traces are migrated on read. If the database does not exist yet, the list is empty.

### Pin and unpin

```bash
curl -X PUT http://localhost:16369/agents/myfriend/conversations/conv-id/pin \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"pinned":true}'
```

```json
{"ok": true}
```

`pinned` is required (`400`). Pinning stamps `pinned_at` with the current time and never touches `updated_at`; unpinning clears it. `pinned=1` lists pinned chats by `pinned_at` descending.

### Move to a folder

```bash
curl -X PUT http://localhost:16369/agents/myfriend/conversations/conv-id/folder \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"folder_id":"folder-id"}'
```

```json
{"ok": true}
```

`folder_id` must belong to the same user (`404` otherwise) and may not be empty (`400`). Send `{"folder_id":null}` to move the chat back to Recents. Moving leaves `pinned` alone, so a pinned chat can also live in a folder.

### Mark read

```bash
curl -X POST http://localhost:16369/agents/myfriend/conversations/conv-id/read \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"at":"2026-11-06T15:00:00Z"}'
```

```json
{"ok": true}
```

The body is optional; omitting `at` means "now". The stored value is monotonic
and clamped to the conversation's own `updated_at`: a replayed or future
timestamp never moves `read_at` past a turn that exists, so it cannot hide one.
It never touches `updated_at`. Another user's conversation is `403`; an unknown
id is `404`; a malformed `at` is `400`.

Because the watermark lives in the database, reading a chat on one device clears
the unread marker on the others the next time they load the list.

### Chat folders

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/chat-folders` | list folders with a chat count each |
| `POST` | `/agents/:name/chat-folders` | create `{name}` |
| `PATCH` | `/agents/:name/chat-folders/:folder` | rename `{name}` |
| `DELETE` | `/agents/:name/chat-folders/:folder` | delete the folder and its chats |

Names are trimmed, 1–64 characters, unique per user ignoring case, and a user may keep up to 100 folders. Errors: `400` invalid name, `409` duplicate name or too many folders, `404` unknown folder or agent.

```bash
curl -X POST http://localhost:16369/agents/myfriend/chat-folders \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Workspace cleanup"}'
```

```json
{
  "id": "folder-id",
  "name": "Workspace cleanup",
  "count": 0,
  "created_at": "2026-11-02T10:00:00Z",
  "updated_at": "2026-11-02T10:00:00Z"
}
```

`GET /agents/:name/chat-folders` returns `{"folders":[...]}` ordered by name; `count` is the number of chats inside. The list is not paginated: it always returns every folder the user owns, so the 100-folder cap is also the maximum response size. `PATCH` returns the renamed folder in the same shape.

Deleting a folder also deletes its conversations, in one transaction:

```bash
curl -X DELETE http://localhost:16369/agents/myfriend/chat-folders/folder-id \
  -H "Authorization: Bearer $TOKEN"
```

```json
{"ok": true, "deleted_chats": 2, "deleted_ids": ["conv-1", "conv-2"]}
```

`deleted_ids` lets a client leave a transcript that no longer exists.

### Activity

`GET /agents/:name/conversations/activity?from=&to=` returns how many conversations the authenticated user created per local day; the dashboard activity map reads it. `?user_id=` works here too, like the other conversation routes.

```bash
curl "http://localhost:16369/agents/myfriend/conversations/activity?from=1761955200000&to=1764547199999" \
  -H "Authorization: Bearer $TOKEN"
```

```json
{
  "from": 1761955200000,
  "to": 1764547199999,
  "total": 42,
  "days": [{"date": "2026-11-02", "count": 3}]
}
```

- `from` and `to` are unix **milliseconds**. They default to the first day of the current month and now; both are normalised to the start of their day.
- The window may span at most 366 days and `to` must not precede `from` (`400` otherwise).
- Every date in the window is returned, including days with `count: 0`, so the client never has to fill gaps.
- Days are bucketed in the API host's local timezone, matching how the agent stamps `created_at`.
- A missing database or `conversations` table returns the full zero-filled window instead of an error.

## 14. Logs

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/logs` | list log files |
| `GET` | `/agents/:name/logs/stream?file=app.log` | tail over SSE |

Stream events:

```text
event: ready
data: {"file":"app.log"}

event: line
data: {"line":"..."}
```

The stream sends the last 64 KiB, then polls every 500 ms for new lines. File names are validated; paths are rejected.

`EventSource` cannot set the `Authorization` header. Use the `fetch` streaming pattern from the chat section, or proxy the request through a same-origin endpoint that injects the header.

## 15. Server control

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/server/status` | running, PID, port, base URL |
| `POST` | `/agents/:name/server/start` | start daemon |
| `POST` | `/agents/:name/server/stop` | stop daemon (idempotent) |
| `POST` | `/agents/:name/server/restart` | restart |

`start` returns `409` when the server is already running. Each daemon uses its own PID file and log directory.

## 16. Cron

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/cron` | list jobs |
| `POST` | `/agents/:name/cron` | create a job |
| `GET` | `/agents/:name/cron/history?limit=&offset=` | recent runs across every job, including jobs that were removed after running |
| `DELETE` | `/agents/:name/cron/:id` | delete (full ID or prefix) |
| `POST` | `/agents/:name/cron/:id/run` | run now via `/heartbeat` |
| `GET` | `/agents/:name/cron/:id/history?limit=` | execution history |

```json
{
  "name": "Morning reminder",
  "schedule_kind": "cron",
  "expr": "0 7 * * *",
  "tz": "Asia/Jakarta",
  "message": "Good morning!",
  "channel": "telegram",
  "to": "-1001234567890",
  "thread_id": "77",
  "session_id": "",
  "chat_type": "",
  "enabled": true
}
```

`thread_id` targets a Telegram forum topic, `session_id` pins an exact
conversation (required when `channel` is `api` or `cli`), and `chat_type`
(`dm`/`guild`) tells a Discord DM from a channel; it is ignored for Telegram,
where the chat id already carries the room kind. `agent_id` is set from `:name`,
so the job always lands in that agent's `cron/jobs.json`. See
[Cron & Heartbeat](../agents/cron-heartbeat.md) for the target matrix.

`channel` (one of `telegram`, `discord`, `api`, `cli`) and `to` are required.
`thread_id` is kept only for Telegram and `chat_type` only for Discord, matching
`myaaw cron add`, so a job never stores a field its channel cannot use.

`schedule_kind` is `cron`, `every`, or `at`. Running a job requires the agent server to be up; results are written to the job history.

`GET /cron/history` returns the agent-wide run log, newest first, as one page:
`{ "history": [...], "total": 128, "limit": 20, "offset": 0, "has_more": true }`.
`limit` defaults to 20 (max 200) and `offset` skips that many entries, so the
dashboard's **Recent runs** tab can page through the log instead of loading all
of it. Each entry carries `job_id`, `ts`, `status`, and `result`, plus a snapshot
of the job at run time (`name`, `message`, `channel`, `to`, `thread_id`,
`session_id`, `chat_type`), so a one-time job that the scheduler removed after
running stays readable.

`GET /cron/:id/history` returns the same entry fields for a single job, capped by
`limit` (default 20, max 200) and without a total. A run started with
`POST /cron/:id/run` is recorded like a scheduled one; on success its `result`
reads `Triggered manually from the dashboard`.

## 17. Observability

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/observability/summary?days=7` | run totals, error rate, p50/p95 latency, per-step/model/trigger/tool breakdowns, most expensive and slowest run, `cost_complete` and `unpriced_*` flags, `tool_cost_usd`, and `database_bytes` |
| `GET` | `/agents/:name/observability/sessions?limit` | conversations with their turn count, tokens, and cost |
| `GET` | `/agents/:name/observability/sessions/:id` | one session with **all turns, oldest first**, plus per-turn step counts |
| `GET` | `/agents/:name/observability/sessions/:id/stats` | session totals only: turns, steps, tokens, cache hits, `tok_per_sec`, and the newest run's provider/model |
| `GET` | `/agents/:name/observability/runs?limit&offset&status&channel&conversation&model&trigger&from&to` | recorded runs, newest first; each run carries `trigger` (`user`, `cron`, `subagent`, or `a2a`) |
| `GET` | `/agents/:name/observability/runs/:id` | one run with flat `spans` and a nested `tree` |
| `DELETE` | `/agents/:name/observability/runs?before=<unix ms>` | delete runs; without `before` deletes all |

```json
{
  "run": { "id": "run_1a2b", "status": "completed", "model": "deepseek-flash", "total_ms": 3200, "model_cost_usd": 0.00042 },
  "spans": [
    { "id": "sp_1", "kind": "step", "name": "Step 1", "step_index": 1, "duration_ms": 1200, "parent_id": null },
    { "id": "sp_2", "kind": "llm", "parent_id": "sp_1", "step_index": 1, "request_index": 1,
      "first_token_ms": 780, "generation_ms": 420, "input_tokens": 2100, "output_tokens": 340,
      "cost_usd": 0.00042, "input_json": "…", "output_json": "…" }
  ],
  "tree": { "id": "run_1a2b", "children": [ { "id": "sp_1", "children": [] } ] }
}
```

Session detail returns every turn of one conversation in chronological order —
`runs[0]` is the first message, `runs[n-1]` the last. Each turn carries every run
field, its `steps`, and its full `spans`, so a trajectory UI renders a whole
session in one request:

```json
{
  "conversation_id": "4e7371da-c190-434e-90d3-e1902f309c82",
  "channel": "cli",
  "turns": 2,
  "started_at": 1761674469000,
  "last_active_at": 1761674512000,
  "input_tokens": 19300,
  "output_tokens": 224,
  "cost_usd": 0.002803,
  "error_count": 0,
  "runs": [
    {
      "id": "run_old",
      "started_at": 1761674469000,
      "ended_at": 1761674471040,
      "channel": "cli",
      "user_id": "1c043f52-…",
      "conversation_id": "4e7371da-…",
      "provider": "deepseek",
      "model": "deepseek-v4-flash",
      "agent": "default",
      "status": "completed",
      "input_tokens": 9600,
      "output_tokens": 143,
      "cache_hit_tokens": 0,
      "model_cost_usd": 0.001409,
      "total_ms": 2040,
      "first_token_ms": 1660,
      "steps": 1,
      "spans": [
        {
          "id": "sp_user", "run_id": "run_old", "kind": "user", "name": "user",
          "started_at": 1761674469000, "ended_at": 1761674469000, "status": "completed",
          "input_json": "halo"
        },
        {
          "id": "sp_step_1", "run_id": "run_old", "kind": "step", "name": "Step 1",
          "step_index": 1, "started_at": 1761674469010, "ended_at": 1761674470000,
          "duration_ms": 990, "status": "completed"
        },
        {
          "id": "sp_llm", "run_id": "run_old", "parent_id": "sp_step_1", "kind": "llm",
          "name": "deepseek-v4-flash", "step_index": 1, "request_index": 1,
          "started_at": 1761674469010, "ended_at": 1761674469980, "duration_ms": 970,
          "first_token_ms": 800, "generation_ms": 170,
          "input_tokens": 9600, "output_tokens": 143, "cost_usd": 0.001409,
          "status": "completed",
          "input_json": "{\"messages\":[{\"role\":\"system\",\"content\":\"…\"},{\"role\":\"user\",\"content\":\"halo\"}]}",
          "output_json": "{\"role\":\"assistant\",\"content\":\"Hai!\",\"thought\":\"…\"}"
        },
        {
          "id": "sp_tool", "run_id": "run_old", "parent_id": "sp_step_1", "kind": "tool",
          "name": "bash", "step_index": 1, "started_at": 1761674469985, "ended_at": 1761674470020,
          "duration_ms": 35, "status": "completed",
          "input_json": "{\"command\":\"pwd\"}",
          "output_json": "/Users/me"
        }
      ]
    },
    { "id": "run_new", "started_at": 1761674512000, "steps": 5, "spans": [ "…" ] }
  ]
}
```

Add `?spans=false` when a client only needs the turn list (faster and much
smaller). Without it, a session with many long turns can be a few megabytes,
because every prompt and tool payload is included.

### Session totals without the transcript

A status line or a badge only needs the numbers.
`GET /agents/:name/observability/sessions/:id/stats` aggregates them in SQL —
no run or span is loaded — so it also stays correct for sessions longer than the
500-run page the detail endpoint uses:

```json
{
  "conversation_id": "4e7371da-c190-434e-90d3-e1902f309c82",
  "channel": "cli",
  "turns": 2,
  "steps": 6,
  "started_at": 1761674469000,
  "last_active_at": 1761674512000,
  "input_tokens": 19300,
  "output_tokens": 224,
  "cache_hit_tokens": 17400,
  "total_tokens": 19524,
  "uncached_input_tokens": 1900,
  "cache_hit_rate": 90,
  "provider": "openai",
  "model": "deepseek-v4-flash",
  "error_count": 0,
  "tok_per_sec": 182,
  "llm_ms": 22700,
  "tool_ms": 13700,
  "ttft_ms": 1600,
  "context": {
    "tokens": 9430,
    "window": 1048576,
    "system_tokens": 1400,
    "tool_tokens": 7100,
    "message_tokens": 930
  }
}
```

- `turns` is the number of recorded runs; `steps` counts `step` spans across all
  of them (not `llm` or `tool` spans).
- `input_tokens`, `output_tokens`, and `total_tokens` are **cumulative** over every
  request in the session. Each request re-sends the whole transcript, so earlier
  turns are counted again — the sum of overlapping request snapshots, not the
  conversation size. Use `context.tokens` for the current size; see
  [Observability](../agents/observability.md#why-the-session-total-is-larger-than-the-context).
- `cache_hit_tokens` is part of `input_tokens`, so the hit rate is
  `cache_hit_tokens / input_tokens` — never `/ total_tokens`. `cache_hit_rate`,
  `total_tokens` and `uncached_input_tokens` are that arithmetic already done by
  the API (capped at 100% and rounded); clients only format them. Hide the rate
  when the count is zero: a provider that does not report caching is not a 0%
  rate.
- `tok_per_sec` is the newest run's `SUM(output_tokens) / (SUM(generation_ms) / 1000)`,
  so it changes from turn to turn.
- `llm_ms` and `tool_ms` are the wall time spent inside `llm` and `tool` spans
  across the session. `ttft_ms` averages `first_token_ms` over the `llm` spans
  that actually streamed a first token; tool-call-only requests are excluded
  instead of counting as a zero.
- `provider` is the provider **type** of the newest run (`openai`, `gemini`),
  while the configured provider name (`deepseek`) lives in the agent config.
- `context` describes the **newest** request, not the session sum. `tokens` is the
  exact `input_tokens` the provider reported on the last `llm` span, and `window`
  is the model's catalog `context_window_tokens`. `system_tokens`, `tool_tokens`,
  and `message_tokens` split that total but are a pre-request **estimate** (the
  API reports only a total), so a client shows them with a `~`. The object is
  omitted when the session has no model request yet, and a client hides the
  percentage when either `tokens` or `window` is zero.
- A conversation with no recorded runs returns 404, like the detail endpoint.

### Mapping the response to a trajectory UI

`runs[]` in order is Turn 1 … Turn N. Inside a turn, order `spans` by
`started_at` and nest by `parent_id` to build the rows:

| Span | Row |
| :--- | :--- |
| `kind: "system"` | SYSTEM — `input_json` is the assembled prompt **as plain text**, not JSON |
| `kind: "user"` | USER — `input_json` is the inbound message **as plain text** |
| `kind: "compaction"` | COMPACTION — `input_json` is a JSON object with `tokens_before`, `tokens_after`, `budget`, and `messages_dropped` |
| `kind: "step"` | Step header for `step_index` |
| `kind: "llm"` | ASSISTANT — parse `output_json` as JSON for `content` and `thought`; parse `input_json` for the exact `messages` request. Timings come from `first_token_ms` / `generation_ms`. A second `llm` span in the same step is a retry; the first is `status: "retried"` |
| `kind: "tool"` | TOOL — `input_json` is the raw arguments string (usually JSON, but not guaranteed) and `output_json` the raw result text; `status` is `error` when it failed, including a tool blocked by policy |
| `kind: "run"` with a distinct `run_id` | A subagent run; its spans share that `run_id` and point at the tool span via `parent_id` |

Only `llm.input_json`, `llm.output_json`, and `compaction.input_json` are written
as JSON by the recorder. `system`, `user`, and `tool` blobs are raw text, so parse
them only when the tool's own schema says its arguments are JSON. An `llm` span
also carries `system_tokens`, `tool_tokens`, and `message_tokens` (the context
breakdown estimate); `input_tokens` is the exact count from the provider usage.

### Thinking and text previews

The one-line `thinking:` / `text:` preview that `myaaw obs run` prints under an
`llm` row needs no extra endpoint or field. Derive it from the span the run
detail already returns:

1. Parse `output_json` on a `kind: "llm"` span as
   `{ "content": string, "thought": string }`.
2. Render `thought` as `thinking:` and `content` as `text:`, in that order.
3. Skip a field when it is empty. If both are empty, or `output_json` is absent,
   that request produced only tool calls — or content capture was off when it was
   recorded. The API does not distinguish those two cases.
4. For the compact preview, take the first non-empty line, collapse whitespace,
   and cut it at about 100 characters; append `(+N more)` for the remaining
   lines. The expanded view can use the full value, which is capped at
   `observability.max_content_chars` (16384 by default) per blob.

A truncated `llm.output_json` still parses: the marker lives inside `content` or
`thought`, not after the closing brace. If parsing fails, the blob is not a
recorder-written assistant message — check the span kind (a `tool` result is
usually plain text) instead of assuming the cap broke it.

The same rule applies to every `llm` span, including a retry (`request_index >
1`). A step with no content on any of its `llm` spans is a pure tool-call step.

### Why `input_json` and `output_json` are strings

Every span kind stores a different payload: an llm input is a message envelope,
a tool input is arbitrary arguments, a tool result is often plain text, and a
compaction payload is numbers. The recorder writes the redacted, truncated form
into one TEXT column and the API returns that value unchanged. Keeping it a
string keeps the API a faithful view of storage, and a new provider payload never
forces a schema change.

For `llm.output_json` the JSON is still valid after truncation: the
`…[truncated N chars]` marker is inserted into the `content` / `thought` string
before the recorder marshals the object, so a client can always parse it. Tool
payloads are the exception: `input_json` and `output_json` are raw strings, may
not be JSON at all, and their truncation marker is appended as plain text.

The cap is `observability.max_content_chars` (16384 by default), applied when the
span is written, not by the API:

- `llm.input_json`: the whole message envelope is fitted under the cap. Messages
  are shortened by role first, then the oldest ones are dropped (the leading
  system message is never dropped) and `dropped_messages` records how many.
- `llm.output_json`: `content` and `thought` each get half the budget. If the
  marshaled object still exceeds the cap, `thought` is shortened further and
  keeps a readable prefix; it is dropped only when `content` alone already fills
  the cap. `content` is shortened last.
- `tool` spans: arguments (`input_json`) and result (`output_json`) are each cut
  at the cap.

Truncation appends `…[truncated N chars]`, so a stored blob can sit a few bytes
above the cap. `store_content: false` omits both fields entirely. The API adds
no second limit; a large session response is large because it returns every
stored blob (use `?spans=false` for the turn list).

For a duration timeline, offset each span by `span.started_at - run.started_at`
and use `span.ended_at` for its width. `steps` is the number of iteration bars;
`null` `ended_at` means the span is still running.

`404` means the conversation has no recorded runs.

An agent that has never recorded a run returns an empty summary (`runs: 0`) instead of `404`, so a dashboard can render before the first message. See [Observability](../agents/observability.md) for span semantics, pricing, and privacy.

## 18. Endpoint reference

| Group | Endpoints |
|---|---|
| Auth | `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout`, `GET /auth/me`, `GET /auth/logins`, `GET/DELETE /auth/logins/:id`, `POST /auth/logout-all`, `POST /auth/change-password`, `PUT /auth/username` |
| Agents | `GET /agents`, `GET /capabilities`, `GET/DELETE /agents/:name`, `POST /agents/:name/onboard`, `POST /agents/:name/default` |
| Chat | `POST /agents/:name/chat`, `POST /agents/:name/chat/stream`, `POST /agents/:name/chat/stop`, `GET /agents/:name/chat/runs`, `GET /agents/:name/chat/run/:id/stream`, `GET /events`, `GET /agents/:name/events` |
| Approvals | `GET /agents/:name/approvals`, `POST /agents/:name/approvals/:id/decision`, `DELETE /agents/:name/approvals/grants`, `DELETE /agents/:name/approvals/grants/:key`, `DELETE /agents/:name/approvals/grants/:key/sessions/:conversation` |
| Files | `GET/DELETE /agents/:name/fs`, `GET /fs/raw`, `POST /fs/sign`, `GET /fs/read`, `GET /fs/search`, `POST /fs/write`, `POST /fs/mkdir`, `POST /fs/rename` |
| Workspace | `GET /workspace/roots`, `GET /workspace/browse`, `POST /agents/:name/workspace/mkdir` |
| Context | `GET /agents/:name/context`, `GET /context/file?path=`, `PUT /context/file` |
| Skills | `GET /agents/:name/skills`, `POST /skills/:skill/install`, `GET /skills/builtin/:skill`, `GET /skills/builtin/:skill/file?path=`, `GET /skills/:skill`, `GET /skills/:skill/file?path=`, `PATCH /skills/:skill`, `DELETE /skills/:skill`, `DELETE /skills/:skill/config` |
| Tools | `GET /agents/:name/tools`, `POST /tools/custom`, `POST /tools/mcp`, `PATCH /tools/builtin/:tool`, `PATCH /tools/custom/:tool`, `PATCH /tools/mcp/:tool`, `DELETE /tools/custom/:tool`, `DELETE /tools/mcp/:tool` |
| Contacts | `GET/POST /agents/:name/contacts`, `PATCH/DELETE /contacts/:contact` |
| Providers | `GET/POST /providers`, `PUT/DELETE /providers/:id`, `POST /providers/default`, `POST /providers/models`, `GET /providers/:id/models`, `GET /models/capabilities` |
| Channels | `GET /channels`, `PUT/DELETE /channels/:channel` |
| Config | `GET /config`, `PATCH /config`, `POST /config/reset`, `PATCH /config/reset` |
| Conversations | `GET/POST /conversations`, `GET /conversations/activity?from=&to=`, `GET /conversations/projects`, `GET/PATCH/DELETE /conversations/:id`, `GET /conversations/:id/attachments?limit=&offset=&kind=`, `PUT /conversations/:id/pin`, `PUT /conversations/:id/folder`, `POST /conversations/:id/read`, `POST /conversations/:id/interactions` |
| Git | `GET /conversations/:id/git/status`, `GET /git/log`, `GET /git/diff`, `GET /git/diffs`, `GET /git/commits/:hash`, `POST /git/stage`, `POST /git/unstage`, `POST /git/discard`, `POST /git/discard-hunk`, `POST /git/commit`, `GET /git/branches`, `POST /git/checkout`, `POST /git/fetch`, `POST /git/pull`, `POST /git/push`, `GET/POST /git/stashes`, `POST /git/stashes/apply`, `POST /git/stashes/pop`, `POST /git/stashes/drop` |
| Chat folders | `GET /chat-folders`, `POST /chat-folders`, `PATCH /chat-folders/:folder`, `DELETE /chat-folders/:folder` |
| Terminal | `GET/POST /terminal`, `GET /terminal-stream?ids=`, `GET/DELETE /terminal/:id`, `GET /terminal/:id/stream`, `POST /terminal/:id/input`, `POST /terminal/:id/resize`, `POST /terminal/:id/heartbeat` |
| Logs | `GET /logs`, `GET /logs/stream` |
| Server | `GET /server/status`, `POST /server/start`, `POST /server/stop`, `POST /server/restart` |
| Cron | `GET/POST /cron`, `DELETE /cron/:id`, `POST /cron/:id/run`, `GET /cron/:id/history` |
| Observability | `GET /observability/summary`, `GET /observability/sessions`, `GET /observability/sessions/:id`, `GET /observability/sessions/:id/stats`, `GET /observability/runs`, `GET /observability/runs/:id`, `DELETE /observability/runs` |
| Backups | `GET/POST /backups`, `GET/DELETE /backups/:name`, `POST /backups/:name/restore` |
| Groups | `GET/POST /groups`, `GET/PATCH/DELETE /groups/:id`, `POST/DELETE /groups/:id/messages`, `POST /groups/:id/interactions`, `POST /groups/:id/read`, `POST /groups/:id/stop`, `POST /groups/:id/continue`, `GET /groups/:id/attachments`, `POST /groups/:id/uploads/sign`, `GET /groups/:id/uploads/:msgId/:file`, `GET /groups/:id/stream` |
| Settings | `GET /settings`, `PATCH /settings` |
| System | `GET /health`, `GET /docs/*` |

All `/agents/...` paths are prefixed with `/agents/:name`. `GET /capabilities`, `GET /models/capabilities`, `POST /providers/models`, `/skills/builtin/*`, `/backups`, `/groups`, and `/settings` are the routes outside an agent: the first three let a dashboard build and check an agent before it exists or render the model picker, the built-in skills are embedded in the binary, `/backups` is host-level because one archive can hold every agent plus the registry, `/groups` coordinates multi-agent rooms across agents, and `/settings` syncs dashboard UI preferences (including Bots sidebar sections) across devices.

## 19. Errors

| Status | Meaning |
|---|---|
| `400` | invalid JSON, invalid path/group ID, or invalid config/request |
| `401` | missing, invalid, or expired token/signature (`code: "refresh_in_progress"` during the 10-second refresh grace window) |
| `403` | forbidden (conversation belongs to another user, or missing/invalid `X-Myaaw-Client` CSRF header on auth endpoints) |
| `404` | agent, group, login, provider, channel, job, conversation, log file, or backup archive not found |
| `409` | agent already exists, server already running, or group run is not paused |
| `413` | file too large |
| `415` | binary file |
| `429` | rate limit exceeded (`Retry-After` header included in seconds) |
| `502` | agent server is not reachable |

## 20. Security notes

- **Rate limiting**: `POST /auth/login` enforces both a per-IP limit (`MYAAW_AUTH_LOGIN_RPM`, default `15`/min) and a global cap (`MYAAW_AUTH_LOGIN_GLOBAL_RPM`, default `60`/min); `POST /auth/refresh` enforces a per-IP limit (`MYAAW_AUTH_REFRESH_RPM`, default `60`/min). Rate limiters use bounded 4,096-entry maps and resolve client IPs only through `MYAAW_TRUSTED_PROXIES`.
- **Trusted proxies**: `MYAAW_TRUSTED_PROXIES` defaults to `127.0.0.1/32,::1/128`. Forwarded IP/scheme headers (`X-Forwarded-For`, `X-Real-IP`, `X-Forwarded-Proto`) from untrusted peers are ignored. See [Auth Reverse Proxy & nginx Guide](../ui/auth-proxy-nginx.md) for Cloudflare, ngrok, and Tailscale proxy configurations.
- The control plane binds `127.0.0.1` by default (`--host`). To reach it remotely, use a tunnel, reverse proxy, or SSH port-forward instead of binding `0.0.0.0`. See [Remote WebUI Connection](../ui/remote-connection.md) and [WebUI Security](../ui/security.md).
- `/api/*` on the agent servers still has no auth; only the control plane protects access. Do not expose agent ports directly.
- Tools can run Bash, filesystem, and Python operations, so control-plane access is privileged.
- **CORS & credentials**: CORS defaults to loopback origins (`localhost` / `127.0.0.1` / `::1`) with `AllowCredentials: true`, allowing `Origin`, `Content-Type`, `Accept`, `Authorization`, `X-Myaaw-Client`, and `X-Myaaw-Device`. Set `ALLOWED_ORIGINS` (comma-separated explicit origins) for a cross-origin dashboard. Setting `ALLOWED_ORIGINS=*` (or including `*` in the list) **disables `AllowCredentials`** so cross-origin credentialed requests cannot steal refresh cookies — use explicit origins or a same-origin `/api` proxy for persistent browser sessions. Daemon units carry no environment, so `myaaw api start --allowed-origins https://panel.example.com` is how the value reaches `api start`/`api restart`.
- The optional terminal (section 21) hands out a full shell; keep it off unless the control plane stays on loopback.

## 21. Terminal

Disabled unless the control plane is started with `--terminal`, which sets `MYAAW_TERMINAL=1` for the process; every route answers `404` otherwise.

```bash
myaaw api restart --terminal      # enable, and record the flag in the daemon unit
myaaw api restart                 # a restart without the flag turns it back off
MYAAW_TERMINAL=1 myaaw api run    # one-off foreground run, no daemon
```

The flag exists because the launchd/systemd units carry no environment of their own, so exporting `MYAAW_TERMINAL` in your shell never reaches a daemon that is already running. The [Web Terminal guide](terminal.md) covers the dashboard page, the session lifecycle, and the security posture in full.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/terminal` | `{enabled}` probe |
| `POST` | `/agents/:name/terminal` | open a shell, body `{cols, rows, cwd?, conversation_id?}`, returns `{id, shell, cwd, cols, rows}` |
| `GET` | `/agents/:name/terminal-stream?ids=a,b` | multiplexed SSE (`text/event-stream`) streaming base64 PTY chunks `{id, data?, closed?}` for multiple sessions over one connection (1.5 s heartbeat ping) |
| `GET` | `/agents/:name/terminal/:id` | describe a live session; this is the reattach probe |
| `GET` | `/agents/:name/terminal/:id/stream` | chunked `application/octet-stream` with raw PTY output for one session |
| `POST` | `/agents/:name/terminal/:id/input` | raw body bytes are written to the PTY |
| `POST` | `/agents/:name/terminal/:id/resize` | `{cols, rows}` |
| `POST` | `/agents/:name/terminal/:id/heartbeat` | refresh the idle clock while the tab is open |
| `DELETE` | `/agents/:name/terminal/:id` | kill the shell (idempotent) |

The session is a real PTY running `$SHELL` as the **same OS user as `myaaw api`**, with `TERM=xterm-256color`, `MYAAW_AGENT=<name>`, and the working directory set to the requested `cwd`, the conversation's attached working directory (when `conversation_id` is passed), or `~/.myaaw/agents/<agent>/home` by default. It is not sandboxed by the agent's tool approvals. Sessions live in memory, are capped at **eight concurrent shells per agent**, and survive a dropped stream: the shell keeps running for a **five minute grace window** so a reload or a trip to another page can reattach with `GET /agents/:name/terminal/:id`. One goroutine reads the PTY and fans out to at most one stream, so attaching again supersedes the reader a dead page left behind, and up to 256 KiB printed while no stream was attached is replayed on the next attach. Multi-tab dashboards subscribe to `GET /agents/:name/terminal-stream?ids=...` so up to 8 shells share a single HTTP/1.1 connection without starving keystrokes or API calls. Anything untouched for the whole window is reaped, a detached shell yields its slot to a new connection, and `DELETE` kills one immediately.

```bash
# Open, then read the stream in one terminal and type into it from another
curl -X POST localhost:16369/agents/myfriend/terminal -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"cols":100,"rows":30}'
curl -N localhost:16369/agents/myfriend/terminal/$ID/stream -H "Authorization: Bearer $TOKEN"
curl -X POST localhost:16369/agents/myfriend/terminal/$ID/input -H "Authorization: Bearer $TOKEN" \
  --data-binary $'ls -la\n'
```

## 22. Backups

Host-level archives on disk: `~/.myaaw-backups` by default, overridable with `MYAAW_BACKUP_DIR`. Each file is a portable `tar.gz` for one agent, and a global archive is added when every agent is selected. The dashboard's **Backups** page and the `myaaw backup` / `myaaw restore` commands share the same machinery; see [Backup & Restore](../cli/backup.md).

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/backups` | `{dir, archives: [{name, agent, size, created_at}]}`, newest first |
| `POST` | `/backups` | create, body `{agents?, include_workspace, include_logs, include_venv, include_caches, no_secrets}`; an empty `agents` backs up every agent plus the registry |
| `GET` | `/backups/:name` | download the archive as `application/gzip` with `Content-Disposition: attachment` |
| `DELETE` | `/backups/:name` | delete the file (idempotent) |
| `POST` | `/backups/:name/restore` | apply it, body `{agent?, force, start, restore_packages}` |

- `:name` must be an archive the server produced. Anything that is not `myaaw-backup-<agent>-<stamp>.tar.gz` inside the backup directory answers `404`, so the routes cannot read or delete arbitrary files.
- SQLite databases are copied with `VACUUM INTO`, so a running daemon does not produce a torn archive. With `no_secrets: true`, the global `controlplane/controlplane.db` snapshot strips `auth_account`, `auth_logins`, and `auth_refresh_tokens` so credentials, IP/device history, and token hashes are never exported.
- Restoring a global archive clears `auth_refresh_tokens` in the restored `controlplane.db` so older snapshots cannot revive revoked or rotated refresh tokens.
- Restoring stops the agent daemon when it is running, writes a pre-restore archive, then replaces `~/.myaaw/agents/<agent>`. Without `force`, an existing agent is refused with `400`.
- `start: true` starts the daemon again after a successful restore; it defaults to `false`.
- Restore rewrites an agent directory, so the control plane token is as powerful here as on the CLI. Keep the API on loopback.

```bash
# Create, list, download, restore
curl -X POST localhost:16369/backups -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"agents":["myfriend"]}'
curl localhost:16369/backups -H "Authorization: Bearer $TOKEN"
curl -OJ localhost:16369/backups/<name> -H "Authorization: Bearer $TOKEN"
curl -X POST localhost:16369/backups/<name>/restore -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"force":true,"start":true}'
```

## 23. Groups

Host-level multi-agent chat rooms coordinated by the control plane. Rooms, members, and messages are persisted in `~/.myaaw/controlplane/controlplane.db` (`0700` directory, `0600` SQLite file in WAL mode), while each member agent keeps its own isolated daemon, workspace, memory, and dedicated conversation ID. All routes below require the bearer token (`RequireAuth`). See [Multi-Agent Group Chat](../agents/groups.md) for architecture, delta context sync, autonomous `@mention` routing, and guardrails.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/groups` | list groups sorted by `updated_at` descending (`{"groups": [...]}`) |
| `POST` | `/groups` | create a group → `201` `Group` |
| `GET` | `/groups/:id?limit=&offset=&before_id=` | fetch group metadata, a page of messages, and live `run_state` |
| `PATCH` | `/groups/:id` | update `name`, `description`, `members`, `discussion_mode`, `max_turns`, display flags, or attach an initial `working_dir` (`409` if changing/clearing an already-attached folder) |
| `DELETE` | `/groups/:id` | stop any active run, close SSE subscribers, and delete the group (`{"deleted": true}`) |
| `DELETE` | `/groups/:id/messages` | stop any active run, clear messages, reset member cursors/sessions (`{"cleared": true}`) |
| `POST` | `/groups/:id/messages` | send a user message and start (or interrupt) orchestration → `202` `{"message", "run_state"}` |
| `POST` | `/groups/:id/interactions` | atomically lock an interactive `extra_messages` block, broadcast `extra_block_updated`, and dispatch a reply turn → `202` `{"ok", "block_id", "state", "message", "run_state"}` (`409` if already submitted) |
| `POST` | `/groups/:id/stop` | cancel the active run and send a best-effort `/api/chat/stop` to the running agent (`{"stopped", "run_state"}`) |
| `POST` | `/groups/:id/continue` | resume a run paused at `max_turns` for `+extra_turns` → `202` `{"continued": true, "run_state"}` (`409` if not paused) |
| `GET` | `/groups/:id/attachments?limit=&offset=&kind=` | list uploaded images/files and agent `@attach(...)` deliverables in the group, newest first (`GroupAttachmentsPage`) |
| `POST` | `/groups/:id/uploads/sign` | sign 1–200 group upload paths (`{"paths":["<msgId>/<storedName>", ...]}`) → `{expires_at, urls:{path:"exp=...&sig=..."}}` |
| `GET` | `/groups/:id/uploads/:msgId/:file?download=1` | serve one uploaded file/image for a group message (accepts bearer token or signed `exp`+`sig` suffix; `download=1` forces attachment download) |
| `GET` | `/groups/:id/stream` | subscribe to live group Server-Sent Events (`text/event-stream`) |

### Validation & error rules

- **Group ID**: `:id` must match `^[A-Za-z0-9_-]{1,64}$` (`400` otherwise); an unknown ID returns `404 {"error":"group not found"}`.
- **Create (`POST /groups`)**:
  - `name`: required, trimmed, 1–100 characters.
  - `description`: optional, trimmed, max 2000 characters.
  - `members`: required array of at least 1 initialized agent name (deduplicated preserving order; unknown agents return `400`).
  - `discussion_mode`: `"autonomous"` (default), `"all"`, or `"mention"`.
  - `max_turns`: optional, defaults to `8` when omitted or `0`, allowed range `1`–`50`.
  - `working_dir`: optional host project directory validated by `workspaceguard`. When set, `Group` and `GroupSummary` responses also include hydrated `working_dir_exists`, `has_git`, and `git_branch` fields, and every orchestrated member turn receives `working_dir` in `/api/chat/stream`.
- **Update (`PATCH /groups/:id`)**: all fields are optional pointers; omitted fields stay unchanged. Updating `members` preserves `last_seen_message_id` and `conversation_id` for existing members while new members start empty. `working_dir` can be attached once; attempting to change or clear an already-attached folder returns `409 Conflict`.
- **Shared project Files, Git, and Terminal**: pass `group:<group_id>` as `conversation_id` (query param on `/agents/:name/fs*`, path param on `/agents/:name/conversations/:id/git/*`, or body field on `POST /agents/:name/terminal`) to reuse the exact same workspace endpoints for a group's attached `working_dir`.
- **Send message (`POST /groups/:id/messages`)**: accepts `{text, reply_to_id?, quotes?, images?, files?}`. Requires non-empty trimmed `text`, or at least one entry in `images` or `files` (`400` otherwise). When `reply_to_id` is supplied, it must reference an existing message in the same group (`400` otherwise). The authenticated control-plane `user_id` is injected automatically when forwarding turns to agent daemons.
- **Pagination (`GET /groups/:id`)**:
  - `limit`: optional page size (`0` or omitted returns all messages for backwards compatibility; capped at `500`).
  - `offset`: optional 0-based index into the chronological transcript (default `0`). Pass a negative value (e.g. `offset=-1` with `limit=50`) to fetch the **tail page** of the latest `limit` messages.
  - `before_id`: optional message ID cursor. Returns up to `limit` messages strictly older than that message's `seq`, ordered oldest → newest — immune to concurrent SSE inserts at the bottom.
  - Queries use the indexed `seq` column (`idx_group_messages_group_seq`) so paged fetches never load the full transcript.
- **Group upload signing (`POST /groups/:id/uploads/sign`)**: mirrors `POST /agents/:name/fs/sign` so browser `<img>`/`<video>` elements can render group uploads without putting bearer tokens in URLs. Send `{"paths":["<msgId>/<storedName>", ...]}` (1–200 entries) with a bearer token, then append the returned `exp=...&sig=...` suffix to `GET /groups/:id/uploads/:msgId/:file`. Each HMAC-SHA256 signature is scoped to `group:<id>` and `<msgId>/<storedName>`, expires after `MEDIA_URL_TTL` (default 10 minutes), and returns `401 {"error":"invalid or expired media signature"}` when invalid or expired.
- **Continue (`POST /groups/:id/continue`)**: body is optional (`{"extra_turns": 5}` by default; values are clamped to `1`–`20`). Returns `409 {"error":"group run is not paused"}` when the group is not paused or has an empty queue.

### Examples

```bash
# Create a group
curl -X POST http://localhost:16369/groups \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"Architecture Council","description":"Review system design trade-offs.","members":["default","myfriend"],"discussion_mode":"autonomous","max_turns":8}'

# List groups
curl http://localhost:16369/groups -H "Authorization: Bearer $TOKEN"

# Fetch the latest 50 messages, then page backwards with before_id
curl "http://localhost:16369/groups/$GROUP_ID?limit=50&offset=-1" -H "Authorization: Bearer $TOKEN"
curl "http://localhost:16369/groups/$GROUP_ID?limit=50&before_id=$OLDEST_MSG_ID" -H "Authorization: Bearer $TOKEN"

# Send a message (with optional WhatsApp-style reply_to_id and selection quotes)
curl -X POST http://localhost:16369/groups/$GROUP_ID/messages \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"text":"@myfriend what do you think?","reply_to_id":"prev-msg-id"}'

# Subscribe to live events
curl -N http://localhost:16369/groups/$GROUP_ID/stream -H "Authorization: Bearer $TOKEN"

# Stop or continue a paused run
curl -X POST http://localhost:16369/groups/$GROUP_ID/stop -H "Authorization: Bearer $TOKEN"
curl -X POST http://localhost:16369/groups/$GROUP_ID/continue \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"extra_turns":5}'
```

### Object shapes

#### `GroupMember`

```json
{
  "name": "alice",
  "agent_color": "bleu",
  "running": true,
  "last_seen_message_id": "msg-uuid",
  "conversation_id": "conv-uuid"
}
```

`agent_color` and `running` are hydrated live from `AgentService` on every read.

#### `GroupSummary` (returned in `GET /groups`)

Includes all `Group` fields (`id`, `name`, `description`, `members`, `discussion_mode`, `max_turns`, `created_at`, `updated_at`) plus `member_count`, `running`, `current_agent`, and optional `last_message` (`{id, sender_type, sender_name, content, created_at}`).

#### `GroupMessage`

```json
{
  "id": "msg-uuid",
  "group_id": "grp-uuid",
  "sender_type": "user",
  "sender_name": "User",
  "agent_color": "",
  "content": "What about token rotation?",
  "timeline": [],
  "reply_to_id": "prev-msg-uuid",
  "reply_preview": {
    "id": "prev-msg-uuid",
    "sender_type": "agent",
    "sender_name": "alice",
    "excerpt": "We should use short-lived JWTs..."
  },
  "quotes": [
    {
      "id": "quote-1",
      "text": "short-lived JWTs",
      "source": "answer",
      "sourceId": "prev-msg-uuid"
    }
  ],
  "created_at": "2026-11-21T07:45:00Z"
}
```

`sender_type` is `"user"`, `"agent"`, or `"system"`. `timeline`, `reply_to_id`, `reply_preview`, and `quotes` are omitted when empty.

#### `GroupRunState`

```json
{
  "running": true,
  "paused": false,
  "pause_reason": "",
  "current_agent": "alice",
  "turn_count": 2,
  "max_turns": 8,
  "queue": ["bob"],
  "pending_approvals": []
}
```

`pause_reason` is `""` or `"max_turns"`. `queue` is always a JSON array (`[]` when empty). `pending_approvals` lists any active tool approvals (`GroupPendingApproval`) waiting inside the group (omitted when empty), and `GroupSummary.pending_approval_count` mirrors its length in `GET /groups`. `GET /groups/:id` returns `GroupDetail`:

```json
{
  "group": { "...": "..." },
  "messages": [],
  "run_state": { "...": "..." },
  "total_messages": 142,
  "offset": 92,
  "limit": 50,
  "has_more": true
}
```

- `total_messages`: total messages stored in the group.
- `offset`: 0-based index of the first returned message in the full chronological transcript (`0` when no older messages precede this page).
- `limit`: effective page size (`0` when unpaged).
- `has_more`: `true` when older messages exist before the returned page (`offset > 0`).

### Streaming (SSE): `GET /groups/:id/stream`

Immediately upon connecting, the control plane emits a `status` snapshot with the current `GroupRunState`. If an agent turn is currently in flight, the control plane immediately replays the active turn's buffered SSE events (`turn_start`, `thinking`, `tool_start`, `tool_end`, `chunk`, `approval_required`, `approval_resolved`, up to 512 events) so a reloaded tab restores the live working bubble and tool trajectory without waiting for the next event. A `: ping` keepalive comment is sent every 20 seconds. Because `EventSource` cannot send an `Authorization` header, use `fetch` with `ReadableStream` (same pattern as Chat Streaming above).

| Event | Data | When emitted |
|---|---|---|
| `status` | `{"group_id","run_state"}` | On connect, and on state transitions (start, turn start, stop, clear, pause, finish, dial-failure rollback) |
| `turn_start` | `{"group_id","agent","agent_color","turn","max_turns","request_id"}` | Immediately before invoking an agent's `/api/chat/stream` |
| `thinking` | `{"group_id","agent","text"}` | Reasoning delta relayed from the agent's `thought` event |
| `chunk` | `{"group_id","agent","text"}` | Answer delta relayed from the agent's `chunk` event |
| `tool_start` | `{"group_id","agent","id","name","arguments"}` | Relayed from the agent's `tool` event |
| `tool_end` | `{"group_id","agent","id","name","result","is_error"}` | Relayed from the agent's `tool_result` event |
| `extra_messages` | `{"group_id","agent","extra_messages"}` | Relayed when an agent emits rich display or interactive `extra_messages` blocks during a live turn |
| `extra_block_updated` | `{"group_id","message_id","block_id","state"}` | Broadcast when an interactive `extra_messages` block is answered and locked |
| `approval_required` | `GroupPendingApproval` (`group_id`, `agent`, `approval_id`, `tool_name`, `action`, `args_summary`, `args`, `subagent`) | Relayed when an agent (or sub-agent) pauses for tool approval during a group turn |
| `approval_resolved` | `{"group_id","agent","approval_id","decision","reason"}` | Relayed when a pending group tool approval is decided or times out |
| `message` | `{"group_id","message"}` | Whenever a user, agent, or system `GroupMessage` is persisted |
| `turn_end` | `{"group_id","agent","turn","max_turns","message_id","stopped","passed","done_signal"}` | After each agent turn finishes, passes (`[PASS]`), or fails |
| `run_end` | `{"group_id","reason","turn_count","max_turns","paused","run_state"}` | When the orchestration loop ends (`completed`, `max_turns`, `stopped`, `interrupted`, `no_online_members`, or `error`) |
| `error` | `{"group_id","agent"?,"error"}` | On offline/unreachable agent skip or upstream agent stream error |


## 24. Workspace and Source Control

Optional per-chat working directory (`working_dir`) support lets a conversation attach a host folder on the machine running `myaaw api`, browse/edit files under the virtual `/project` root, run multi-tab terminals in that directory, and perform Git Source Control actions from the dashboard.

### Host directory picker

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/workspace/roots?agent=` | host identity and shortcut directories (`HOME`, optional agent workspace, allowed roots) |
| `GET` | `/workspace/browse?agent=&path=&hidden=` | list safe subdirectories under an allowed host directory |
| `POST` | `/agents/:name/workspace/mkdir` | create a new empty folder `{parent, name}` inside an allowed host directory (`201 {path}`) |

- All paths are validated through `workspaceguard` (rejects relative paths, symlinks escaping allowed roots, system roots such as `/`, `/etc`, `/usr`, `/System`, `/var`, `/proc`, `/sys`, sensitive dotfiles such as `.ssh`/`.gnupg`/`.aws`, and other agents' `.myaaw` state).
- `GET /workspace/roots` returns the agent's `Agent Workspace` first and `Agent Projects` second, followed by readable host shortcuts (`Development`, `Projects`, `Code`, `Workspace`, `Home`; `Desktop` and `Documents` are omitted from default shortcuts). Both `GET /workspace/roots` and `GET /workspace/browse` skip OS-restricted or unreadable directories.
- Optional allowlist / opt-out via `MYAAW_WORKSPACE_ROOTS` (path-list separated) and `MYAAW_ALLOW_HOST_DIRS=0`.

### Per-conversation Git Source Control

All routes below operate on the Git repository attached to conversation `:id` — including multi-agent group rooms via `:id = group:<groupId>` (requiring conversation/group access and a valid Git worktree; serialized per repository with a mutex, `GIT_TERMINAL_PROMPT=0`, and credential scrubbing on errors/output).

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/agents/:name/conversations/:id/git/status` | branch, upstream, ahead/behind counts, and changed/staged/untracked files |
| `GET` | `/agents/:name/conversations/:id/git/log?limit=&offset=` | paginated commit history `{commits, limit, offset, has_more}` |
| `GET` | `/agents/:name/conversations/:id/git/diff?path=&staged=&untracked=&commit=` | unified diff for one changed file or one file in a historical commit |
| `GET` | `/agents/:name/conversations/:id/git/diffs?scope=&commit=` | aggregated multi-file diff (`scope=all\|staged\|unstaged` or `commit=<hash>`) |
| `GET` | `/agents/:name/conversations/:id/git/commits/:hash` | commit metadata and changed file list |
| `POST` | `/agents/:name/conversations/:id/git/stage` | stage `{paths?, all?}` |
| `POST` | `/agents/:name/conversations/:id/git/unstage` | unstage `{paths?, all?}` |
| `POST` | `/agents/:name/conversations/:id/git/discard` | discard unstaged edits `{paths?, all?, include_untracked?}` (never removes gitignored files) |
| `POST` | `/agents/:name/conversations/:id/git/discard-hunk` | revert a single unified-diff hunk `{path, patch, staged?}` → `{"ok": true}` (`staged: true` unstages/reverts the hunk from the index via `--cached`) |
| `POST` | `/agents/:name/conversations/:id/git/commit` | create or amend a commit `{message, amend?}` |
| `GET` | `/agents/:name/conversations/:id/git/branches` | list local and remote branches |
| `POST` | `/agents/:name/conversations/:id/git/checkout` | switch to or create a branch `{branch, create?, from?}` |
| `POST` | `/agents/:name/conversations/:id/git/fetch` | run `git fetch --prune` |
| `POST` | `/agents/:name/conversations/:id/git/pull` | run `git pull --ff-only` |
| `POST` | `/agents/:name/conversations/:id/git/push` | push active branch `{set_upstream?}` |
| `GET` | `/agents/:name/conversations/:id/git/stashes` | list stashes `{stashes: [...]}` |
| `POST` | `/agents/:name/conversations/:id/git/stashes` | save stash `{message?, include_untracked?}` |
| `POST` | `/agents/:name/conversations/:id/git/stashes/apply` | apply stash `{ref?}` without dropping |
| `POST` | `/agents/:name/conversations/:id/git/stashes/pop` | apply and remove stash `{ref?}` |
| `POST` | `/agents/:name/conversations/:id/git/stashes/drop` | permanently drop stash `{ref}` |

- **`POST .../git/discard-hunk` security & validation:** works for both DM conversations and Group chats (`:id = group:<groupId>`). Validates that `path` is clean, repo-relative (rejects `..`, `.`, leading/trailing `/`, `\`, NUL/CR/LF, `.git`, and direct symlink targets) and resolves strictly inside the resolved Git repository root (re-checked under the per-repo lock). Validates `patch` (capped at `2 MiB`, no NUL bytes) as a single-file unified diff whose `diff --git` / `---` / `+++` headers match `path` (or `/dev/null` for added/deleted files) with verified hunk line counts, rejecting multi-file patches, binary/`GIT binary patch`, `rename`/`copy` headers, and symlink/gitlink modes (`120000`/`160000`). Executes `git apply --reverse --unidiff-zero --whitespace=nowarn` (plus `--cached` when `staged: true`, never `--unsafe-paths`) over stdin without a shell, ensuring a trailing newline.

## 25. Dashboard Settings

Dashboard preferences are stored in `~/.myaaw/controlplane/controlplane.db` (`settings` table, `data_json` column) so appearance, behavior, and Bots sidebar organization stay in sync across browsers and devices.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/settings` | return the normalized `Settings` object |
| `PATCH` | `/settings` | merge a partial `SettingsPatch`, normalize, persist, and return the updated `Settings` |

### Key fields

- **Appearance & Shell:** `locale` (`"en"` | `"id"`), `theme_mode` (`"light"` | `"dark"` | `"system"`), `theme`, `density` (`"comfortable"` | `"compact"`), `text_scale` (`100`–`125`), `reduce_motion`, `shell_mode` (`"bots"` | `"studio"` | `"focus"` | `"classic"`), `focus_agent`, `show_host_badge`, `show_connection_badge`, `show_run_mascot`, `show_app_nav_rail` (defaults to `false` and applies in Bots, Studio, and Classic modes). When the mini sidebar is hidden, the sidebar provides the profile dropdown in every shell mode.
- **Chat & Speech:** `send_key` (`"enter"` | `"mod-enter"`), `auto_scroll`, `steps` (`"summary"` | `"expanded"`), `keep_drafts`, `queue_messages`, `interrupt_on_send` (mutually exclusive with `queue_messages`), `speak_responses`, `speech_rate` (`0.75`–`1.5`), `speech_lang`, `speech_voice`, `dictation_lang`.
- **Notifications:** `notify_enabled`, `notify_browser`, `notify_sound`, `notify_volume` (`0`–`1`).
- **Bots Mode Sidebar (`bots_sidebar`):** persists custom mixed sections (Agents + Groups) and section ordering across devices.

```bash
curl -X PATCH http://localhost:16369/settings \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "bots_sidebar": {
      "section_order": ["sec_work", "groups", "agents"],
      "sections": [
        {
          "id": "sec_work",
          "name": "Work",
          "items": [
            {"kind": "agent", "id": "myaagy"},
            {"kind": "group", "id": "grp_123"}
          ]
        }
      ]
    }
  }'
```

#### `bots_sidebar` normalization rules
- **Default:** `{"section_order": ["groups", "agents"], "sections": []}`.
- **Reserved IDs:** `"groups"`, `"agents"`, and `"unread"` cannot be used as custom section IDs (`"unread"` is virtual and always pinned at the top by the dashboard).
- **1 item = 1 section:** each `{"kind": "agent"|"group", "id": "..."}` reference may appear in at most one custom section; duplicates are pruned (first occurrence wins). Items not listed in any custom section belong to their built-in section (`groups` or `agents`).
- **Order repair:** `section_order` is deduplicated, drops unknown IDs, and appends any missing built-in (`groups`, `agents`) or custom section IDs so no section is ever lost.
- **Limits:** up to `30` custom sections, section IDs and names capped at `64` characters. Per-device collapse state is stored client-side in `localStorage`.

## 26. Cockpit (Teams & Kanban)

Cockpit manages the single Team delegation DAG (`default-team`) and multi-project autonomous Kanban boards in `~/.myaaw/controlplane/controlplane.db` (schema v14). See [Multi-Agent Teams & Kanban](../agents/teams-and-kanban.md) and [Team & Agent Management](../agents/team-management.md) for architecture, lifecycle diagrams, and permission rules.

### Team endpoints

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/cockpit/teams` | return the active Team graph (`diagram_id`, `default_max_concurrent_cards`, `nodes` including `can_manage_team`, and `edges`) |
| `PATCH` | `/cockpit/teams/settings` | update team-wide settings (`default_max_concurrent_cards`, `1–50`, default `8`) — takes effect live without restart |
| `PUT` | `/cockpit/teams/nodes/:nodeId` | upsert a Team node (`display_name` max 20 chars, `description` max 160 chars, `x`, `y`, `instructions` max 2000 chars, `max_concurrent_cards` where `0` follows team default or `1–50`, and optional `can_manage_team` boolean for Root-direct agents — defaults to `false` on non-Root nodes and auto-syncs on `user -> child` edge changes) |
| `DELETE` | `/cockpit/teams/nodes/:nodeId` | remove an agent node and its incident edges (root `user` cannot be deleted) |
| `PATCH` | `/cockpit/teams/layout` | persist `{nodes: [{id, x, y}]}` canvas coordinates in bulk |
| `POST` | `/cockpit/teams/edges` | create a directed delegation edge `{parent, child, label?, hint?}` (DAG-validated; `label` max 20 chars, `hint` max 280 chars) |
| `PATCH` | `/cockpit/teams/edges/:edgeId` | update an edge's `label` (max 20 chars) or `hint` (max 280 chars) |
| `DELETE` | `/cockpit/teams/edges/:edgeId` | remove a delegation edge |

### Kanban endpoints

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/cockpit/kanban/overview` | lightweight global Kanban overview (`counts` with `total_projects`, `active_cards`, `attention_cards`, `status_counts`; top compact `spotlight_cards` via `?spotlight_limit=`; live `run_states`) |
| `GET` | `/cockpit/kanban/projects` | list Kanban projects (including seeded default `General`) with card status counts; supports `?q=`, `?limit=`, `?offset=`, `?include_id=`, returning `{projects, total, limit, offset, has_more}` |
| `POST` | `/cockpit/kanban/projects` | create a Kanban project `{name, description?, working_dir?, color?}` |
| `GET` | `/cockpit/kanban/projects/:projectId` | fetch project board (`project`, `cards`, `pagination`, cross-filtered `facets`, and live `run_states` including `pending_approvals`); supports `?status=`, `?exclude_outcomes=`, `?priority=`, `?assignee=`, `?q=`, `?sort=`, `?dir=`, `?limit=`, `?offset=`, `?per_status_limit=`, `?compact=` |
| `PATCH` | `/cockpit/kanban/projects/:projectId` | update project metadata or `working_dir` |
| `DELETE` | `/cockpit/kanban/projects/:projectId` | delete a non-default project and its cards |
| `POST` | `/cockpit/kanban/projects/:projectId/cards` | create a card `{title, description?, criteria?, assignee?, status?, priority?, parent_id?, blocked_by?, working_dir?}` (`priority`: `low` \| `medium` \| `high` \| `urgent`, default `medium`) |
| `GET` | `/cockpit/kanban/cards/:cardId` | fetch card detail (`card`, `parent`, `subtasks`, `blocks`, `comments`, timestamped `status_history`, `triggers`, `run_state`) |
| `PATCH` | `/cockpit/kanban/cards/:cardId` | update card fields, status, `priority`, assignee, dependencies, or artifacts |
| `DELETE` | `/cockpit/kanban/cards/:cardId` | delete a card |
| `POST` | `/cockpit/kanban/cards/:cardId/review` | submit review `{decision: "approve" \| "request_changes", feedback?}` on a `review` card |
| `POST` | `/cockpit/kanban/cards/:cardId/comments` | append `{body, kind?: "note" \| "question" \| "answer", target_actor?}` |
| `POST` | `/cockpit/kanban/cards/:cardId/dispatch` | manually trigger or re-run execution for the card's assignee |
| `POST` | `/cockpit/kanban/cards/:cardId/stop` | cancel the active autonomous agent run for this card |

### Real-time SSE, Parallel Execution & Shared Workspace

- **`GET /events` (multiplexed SSE)** emits `teams.updated` whenever the Team graph changes, `agents.updated` whenever agents are created, reconfigured, started/stopped, or deleted (including via the `teams` tool outbox in `kanban_events`), `kanban.updated` whenever projects, cards, comments, or live `card.run_state` change, and `agent.activity` whenever any agent starts or finishes a turn (`busy`, `active_runs`, `channel`, `scope`, `trigger`).
- **Live `CardRunState` (`run_states[cardId]` / `run_state`):** tracks `running`, `queued` (waiting behind the agent's effective parallel card cap), `agent`, `conversation_id` (populated immediately once the agent emits `event: conversation`), `trigger_type` (`assigned`, `unblocked`, `revision_requested`, `question`, `card_ready_for_review`, `origin_report`), `request_id`, `waiting_offline`, `retry_count`, `max_retries`, `next_retry_at`, `last_error`, and `pending_approvals`.
- **Parallel per-agent execution:** cards run concurrently per agent in isolated sessions (`scope: "kanban:<project_id>:<seq>"`) up to `team_nodes.max_concurrent_cards` (when `> 0`) or `team_diagrams.default_max_concurrent_cards` (default **`8`**), while triggers for the same card are serialized. Raising either limit wakes queued cards immediately. Active triggers renew their SQLite lease via heartbeat and expire superseded pending triggers when a card moves to `review` or `done`.
- **Working directory fallback:** when a Kanban project/card does not configure an explicit `working_dir`, the dispatcher lazily creates and attaches `~/.myaaw/shared/kanban/<project_id>` as the card conversation's `working_dir` (preserving each agent's own `home/workspace/`).
- **Conversations visibility:** isolated Kanban card sessions use `scope: "kanban:<project_id>:<seq>"` and appear in the agent's conversation list alongside Telegram/Discord scopes so users can inspect full transcripts and resolve pending approvals from either Cockpit or Chat.
