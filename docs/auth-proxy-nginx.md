# Auth Reverse Proxy & nginx Guide

This guide explains how to put **nginx** (optionally behind **Cloudflare**, **ngrok**, or **Tailscale**) in front of Myaaw while preserving:

- Accurate client IP attribution in **Login & Security** (`created_ip`, `last_ip`), resistant to `X-Forwarded-For` / `X-Real-IP` spoofing.
- Correct `Secure` flag handling on the `HttpOnly` `myaaw_refresh` cookie.
- Unbuffered Server-Sent Events (SSE) for agent chat and terminal streaming.

## 1. Trust Model

Myaaw enforces a three-layer defense-in-depth boundary:

```text
Client ──▶ Edge / nginx (overwrites forwarding headers)
             ──▶ myaaw webui (:6369, normalizes against MYAAW_TRUSTED_PROXIES & rewrites Set-Cookie)
                   ──▶ myaaw api (:16369, re-validates against MYAAW_TRUSTED_PROXIES)
```

1. **Edge proxy (nginx)** resolves the real peer IP and **overwrites** `X-Real-IP`, `X-Forwarded-For`, and `X-Forwarded-Proto` before forwarding upstream.
2. **`webuiserver` (`myaaw webui`, default `:6369`)** checks `r.RemoteAddr` against `MYAAW_TRUSTED_PROXIES`:
   - If the caller is **untrusted**, `webuiserver` strips any client-supplied `X-Forwarded-For`, `X-Real-IP`, `X-Forwarded-Proto`, and `X-Myaaw-Device`, then replaces them with the real TCP IP and direct connection scheme (`http` or `https`).
   - If the caller is **trusted**, `webuiserver` resolves the rightmost untrusted IP in `X-Forwarded-For` (falling back to validated `X-Real-IP`), normalizes `X-Forwarded-Proto`, and rewrites `Set-Cookie` `Path` to `/api/` (stripping `Secure` only when the incoming connection to `webuiserver` is plain HTTP).
   - In non-desktop mode, `webuiserver` always strips `X-Myaaw-Device` so web clients cannot spoof desktop device names.
3. **Control Plane API (`myaaw api`, default `:16369`)** re-validates `r.RemoteAddr` against `MYAAW_TRUSTED_PROXIES` before recording login metadata and deciding whether to emit the `Secure` attribute on `myaaw_refresh`.

## 2. Configuring `MYAAW_TRUSTED_PROXIES`

Both `myaaw api` and `myaaw webui` read `MYAAW_TRUSTED_PROXIES`:

```bash
# Default (loopback only — sufficient when nginx and webuiserver run on the same host)
MYAAW_TRUSTED_PROXIES=127.0.0.1/32,::1/128
```

When nginx runs in a container or on a dedicated reverse-proxy host, add **only** that proxy's IP or private subnet:

```bash
# Example: local loopback + Docker bridge network
MYAAW_TRUSTED_PROXIES=127.0.0.1/32,::1/128,172.17.0.0/16

# Example: dedicated reverse proxy host
MYAAW_TRUSTED_PROXIES=127.0.0.1/32,::1/128,10.0.0.10/32
```

> [!CAUTION]
> - **Never** set `MYAAW_TRUSTED_PROXIES=0.0.0.0/0` or `::/0`. Doing so allows any remote caller to spoof `X-Forwarded-For` (bypassing per-IP login rate limits and corrupting audit logs) and `X-Forwarded-Proto`.
> - Keep `myaaw api` bound to loopback (`127.0.0.1:16369`, the default) when nginx is your ingress so external clients cannot bypass nginx.
> - Set the same `MYAAW_TRUSTED_PROXIES` value on both `myaaw api` and `myaaw webui` whenever nginx sits in front of `myaaw webui`.

## 3. Standard nginx Proxy Settings

Whether you proxy to the same-origin WebUI (`http://127.0.0.1:6369`, recommended) or directly to the Control Plane API (`http://127.0.0.1:16369`), include these directives inside `location /`:

- **Do not** strip `Cookie`, `Set-Cookie`, `User-Agent`, or `X-Myaaw-Client` (the backend enforces `X-Myaaw-Client` on `POST /auth/refresh` and `POST /auth/logout` for CSRF protection).
- Disable proxy buffering so SSE chat/terminal streams flush immediately.
- Use `proxy_set_header X-Forwarded-For $remote_addr;` after nginx's `ngx_http_realip_module` has resolved `$remote_addr`, rather than `$proxy_add_x_forwarded_for`, so client-spoofed values are dropped at the edge.

## 4. nginx Behind Cloudflare

Use `ngx_http_realip_module` to trust `CF-Connecting-IP` **only** from published Cloudflare IP ranges (keep ranges synced with `https://www.cloudflare.com/ips/`).

> [!IMPORTANT]
> **Cloudflare SSL/TLS encryption mode MUST be set to `Full` or `Full (Strict)`.**
> Under `Flexible` mode, Cloudflare connects to your nginx origin over plain HTTP, so `$scheme` is `http`. That causes nginx to send `X-Forwarded-Proto: http`, which prevents Myaaw from setting the `Secure` attribute on the `myaaw_refresh` cookie (in addition to leaving origin traffic unencrypted).

```nginx
server {
    listen 443 ssl http2;
    server_name myaaw.example.com;

    ssl_certificate     /etc/ssl/certs/myaaw-origin.pem;
    ssl_certificate_key /etc/ssl/private/myaaw-origin.key;

    # Trust CF-Connecting-IP ONLY from Cloudflare edge ranges.
    # Verify latest ranges at https://www.cloudflare.com/ips/
    set_real_ip_from 173.245.48.0/20;
    set_real_ip_from 103.21.244.0/22;
    set_real_ip_from 103.22.200.0/22;
    set_real_ip_from 103.31.4.0/22;
    set_real_ip_from 141.101.64.0/18;
    set_real_ip_from 108.162.192.0/18;
    set_real_ip_from 190.93.240.0/20;
    set_real_ip_from 188.114.96.0/20;
    set_real_ip_from 197.234.240.0/22;
    set_real_ip_from 198.41.128.0/17;
    set_real_ip_from 162.158.0.0/15;
    set_real_ip_from 104.16.0.0/13;
    set_real_ip_from 104.24.0.0/14;
    set_real_ip_from 172.64.0.0/13;
    set_real_ip_from 131.0.72.0/22;
    set_real_ip_from 2400:cb00::/32;
    set_real_ip_from 2606:4700::/32;
    set_real_ip_from 2803:f800::/32;
    set_real_ip_from 2405:b500::/32;
    set_real_ip_from 2405:8100::/32;
    set_real_ip_from 2a06:98c0::/29;
    set_real_ip_from 2c0f:f248::/32;

    real_ip_header CF-Connecting-IP;
    real_ip_recursive on;

    location / {
        # Point to 127.0.0.1:6369 (WebUI + /api proxy) or 127.0.0.1:16369 (API only).
        proxy_pass http://127.0.0.1:6369;
        proxy_http_version 1.1;

        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $remote_addr;
        # Requires Cloudflare SSL mode Full or Full (Strict) so $scheme is https.
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header User-Agent        $http_user_agent;
        proxy_set_header Connection        "";

        # Required for SSE chat and terminal streams.
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 1h;
    }
}
```

**Origin hardening tip:** Restrict firewall access on port `443` to Cloudflare IPs (or enable Cloudflare Authenticated Origin Pulls / Cloudflare Tunnel) so attackers cannot bypass Cloudflare and connect to nginx directly.

## 5. nginx Behind ngrok

When running the local `ngrok` agent (`ngrok http 127.0.0.1:8080`), ngrok terminates HTTPS at its edge and connects to your local nginx over loopback (`127.0.0.1` / `::1`) with `X-Forwarded-For` and `X-Forwarded-Proto: https`.

Bind nginx **strictly to loopback** (`127.0.0.1:8080`) so no external host can send forged `X-Forwarded-For` or `X-Forwarded-Proto` headers directly to nginx:

```nginx
server {
    # Loopback-only so only the local ngrok agent can connect.
    listen 127.0.0.1:8080;
    server_name _;

    set_real_ip_from 127.0.0.1;
    set_real_ip_from ::1;
    real_ip_header X-Forwarded-For;
    real_ip_recursive on;

    location / {
        proxy_pass http://127.0.0.1:6369;
        proxy_http_version 1.1;

        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $remote_addr;
        # ngrok terminates TLS on its public URL and forwards HTTP locally.
        # Only forward $http_x_forwarded_proto (or hardcode https) because this
        # server block listens exclusively on 127.0.0.1.
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header User-Agent        $http_user_agent;
        proxy_set_header Connection        "";

        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 1h;
    }
}
```

If you expose an HTTP-only ngrok tunnel (not recommended for production), set `proxy_set_header X-Forwarded-Proto $http_x_forwarded_proto;` instead of hardcoding `https`—again, only when nginx listens strictly on `127.0.0.1`.

## 6. nginx Behind Tailscale

### Option A: Direct Tailscale IP (`tailscale cert` + nginx on Tailscale interface)

Clients connect directly over WireGuard from their Tailscale IP (`100.64.0.0/10`), so `$remote_addr` is already the real client IP. No `real_ip` directives are needed:

```nginx
server {
    # Bind to your host's Tailscale IP (e.g. 100.64.0.10) rather than 0.0.0.0.
    listen 100.64.0.10:443 ssl http2;
    server_name myaaw-host.tailnet-name.ts.net;

    ssl_certificate     /var/lib/tailscale/certs/myaaw-host.tailnet-name.ts.net.crt;
    ssl_certificate_key /var/lib/tailscale/certs/myaaw-host.tailnet-name.ts.net.key;

    location / {
        proxy_pass http://127.0.0.1:6369;
        proxy_http_version 1.1;

        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header User-Agent        $http_user_agent;
        proxy_set_header Connection        "";

        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 1h;
    }
}
```

### Option B: `tailscale serve` in front of local nginx

When `tailscale serve` terminates TLS and proxies to a local nginx listener on `127.0.0.1:8080`, trust loopback for `X-Forwarded-For` and forward `X-Forwarded-Proto`:

```nginx
server {
    # MUST be loopback-only when using tailscale serve.
    listen 127.0.0.1:8080;
    server_name _;

    set_real_ip_from 127.0.0.1;
    set_real_ip_from ::1;
    real_ip_header X-Forwarded-For;
    real_ip_recursive on;

    location / {
        proxy_pass http://127.0.0.1:6369;
        proxy_http_version 1.1;

        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $remote_addr;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header User-Agent        $http_user_agent;
        proxy_set_header Connection        "";

        # Optional: see security caveat below before enabling Tailscale-User-* headers.
        # proxy_set_header Tailscale-User-Login $http_tailscale_user_login;
        # proxy_set_header Tailscale-User-Name  $http_tailscale_user_name;

        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 1h;
    }
}
```

> [!WARNING]
> **Security caveat for `Tailscale-User-*` headers:**
> Only forward `Tailscale-User-Login` and `Tailscale-User-Name` if you are genuinely terminating traffic through `tailscale serve` **and** nginx listens exclusively on `127.0.0.1` (unreachable directly from LAN, public internet, or other Tailscale peers). If any client can connect to nginx without going through `tailscale serve`, it can forge `Tailscale-User-*` headers arbitrarily. Do not forward these headers under Option A (direct Tailscale IP).

## 7. Cookies & CORS Security Notes

- **Same-origin via `webuiserver` (`:6369`) is recommended:** `myaaw_refresh` uses `SameSite=Strict`, `HttpOnly`, and host-only scope (`Path=/api/`). Serving WebUI and `/api/*` from the same origin avoids cross-origin cookie issues completely.
- **Direct API CORS (`ALLOWED_ORIGINS`):** If a browser client talks to a different origin, list explicit origins in `ALLOWED_ORIGINS`. Never pair `ALLOWED_ORIGINS=*` with credentialed requests (`myaaw api` disables `AllowCredentials` when `*` is configured to prevent cross-origin refresh-token theft).
- **Desktop multi-server isolation:** The Myaaw desktop app isolates cookies per remote server by rewriting `Set-Cookie` paths to `/_webui/proxy/<scheme>/<host>/` and stripping `Secure` only on its local HTTP loopback listener. Remote servers behind nginx should still emit `Secure` on HTTPS as normal.

## 8. Verification Checklist

1. **Test nginx syntax:**
   ```bash
   sudo nginx -t
   ```
2. **Verify `Set-Cookie` attributes on HTTPS login:**
   ```bash
   curl -i -X POST https://myaaw.example.com/api/auth/login \
     -H 'Content-Type: application/json' \
     -H 'X-Myaaw-Client: web' \
     -d '{"username":"admin","password":"your-password"}'
   ```
   Confirm the `Set-Cookie` header includes `myaaw_refresh=...; Path=/api/; ...; HttpOnly; Secure; SameSite=Strict` (and `Path=/` if hitting `:16369` directly).
3. **Verify spoofed `X-Forwarded-For` is ignored:**
   Send a request with `-H 'X-Forwarded-For: 1.2.3.4' -H 'X-Real-IP: 5.6.7.8' -H 'X-Myaaw-Device: FakeMac'` and check **Profile → Manage logins** (`/app/profile?logins=1`):
   - The recorded IP must be your real client IP (never `1.2.3.4` or `5.6.7.8`).
   - `device_name` must remain empty for web logins.
