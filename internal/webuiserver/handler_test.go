package webuiserver

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func testAssets() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                  {Data: []byte("<!doctype html><html><body>SPA</body></html>")},
		"offline.html":                {Data: []byte("<!doctype html><html><body>OFFLINE</body></html>")},
		"sw.js":                       {Data: []byte("self.addEventListener('fetch', () => {});")},
		"_app/immutable/entry/app.js": {Data: []byte("console.log('ok');")},
	}
}

func TestHealthAndStaticSPA(t *testing.T) {
	h := NewHandler(Options{Assets: testAssets()})

	// /health
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "OK" {
		t.Fatalf("/health = %d %q, want 200 OK", rec.Code, rec.Body.String())
	}

	// SPA nested route falls back to index.html with X-Robots-Tag
	req = httptest.NewRequest(http.MethodGet, "/app/groups/abc-123", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SPA") {
		t.Fatalf("SPA fallback = %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Robots-Tag"); got != "noindex, nofollow, noarchive" {
		t.Fatalf("X-Robots-Tag = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("index Cache-Control = %q, want no-cache", got)
	}

	// Prerendered /offline route serves offline.html
	req = httptest.NewRequest(http.MethodGet, "/offline", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "OFFLINE") {
		t.Fatalf("/offline = %d %q", rec.Code, rec.Body.String())
	}

	// Immutable asset gets long cache header
	req = httptest.NewRequest(http.MethodGet, "/_app/immutable/entry/app.js", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("immutable asset = %d cache=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}

func TestRuntimeConfigAndPublicModeGuard(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"api_url":"https://cp.example.com","version":"v2026.12.7","public":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(tmp, "myaaw")
	if err := os.WriteFile(binPath, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(Options{
		Assets:     testAssets(),
		ConfigPath: cfgPath,
		BinaryPath: binPath,
		Desktop:    true,
	})

	req := httptest.NewRequest(http.MethodGet, "/_webui/config", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/_webui/config status = %d", rec.Code)
	}

	var got RuntimeConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if got.APIURL != "https://cp.example.com" || !got.BinaryInstalled || !got.PublicMode || got.WebUIVersion != "v2026.12.7" || !got.Desktop {
		t.Fatalf("unexpected runtime config: %+v", got)
	}

	// Public mode must hide all /setup paths with 404.
	for _, p := range []string{"/setup", "/setup/status", "/setup/token", "/setup/progress", "/setup/install"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("public mode %s = %d, want 404", p, rec.Code)
		}
	}
}

func TestAPIReverseProxyAndSSE(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/stream" {
			if r.Header.Get("Authorization") != "Bearer secret" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if r.Header.Get("Origin") != "" {
				http.Error(w, "origin not stripped", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			_, _ = io.WriteString(w, "data: hello\n\n")
			if flusher != nil {
				flusher.Flush()
			}
			_, _ = io.WriteString(w, "data: world\n\n")
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	h := NewHandler(Options{
		Assets:     testAssets(),
		APIBaseURL: upstream.URL,
	})
	srv := httptest.NewServer(h)
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/stream?foo=bar", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Origin", "wails://wails.localhost")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("proxy request failed: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("proxy status = %d body=%q", resp.StatusCode, string(body))
	}
	if !strings.Contains(string(body), "data: hello") || !strings.Contains(string(body), "data: world") {
		t.Fatalf("unexpected SSE body: %q", string(body))
	}
}

func TestDynamicRemoteProxyDesktopOnly(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			http.Error(w, "origin leaked", http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"path":  r.URL.Path,
			"query": r.URL.RawQuery,
		})
	}))
	defer remote.Close()

	host := strings.TrimPrefix(remote.URL, "http://")

	// Disabled by default (falls back to SPA index.html instead of proxying).
	webHandler := NewHandler(Options{Assets: testAssets()})
	rec := httptest.NewRecorder()
	webHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/_webui/proxy/http/"+host+"/health", nil))
	if !strings.Contains(rec.Body.String(), "SPA") {
		t.Fatalf("expected SPA fallback when dynamic proxy disabled, got %q", rec.Body.String())
	}

	// Enabled in desktop mode.
	desktopHandler := NewHandler(Options{
		Assets:                   testAssets(),
		Desktop:                  true,
		EnableDynamicRemoteProxy: true,
	})
	srv := httptest.NewServer(desktopHandler)
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/_webui/proxy/http/"+host+"/agents/a1/fs/raw?path=hello.txt", nil)
	req.Header.Set("Origin", srv.URL)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var payload map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode dynamic proxy response: %v", err)
	}
	if payload["path"] != "/agents/a1/fs/raw" || payload["query"] != "path=hello.txt" {
		t.Fatalf("unexpected proxied payload: %+v", payload)
	}
}

func TestSetupInstallFlow(t *testing.T) {
	assetName, err := binaryAssetName()
	if err != nil {
		t.Skip(err)
	}

	fakeBinary := []byte("#!/bin/sh\necho fake-myaaw\n")
	sum := sha256.Sum256(fakeBinary)
	checksumLine := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

	var releaseSrv *httptest.Server
	releaseSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			writeJSON(w, http.StatusOK, githubRelease{
				Assets: []releaseAsset{
					{Name: assetName, BrowserDownloadURL: releaseSrv.URL + "/bin"},
					{Name: "SHA256SUMS", BrowserDownloadURL: releaseSrv.URL + "/sums"},
				},
			})
		case "/bin":
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(fakeBinary)))
			_, _ = w.Write(fakeBinary)
		case "/sums":
			_, _ = io.WriteString(w, checksumLine)
		default:
			http.NotFound(w, r)
		}
	}))
	defer releaseSrv.Close()

	targetBin := filepath.Join(t.TempDir(), "bin", "myaaw")
	started := false
	pubFalse := false

	h := NewHandler(Options{
		Assets:        testAssets(),
		PublicMode:    &pubFalse,
		BinaryPath:    targetBin,
		ReleaseAPIURL: releaseSrv.URL + "/release",
		HTTPClient:    releaseSrv.Client(),
		StartControlPlane: func(bin, apiURL string) error {
			if bin != targetBin {
				return fmt.Errorf("unexpected bin %q", bin)
			}
			started = true
			return nil
		},
	})

	// 1. Issue token
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/setup/token", nil))
	var tokResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tokResp); err != nil || tokResp.Token == "" {
		t.Fatalf("GET /setup/token failed: %d %q", rec.Code, rec.Body.String())
	}

	// 2. Reject cross-origin install
	badOriginReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:5050/setup/install", nil)
	badOriginReq.Header.Set("Origin", "https://evil.example")
	badOriginReq.Header.Set("x-setup-token", tokResp.Token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, badOriginReq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status = %d, want 403", rec.Code)
	}

	// 3. Reject missing token
	badTokReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:5050/setup/install", nil)
	badTokReq.Header.Set("Origin", "http://127.0.0.1:5050")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, badTokReq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing token status = %d, want 403", rec.Code)
	}

	// 4. Valid install
	okReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:5050/setup/install", nil)
	okReq.Header.Set("Origin", "http://127.0.0.1:5050")
	okReq.Header.Set("x-setup-token", tokResp.Token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, okReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("install status = %d body=%q", rec.Code, rec.Body.String())
	}
	if !started {
		t.Fatal("StartControlPlane was not called")
	}
	written, err := os.ReadFile(targetBin)
	if err != nil || string(written) != string(fakeBinary) {
		t.Fatalf("written binary mismatch: err=%v", err)
	}

	// 5. Progress reports done
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/setup/progress", nil))
	var prog InstallProgress
	_ = json.Unmarshal(rec.Body.Bytes(), &prog)
	if prog.Phase != "done" || prog.Percent != 100 {
		t.Fatalf("progress = %+v, want done/100", prog)
	}
}

func TestDesktopSameOriginPOSTAndGuards(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		writeJSON(w, http.StatusOK, map[string]string{"received": string(body)})
	}))
	defer upstream.Close()

	h := NewHandler(Options{
		Assets:                   testAssets(),
		APIBaseURL:               upstream.URL,
		Desktop:                  true,
		EnableDynamicRemoteProxy: true,
	})
	srv := httptest.NewServer(h)
	defer srv.Close()

	// Service worker is disabled in desktop mode.
	swResp, err := http.Get(srv.URL + "/service-worker.js")
	if err != nil {
		t.Fatal(err)
	}
	_ = swResp.Body.Close()
	if swResp.StatusCode != http.StatusNotFound {
		t.Fatalf("desktop /service-worker.js = %d, want 404", swResp.StatusCode)
	}

	// Root landing page redirects to /login in desktop mode across all OSes.
	noFollow := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	rootResp, err := noFollow.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = rootResp.Body.Close()
	if rootResp.StatusCode != http.StatusFound || rootResp.Header.Get("Location") != "/login" {
		t.Fatalf("desktop / = (%d, %q), want (302, /login)", rootResp.StatusCode, rootResp.Header.Get("Location"))
	}

	// Cross-origin dynamic proxy request is rejected.
	host := strings.TrimPrefix(upstream.URL, "http://")
	badReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/_webui/proxy/http/"+host+"/auth/login", strings.NewReader(`{}`))
	badReq.Header.Set("Origin", "https://evil.example")
	badResp, err := http.DefaultClient.Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign dynamic proxy status = %d, want 403", badResp.StatusCode)
	}

	// Same-origin POST JSON body arrives intact.
	postReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/auth/login", strings.NewReader(`{"username":"myaaw","password":"secret"}`))
	postReq.Header.Set("Origin", srv.URL)
	postReq.Header.Set("Content-Type", "application/json")
	postResp, err := http.DefaultClient.Do(postReq)
	if err != nil {
		t.Fatal(err)
	}
	defer postResp.Body.Close()
	var got map[string]string
	if err := json.NewDecoder(postResp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got["received"] != `{"username":"myaaw","password":"secret"}` {
		t.Fatalf("received body = %q", got["received"])
	}
}
