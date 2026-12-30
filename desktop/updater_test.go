package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func mockHTTPResponse(status int, body []byte, headers map[string]string) *http.Response {
	h := make(http.Header)
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode:    status,
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:        h,
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}

// sseRecorder implements http.ResponseWriter and http.Flusher in memory so SSE
// streaming tests do not require opening loopback TCP sockets.
type sseRecorder struct {
	mu      sync.Mutex
	headers http.Header
	code    int
	buf     bytes.Buffer
	events  chan desktopUpdateStatus
}

func newSSERecorder() *sseRecorder {
	return &sseRecorder{
		headers: make(http.Header),
		events:  make(chan desktopUpdateStatus, 64),
	}
}

func (r *sseRecorder) Header() http.Header { return r.headers }

func (r *sseRecorder) WriteHeader(statusCode int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.code = statusCode
}

func (r *sseRecorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, err := r.buf.Write(p)
	for {
		data := r.buf.Bytes()
		idx := bytes.Index(data, []byte("\n\n"))
		if idx < 0 {
			break
		}
		frame := string(data[:idx])
		r.buf.Next(idx + 2)
		for _, line := range strings.Split(frame, "\n") {
			if strings.HasPrefix(line, "data: ") {
				var st desktopUpdateStatus
				if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &st) == nil {
					r.events <- st
				}
			}
		}
	}
	return n, err
}

func (r *sseRecorder) Flush() {}

func TestIsNewerVersion(t *testing.T) {
	tests := []struct {
		name    string
		current string
		latest  string
		want    bool
	}{
		{name: "calver newer", current: "v2026.12.12", latest: "v2026.12.14", want: true},
		{name: "calver numeric compare", current: "v2026.12.9", latest: "v2026.12.12", want: true},
		{name: "calver equal", current: "v2026.12.14", latest: "v2026.12.14", want: false},
		{name: "calver equal mixed v prefix", current: "2026.12.14", latest: "v2026.12.14", want: false},
		{name: "calver downgrade", current: "v2026.12.15", latest: "v2026.12.14", want: false},
		{name: "semver newer", current: "v1.2.3", latest: "v1.2.4", want: true},
		{name: "semver minor newer", current: "1.9.9", latest: "1.10.0", want: true},
		{name: "prerelease to stable", current: "v2026.12.14-rc1", latest: "v2026.12.14", want: true},
		{name: "stable to prerelease", current: "v2026.12.14", latest: "v2026.12.14-rc1", want: false},
		{name: "dev never auto updates", current: "dev", latest: "v2026.12.14", want: false},
		{name: "DEV uppercase never auto updates", current: "DEV", latest: "v2026.12.14", want: false},
		{name: "empty current", current: "", latest: "v2026.12.14", want: false},
		{name: "latest dev", current: "v2026.12.12", latest: "dev", want: false},
		{name: "unparseable current", current: "custom-build", latest: "v2026.12.14", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isNewerVersion(tc.current, tc.latest); got != tc.want {
				t.Fatalf("isNewerVersion(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
			}
		})
	}
}

func TestParseSHA256Sums(t *testing.T) {
	validHash := strings.Repeat("a", 64)
	validHash2 := strings.Repeat("b", 64)
	content := fmt.Sprintf(`
# comment line
%s  Myaaw-darwin-arm64.dmg
%s *Myaaw-windows-amd64-setup.exe
%s  ./Myaaw-linux-amd64.deb
`, strings.ToUpper(validHash), validHash2, validHash)

	got, err := parseSHA256Sums(content, "Myaaw-darwin-arm64.dmg")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != validHash {
		t.Fatalf("got %q, want %q", got, validHash)
	}

	got, err = parseSHA256Sums(content, "Myaaw-windows-amd64-setup.exe")
	if err != nil {
		t.Fatalf("unexpected error for * prefix: %v", err)
	}
	if got != validHash2 {
		t.Fatalf("got %q, want %q", got, validHash2)
	}

	got, err = parseSHA256Sums(content, "Myaaw-linux-amd64.deb")
	if err != nil {
		t.Fatalf("unexpected error for ./ prefix: %v", err)
	}
	if got != validHash {
		t.Fatalf("got %q, want %q", got, validHash)
	}

	if _, err := parseSHA256Sums(content, "missing.dmg"); err == nil {
		t.Fatal("expected error for missing asset, got nil")
	}

	if _, err := parseSHA256Sums("shortdigest  Myaaw-darwin-arm64.dmg\n", "Myaaw-darwin-arm64.dmg"); err == nil {
		t.Fatal("expected error for short digest, got nil")
	}

	if _, err := parseSHA256Sums(strings.Repeat("z", 64)+"  Myaaw-darwin-arm64.dmg\n", "Myaaw-darwin-arm64.dmg"); err == nil {
		t.Fatal("expected error for non-hex digest, got nil")
	}
}

func TestValidateDownloadURL(t *testing.T) {
	u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.12"})

	allowed := []string{
		"https://github.com/Shiyinq/myaaw/releases/download/v2026.12.14/Myaaw-darwin-arm64.dmg",
		"https://api.github.com/repos/Shiyinq/myaaw/releases/latest",
		"https://objects.githubusercontent.com/github-production-release-asset-123/asset",
		"https://release-assets.githubusercontent.com/github-production-release-asset-123/asset",
	}
	for _, raw := range allowed {
		if err := u.validateDownloadURL(raw); err != nil {
			t.Fatalf("expected %q to be allowed, got error: %v", raw, err)
		}
	}

	rejected := []string{
		"http://github.com/Shiyinq/myaaw/releases/download/v2026.12.14/Myaaw-darwin-arm64.dmg",
		"https://evil.example.com/Myaaw-darwin-arm64.dmg",
		"https://github.com.evil.com/Myaaw-darwin-arm64.dmg",
		"https://github.com:8443/Shiyinq/myaaw/releases/latest",
		"https://user:pass@github.com/Shiyinq/myaaw/releases/latest",
		"file:///etc/passwd",
		"not-a-url",
	}
	for _, raw := range rejected {
		if err := u.validateDownloadURL(raw); err == nil {
			t.Fatalf("expected %q to be rejected, got nil", raw)
		}
	}
}

func TestRedirectToUntrustedHostRejected(t *testing.T) {
	u := newDesktopUpdater(desktopUpdaterOptions{
		Version:       "v2026.12.12",
		ReleaseAPIURL: "https://mock-release.test/releases/latest",
	})
	u.httpTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "mock-release.test" {
			return mockHTTPResponse(http.StatusFound, nil, map[string]string{
				"Location": "https://evil.example.com/payload.dmg",
			}), nil
		}
		t.Fatalf("redirect to untrusted host %q should never have been requested", r.URL.String())
		return nil, errors.New("unexpected request")
	})

	_, _, err := u.downloadAssetToTemp(context.Background(), "https://mock-release.test/download/Myaaw.dmg", "Myaaw.dmg", 12)
	if err == nil {
		t.Fatal("expected redirect to untrusted host to fail, got nil")
	}
	if !strings.Contains(err.Error(), "untrusted") {
		t.Fatalf("expected untrusted redirect error, got: %v", err)
	}
}

func TestParseLocalCLIUpgradeCheck(t *testing.T) {
	t.Run("ANSI codes and updates available", func(t *testing.T) {
		raw := "\x1b[36mChecking for updates at\x1b[0m Shiyinq/myaaw...\n" +
			"\x1b[36mCLI:\x1b[0m v2026.12.12 (v2026.12.14 available)\n" +
			"\x1b[36mWebUI:\x1b[0m v2026.12.10 (v2026.12.14 available)\n"
		got := parseLocalCLIUpgradeCheck(raw)
		if !got.Installed || got.CurrentVersion != "v2026.12.12" || !got.UpdateAvailable {
			t.Fatalf("unexpected CLI fields: %+v", got)
		}
		if !got.WebUIInstalled || got.WebUIVersion != "v2026.12.10" || !got.WebUIUpdateAvailable {
			t.Fatalf("unexpected WebUI fields: %+v", got)
		}
	})

	t.Run("up to date", func(t *testing.T) {
		raw := "CLI: v2026.12.14 (up to date)\nWebUI: v2026.12.14 (up to date)\n"
		got := parseLocalCLIUpgradeCheck(raw)
		if got.CurrentVersion != "v2026.12.14" || got.UpdateAvailable {
			t.Fatalf("expected CLI up to date: %+v", got)
		}
		if !got.WebUIInstalled || got.WebUIVersion != "v2026.12.14" || got.WebUIUpdateAvailable {
			t.Fatalf("expected WebUI up to date: %+v", got)
		}
	})

	t.Run("webui not installed", func(t *testing.T) {
		raw := "CLI: v2026.12.12 (v2026.12.14 available)\nWebUI: \x1b[90mnot installed\x1b[0m\n"
		got := parseLocalCLIUpgradeCheck(raw)
		if !got.UpdateAvailable || got.WebUIInstalled || got.WebUIVersion != "" || got.WebUIUpdateAvailable {
			t.Fatalf("unexpected result for missing WebUI: %+v", got)
		}
	})
}

func TestDesktopUpdaterSecurity(t *testing.T) {
	const origin = "http://127.0.0.1:16370"
	u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.12", Commit: "4bccbf06"})
	u.lookPathFn = func(string) (string, error) { return "", errors.New("not found") }
	u.defaultBinPathFn = func() string { return "" }
	u.platformCapFn = func() (bool, string) { return true, "" }

	passedThrough := false
	h := withDesktopUpdater(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		passedThrough = true
		w.WriteHeader(http.StatusTeapot)
	}), origin, u)

	t.Run("unrelated path passes through", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if !passedThrough || rec.Code != http.StatusTeapot {
			t.Fatalf("expected passthrough, got code=%d passed=%v", rec.Code, passedThrough)
		}
	})

	t.Run("GET info rejects cross-origin Origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, desktopInfoPath, nil)
		req.Header.Set("Origin", "http://evil.example")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("got %d, want 403", rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
		}
	})

	t.Run("GET info rejects cross-site Sec-Fetch-Site", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, desktopInfoPath, nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("got %d, want 403", rec.Code)
		}
	})

	t.Run("GET info rejects foreign Referer", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, desktopInfoPath, nil)
		req.Header.Set("Referer", "http://127.0.0.1:9999/evil")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("got %d, want 403", rec.Code)
		}
	})

	t.Run("POST apply rejects missing Origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, desktopUpdateApplyPath, strings.NewReader(`{"updateDesktop":true}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("got %d, want 403", rec.Code)
		}
	})

	t.Run("POST apply rejects non-JSON Content-Type", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, desktopUpdateApplyPath, strings.NewReader(`updateDesktop=true`))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "text/plain")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("got %d, want 415", rec.Code)
		}
	})

	t.Run("POST apply rejects GET method", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, desktopUpdateApplyPath, nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("got %d, want 405", rec.Code)
		}
	})

	t.Run("POST restart rejects missing Origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, desktopUpdateRestartPath, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("got %d, want 403", rec.Code)
		}
	})

	t.Run("POST restart rejects non-JSON Content-Type", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, desktopUpdateRestartPath, strings.NewReader(`{}`))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "text/plain")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("got %d, want 415", rec.Code)
		}
	})

	t.Run("POST restart rejects GET method", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, desktopUpdateRestartPath, nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("got %d, want 405", rec.Code)
		}
	})

	t.Run("POST restart returns 400 when no pending update exists", func(t *testing.T) {
		u.pendingDirFn = func() (string, error) { return filepath.Join(t.TempDir(), "empty-pending"), nil }
		req := httptest.NewRequest(http.MethodPost, desktopUpdateRestartPath, strings.NewReader(`{}`))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("GET events rejects cross-site Sec-Fetch-Site", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, desktopUpdateEventsPath, nil)
		req.Header.Set("Sec-Fetch-Site", "same-site")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("got %d, want 403", rec.Code)
		}
	})

	t.Run("GET status returns idle snapshot with empty logs array", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, desktopUpdateStatusPath, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
		}
		if !strings.Contains(rec.Body.String(), `"logs":[]`) {
			t.Fatalf("expected non-null empty logs array in %s", rec.Body.String())
		}
	})
}

func makeFakeExecutable(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "myaaw")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("failed to create fake executable: %v", err)
	}
	return path
}

func TestDesktopUpdaterInfoAndCheck(t *testing.T) {
	const origin = "http://127.0.0.1:16370"
	const assetName = "Myaaw-test-asset.bin"
	assetPayload := []byte("mock-desktop-binary-bytes")

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/releases/latest" {
			return mockHTTPResponse(http.StatusNotFound, []byte("not found"), nil), nil
		}
		if gotUA := r.Header.Get("User-Agent"); gotUA != updaterUserAgent {
			t.Errorf("unexpected User-Agent: %q", gotUA)
		}
		rel := updaterGithubRelease{
			TagName: "v2026.12.14",
			HTMLURL: "https://github.com/Shiyinq/myaaw/releases/tag/v2026.12.14",
			Body:    "Release notes for v2026.12.14",
			Assets: []updaterReleaseAsset{
				{
					Name:               assetName,
					Size:               int64(len(assetPayload)),
					BrowserDownloadURL: "https://mock-release.test/download/" + assetName,
				},
			},
		}
		body, _ := json.Marshal(rel)
		return mockHTTPResponse(http.StatusOK, body, map[string]string{"Content-Type": "application/json"}), nil
	})

	fakeCLI := makeFakeExecutable(t)

	u := newDesktopUpdater(desktopUpdaterOptions{
		Version:       "v2026.12.12",
		Commit:        "4bccbf06abcdef1234",
		ReleaseAPIURL: "https://mock-release.test/releases/latest",
	})
	u.httpTransport = transport
	u.lookPathFn = func(string) (string, error) { return "", errors.New("not in PATH") }
	u.defaultBinPathFn = func() string { return fakeCLI }
	u.platformCapFn = func() (bool, string) { return true, "" }
	u.assetNameFn = func() string { return assetName }
	u.runCLICheckFn = func(_ context.Context, cliPath string) (string, error) {
		if cliPath != fakeCLI {
			t.Errorf("expected fallback CLI path %q, got %q", fakeCLI, cliPath)
		}
		return "\x1b[32mCLI:\x1b[0m v2026.12.12 (v2026.12.14 available)\nWebUI: v2026.12.12 (v2026.12.14 available)\n", nil
	}

	h := withDesktopUpdater(http.NotFoundHandler(), origin, u)

	t.Run("GET /_desktop/info", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, desktopInfoPath, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200: %s", rec.Code, rec.Body.String())
		}
		var info desktopInfoResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
			t.Fatalf("failed to decode info: %v", err)
		}
		if info.Version != "v2026.12.12" || info.Commit != "4bccbf06" {
			t.Fatalf("unexpected version/commit: %+v", info)
		}
		if !info.LocalCLIInstalled || info.LocalCLIPath != fakeCLI || !info.CanSelfUpdate {
			t.Fatalf("unexpected info payload: %+v", info)
		}
	})

	t.Run("GET /_desktop/update/check", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, desktopUpdateCheckPath, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200: %s", rec.Code, rec.Body.String())
		}
		var resp desktopUpdateCheckResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode check response: %v", err)
		}
		if resp.LatestVersion != "v2026.12.14" || !resp.DesktopUpdateAvailable {
			t.Fatalf("expected update available: %+v", resp)
		}
		if resp.DesktopAssetName != assetName || resp.DesktopAssetSize != int64(len(assetPayload)) {
			t.Fatalf("unexpected asset metadata: %+v", resp)
		}
		if !resp.LocalCLI.Installed || !resp.LocalCLI.UpdateAvailable || !resp.LocalCLI.WebUIInstalled || !resp.LocalCLI.WebUIUpdateAvailable {
			t.Fatalf("unexpected localCli metadata: %+v", resp.LocalCLI)
		}
	})

	t.Run("dev build does not mark desktopUpdateAvailable", func(t *testing.T) {
		uDev := newDesktopUpdater(desktopUpdaterOptions{
			Version:       "dev",
			ReleaseAPIURL: "https://mock-release.test/releases/latest",
		})
		uDev.httpTransport = transport
		uDev.lookPathFn = func(string) (string, error) { return "", errors.New("none") }
		uDev.defaultBinPathFn = func() string { return "" }
		uDev.platformCapFn = func() (bool, string) { return true, "" }
		uDev.assetNameFn = func() string { return assetName }

		devHandler := withDesktopUpdater(http.NotFoundHandler(), origin, uDev)
		req := httptest.NewRequest(http.MethodGet, desktopUpdateCheckPath, nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		devHandler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
		var resp desktopUpdateCheckResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if resp.DesktopUpdateAvailable {
			t.Fatalf("expected desktopUpdateAvailable=false for dev build, got true")
		}
		if resp.LatestVersion != "v2026.12.14" || resp.ReleaseURL == "" {
			t.Fatalf("expected latestVersion and releaseUrl to still be populated: %+v", resp)
		}
	})
}

func waitForUpdaterCondition(t *testing.T, u *desktopUpdater, timeout time.Duration, pred func(desktopUpdateStatus) bool) desktopUpdateStatus {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		snap := u.snapshot()
		if pred(snap) {
			return snap
		}
		time.Sleep(15 * time.Millisecond)
	}
	snap := u.snapshot()
	t.Fatalf("timed out waiting for updater condition; last status: %+v", snap)
	return snap
}

func TestDesktopUpdaterApplySuccessAndSSE(t *testing.T) {
	const origin = "http://127.0.0.1:16370"
	const assetName = "Myaaw-test-asset.bin"
	assetPayload := bytes.Repeat([]byte("myaaw-desktop-payload-"), 128)
	sum := sha256.Sum256(assetPayload)
	expectedHex := hex.EncodeToString(sum[:])

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/releases/latest":
			rel := updaterGithubRelease{
				TagName: "v2026.12.14",
				HTMLURL: "https://github.com/Shiyinq/myaaw/releases/tag/v2026.12.14",
				Assets: []updaterReleaseAsset{
					{
						Name:               assetName,
						Size:               int64(len(assetPayload)),
						BrowserDownloadURL: "https://mock-release.test/download/" + assetName,
					},
					{
						Name:               "SHA256SUMS",
						Size:               int64(len(expectedHex) + len(assetName) + 3),
						BrowserDownloadURL: "https://mock-release.test/download/SHA256SUMS",
					},
				},
			}
			body, _ := json.Marshal(rel)
			return mockHTTPResponse(http.StatusOK, body, map[string]string{"Content-Type": "application/json"}), nil
		case "/download/SHA256SUMS":
			return mockHTTPResponse(http.StatusOK, []byte(fmt.Sprintf("%s  %s\n", expectedHex, assetName)), nil), nil
		case "/download/" + assetName:
			return mockHTTPResponse(http.StatusOK, assetPayload, map[string]string{
				"Content-Length": fmt.Sprintf("%d", len(assetPayload)),
			}), nil
		default:
			return mockHTTPResponse(http.StatusNotFound, []byte("not found"), nil), nil
		}
	})

	fakeCLI := makeFakeExecutable(t)
	var quitCalled atomic.Bool
	var installedBytes []byte
	var installedRelaunch atomic.Bool
	installStarted := make(chan struct{})
	allowInstallFinish := make(chan struct{})
	pendingDir := filepath.Join(t.TempDir(), "pending-update")

	u := newDesktopUpdater(desktopUpdaterOptions{
		Version:       "v2026.12.12",
		Commit:        "4bccbf06",
		ReleaseAPIURL: "https://mock-release.test/releases/latest",
		QuitFunc: func() {
			quitCalled.Store(true)
		},
	})
	defer u.Close()

	u.httpTransport = transport
	u.restartDelay = 10 * time.Millisecond
	u.pendingDirFn = func() (string, error) { return pendingDir, nil }
	u.lookPathFn = func(string) (string, error) { return fakeCLI, nil }
	u.platformCapFn = func() (bool, string) { return true, "" }
	u.assetNameFn = func() string { return assetName }
	u.runCLICheckFn = func(context.Context, string) (string, error) {
		return "CLI: v2026.12.12 (v2026.12.14 available)\nWebUI: not installed\n", nil
	}
	u.runCLIUpgradeFn = func(_ context.Context, _ string, logLine func(string)) error {
		logLine("\x1b[32mUpdating the CLI to v2026.12.14...\x1b[0m")
		logLine("Upgrade finished.")
		return nil
	}
	u.installDesktopFn = func(_ context.Context, assetPath, gotAssetName string, relaunch bool) error {
		if gotAssetName != assetName {
			return fmt.Errorf("unexpected asset name %q", gotAssetName)
		}
		data, err := os.ReadFile(assetPath)
		if err != nil {
			return err
		}
		installedBytes = data
		installedRelaunch.Store(relaunch)
		_ = os.Remove(assetPath)
		close(installStarted)
		<-allowInstallFinish
		return nil
	}

	h := withDesktopUpdater(http.NotFoundHandler(), origin, u)

	// Connect an in-memory SSE listener before starting the apply job.
	sseCtx, sseCancel := context.WithCancel(context.Background())
	defer sseCancel()
	sseReq := httptest.NewRequest(http.MethodGet, desktopUpdateEventsPath, nil).WithContext(sseCtx)
	sseReq.Header.Set("Origin", origin)
	sseReq.Header.Set("Sec-Fetch-Site", "same-origin")
	sseRec := newSSERecorder()
	sseDone := make(chan struct{})
	go func() {
		defer close(sseDone)
		h.ServeHTTP(sseRec, sseReq)
	}()

	// Initial SSE snapshot should be idle.
	select {
	case first := <-sseRec.events:
		if first.Phase != "idle" {
			t.Fatalf("expected initial SSE phase idle, got %q", first.Phase)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial SSE snapshot")
	}

	if ct := sseRec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("unexpected SSE content-type: %q", ct)
	}

	// Trigger POST /_desktop/update/apply — downloads & verifies, then pauses at ready_to_restart.
	applyReq := httptest.NewRequest(http.MethodPost, desktopUpdateApplyPath, strings.NewReader(`{"updateDesktop":true,"upgradeLocalCli":true}`))
	applyReq.Header.Set("Origin", origin)
	applyReq.Header.Set("Sec-Fetch-Site", "same-origin")
	applyReq.Header.Set("Content-Type", "application/json")
	applyRec := httptest.NewRecorder()
	h.ServeHTTP(applyRec, applyReq)

	if applyRec.Code != http.StatusAccepted {
		t.Fatalf("got %d, want 202: %s", applyRec.Code, applyRec.Body.String())
	}

	ready := waitForUpdaterCondition(t, u, 5*time.Second, func(s desktopUpdateStatus) bool {
		return !s.Running && s.Phase == "ready_to_restart"
	})
	if !ready.CLIUpgraded || ready.DesktopUpdated {
		t.Fatalf("expected cliUpgraded=true and desktopUpdated=false at ready_to_restart: %+v", ready)
	}
	if ready.PendingVersion != "v2026.12.14" {
		t.Fatalf("pendingVersion = %q, want v2026.12.14", ready.PendingVersion)
	}
	if quitCalled.Load() {
		t.Fatal("QuitFunc must not be called before user confirms Restart to Update")
	}
	if !u.HasPendingRestart() || u.IsBusy() {
		t.Fatalf("expected HasPendingRestart=true and IsBusy=false, got pending=%v busy=%v", u.HasPendingRestart(), u.IsBusy())
	}

	// Verify manifest was persisted to pendingDir.
	manifest, err := loadPendingUpdate(pendingDir)
	if err != nil {
		t.Fatalf("expected persisted pending-update.json: %v", err)
	}
	if manifest.TargetVersion != "v2026.12.14" || manifest.AssetName != assetName {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}

	// Trigger POST /_desktop/update/restart to run install + relaunch.
	restartReq := httptest.NewRequest(http.MethodPost, desktopUpdateRestartPath, strings.NewReader(`{}`))
	restartReq.Header.Set("Origin", origin)
	restartReq.Header.Set("Sec-Fetch-Site", "same-origin")
	restartReq.Header.Set("Content-Type", "application/json")
	restartRec := httptest.NewRecorder()
	h.ServeHTTP(restartRec, restartReq)
	if restartRec.Code != http.StatusAccepted {
		t.Fatalf("restart got %d, want 202: %s", restartRec.Code, restartRec.Body.String())
	}

	// Wait until install starts so we can verify concurrent apply returns 409 Conflict.
	select {
	case <-installStarted:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for install step; status=%+v", u.snapshot())
	}

	conflictReq := httptest.NewRequest(http.MethodPost, desktopUpdateApplyPath, strings.NewReader(`{"updateDesktop":true}`))
	conflictReq.Header.Set("Origin", origin)
	conflictReq.Header.Set("Content-Type", "application/json")
	conflictRec := httptest.NewRecorder()
	h.ServeHTTP(conflictRec, conflictReq)
	if conflictRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict during active update, got %d", conflictRec.Code)
	}

	close(allowInstallFinish)

	final := waitForUpdaterCondition(t, u, 5*time.Second, func(s desktopUpdateStatus) bool {
		return s.Phase == "restarting" && quitCalled.Load()
	})

	if !final.CLIUpgraded || !final.DesktopUpdated {
		t.Fatalf("expected both cliUpgraded and desktopUpdated true: %+v", final)
	}
	if !installedRelaunch.Load() {
		t.Fatal("expected relaunch=true on Restart to Update")
	}
	if final.BytesDownloaded != int64(len(assetPayload)) || final.BytesTotal != int64(len(assetPayload)) {
		t.Fatalf("unexpected download byte counters: %d / %d", final.BytesDownloaded, final.BytesTotal)
	}
	if !bytes.Equal(installedBytes, assetPayload) {
		t.Fatal("installed asset bytes did not match downloaded payload")
	}
	if _, err := os.Stat(filepath.Join(pendingDir, pendingUpdateManifestFile)); !os.IsNotExist(err) {
		t.Fatalf("expected pending-update.json to be removed after restart install, stat err=%v", err)
	}

	foundSanitizedLog := false
	for _, line := range final.Logs {
		if strings.Contains(line, "\x1b") {
			t.Fatalf("found raw ANSI escape in logs: %q", line)
		}
		if strings.Contains(line, "Updating the CLI to v2026.12.14...") {
			foundSanitizedLog = true
		}
	}
	if !foundSanitizedLog {
		t.Fatalf("expected sanitized CLI upgrade log line in %v", final.Logs)
	}

	// Verify SSE received the restarting event too, then cleanly closes on cancel.
	sawRestartingSSE := false
	deadline := time.After(2 * time.Second)
	for !sawRestartingSSE {
		select {
		case ev := <-sseRec.events:
			if ev.Phase == "restarting" {
				sawRestartingSSE = true
			}
		case <-deadline:
			t.Fatal("timed out waiting for restarting SSE event")
		}
	}

	sseCancel()
	select {
	case <-sseDone:
	case <-time.After(2 * time.Second):
		t.Fatal("SSE handler did not exit promptly after context cancellation")
	}
}

func TestDesktopUpdaterApplyChecksumMismatch(t *testing.T) {
	const origin = "http://127.0.0.1:16370"
	const assetName = "Myaaw-test-bad.bin"
	assetPayload := []byte("corrupted-payload")
	wrongHex := strings.Repeat("0", 64)

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/releases/latest":
			rel := updaterGithubRelease{
				TagName: "v2026.12.14",
				Assets: []updaterReleaseAsset{
					{Name: assetName, Size: int64(len(assetPayload)), BrowserDownloadURL: "https://mock-release.test/asset"},
					{Name: "SHA256SUMS", BrowserDownloadURL: "https://mock-release.test/sums"},
				},
			}
			body, _ := json.Marshal(rel)
			return mockHTTPResponse(http.StatusOK, body, nil), nil
		case "/sums":
			return mockHTTPResponse(http.StatusOK, []byte(fmt.Sprintf("%s  %s\n", wrongHex, assetName)), nil), nil
		case "/asset":
			return mockHTTPResponse(http.StatusOK, assetPayload, nil), nil
		default:
			return mockHTTPResponse(http.StatusNotFound, nil, nil), nil
		}
	})

	var installCalled atomic.Bool
	var quitCalled atomic.Bool
	u := newDesktopUpdater(desktopUpdaterOptions{
		Version:       "v2026.12.12",
		ReleaseAPIURL: "https://mock-release.test/releases/latest",
		QuitFunc:      func() { quitCalled.Store(true) },
	})
	u.httpTransport = transport
	u.platformCapFn = func() (bool, string) { return true, "" }
	u.assetNameFn = func() string { return assetName }
	u.pendingDirFn = func() (string, error) { return filepath.Join(t.TempDir(), "pending-update"), nil }
	u.installDesktopFn = func(context.Context, string, string, bool) error {
		installCalled.Store(true)
		return nil
	}

	h := withDesktopUpdater(http.NotFoundHandler(), origin, u)
	req := httptest.NewRequest(http.MethodPost, desktopUpdateApplyPath, strings.NewReader(`{"updateDesktop":true}`))
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("got %d, want 202", rec.Code)
	}

	final := waitForUpdaterCondition(t, u, 5*time.Second, func(s desktopUpdateStatus) bool {
		return !s.Running && s.Phase == "error"
	})
	if !strings.Contains(strings.ToLower(final.Error), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got %q", final.Error)
	}
	if installCalled.Load() || quitCalled.Load() {
		t.Fatal("installDesktopFn and QuitFunc must not be called on checksum mismatch")
	}
}

func TestDesktopUpdaterApplyMissingSHA256SUMS(t *testing.T) {
	const origin = "http://127.0.0.1:16370"
	const assetName = "Myaaw-test.bin"
	var assetDownloaded atomic.Bool

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/releases/latest":
			rel := updaterGithubRelease{
				TagName: "v2026.12.14",
				Assets: []updaterReleaseAsset{
					{Name: assetName, Size: 10, BrowserDownloadURL: "https://mock-release.test/asset"},
				},
			}
			body, _ := json.Marshal(rel)
			return mockHTTPResponse(http.StatusOK, body, nil), nil
		case "/asset":
			assetDownloaded.Store(true)
			return mockHTTPResponse(http.StatusOK, []byte("0123456789"), nil), nil
		default:
			return mockHTTPResponse(http.StatusNotFound, nil, nil), nil
		}
	})

	u := newDesktopUpdater(desktopUpdaterOptions{
		Version:       "v2026.12.12",
		ReleaseAPIURL: "https://mock-release.test/releases/latest",
	})
	u.httpTransport = transport
	u.platformCapFn = func() (bool, string) { return true, "" }
	u.assetNameFn = func() string { return assetName }

	h := withDesktopUpdater(http.NotFoundHandler(), origin, u)
	req := httptest.NewRequest(http.MethodPost, desktopUpdateApplyPath, strings.NewReader(`{"updateDesktop":true}`))
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("got %d, want 202", rec.Code)
	}

	final := waitForUpdaterCondition(t, u, 5*time.Second, func(s desktopUpdateStatus) bool {
		return !s.Running && s.Phase == "error"
	})
	if !strings.Contains(final.Error, "SHA256SUMS") {
		t.Fatalf("expected missing SHA256SUMS error, got %q", final.Error)
	}
	if assetDownloaded.Load() {
		t.Fatal("desktop asset must not be downloaded when SHA256SUMS is missing")
	}
}

func TestDesktopUpdaterApplyCLIFailureAbortsDesktop(t *testing.T) {
	const origin = "http://127.0.0.1:16370"
	var releaseFetched atomic.Bool
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		releaseFetched.Store(true)
		return mockHTTPResponse(http.StatusInternalServerError, []byte("should not be called"), nil), nil
	})

	fakeCLI := makeFakeExecutable(t)
	u := newDesktopUpdater(desktopUpdaterOptions{
		Version:       "v2026.12.12",
		ReleaseAPIURL: "https://mock-release.test/releases/latest",
	})
	u.httpTransport = transport
	u.lookPathFn = func(string) (string, error) { return fakeCLI, nil }
	u.platformCapFn = func() (bool, string) { return true, "" }
	u.runCLICheckFn = func(context.Context, string) (string, error) {
		return "CLI: v2026.12.12 (v2026.12.14 available)\n", nil
	}
	u.runCLIUpgradeFn = func(context.Context, string, func(string)) error {
		return errors.New("permission denied")
	}

	h := withDesktopUpdater(http.NotFoundHandler(), origin, u)
	req := httptest.NewRequest(http.MethodPost, desktopUpdateApplyPath, strings.NewReader(`{"updateDesktop":true,"upgradeLocalCli":true}`))
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("got %d, want 202", rec.Code)
	}

	final := waitForUpdaterCondition(t, u, 5*time.Second, func(s desktopUpdateStatus) bool {
		return !s.Running && s.Phase == "error"
	})
	if !strings.Contains(final.Error, "permission denied") {
		t.Fatalf("expected CLI upgrade error, got %q", final.Error)
	}
	if releaseFetched.Load() {
		t.Fatal("desktop update must abort before fetching release when CLI upgrade fails")
	}
}

func TestDesktopUpdaterApplySkipsUpToDateCLI(t *testing.T) {
	const origin = "http://127.0.0.1:16370"
	fakeCLI := makeFakeExecutable(t)
	var upgradeRan atomic.Bool

	u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.12"})
	u.lookPathFn = func(string) (string, error) { return fakeCLI, nil }
	u.runCLICheckFn = func(context.Context, string) (string, error) {
		return "CLI: v2026.12.14 (up to date)\nWebUI: v2026.12.14 (up to date)\n", nil
	}
	u.runCLIUpgradeFn = func(context.Context, string, func(string)) error {
		upgradeRan.Store(true)
		return nil
	}

	h := withDesktopUpdater(http.NotFoundHandler(), origin, u)
	req := httptest.NewRequest(http.MethodPost, desktopUpdateApplyPath, strings.NewReader(`{"updateDesktop":false,"upgradeLocalCli":true}`))
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("got %d, want 202", rec.Code)
	}

	final := waitForUpdaterCondition(t, u, 5*time.Second, func(s desktopUpdateStatus) bool {
		return !s.Running && s.Phase == "done"
	})
	if upgradeRan.Load() || final.CLIUpgraded {
		t.Fatalf("expected CLI upgrade to be skipped when already up to date: %+v", final)
	}
}

func TestConsumeCLIOutputNoDeadlockOnMassiveCRSpam(t *testing.T) {
	u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.15"})
	pr, pw := io.Pipe()

	done := make(chan struct{})
	go func() {
		defer close(done)
		consumeCLIOutput(pr, u.handleCLILogSegment)
	}()

	// Write > 512 KiB of legacy '\rDownloading... N%' with zero newlines; this
	// previously hit bufio.ErrTooLong at 256 KiB and deadlocked io.Pipe().
	writeDone := make(chan error, 1)
	go func() {
		_, _ = pw.Write([]byte("Downloading WebUI v2026.12.22\n"))
		chunk := []byte("\rDownloading... 28%")
		for i := 0; i < 30000; i++ {
			if _, err := pw.Write(chunk); err != nil {
				writeDone <- err
				return
			}
		}
		_, _ = pw.Write([]byte("\rDownloading... 100%\n"))
		writeDone <- pw.Close()
	}()

	select {
	case err := <-writeDone:
		if err != nil {
			t.Fatalf("pipe write failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		_ = pr.Close()
		t.Fatal("consumeCLIOutput deadlocked on carriage-return progress spam")
	}

	<-done
	snap := u.snapshot()
	if snap.ProgressPercent == nil || *snap.ProgressPercent != 100 {
		t.Fatalf("ProgressPercent = %v, want 100", snap.ProgressPercent)
	}
	for _, line := range snap.Logs {
		if strings.Contains(line, "Downloading... 28%") {
			t.Fatalf("legacy progress spam leaked into logs: %q", line)
		}
	}
	if len(snap.Logs) != 1 || snap.Logs[0] != "Downloading WebUI v2026.12.22" {
		t.Fatalf("unexpected logs: %v", snap.Logs)
	}
}

func TestHandleCLILogSegmentStructuredProgress(t *testing.T) {
	u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.15"})

	u.handleCLILogSegment("Downloading CLI binary...")
	u.handleCLILogSegment("MYAAW_PROGRESS 15000000 50000000")
	snap := u.snapshot()
	if snap.BytesDownloaded != 15000000 || snap.BytesTotal != 50000000 {
		t.Fatalf("CLI bytes = %d/%d, want 15000000/50000000", snap.BytesDownloaded, snap.BytesTotal)
	}
	if snap.Message != "Downloading CLI binary..." {
		t.Fatalf("CLI message = %q", snap.Message)
	}

	u.handleCLILogSegment("Downloading WebUI v2026.12.22")
	snap = u.snapshot()
	if snap.BytesDownloaded != 0 || snap.BytesTotal != 0 {
		t.Fatalf("expected progress reset on WebUI phase, got %d/%d", snap.BytesDownloaded, snap.BytesTotal)
	}
	if snap.Message != "Downloading WebUI v2026.12.22..." {
		t.Fatalf("WebUI message = %q", snap.Message)
	}

	u.handleCLILogSegment("MYAAW_PROGRESS 5000000 10000000")
	snap = u.snapshot()
	if snap.BytesDownloaded != 5000000 || snap.BytesTotal != 10000000 {
		t.Fatalf("WebUI bytes = %d/%d, want 5000000/10000000", snap.BytesDownloaded, snap.BytesTotal)
	}

	u.handleCLILogSegment("Upgrade finished.")
	snap = u.snapshot()
	if snap.BytesDownloaded != 0 || snap.BytesTotal != 0 {
		t.Fatalf("expected progress reset on finish, got %d/%d", snap.BytesDownloaded, snap.BytesTotal)
	}
	if len(snap.Logs) != 3 {
		t.Fatalf("expected 3 clean log lines (no MYAAW_PROGRESS lines), got %v", snap.Logs)
	}
}

func TestFindDesktopReleaseAsset(t *testing.T) {
	versionedAssets := []updaterReleaseAsset{
		{Name: "Myaaw-v2026.12.23-darwin-arm64.dmg", Size: 100},
		{Name: "Myaaw-v2026.12.23-windows-amd64-setup.exe", Size: 200},
		{Name: "Myaaw-v2026.12.23-windows-amd64.exe", Size: 300},
		{Name: "Myaaw-v2026.12.23-linux-amd64.deb", Size: 400},
		{Name: "Myaaw-webui-v2026.12.23.tar.gz", Size: 500},
		{Name: "SHA256SUMS", Size: 50},
	}

	tests := []struct {
		name       string
		assets     []updaterReleaseAsset
		tag        string
		legacyName string
		wantName   string
	}{
		{
			name:       "versioned macOS dmg",
			assets:     versionedAssets,
			tag:        "v2026.12.23",
			legacyName: "Myaaw-darwin-arm64.dmg",
			wantName:   "Myaaw-v2026.12.23-darwin-arm64.dmg",
		},
		{
			name:       "versioned Windows NSIS setup",
			assets:     versionedAssets,
			tag:        "v2026.12.23",
			legacyName: "Myaaw-windows-amd64-setup.exe",
			wantName:   "Myaaw-v2026.12.23-windows-amd64-setup.exe",
		},
		{
			name:       "versioned Windows portable does not match setup",
			assets:     versionedAssets,
			tag:        "v2026.12.23",
			legacyName: "Myaaw-windows-amd64.exe",
			wantName:   "Myaaw-v2026.12.23-windows-amd64.exe",
		},
		{
			name:       "versioned Linux deb",
			assets:     versionedAssets,
			tag:        "v2026.12.23",
			legacyName: "Myaaw-linux-amd64.deb",
			wantName:   "Myaaw-v2026.12.23-linux-amd64.deb",
		},
		{
			name: "legacy unversioned fallback",
			assets: []updaterReleaseAsset{
				{Name: "Myaaw-darwin-arm64.dmg", Size: 100},
			},
			tag:        "v2026.12.22",
			legacyName: "Myaaw-darwin-arm64.dmg",
			wantName:   "Myaaw-darwin-arm64.dmg",
		},
		{
			name: "prefers versioned when both exist",
			assets: []updaterReleaseAsset{
				{Name: "Myaaw-darwin-arm64.dmg", Size: 100},
				{Name: "Myaaw-v2026.12.23-darwin-arm64.dmg", Size: 101},
			},
			tag:        "v2026.12.23",
			legacyName: "Myaaw-darwin-arm64.dmg",
			wantName:   "Myaaw-v2026.12.23-darwin-arm64.dmg",
		},
		{
			name:       "missing asset returns nil",
			assets:     versionedAssets,
			tag:        "v2026.12.23",
			legacyName: "Myaaw-darwin-amd64.dmg",
			wantName:   "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := findDesktopReleaseAsset(tc.assets, tc.tag, tc.legacyName)
			if tc.wantName == "" {
				if got != nil {
					t.Fatalf("got %q, want nil", got.Name)
				}
				return
			}
			if got == nil || got.Name != tc.wantName {
				var gotName string
				if got != nil {
					gotName = got.Name
				}
				t.Fatalf("got %q, want %q", gotName, tc.wantName)
			}
		})
	}
}

func TestDesktopUpdaterCheckAndApplyVersionedAsset(t *testing.T) {
	const origin = "http://127.0.0.1:16370"
	const legacyName = "Myaaw-darwin-arm64.dmg"
	const versionedName = "Myaaw-v2026.12.23-darwin-arm64.dmg"
	assetPayload := []byte("versioned-dmg-payload")
	sum := sha256.Sum256(assetPayload)
	sumHex := hex.EncodeToString(sum[:])

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/releases/latest":
			rel := updaterGithubRelease{
				TagName: "v2026.12.23",
				HTMLURL: "https://github.com/Shiyinq/myaaw/releases/tag/v2026.12.23",
				Assets: []updaterReleaseAsset{
					{Name: versionedName, Size: int64(len(assetPayload)), BrowserDownloadURL: "https://mock-release.test/asset"},
					{Name: "SHA256SUMS", BrowserDownloadURL: "https://mock-release.test/sums"},
				},
			}
			body, _ := json.Marshal(rel)
			return mockHTTPResponse(http.StatusOK, body, nil), nil
		case "/sums":
			return mockHTTPResponse(http.StatusOK, []byte(fmt.Sprintf("%s  %s\n", sumHex, versionedName)), nil), nil
		case "/asset":
			return mockHTTPResponse(http.StatusOK, assetPayload, nil), nil
		default:
			return mockHTTPResponse(http.StatusNotFound, nil, nil), nil
		}
	})

	var installedAssetName string
	var quitCalled atomic.Bool
	pendingDir := filepath.Join(t.TempDir(), "pending-update")
	u := newDesktopUpdater(desktopUpdaterOptions{
		Version:       "v2026.12.22",
		ReleaseAPIURL: "https://mock-release.test/releases/latest",
		QuitFunc:      func() { quitCalled.Store(true) },
	})
	u.httpTransport = transport
	u.restartDelay = 10 * time.Millisecond
	u.pendingDirFn = func() (string, error) { return pendingDir, nil }
	u.platformCapFn = func() (bool, string) { return true, "" }
	u.assetNameFn = func() string { return legacyName }
	u.installDesktopFn = func(_ context.Context, _ string, name string, _ bool) error {
		installedAssetName = name
		return nil
	}

	h := withDesktopUpdater(http.NotFoundHandler(), origin, u)

	// 1. Check resolves the versioned filename and size.
	checkReq := httptest.NewRequest(http.MethodGet, desktopUpdateCheckPath, nil)
	checkRec := httptest.NewRecorder()
	h.ServeHTTP(checkRec, checkReq)
	if checkRec.Code != http.StatusOK {
		t.Fatalf("check status = %d, want 200", checkRec.Code)
	}
	var checkResp desktopUpdateCheckResponse
	if err := json.Unmarshal(checkRec.Body.Bytes(), &checkResp); err != nil {
		t.Fatalf("decode check response: %v", err)
	}
	if checkResp.DesktopAssetName != versionedName || checkResp.DesktopAssetSize != int64(len(assetPayload)) || !checkResp.CanSelfUpdate {
		t.Fatalf("unexpected check response: %+v", checkResp)
	}

	// 2. Apply downloads, verifies SHA256SUMS using the versioned name, and stages for restart.
	applyReq := httptest.NewRequest(http.MethodPost, desktopUpdateApplyPath, strings.NewReader(`{"updateDesktop":true}`))
	applyReq.Header.Set("Origin", origin)
	applyReq.Header.Set("Content-Type", "application/json")
	applyRec := httptest.NewRecorder()
	h.ServeHTTP(applyRec, applyReq)
	if applyRec.Code != http.StatusAccepted {
		t.Fatalf("apply status = %d, want 202", applyRec.Code)
	}

	ready := waitForUpdaterCondition(t, u, 5*time.Second, func(s desktopUpdateStatus) bool {
		return (!s.Running && s.Phase == "ready_to_restart") || s.Phase == "error"
	})
	if ready.Phase != "ready_to_restart" {
		t.Fatalf("apply phase = %q (err=%q), want ready_to_restart", ready.Phase, ready.Error)
	}

	// 3. Restart installs the staged versioned asset and calls QuitFunc.
	restartReq := httptest.NewRequest(http.MethodPost, desktopUpdateRestartPath, strings.NewReader(`{}`))
	restartReq.Header.Set("Origin", origin)
	restartReq.Header.Set("Content-Type", "application/json")
	restartRec := httptest.NewRecorder()
	h.ServeHTTP(restartRec, restartReq)
	if restartRec.Code != http.StatusAccepted {
		t.Fatalf("restart status = %d, want 202", restartRec.Code)
	}

	final := waitForUpdaterCondition(t, u, 5*time.Second, func(s desktopUpdateStatus) bool {
		return (s.Phase == "restarting" && quitCalled.Load()) || s.Phase == "error"
	})
	if final.Phase != "restarting" {
		t.Fatalf("restart phase = %q (err=%q), want restarting", final.Phase, final.Error)
	}
	if installedAssetName != versionedName {
		t.Fatalf("installDesktopFn assetName = %q, want %q", installedAssetName, versionedName)
	}
	if !quitCalled.Load() {
		t.Fatal("expected QuitFunc to be called after successful versioned install")
	}
}

func TestDesktopUpdaterApplyPendingOnQuitAndStartupRecovery(t *testing.T) {
	const assetName = "Myaaw-v2026.12.29-darwin-arm64.dmg"
	payload := []byte("verified-dmg-payload-for-quit-and-startup")
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])

	stagePending := func(t *testing.T, dir string, targetVersion string, attempts int) string {
		t.Helper()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		assetPath := filepath.Join(dir, assetName)
		if err := os.WriteFile(assetPath, payload, 0o600); err != nil {
			t.Fatal(err)
		}
		err := savePendingUpdate(dir, pendingDesktopUpdate{
			TargetVersion: targetVersion,
			FromVersion:   "v2026.12.23",
			AssetName:     assetName,
			SHA256:        sumHex,
			StagedAt:      time.Now().UTC().Format(time.RFC3339),
			Attempts:      attempts,
		})
		if err != nil {
			t.Fatal(err)
		}
		return assetPath
	}

	t.Run("normal quit applies without relaunch", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "pending")
		stagePending(t, dir, "v2026.12.29", 0)

		u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.23"})
		u.pendingDirFn = func() (string, error) { return dir, nil }
		u.platformCapFn = func() (bool, string) { return true, "" }
		u.deferApplyOnQuit = false
		u.pending = &pendingDesktopUpdate{
			TargetVersion: "v2026.12.29",
			FromVersion:   "v2026.12.23",
			AssetName:     assetName,
			SHA256:        sumHex,
		}
		u.status.Phase = "ready_to_restart"
		u.status.Running = false

		var gotRelaunch bool
		var called bool
		u.installDesktopFn = func(_ context.Context, _ string, gotName string, relaunch bool) error {
			called = true
			gotRelaunch = relaunch
			if gotName != assetName {
				return fmt.Errorf("got asset %q", gotName)
			}
			return nil
		}

		if !u.ApplyPendingOnQuit() {
			t.Fatal("expected ApplyPendingOnQuit to return true")
		}
		if !called || gotRelaunch {
			t.Fatalf("expected installDesktopFn called with relaunch=false, got called=%v relaunch=%v", called, gotRelaunch)
		}
		if _, err := os.Stat(filepath.Join(dir, pendingUpdateManifestFile)); !os.IsNotExist(err) {
			t.Fatalf("expected manifest removed after quit apply, err=%v", err)
		}
	})

	t.Run("linux deferred quit keeps manifest for next startup", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "pending")
		stagePending(t, dir, "v2026.12.29", 0)

		u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.23"})
		u.pendingDirFn = func() (string, error) { return dir, nil }
		u.deferApplyOnQuit = true
		u.pending = &pendingDesktopUpdate{
			TargetVersion: "v2026.12.29",
			AssetName:     assetName,
			SHA256:        sumHex,
		}
		u.status.Phase = "ready_to_restart"

		if u.ApplyPendingOnQuit() {
			t.Fatal("expected deferred quit to return false")
		}
		if _, err := os.Stat(filepath.Join(dir, pendingUpdateManifestFile)); err != nil {
			t.Fatalf("expected manifest to remain on disk, err=%v", err)
		}
	})

	t.Run("startup recovery installs and relaunches after force quit", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "pending")
		stagePending(t, dir, "v2026.12.29", 0)

		u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.23"})
		u.pendingDirFn = func() (string, error) { return dir, nil }
		u.platformCapFn = func() (bool, string) { return true, "" }

		var called bool
		var gotRelaunch bool
		u.installDesktopFn = func(_ context.Context, assetPath, gotName string, relaunch bool) error {
			called = true
			gotRelaunch = relaunch
			if gotName != assetName {
				return fmt.Errorf("got asset %q", gotName)
			}
			// Verify anti-loop attempt counter was persisted before running installer.
			m, err := loadPendingUpdate(dir)
			if err != nil {
				return fmt.Errorf("expected manifest with incremented attempts: %w", err)
			}
			if m.Attempts != 1 {
				return fmt.Errorf("manifest attempts = %d, want 1", m.Attempts)
			}
			if _, err := os.Stat(assetPath); err != nil {
				return err
			}
			return nil
		}

		if !u.applyPendingOnStartup() {
			t.Fatal("expected applyPendingOnStartup to return true")
		}
		if !called || !gotRelaunch {
			t.Fatalf("expected installDesktopFn(relaunch=true), got called=%v relaunch=%v", called, gotRelaunch)
		}
		if _, err := os.Stat(filepath.Join(dir, pendingUpdateManifestFile)); !os.IsNotExist(err) {
			t.Fatalf("expected manifest removed after startup apply, err=%v", err)
		}
	})

	t.Run("startup recovery skips and cleans up when already updated", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "pending")
		stagePending(t, dir, "v2026.12.29", 0)

		u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.29"})
		u.pendingDirFn = func() (string, error) { return dir, nil }
		u.platformCapFn = func() (bool, string) { return true, "" }
		u.installDesktopFn = func(context.Context, string, string, bool) error {
			t.Fatal("installer must not run when already on target version")
			return nil
		}

		if u.applyPendingOnStartup() {
			t.Fatal("expected applyPendingOnStartup to return false")
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("expected pending dir cleaned up, err=%v", err)
		}
	})

	t.Run("startup recovery respects anti-loop attempts limit", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "pending")
		stagePending(t, dir, "v2026.12.29", maxPendingStartupAttempts)

		u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.23"})
		u.pendingDirFn = func() (string, error) { return dir, nil }
		u.platformCapFn = func() (bool, string) { return true, "" }
		u.installDesktopFn = func(context.Context, string, string, bool) error {
			t.Fatal("installer must not run once anti-loop budget is exhausted")
			return nil
		}

		if u.applyPendingOnStartup() {
			t.Fatal("expected applyPendingOnStartup to return false")
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("expected pending dir cleaned up, err=%v", err)
		}
	})

	t.Run("startup recovery rejects tampered asset checksum", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "pending")
		assetPath := stagePending(t, dir, "v2026.12.29", 0)
		if err := os.WriteFile(assetPath, []byte("tampered"), 0o600); err != nil {
			t.Fatal(err)
		}

		u := newDesktopUpdater(desktopUpdaterOptions{Version: "v2026.12.23"})
		u.pendingDirFn = func() (string, error) { return dir, nil }
		u.platformCapFn = func() (bool, string) { return true, "" }
		u.installDesktopFn = func(context.Context, string, string, bool) error {
			t.Fatal("installer must not run on tampered asset")
			return nil
		}

		if u.applyPendingOnStartup() {
			t.Fatal("expected applyPendingOnStartup to return false on checksum mismatch")
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("expected tampered pending dir cleaned up, err=%v", err)
		}
	})
}

func TestDesktopUpdaterCancelDuringDownload(t *testing.T) {
	const origin = "http://127.0.0.1:16370"
	const assetName = "Myaaw-v2026.12.29-darwin-arm64.dmg"
	pendingDir := filepath.Join(t.TempDir(), "pending-cancel")

	downloadStarted := make(chan struct{})
	u := newDesktopUpdater(desktopUpdaterOptions{
		Version:       "v2026.12.23",
		ReleaseAPIURL: "https://mock-release.test/releases/latest",
	})
	defer u.Close()
	u.pendingDirFn = func() (string, error) { return pendingDir, nil }
	u.platformCapFn = func() (bool, string) { return true, "" }
	u.assetNameFn = func() string { return "Myaaw-darwin-arm64.dmg" }
	u.httpTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/releases/latest":
			rel := updaterGithubRelease{
				TagName: "v2026.12.29",
				Assets: []updaterReleaseAsset{
					{Name: assetName, Size: 1024, BrowserDownloadURL: "https://mock-release.test/asset"},
					{Name: "SHA256SUMS", BrowserDownloadURL: "https://mock-release.test/sums"},
				},
			}
			body, _ := json.Marshal(rel)
			return mockHTTPResponse(http.StatusOK, body, nil), nil
		case "/sums":
			return mockHTTPResponse(http.StatusOK, []byte(strings.Repeat("a", 64)+"  "+assetName+"\n"), nil), nil
		case "/asset":
			close(downloadStarted)
			<-r.Context().Done()
			return nil, r.Context().Err()
		default:
			return mockHTTPResponse(http.StatusNotFound, nil, nil), nil
		}
	})

	h := withDesktopUpdater(http.NotFoundHandler(), origin, u)
	req := httptest.NewRequest(http.MethodPost, desktopUpdateApplyPath, strings.NewReader(`{"updateDesktop":true}`))
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("got %d, want 202", rec.Code)
	}

	select {
	case <-downloadStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for download start")
	}

	if !u.IsBusy() {
		t.Fatal("expected IsBusy=true while download is active")
	}

	u.Cancel()

	final := waitForUpdaterCondition(t, u, 5*time.Second, func(s desktopUpdateStatus) bool {
		return !s.Running && s.Phase == "error"
	})
	if u.IsBusy() {
		t.Fatalf("expected IsBusy=false after cancel, status=%+v", final)
	}
	if _, err := os.Stat(filepath.Join(pendingDir, pendingUpdateManifestFile)); !os.IsNotExist(err) {
		t.Fatalf("cancelled download must not write pending manifest, err=%v", err)
	}
}
