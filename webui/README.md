# Myaaw Dashboard

Web UI for the Myaaw control plane (`myaaw api`). `@sveltejs/adapter-static`
builds a static SPA + PWA bundle served in production by the Go HTTP server
(`myaaw webui`, default port `6369`) or embedded in the native Wails desktop app
(`desktop/`), which also proxies `/api/*` to the control plane.

Stack: SvelteKit 2, Svelte 5 (runes), TypeScript, Tailwind CSS v4,
shadcn-svelte + bits-ui, xterm.js, and `@vite-pwa/sveltekit` for offline support.

## Requirements

- Node.js 22+ (development & build only — production runs via `myaaw webui` with no Node required)
- A running control plane: `myaaw api start` (default port `16369`)

Agents are not served by this app. Chat is proxied to the control plane, so the
selected agent needs its own server running (`myaaw server --agent <name> start`).

## Quick start

```bash
# terminal 1 — control plane
myaaw api start

# terminal 2 — dashboard
cd webui
npm install
cp .env.example .env
npm run dev          # http://localhost:5173
```

Sign in with the credentials seeded on the control plane's first launch:
`myaaw` / `myaawadmin`. They are stored as a bcrypt hash in
`~/.myaaw/controlplane/controlplane.db` — change them after logging in.

## Configuration

`.env.example` contains the server/proxy variables:

```bash
MYAAW_API_BASE_URL=http://localhost:16369
# Public hosting: /setup returns 404, and the login host hints are hidden.
# MYAAW_WEBUI_PUBLIC=1
```

In development Vite proxies `/api/*` to `MYAAW_API_BASE_URL`; in production
`myaaw webui` (`internal/webuiserver`) serves the static bundle and forwards
`/api/*` through a same-origin Go reverse proxy. Two consequences:

- Tokens never take part in a CORS preflight, because the browser only ever
  talks to the dashboard origin.
- SSE, streaming responses, and PTY WebSockets work cleanly over same-origin requests.

The Go server also answers `GET /health` with `200 OK`, which is handy for
container health checks.

## What's inside

| Group      | Routes                                                                                                                     |
| :--------- | :------------------------------------------------------------------------------------------------------------------------- |
| Fleet      | `/app` (agent list), `/app/new` (add agent)                                                                                |
| Workspace  | `/app/dashboard`, `/app/chat`, `/app/context`, `/app/skills`, `/app/tools`, `/app/contacts`, `/app/files`, `/app/terminal` |
| Configure  | `/app/providers`, `/app/channels`, `/app/config`, `/app/cron`                                                              |
| Operations | `/app/server`, `/app/logs`, `/app/backups`, `/app/approvals`, `/app/observability`                                         |
| Account    | `/app/plugins`, `/app/profile`, `/app/settings`                                                                            |
| Public     | `/login`, `/offline`                                                                                                       |

The web terminal (`/app/terminal`) only works when the control plane was started
with `myaaw api start --terminal`; otherwise its routes answer `404`. See
[Web Terminal](../docs/api/terminal.md).

## Development

```bash
npm run dev        # Vite dev server on :5173, proxying /api to the control plane
npm run check      # svelte-kit sync + svelte-check
npm run check:watch
npm run lint       # prettier --check . && eslint .
npm run format     # prettier --write .
```

- UI copy lives in `src/lib/i18n/locales/en.json` and `id.json`. Add new keys to
  **both** files; `detectLocale` picks the locale on the server.
- Generated output (`.svelte-kit/`, `build/`, `dev-dist/`) is gitignored. Delete
  `.svelte-kit/` and `node_modules/.vite/` if you move the checkout and the dev
  server starts with stale absolute paths.

## Related docs

- [Control Plane API](../docs/api/control-plane.md)
- [Default Ports](../docs/api/ports.md)
- [Desktop App](../docs/webui/desktop.md)
- [Web Terminal](../docs/api/terminal.md)
- [CLI `api` command](../docs/cli/api.md)
- [Agent context blocks](../docs/agents/context.md)
- [Agent attachments](../docs/agents/attachments.md)
