package controlplane

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"myaaw/internal/agent/approvals"
	"myaaw/internal/agentdir"
	"myaaw/internal/obs"
	"myaaw/internal/services/controlplane/service"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/crypto/bcrypt"
)

func TestRouterRequiresAuth(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)

	req := httptest.NewRequest("GET", "/agents", nil)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestRouterReportsBinaryVersion(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	const version = "v2026.11.20"
	app, err := newApp(version)
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}

	doJSON(t, app, "GET", "/version", "", "", fiber.StatusUnauthorized, nil)
	var result struct {
		Version string `json:"version"`
	}
	doJSON(t, app, "GET", "/version", login(t, app), "", fiber.StatusOK, &result)
	if result.Version != version {
		t.Fatalf("version = %q, want %q", result.Version, version)
	}
}

func TestRouterListsOnboardingCapabilities(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	var caps struct {
		Providers []struct {
			ID             string `json:"id"`
			Type           string `json:"type"`
			Label          string `json:"label"`
			DefaultBaseURL string `json:"default_base_url"`
			DefaultModel   string `json:"default_model"`
		} `json:"providers"`
		Skills []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"skills"`
		Tools []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"tools"`
	}
	doJSON(t, app, "GET", "/capabilities", token, "", fiber.StatusOK, &caps)

	if len(caps.Providers) != 4 {
		t.Fatalf("providers = %+v", caps.Providers)
	}
	if caps.Providers[0].ID != "openai" || caps.Providers[1].ID != "deepseek" || caps.Providers[2].ID != "gemini" || caps.Providers[3].ID != "openai_chatgpt" {
		t.Fatalf("providers = %+v", caps.Providers)
	}
	if caps.Providers[1].Type != "openai" || caps.Providers[1].DefaultBaseURL != "https://api.deepseek.com" {
		t.Fatalf("deepseek preset = %+v", caps.Providers[1])
	}
	if caps.Providers[0].DefaultBaseURL == "" || caps.Providers[0].DefaultModel == "" {
		t.Fatalf("provider defaults = %+v", caps.Providers[0])
	}
	if len(caps.Skills) < 9 || len(caps.Tools) < 9 {
		t.Fatalf("skills = %d, tools = %d", len(caps.Skills), len(caps.Tools))
	}
	if caps.Skills[0].Description == "" {
		t.Fatalf("skill descriptions are missing: %+v", caps.Skills[0])
	}
}

func TestRouterRejectsWrongPassword(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)

	req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"username":"myaaw","password":"wrong"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestRouterListsAgentsAndProxiesChat(t *testing.T) {
	upstream := newUpstream(t)
	setupTestAgent(t, upstream.URL)
	app := mustNewApp(t)
	token := login(t, app)

	var list struct {
		Agents []struct {
			Name    string `json:"name"`
			Default bool   `json:"default"`
			Running bool   `json:"running"`
			BaseURL string `json:"base_url"`
		} `json:"agents"`
	}
	doJSON(t, app, "GET", "/agents", token, "", fiber.StatusOK, &list)
	if len(list.Agents) != 1 {
		t.Fatalf("agents = %+v", list.Agents)
	}
	agent := list.Agents[0]
	if agent.Name != "myfriend" || !agent.Default || !agent.Running {
		t.Fatalf("agent = %+v", agent)
	}
	if agent.BaseURL != upstream.URL {
		t.Fatalf("base_url = %q, want %q", agent.BaseURL, upstream.URL)
	}

	var chat struct {
		Text     string `json:"text"`
		RunID    string `json:"run_id"`
		Timeline []struct {
			Kind string `json:"kind"`
			Text string `json:"text"`
		} `json:"timeline"`
	}
	doJSON(t, app, "POST", "/agents/myfriend/chat", token, `{"user_id":1,"text":"hi"}`, fiber.StatusOK, &chat)
	if chat.Text != "ok" || chat.RunID != "run_upstream" || len(chat.Timeline) != 1 || chat.Timeline[0].Kind != "text" {
		t.Fatalf("chat response = %+v", chat)
	}
}

func TestRouterProxiesChatStream(t *testing.T) {
	upstream := newUpstream(t)
	setupTestAgent(t, upstream.URL)
	app := mustNewApp(t)
	token := login(t, app)

	req := httptest.NewRequest("POST", "/agents/myfriend/chat/stream", strings.NewReader(`{"user_id":1,"text":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	stream := string(body)
	for _, want := range []string{"event: thought", "event: done", `"text":"ok"`, `"run_id":"run_upstream"`} {
		if !strings.Contains(stream, want) {
			t.Errorf("stream missing %q:\n%s", want, stream)
		}
	}
}

func TestRouterProxiesChatStop(t *testing.T) {
	upstream := newUpstream(t)
	setupTestAgent(t, upstream.URL)
	app := mustNewApp(t)
	token := login(t, app)

	var got struct {
		Stopped   bool   `json:"stopped"`
		RequestID string `json:"request_id"`
	}
	doJSON(t, app, "POST", "/agents/myfriend/chat/stop", token, `{"request_id":"req-42"}`, fiber.StatusOK, &got)
	if !got.Stopped || got.RequestID != "req-42" {
		t.Fatalf("stop response = %+v", got)
	}
}

func TestRouterServesControlPlaneSwagger(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)

	req := httptest.NewRequest("GET", "/docs/doc.json", nil)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}

	doc := string(body)
	for _, want := range []string{
		"Myaaw Control Plane API",
		"/agents",
		"/auth/login",
		"BearerAuth",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("swagger doc missing %q", want)
		}
	}
	if strings.Contains(doc, "/webhook/bot") {
		t.Error("control plane swagger should not include agent webhook routes")
	}
}

func TestRouterFilesystem(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	var roots struct {
		Path    string `json:"path"`
		Entries []struct {
			Name  string `json:"name"`
			Path  string `json:"path"`
			IsDir bool   `json:"is_dir"`
		} `json:"entries"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/fs", token, "", fiber.StatusOK, &roots)
	if len(roots.Entries) != 4 || roots.Entries[0].Path != "/home" || roots.Entries[1].Path != "/user" {
		t.Fatalf("roots = %+v", roots)
	}

	doJSON(t, app, "POST", "/agents/myfriend/fs/write", token,
		`{"path":"/home/AGENTS.md","content":"# Updated"}`, fiber.StatusOK, nil)

	var read struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/fs/read?path=/home/AGENTS.md", token, "", fiber.StatusOK, &read)
	if read.Content != "# Updated" {
		t.Fatalf("content = %q", read.Content)
	}

	var list struct {
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/fs?path=/home", token, "", fiber.StatusOK, &list)
	if len(list.Entries) != 1 || list.Entries[0].Name != "AGENTS.md" {
		t.Fatalf("entries = %+v", list.Entries)
	}

	doJSON(t, app, "GET", "/agents/myfriend/fs/read?path=/etc/passwd", token, "", fiber.StatusBadRequest, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/fs?path=/home", token, "", fiber.StatusBadRequest, nil)
}

func TestRouterRawFiles(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	agentHome := filepath.Join(home, ".myaaw", "agents", "myfriend", "home")

	// Smallest valid PNG (1x1, transparent).
	png := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	if err := os.WriteFile(filepath.Join(agentHome, "pixel.png"), png, 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}

	app := mustNewApp(t)
	token := login(t, app)

	request := func(path, authorization string) *http.Response {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		if authorization != "" {
			req.Header.Set("Authorization", "Bearer "+authorization)
		}
		resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		return resp
	}

	resp := request("/agents/myfriend/fs/raw?path=/home/pixel.png", token)
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Content-Type"); got != "image/png" {
		t.Fatalf("content-type = %q", got)
	}
	if nonstandard := resp.Header.Get("X-Content-Type-Options"); nonstandard != "nosniff" {
		t.Fatalf("nosniff = %q", nonstandard)
	}
	if len(body) != len(png) {
		t.Fatalf("body length = %d, want %d", len(body), len(png))
	}

	// A range request must return 206 so <video> can seek.
	rangeReq := httptest.NewRequest("GET", "/agents/myfriend/fs/raw?path=/home/pixel.png", nil)
	rangeReq.Header.Set("Authorization", "Bearer "+token)
	rangeReq.Header.Set("Range", "bytes=0-7")
	rangeResp, err := app.Test(rangeReq)
	if err != nil {
		t.Fatalf("range request: %v", err)
	}
	rangeResp.Body.Close()
	if rangeResp.StatusCode != fiber.StatusPartialContent {
		t.Fatalf("range status = %d", rangeResp.StatusCode)
	}

	// Query-string bearer tokens (?token=) must be rejected; signed URLs work instead.
	queryResp := request("/agents/myfriend/fs/raw?path=/home/pixel.png&token="+token, "")
	queryResp.Body.Close()
	if queryResp.StatusCode != fiber.StatusUnauthorized {
		t.Fatalf("token query status = %d, want 401", queryResp.StatusCode)
	}

	var signed struct {
		ExpiresAt int64             `json:"expires_at"`
		URLs      map[string]string `json:"urls"`
	}
	doJSON(t, app, "POST", "/agents/myfriend/fs/sign", token, `{"paths":["/home/pixel.png"]}`, fiber.StatusOK, &signed)
	signedResp := request("/agents/myfriend/fs/raw?path=/home/pixel.png&"+signed.URLs["/home/pixel.png"], "")
	signedResp.Body.Close()
	if signedResp.StatusCode != fiber.StatusOK {
		t.Fatalf("signed media status = %d, want 200", signedResp.StatusCode)
	}

	download := request("/agents/myfriend/fs/raw?path=/home/pixel.png&download=1", token)
	download.Body.Close()
	if disposition := download.Header.Get("Content-Disposition"); !strings.Contains(disposition, "attachment") {
		t.Fatalf("content-disposition = %q", disposition)
	}

	missing := request("/agents/myfriend/fs/raw?path=/home/missing.png", token)
	missing.Body.Close()
	if missing.StatusCode != fiber.StatusNotFound {
		t.Fatalf("missing status = %d", missing.StatusCode)
	}

	directory := request("/agents/myfriend/fs/raw?path=/home", token)
	directory.Body.Close()
	if directory.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("directory status = %d", directory.StatusCode)
	}

	outOfSandbox := request("/agents/myfriend/fs/raw?path=/etc/passwd", token)
	outOfSandbox.Body.Close()
	if outOfSandbox.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("sandbox status = %d", outOfSandbox.StatusCode)
	}
}

func TestRouterProjectPreview(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	site := filepath.Join(home, ".myaaw", "agents", "myfriend", "home", "workspace", "site")
	if err := os.MkdirAll(filepath.Join(site, "assets"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(site, "index.html"), []byte("<h1>preview</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "assets", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := mustNewApp(t)
	token := login(t, app)

	var status struct {
		Type  string `json:"type"`
		State string `json:"state"`
		Entry string `json:"entry"`
		URL   string `json:"url"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/project/status?path=/home/workspace/site", token, "", fiber.StatusOK, &status)
	if status.Type != "static" || status.State != "ready" {
		t.Fatalf("status = %+v", status)
	}
	if status.Entry != "index.html" || status.URL == "" {
		t.Fatalf("entry/url = %q / %q", status.Entry, status.URL)
	}

	get := func(path string) (*http.Response, []byte) {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		resp, reqErr := app.Test(req)
		if reqErr != nil {
			t.Fatalf("GET %s: %v", path, reqErr)
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			t.Fatalf("read %s: %v", path, readErr)
		}
		return resp, body
	}

	// The signed URL works without a session token: an iframe cannot send one.
	resp, body := get(status.URL)
	if resp.StatusCode != fiber.StatusOK || !strings.Contains(string(body), "preview") {
		t.Fatalf("preview status = %d, body = %s", resp.StatusCode, body)
	}
	// connect-src is pinned to this preview's signed root, never a wildcard.
	previewRoot := strings.TrimSuffix(status.URL, "index.html")
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") ||
		!strings.Contains(csp, "connect-src http://") || !strings.Contains(csp, previewRoot+";") ||
		strings.Contains(csp, "connect-src *") || strings.Contains(csp, "allow-same-origin") {
		t.Fatalf("csp = %q", csp)
	}
	// The opaque-origin storage shim runs before the project's own markup.
	if !strings.HasPrefix(string(body), "<script data-myaaw-preview-shim>") || !strings.HasSuffix(string(body), "<h1>preview</h1>") {
		t.Fatalf("preview body = %s", body)
	}
	if allowOrigin := resp.Header.Get("Access-Control-Allow-Origin"); allowOrigin != "*" {
		t.Fatalf("access-control-allow-origin = %q", allowOrigin)
	}

	// Relative subresources keep the token because it lives in the path.
	base := strings.TrimSuffix(status.URL, "index.html")
	asset, assetBody := get(base + "assets/app.js")
	if asset.StatusCode != fiber.StatusOK || string(assetBody) != "console.log(1)" {
		t.Fatalf("asset status = %d, body = %s", asset.StatusCode, assetBody)
	}

	// Traversal and an invalid token are rejected.
	escape, _ := get(base + "../AGENTS.md")
	if escape.StatusCode < 400 {
		t.Fatalf("traversal status = %d", escape.StatusCode)
	}

	doJSON(t, app, "GET", "/agents/myfriend/project/status?path=/home/AGENTS.md", token, "", fiber.StatusBadRequest, nil)
}

func TestRouterTerminal(t *testing.T) {
	t.Setenv("MYAAW_TERMINAL", "1")
	t.Setenv("SHELL", "/bin/sh")
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	var status struct {
		Enabled bool `json:"enabled"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/terminal", token, "", fiber.StatusOK, &status)
	if !status.Enabled {
		t.Fatal("terminal should be enabled")
	}

	var opened struct {
		ID    string `json:"id"`
		Shell string `json:"shell"`
		Cwd   string `json:"cwd"`
	}
	doJSON(t, app, "POST", "/agents/myfriend/terminal", token, `{"cols":100,"rows":30}`,
		fiber.StatusOK, &opened)
	if opened.ID == "" {
		t.Fatalf("open = %+v", opened)
	}
	if !strings.HasSuffix(opened.Cwd, string(filepath.Separator)+"home") {
		t.Fatalf("cwd = %q", opened.Cwd)
	}

	doJSON(t, app, "POST", "/agents/myfriend/terminal/"+opened.ID+"/resize", token,
		`{"cols":120,"rows":40}`, fiber.StatusOK, nil)
	doJSON(t, app, "POST", "/agents/myfriend/terminal/"+opened.ID+"/input", token,
		"echo hi\n", fiber.StatusOK, nil)
	doJSON(t, app, "POST", "/agents/myfriend/terminal/"+opened.ID+"/heartbeat", token,
		"", fiber.StatusOK, nil)

	var described struct {
		ID    string `json:"id"`
		Shell string `json:"shell"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/terminal/"+opened.ID, token, "",
		fiber.StatusOK, &described)
	if described.ID != opened.ID {
		t.Fatalf("describe = %+v, want id %s", described, opened.ID)
	}

	// Sessions are scoped to the agent in the URL.
	doJSON(t, app, "POST", "/agents/other/terminal/"+opened.ID+"/input", token,
		"x", fiber.StatusNotFound, nil)
	doJSON(t, app, "POST", "/agents/other/terminal/"+opened.ID+"/heartbeat", token,
		"", fiber.StatusNotFound, nil)
	doJSON(t, app, "GET", "/agents/other/terminal/"+opened.ID, token, "",
		fiber.StatusNotFound, nil)

	doJSON(t, app, "DELETE", "/agents/myfriend/terminal/"+opened.ID, token, "", fiber.StatusOK, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/terminal/"+opened.ID, token, "", fiber.StatusOK, nil)
}

func TestRouterTerminalDisabled(t *testing.T) {
	t.Setenv("MYAAW_TERMINAL", "")
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	var status struct {
		Enabled bool `json:"enabled"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/terminal", token, "", fiber.StatusOK, &status)
	if status.Enabled {
		t.Fatal("terminal should be disabled without MYAAW_TERMINAL=1")
	}

	doJSON(t, app, "POST", "/agents/myfriend/terminal", token, `{}`, fiber.StatusNotFound, nil)
}

func TestRouterBackups(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	var empty struct {
		Dir      string `json:"dir"`
		Archives []any  `json:"archives"`
	}
	doJSON(t, app, "GET", "/backups", token, "", fiber.StatusOK, &empty)
	if empty.Dir == "" {
		t.Fatal("backup dir is empty")
	}

	var created struct {
		Dir      string `json:"dir"`
		Archives []struct {
			Agent string `json:"agent"`
			Path  string `json:"path"`
		} `json:"archives"`
	}
	doJSON(t, app, "POST", "/backups", token, `{"agents":["myfriend"]}`, fiber.StatusOK, &created)
	if len(created.Archives) != 1 || created.Archives[0].Agent != "myfriend" {
		t.Fatalf("create = %+v", created)
	}
	name := filepath.Base(created.Archives[0].Path)

	req := httptest.NewRequest("GET", "/backups/"+name, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read download: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK || len(body) == 0 {
		t.Fatalf("download status = %d, bytes = %d", resp.StatusCode, len(body))
	}
	if got := resp.Header.Get("Content-Disposition"); !strings.Contains(got, "attachment") {
		t.Fatalf("disposition = %q", got)
	}

	// Query-string bearer tokens (?token=) are rejected; downloads must use Authorization header.
	queryResp, err := app.Test(httptest.NewRequest("GET", "/backups/"+name+"?token="+token, nil))
	if err != nil {
		t.Fatalf("download with query token: %v", err)
	}
	queryResp.Body.Close()
	if queryResp.StatusCode != fiber.StatusUnauthorized {
		t.Fatalf("query token status = %d, want 401", queryResp.StatusCode)
	}

	// Traversal attempts and unknown names are reported as not found.
	doJSON(t, app, "GET", "/backups/..%2F..%2Fetc%2Fpasswd", token, "", fiber.StatusNotFound, nil)
	doJSON(t, app, "POST", "/backups/myaaw-backup-gone-20260101-000000.tar.gz/restore", token,
		`{}`, fiber.StatusNotFound, nil)

	// A bad agent name is the client's mistake, not a server error.
	doJSON(t, app, "POST", "/backups", token, `{"agents":["../escape"]}`, fiber.StatusBadRequest, nil)

	doJSON(t, app, "DELETE", "/backups/"+name, token, "", fiber.StatusOK, nil)
	doJSON(t, app, "GET", "/backups/"+name, token, "", fiber.StatusNotFound, nil)
}

func TestRouterContext(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	agentHome := filepath.Join(home, ".myaaw", "agents", "myfriend", "home")
	if err := os.MkdirAll(filepath.Join(agentHome, "memory", "daily"), 0o755); err != nil {
		t.Fatalf("mkdir memory: %v", err)
	}
	for path, content := range map[string]string{
		filepath.Join(agentHome, "AGENTS.md"):          "# Agents",
		filepath.Join(agentHome, "memory", "RULES.md"): "# Rules",
		filepath.Join(agentHome, "NOTES.md"):           "# Not allowed",
		filepath.Join(agentHome, "BOOTSTRAP.md"):       "# Not allowed either",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	app := mustNewApp(t)
	token := login(t, app)

	type contextList struct {
		Files []struct {
			Name   string `json:"name"`
			Path   string `json:"path"`
			Folder string `json:"folder"`
			Size   int64  `json:"size"`
		} `json:"files"`
	}
	var list contextList
	doJSON(t, app, "GET", "/agents/myfriend/context", token, "", fiber.StatusOK, &list)
	if len(list.Files) != 2 {
		t.Fatalf("files = %+v", list.Files)
	}
	if list.Files[0].Path != "AGENTS.md" || list.Files[0].Folder != "root" {
		t.Fatalf("first file = %+v", list.Files[0])
	}
	if list.Files[1].Path != "memory/RULES.md" || list.Files[1].Folder != "memory" {
		t.Fatalf("second file = %+v", list.Files[1])
	}

	var read struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		Folder  string `json:"folder"`
		Content string `json:"content"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/context/file?path=memory/RULES.md", token, "", fiber.StatusOK, &read)
	if read.Path != "memory/RULES.md" || read.Folder != "memory" || read.Content != "# Rules" {
		t.Fatalf("read = %+v", read)
	}

	var written struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	doJSON(t, app, "PUT", "/agents/myfriend/context/file", token,
		`{"path":"memory/daily/2026-10-20.md","content":"# Log"}`, fiber.StatusOK, &written)
	if written.Path != "memory/daily/2026-10-20.md" || written.Content != "# Log" {
		t.Fatalf("written = %+v", written)
	}

	doJSON(t, app, "GET", "/agents/myfriend/context", token, "", fiber.StatusOK, &list)
	if len(list.Files) != 3 {
		t.Fatalf("files after write = %+v", list.Files)
	}

	doJSON(t, app, "GET", "/agents/myfriend/context/file?path=notes/todo.md", token, "", fiber.StatusBadRequest, nil)
	doJSON(t, app, "GET", "/agents/myfriend/context/file?path=../secret.md", token, "", fiber.StatusBadRequest, nil)
	doJSON(t, app, "GET", "/agents/myfriend/context/file?path=NOTES.md", token, "", fiber.StatusBadRequest, nil)
	doJSON(t, app, "GET", "/agents/myfriend/context/file?path=BOOTSTRAP.md", token, "", fiber.StatusBadRequest, nil)
	doJSON(t, app, "GET", "/agents/myfriend/context/file?path=MISSING.md", token, "", fiber.StatusBadRequest, nil)
	doJSON(t, app, "GET", "/agents/myfriend/context/file?path=HEARTBEAT.md", token, "", fiber.StatusNotFound, nil)
	doJSON(t, app, "PUT", "/agents/myfriend/context/file", token,
		`{"path":"NOTES.md","content":"x"}`, fiber.StatusBadRequest, nil)
}

func TestRouterSkillsAndTools(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	agentRoot := filepath.Join(home, ".myaaw", "agents", "myfriend")
	skillsDir := filepath.Join(agentRoot, "skills")
	if err := os.MkdirAll(filepath.Join(skillsDir, "weather"), 0o755); err != nil {
		t.Fatalf("mkdir skill: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skillsDir, "weather", "SKILL.md"), []byte("---\nname: Weather\ndescription: Fetch weather\n---\n"), 0o644); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}

	app := mustNewApp(t)
	token := login(t, app)

	type skillItem struct {
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
		Source  string `json:"source"`
	}
	var skills struct {
		Skills []skillItem `json:"skills"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/skills", token, "", fiber.StatusOK, &skills)
	if len(skills.Skills) != 1 || skills.Skills[0].Name != "weather" || !skills.Skills[0].Enabled || skills.Skills[0].Source != "default" {
		t.Fatalf("skills = %+v", skills)
	}

	doJSON(t, app, "PATCH", "/agents/myfriend/skills/weather", token, `{"enabled":false}`, fiber.StatusOK, nil)
	doJSON(t, app, "GET", "/agents/myfriend/skills", token, "", fiber.StatusOK, &skills)
	if skills.Skills[0].Enabled || skills.Skills[0].Source != "config" {
		t.Fatalf("skills after toggle = %+v", skills)
	}

	// Removing the config override falls back to the frontmatter/default.
	doJSON(t, app, "DELETE", "/agents/myfriend/skills/weather/config", token, "", fiber.StatusOK, nil)
	doJSON(t, app, "GET", "/agents/myfriend/skills", token, "", fiber.StatusOK, &skills)
	if !skills.Skills[0].Enabled || skills.Skills[0].Source != "default" {
		t.Fatalf("skills after config reset = %+v", skills)
	}
	doJSON(t, app, "DELETE", "/agents/myfriend/skills/weather/config", token, "", fiber.StatusOK, nil)

	var skillDetail struct {
		Name    string `json:"name"`
		Content string `json:"content"`
		Files   []struct {
			Path string `json:"path"`
			Size int64  `json:"size"`
		} `json:"files"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/skills/weather", token, "", fiber.StatusOK, &skillDetail)
	if skillDetail.Name != "weather" || len(skillDetail.Files) != 1 || skillDetail.Files[0].Path != "SKILL.md" {
		t.Fatalf("skill detail = %+v", skillDetail)
	}
	if !strings.Contains(skillDetail.Content, "Fetch weather") {
		t.Fatalf("skill content = %q", skillDetail.Content)
	}

	var skillFile struct {
		Path    string `json:"path"`
		Content string `json:"content"`
		Binary  bool   `json:"binary"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/skills/weather/file?path=SKILL.md", token, "", fiber.StatusOK, &skillFile)
	if skillFile.Binary || !strings.Contains(skillFile.Content, "Fetch weather") {
		t.Fatalf("skill file = %+v", skillFile)
	}
	doJSON(t, app, "GET", "/agents/myfriend/skills/weather/file?path=../secret", token, "", fiber.StatusBadRequest, nil)
	doJSON(t, app, "GET", "/agents/myfriend/skills/weather/file?path=missing.md", token, "", fiber.StatusNotFound, nil)
	doJSON(t, app, "PATCH", "/agents/myfriend/skills/missing", token, `{"enabled":true}`, fiber.StatusNotFound, nil)

	// Installing an embedded built-in skill copies it and records the flag.
	var installedSkill struct {
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
	}
	doJSON(t, app, "POST", "/agents/myfriend/skills/time/install", token, "", fiber.StatusOK, &installedSkill)
	if installedSkill.Name != "time" || !installedSkill.Enabled {
		t.Fatalf("installed skill = %+v", installedSkill)
	}
	doJSON(t, app, "POST", "/agents/myfriend/skills/not-a-skill/install", token, "", fiber.StatusBadRequest, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/skills/time", token, "", fiber.StatusOK, nil)

	// A built-in template can be inspected before it is installed.
	var builtinDetail struct {
		Name    string `json:"name"`
		Content string `json:"content"`
		Files   []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	doJSON(t, app, "GET", "/skills/builtin/time", token, "", fiber.StatusOK, &builtinDetail)
	if builtinDetail.Name != "time" || builtinDetail.Content == "" || len(builtinDetail.Files) == 0 {
		t.Fatalf("builtin preview = %+v", builtinDetail)
	}
	var builtinFile struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	doJSON(t, app, "GET", "/skills/builtin/time/file?path=SKILL.md", token, "", fiber.StatusOK, &builtinFile)
	if builtinFile.Path != "SKILL.md" || builtinFile.Content == "" {
		t.Fatalf("builtin file = %+v", builtinFile)
	}
	doJSON(t, app, "GET", "/skills/builtin/not-a-skill", token, "", fiber.StatusNotFound, nil)
	doJSON(t, app, "GET", "/skills/builtin/time/file?path=../secret", token, "", fiber.StatusBadRequest, nil)

	// Simulate a terminal deletion: the list must update without any cache.
	if err := os.RemoveAll(filepath.Join(skillsDir, "weather")); err != nil {
		t.Fatalf("remove skill dir: %v", err)
	}
	doJSON(t, app, "GET", "/agents/myfriend/skills", token, "", fiber.StatusOK, &skills)
	if len(skills.Skills) != 0 {
		t.Fatalf("skills after terminal delete = %+v", skills)
	}
	// The detail GET cleans the stale skills.json key and still returns 404.
	doJSON(t, app, "GET", "/agents/myfriend/skills/weather", token, "", fiber.StatusNotFound, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/skills/weather", token, "", fiber.StatusNotFound, nil)

	type toolsView struct {
		Builtin []struct {
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
		} `json:"builtin"`
		Custom []struct {
			Name    string          `json:"name"`
			Command string          `json:"command"`
			Enabled bool            `json:"enabled"`
			Schema  json.RawMessage `json:"schema,omitempty"`
		} `json:"custom"`
		MCPServers []struct {
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
			Env     struct {
				Configured bool   `json:"configured"`
				Masked     string `json:"masked"`
			} `json:"env"`
		} `json:"mcp_servers"`
	}
	var tools toolsView
	doJSON(t, app, "GET", "/agents/myfriend/tools", token, "", fiber.StatusOK, &tools)
	if len(tools.Builtin) != 12 {
		t.Fatalf("builtin = %+v", tools.Builtin)
	}

	doJSON(t, app, "POST", "/agents/myfriend/tools/custom", token,
		`{"name":"hello","command":"node","args":["x.js"],"schema":{"type":"function","function":{"name":"hello"}}}`, fiber.StatusOK, nil)
	doJSON(t, app, "POST", "/agents/myfriend/tools/custom", token,
		`{"name":"HELLO","command":"node"}`, fiber.StatusConflict, nil)
	doJSON(t, app, "POST", "/agents/myfriend/tools/custom", token,
		`{"name":"broken","command":"node","schema":{"type":"object"}}`, fiber.StatusBadRequest, nil)
	doJSON(t, app, "PATCH", "/agents/myfriend/tools/custom/hello", token,
		`{"command":"python3","enabled":false}`, fiber.StatusOK, nil)
	doJSON(t, app, "PATCH", "/agents/myfriend/tools/custom/hello", token, `{}`, fiber.StatusBadRequest, nil)
	doJSON(t, app, "POST", "/agents/myfriend/tools/mcp", token,
		`{"name":"playwright","command":"npx","env":{"TOKEN":"secret"}}`, fiber.StatusOK, nil)
	doJSON(t, app, "PATCH", "/agents/myfriend/tools/mcp/playwright", token, `{}`, fiber.StatusBadRequest, nil)

	doJSON(t, app, "GET", "/agents/myfriend/tools", token, "", fiber.StatusOK, &tools)
	if len(tools.Custom) != 1 || tools.Custom[0].Command != "python3" || tools.Custom[0].Enabled {
		t.Fatalf("custom = %+v", tools.Custom)
	}
	if len(tools.Custom[0].Schema) == 0 {
		t.Fatalf("schema should be returned when present: %+v", tools.Custom[0])
	}
	if len(tools.MCPServers) != 1 || !tools.MCPServers[0].Env.Configured || tools.MCPServers[0].Env.Masked != "********" {
		t.Fatalf("mcp = %+v", tools.MCPServers)
	}

	doJSON(t, app, "PATCH", "/agents/myfriend/tools/builtin/bash", token, `{"enabled":false}`, fiber.StatusOK, nil)
	doJSON(t, app, "PATCH", "/agents/myfriend/tools/builtin/nope", token, `{"enabled":false}`, fiber.StatusBadRequest, nil)
	doJSON(t, app, "GET", "/agents/myfriend/tools", token, "", fiber.StatusOK, &tools)
	for _, tool := range tools.Builtin {
		if tool.Name == "bash" && tool.Enabled {
			t.Fatalf("bash should be disabled: %+v", tools.Builtin)
		}
	}

	doJSON(t, app, "DELETE", "/agents/myfriend/tools/mcp/playwright", token, "", fiber.StatusOK, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/tools/mcp/playwright", token, "", fiber.StatusNotFound, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/tools/custom/hello", token, "", fiber.StatusOK, nil)

	// Simulate a terminal edit of tools.json: the next list reads it fresh.
	toolsDir := filepath.Join(agentRoot, "tools")
	if err := os.WriteFile(filepath.Join(toolsDir, "tools.json"),
		[]byte(`{"builtin_tools":{"bash":false},"custom_tools":[{"name":"terminal-tool","command":"echo"}],"mcp_servers":[]}`), 0o644); err != nil {
		t.Fatalf("rewrite tools.json: %v", err)
	}
	doJSON(t, app, "GET", "/agents/myfriend/tools", token, "", fiber.StatusOK, &tools)
	if len(tools.Custom) != 1 || tools.Custom[0].Name != "terminal-tool" {
		t.Fatalf("custom after terminal edit = %+v", tools.Custom)
	}
}

func TestRouterContacts(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	type contactsView struct {
		Contacts []struct {
			Name  string `json:"name"`
			URL   string `json:"url"`
			Token struct {
				Configured bool   `json:"configured"`
				Masked     string `json:"masked"`
			} `json:"token"`
		} `json:"contacts"`
	}
	var list contactsView
	doJSON(t, app, "GET", "/agents/myfriend/contacts", token, "", fiber.StatusOK, &list)
	if len(list.Contacts) != 0 {
		t.Fatalf("contacts = %+v", list.Contacts)
	}

	doJSON(t, app, "POST", "/agents/myfriend/contacts", token,
		`{"name":"remote","url":"https://example.com/a2a","token":"tok","description":"Remote agent"}`,
		fiber.StatusOK, nil)
	doJSON(t, app, "POST", "/agents/myfriend/contacts", token,
		`{"name":"REMOTE","url":"https://other.example/a2a"}`, fiber.StatusConflict, nil)
	doJSON(t, app, "POST", "/agents/myfriend/contacts", token,
		`{"name":"bad","url":"not-a-url"}`, fiber.StatusBadRequest, nil)

	doJSON(t, app, "GET", "/agents/myfriend/contacts", token, "", fiber.StatusOK, &list)
	if len(list.Contacts) != 1 || list.Contacts[0].Name != "remote" || list.Contacts[0].URL != "https://example.com/a2a" {
		t.Fatalf("contacts = %+v", list.Contacts)
	}
	if !list.Contacts[0].Token.Configured || list.Contacts[0].Token.Masked != "********" {
		t.Fatalf("token should be masked: %+v", list.Contacts[0].Token)
	}

	// Editing keeps the token unless one is supplied, and can rename.
	doJSON(t, app, "PATCH", "/agents/myfriend/contacts/remote", token,
		`{"url":"https://updated.example/a2a","name":"remote-2"}`, fiber.StatusOK, nil)
	doJSON(t, app, "GET", "/agents/myfriend/contacts", token, "", fiber.StatusOK, &list)
	if len(list.Contacts) != 1 || list.Contacts[0].Name != "remote-2" || list.Contacts[0].URL != "https://updated.example/a2a" {
		t.Fatalf("contacts after update = %+v", list.Contacts)
	}
	if !list.Contacts[0].Token.Configured {
		t.Fatal("update without a token must keep the stored one")
	}

	doJSON(t, app, "PATCH", "/agents/myfriend/contacts/remote-2", token,
		`{"url":"not-a-url"}`, fiber.StatusBadRequest, nil)
	doJSON(t, app, "PATCH", "/agents/myfriend/contacts/gone", token,
		`{"description":"x"}`, fiber.StatusNotFound, nil)

	doJSON(t, app, "DELETE", "/agents/myfriend/contacts/remote-2", token, "", fiber.StatusOK, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/contacts/remote-2", token, "", fiber.StatusNotFound, nil)
}

func TestRouterReadOnlyManagement(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	agentRoot := filepath.Join(home, ".myaaw", "agents", "myfriend")

	agentConfig := `{
		"default_provider":"openai",
		"providers":{"openai":{"type":"openai","base_url":"https://api.openai.com","api_key":"sk-secret","default_model":"gpt-4o"}},
		"channels":{"telegram":{"active":true,"token":"telegram-secret","mode":"polling"}}
	}`
	if err := os.WriteFile(filepath.Join(agentRoot, "config", "config.json"), []byte(agentConfig), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	logsDir := filepath.Join(agentRoot, "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatalf("mkdir logs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(logsDir, "app.log"), []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatalf("write log: %v", err)
	}

	dbDir := filepath.Join(agentRoot, "database")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatalf("mkdir database: %v", err)
	}
	db, err := sql.Open("sqlite3", filepath.Join(dbDir, "myaaw.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE conversations (
		id TEXT PRIMARY KEY, user_id INTEGER, title TEXT, messages TEXT, active INTEGER, created_at DATETIME, updated_at DATETIME
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO conversations (id, user_id, title, messages, active, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
		"conv-1", 0, "First", `[{"role":"user","content":"hello"}]`, 1, time.Now().UTC(), time.Now().UTC(),
	); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	db.Close()

	app := mustNewApp(t)
	token := login(t, app)

	var providers struct {
		Default   string `json:"default_provider"`
		Providers []struct {
			Name   string `json:"name"`
			APIKey struct {
				Configured bool   `json:"configured"`
				Masked     string `json:"masked"`
			} `json:"api_key"`
		} `json:"providers"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/providers", token, "", fiber.StatusOK, &providers)
	if providers.Default != "openai" || len(providers.Providers) != 1 {
		t.Fatalf("providers = %+v", providers)
	}
	if !providers.Providers[0].APIKey.Configured || providers.Providers[0].APIKey.Masked != "********" {
		t.Fatalf("api key not masked: %+v", providers.Providers[0])
	}

	var channels struct {
		Channels []struct {
			Name  string `json:"name"`
			Token struct {
				Configured bool `json:"configured"`
			} `json:"token"`
		} `json:"channels"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/channels", token, "", fiber.StatusOK, &channels)
	if len(channels.Channels) != 1 || channels.Channels[0].Name != "telegram" || !channels.Channels[0].Token.Configured {
		t.Fatalf("channels = %+v", channels)
	}

	var logs struct {
		Files []struct {
			Name string `json:"name"`
		} `json:"files"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/logs", token, "", fiber.StatusOK, &logs)
	if len(logs.Files) != 1 || logs.Files[0].Name != "app.log" {
		t.Fatalf("logs = %+v", logs)
	}
	doJSON(t, app, "GET", "/agents/myfriend/logs/stream?file=../app.log", token, "", fiber.StatusBadRequest, nil)

	var conversations struct {
		Conversations []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"conversations"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/conversations", token, "", fiber.StatusOK, &conversations)
	if len(conversations.Conversations) != 1 || conversations.Conversations[0].ID != "conv-1" {
		t.Fatalf("conversations = %+v", conversations)
	}

	var conversation struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-1", token, "", fiber.StatusOK, &conversation)
	if conversation.Title != "First" {
		t.Fatalf("conversation = %+v", conversation)
	}
}

func TestRouterConversationManagement(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	agentRoot := filepath.Join(home, ".myaaw", "agents", "myfriend")
	dbDir := filepath.Join(agentRoot, "database")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatalf("mkdir database: %v", err)
	}

	db, err := sql.Open("sqlite3", filepath.Join(dbDir, "myaaw.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE conversations (
		id TEXT PRIMARY KEY, user_id INTEGER, title TEXT, messages TEXT, active INTEGER, created_at DATETIME, updated_at DATETIME
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	now := time.Now().UTC()
	for _, row := range []struct {
		id     string
		userID int
		title  string
	}{
		{"conv-mine", 0, "Mine report"},
		{"conv-other", 7, "Secret plan"},
	} {
		if _, err := db.Exec(
			`INSERT INTO conversations (id, user_id, title, messages, active, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
			row.id, row.userID, row.title, `[{"role":"user","content":"hello"}]`, 1, now, now,
		); err != nil {
			t.Fatalf("insert %s: %v", row.id, err)
		}
	}
	db.Close()

	app := mustNewApp(t)
	token := login(t, app)

	var me struct {
		Username string `json:"username"`
		UserID   int    `json:"user_id"`
	}
	doJSON(t, app, "GET", "/auth/me", token, "", fiber.StatusOK, &me)
	if me.Username != "myaaw" || me.UserID != 0 {
		t.Fatalf("me = %+v", me)
	}

	type conversationList struct {
		Conversations []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"conversations"`
		Total int `json:"total"`
	}

	// No user_id: defaults to the authenticated user (0).
	var mine conversationList
	doJSON(t, app, "GET", "/agents/myfriend/conversations", token, "", fiber.StatusOK, &mine)
	if mine.Total != 1 || len(mine.Conversations) != 1 || mine.Conversations[0].ID != "conv-mine" {
		t.Fatalf("mine = %+v", mine)
	}

	// Explicit user_id still works for administration.
	var other conversationList
	doJSON(t, app, "GET", "/agents/myfriend/conversations?user_id=7", token, "", fiber.StatusOK, &other)
	if other.Total != 1 || len(other.Conversations) != 1 || other.Conversations[0].ID != "conv-other" {
		t.Fatalf("other = %+v", other)
	}

	var search conversationList
	doJSON(t, app, "GET", "/agents/myfriend/conversations?search=report", token, "", fiber.StatusOK, &search)
	if search.Total != 1 || len(search.Conversations) != 1 || search.Conversations[0].ID != "conv-mine" {
		t.Fatalf("search = %+v", search)
	}

	var searchMiss conversationList
	doJSON(t, app, "GET", "/agents/myfriend/conversations?search=secret", token, "", fiber.StatusOK, &searchMiss)
	if searchMiss.Total != 0 || len(searchMiss.Conversations) != 0 {
		t.Fatalf("search miss = %+v", searchMiss)
	}

	// The channel filter only accepts a known platform.
	doJSON(t, app, "GET", "/agents/myfriend/conversations?channel=slack", token, "", fiber.StatusBadRequest, nil)

	var detail struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-mine", token, "", fiber.StatusOK, &detail)
	if detail.Title != "Mine report" {
		t.Fatalf("detail = %+v", detail)
	}
	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-other", token, "", fiber.StatusForbidden, nil)

	var renamed struct {
		OK    bool   `json:"ok"`
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	doJSON(t, app, "PATCH", "/agents/myfriend/conversations/conv-mine", token,
		`{"title":"  Updated title  "}`, fiber.StatusOK, &renamed)
	if !renamed.OK || renamed.ID != "conv-mine" || renamed.Title != "Updated title" {
		t.Fatalf("renamed = %+v", renamed)
	}
	doJSON(t, app, "PATCH", "/agents/myfriend/conversations/conv-other", token,
		`{"title":"Stolen"}`, fiber.StatusForbidden, nil)
	doJSON(t, app, "PATCH", "/agents/myfriend/conversations/conv-mine", token,
		`{"title":"   "}`, fiber.StatusBadRequest, nil)
	doJSON(t, app, "PATCH", "/agents/myfriend/conversations/missing", token,
		`{"title":"Nope"}`, fiber.StatusNotFound, nil)

	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-mine", token, "", fiber.StatusOK, &detail)
	if detail.Title != "Updated title" {
		t.Fatalf("detail after rename = %+v", detail)
	}

	doJSON(t, app, "DELETE", "/agents/myfriend/conversations/conv-other", token, "", fiber.StatusForbidden, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/conversations/conv-mine", token, "", fiber.StatusOK, nil)
	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-mine", token, "", fiber.StatusNotFound, nil)
}

func TestRouterConversationAttachments(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	dbDir := filepath.Join(home, ".myaaw", "agents", "myfriend", "database")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatalf("mkdir database: %v", err)
	}

	db, err := sql.Open("sqlite3", filepath.Join(dbDir, "myaaw.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE conversations (
		id TEXT PRIMARY KEY, user_id INTEGER, title TEXT, messages TEXT, active INTEGER, created_at DATETIME, updated_at DATETIME
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	messages := `[
		{"role":"user","id":"m1","content":"see photo","uploads":[
			{"name":"photo.jpg","path":"/home/someone/.myaaw/agents/myfriend/user/uploads/conv-mine/m1/photo.jpg","mime_type":"image/jpeg","size":2048}
		]},
		{"role":"assistant","content":"report","attachments":[
			{"file_name":"report.pdf","path":"/home/workspace/out/report.pdf","kind":"pdf","size":4096},
			{"file_name":"demo-app","path":"/home/workspace/projects/demo-app","kind":"project"}
		]}
	]`
	now := time.Now().UTC()
	for _, row := range []struct {
		id     string
		userID int
		body   string
	}{
		{"conv-mine", 0, messages},
		{"conv-other", 7, messages},
	} {
		if _, err := db.Exec(
			`INSERT INTO conversations (id, user_id, title, messages, active, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
			row.id, row.userID, row.id, row.body, 1, now, now,
		); err != nil {
			t.Fatalf("insert %s: %v", row.id, err)
		}
	}
	db.Close()

	app := mustNewApp(t)
	token := login(t, app)

	type attachmentPage struct {
		Items []struct {
			Path         string `json:"path"`
			FileName     string `json:"file_name"`
			Kind         string `json:"kind"`
			Origin       string `json:"origin"`
			MessageIndex int    `json:"message_index"`
		} `json:"items"`
		Total   int  `json:"total"`
		Offset  int  `json:"offset"`
		HasMore bool `json:"has_more"`
	}

	var page attachmentPage
	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-mine/attachments", token, "", fiber.StatusOK, &page)
	if page.Total != 3 || len(page.Items) != 3 || page.HasMore {
		t.Fatalf("attachments = %+v", page)
	}
	if page.Items[0].Origin != "user" || page.Items[0].Path != "/user/uploads/conv-mine/m1/photo.jpg" {
		t.Fatalf("upload row = %+v", page.Items[0])
	}
	if page.Items[1].Origin != "agent" || page.Items[1].Kind != "pdf" || page.Items[1].MessageIndex != 1 {
		t.Fatalf("agent row = %+v", page.Items[1])
	}
	if page.Items[2].Origin != "agent" || page.Items[2].Kind != "project" || page.Items[2].MessageIndex != 1 {
		t.Fatalf("project row = %+v", page.Items[2])
	}

	var images attachmentPage
	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-mine/attachments?kind=image", token, "", fiber.StatusOK, &images)
	if images.Total != 1 || len(images.Items) != 1 || images.Items[0].Kind != "image" {
		t.Fatalf("images = %+v", images)
	}

	var projects attachmentPage
	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-mine/attachments?kind=project", token, "", fiber.StatusOK, &projects)
	if projects.Total != 1 || len(projects.Items) != 1 || projects.Items[0].Kind != "project" {
		t.Fatalf("projects = %+v", projects)
	}

	var first attachmentPage
	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-mine/attachments?limit=1", token, "", fiber.StatusOK, &first)
	if first.Total != 3 || len(first.Items) != 1 || !first.HasMore {
		t.Fatalf("first page = %+v", first)
	}

	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-mine/attachments?kind=bogus", token, "", fiber.StatusBadRequest, nil)
	doJSON(t, app, "GET", "/agents/myfriend/conversations/conv-other/attachments", token, "", fiber.StatusForbidden, nil)
	doJSON(t, app, "GET", "/agents/myfriend/conversations/missing/attachments", token, "", fiber.StatusNotFound, nil)
}

func TestRouterConversationActivity(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	dbDir := filepath.Join(home, ".myaaw", "agents", "myfriend", "database")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatalf("mkdir database: %v", err)
	}

	db, err := sql.Open("sqlite3", filepath.Join(dbDir, "myaaw.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE conversations (
		id TEXT PRIMARY KEY, user_id INTEGER, title TEXT, messages TEXT, active INTEGER, created_at DATETIME, updated_at DATETIME
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	now := time.Now()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	to := from.AddDate(0, 0, 1)
	seed := []struct {
		id      string
		userID  int
		created time.Time
	}{
		{"conv-a", 0, from.Add(10 * time.Hour)},
		{"conv-b", 0, from.Add(15 * time.Hour)},
		{"conv-c", 0, to.Add(10 * time.Hour)},
		{"conv-other", 7, from.Add(11 * time.Hour)},
	}
	for _, row := range seed {
		if _, err := db.Exec(
			`INSERT INTO conversations (id, user_id, title, messages, active, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
			row.id, row.userID, row.id, `[{"role":"user","content":"hello"}]`, 1, row.created, row.created,
		); err != nil {
			t.Fatalf("insert %s: %v", row.id, err)
		}
	}
	db.Close()

	app := mustNewApp(t)
	token := login(t, app)

	path := fmt.Sprintf("/agents/myfriend/conversations/activity?from=%d&to=%d",
		from.UnixMilli(), to.UnixMilli())

	var activity struct {
		Total int `json:"total"`
		Days  []struct {
			Date  string `json:"date"`
			Count int    `json:"count"`
		} `json:"days"`
	}
	// The static activity route must win over /conversations/:id.
	doJSON(t, app, "GET", path, token, "", fiber.StatusOK, &activity)

	if len(activity.Days) != 2 {
		t.Fatalf("days = %+v", activity.Days)
	}
	if activity.Days[0].Count != 2 || activity.Days[1].Count != 1 {
		t.Fatalf("days = %+v", activity.Days)
	}
	if activity.Total != 3 {
		t.Fatalf("total = %d, want 3", activity.Total)
	}

	doJSON(t, app, "GET", "/agents/myfriend/conversations/activity?from=abc", token, "",
		fiber.StatusBadRequest, nil)
	doJSON(t, app, "GET", fmt.Sprintf("/agents/myfriend/conversations/activity?from=%d&to=%d",
		to.UnixMilli(), from.UnixMilli()), token, "", fiber.StatusBadRequest, nil)
}

func TestRouterUsesConfiguredUserID(t *testing.T) {
	gotUser := make(chan int, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			UserID int `json:"user_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		gotUser <- payload.UserID
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"ok"}`))
	}))
	defer upstream.Close()

	setupTestAgent(t, upstream.URL)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("myaawadmin"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	cpdb, err := service.OpenControlPlaneDB()
	if err != nil {
		t.Fatalf("OpenControlPlaneDB: %v", err)
	}
	if _, err := cpdb.DB().Exec(`
		INSERT INTO auth_account (id, username, password_hash, role, user_id, password_changed, created_at, updated_at)
		VALUES (1, 'myaaw', ?, 'admin', 7, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		string(hash),
	); err != nil {
		t.Fatalf("seed auth_account: %v", err)
	}
	_ = cpdb.Close()

	dbDir := filepath.Join(home, ".myaaw", "agents", "myfriend", "database")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatalf("mkdir database: %v", err)
	}
	db, err := sql.Open("sqlite3", filepath.Join(dbDir, "myaaw.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE conversations (
		id TEXT PRIMARY KEY, user_id INTEGER, title TEXT, messages TEXT, active INTEGER, created_at DATETIME, updated_at DATETIME
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	now := time.Now().UTC()
	if _, err := db.Exec(
		`INSERT INTO conversations (id, user_id, title, messages, active, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
		"conv-config", 7, "Configured user", `[]`, 1, now, now,
	); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	db.Close()

	app := mustNewApp(t)
	token := login(t, app)

	var me struct {
		UserID int `json:"user_id"`
	}
	doJSON(t, app, "GET", "/auth/me", token, "", fiber.StatusOK, &me)
	if me.UserID != 7 {
		t.Fatalf("me.UserID = %d, want 7", me.UserID)
	}

	var list struct {
		Total         int `json:"total"`
		Conversations []struct {
			ID string `json:"id"`
		} `json:"conversations"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/conversations", token, "", fiber.StatusOK, &list)
	if list.Total != 1 || len(list.Conversations) != 1 || list.Conversations[0].ID != "conv-config" {
		t.Fatalf("conversations = %+v", list)
	}

	doJSON(t, app, "GET", "/agents/myfriend/conversations?user_id=0", token, "", fiber.StatusOK, &list)
	if list.Total != 0 || len(list.Conversations) != 0 {
		t.Fatalf("user 0 should not see user 7 conversations: %+v", list)
	}

	doJSON(t, app, "POST", "/agents/myfriend/chat", token, `{"user_id":123,"text":"hi"}`, fiber.StatusOK, nil)
	if userID := <-gotUser; userID != 7 {
		t.Fatalf("proxied user_id = %d, want 7", userID)
	}
}

func TestRouterWriteManagement(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	var provider struct {
		Name         string `json:"name"`
		DefaultModel string `json:"default_model"`
		APIKey       struct {
			Configured bool `json:"configured"`
		} `json:"api_key"`
	}
	doJSON(t, app, "POST", "/agents/myfriend/providers", token,
		`{"name":"openai","type":"openai","api_key":"sk-secret","default_model":"gpt-4o"}`,
		fiber.StatusCreated, &provider)
	if provider.Name != "openai" || !provider.APIKey.Configured {
		t.Fatalf("provider = %+v", provider)
	}

	doJSON(t, app, "PUT", "/agents/myfriend/providers/openai", token,
		`{"default_model":"gpt-4o-mini"}`, fiber.StatusOK, &provider)
	if provider.DefaultModel != "gpt-4o-mini" {
		t.Fatalf("provider = %+v", provider)
	}
	doJSON(t, app, "POST", "/agents/myfriend/providers/default", token,
		`{"name":"openai"}`, fiber.StatusOK, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/providers/openai", token, "", fiber.StatusOK, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/providers/missing", token, "", fiber.StatusNotFound, nil)

	var channel struct {
		Name  string `json:"name"`
		Token struct {
			Configured bool `json:"configured"`
		} `json:"token"`
	}
	doJSON(t, app, "PUT", "/agents/myfriend/channels/telegram", token,
		`{"active":true,"token":"tok","mode":"polling"}`, fiber.StatusOK, &channel)
	if channel.Name != "telegram" || !channel.Token.Configured {
		t.Fatalf("channel = %+v", channel)
	}
	doJSON(t, app, "DELETE", "/agents/myfriend/channels/telegram", token, "", fiber.StatusOK, nil)

	var created struct {
		Created bool `json:"created"`
		Config  struct {
			Bot struct {
				Type string `json:"type"`
			} `json:"bot"`
		} `json:"config"`
	}
	doJSON(t, app, "POST", "/agents/second/onboard", token, `{}`, fiber.StatusCreated, &created)
	if !created.Created {
		t.Fatalf("created = %+v", created)
	}
	doJSON(t, app, "DELETE", "/agents/second", token, "", fiber.StatusOK, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend", token, "", fiber.StatusBadRequest, nil)

	doJSON(t, app, "POST", "/agents/myfriend/default", token, "", fiber.StatusOK, nil)

	var status struct {
		Running bool `json:"running"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/server/status", token, "", fiber.StatusOK, &status)
	if status.Running {
		t.Fatalf("server should not be running: %+v", status)
	}

	var job struct {
		ID string `json:"id"`
	}
	doJSON(t, app, "POST", "/agents/myfriend/cron", token,
		`{"name":"Reminder","schedule_kind":"every","expr":"1h","message":"hello","channel":"telegram","to":"123"}`,
		fiber.StatusCreated, &job)
	if job.ID == "" {
		t.Fatal("cron job has no id")
	}

	var jobs struct {
		Jobs []struct {
			ID string `json:"id"`
		} `json:"jobs"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/cron", token, "", fiber.StatusOK, &jobs)
	if len(jobs.Jobs) != 1 || jobs.Jobs[0].ID != job.ID {
		t.Fatalf("jobs = %+v", jobs)
	}
	doJSON(t, app, "DELETE", "/agents/myfriend/cron/"+job.ID, token, "", fiber.StatusOK, nil)
	doJSON(t, app, "DELETE", "/agents/myfriend/cron/missing", token, "", fiber.StatusNotFound, nil)
}

func TestRouterOnboardConfigAndModels(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	type configView struct {
		DefaultProvider string `json:"default_provider"`
		Providers       []struct {
			Name         string `json:"name"`
			DefaultModel string `json:"default_model"`
		} `json:"providers"`
		Bot struct {
			Type          string   `json:"type"`
			OwnerIDs      []string `json:"owner_ids"`
			MaxIterations int      `json:"max_iterations"`
		} `json:"bot"`
		Heartbeat struct {
			Every string `json:"every"`
		} `json:"heartbeat"`
		Cron struct {
			Active bool `json:"active"`
		} `json:"cron"`
	}

	var onboard struct {
		Created bool       `json:"created"`
		Config  configView `json:"config"`
	}
	doJSON(t, app, "POST", "/agents/second/onboard", token, `{}`, fiber.StatusCreated, &onboard)
	if !onboard.Created {
		t.Fatalf("onboard = %+v", onboard)
	}
	if onboard.Config.Bot.MaxIterations == 0 || !onboard.Config.Cron.Active {
		t.Fatalf("onboard should apply the template defaults: %+v", onboard.Config)
	}

	// A provider section configures the agent without touching the world.
	doJSON(t, app, "POST", "/agents/second/onboard", token,
		`{"provider":{"type":"openai","name":"deepseek","base_url":"http://127.0.0.1:1","api_key":"sk-test","model":"deepseek-chat"}}`,
		fiber.StatusOK, &onboard)
	if onboard.Created {
		t.Fatal("second onboarding should reconfigure, not create")
	}
	if onboard.Config.DefaultProvider != "deepseek" || len(onboard.Config.Providers) != 1 {
		t.Fatalf("provider not applied: %+v", onboard.Config)
	}

	// Model discovery falls back to the default model when the provider is
	// unreachable, so the dashboard wizard can always continue.
	var models struct {
		Models []string `json:"models"`
		Source string   `json:"source"`
	}
	doJSON(t, app, "POST", "/providers/models", token,
		`{"type":"openai","base_url":"http://127.0.0.1:1","api_key":"sk-test"}`,
		fiber.StatusOK, &models)
	if models.Source != "default" || len(models.Models) == 0 {
		t.Fatalf("models = %+v", models)
	}
	doJSON(t, app, "GET", "/agents/second/providers/deepseek/models", token, "", fiber.StatusOK, &models)
	if models.Source != "default" || len(models.Models) == 0 {
		t.Fatalf("saved provider models = %+v", models)
	}
	doJSON(t, app, "GET", "/agents/second/providers/missing/models", token, "", fiber.StatusNotFound, nil)
	doJSON(t, app, "POST", "/providers/models", token, `{"type":"nope"}`, fiber.StatusBadRequest, nil)

	// PATCH only changes the fields it receives; no key is ever removed.
	doJSON(t, app, "PATCH", "/agents/second/config", token,
		`{"bot":{"max_iterations":120,"owner_ids":["7"]}}`, fiber.StatusOK, &onboard.Config)
	if onboard.Config.Bot.MaxIterations != 120 || len(onboard.Config.Bot.OwnerIDs) != 1 {
		t.Fatalf("patch not applied: %+v", onboard.Config.Bot)
	}
	if onboard.Config.Bot.Type != "private" || !onboard.Config.Cron.Active || onboard.Config.Heartbeat.Every == "" {
		t.Fatalf("patch removed untouched keys: %+v", onboard.Config)
	}

	// PATCH reset restores only the named bot fields.
	doJSON(t, app, "PATCH", "/agents/second/config/reset", token,
		`{"bot":["max_iterations"]}`, fiber.StatusOK, &onboard.Config)
	if onboard.Config.Bot.MaxIterations == 120 {
		t.Fatalf("max_iterations was not reset: %+v", onboard.Config.Bot)
	}
	if len(onboard.Config.Bot.OwnerIDs) != 1 {
		t.Fatalf("reset touched owner_ids: %+v", onboard.Config.Bot)
	}

	// A full reset restores the template, providers included.
	doJSON(t, app, "POST", "/agents/second/config/reset", token, "", fiber.StatusOK, &onboard.Config)
	if onboard.Config.DefaultProvider != "" || len(onboard.Config.Providers) != 0 {
		t.Fatalf("full reset kept providers: %+v", onboard.Config)
	}

	doJSON(t, app, "DELETE", "/agents/second", token, "", fiber.StatusOK, nil)
}

func TestRouterAcceptsRawAuthorizationToken(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	req := httptest.NewRequest("GET", "/agents", nil)
	req.Header.Set("Authorization", token)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
}

func TestRouterDocsRedirectsToIndex(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)

	req := httptest.NewRequest("GET", "/docs/", nil)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusSeeOther {
		t.Fatalf("status = %d, want 303", resp.StatusCode)
	}
	if location := resp.Header.Get("Location"); location != "/docs/index.html" {
		t.Fatalf("location = %q", location)
	}

	req = httptest.NewRequest("GET", "/docs/index.html", nil)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatalf("app.Test index: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "swagger-ui") {
		t.Fatal("index page does not look like Swagger UI")
	}
}

func TestCORSConfig(t *testing.T) {
	t.Setenv("ALLOWED_ORIGINS", "")
	cfg := corsConfig()
	if len(cfg.AllowOrigins) != 0 || cfg.AllowOriginsFunc == nil {
		t.Fatalf("default should use the loopback func, got origins=%v", cfg.AllowOrigins)
	}
	if !cfg.AllowCredentials {
		t.Fatal("default loopback CORS should allow credentials")
	}
	for _, wantHdr := range []string{"X-Myaaw-Client", "X-Myaaw-Device"} {
		found := false
		for _, h := range cfg.AllowHeaders {
			if h == wantHdr {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("AllowHeaders missing %q: %v", wantHdr, cfg.AllowHeaders)
		}
	}
	if !cfg.AllowOriginsFunc("http://localhost:5050") {
		t.Fatal("localhost should be allowed by default")
	}
	if cfg.AllowOriginsFunc("https://evil.example") {
		t.Fatal("a remote origin must opt in through ALLOWED_ORIGINS")
	}

	t.Setenv("ALLOWED_ORIGINS", "https://a.example, https://b.example")
	cfg = corsConfig()
	if got := cfg.AllowOrigins; len(got) != 2 || got[0] != "https://a.example" || got[1] != "https://b.example" {
		t.Fatalf("origins = %v", got)
	}
	if !cfg.AllowCredentials {
		t.Fatal("explicit ALLOWED_ORIGINS should allow credentials")
	}

	t.Setenv("ALLOWED_ORIGINS", "*")
	cfg = corsConfig()
	if got := cfg.AllowOrigins; len(got) != 1 || got[0] != "*" {
		t.Fatalf("origins = %v, want *", got)
	}
	if cfg.AllowCredentials {
		t.Fatal("ALLOWED_ORIGINS=* must NEVER enable AllowCredentials")
	}
}

func TestRouterRejectsUnknownAgent(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	req := httptest.NewRequest("POST", "/agents/missing/chat", strings.NewReader(`{"user_id":1,"text":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}

func mustNewApp(t *testing.T) *fiber.App {
	t.Helper()
	app, err := NewApp()
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	return app
}

func login(t *testing.T, app *fiber.App) string {
	t.Helper()
	var out struct {
		Token string `json:"token"`
		Role  string `json:"role"`
	}
	doJSON(t, app, "POST", "/auth/login", "", `{"username":"myaaw","password":"myaawadmin"}`, fiber.StatusOK, &out)
	if out.Token == "" {
		t.Fatal("login returned an empty token")
	}
	if out.Role != service.DefaultRole {
		t.Fatalf("login role = %q, want %q", out.Role, service.DefaultRole)
	}
	var me struct {
		Role string `json:"role"`
	}
	doJSON(t, app, "GET", "/auth/me", out.Token, "", fiber.StatusOK, &me)
	if me.Role != service.DefaultRole {
		t.Fatalf("/auth/me role = %q, want %q", me.Role, service.DefaultRole)
	}
	return out.Token
}

func TestRouterOnboardSkillsSync(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	// Selecting a built-in installs it and records the enabled flag.
	doJSON(t, app, "POST", "/agents/myfriend/onboard", token, `{"skills":["time"]}`, fiber.StatusOK, nil)

	readSkills := func() map[string]bool {
		t.Helper()
		var view struct {
			Skills []struct {
				Name    string `json:"name"`
				Enabled bool   `json:"enabled"`
			} `json:"skills"`
		}
		doJSON(t, app, "GET", "/agents/myfriend/skills", token, "", fiber.StatusOK, &view)
		byName := make(map[string]bool, len(view.Skills))
		for _, skill := range view.Skills {
			byName[skill.Name] = skill.Enabled
		}
		return byName
	}

	if enabled, ok := readSkills()["time"]; !ok || !enabled {
		t.Fatalf("time should be installed and enabled, got enabled=%v exists=%v", enabled, ok)
	}

	// An empty selection disables it through skills.json without deleting the folder.
	doJSON(t, app, "POST", "/agents/myfriend/onboard", token, `{"skills":[]}`, fiber.StatusOK, nil)
	if enabled, ok := readSkills()["time"]; !ok || enabled {
		t.Fatalf("time should stay installed but disabled, got enabled=%v exists=%v", enabled, ok)
	}
}

func doJSON(t *testing.T, app *fiber.App, method, path, token, body string, wantStatus int, out any) {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != wantStatus {
		t.Fatalf("%s %s status = %d, want %d, body = %s", method, path, resp.StatusCode, wantStatus, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("unmarshal %s: %v, body = %s", path, err, data)
		}
	}
}

func TestRouterObservabilityEndpoints(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	// Nothing recorded yet: an empty window, not an error.
	var summary struct {
		Runs    int     `json:"runs"`
		CostUSD float64 `json:"cost_usd"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/observability/summary?days=7", token, "", fiber.StatusOK, &summary)
	if summary.Runs != 0 {
		t.Fatalf("runs = %d, want 0", summary.Runs)
	}

	path, err := agentdir.ObservabilityPath("myfriend")
	if err != nil {
		t.Fatalf("observability path: %v", err)
	}
	store, err := obs.Open(path, obs.Options{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	startedAt := time.Now().Add(-time.Hour).UnixMilli()
	run := obs.Run{
		ID: "run_test", StartedAt: startedAt, EndedAt: startedAt + 1200,
		Channel: "telegram", UserID: "42", ConversationID: "conv-1",
		Provider: "deepseek", Model: "deepseek-flash", Agent: "myfriend",
		Status: obs.StatusCompleted, InputTokens: 1000, OutputTokens: 100,
		CacheHitTokens: 800, ModelCostUSD: 0.001, TotalMs: 1200, FirstTokenMs: 400,
	}
	if err := store.UpsertRun(run); err != nil {
		t.Fatalf("upsert run: %v", err)
	}
	spans := []obs.Span{
		{ID: "sp_turn", RunID: run.ID, ParentID: run.ID, Kind: obs.KindStep, Name: "Step 1", StepIndex: 1, StartedAt: startedAt, EndedAt: startedAt + 1100, DurationMs: 1100, Status: obs.StatusCompleted},
		{ID: "sp_llm", RunID: run.ID, ParentID: "sp_turn", Kind: obs.KindLLM, Name: "deepseek-flash", StepIndex: 1, RequestIndex: 1, StartedAt: startedAt, EndedAt: startedAt + 1000, DurationMs: 1000, FirstTokenMs: 400, GenerationMs: 600, InputTokens: 1000, OutputTokens: 100, CacheHitTokens: 800, CostUSD: 0.001, Status: obs.StatusCompleted},
	}
	if err := store.UpsertSpans(spans); err != nil {
		t.Fatalf("upsert spans: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	doJSON(t, app, "GET", "/agents/myfriend/observability/summary?days=7", token, "", fiber.StatusOK, &summary)
	if summary.Runs != 1 {
		t.Fatalf("runs = %d, want 1", summary.Runs)
	}
	if summary.CostUSD != 0.001 {
		t.Fatalf("cost = %v, want 0.001", summary.CostUSD)
	}

	var list struct {
		Runs  []obs.Run `json:"runs"`
		Total int       `json:"total"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/observability/runs?limit=10", token, "", fiber.StatusOK, &list)
	if list.Total != 1 || len(list.Runs) != 1 || list.Runs[0].ID != run.ID {
		t.Fatalf("list = %+v", list)
	}

	var detail struct {
		Run   obs.Run    `json:"run"`
		Spans []obs.Span `json:"spans"`
		Tree  *struct {
			ID       string `json:"id"`
			Children []struct {
				ID string `json:"id"`
			} `json:"children"`
		} `json:"tree"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/observability/runs/run_test", token, "", fiber.StatusOK, &detail)
	if detail.Run.ID != run.ID || len(detail.Spans) != 2 {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.Tree == nil || len(detail.Tree.Children) != 1 || detail.Tree.Children[0].ID != "sp_turn" {
		t.Fatalf("tree = %+v", detail.Tree)
	}

	doJSON(t, app, "GET", "/agents/myfriend/observability/runs/missing", token, "", fiber.StatusNotFound, nil)

	var deleted struct {
		Removed int64 `json:"removed"`
	}
	doJSON(t, app, "DELETE", fmt.Sprintf("/agents/myfriend/observability/runs?before=%d", time.Now().UnixMilli()), token, "", fiber.StatusOK, &deleted)
	if deleted.Removed != 1 {
		t.Fatalf("removed = %d, want 1", deleted.Removed)
	}
}

func TestRouterObservabilityRejectsInvalidParams(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	doJSON(t, app, "GET", "/agents/myfriend/observability/summary?days=zero", token, "", fiber.StatusBadRequest, nil)
	doJSON(t, app, "GET", "/agents/myfriend/observability/runs?limit=many", token, "", fiber.StatusBadRequest, nil)
}

func setupTestAgent(t *testing.T, baseURL string) {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	agentRoot := filepath.Join(home, ".myaaw", "agents", "myfriend")
	for _, dir := range []string{
		filepath.Join(agentRoot, "home"),
		filepath.Join(agentRoot, "config"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(agentRoot, "home", "AGENTS.md"), []byte("test"), 0o644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(agentRoot, "config", "config.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	env := fmt.Sprintf("MYAAW_BASE_URL=%s\n", baseURL)
	if err := os.WriteFile(filepath.Join(agentRoot, ".env"), []byte(env), 0o644); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	registry := &agentdir.Registry{
		Default: "myfriend",
		Agents:  map[string]agentdir.AgentInfo{"myfriend": {}},
	}
	if err := agentdir.SaveRegistry(registry); err != nil {
		t.Fatalf("SaveRegistry: %v", err)
	}
}

func newUpstream(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/chat", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"ok","run_id":"run_upstream","timeline":[{"kind":"text","text":"ok"}]}`))
	})
	mux.HandleFunc("/api/chat/stream", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "event: thought\ndata: {\"text\":\"hmm\"}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		_, _ = fmt.Fprint(w, "event: done\ndata: {\"ok\":true,\"text\":\"ok\",\"run_id\":\"run_upstream\"}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	})
	mux.HandleFunc("/api/chat/stop", func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			RequestID string `json:"request_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		w.Header().Set("Content-Type", "application/json")
		// Echo the request id so the test can prove the body was forwarded.
		_, _ = fmt.Fprintf(w, `{"stopped":true,"request_id":%q}`, payload.RequestID)
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestRouterObservabilitySessionDetail(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	path, err := agentdir.ObservabilityPath("myfriend")
	if err != nil {
		t.Fatalf("observability path: %v", err)
	}
	store, err := obs.Open(path, obs.Options{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	base := time.Now().Add(-time.Hour).UnixMilli()
	// Insert newest first: the endpoint must still answer oldest first.
	turns := []struct {
		id        string
		startedAt int64
		steps     int
	}{
		{"run_new", base + 1000, 3},
		{"run_old", base, 1},
	}
	for _, turn := range turns {
		run := obs.Run{
			ID: turn.id, StartedAt: turn.startedAt, ConversationID: "conv-session",
			Channel: "cli", Model: "deepseek-flash", Status: obs.StatusCompleted,
			TotalMs: 1200, InputTokens: 1000, OutputTokens: 100,
			CacheHitTokens: 400, ModelCostUSD: 0.001,
		}
		if err := store.UpsertRun(run); err != nil {
			t.Fatalf("upsert run: %v", err)
		}
		for step := 1; step <= turn.steps; step++ {
			if err := store.UpsertSpans([]obs.Span{{
				ID: fmt.Sprintf("%s_step_%d", turn.id, step), RunID: turn.id,
				Kind: obs.KindStep, StepIndex: step,
				StartedAt: turn.startedAt, Status: obs.StatusCompleted,
			}}); err != nil {
				t.Fatalf("upsert step: %v", err)
			}
		}
		// The trajectory UI needs the prompt and the tool payloads.
		if err := store.UpsertSpans([]obs.Span{
			{
				ID: turn.id + "_user", RunID: turn.id, Kind: obs.KindUser, Name: "user",
				StartedAt: turn.startedAt, Status: obs.StatusCompleted,
				InputJSON: `{"messages":[{"role":"user","content":"hi"}]}`,
			},
			{
				ID: turn.id + "_llm", RunID: turn.id, Kind: obs.KindLLM, Name: "deepseek-flash",
				StepIndex: 1, RequestIndex: 1, StartedAt: turn.startedAt, Status: obs.StatusCompleted,
				DurationMs: 900, FirstTokenMs: 200, GenerationMs: 500, OutputTokens: 100,
				InputJSON:  `{"messages":[{"role":"user","content":"hi"}]}`,
				OutputJSON: `{"role":"assistant","content":"hello"}`,
			},
		}); err != nil {
			t.Fatalf("upsert content spans: %v", err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	var detail struct {
		ConversationID string  `json:"conversation_id"`
		Channel        string  `json:"channel"`
		Turns          int     `json:"turns"`
		StartedAt      int64   `json:"started_at"`
		LastActiveAt   int64   `json:"last_active_at"`
		CostUSD        float64 `json:"cost_usd"`
		Runs           []struct {
			ID    string     `json:"id"`
			Steps int        `json:"steps"`
			Spans []obs.Span `json:"spans"`
		} `json:"runs"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/observability/sessions/conv-session", token, "", fiber.StatusOK, &detail)

	if detail.Turns != 2 || len(detail.Runs) != 2 {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.Runs[0].ID != "run_old" || detail.Runs[1].ID != "run_new" {
		t.Fatalf("turns are not oldest first: %+v", detail.Runs)
	}
	if detail.Runs[0].Steps != 1 || detail.Runs[1].Steps != 3 {
		t.Fatalf("step counts = %+v", detail.Runs)
	}

	// Each turn ships its spans, including the captured content.
	if len(detail.Runs[0].Spans) == 0 {
		t.Fatal("session detail must include spans by default")
	}
	var sawLLM bool
	for _, span := range detail.Runs[0].Spans {
		if span.Kind == obs.KindLLM && span.InputJSON != "" && span.OutputJSON != "" {
			sawLLM = true
		}
	}
	if !sawLLM {
		t.Fatalf("llm span content is missing: %+v", detail.Runs[0].Spans)
	}

	var metadataOnly struct {
		Runs []struct {
			ID    string     `json:"id"`
			Spans []obs.Span `json:"spans"`
		} `json:"runs"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/observability/sessions/conv-session?spans=false", token, "", fiber.StatusOK, &metadataOnly)
	if len(metadataOnly.Runs) != 2 {
		t.Fatalf("metadata runs = %d", len(metadataOnly.Runs))
	}
	for _, run := range metadataOnly.Runs {
		if len(run.Spans) != 0 {
			t.Fatalf("spans=false returned %d spans for %s", len(run.Spans), run.ID)
		}
	}
	if detail.StartedAt != base || detail.LastActiveAt != base+1000 {
		t.Fatalf("window = %d..%d", detail.StartedAt, detail.LastActiveAt)
	}
	if detail.CostUSD != 0.002 {
		t.Fatalf("cost = %v", detail.CostUSD)
	}

	var stats struct {
		Turns               int    `json:"turns"`
		Steps               int    `json:"steps"`
		InputTokens         int    `json:"input_tokens"`
		OutputTokens        int    `json:"output_tokens"`
		CacheHitTokens      int    `json:"cache_hit_tokens"`
		TotalTokens         int    `json:"total_tokens"`
		UncachedInputTokens int    `json:"uncached_input_tokens"`
		CacheHitRate        int    `json:"cache_hit_rate"`
		Model               string `json:"model"`
		TokPerSec           int    `json:"tok_per_sec"`
		LlmMs               int64  `json:"llm_ms"`
		ToolMs              int64  `json:"tool_ms"`
		TtftMs              int64  `json:"ttft_ms"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/observability/sessions/conv-session/stats", token, "", fiber.StatusOK, &stats)
	if stats.Turns != 2 || stats.Steps != 4 {
		t.Fatalf("session stats = %+v", stats)
	}
	if stats.InputTokens != 2000 || stats.OutputTokens != 200 {
		t.Fatalf("session stats tokens = %+v", stats)
	}
	if stats.CacheHitTokens != 800 {
		t.Fatalf("session stats cache hits = %+v", stats)
	}
	if stats.TotalTokens != 2200 || stats.UncachedInputTokens != 1200 || stats.CacheHitRate != 40 {
		t.Fatalf("session stats derived tokens = %+v", stats)
	}
	if stats.Model != "deepseek-flash" {
		t.Fatalf("session stats model = %+v", stats)
	}
	if stats.TokPerSec != 200 {
		t.Fatalf("session stats tok/s = %+v", stats)
	}
	if stats.LlmMs != 1800 || stats.ToolMs != 0 || stats.TtftMs != 200 {
		t.Fatalf("session stats timing = %+v", stats)
	}

	doJSON(t, app, "GET", "/agents/myfriend/observability/sessions/missing", token, "", fiber.StatusNotFound, nil)
	doJSON(t, app, "GET", "/agents/myfriend/observability/sessions/missing/stats", token, "", fiber.StatusNotFound, nil)
}

func TestRouterApprovalsManagement(t *testing.T) {
	upstream := newUpstream(t)
	setupTestAgent(t, upstream.URL)
	app := mustNewApp(t)
	token := login(t, app)

	var patched struct {
		Approvals struct {
			Mode  string   `json:"mode"`
			Allow []string `json:"allow"`
		} `json:"approvals"`
	}
	doJSON(t, app, "PATCH", "/agents/myfriend/config", token,
		`{"approvals":{"mode":"manual","allow":["filesystem:read_file"]}}`,
		fiber.StatusOK, &patched)
	if patched.Approvals.Mode != "manual" || len(patched.Approvals.Allow) != 1 || patched.Approvals.Allow[0] != "filesystem:read_file" {
		t.Fatalf("patched approvals = %+v", patched.Approvals)
	}

	path, err := agentdir.ApprovalsPath("myfriend")
	if err != nil {
		t.Fatal(err)
	}
	store := approvals.NewStore(path)
	if err := store.GrantAlways("bash", approvals.Scope{Channel: "telegram", UserID: "111"}); err != nil {
		t.Fatal(err)
	}

	var view struct {
		Config struct {
			Mode string `json:"mode"`
		} `json:"config"`
		Grants []struct {
			Key    string `json:"key"`
			Always []struct {
				Channel string `json:"channel"`
				UserID  string `json:"user_id"`
			} `json:"always"`
		} `json:"grants"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/approvals", token, "", fiber.StatusOK, &view)
	if view.Config.Mode != "manual" || len(view.Grants) != 1 || view.Grants[0].Key != "bash" || len(view.Grants[0].Always) != 1 || view.Grants[0].Always[0].Channel != "telegram" {
		t.Fatalf("approvals view = %+v", view)
	}

	doJSON(t, app, "DELETE", "/agents/myfriend/approvals/grants/bash", token, "", fiber.StatusOK, nil)
	if grants := approvals.NewStore(path).Snapshot(); len(grants) != 0 {
		t.Fatalf("grants after revoke = %v", grants)
	}
	doJSON(t, app, "DELETE", "/agents/myfriend/approvals/grants/bash", token, "", fiber.StatusNotFound, nil)

	// A key with an action separator reaches the route percent-encoded; the store
	// key is "cron:add", never "cron%3Aadd".
	if err := store.GrantAlways("cron:add", approvals.Scope{Channel: "api", UserID: "0"}); err != nil {
		t.Fatal(err)
	}
	doJSON(t, app, "DELETE", "/agents/myfriend/approvals/grants/cron%3Aadd?channel=api&user=0", token, "", fiber.StatusOK, nil)
	if grants := approvals.NewStore(path).Snapshot(); len(grants) != 0 {
		t.Fatalf("grants after scoped revoke = %v", grants)
	}
}

func TestRouterApprovalDecisionForwardsUserID(t *testing.T) {
	headerCh := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/approvals/abc", func(w http.ResponseWriter, r *http.Request) {
		headerCh <- r.Header.Get(approvals.UserIDHeader)
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"decision":"allow_once"}`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	setupTestAgent(t, server.URL)
	app := mustNewApp(t)
	token := login(t, app)

	var me struct {
		UserID int `json:"user_id"`
	}
	doJSON(t, app, "GET", "/auth/me", token, "", fiber.StatusOK, &me)
	doJSON(t, app, "POST", "/agents/myfriend/approvals/abc/decision", token, `{"decision":"allow_once"}`, fiber.StatusOK, nil)

	select {
	case got := <-headerCh:
		if want := strconv.Itoa(me.UserID); got != want {
			t.Fatalf("%s = %q; want %q", approvals.UserIDHeader, got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("upstream never received the decision")
	}
}

func TestRouterRevokeApprovalGrantScope(t *testing.T) {
	upstream := newUpstream(t)
	setupTestAgent(t, upstream.URL)
	app := mustNewApp(t)
	token := login(t, app)

	path, err := agentdir.ApprovalsPath("myfriend")
	if err != nil {
		t.Fatal(err)
	}
	store := approvals.NewStore(path)
	if err := store.GrantAlways("bash", approvals.Scope{Channel: "telegram", UserID: "111"}); err != nil {
		t.Fatal(err)
	}
	if err := store.GrantAlways("bash", approvals.Scope{Channel: "discord", UserID: "222"}); err != nil {
		t.Fatal(err)
	}

	doJSON(t, app, "DELETE", "/agents/myfriend/approvals/grants/bash?channel=telegram&user=111", token, "", fiber.StatusOK, nil)
	grants := approvals.NewStore(path).Snapshot()
	if len(grants["bash"].Always) != 1 || grants["bash"].Always[0].Channel != "discord" {
		t.Fatalf("grants after scoped revoke = %+v", grants)
	}

	doJSON(t, app, "DELETE", "/agents/myfriend/approvals/grants/bash?channel=telegram&user=999", token, "", fiber.StatusNotFound, nil)
}

func findCookie(resp *http.Response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestRouterAuthPersistentRefreshCSRFLoginsAndRevocation(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)

	// 1. Default password login must NOT set refresh cookie.
	req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"username":"myaaw","password":"myaawadmin"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Myaaw-Client", "web")
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("default login: %v", err)
	}
	var initLogin struct {
		Token              string `json:"token"`
		MustChangePassword bool   `json:"must_change_password"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&initLogin)
	resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK || !initLogin.MustChangePassword {
		t.Fatalf("default login status=%d mustChange=%v", resp.StatusCode, initLogin.MustChangePassword)
	}
	if ck := findCookie(resp, service.RefreshCookieName); ck != nil {
		t.Fatalf("must not issue refresh cookie while MustChangePassword() is true, got %+v", ck)
	}

	// 2. Change password -> clears cookie, revokes old token.
	cpReq := httptest.NewRequest("POST", "/auth/change-password", strings.NewReader(`{"current_password":"myaawadmin","new_password":"new-strong-password"}`))
	cpReq.Header.Set("Content-Type", "application/json")
	cpReq.Header.Set("Authorization", "Bearer "+initLogin.Token)
	cpResp, err := app.Test(cpReq, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("change-password: %v", err)
	}
	cpResp.Body.Close()
	if cpResp.StatusCode != fiber.StatusOK {
		t.Fatalf("change-password status = %d, want 200", cpResp.StatusCode)
	}
	if ck := findCookie(cpResp, service.RefreshCookieName); ck == nil || ck.MaxAge >= 0 {
		t.Fatalf("change-password should expire refresh cookie, got %+v", ck)
	}
	doJSON(t, app, "GET", "/auth/me", initLogin.Token, "", fiber.StatusUnauthorized, nil)

	// 3. CLI login (no X-Myaaw-Client) -> no refresh cookie.
	cliReq := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"username":"myaaw","password":"new-strong-password"}`))
	cliReq.Header.Set("Content-Type", "application/json")
	cliResp, err := app.Test(cliReq, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("cli login: %v", err)
	}
	cliResp.Body.Close()
	if cliResp.StatusCode != fiber.StatusOK {
		t.Fatalf("cli login status = %d", cliResp.StatusCode)
	}
	if ck := findCookie(cliResp, service.RefreshCookieName); ck != nil {
		t.Fatalf("CLI login must not set refresh cookie, got %+v", ck)
	}

	// 4. Web login + Desktop login -> both receive HttpOnly SameSite=Strict refresh cookies.
	loginClient := func(client, device, ua string) (string, *http.Cookie) {
		t.Helper()
		r := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"username":"myaaw","password":"new-strong-password"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Myaaw-Client", client)
		if device != "" {
			r.Header.Set("X-Myaaw-Device", device)
		}
		if ua != "" {
			r.Header.Set("User-Agent", ua)
		}
		res, err := app.Test(r, fiber.TestConfig{Timeout: 10 * time.Second})
		if err != nil {
			t.Fatalf("login %s: %v", client, err)
		}
		var out struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		if res.StatusCode != fiber.StatusOK || out.Token == "" {
			t.Fatalf("login %s status=%d token=%q", client, res.StatusCode, out.Token)
		}
		ck := findCookie(res, service.RefreshCookieName)
		if ck == nil || ck.Value == "" || !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode {
			t.Fatalf("login %s invalid refresh cookie: %+v", client, ck)
		}
		return out.Token, ck
	}

	webToken, webCookie := loginClient("web", "IgnoredWebDevice", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/131.0 Safari/537.36")
	deskToken, deskCookie := loginClient("desktop", "MacBook-Pro-Andi", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Safari/605.1")

	// 5. POST /auth/refresh without X-Myaaw-Client -> 403 CSRF rejection.
	csrfReq := httptest.NewRequest("POST", "/auth/refresh", nil)
	csrfReq.AddCookie(webCookie)
	csrfResp, err := app.Test(csrfReq)
	if err != nil {
		t.Fatalf("csrf refresh: %v", err)
	}
	csrfResp.Body.Close()
	if csrfResp.StatusCode != fiber.StatusForbidden {
		t.Fatalf("refresh without X-Myaaw-Client status = %d, want 403", csrfResp.StatusCode)
	}

	// 6. Simulate API restart: build a new Fiber app on the same SQLite DB; old access token is 401,
	//    but POST /auth/refresh with X-Myaaw-Client succeeds and rotates cookie!
	restarted := mustNewApp(t)
	doJSON(t, restarted, "GET", "/auth/me", webToken, "", fiber.StatusUnauthorized, nil)

	refReq := httptest.NewRequest("POST", "/auth/refresh", nil)
	refReq.Header.Set("X-Myaaw-Client", "web")
	refReq.AddCookie(webCookie)
	refResp, err := restarted.Test(refReq)
	if err != nil {
		t.Fatalf("refresh after restart: %v", err)
	}
	var refreshed struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(refResp.Body).Decode(&refreshed)
	refResp.Body.Close()
	if refResp.StatusCode != fiber.StatusOK || refreshed.Token == "" {
		t.Fatalf("refresh status=%d token=%q", refResp.StatusCode, refreshed.Token)
	}
	rotatedWebCookie := findCookie(refResp, service.RefreshCookieName)
	if rotatedWebCookie == nil || rotatedWebCookie.Value == webCookie.Value {
		t.Fatalf("expected rotated refresh cookie, got %+v", rotatedWebCookie)
	}

	// Reusing old webCookie within 10s grace window returns 401 refresh_in_progress WITHOUT clearing cookie.
	graceReq := httptest.NewRequest("POST", "/auth/refresh", nil)
	graceReq.Header.Set("X-Myaaw-Client", "web")
	graceReq.AddCookie(webCookie)
	graceResp, err := restarted.Test(graceReq)
	if err != nil {
		t.Fatalf("grace refresh: %v", err)
	}
	var graceBody struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(graceResp.Body).Decode(&graceBody)
	graceResp.Body.Close()
	if graceResp.StatusCode != fiber.StatusUnauthorized || graceBody.Code != "refresh_in_progress" {
		t.Fatalf("grace status=%d body=%+v", graceResp.StatusCode, graceBody)
	}
	if ck := findCookie(graceResp, service.RefreshCookieName); ck != nil {
		t.Fatalf("grace response must NOT clear cookie, got %+v", ck)
	}

	// Refresh desktop too so both have fresh in-memory access tokens on restarted app.
	dRefReq := httptest.NewRequest("POST", "/auth/refresh", nil)
	dRefReq.Header.Set("X-Myaaw-Client", "desktop")
	dRefReq.AddCookie(deskCookie)
	dRefResp, err := restarted.Test(dRefReq)
	if err != nil {
		t.Fatalf("desktop refresh: %v", err)
	}
	var dRefreshed struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(dRefResp.Body).Decode(&dRefreshed)
	dRefResp.Body.Close()
	if dRefResp.StatusCode != fiber.StatusOK {
		t.Fatalf("desktop refresh status=%d", dRefResp.StatusCode)
	}
	deskToken = dRefreshed.Token
	deskCookie = findCookie(dRefResp, service.RefreshCookieName)

	// 7. GET /auth/logins?status=active lists web (current=true) and desktop (device_name set, current=false), no user_agent.
	var loginsResp struct {
		Logins []struct {
			ID         string  `json:"id"`
			Client     string  `json:"client"`
			Browser    string  `json:"browser"`
			OS         string  `json:"os"`
			DeviceName *string `json:"device_name"`
			LastIP     string  `json:"last_ip"`
			IsLocal    bool    `json:"is_local"`
			Status     string  `json:"status"`
			Current    bool    `json:"current"`
			UserAgent  string  `json:"user_agent"`
		} `json:"logins"`
	}
	doJSON(t, restarted, "GET", "/auth/logins?status=active", refreshed.Token, "", fiber.StatusOK, &loginsResp)
	var webID, deskID string
	for _, l := range loginsResp.Logins {
		if l.UserAgent != "" {
			t.Fatalf("list endpoint must not expose raw user_agent: %+v", l)
		}
		if l.Client == "web" && l.Current {
			webID = l.ID
			if l.DeviceName != nil {
				t.Fatalf("web login must ignore X-Myaaw-Device, got %q", *l.DeviceName)
			}
		}
		if l.Client == "desktop" && !l.Current && l.DeviceName != nil && *l.DeviceName == "MacBook-Pro-Andi" {
			deskID = l.ID
		}
	}
	if webID == "" || deskID == "" {
		t.Fatalf("expected web(current) and desktop logins, got %+v", loginsResp.Logins)
	}

	// 8. GET /auth/logins/:id includes user_agent and created_ip.
	var detail struct {
		ID        string `json:"id"`
		CreatedIP string `json:"created_ip"`
		UserAgent string `json:"user_agent"`
	}
	doJSON(t, restarted, "GET", "/auth/logins/"+deskID, refreshed.Token, "", fiber.StatusOK, &detail)
	if detail.ID != deskID || detail.UserAgent == "" {
		t.Fatalf("login detail = %+v", detail)
	}

	// 9. DELETE /auth/logins/:id revokes desktop immediately while keeping web active.
	doJSON(t, restarted, "DELETE", "/auth/logins/"+deskID, refreshed.Token, "", fiber.StatusNoContent, nil)
	doJSON(t, restarted, "GET", "/auth/me", deskToken, "", fiber.StatusUnauthorized, nil)
	doJSON(t, restarted, "GET", "/auth/me", refreshed.Token, "", fiber.StatusOK, nil)

	// 10. POST /auth/logout with cookie but WITHOUT X-Myaaw-Client -> 403.
	badLogout := httptest.NewRequest("POST", "/auth/logout", nil)
	badLogout.AddCookie(rotatedWebCookie)
	badLogoutResp, err := restarted.Test(badLogout)
	if err != nil {
		t.Fatalf("bad logout: %v", err)
	}
	badLogoutResp.Body.Close()
	if badLogoutResp.StatusCode != fiber.StatusForbidden {
		t.Fatalf("logout with cookie and no X-Myaaw-Client status = %d, want 403", badLogoutResp.StatusCode)
	}

	// 11. POST /auth/logout works WITHOUT Authorization header (e.g. expired access token) -> 204 + clears cookie.
	okLogout := httptest.NewRequest("POST", "/auth/logout", nil)
	okLogout.Header.Set("X-Myaaw-Client", "web")
	okLogout.AddCookie(rotatedWebCookie)
	okLogoutResp, err := restarted.Test(okLogout)
	if err != nil {
		t.Fatalf("ok logout: %v", err)
	}
	okLogoutResp.Body.Close()
	if okLogoutResp.StatusCode != fiber.StatusNoContent {
		t.Fatalf("logout status = %d, want 204", okLogoutResp.StatusCode)
	}
	if ck := findCookie(okLogoutResp, service.RefreshCookieName); ck == nil || ck.MaxAge >= 0 {
		t.Fatalf("logout must clear cookie, got %+v", ck)
	}
	doJSON(t, restarted, "GET", "/auth/me", refreshed.Token, "", fiber.StatusUnauthorized, nil)

	// 12. POST /auth/logout-all revokes all active logins and returns {"revoked": N}.
	rA := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"username":"myaaw","password":"new-strong-password"}`))
	rA.Header.Set("Content-Type", "application/json")
	rA.Header.Set("X-Myaaw-Client", "web")
	resA, err := restarted.Test(rA, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("login before logout-all: %v", err)
	}
	var outA struct{ Token string `json:"token"` }
	_ = json.NewDecoder(resA.Body).Decode(&outA)
	resA.Body.Close()

	var logoutAllResp struct {
		Revoked int `json:"revoked"`
	}
	doJSON(t, restarted, "POST", "/auth/logout-all", outA.Token, "", fiber.StatusOK, &logoutAllResp)
	if logoutAllResp.Revoked < 1 {
		t.Fatalf("logout-all revoked = %d, want >= 1", logoutAllResp.Revoked)
	}
	doJSON(t, restarted, "GET", "/auth/me", outA.Token, "", fiber.StatusUnauthorized, nil)
	_ = deskCookie
}

func TestRouterAuthLoginRateLimit(t *testing.T) {
	t.Setenv("MYAAW_AUTH_LOGIN_RPM", "3")
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"username":"myaaw","password":"wrong"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
		if err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
		resp.Body.Close()
		if resp.StatusCode != fiber.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, resp.StatusCode)
		}
	}
	req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"username":"myaaw","password":"wrong"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("rate-limited attempt: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != fiber.StatusTooManyRequests {
		t.Fatalf("4th attempt status = %d, want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429")
	}
}

func TestRouterGroupUploadSigning(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	app := mustNewApp(t)
	token := login(t, app)

	// Create a group and place an uploaded PNG in its uploads folder.
	var created struct {
		ID string `json:"id"`
	}
	doJSON(t, app, "POST", "/groups", token, `{"name":"Media Room","members":["myfriend"]}`, fiber.StatusCreated, &created)
	if created.ID == "" {
		t.Fatal("missing group id")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	uploadDir := filepath.Join(home, ".myaaw", "controlplane", "group_uploads", created.ID, "msg-1")
	if err := os.MkdirAll(uploadDir, 0o700); err != nil {
		t.Fatalf("mkdir uploadDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(uploadDir, "sample.txt"), []byte("hello-group-media"), 0o600); err != nil {
		t.Fatalf("write upload: %v", err)
	}
	cpdb, err := service.OpenControlPlaneDB()
	if err != nil {
		t.Fatalf("OpenControlPlaneDB: %v", err)
	}
	attJSON := `[{"stored_name":"sample.txt","file_name":"sample.txt","mime_type":"text/plain","kind":"file","size":17}]`
	if _, err := cpdb.DB().Exec(`
		INSERT INTO group_messages (id, group_id, sender_type, sender_name, content, attachments_json, created_at)
		VALUES ('msg-1', ?, 'user', 'User', 'file', ?, '2026-12-13T00:00:00Z')`,
		created.ID, attJSON,
	); err != nil {
		_ = cpdb.Close()
		t.Fatalf("insert group_messages attachment: %v", err)
	}
	_ = cpdb.Close()

	// Sign upload path.
	var signed struct {
		ExpiresAt int64             `json:"expires_at"`
		URLs      map[string]string `json:"urls"`
	}
	doJSON(t, app, "POST", "/groups/"+created.ID+"/uploads/sign", token, `{"paths":["msg-1/sample.txt"]}`, fiber.StatusOK, &signed)
	suffix := signed.URLs["msg-1/sample.txt"]
	if suffix == "" || signed.ExpiresAt == 0 {
		t.Fatalf("unexpected sign response: %+v", signed)
	}

	// Signed URL works without bearer token.
	req := httptest.NewRequest("GET", "/groups/"+created.ID+"/uploads/msg-1/sample.txt?"+suffix, nil)
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("GET signed group upload: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK || string(body) != "hello-group-media" {
		t.Fatalf("signed upload status=%d body=%q", resp.StatusCode, string(body))
	}

	// ?token= query param is rejected.
	qReq := httptest.NewRequest("GET", "/groups/"+created.ID+"/uploads/msg-1/sample.txt?token="+token, nil)
	qResp, err := app.Test(qReq)
	if err != nil {
		t.Fatalf("GET query token: %v", err)
	}
	qResp.Body.Close()
	if qResp.StatusCode != fiber.StatusUnauthorized {
		t.Fatalf("query token upload status = %d, want 401", qResp.StatusCode)
	}

	// Tampered signature is rejected.
	badReq := httptest.NewRequest("GET", "/groups/"+created.ID+"/uploads/msg-1/sample.txt?"+suffix+"0", nil)
	badResp, err := app.Test(badReq)
	if err != nil {
		t.Fatalf("GET tampered sig: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != fiber.StatusUnauthorized {
		t.Fatalf("tampered sig status = %d, want 401", badResp.StatusCode)
	}

	// Traversal path is rejected on /sign.
	doJSON(t, app, "POST", "/groups/"+created.ID+"/uploads/sign", token, `{"paths":["../secret.txt"]}`, fiber.StatusBadRequest, nil)
}

func TestRouterGitDiscardHunkAndRecursiveFileSearch(t *testing.T) {
	setupTestAgent(t, "http://127.0.0.1:1")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	repoDir := filepath.Join(home, "router-proj")
	if err := os.MkdirAll(filepath.Join(repoDir, "deep", "sub"), 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repoDir, "node_modules", "pkg"), 0o755); err != nil {
		t.Fatalf("mkdir node_modules: %v", err)
	}

	gitRun := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Tester",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Tester",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	gitRun("init")
	gitRun("config", "user.name", "Tester")
	gitRun("config", "user.email", "test@example.com")

	lines := []string{
		"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "a10",
		"a11", "a12", "a13", "a14", "a15", "a16", "a17", "a18", "a19", "a20",
	}
	if err := os.WriteFile(filepath.Join(repoDir, "deep", "sub", "target.go"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write target.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "node_modules", "pkg", "target.go"), []byte("ignored\n"), 0o644); err != nil {
		t.Fatalf("write node_modules target.go: %v", err)
	}
	gitRun("add", "deep/sub/target.go")
	gitRun("commit", "-m", "init")

	edited := append([]string{}, lines...)
	edited[1] = "a2-changed"
	edited[18] = "a19-changed"
	if err := os.WriteFile(filepath.Join(repoDir, "deep", "sub", "target.go"), []byte(strings.Join(edited, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("modify target.go: %v", err)
	}

	app := mustNewApp(t)
	token := login(t, app)

	// Create a conversation attached to repoDir.
	bodyBytes, _ := json.Marshal(map[string]string{
		"title":       "Project Chat",
		"working_dir": repoDir,
	})
	var conv struct {
		ID string `json:"id"`
	}
	doJSON(t, app, "POST", "/agents/myfriend/conversations", token, string(bodyBytes), fiber.StatusCreated, &conv)
	if conv.ID == "" {
		t.Fatal("missing conversation id")
	}

	// Recursive filename search finds deeply nested file and skips node_modules/.git.
	var searchResp struct {
		Matches []service.SearchMatch `json:"matches"`
	}
	doJSON(t, app, "GET", "/agents/myfriend/fs/search?q=target&path=/project&conversation_id="+conv.ID+"&mode=name", token, "", fiber.StatusOK, &searchResp)
	if len(searchResp.Matches) != 1 || searchResp.Matches[0].Path != "/project/deep/sub/target.go" || searchResp.Matches[0].RelPath != "deep/sub/target.go" || searchResp.Matches[0].Name != "target.go" {
		t.Fatalf("unexpected recursive name search matches: %+v", searchResp.Matches)
	}
	// Invalid search mode returns 400.
	doJSON(t, app, "GET", "/agents/myfriend/fs/search?q=target&path=/project&conversation_id="+conv.ID+"&mode=invalid", token, "", fiber.StatusBadRequest, nil)

	// Fetch diff and discard only the first hunk via HTTP endpoint.
	var diffResp service.GitDiffResponse
	doJSON(t, app, "GET", "/agents/myfriend/conversations/"+conv.ID+"/git/diff?path=deep/sub/target.go", token, "", fiber.StatusOK, &diffResp)
	firstHunkIdx := strings.Index(diffResp.Diff, "@@ ")
	secondHunkIdx := strings.Index(diffResp.Diff[firstHunkIdx+3:], "@@ ")
	if firstHunkIdx < 0 || secondHunkIdx < 0 {
		t.Fatalf("expected 2 hunks in diff:\n%s", diffResp.Diff)
	}
	firstHunkPatch := diffResp.Diff[:firstHunkIdx+3+secondHunkIdx]

	discardPayload, _ := json.Marshal(map[string]any{
		"path":   "deep/sub/target.go",
		"patch":  firstHunkPatch,
		"staged": false,
	})
	var okResp struct {
		OK bool `json:"ok"`
	}
	doJSON(t, app, "POST", "/agents/myfriend/conversations/"+conv.ID+"/git/discard-hunk", token, string(discardPayload), fiber.StatusOK, &okResp)
	if !okResp.OK {
		t.Fatalf("expected ok=true, got %+v", okResp)
	}

	content, err := os.ReadFile(filepath.Join(repoDir, "deep", "sub", "target.go"))
	if err != nil {
		t.Fatalf("read target.go: %v", err)
	}
	if strings.Contains(string(content), "a2-changed") || !strings.Contains(string(content), "a19-changed") {
		t.Fatalf("expected only hunk 1 reverted, got:\n%s", string(content))
	}

	// Security: traversal & mismatched patch return 400.
	badPayload, _ := json.Marshal(map[string]any{
		"path":  "../outside.txt",
		"patch": firstHunkPatch,
	})
	doJSON(t, app, "POST", "/agents/myfriend/conversations/"+conv.ID+"/git/discard-hunk", token, string(badPayload), fiber.StatusBadRequest, nil)
}
