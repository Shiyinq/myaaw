# Remote WebUI Connection (Reverse Proxy, Tunnel, SSH, & Desktop)

> See also [WebUI Security](security.md), [Auth Reverse Proxy & nginx Guide](../auth-proxy-nginx.md), and [Desktop App](desktop.md).

This document describes how to connect a Myaaw dashboard (browser WebUI or Myaaw Desktop) to a control plane (`myaaw api`) running on another machine over a **reverse proxy**, **tunnel** (Tailscale, Cloudflare, ngrok), or **SSH**.

---

## 1. Summary

- The **control plane stays on loopback** (`127.0.0.1:16369`) — safe from direct exposure.
- Remote access goes through a **reverse proxy / tunnel** (nginx, Tailscale, Cloudflare, ngrok) or **SSH port-forward**.
- **Two browser topologies**:
  - **Same-origin `/api` proxy (recommended for persistent web sessions):** serve `myaaw webui` (`:6369`, which proxies `/api/*` to `myaaw api`) behind nginx or your tunnel on one origin. Because `myaaw_refresh` is an `HttpOnly`, `SameSite=Strict` cookie scoped to `Path=/api/`, same-origin proxying keeps refresh cookies working cleanly across reloads and API restarts without CORS configuration. See [Auth Reverse Proxy & nginx Guide](../auth-proxy-nginx.md).
  - **Direct cross-origin (Option A):** the browser fetches a remote control-plane URL directly from the **Server URL** picker on the login/settings page. This requires explicit `ALLOWED_ORIGINS` on `myaaw api` (never `*`, which disables `AllowCredentials`). Note that browsers block `SameSite=Strict` cookies on cross-site requests (different registrable domains), so for cross-site remote access prefer **Myaaw Desktop** or a same-origin `/api` reverse proxy.
- **Myaaw Desktop dynamic proxy:** routes every remote server through its local same-origin Go proxy (`/_webui/proxy/<scheme>/<host>/...`), requiring **no** `ALLOWED_ORIGINS` setup and isolating each remote server's `myaaw_refresh` cookie by `Path`.

---

## 2. Concept: "Server URL" (control-plane base URL)

A single `api_url` value is the control-plane address the browser calls.

| Mode | `api_url` |
| :--- | :--- |
| Local (all-in-one) | `http://localhost:16369` |
| Remote via Tailscale | `http://100.x.y.z:16369` |
| Remote via Cloudflare | `https://panel.example.com` |
| Remote via ngrok | `https://abc.ngrok-free.app` |
| Remote via SSH forward | `http://localhost:16369` (forwarded) |

The value is stored in the browser's `localStorage`, seeded from `~/.myaaw/webui/config.json`.

---

## 3. Topology & flow

```text
# Local or remote via same-origin /api proxy (recommended for web browsers)
browser → https://myaaw.example.com (nginx / tunnel)
        → myaaw webui (127.0.0.1:6369, proxies /api/* + rewrites Set-Cookie Path=/api/)
        → myaaw api (127.0.0.1:16369)

# Desktop app to remote server (zero CORS, per-host cookie Path isolation)
Myaaw Desktop WebView → http://127.0.0.1:36369/_webui/proxy/https/panel.example.com/...
                      → remote tunnel / nginx → myaaw api (127.0.0.1:16369)

# Direct cross-origin (Option A)
browser (laptop) → tunnel/SSH URL → control plane (server A, loopback)
```

- With the **same-origin `/api` proxy**, cookies stay first-party (`Path=/api/`, `SameSite=Strict`, `HttpOnly`), and no `ALLOWED_ORIGINS` override is needed. Put nginx/Cloudflare/ngrok/Tailscale in front of `:6369` (or `:16369`) following [Auth Reverse Proxy & nginx Guide](../auth-proxy-nginx.md), and configure `MYAAW_TRUSTED_PROXIES` on both `myaaw webui` and `myaaw api` if the proxy is not on loopback.
- With **Myaaw Desktop**, remote URLs are routed through `/_webui/proxy/<scheme>/<host>/...`. `webuiserver` rewrites `Set-Cookie` to `Path=/_webui/proxy/<scheme>/<host>/` and strips `Secure` on HTTP loopback, so multiple remote servers and a local server never share or overwrite each other's refresh cookies.
- With **direct cross-origin (Option A)**, the browser fetches `api_url` directly, so the control plane must allow the dashboard's origin via `ALLOWED_ORIGINS` (see §4.5).

---

## 4. Connection options & examples

### 4.1 Tailscale (private VPN, recommended for personal use)

1. Install Tailscale on the laptop and the server, join the same tailnet.
2. Note the server's IP/name, e.g. `100.64.1.10` or `myserver.ts.net`.
3. In the WebUI login, set Server URL to `http://100.64.1.10:16369`.

Safe without TLS (WireGuard encrypts the connection).

### 4.2 Cloudflare Tunnel

1. Run `cloudflared` on the server, pointing at `http://localhost:16369`.
2. You get `https://panel.example.com`.
3. In the WebUI login, set Server URL to `https://panel.example.com`.

Can add Cloudflare Access for an extra login layer.

### 4.3 ngrok

1. Run `ngrok http 16369` on the server.
2. You get `https://abc.ngrok-free.app`.
3. In the WebUI login, set Server URL to `https://abc.ngrok-free.app`.

Free URLs may change; good for testing.

### 4.4 SSH port-forward (zero code)

```bash
ssh -L 16369:localhost:16369 user@server
```

Then set Server URL to `http://localhost:16369` in the WebUI login (the default).

### 4.5 Allow the dashboard origin (CORS) & trusted proxies

When a browser dashboard fetches the control plane from a different origin (Option A), the control plane has to allow that origin explicitly. The default policy only accepts loopback origins (with `AllowCredentials: true`):

```bash
# on the machine running the control plane
myaaw api start --allowed-origins https://dash.example.com
# or, for more than one dashboard / tunnel
myaaw api start --allowed-origins https://dash.example.com,https://backup.example.com
```

- List the **dashboard's** origin, not the control plane's tunnel URL: the browser sends the origin of the page it runs on. `--allowed-origins` also works with `api restart`; `api run` reads `ALLOWED_ORIGINS` from its environment.
- **Why `ALLOWED_ORIGINS=*` disables credentials:** when `ALLOWED_ORIGINS` is `*` (or contains `*`), `myaaw api` forces `AllowCredentials: false` so arbitrary websites cannot read or trigger credentialed `/auth/refresh` requests. Always list explicit origins (or use the same-origin `/api` proxy) when you want persistent cookie-backed logins.
- **Same-site vs cross-site cookies:** `myaaw_refresh` uses `SameSite=Strict`, so a browser only attaches it on same-site requests (e.g. same origin via `/api` proxy, or same registrable site). For cross-site setups where the dashboard and API live on unrelated domains, use **Myaaw Desktop** (which proxies through its local loopback server) or place the WebUI and `/api` behind one reverse proxy.
- **Reverse proxies & client IP attribution:** if nginx, Cloudflare, ngrok, or Tailscale sits in front of `myaaw api` or `myaaw webui`, configure forwarding headers and `MYAAW_TRUSTED_PROXIES` (default `127.0.0.1/32,::1/128`) as described in [Auth Reverse Proxy & nginx Guide](../auth-proxy-nginx.md).

---

## 5. UX (login & settings)

- **Implemented**: the login page and the settings **Connection** card share a connection picker:
  - a dropdown of saved control-plane URLs (multiple tunnels are supported),
  - a **Local** entry when the binary is installed on this host (cannot be removed),
  - **Custom URL…** to add a tunnel (e.g. `https://abc.ngrok-free.app`),
  - a remove action for saved entries.
- On first run the picker is seeded from `~/.myaaw/webui/config.json` (`api_url`, written by `--connect` / `--api-url`) and from the installed binary. Later choices are stored in `localStorage`.
- **Implemented**: `/setup` reports whether the binary and control plane are available, and can install the binary on this host.
- **Public hosting**: run the dashboard with `MYAAW_WEBUI_PUBLIC=1` (or `--public`) when it is served to other people. `/setup` and its endpoints then answer `404`, and the login page hides both the default-credentials hint and the setup link; visitors only need the tunnel URL, username, and password. See [WebUI security](security.md).

---

## 6. Frontend behavior

- `webui/src/lib/apis/client.ts` resolves the request base dynamically (`getRequestBase()`): `/api` (same-origin proxy) for local WebUI, `/_webui/proxy/<scheme>/<host>` for remote URLs inside Myaaw Desktop, or the explicit remote `api_url` for Option A direct browser calls.
- Auth requests (`/auth/*`) send `credentials: 'include'` and `X-Myaaw-Client: web` (overwritten to `desktop` + `X-Myaaw-Device` by the desktop proxy).
- Access tokens live only in memory (`accessToken.svelte.ts`); only the saved Server URL list and UI preferences are stored in `localStorage`.

---

## 7. Backend behavior

- `myaaw api` binds `--host 127.0.0.1` by default.
- CORS defaults to loopback origins (`AllowCredentials: true`) and allows `Authorization`, `X-Myaaw-Client`, and `X-Myaaw-Device`. Explicit `ALLOWED_ORIGINS` enables `AllowCredentials: true`; `ALLOWED_ORIGINS=*` disables `AllowCredentials`.
- `MYAAW_TRUSTED_PROXIES` (default `127.0.0.1/32,::1/128`) controls which reverse proxies are trusted for `X-Forwarded-For`, `X-Real-IP`, and `X-Forwarded-Proto` in both `myaaw api` and `myaaw webui`.
- The control plane does **not** need built-in TLS — nginx, Cloudflare, ngrok, Tailscale, or SSH provides transport encryption.

---

## 8. Config schema

`~/.myaaw/webui/config.json`:

```json
{
  "port": "6369",
  "api_url": "http://localhost:16369",
  "version": "v2026.11.9",
  "public": true
}
```

`api_url` is the initial/default value. User changes are stored in browser `localStorage` (simpler, avoids writing the file on every change). `public` mirrors `MYAAW_WEBUI_PUBLIC=1` and is written by `myaaw webui install --public` / `start --public`.

---

## 9. End-to-end flow (remote example)

1. On server A: `myaaw api start --allowed-origins https://<dashboard-origin>` (loopback; the tunnel forwards to it) and `myaaw server --agent <name> start`.
2. On server A: run a tunnel (`tailscale`/`cloudflared`/`ngrok`).
3. On the laptop: install the WebUI (`webui-install.sh` or `myaaw webui install`).
4. Open the dashboard → choose "Connect to a remote control plane".
5. Enter the Server URL (tunnel URL) + username + password.
6. Log in → (if no agents yet) onboard through the frontend.

---

## 10. References

- [Auth Reverse Proxy & nginx Guide](../auth-proxy-nginx.md)
- [WebUI Security](security.md)
- [Desktop App](desktop.md)
- [`api` CLI command](../cli/api.md)
- [Control Plane API](../api/control-plane.md)
