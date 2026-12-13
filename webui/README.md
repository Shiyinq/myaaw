# Myaaw Dashboard (WebUI & Desktop)

Web UI for the Myaaw control plane (`myaaw api`). `@sveltejs/adapter-static`
builds a static SPA + PWA bundle served in production by the Go HTTP server
(`myaaw webui`, default port `6369`) or embedded in the native Wails v3 desktop
app (`desktop/`), which also reverse-proxies `/api/*` to the control plane.

Stack: SvelteKit 2, Svelte 5 (runes), TypeScript, Tailwind CSS v4,
shadcn-svelte + bits-ui, xterm.js, and `@vite-pwa/sveltekit` for offline support.

---

## Installation (No Node.js Required)

Production builds ship as prebuilt static assets served by Go — you only need
Node.js when developing or building from source.

### 1. With the `myaaw` CLI (recommended)

If you do not have the `myaaw` CLI binary installed yet, follow the
[Quick Start in the main README](../README.md#-quick-start-non-technical) — or
install the CLI and WebUI together in one command:

```bash
curl -fsSL https://raw.githubusercontent.com/Shiyinq/myaaw/main/install.sh | bash -s -- --webui
```

Once `myaaw` is installed:

```bash
myaaw api start          # Control plane on 127.0.0.1:16369
myaaw webui install      # Download the latest static WebUI bundle
myaaw webui start        # Start the Go WebUI server on 127.0.0.1:6369
myaaw webui open         # Open http://127.0.0.1:6369 in your browser
```

Useful lifecycle commands:

```bash
myaaw webui status       # Show PID and URL
myaaw webui update       # Upgrade to the latest release (keeps last 3 for rollback)
myaaw webui rollback     # Revert to the previous bundle
myaaw webui restart      # Restart the WebUI daemon
myaaw webui uninstall    # Remove WebUI bundle and daemon
```

### 2. WebUI-first installer (without installing the CLI first)

**macOS / Linux:**

```bash
curl -fsSL https://raw.githubusercontent.com/Shiyinq/myaaw/main/webui-install.sh | bash
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/Shiyinq/myaaw/main/webui-install.ps1 -OutFile webui-install.ps1
powershell -ExecutionPolicy Bypass -File .\webui-install.ps1
```

To point at a remote control plane or run in public hosting mode (`/setup`
returns `404` and login host hints are hidden):

```bash
curl -fsSL https://raw.githubusercontent.com/Shiyinq/myaaw/main/webui-install.sh \
  | bash -s -- --connect https://control.example.com --port 6369 --public
```

### 3. Native Desktop App (macOS, Windows, Linux)

Prefer a dedicated desktop window with system tray and zero CORS setup for
remote servers? Download the installer from
[GitHub Releases](https://github.com/Shiyinq/myaaw/releases/latest):

- **macOS (Apple Silicon):** [`Myaaw-darwin-arm64.dmg`](https://github.com/Shiyinq/myaaw/releases/latest/download/Myaaw-darwin-arm64.dmg)
- **Windows (x64 Installer):** [`Myaaw-windows-amd64-setup.exe`](https://github.com/Shiyinq/myaaw/releases/latest/download/Myaaw-windows-amd64-setup.exe)
- **Windows (x64 Portable):** [`Myaaw-windows-amd64.exe`](https://github.com/Shiyinq/myaaw/releases/latest/download/Myaaw-windows-amd64.exe)
- **Linux (Ubuntu / Debian):** [`Myaaw-linux-amd64.deb`](https://github.com/Shiyinq/myaaw/releases/latest/download/Myaaw-linux-amd64.deb)

See [Desktop App Guide](../docs/ui/desktop.md) for installation details,
remote connections, and troubleshooting.

### 4. Docker

Build from the **repository root** (produces a Node-free runtime image serving
the static bundle via `myaaw webui run`):

```bash
docker build -f webui/Dockerfile -t myaaw-webui .
docker run -p 6369:6369 \
  -e MYAAW_API_BASE_URL=http://host.docker.internal:16369 \
  myaaw-webui
```

Pass `-e MYAAW_WEBUI_PUBLIC=1` for public hosting.

### First sign-in & default ports

Sign in with the credentials seeded on the control plane's first launch:
`myaaw` / `myaawadmin`. They are stored as a bcrypt hash in
`~/.myaaw/controlplane/controlplane.db` — change them after logging in.

| Service                        | Default Port | Notes                             |
| :----------------------------- | :----------- | :-------------------------------- |
| WebUI (`myaaw webui`)          | `6369`       | Static PWA + Go reverse proxy     |
| Control Plane (`myaaw api`)    | `16369`      | Unified API for WebUI & Desktop   |
| Agent Servers (`myaaw server`) | `26369`+     | One port per running agent        |
| Desktop App (`Myaaw.app`)      | `36369`      | Loopback origin (`36369`–`36379`) |
| WebUI Dev (`vite dev`)         | `5173`       | Local Vite development server     |

See [Default Ports](../docs/api/ports.md) for the full port layout and override
options. Agents are not served by the dashboard itself — make sure each agent
you chat with is running (`myaaw server --agent <name> start` or `myaaw start`).

---

## Configuration

`.env.example` contains the proxy and hosting variables:

```bash
MYAAW_API_BASE_URL=http://localhost:16369
# Public hosting: /setup returns 404, and the login host hints are hidden.
# MYAAW_WEBUI_PUBLIC=1
```

| Variable             | Default                  | Purpose                                                          |
| :------------------- | :----------------------- | :--------------------------------------------------------------- |
| `MYAAW_API_BASE_URL` | `http://localhost:16369` | Control-plane origin forwarded by `/api/*`.                      |
| `MYAAW_WEBUI_PUBLIC` | `0`                      | Set to `1` / `true` to disable `/setup` and hide host hints.     |
| `HOST`               | `127.0.0.1`              | Bind interface for `myaaw webui run` (e.g. `0.0.0.0` in Docker). |

Precedence for `myaaw webui`: CLI flags (`--port`, `--api-url`, `--public`) >
environment variables > `~/.myaaw/webui/config.json` > defaults.

In development Vite proxies `/api/*` to `MYAAW_API_BASE_URL`; in production
`myaaw webui` (`internal/webuiserver`) serves the static bundle and forwards
`/api/*` through a same-origin Go reverse proxy:

- Tokens never trigger a CORS preflight because the browser only talks to the
  dashboard origin.
- SSE streams, file downloads, and PTY WebSockets work cleanly over same-origin
  requests.
- `GET /health` returns `200 OK` for container and load-balancer health checks.

---

## What's inside

| Group      | Routes                                                                                                                                       |
| :--------- | :------------------------------------------------------------------------------------------------------------------------------------------- |
| Fleet      | `/app` (Bots Lounge & agent list), `/app/new` (add agent), `/app/groups/:id` (group rooms)                                                   |
| Cockpit    | `/app/cockpit` (overview), `/app/cockpit/teams`, `/app/cockpit/kanban`, `/app/cockpit/chat`                                                  |
| Workspace  | `/app/dashboard`, `/app/chat`, `/app/artifacts`, `/app/context`, `/app/skills`, `/app/tools`, `/app/contacts`, `/app/files`, `/app/terminal` |
| Configure  | `/app/providers`, `/app/channels`, `/app/config`, `/app/schedule`                                                                            |
| Operations | `/app/server`, `/app/logs`, `/app/backups`, `/app/approvals`, `/app/observability`                                                           |
| Account    | `/app/plugins`, `/app/profile`, `/app/settings`                                                                                              |
| Public     | `/` (landing page), `/login`, `/setup`, `/offline`                                                                                           |

The web terminal (`/app/terminal`) only works when the control plane was started
with `myaaw api start --terminal`; otherwise its routes answer `404`. See
[Web Terminal](../docs/api/terminal.md).

---

## Development

### Prerequisites

- **Node.js 22+** (development and static build)
- A running control plane: `myaaw api start` (default port `16369`)

### Local workflow

```bash
# terminal 1 — control plane
myaaw api start

# terminal 2 — dashboard dev server
cd webui
npm install
cp .env.example .env
npm run dev          # http://localhost:5173
```

### Scripts

```bash
npm run dev          # Vite dev server on :5173, proxying /api to the control plane
npm run build        # Build static SPA + PWA bundle into webui/build
npm run check        # svelte-kit sync + svelte-check
npm run check:watch
npm run lint         # prettier --check . && eslint .
npm run format       # prettier --write .
```

To test your built WebUI inside the native Desktop app or Go server from the
repository root:

```bash
make desktop-run                                    # build webui, sync desktop/assets, launch Desktop app
myaaw webui run --dir webui/build --port 6369       # serve local static build via Go server
```

### Notes

- UI copy lives in `src/lib/i18n/locales/en.json` and `id.json`. Add new keys to
  **both** files; the active locale is resolved client-side in
  `src/routes/+layout.ts`.
- Generated output (`.svelte-kit/`, `build/`, `dev-dist/`) is gitignored. Delete
  `.svelte-kit/` and `node_modules/.vite/` if you move the checkout and the dev
  server starts with stale absolute paths.

---

## Related docs

- [Desktop App](../docs/ui/desktop.md)
- [CLI `webui` command](../docs/cli/webui.md)
- [Default Ports](../docs/api/ports.md)
- [Remote Connection](../docs/ui/remote-connection.md)
- [WebUI Security](../docs/ui/security.md)
- [Auth Reverse Proxy & nginx Guide](../docs/ui/auth-proxy-nginx.md)
- [Control Plane API](../docs/api/control-plane.md)
- [Web Terminal](../docs/api/terminal.md)
- [CLI `api` command](../docs/cli/api.md)
- [Agent context blocks](../docs/agents/context.md)
- [Agent attachments](../docs/agents/attachments.md)
