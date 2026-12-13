package webuiserver

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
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

func TestSetCookieRewriteAPIProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/login":
			w.Header().Add("Set-Cookie", "myaaw_refresh=tok123; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Strict")
			w.Header().Add("Set-Cookie", "aux=val1; Path=/auth; Domain=upstream.example; Secure")
			w.Header().Add("Set-Cookie", "escape=val2; Path=/../../other; HttpOnly; Secure")
			w.WriteHeader(http.StatusOK)
		case "/auth/logout":
			w.Header().Add("Set-Cookie", "myaaw_refresh=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Strict")
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	h := NewHandler(Options{
		Assets:     testAssets(),
		APIBaseURL: upstream.URL,
	})

	t.Run("plain HTTP strips Secure and scopes paths to /api/", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:6369/api/auth/login", nil)
		req.RemoteAddr = "127.0.0.1:51234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		res := rec.Result()
		defer res.Body.Close()
		rawHeaders := res.Header.Values("Set-Cookie")
		if len(rawHeaders) != 3 {
			t.Fatalf("Set-Cookie header count = %d, want 3 (%v)", len(rawHeaders), rawHeaders)
		}

		byName := make(map[string]*http.Cookie)
		for _, c := range res.Cookies() {
			byName[c.Name] = c
		}

		ref := byName["myaaw_refresh"]
		if ref == nil {
			t.Fatalf("missing myaaw_refresh cookie: %v", rawHeaders)
		}
		if ref.Value != "tok123" || ref.Path != "/api/" || !ref.HttpOnly || ref.Secure || ref.SameSite != http.SameSiteStrictMode || ref.MaxAge != 2592000 || ref.Domain != "" {
			t.Fatalf("unexpected rewritten refresh cookie: %+v (raw=%q)", ref, rawHeaders[0])
		}

		aux := byName["aux"]
		if aux == nil || aux.Path != "/api/auth" || aux.Secure || aux.Domain != "" {
			t.Fatalf("unexpected rewritten aux cookie: %+v", aux)
		}

		esc := byName["escape"]
		if esc == nil || esc.Path != "/api/other" || esc.Secure {
			t.Fatalf("unexpected rewritten traversal cookie: %+v", esc)
		}
	})

	t.Run("cookie deletion preserves Max-Age=0 and Path=/api/", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:6369/api/auth/logout", nil)
		req.RemoteAddr = "127.0.0.1:51234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		cookies := rec.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("cookies = %v, want 1", cookies)
		}
		if cookies[0].Name != "myaaw_refresh" || cookies[0].Path != "/api/" || cookies[0].MaxAge >= 0 || cookies[0].Secure {
			t.Fatalf("unexpected delete cookie: %+v raw=%q", cookies[0], rec.Header().Get("Set-Cookie"))
		}
	})

	t.Run("trusted proxy X-Forwarded-Proto=https preserves Secure", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:6369/api/auth/login", nil)
		req.RemoteAddr = "127.0.0.1:51234"
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%q", rec.Code, rec.Body.String())
		}
		cookies := rec.Result().Cookies()
		if len(cookies) != 3 {
			t.Fatalf("cookie count = %d, want 3", len(cookies))
		}
		for _, c := range cookies {
			if !c.Secure {
				t.Fatalf("cookie %s lost Secure behind trusted HTTPS proxy: %+v", c.Name, c)
			}
			if !strings.HasPrefix(c.Path, "/api/") {
				t.Fatalf("cookie %s path = %q, want /api/ prefix", c.Name, c.Path)
			}
		}
	})

	t.Run("untrusted remote spoofing X-Forwarded-Proto=https over HTTP still strips Secure", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://example.com/api/auth/login", nil)
		req.RemoteAddr = "198.51.100.7:51234"
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%q", rec.Code, rec.Body.String())
		}
		cookies := rec.Result().Cookies()
		if len(cookies) != 3 {
			t.Fatalf("cookie count = %d, want 3", len(cookies))
		}
		for _, c := range cookies {
			if c.Secure {
				t.Fatalf("cookie %s kept Secure for untrusted spoofed proto: %+v", c.Name, c)
			}
		}
	})

	t.Run("direct TLS from untrusted remote preserves Secure even if X-Forwarded-Proto=http is spoofed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "https://example.com/api/auth/login", nil)
		req.RemoteAddr = "198.51.100.7:51234"
		req.TLS = &tls.ConnectionState{}
		req.Header.Set("X-Forwarded-Proto", "http")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%q", rec.Code, rec.Body.String())
		}
		cookies := rec.Result().Cookies()
		if len(cookies) != 3 {
			t.Fatalf("cookie count = %d, want 3", len(cookies))
		}
		for _, c := range cookies {
			if !c.Secure {
				t.Fatalf("cookie %s lost Secure on direct TLS: %+v", c.Name, c)
			}
		}
	})
}

func TestDynamicProxyCookieIsolationAndRewrite(t *testing.T) {
	newAuthUpstream := func(token string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "https://remote.example")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			switch r.URL.Path {
			case "/auth/login":
				w.Header().Add("Set-Cookie", "myaaw_refresh="+token+"; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Strict")
				w.Header().Add("Set-Cookie", "traversal=bad; Path=/../../api/; HttpOnly; Secure")
				writeJSON(w, http.StatusOK, map[string]string{"issued": token})
			case "/auth/refresh":
				var got []string
				for _, c := range r.Cookies() {
					got = append(got, c.Name+"="+c.Value)
				}
				writeJSON(w, http.StatusOK, map[string]any{"cookies": got})
			default:
				http.NotFound(w, r)
			}
		}))
	}

	localAPI := newAuthUpstream("token-local")
	defer localAPI.Close()
	serverA := newAuthUpstream("token-server-a")
	defer serverA.Close()
	serverB := newAuthUpstream("token-server-b")
	defer serverB.Close()

	h := NewHandler(Options{
		Assets:                   testAssets(),
		APIBaseURL:               localAPI.URL,
		Desktop:                  true,
		DeviceName:               "MacBook-Pro",
		EnableDynamicRemoteProxy: true,
	})
	srv := httptest.NewServer(h)
	defer srv.Close()

	hostA := strings.TrimPrefix(serverA.URL, "http://")
	hostB := strings.TrimPrefix(serverB.URL, "http://")

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}

	login := func(endpoint, wantPath string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", srv.URL)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST %s = %d", endpoint, resp.StatusCode)
		}
		if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("desktop mode leaked upstream CORS header on %s: %q", endpoint, got)
		}

		var ref *http.Cookie
		for _, c := range resp.Cookies() {
			if c.Name == "myaaw_refresh" {
				ref = c
			}
			if c.Secure {
				t.Fatalf("%s cookie %s still has Secure on HTTP loopback", endpoint, c.Name)
			}
			if !strings.HasPrefix(c.Path, wantPath) {
				t.Fatalf("%s cookie %s path = %q, must be jailed under %q", endpoint, c.Name, c.Path, wantPath)
			}
		}
		if ref == nil || ref.Path != wantPath || !ref.HttpOnly || ref.SameSite != http.SameSiteStrictMode {
			t.Fatalf("%s refresh cookie = %+v, want Path=%q HttpOnly SameSite=Strict", endpoint, ref, wantPath)
		}
	}

	login("/api/auth/login", "/api/")
	login("/_webui/proxy/http/"+hostA+"/auth/login", "/_webui/proxy/http/"+hostA+"/")
	login("/_webui/proxy/http/"+hostB+"/auth/login", "/_webui/proxy/http/"+hostB+"/")

	checkRefreshCookies := func(endpoint, wantCookie string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", srv.URL)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body struct {
			Cookies []string `json:"cookies"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode %s: %v", endpoint, err)
		}
		if len(body.Cookies) != 1 || body.Cookies[0] != wantCookie {
			t.Fatalf("POST %s received cookies %v, want exactly [%q]", endpoint, body.Cookies, wantCookie)
		}
	}

	checkRefreshCookies("/api/auth/refresh", "myaaw_refresh=token-local")
	checkRefreshCookies("/_webui/proxy/http/"+hostA+"/auth/refresh", "myaaw_refresh=token-server-a")
	checkRefreshCookies("/_webui/proxy/http/"+hostB+"/auth/refresh", "myaaw_refresh=token-server-b")

	// Reject semicolon in dynamic proxy host to prevent cookie attribute injection.
	badHostURL, _ := url.Parse(srv.URL + "/_webui/proxy/http/evil;Path=/auth/login")
	badResp, err := http.Get(badHostURL.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("semicolon host status = %d, want 400", badResp.StatusCode)
	}
}

func TestTrustedProxyIPAndProtoNormalization(t *testing.T) {
	type captured struct {
		XFF       []string `json:"xff"`
		RealIP    []string `json:"real_ip"`
		Proto     []string `json:"proto"`
		Client    []string `json:"client"`
		Device    []string `json:"device"`
		UserAgent string   `json:"user_agent"`
		Cookie    string   `json:"cookie"`
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, captured{
			XFF:       r.Header.Values("X-Forwarded-For"),
			RealIP:    r.Header.Values("X-Real-IP"),
			Proto:     r.Header.Values("X-Forwarded-Proto"),
			Client:    r.Header.Values("X-Myaaw-Client"),
			Device:    r.Header.Values("X-Myaaw-Device"),
			UserAgent: r.Header.Get("User-Agent"),
			Cookie:    r.Header.Get("Cookie"),
		})
	}))
	defer upstream.Close()
	host := strings.TrimPrefix(upstream.URL, "http://")

	runCapture := func(t *testing.T, h http.Handler, req *http.Request) captured {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%q", rec.Code, rec.Body.String())
		}
		var got captured
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode capture: %v", err)
		}
		return got
	}

	t.Run("untrusted remote strips and overwrites spoofed forwarding and device headers on /api and dynamic proxy", func(t *testing.T) {
		h := NewHandler(Options{
			Assets:                   testAssets(),
			APIBaseURL:               upstream.URL,
			EnableDynamicRemoteProxy: true,
		})

		for _, targetPath := range []string{"/api/auth/login", "/_webui/proxy/http/" + host + "/auth/login"} {
			req := httptest.NewRequest(http.MethodPost, "http://webui.local"+targetPath, nil)
			req.RemoteAddr = "198.51.100.7:54321"
			req.Header.Add("X-Forwarded-For", "10.0.0.1")
			req.Header.Add("X-Forwarded-For", "10.0.0.2")
			req.Header.Set("X-Real-IP", "10.0.0.3")
			req.Header.Set("X-Forwarded-Proto", "https")
			req.Header.Set("X-Myaaw-Device", "Spoofed-Mac")
			req.Header.Set("X-Myaaw-Client", "web")
			req.Header.Set("User-Agent", "Mozilla/5.0 TestBrowser")
			req.Header.Set("Cookie", "myaaw_refresh=abc")

			got := runCapture(t, h, req)
			if len(got.XFF) != 1 || got.XFF[0] != "198.51.100.7" {
				t.Fatalf("%s X-Forwarded-For = %v, want [198.51.100.7]", targetPath, got.XFF)
			}
			if len(got.RealIP) != 1 || got.RealIP[0] != "198.51.100.7" {
				t.Fatalf("%s X-Real-IP = %v, want [198.51.100.7]", targetPath, got.RealIP)
			}
			if len(got.Proto) != 1 || got.Proto[0] != "http" {
				t.Fatalf("%s X-Forwarded-Proto = %v, want [http]", targetPath, got.Proto)
			}
			if len(got.Device) != 0 {
				t.Fatalf("%s X-Myaaw-Device = %v, want stripped", targetPath, got.Device)
			}
			if len(got.Client) != 1 || got.Client[0] != "web" {
				t.Fatalf("%s X-Myaaw-Client = %v, want [web]", targetPath, got.Client)
			}
			if got.UserAgent != "Mozilla/5.0 TestBrowser" || got.Cookie != "myaaw_refresh=abc" {
				t.Fatalf("%s lost UA/Cookie: %+v", targetPath, got)
			}
		}
	})

	t.Run("trusted proxy preserves real client IP right-to-left and X-Forwarded-Proto", func(t *testing.T) {
		h := NewHandler(Options{
			Assets:         testAssets(),
			APIBaseURL:     upstream.URL,
			TrustedProxies: "127.0.0.1/32, ::1/128, 173.245.48.0/20",
		})

		// Multi-hop: client spoofed 1.2.3.4, real client is 203.0.113.9, Cloudflare edge is 173.245.48.10 (trusted), nginx is 127.0.0.1 (trusted).
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:6369/api/auth/login", nil)
		req.RemoteAddr = "127.0.0.1:44444"
		req.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.9, 173.245.48.10")
		req.Header.Set("X-Real-IP", "9.9.9.9")
		req.Header.Set("X-Forwarded-Proto", "https")

		got := runCapture(t, h, req)
		if len(got.XFF) != 1 || got.XFF[0] != "203.0.113.9" {
			t.Fatalf("X-Forwarded-For = %v, want [203.0.113.9]", got.XFF)
		}
		if len(got.RealIP) != 1 || got.RealIP[0] != "203.0.113.9" {
			t.Fatalf("X-Real-IP = %v, want [203.0.113.9]", got.RealIP)
		}
		if len(got.Proto) != 1 || got.Proto[0] != "https" {
			t.Fatalf("X-Forwarded-Proto = %v, want [https]", got.Proto)
		}

		// Trusted proxy sending only X-Real-IP (no XFF).
		req2 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:6369/api/auth/login", nil)
		req2.RemoteAddr = "[::1]:44444"
		req2.Header.Set("X-Real-IP", "100.64.1.23")
		req2.Header.Set("X-Forwarded-Proto", "https")
		got2 := runCapture(t, h, req2)
		if len(got2.XFF) != 1 || got2.XFF[0] != "100.64.1.23" || len(got2.RealIP) != 1 || got2.RealIP[0] != "100.64.1.23" {
			t.Fatalf("X-Real-IP fallback got XFF=%v RealIP=%v", got2.XFF, got2.RealIP)
		}

		// Spoofed leftmost proto with trusted proxy appending real proto.
		req3 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:6369/api/auth/login", nil)
		req3.RemoteAddr = "127.0.0.1:44444"
		req3.Header.Set("X-Forwarded-Proto", "https, http")
		got3 := runCapture(t, h, req3)
		if len(got3.Proto) != 1 || got3.Proto[0] != "http" {
			t.Fatalf("rightmost proto = %v, want [http]", got3.Proto)
		}
	})

	t.Run("MYAAW_TRUSTED_PROXIES env configures trusted range", func(t *testing.T) {
		t.Setenv("MYAAW_TRUSTED_PROXIES", "10.20.0.0/16")
		h := NewHandler(Options{
			Assets:     testAssets(),
			APIBaseURL: upstream.URL,
		})

		// Trusted Docker/bridge proxy IP.
		req := httptest.NewRequest(http.MethodPost, "http://webui/api/auth/login", nil)
		req.RemoteAddr = "10.20.1.5:12345"
		req.Header.Set("X-Forwarded-For", "203.0.113.42")
		req.Header.Set("X-Forwarded-Proto", "https")
		got := runCapture(t, h, req)
		if got.XFF[0] != "203.0.113.42" || got.Proto[0] != "https" {
			t.Fatalf("env trusted proxy got %+v", got)
		}

		// Loopback is no longer trusted when explicitly overridden to 10.20.0.0/16.
		req2 := httptest.NewRequest(http.MethodPost, "http://webui/api/auth/login", nil)
		req2.RemoteAddr = "127.0.0.1:12345"
		req2.Header.Set("X-Forwarded-For", "203.0.113.42")
		req2.Header.Set("X-Forwarded-Proto", "https")
		got2 := runCapture(t, h, req2)
		if got2.XFF[0] != "127.0.0.1" || got2.Proto[0] != "http" {
			t.Fatalf("non-listed loopback should not be trusted: %+v", got2)
		}
	})
}

func TestDesktopHeadersOverwriteAndWebStripping(t *testing.T) {
	type captured struct {
		Client []string `json:"client"`
		Device []string `json:"device"`
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, captured{
			Client: r.Header.Values("X-Myaaw-Client"),
			Device: r.Header.Values("X-Myaaw-Device"),
		})
	}))
	defer upstream.Close()
	host := strings.TrimPrefix(upstream.URL, "http://")

	t.Run("desktop mode overwrites X-Myaaw-Client and sanitized X-Myaaw-Device via Set", func(t *testing.T) {
		h := NewHandler(Options{
			Assets:                   testAssets(),
			APIBaseURL:               upstream.URL,
			Desktop:                  true,
			DeviceName:               "  MacBook-Pro-Andi\r\n\x00  ",
			EnableDynamicRemoteProxy: true,
		})

		for _, targetPath := range []string{"/api/auth/login", "/_webui/proxy/http/" + host + "/auth/login"} {
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:36369"+targetPath, nil)
			req.Header.Add("X-Myaaw-Client", "web")
			req.Header.Add("X-Myaaw-Client", "api")
			req.Header.Add("X-Myaaw-Device", "Spoofed-Device")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status = %d body=%q", targetPath, rec.Code, rec.Body.String())
			}

			var got captured
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("%s decode: %v", targetPath, err)
			}
			if len(got.Client) != 1 || got.Client[0] != "desktop" {
				t.Fatalf("%s X-Myaaw-Client = %v, want single [desktop]", targetPath, got.Client)
			}
			if len(got.Device) != 1 || got.Device[0] != "MacBook-Pro-Andi" {
				t.Fatalf("%s X-Myaaw-Device = %v, want single [MacBook-Pro-Andi]", targetPath, got.Device)
			}
		}
	})

	t.Run("desktop mode with empty DeviceName clears incoming X-Myaaw-Device", func(t *testing.T) {
		h := NewHandler(Options{
			Assets:     testAssets(),
			APIBaseURL: upstream.URL,
			Desktop:    true,
			DeviceName: "",
		})
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:36369/api/auth/login", nil)
		req.Header.Set("X-Myaaw-Device", "Injected")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%q", rec.Code, rec.Body.String())
		}

		var got captured
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(got.Client) != 1 || got.Client[0] != "desktop" {
			t.Fatalf("X-Myaaw-Client = %v, want [desktop]", got.Client)
		}
		if len(got.Device) != 0 {
			t.Fatalf("X-Myaaw-Device = %v, want empty", got.Device)
		}
	})

	t.Run("non-desktop mode always deletes X-Myaaw-Device and never injects X-Myaaw-Client", func(t *testing.T) {
		h := NewHandler(Options{
			Assets:     testAssets(),
			APIBaseURL: upstream.URL,
			Desktop:    false,
			DeviceName: "Should-Be-Ignored",
		})
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:6369/api/auth/refresh", nil)
		req.Header.Set("X-Myaaw-Device", "Spoofed-Laptop")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%q", rec.Code, rec.Body.String())
		}

		var got captured
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(got.Device) != 0 {
			t.Fatalf("X-Myaaw-Device = %v, want stripped in non-desktop mode", got.Device)
		}
		if len(got.Client) != 0 {
			t.Fatalf("X-Myaaw-Client = %v, want absent when caller omitted it", got.Client)
		}
	})
}

func TestSanitizeDeviceName(t *testing.T) {
	if got := SanitizeDeviceName("  Laptop\r\n\t\x00Pro  "); got != "LaptopPro" {
		t.Fatalf("SanitizeDeviceName control chars = %q, want %q", got, "LaptopPro")
	}
	longName := strings.Repeat("あ", 80)
	got := SanitizeDeviceName(longName)
	if len([]rune(got)) != MaxDeviceNameLength {
		t.Fatalf("SanitizeDeviceName rune len = %d, want %d", len([]rune(got)), MaxDeviceNameLength)
	}
}

func TestRewriteSetCookieHeadersHTTPSDynamicScopeAndFallback(t *testing.T) {
	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Add("Set-Cookie", "myaaw_refresh=tok; Path=/; HttpOnly; Secure; SameSite=Strict; Max-Age=2592000")
	resp.Header.Add("Set-Cookie", "myaaw_refresh=tok2; Path=/v1/auth/; Domain=cp.example.com; Secure")
	rewriteSetCookieHeaders(resp, "/_webui/proxy/https/cp.example.com", "/v1", true)

	cookies := resp.Cookies()
	if len(cookies) != 2 {
		t.Fatalf("cookies count = %d, want 2", len(cookies))
	}
	if cookies[0].Path != "/_webui/proxy/https/cp.example.com/" || cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie[0] = %+v", cookies[0])
	}
	if cookies[1].Path != "/_webui/proxy/https/cp.example.com/auth/" || cookies[1].Secure || cookies[1].Domain != "" {
		t.Fatalf("cookie[1] = %+v", cookies[1])
	}

	// Fallback rewriter still scopes path, strips Domain and Secure.
	fb := rewriteRawSetCookieFallback("bad name=val; Path=/; Domain=evil.test; Secure; HttpOnly", "/api", "", true)
	if !strings.Contains(fb, "Path=/api/") || strings.Contains(fb, "Secure") || strings.Contains(fb, "Domain=") {
		t.Fatalf("unexpected fallback rewrite: %q", fb)
	}
}
