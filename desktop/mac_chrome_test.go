package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestComputeMacChromeMetrics(t *testing.T) {
	cases := []struct {
		name      string
		rect      macTrafficLightsRect
		wantOK    bool
		wantWidth int
		wantH     int
	}{
		{
			name:      "classic macOS 12px traffic lights (8px inset)",
			rect:      macTrafficLightsRect{Left: 8, Top: 8, Right: 60, Bottom: 20},
			wantOK:    true,
			wantWidth: 68,
			wantH:     28,
		},
		{
			name:      "classic macOS SDK 15.5 traffic lights (7px inset)",
			rect:      macTrafficLightsRect{Left: 7, Top: 7, Right: 59, Bottom: 19},
			wantOK:    true,
			wantWidth: 66,
			wantH:     26,
		},
		{
			name:      "macOS 26 Tahoe Liquid Glass traffic lights (9px inset)",
			rect:      macTrafficLightsRect{Left: 9, Top: 9, Right: 69, Bottom: 23},
			wantOK:    true,
			wantWidth: 78,
			wantH:     32,
		},
		{
			name:      "symmetric NSButton hit-slop cancels out identically",
			rect:      macTrafficLightsRect{Left: 7, Top: 6, Right: 61, Bottom: 22},
			wantOK:    true,
			wantWidth: 68,
			wantH:     28,
		},
		{
			name:   "zero rect rejected",
			rect:   macTrafficLightsRect{},
			wantOK: false,
		},
		{
			name:   "out-of-range left rejected",
			rect:   macTrafficLightsRect{Left: 40, Top: 8, Right: 92, Bottom: 20},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := computeMacChromeMetrics(tc.rect)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (got %+v)", ok, tc.wantOK, got)
			}
			if !tc.wantOK {
				return
			}
			if got.DockWidth != tc.wantWidth || got.DockHeight != tc.wantH {
				t.Fatalf("got %dx%d, want %dx%d", got.DockWidth, got.DockHeight, tc.wantWidth, tc.wantH)
			}
		})
	}
}

func TestMacChromeReaderCachesLastValid(t *testing.T) {
	live := true
	reader := &macChromeReader{
		probe: func() (macTrafficLightsRect, bool) {
			if !live {
				return macTrafficLightsRect{}, false
			}
			return macTrafficLightsRect{Left: 9, Top: 9, Right: 69, Bottom: 23}, true
		},
	}

	first := reader.Read()
	if !first.OK || first.DockWidth != 78 || first.DockHeight != 32 {
		t.Fatalf("first Read() = %+v, want OK 78x32", first)
	}

	// Simulate fullscreen hiding the buttons: cached dimensions remain available.
	live = false
	second := reader.Read()
	if !second.OK || second.DockWidth != 78 || second.DockHeight != 32 {
		t.Fatalf("cached Read() = %+v, want OK 78x32", second)
	}
}

func TestWithMacChrome(t *testing.T) {
	const origin = "http://127.0.0.1:39001"
	reader := &macChromeReader{
		probe: func() (macTrafficLightsRect, bool) {
			return macTrafficLightsRect{Left: 7, Top: 7, Right: 59, Bottom: 19}, true
		},
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	h := withMacChrome(next, origin, reader)

	req := httptest.NewRequest(http.MethodGet, macChromePath, nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET mac-chrome = %d, want 200", rec.Code)
	}
	var got macChromeMetrics
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !got.OK || got.DockWidth != 66 || got.DockHeight != 26 {
		t.Fatalf("metrics = %+v, want OK 66x26", got)
	}

	// Reject non-GET and cross-origin requests.
	badCases := []struct {
		name                           string
		method, reqOrigin, ref, sfSite string
		want                           int
	}{
		{"post", http.MethodPost, "", "", "", http.StatusMethodNotAllowed},
		{"foreign origin", http.MethodGet, "https://evil.example", "", "", http.StatusForbidden},
		{"foreign referer", http.MethodGet, "", origin + ".evil.example/app", "", http.StatusForbidden},
		{"cross-site", http.MethodGet, "", "", "cross-site", http.StatusForbidden},
	}
	for _, tc := range badCases {
		r := httptest.NewRequest(tc.method, macChromePath, nil)
		if tc.reqOrigin != "" {
			r.Header.Set("Origin", tc.reqOrigin)
		}
		if tc.ref != "" {
			r.Header.Set("Referer", tc.ref)
		}
		if tc.sfSite != "" {
			r.Header.Set("Sec-Fetch-Site", tc.sfSite)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, w.Code, tc.want)
		}
	}

	// Passthrough for unrelated routes.
	other := httptest.NewRequest(http.MethodGet, "/app", nil)
	otherRec := httptest.NewRecorder()
	h.ServeHTTP(otherRec, other)
	if otherRec.Code != http.StatusTeapot {
		t.Fatalf("passthrough = %d, want %d", otherRec.Code, http.StatusTeapot)
	}
}

func TestDesktopAppIcon(t *testing.T) {
	// Packaged macOS .app bundle with iconfile.icns skips runtime icon override.
	bundleRoot := filepath.Join(t.TempDir(), "Myaaw.app")
	exePath := filepath.Join(bundleRoot, "Contents", "MacOS", "Myaaw")
	icnsPath := filepath.Join(bundleRoot, "Contents", "Resources", "iconfile.icns")
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatalf("mkdir MacOS: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(icnsPath), 0o755); err != nil {
		t.Fatalf("mkdir Resources: %v", err)
	}
	if err := os.WriteFile(icnsPath, []byte("icns"), 0o644); err != nil {
		t.Fatalf("write icns: %v", err)
	}

	if got := desktopAppIcon("darwin", exePath); got != nil {
		t.Fatalf("macOS .app bundle icon len = %d, want nil", len(got))
	}
	if got := desktopAppIcon("darwin", "/tmp/myaaw-dev"); !bytes.Equal(got, appIconMacOS) {
		t.Fatalf("macOS dev binary did not return appIconMacOS")
	}
	if got := desktopAppIcon("windows", exePath); !bytes.Equal(got, appIcon) {
		t.Fatalf("windows icon did not return appIcon")
	}
	if got := desktopAppIcon("linux", exePath); !bytes.Equal(got, appIcon) {
		t.Fatalf("linux icon did not return appIcon")
	}
}
