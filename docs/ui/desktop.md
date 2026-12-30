# Myaaw Desktop Application

Myaaw Desktop is a native desktop application built with **Wails v3** (Go + OS WebView) that renders the exact same Svelte 5 interface as the Myaaw WebUI (`webui/`) without bundling Chromium or requiring Node.js at runtime.

It is designed for **Option A (client–server) deployments**: install Myaaw Desktop on your laptop and connect either to a local Myaaw control plane (`http://localhost:16369`) or to a remote control plane running on another server (VPS, Tailscale, Cloudflare Tunnel, ngrok, or SSH forward).

---

## Architecture

Myaaw Desktop and the Web/PWA dashboard share a single frontend build (`webui/build`, built with `@sveltejs/adapter-static`) and a single Go HTTP server package (`internal/webuiserver`):

```text
webui/build (static SPA + PWA)
       │
       ▼
internal/webuiserver (Go net/http)
  ├── Static assets & SPA fallback (index.html)
  ├── /api/* reverse proxy (SSE & PTY streaming with immediate flush)
  ├── /_webui/config runtime metadata
  ├── /_webui/proxy/<scheme>/<host>/... (desktop-only dynamic remote proxy)
  └── /setup/* host bootstrap endpoints (install & start local myaaw CLI)
       │
       ├──► myaaw webui (Web / PWA over HTTP :6369, Service Worker active)
       └──► Myaaw Desktop (Wails v3, loopback 127.0.0.1:36369, Service Worker disabled)
```

For the full list of Myaaw's `MEOW` (`6369`) default ports across WebUI, Control Plane, Agents, and Desktop, see [Default Ports](../api/ports.md).

Key design points:

- **Deterministic loopback origin (`http://127.0.0.1:36369`):** At startup, the desktop app binds a loopback-only HTTP server on port `36369` (falling back through `36370–36379` if busy, then an ephemeral port `127.0.0.1:0`). Keeping a fixed loopback origin preserves both the OS WebView's persistent cookie jar (`HttpOnly` `myaaw_refresh` cookies across macOS `WKWebView` `defaultDataStore`, Windows `WebView2` `%APPDATA%` user data directory, and Linux `WebKitGTK` persistent cookie storage) and `localStorage` (saved connections and UI preferences) across app restarts, while avoiding custom-scheme WebView limitations (such as macOS `WKURLSchemeHandler` dropping `POST`/`PUT` request bodies).
- **Zero-CORS remote connections & per-host cookie isolation:** When you connect to a remote control plane URL in Myaaw Desktop, requests are routed through the same-origin local Go proxy (`/_webui/proxy/<scheme>/<host>/...`). Because the outbound call is made by Go rather than the browser engine, you do **not** need to configure `ALLOWED_ORIGINS` on the remote control plane. Cross-origin requests from other browser tabs to `/_webui/proxy/...` are rejected with `403 Forbidden`. To prevent cookies from leaking across servers sharing `http://127.0.0.1:36369`, `internal/webuiserver` rewrites every upstream `Set-Cookie` header to be host-only (stripping `Domain`) with an isolated `Path`:
  - Local control plane (`/api/*`): rewritten to `Path=/api/`.
  - Remote control planes (`/_webui/proxy/<scheme>/<host>/...`): rewritten to `Path=/_webui/proxy/<scheme>/<host>/`.
  - Because the local desktop listener serves plain HTTP on loopback, `webuiserver` also strips the `Secure` cookie attribute on HTTP loopback responses so `WKWebView` / `WebView2` / `WebKitGTK` store and resend the refresh cookie when talking to HTTPS remote servers.
- **Desktop client & device identity headers:** On every proxied request, `desktop/main.go` passes the machine hostname (from `os.Hostname()`, with any trailing `.local` mDNS suffix and control characters stripped, capped at 64 characters) into `webuiserver.Options{Desktop: true, DeviceName: ...}`. `webuiserver` overwrites `X-Myaaw-Client: desktop` and `X-Myaaw-Device: <hostname>` before forwarding to the control plane, so desktop logins remain independent from web logins and show your computer name in **Profile → Manage logins** (`/app/profile?logins=1`).
- **Isolated Go module (`desktop/go.mod`):** Wails v3 and its platform GUI/CGO dependencies live in a separate submodule (`myaaw/desktop`), keeping the headless `myaaw` CLI binary free of GTK/WebKit/AppKit dependencies.
- **No Node.js runtime:** Neither Myaaw Desktop nor `myaaw webui` requires Node.js on the user's machine.

### Why a Loopback Port Instead of Zero-Port `wails://`?

Wails v3 supports zero-port asset loading (`wails://`) when the frontend communicates with Go exclusively through Wails IPC service bindings. Myaaw intentionally binds a local loopback-only HTTP server (`127.0.0.1:36369`) instead for four practical reasons:

1. **1:1 shared web codebase:** The desktop app embeds the exact same `webui/` build as the Web/PWA dashboard, which relies on standard HTTP `fetch()`, multipart file uploads, chunked SSE chat/event streams, PTY terminal streams, and HTTP `Range` (`206 Partial Content`) video previews.
2. **macOS `WKURLSchemeHandler` limitations:** Apple's `WKWebView` drops `POST`/`PUT` request bodies sent via `fetch()` to custom URL schemes (`wails://`) and treats custom schemes as opaque origins (`Origin: null`), which breaks standard REST and upload requests unless every API call is rewritten onto custom IPC bridges.
3. **Persistent storage & cookies:** Using a deterministic loopback port (`36369`, falling back to `36370–36379`) keeps the WebView origin stable so persistent `HttpOnly` refresh cookies (`myaaw_refresh`) and `localStorage` (saved connections and UI preferences) survive quit/relaunch and `myaaw api restart`.
4. **Loopback-only scope:** The listener binds strictly to `127.0.0.1` (unreachable from LAN/external interfaces), shuts down automatically when the app exits, and rejects cross-origin requests to `/_webui/proxy/...` with `403 Forbidden`.

---

## Installation

Download the installer for your operating system from the [GitHub Releases](https://github.com/Shiyinq/myaaw/releases) page. All release files are listed in `SHA256SUMS`.

### macOS (Apple Silicon — `arm64`)

1. Download **`Myaaw-<version>-darwin-arm64.dmg`**.
2. Open the `.dmg` and drag **`Myaaw.app`** into **Applications**.
3. Launch **Myaaw** from Applications or Spotlight.

> **First launch on unsigned builds (Gatekeeper):**
> If the release was not signed with an Apple Developer ID certificate, macOS flags browser-downloaded apps with quarantine on first launch:
> - **Via System Settings (macOS Sequoia 15+):** Try opening `Myaaw.app` once, click **Done**, then go to **System Settings → Privacy & Security** and click **Open Anyway**.
> - **Via Terminal:** Remove the download quarantine attribute once:
>   ```bash
>   xattr -cr /Applications/Myaaw.app
>   ```
> After the first launch, Myaaw opens normally.

### Windows (`x64`)

Two options are provided on each release:

- **Installer (recommended):** Download and run **`Myaaw-<version>-windows-amd64-setup.exe`**. Installs per-user into `%LOCALAPPDATA%\Programs\Myaaw` (no administrator privileges required), adds Start Menu and Desktop shortcuts, and registers a standard uninstaller.
- **Portable:** Download and run **`Myaaw-<version>-windows-amd64.exe`** directly from any folder.

**Requirements & Notes:**

- Uses the built-in **Microsoft Edge WebView2** runtime (pre-installed on Windows 11 and updated Windows 10).
- If Windows SmartScreen warns about an unrecognized publisher on unsigned builds, click **More info → Run anyway**.

### Linux (Ubuntu 22.04 / 24.04+ — `amd64`)

1. Download **`Myaaw-<version>-linux-amd64.deb`**.
2. Install with `apt` so runtime GTK and WebKitGTK libraries (`libgtk-3-0` / `libgtk-3-0t64`, `libwebkit2gtk-4.1-0`) are resolved automatically:
   ```bash
   sudo apt update
   sudo apt install ./Myaaw-<version>-linux-amd64.deb
   ```
3. Launch **Myaaw** from your application launcher or by running `myaaw-desktop`.

To uninstall:

```bash
sudo apt remove myaaw-desktop
```

---

## Connecting to a Control Plane

### Local Control Plane

- If `myaaw api` is already running locally on port `16369`, leave **Server URL** on `Local — localhost` and sign in.
- If this machine does not have the `myaaw` CLI binary installed yet (macOS / Linux), click **First run? Set up Myaaw** on the login page (`/setup`). Myaaw Desktop downloads the matching `myaaw` release binary, verifies `SHA256SUMS`, installs it to `~/.local/bin/myaaw`, and starts `myaaw api start --port 16369`.

### Remote Control Plane

To run Myaaw Desktop on your laptop while your agents run on a remote server:

1. Expose your remote control plane over Tailscale, Cloudflare Tunnel, ngrok, SSH port forwarding, or HTTPS (see [Remote Connection](remote-connection.md)).
2. In Myaaw Desktop's login screen (or **Settings → Connection**), add the remote URL (for example `https://myaaw.example.com`).
3. Sign in with your control-plane credentials. Closing Myaaw Desktop leaves all remote agents, channels, and scheduled jobs running untouched.

---

## Desktop-Specific Features

- **System Tray:** Minimizing or closing the window keeps quick access in the system tray (**Open Myaaw**, **Hide Window**, **Check for Updates...**, **Quit**).
- **Single Instance:** Launching Myaaw while it is already open focuses the existing window instead of spawning a duplicate instance.
- **Native macOS Chrome:** Uses a hidden titlebar with inset traffic-light controls integrated directly into the left navigation rail (`MiniRail` and `FocusRail`), plus native Edit/Window menus for standard clipboard shortcuts (`Cmd+C`, `Cmd+V`, `Cmd+X`, `Cmd+A`, `Cmd+Z`).
- **Service Worker Disabled in Desktop:** Embedded assets load directly from memory, so the PWA Service Worker is disabled inside the desktop WebView (while remaining active when you open the dashboard in a regular web browser).
- **In-App Updates:** Download and verify Myaaw Desktop and local `myaaw` CLI updates in the background without blocking the workspace (see [In-App Updates](#in-app-updates) below).

---

## In-App Updates

Myaaw Desktop can check GitHub Releases for both **Myaaw Desktop** and the local **`myaaw` CLI & services** (`myaaw upgrade`) directly inside the app:

- **Manual check:** Open **Myaaw → Check for Updates...** (macOS), **Help → Check for Updates...** (Windows/Linux), or **Check for Updates...** from the System Tray menu.
- **Optional automatic update checks:** Enable **Automatically check for updates** in **Settings → Updates** or inside the **About Myaaw** dialog (desktop-only across macOS, Windows, and Linux; disabled by default). When enabled, Myaaw checks quietly on startup and every 6 hours, shows a one-time toast per release, and surfaces an **Update available** indicator with a direct **Download** button — it never downloads automatically without your click.
- **Background download & adaptive progress indicator:** Once an update starts, you can close the **About Myaaw** dialog at any time and continue chatting or navigating normally:
  - **MiniRail active (or collapsed `56px` sidebar / Focus Mode):** Shows a circular progress ring with a hover/click detail popover in the rail.
  - **MiniRail inactive (expanded sidebar):** Shows a compact progress card directly above the **Profile** menu.
- **Two-step "Restart to Update" & quit / force-quit recovery:** Desktop installers are verified against `SHA256SUMS` and staged in the OS cache directory (`myaaw-desktop/pending-update/`). Myaaw never restarts unexpectedly while you are working:
  - Click **Restart to Update** in the indicator or **About Myaaw** whenever you are ready to swap and relaunch.
  - **Normal quit while ready:** On macOS and Windows, quitting normally applies the staged update in the background without relaunching so your next launch opens the new version immediately (on Linux, applying is deferred to next startup to avoid an unexpected Polkit password prompt during quit).
  - **Force-quit / crash recovery:** If the app is force-quit (`kill -9`, crash, or reboot) while an update is staged, Myaaw re-verifies the staged SHA-256 checksum on next launch, installs the update, and relaunches into the new version (guarded by a single-attempt anti-loop counter).
- **Quit confirmation guard:** Attempting to quit (`Cmd+Q`, app menu Quit, System Tray Quit, Dock Quit, or closing the window on Windows/Linux) while a download or installation is actively running shows a native confirmation warning (**Keep Updating** vs **Quit Anyway**, which cancels the download cleanly). On macOS, clicking the red window close button still hides the window while keeping the background download alive.

---

## Building from Source

### Prerequisites

- **Go 1.26+**
- **Node.js 22+** (build time only, to compile `webui/build`)
- **Platform build tools:**
  - **macOS:** Xcode Command Line Tools (`xcode-select --install`)
  - **Linux (Ubuntu):** `sudo apt install gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev libx11-dev`
  - **Windows:** Standard Go toolchain (optional: `makensis` for building the NSIS setup installer)

### Commands

```bash
# Build static WebUI + sync into desktop/assets + package for current OS
make desktop-build

# Build and launch immediately
make desktop-run

# macOS: build Myaaw.app and create distributable .dmg
make desktop-dmg
```

Platform packaging scripts can also be invoked directly after `make webui-build desktop-sync`:

- **macOS:** `bash desktop/scripts/package-macos.sh [--dmg]` → `bin/Myaaw.app` and `bin/Myaaw-<version>-darwin-<arch>.dmg`
- **Linux:** `bash desktop/scripts/package-linux.sh` → `bin/Myaaw-<version>-linux-amd64.deb`
- **Windows:** `pwsh -File desktop/scripts/package-windows.ps1` → `bin/Myaaw-<version>-windows-amd64.exe` and `bin/Myaaw-<version>-windows-amd64-setup.exe`

---

## Troubleshooting

- **macOS says "Myaaw is damaged and can't be opened":**
  Run `xattr -cr /Applications/Myaaw.app` once. Official builds from `package-macos.sh` are ad-hoc signed to prevent this on Apple Silicon.
- **Blank window or GPU glitches on Linux (NVIDIA / Wayland):**
  Launch with WebKitGTK DMABUF rendering disabled:
  ```bash
  WEBKIT_DISABLE_DMABUF_RENDERER=1 myaaw-desktop
  ```
- **Local port `36369` is already in use:**
  Myaaw Desktop automatically tries ports `36369` through `36379` on `127.0.0.1` (and falls back to an ephemeral port if all are occupied). Note that switching to a different fallback port changes the loopback origin, so cookies (`myaaw_refresh`) and `localStorage` from port `36369` will not be sent for that session and you will be prompted to sign in on the new port.
- **WebUI browser version:**
  The browser/PWA version remains fully supported via `myaaw webui start` (or `myaaw webui run --dir webui/build --port 6369` during local development) and requires no Node.js runtime.
