# Default Ports (`MEOW` — T9 `6369`)

All Myaaw services share a single, collision-free port family defined in [internal/ports/ports.go](../../internal/ports/ports.go).

The numbering uses the **T9 telephone keypad** spelling of **`MEOW`** (`6=M`, `3=E`, `6=O`, `9=W` → `6369`) as a consistent suffix, with a leading digit indicating each service layer:

```text
  1          2 (ABC)     3 (DEF)
  4 (GHI)    5 (JKL)     6 (MNO)
  7 (PQRS)   8 (TUV)     9 (WXYZ)
```

## Port Allocation Table

| Service | Default Port | T9 Meaning | Bind Default | Notes |
| :--- | :--- | :--- | :--- | :--- |
| **WebUI (`myaaw webui`)** | `6369` | **`MEOW`** (`6=M, 3=E, 6=O, 9=W`) | `127.0.0.1` | Static PWA served by Go (`internal/webuiserver`). |
| **Control Plane API (`myaaw api`)** | `16369` | **`1-MEOW`** (core gateway #1) | `127.0.0.1` | Unified multi-agent API for Web, Desktop, and Mobile clients. |
| **Agent Servers (`myaaw server`)** | `26369`+ | **`A-MEOW`** (`2=A` for Agent) | `127.0.0.1` | Auto-assigned sequentially (`26369`, `26370`, `26371`, ...) by `agentdir.SuggestedPort`. |
| **Desktop (`Myaaw.app`)** | `36369` | **`D-MEOW`** (`3=D` for Desktop) | `127.0.0.1` | Loopback origin for Wails v3; falls back through `36370–36379` (then `:0`) if occupied. |
| **WebUI Dev (`vite dev`)** | `5173` | Vite standard (`V-I-T-E`) | `localhost` | Development server only; proxies `/api` to `http://localhost:16369`. |

## Why These Ports?

- **Memorable and brand-specific:** Every Myaaw production port ends in `6369` (`MEOW`), and the browser dashboard lives directly on `http://127.0.0.1:6369`.
- **Conflict-free for developers:** Avoids crowded default ports (`3000`, `5000`, `8000`, `8080`, `9000`) commonly taken by other local apps, proxies, or Docker services.
- **Below OS ephemeral ranges:** All default ports stay in the non-privileged user range (`1024–49151`), below the standard macOS/Windows ephemeral port range (`49152–65535`).
- **Loopback-only by default:** Every listener binds to `127.0.0.1` unless explicitly exposed (for example `--host 0.0.0.0` or a tunnel).

## Overriding Defaults

Every service port can still be overridden explicitly:

- **Control Plane API:** `myaaw api start --port <port>` (or `myaaw api --port <port>`)
- **WebUI:** `myaaw webui start --port <port> --api-url http://localhost:<api-port>` (stored in `~/.myaaw/webui/config.json`)
- **Per-agent server:** `PORT=<port>` in `~/.myaaw/agents/<name>/.env` (or `--port` during `myaaw onboard`)
- **Vite dev proxy target:** `MYAAW_API_BASE_URL=http://localhost:<api-port> npm --prefix webui run dev`

## Existing Installations (Backward Compatibility)

Upgrading Myaaw does **not** move existing services unexpectedly:

- Existing agents keep whatever `PORT` is already written in `~/.myaaw/agents/<name>/.env` (for example `8080`). Only newly created agents default to `26369`+.
- Existing WebUI installs keep their saved `port` and `api_url` in `~/.myaaw/webui/config.json` until updated via CLI flags or reinstalled.
- If you have an existing tunnel or reverse proxy pointing at an older Control Plane port (such as `9000`), pass `--port 9000` to `myaaw api start`, or update the upstream target to `16369`.
