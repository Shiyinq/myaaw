package main

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"sync"
	"unsafe"
)

const macChromePath = "/_desktop/mac-chrome"

// macTrafficLightsRect holds the bounding box of the three native macOS window
// buttons (close, miniaturize, zoom) in top-left window contentView points.
type macTrafficLightsRect struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}

// macChromeMetrics describes the symmetric container dimensions derived from
// the live native macOS traffic lights geometry.
type macChromeMetrics struct {
	OK         bool `json:"ok"`
	DockWidth  int  `json:"dockWidth,omitempty"`
	DockHeight int  `json:"dockHeight,omitempty"`
}

// computeMacChromeMetrics derives exact symmetric container dimensions from a
// measured traffic-light bounding box so left/right and top/bottom clearances
// match on both classic macOS (12px buttons, ~66-68px wide) and macOS 26 Tahoe
// Liquid Glass (14px buttons, ~78px wide).
func computeMacChromeMetrics(r macTrafficLightsRect) (macChromeMetrics, bool) {
	w := r.Right - r.Left
	h := r.Bottom - r.Top
	if r.Left < 3 || r.Left > 24 || r.Top < 2 || r.Top > 24 {
		return macChromeMetrics{}, false
	}
	if w < 36 || w > 84 || h < 8 || h > 24 {
		return macChromeMetrics{}, false
	}
	dockW := int(math.Round(r.Left + r.Right))
	dockH := int(math.Round(r.Top + r.Bottom))
	if dockW < 60 {
		dockW = 60
	} else if dockW > 88 {
		dockW = 88
	}
	if dockH < 24 {
		dockH = 24
	} else if dockH > 38 {
		dockH = 38
	}
	return macChromeMetrics{
		OK:         true,
		DockWidth:  dockW,
		DockHeight: dockH,
	}, true
}

type macChromeReader struct {
	mu      sync.Mutex
	last    macChromeMetrics
	hasLast bool
	probe   func() (macTrafficLightsRect, bool)
}

func newMacChromeReader(getNativeWindow func() unsafe.Pointer) *macChromeReader {
	return &macChromeReader{
		probe: func() (macTrafficLightsRect, bool) {
			if getNativeWindow == nil {
				return macTrafficLightsRect{}, false
			}
			return readMacTrafficLightsRect(getNativeWindow())
		},
	}
}

func (r *macChromeReader) Read() macChromeMetrics {
	if r == nil || r.probe == nil {
		return macChromeMetrics{}
	}
	if rect, ok := r.probe(); ok {
		if metrics, valid := computeMacChromeMetrics(rect); valid {
			r.mu.Lock()
			r.last = metrics
			r.hasLast = true
			r.mu.Unlock()
			return metrics
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.hasLast {
		return r.last
	}
	return macChromeMetrics{}
}

// withMacChrome serves macChromePath (same-origin GET JSON) returning the
// measured native macOS traffic-light container dimensions.
func withMacChrome(next http.Handler, localOrigin string, reader *macChromeReader) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != macChromePath {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != localOrigin {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if ref := r.Header.Get("Referer"); ref != "" && ref != localOrigin && !strings.HasPrefix(ref, localOrigin+"/") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); site != "" && site != "same-origin" && site != "none" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		metrics := macChromeMetrics{}
		if reader != nil {
			metrics = reader.Read()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(metrics)
	})
}
