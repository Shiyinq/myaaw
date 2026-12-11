package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWithOpenExternal(t *testing.T) {
	const origin = "http://127.0.0.1:39001"
	var opened []string
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := withOpenExternal(next, origin, func(u string) error {
		opened = append(opened, u)
		return nil
	})

	do := func(method, reqOrigin, contentType, body string) int {
		req := httptest.NewRequest(method, openExternalPath, strings.NewReader(body))
		if reqOrigin != "" {
			req.Header.Set("Origin", reqOrigin)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := do(http.MethodPost, origin, "application/json", `{"url":"http://localhost:16369/agents/a/project/preview/t/index.html"}`); code != http.StatusNoContent {
		t.Fatalf("valid request = %d", code)
	}
	cases := []struct {
		name                       string
		method, origin, ctype, url string
		want                       int
	}{
		{"get", http.MethodGet, origin, "application/json", `{"url":"https://example.com"}`, http.StatusMethodNotAllowed},
		{"foreign origin", http.MethodPost, "https://evil.example", "application/json", `{"url":"https://example.com"}`, http.StatusForbidden},
		{"no origin", http.MethodPost, "", "application/json", `{"url":"https://example.com"}`, http.StatusForbidden},
		{"form post", http.MethodPost, origin, "text/plain", `{"url":"https://example.com"}`, http.StatusUnsupportedMediaType},
		{"file scheme", http.MethodPost, origin, "application/json", `{"url":"file:///etc/passwd"}`, http.StatusBadRequest},
		{"javascript", http.MethodPost, origin, "application/json", `{"url":"javascript:alert(1)"}`, http.StatusBadRequest},
		{"relative", http.MethodPost, origin, "application/json", `{"url":"/agents/a"}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		if code := do(tc.method, tc.origin, tc.ctype, tc.url); code != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, code, tc.want)
		}
	}
	if len(opened) != 1 {
		t.Fatalf("opened = %v", opened)
	}

	other := httptest.NewRequest(http.MethodGet, "/app", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, other)
	if rec.Code != http.StatusTeapot {
		t.Fatalf("passthrough = %d", rec.Code)
	}
}
