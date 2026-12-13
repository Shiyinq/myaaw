# WebUI Security (Distribution, Loopback, & Remote Access)

> See also [Remote Connection](remote-connection.md) and [Auth Reverse Proxy & nginx Guide](../auth-proxy-nginx.md).

This document describes the security model for the Myaaw WebUI dashboard, desktop app, loopback binding, persistent login sessions, and remote access (reverse proxy, tunnel, or SSH).

---

## 1. Threat model

What we protect:

1. **Control-plane credentials** (username/password) and the **bearer token** — must not be sniffed or stolen.
2. **The binary host** (server A) — no unauthorized person should get a shell or file access.
3. **Agent data** (`~/.myaaw/agents/<agent>`: chats, files, config, backups) — must not leak to outsiders.

Primary threats:

- Network-path sniffing (public Wi-Fi, LAN, ISP).
- Default-credential attacks (internet bot scanners).
- CSRF / phishing via malicious web pages.
- SSRF through any feature that accepts arbitrary URLs.

---

## 2. Core principles

| Principle | Implementation |
| :--- | :--- |
| **Loopback by default** | `myaaw api` listens on `127.0.0.1:16369`; the WebUI listens on `127.0.0.1:6369`. No `0.0.0.0` unless explicitly requested. |
| **Remote through a safe door** | Only the tunnel/SSH entry point is exposed; the control plane stays on loopback. |
| **Strong, unique password** | Change the default before connecting remotely. |
| **Encrypted transport** | HTTPS (ngrok/Cloudflare) or a VPN (Tailscale WireGuard). |
| **Least privilege** | `--terminal` is off by default. |

---

## 3. Credentials & login

- The control plane seeds default credentials `myaaw` / `myaawadmin` (`role: "admin"`) in `~/.myaaw/controlplane/controlplane.db` (bcrypt) — see `internal/services/controlplane/service/auth.go`.
- **Forced password change on first login**: `/auth/login` and `/auth/me` return `must_change_password: true` until the seeded password is changed. The dashboard routes the user to `/app/profile` until it is updated, and the backend withholds persistent refresh cookies while `must_change_password` is `true` (rejecting `POST /auth/refresh`).
- **Brute-force & enumeration protection**: `POST /auth/login` runs a dummy bcrypt check when the username does not match (timing-safe) and enforces bounded per-IP (`15`/min) and global (`60`/min) rate limits (`429` + `Retry-After`).
- **Password change revocation**: `POST /auth/change-password` updates the bcrypt hash and revokes every active login and refresh token in a single SQLite transaction, clears all in-memory access tokens after commit, and expires the caller's refresh cookie.
- The password is sent via `POST /auth/login`; ensure the path is encrypted (see §4).

---

## 4. Transport (HTTP vs HTTPS vs VPN)

| Path | Status | Notes |
| :--- | :--- | :--- |
| Loopback (`http://localhost:16369`) | Safe | Never leaves the machine; plain `http` is acceptable here |
| Tailscale (`http://100.x.y.z:16369`) | Safe | Encrypted by WireGuard; `http` on top is acceptable |
| Cloudflare/ngrok (`https://...`) | Safe | Must be `https` |
| `http://` to a public/LAN host | **Unsafe** | Token and password travel in plaintext and can be sniffed |

**Rule**: never expose a plain-HTTP control plane to an untrusted network.

---

## 5. Token, refresh cookie & session security

- **In-memory access token only (no `localStorage`)**:
  - `POST /auth/login` and `POST /auth/refresh` issue a random 32-byte (hex) opaque access token with a **15-minute** TTL (`MYAAW_AUTH_ACCESS_TTL`).
  - The WebUI keeps the access token strictly in JavaScript memory (`webui/src/lib/stores/accessToken.svelte.ts`). It is **never** written to `localStorage` or `sessionStorage`, and any legacy auth/token keys in `localStorage` are purged on boot and clear.
  - Access tokens are sent exclusively via the `Authorization: Bearer <token>` header.
- **Persistent `HttpOnly` refresh cookie (`myaaw_refresh`)**:
  - For `web` and `desktop` logins (once the default password has been changed), the control plane sets an `HttpOnly`, `SameSite=Strict`, host-only cookie (`myaaw_refresh`) backed by SHA-256 token hashes in SQLite (`auth_refresh_tokens`). Raw refresh tokens are never readable by JavaScript, stored in SQLite, or written to logs.
  - Lifetimes: **30-day sliding** expiry (`MYAAW_AUTH_REFRESH_TTL`), clamped to a **90-day absolute** cap (`MYAAW_AUTH_REFRESH_ABSOLUTE_TTL`). Every `POST /auth/refresh` rotates the token atomically (`BEGIN IMMEDIATE`).
  - **Reuse detection & grace window**: replaying a rotated token within **10 seconds** returns `401` (`code: "refresh_in_progress"`) without revoking the login; replaying it after 10 seconds revokes the entire login (`revoked_reason: "reuse"`), evicts its access tokens immediately, and clears the cookie.
  - **CSRF defense-in-depth**: `POST /auth/refresh` and cookie-bearing `POST /auth/logout` require the custom header `X-Myaaw-Client: web` or `desktop` (`403` otherwise), complementing `SameSite=Strict`.
- **Multi-tab sync, boot gate & restart resilience**:
  - On page load, `+layout.svelte` holds protected routes behind `<SplashScreen />` (`authStatus.ready`) until `authStore.bootstrapSession()` exchanges the `HttpOnly` refresh cookie for a fresh in-memory access token.
  - Only HTTP `401` clears auth state and redirects to `/login`. Transient `502`/`503` or network errors (for example, while `myaaw api restart` is in progress) show a reconnecting/retry screen with automatic backoff instead of logging the user out.
  - Across multiple tabs of the same origin/API base (`webui/src/lib/apis/client.ts`), `refreshAccessToken()` uses a per-tab single-flight promise, `navigator.locks.request('myaaw-auth-refresh', ...)` to serialize rotation, and `BroadcastChannel('myaaw-auth')` to share rotated access tokens and propagate logouts. A proactive timer refreshes ~60 seconds before expiry (with `visibilitychange` catch-up), and both `request()` and SSE streams (`webui/src/lib/utils/sse.ts`) automatically refresh and retry once on `401`.
- **No bearer tokens in URLs (`?token=` removed)**:
  - The control plane no longer accepts `?token=` query parameters in `RequireAuth`.
  - Browser media elements (`<img>`, `<video>`, `<audio>`) use short-lived HMAC-SHA256 signed URLs (`POST /agents/:name/fs/sign` → `GET /agents/:name/fs/raw?exp=...&sig=...` and `POST /groups/:id/uploads/sign` → `GET /groups/:id/uploads/:msgId/:file?exp=...&sig=...`; default 10-minute `MEDIA_URL_TTL`).
  - File and backup downloads (`backup.ts`, `groups.ts`, `files.ts`) fetch with `Authorization: Bearer <token>` and trigger a client-side Blob download so credentials never appear in browser history, `Referer` headers, or proxy logs.
- **Manage logins modal on `/app/profile`**:
  - Opened from the **Manage logins** button on **Profile** (`/app/profile`, also deep-linkable via `/app/profile?logins=1` and the Command Palette `Cmd+K`), the responsive `ManageLoginsDialog` opens as a centered modal on desktop and a full-screen view on mobile (`< sm`), lazily loading **Active** logins and **Login History** (cursor-paginated, 20 entries per page).
  - Each entry displays client type (`Web`, `Desktop`, `API`), desktop device name (if desktop), parsed `Browser · OS`, client IP (mapped to `Local` / `Lokal` for loopback), `"This device"` badge, and last-seen timestamp — never raw tokens, hashes, or raw `User-Agent` strings.
  - Users can revoke any individual login (`DELETE /auth/logins/:id`, immediately evicting its in-memory access tokens and closing active group SSE streams) or sign out of all devices (`POST /auth/logout-all`).
- **Direct cross-origin consequence**: when using Option A (browser fetching a remote control plane directly instead of through a same-origin `/api` proxy), ensure the path is encrypted (HTTPS/Tailscale) and never enter an untrusted Server URL (which enables credential phishing).

---

## 6. CORS & reverse proxy trust

- **Same-origin `/api` proxy (recommended for web)**: serving the dashboard and `/api/*` from the same origin (`myaaw webui` on `:6369`, optionally behind nginx) avoids cross-origin CORS and third-party cookie restrictions altogether. `webuiserver` rewrites `Set-Cookie` `Path` to `/api/` and preserves `Secure` whenever the incoming connection is HTTPS (direct TLS or trusted `X-Forwarded-Proto: https`).
- **Cross-origin direct connections (`ALLOWED_ORIGINS`)**:
  - Default: loopback origins (`localhost`, `127.0.0.1`, `::1`) are allowed with `AllowCredentials: true`, and `AllowHeaders` includes `Authorization`, `X-Myaaw-Client`, and `X-Myaaw-Device`.
  - Any non-loopback dashboard origin must be listed explicitly in `ALLOWED_ORIGINS` (for daemons: `myaaw api start --allowed-origins https://panel.example.com`).
  - **`ALLOWED_ORIGINS=*` disables credentials**: when `*` is configured, `myaaw api` sets `AllowCredentials: false` so arbitrary websites cannot make credentialed `/auth/refresh` requests. Never use `*` when you need persistent cookie-backed logins.
  - Native desktop clients route remote requests through their local same-origin Go proxy (`/_webui/proxy/<scheme>/<host>/...`), so they do not require `ALLOWED_ORIGINS` configuration.
- **Trusted proxies (`MYAAW_TRUSTED_PROXIES`)**: both `myaaw api` and `myaaw webui` default to trusting only loopback (`127.0.0.1/32,::1/128`) for `X-Forwarded-For`, `X-Real-IP`, and `X-Forwarded-Proto`. Forwarded headers from untrusted peers are stripped/ignored to prevent IP spoofing and rate-limit bypass. See [Auth Reverse Proxy & nginx Guide](../auth-proxy-nginx.md).

---

## 7. Terminal (`--terminal`)

- `--terminal` opens a real PTY shell on the control-plane host (`myaaw api`).
- In remote mode this is a **remote shell**. A leaked token means code execution on the server.
- Policy: **off by default**; only enable it for trusted hosts, behind a tunnel/VPN, with a strong password.

---

## 8. Setup / binary-install endpoints (frontend-first)

- Endpoints such as `POST /setup/install` (used to download and install the binary) carry risk:
  - **CSRF**: a malicious web page could POST to `http://localhost:6369/setup/install`.
  - **SSRF / phishing**: if the target URL can be set freely.
- Mitigations:
  - Bind the WebUI to `127.0.0.1`.
  - Require a one-time token/confirmation (rendered by the setup page and sent back).
  - Disable the endpoint once the binary is installed.
  - Validate the download URL: `https://` to allowed hosts (GitHub releases) only, and verify the checksum.
- **Implemented**: the install endpoint rejects cross-origin requests (`Origin`), requires a one-time token issued by the setup page (10-minute TTL, consumed on success), refuses to run once the binary is installed, and verifies the release `SHA256SUMS` when present.

---

## 9. Public (FE-only) hosting

When the dashboard is the only thing you publish — the frontend on a small VPS, the binary on another machine — run it with:

```bash
MYAAW_WEBUI_PUBLIC=1 node build/index.js
# or: webui-install.sh --public
# or: myaaw webui start --public   (persisted in ~/.myaaw/webui/config.json)
```

An explicit `MYAAW_WEBUI_PUBLIC` wins; when it is unset, the dashboard falls back to `"public": true` in `~/.myaaw/webui/config.json`, so a later manual `node build/index.js` stays in public mode. `MYAAW_WEBUI_PUBLIC=0` turns the mode off.

This mode removes every host-management surface, so a visitor cannot install or inspect anything on the machine that serves the dashboard:

| Surface | Default | With `MYAAW_WEBUI_PUBLIC=1` |
| :--- | :--- | :--- |
| `/setup` (install the binary on this host) | available | **404**, and the same for `/setup/status` and `/setup/install` |
| "Default credentials come from `~/.myaaw/controlplane/controlplane.db`." | shown | hidden |
| "First run? Set up Myaaw" link | shown | hidden |

The block runs in `webui/src/hooks.server.ts` before any route is resolved, so nothing under `/setup` can be reached and the 404 does not reveal that the page ever existed.

What it does **not** do:

- It does not change the bind address: `HOST` stays `127.0.0.1`. Exposure is still the tunnel's job (§11).
- It does not protect the control plane. Visitors still reach it through the WebUI's `/api` proxy (or directly, Option A), so change the default password (§3) and keep `ALLOWED_ORIGINS` tight (§6).

Typical layout: the dashboard and the control plane each sit behind their own tunnel. Visitors open the dashboard URL, paste the control-plane tunnel URL into the **Server URL** field on the login page, and sign in.

---

## 10. Downloads & verification

- Binaries and WebUI artifacts are downloaded from GitHub Releases (HTTPS).
- Verify the checksum (`*.sha256`) when available.
- Write files via temp + rename (atomic); keep the previous version for rollback.
- Do not trust redirects to other hosts.

---

## 11. Tunnel vs SSH

| Aspect | SSH port-forward | Tailscale | Cloudflare/ngrok |
| :--- | :--- | :--- | :--- |
| Encryption | SSH | WireGuard | TLS |
| Who can reach it | Only SSH owners | Only tailnet devices | Public (restrictable) |
| Setup | Zero code, manual | App on both sides | Account + config |
| Good for | Yourself, ad hoc | Private, permanent | Sharing / many users |

---

## 12. Security checklist

- [x] `myaaw api` defaults to loopback (`--host 127.0.0.1`).
- [x] The WebUI binds `127.0.0.1`.
- [x] Forced password change on first login (and no persistent refresh cookie until changed).
- [x] Access tokens kept in memory only; refresh tokens stored as SHA-256 hashes with `HttpOnly` `SameSite=Strict` cookie rotation and reuse detection.
- [x] Zero `?token=` query-parameter bearer authentication; media uses short-lived HMAC signed URLs and downloads use `Authorization` header fetches.
- [x] Bounded per-IP + global login rate limiting and `MYAAW_TRUSTED_PROXIES` enforcement in both `myaaw api` and `myaaw webui`.
- [x] Production CORS is restricted (`ALLOWED_ORIGINS=*` disables `AllowCredentials`).
- [x] Setup endpoints are CSRF-protected and URL-validated.
- [x] Public hosting disables `/setup` and the login host hints (`MYAAW_WEBUI_PUBLIC=1`).
- [x] Downloads use HTTPS + checksums.
- [x] `--terminal` defaults off and its risk is documented.
- [x] This document is linked from the README.
