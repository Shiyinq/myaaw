package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// openExternalPath lets the dashboard hand an http(s) URL to the system
// browser. The macOS WKWebView silently drops target="_blank" navigations, so
// links like "Open in browser" otherwise do nothing inside the desktop app.
const openExternalPath = "/_webui/open-external"

type openExternalRequest struct {
	URL string `json:"url"`
}

// withOpenExternal serves openExternalPath and passes everything else through.
// It only accepts a JSON POST from the desktop's own origin: a JSON body forces
// a CORS preflight that this server never answers, and the Origin check stops
// other local pages from using it to launch arbitrary URLs.
func withOpenExternal(next http.Handler, localOrigin string, open func(string) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != openExternalPath {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("Origin") != localOrigin {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
			http.Error(w, "unsupported media type", http.StatusUnsupportedMediaType)
			return
		}

		var body openExternalRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&body); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		target, err := url.Parse(strings.TrimSpace(body.URL))
		if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
			http.Error(w, "only absolute http(s) URLs can be opened", http.StatusBadRequest)
			return
		}
		if err := open(target.String()); err != nil {
			http.Error(w, "failed to open browser", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
