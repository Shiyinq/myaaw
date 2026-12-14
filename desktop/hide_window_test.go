package main

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWithHideWindow(t *testing.T) {
	const origin = "http://127.0.0.1:39001"
	hideCount := 0
	bridge := newDesktopBridge()
	defer bridge.Close()

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := withDesktopBridge(next, origin, bridge, func() {
		hideCount++
	})

	do := func(method, reqOrigin, referer, contentType, body string) int {
		req := httptest.NewRequest(method, hideWindowPath, strings.NewReader(body))
		if reqOrigin != "" {
			req.Header.Set("Origin", reqOrigin)
		}
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := do(http.MethodPost, origin, origin+"/app/chat", "application/json", `{}`); code != http.StatusNoContent {
		t.Fatalf("valid request = %d, want %d", code, http.StatusNoContent)
	}
	if code := do(http.MethodPost, origin, "", "application/json; charset=utf-8", `{}`); code != http.StatusNoContent {
		t.Fatalf("valid request without referer = %d, want %d", code, http.StatusNoContent)
	}

	cases := []struct {
		name                           string
		method, origin, referer, ctype string
		want                           int
	}{
		{"get", http.MethodGet, origin, "", "application/json", http.StatusMethodNotAllowed},
		{"delete", http.MethodDelete, origin, "", "application/json", http.StatusMethodNotAllowed},
		{"foreign origin", http.MethodPost, "https://evil.example", "", "application/json", http.StatusForbidden},
		{"other loopback port", http.MethodPost, "http://127.0.0.1:39002", "", "application/json", http.StatusForbidden},
		{"missing origin", http.MethodPost, "", origin + "/app", "application/json", http.StatusForbidden},
		{"foreign referer", http.MethodPost, origin, "https://evil.example/app", "application/json", http.StatusForbidden},
		{"prefix spoof referer", http.MethodPost, origin, origin + ".evil.example/app", "application/json", http.StatusForbidden},
		{"non-json content type", http.MethodPost, origin, "", "text/plain", http.StatusUnsupportedMediaType},
		{"missing content type", http.MethodPost, origin, "", "", http.StatusUnsupportedMediaType},
	}
	for _, tc := range cases {
		if code := do(tc.method, tc.origin, tc.referer, tc.ctype, `{}`); code != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, code, tc.want)
		}
	}
	if hideCount != 2 {
		t.Fatalf("hideCount = %d, want 2", hideCount)
	}

	other := httptest.NewRequest(http.MethodGet, "/app", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, other)
	if rec.Code != http.StatusTeapot {
		t.Fatalf("passthrough = %d, want %d", rec.Code, http.StatusTeapot)
	}
}

func TestDesktopBridgeEvents(t *testing.T) {
	bridge := newDesktopBridge()
	defer bridge.Close()

	// Without any connected WebView client, Send returns false so Cmd+W can hide directly.
	if bridge.Send("close-tab") {
		t.Fatalf("Send without clients = true, want false")
	}

	var srv *httptest.Server
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		withDesktopBridge(next, srv.URL, bridge, nil).ServeHTTP(w, r)
	}))
	defer srv.Close()

	// Reject non-GET and cross-origin/cross-site event stream requests.
	postReq, _ := http.NewRequest(http.MethodPost, srv.URL+desktopEventsPath, nil)
	postResp, err := http.DefaultClient.Do(postReq)
	if err != nil {
		t.Fatalf("POST events: %v", err)
	}
	_ = postResp.Body.Close()
	if postResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST events = %d, want %d", postResp.StatusCode, http.StatusMethodNotAllowed)
	}

	crossReq, _ := http.NewRequest(http.MethodGet, srv.URL+desktopEventsPath, nil)
	crossReq.Header.Set("Origin", "https://evil.example")
	crossResp, err := http.DefaultClient.Do(crossReq)
	if err != nil {
		t.Fatalf("cross-origin GET events: %v", err)
	}
	_ = crossResp.Body.Close()
	if crossResp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin GET events = %d, want %d", crossResp.StatusCode, http.StatusForbidden)
	}

	siteReq, _ := http.NewRequest(http.MethodGet, srv.URL+desktopEventsPath, nil)
	siteReq.Header.Set("Sec-Fetch-Site", "cross-site")
	siteResp, err := http.DefaultClient.Do(siteReq)
	if err != nil {
		t.Fatalf("cross-site GET events: %v", err)
	}
	_ = siteResp.Body.Close()
	if siteResp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site GET events = %d, want %d", siteResp.StatusCode, http.StatusForbidden)
	}

	// Open a valid same-origin SSE connection and verify event delivery.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+desktopEventsPath, nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET events: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET events = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	reader := bufio.NewReader(resp.Body)
	// Read initial ": ok\n\n" handshake.
	line, err := reader.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != ": ok" {
		t.Fatalf("initial SSE line = %q, err = %v", line, err)
	}
	_, _ = reader.ReadString('\n')

	if !bridge.Send("close-tab") {
		t.Fatalf("Send with connected client = false, want true")
	}

	done := make(chan string, 1)
	go func() {
		evLine, _ := reader.ReadString('\n')
		done <- strings.TrimSpace(evLine)
	}()

	select {
	case got := <-done:
		if got != "event: close-tab" {
			t.Fatalf("SSE event line = %q, want %q", got, "event: close-tab")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for close-tab SSE event")
	}
}
