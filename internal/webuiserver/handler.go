package webuiserver

import (
	"encoding/json"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
)

const dynamicProxyPrefix = "/_webui/proxy/"

// NewHandler returns an http.Handler serving the static SvelteKit SPA/PWA bundle
// along with the same-origin `/api/*` reverse proxy (SSE-ready), `/_webui/config`,
// `/setup/*` host bootstrap endpoints, `/health`, and `X-Robots-Tag` headers.
func NewHandler(opts Options) http.Handler {
	apiBase := opts.resolveAPIBaseURL()
	apiTarget, _ := url.Parse(apiBase)
	apiProxy := newStreamingProxy(apiTarget, "/api", opts.Desktop)

	setup := newSetupManager(opts)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path

		// Desktop app serves embedded assets from memory; never expose a PWA
		// service worker or the marketing landing page there.
		if opts.Desktop && (p == "/service-worker.js" || p == "/sw.js") {
			http.NotFound(w, r)
			return
		}
		if opts.Desktop && p == "/" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		if p == "/health" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("OK"))
			return
		}

		if p == "/_webui/config" {
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, http.StatusOK, opts.runtimeConfig())
			return
		}

		// Desktop dynamic proxy: lets the Wails WebView talk to any remote
		// control plane URL without running into browser CORS restrictions.
		if opts.EnableDynamicRemoteProxy && strings.HasPrefix(p, dynamicProxyPrefix) {
			serveDynamicProxy(w, r, opts.Desktop)
			return
		}

		// Public hosting hides the entire /setup surface (page + endpoints).
		if opts.resolvePublicMode() && (p == "/setup" || strings.HasPrefix(p, "/setup/")) {
			http.NotFound(w, r)
			return
		}

		// Setup API endpoints.
		switch p {
		case "/setup/token":
			w.Header().Set("Cache-Control", "no-store")
			setup.handleToken(w, r)
			return
		case "/setup/status":
			w.Header().Set("Cache-Control", "no-store")
			setup.handleStatus(w, r)
			return
		case "/setup/progress":
			w.Header().Set("Cache-Control", "no-store")
			setup.handleProgress(w, r)
			return
		case "/setup/install":
			w.Header().Set("Cache-Control", "no-store")
			setup.handleInstall(w, r)
			return
		}

		// Same-origin /api/* reverse proxy to the configured control plane.
		if p == "/api" || strings.HasPrefix(p, "/api/") {
			if apiProxy == nil {
				http.Error(w, "Control plane unreachable", http.StatusBadGateway)
				return
			}
			apiProxy.ServeHTTP(w, r)
			return
		}

		// All dashboard pages and static assets carry X-Robots-Tag.
		w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		serveStaticOrSPA(w, r, opts.Assets)
	})
}

func stripUpstreamCORSHeaders(resp *http.Response) error {
	resp.Header.Del("Access-Control-Allow-Origin")
	resp.Header.Del("Access-Control-Allow-Credentials")
	resp.Header.Del("Access-Control-Allow-Methods")
	resp.Header.Del("Access-Control-Allow-Headers")
	resp.Header.Del("Access-Control-Max-Age")
	return nil
}

func newStreamingProxy(target *url.URL, stripPrefix string, desktopMode bool) *httputil.ReverseProxy {
	if target == nil || target.Scheme == "" || target.Host == "" {
		return nil
	}
	basePath := strings.TrimRight(target.Path, "/")
	proxy := &httputil.ReverseProxy{
		// Flush immediately so SSE chat streams and PTY terminal streams never buffer.
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme = target.Scheme
			pr.Out.URL.Host = target.Host

			relPath := strings.TrimPrefix(pr.In.URL.Path, stripPrefix)
			if relPath != "" && !strings.HasPrefix(relPath, "/") {
				relPath = "/" + relPath
			}
			pr.Out.URL.Path = basePath + relPath
			if pr.In.URL.RawPath != "" {
				relRaw := strings.TrimPrefix(pr.In.URL.RawPath, stripPrefix)
				if relRaw != "" && !strings.HasPrefix(relRaw, "/") {
					relRaw = "/" + relRaw
				}
				pr.Out.URL.RawPath = basePath + relRaw
			}
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery
			pr.Out.Host = target.Host
			// Remove WebView/browser Origin so the upstream treats proxied requests
			// as server-to-server rather than rejecting custom WebView schemes.
			pr.Out.Header.Del("Origin")
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "Control plane unreachable", http.StatusBadGateway)
		},
	}
	if desktopMode {
		proxy.ModifyResponse = stripUpstreamCORSHeaders
	}
	return proxy
}

// serveDynamicProxy parses `/_webui/proxy/<scheme>/<host><rest>` and forwards
// the request to `<scheme>://<host><rest>?<query>` with immediate SSE flushing.
func serveDynamicProxy(w http.ResponseWriter, r *http.Request, desktopMode bool) {
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		if u, err := url.Parse(origin); err != nil || !strings.EqualFold(u.Host, r.Host) {
			http.Error(w, "Cross-origin proxy request denied", http.StatusForbidden)
			return
		}
	}

	rest := strings.TrimPrefix(r.URL.Path, dynamicProxyPrefix)
	scheme, afterScheme, ok := strings.Cut(rest, "/")
	if !ok || (scheme != "http" && scheme != "https") {
		http.Error(w, "Invalid proxy scheme", http.StatusBadRequest)
		return
	}

	host, upstreamPath, hasPath := strings.Cut(afterScheme, "/")
	if host == "" || strings.ContainsAny(host, " \t\r\n@") {
		http.Error(w, "Invalid proxy host", http.StatusBadRequest)
		return
	}
	if hasPath {
		upstreamPath = "/" + upstreamPath
	} else {
		upstreamPath = "/"
	}

	target := &url.URL{
		Scheme: scheme,
		Host:   host,
	}

	prefixToStrip := dynamicProxyPrefix + scheme + "/" + host
	proxy := &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme = target.Scheme
			pr.Out.URL.Host = target.Host
			pr.Out.URL.Path = upstreamPath
			if pr.In.URL.RawPath != "" && strings.HasPrefix(pr.In.URL.RawPath, prefixToStrip) {
				rawRest := strings.TrimPrefix(pr.In.URL.RawPath, prefixToStrip)
				if rawRest == "" {
					rawRest = "/"
				}
				pr.Out.URL.RawPath = rawRest
			}
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery
			pr.Out.Host = target.Host
			pr.Out.Header.Del("Origin")
			pr.Out.Header.Del("Referer")
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "Control plane unreachable", http.StatusBadGateway)
		},
	}
	if desktopMode {
		proxy.ModifyResponse = stripUpstreamCORSHeaders
	}
	proxy.ServeHTTP(w, r)
}

func serveStaticOrSPA(w http.ResponseWriter, r *http.Request, assets fs.FS) {
	if assets == nil {
		http.Error(w, "WebUI assets not configured", http.StatusInternalServerError)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	clean := path.Clean("/" + r.URL.Path)
	rel := strings.TrimPrefix(clean, "/")

	// 1. Exact file match (assets, sw.js, manifest.webmanifest, icons, etc.).
	if rel != "" && serveFileIfExists(w, r, assets, rel) {
		return
	}

	// 2. Prerendered static routes like /offline -> offline.html or offline/index.html.
	if rel != "" {
		if serveFileIfExists(w, r, assets, rel+".html") {
			return
		}
		if serveFileIfExists(w, r, assets, rel+"/index.html") {
			return
		}
	}

	// 3. SPA fallback to index.html.
	if !serveFileIfExists(w, r, assets, "index.html") {
		http.NotFound(w, r)
	}
}

func serveFileIfExists(w http.ResponseWriter, r *http.Request, assets fs.FS, name string) bool {
	f, err := assets.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}

	setCacheHeaders(w, name)

	if rs, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(w, r, info.Name(), info.ModTime(), rs)
		return true
	}

	// Fallback for fs.File implementations that do not implement io.ReadSeeker.
	data, err := io.ReadAll(f)
	if err != nil {
		return false
	}
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
	return true
}

func setCacheHeaders(w http.ResponseWriter, name string) {
	switch {
	case strings.HasPrefix(name, "_app/immutable/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	case name == "index.html" || name == "sw.js" || name == "service-worker.js" || name == "manifest.webmanifest" || strings.HasSuffix(name, ".html"):
		w.Header().Set("Cache-Control", "no-cache")
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"message": message})
}
