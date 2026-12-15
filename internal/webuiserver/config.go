package webuiserver

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"myaaw/internal/ports"
)

var (
	DefaultAPIBaseURL = ports.ControlPlaneURL
)

const (
	DefaultReleaseAPIURL  = "https://api.github.com/repos/Shiyinq/myaaw/releases/latest"
	DefaultTrustedProxies = "127.0.0.1/32,::1/128"
	MaxDeviceNameLength   = 64
)

// Options configures the shared WebUI HTTP handler used by both `myaaw webui`
// (Web/PWA mode) and the Wails v3 desktop application.
type Options struct {
	// Assets is the root filesystem of the built static SvelteKit SPA (must
	// contain index.html).
	Assets fs.FS

	// APIBaseURL is the upstream control plane URL used by the `/api/*`
	// same-origin proxy. Defaults to MYAAW_API_BASE_URL or http://localhost:16369.
	APIBaseURL string

	// PublicMode disables `/setup` and `/setup/*` (returning 404) and hides
	// host-management hints on the login page. When nil, resolved from
	// MYAAW_WEBUI_PUBLIC or ~/.myaaw/webui/config.json.
	PublicMode *bool

	// WebUIVersion overrides the bundle version reported by `/_webui/config`.
	// When empty, resolved from MYAAW_WEBUI_VERSION or ~/.myaaw/webui/config.json.
	WebUIVersion string

	// Desktop indicates the UI is running inside the native Wails desktop app.
	Desktop bool

	// DeviceName is the desktop machine name forwarded as `X-Myaaw-Device` when
	// Desktop is true. Ignored (and incoming `X-Myaaw-Device` stripped) when
	// Desktop is false.
	DeviceName string

	// TrustedProxies is a comma-separated list of IP addresses or CIDR ranges
	// trusted to supply `X-Forwarded-For`, `X-Real-IP`, and `X-Forwarded-Proto`.
	// When empty, resolved from `MYAAW_TRUSTED_PROXIES`, defaulting to loopback
	// (`127.0.0.1/32,::1/128`).
	TrustedProxies string

	// EnableDynamicRemoteProxy enables `/_webui/proxy/<scheme>/<host>/...` so
	// the desktop WebView can connect to any remote control plane without CORS
	// issues. Must remain false for public web hosting.
	EnableDynamicRemoteProxy bool

	// ConfigPath overrides ~/.myaaw/webui/config.json (mainly for tests).
	ConfigPath string

	// BinaryPath overrides the installed `myaaw` CLI binary path checked by
	// `/setup` and `/_webui/config` (mainly for tests).
	BinaryPath string

	// ReleaseAPIURL overrides the GitHub latest release API URL (mainly for tests).
	ReleaseAPIURL string

	// HTTPClient overrides the HTTP client used for control-plane health checks
	// and GitHub release downloads (mainly for tests).
	HTTPClient *http.Client

	// StartControlPlane overrides spawning `myaaw api start --port <port>`
	// after `/setup/install` (mainly for tests).
	StartControlPlane func(binaryPath, apiURL string) error
}

// RuntimeConfig is returned by `GET /_webui/config` to replace SvelteKit's
// server-side `+layout.server.ts` load data.
type RuntimeConfig struct {
	APIURL          string `json:"apiUrl"`
	BinaryInstalled bool   `json:"binaryInstalled"`
	PublicMode      bool   `json:"publicMode"`
	WebUIVersion    string `json:"webuiVersion,omitempty"`
	Desktop         bool   `json:"desktop"`
}

type storedWebUIConfig struct {
	APIURL  string `json:"api_url"`
	Version string `json:"version"`
	Public  bool   `json:"public"`
}

func defaultWebUIConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".myaaw", "webui", "config.json")
}

func readStoredWebUIConfig(path string) *storedWebUIConfig {
	if path == "" {
		path = defaultWebUIConfigPath()
	}
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	// Strip UTF-8 BOM if written by PowerShell.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var cfg storedWebUIConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil
	}
	return &cfg
}

// DefaultBinaryPath returns the standard install path for the `myaaw` binary.
func DefaultBinaryPath() string {
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			if home, err := os.UserHomeDir(); err == nil {
				base = filepath.Join(home, "AppData", "Local")
			}
		}
		return filepath.Join(base, "Programs", "myaaw", "myaaw.exe")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".local", "bin", "myaaw")
	}
	return filepath.Join(home, ".local", "bin", "myaaw")
}

func (o Options) resolveAPIBaseURL() string {
	if u := strings.TrimSpace(o.APIBaseURL); u != "" {
		return strings.TrimRight(u, "/")
	}
	if u := strings.TrimSpace(os.Getenv("MYAAW_API_BASE_URL")); u != "" {
		return strings.TrimRight(u, "/")
	}
	return DefaultAPIBaseURL
}

func (o Options) resolvePublicMode() bool {
	if o.PublicMode != nil {
		return *o.PublicMode
	}
	if val := strings.TrimSpace(strings.ToLower(os.Getenv("MYAAW_WEBUI_PUBLIC"))); val != "" {
		return val == "1" || val == "true" || val == "yes"
	}
	if stored := readStoredWebUIConfig(o.ConfigPath); stored != nil {
		return stored.Public
	}
	return false
}

func (o Options) resolveConfigAPIURL() string {
	if stored := readStoredWebUIConfig(o.ConfigPath); stored != nil {
		return strings.TrimSpace(stored.APIURL)
	}
	return ""
}

func (o Options) resolveWebUIVersion() string {
	if v := strings.TrimSpace(o.WebUIVersion); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("MYAAW_WEBUI_VERSION")); v != "" {
		return v
	}
	if stored := readStoredWebUIConfig(o.ConfigPath); stored != nil {
		v := strings.TrimSpace(stored.Version)
		if v != "" && v != "latest" {
			return v
		}
	}
	return ""
}

func (o Options) resolveBinaryPath() string {
	if p := strings.TrimSpace(o.BinaryPath); p != "" {
		return p
	}
	return DefaultBinaryPath()
}

func (o Options) isBinaryInstalled() bool {
	p := o.resolveBinaryPath()
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func (o Options) runtimeConfig() RuntimeConfig {
	return RuntimeConfig{
		APIURL:          o.resolveConfigAPIURL(),
		BinaryInstalled: o.isBinaryInstalled(),
		PublicMode:      o.resolvePublicMode(),
		WebUIVersion:    o.resolveWebUIVersion(),
		Desktop:         o.Desktop,
	}
}

// SanitizeDeviceName strips control characters, trims surrounding whitespace,
// and caps the result to MaxDeviceNameLength runes.
func SanitizeDeviceName(raw string) string {
	if raw == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" {
		return ""
	}
	runes := []rune(cleaned)
	if len(runes) > MaxDeviceNameLength {
		return strings.TrimSpace(string(runes[:MaxDeviceNameLength]))
	}
	return cleaned
}

func (o Options) resolveDeviceName() string {
	if !o.Desktop {
		return ""
	}
	return SanitizeDeviceName(o.DeviceName)
}

func (o Options) resolveTrustedProxies() []netip.Prefix {
	raw := strings.TrimSpace(o.TrustedProxies)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MYAAW_TRUSTED_PROXIES"))
	}
	if raw == "" {
		raw = DefaultTrustedProxies
	}
	return parseTrustedProxies(raw)
}

func parseTrustedProxies(raw string) []netip.Prefix {
	parts := strings.Split(raw, ",")
	prefixes := make([]netip.Prefix, 0, len(parts))
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		if strings.Contains(token, "/") {
			p, err := netip.ParsePrefix(token)
			if err != nil {
				continue
			}
			prefixes = append(prefixes, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(token)
		if err != nil {
			continue
		}
		addr = addr.Unmap().WithZone("")
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return prefixes
}
