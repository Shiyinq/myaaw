package webuiserver

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"path"
	"strings"
)

const dynamicProxyPrefix = "/_webui/proxy/"

type proxyPolicy struct {
	desktop        bool
	deviceName     string
	trustedProxies []netip.Prefix
}

type incomingProtoContextKey struct{}

func withIncomingProto(ctx context.Context, proto string) context.Context {
	return context.WithValue(ctx, incomingProtoContextKey{}, proto)
}

func incomingProtoFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(incomingProtoContextKey{}).(string); ok {
		return v
	}
	return "http"
}

// NewHandler returns an http.Handler serving the static SvelteKit SPA/PWA bundle
// along with the same-origin `/api/*` reverse proxy (SSE-ready), `/_webui/config`,
// `/setup/*` host bootstrap endpoints, `/health`, and `X-Robots-Tag` headers.
func NewHandler(opts Options) http.Handler {
	policy := proxyPolicy{
		desktop:        opts.Desktop,
		deviceName:     opts.resolveDeviceName(),
		trustedProxies: opts.resolveTrustedProxies(),
	}

	apiBase := opts.resolveAPIBaseURL()
	apiTarget, _ := url.Parse(apiBase)
	apiProxy := newStreamingProxy(apiTarget, "/api", policy)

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
			serveDynamicProxy(w, r, policy)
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

func newStreamingProxy(target *url.URL, stripPrefix string, policy proxyPolicy) *httputil.ReverseProxy {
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
			applyProxyHeaders(pr, policy)
		},
		ModifyResponse: func(resp *http.Response) error {
			if policy.desktop {
				_ = stripUpstreamCORSHeaders(resp)
			}
			stripSecure := incomingProtoFromContext(resp.Request.Context()) != "https"
			rewriteSetCookieHeaders(resp, stripPrefix, basePath, stripSecure)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "Control plane unreachable", http.StatusBadGateway)
		},
	}
	return proxy
}

// serveDynamicProxy parses `/_webui/proxy/<scheme>/<host><rest>` and forwards
// the request to `<scheme>://<host><rest>?<query>` with immediate SSE flushing.
func serveDynamicProxy(w http.ResponseWriter, r *http.Request, policy proxyPolicy) {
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
	if host == "" || strings.ContainsAny(host, " \t\r\n@;\\") {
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
			applyProxyHeaders(pr, policy)
		},
		ModifyResponse: func(resp *http.Response) error {
			if policy.desktop {
				_ = stripUpstreamCORSHeaders(resp)
			}
			stripSecure := incomingProtoFromContext(resp.Request.Context()) != "https"
			rewriteSetCookieHeaders(resp, prefixToStrip, "", stripSecure)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "Control plane unreachable", http.StatusBadGateway)
		},
	}
	proxy.ServeHTTP(w, r)
}

func applyProxyHeaders(pr *httputil.ProxyRequest, policy proxyPolicy) {
	clientIP, clientProto := resolveClientIPAndProto(pr.In, policy.trustedProxies)

	pr.Out.Header.Del("X-Forwarded-For")
	pr.Out.Header.Del("X-Real-IP")
	pr.Out.Header.Del("X-Forwarded-Proto")

	if clientIP != "" {
		pr.Out.Header.Set("X-Forwarded-For", clientIP)
		pr.Out.Header.Set("X-Real-IP", clientIP)
	}
	pr.Out.Header.Set("X-Forwarded-Proto", clientProto)

	if policy.desktop {
		pr.Out.Header.Set("X-Myaaw-Client", "desktop")
		if policy.deviceName != "" {
			pr.Out.Header.Set("X-Myaaw-Device", policy.deviceName)
		} else {
			pr.Out.Header.Del("X-Myaaw-Device")
		}
	} else {
		pr.Out.Header.Del("X-Myaaw-Device")
	}

	pr.Out = pr.Out.WithContext(withIncomingProto(pr.Out.Context(), clientProto))
}

func resolveClientIPAndProto(r *http.Request, trusted []netip.Prefix) (string, string) {
	directProto := "http"
	if r.TLS != nil {
		directProto = "https"
	}

	remoteIP, ok := parseIPString(r.RemoteAddr)
	if !ok {
		return "", directProto
	}
	if !isTrustedIP(remoteIP, trusted) {
		return remoteIP.String(), directProto
	}

	clientIP := resolveTrustedClientIP(r, remoteIP, trusted)
	clientProto := resolveTrustedProto(r, directProto)
	return clientIP, clientProto
}

func resolveTrustedClientIP(r *http.Request, remoteIP netip.Addr, trusted []netip.Prefix) string {
	xffVals := r.Header.Values("X-Forwarded-For")
	if len(xffVals) > 0 {
		var tokens []string
		for _, v := range xffVals {
			for _, part := range strings.Split(v, ",") {
				if t := strings.TrimSpace(part); t != "" {
					tokens = append(tokens, t)
				}
			}
		}
		if len(tokens) > 0 {
			var leftmostTrusted netip.Addr
			sawValid := false
			for i := len(tokens) - 1; i >= 0; i-- {
				addr, ok := parseIPString(tokens[i])
				if !ok {
					// Stop walking left if a malformed token appears so an
					// attacker cannot smuggle an arbitrary IP behind garbage.
					if sawValid && leftmostTrusted.IsValid() {
						return leftmostTrusted.String()
					}
					return remoteIP.String()
				}
				sawValid = true
				if !isTrustedIP(addr, trusted) {
					return addr.String()
				}
				leftmostTrusted = addr
			}
			if leftmostTrusted.IsValid() {
				return leftmostTrusted.String()
			}
		}
	}

	if realIP, ok := parseIPString(r.Header.Get("X-Real-IP")); ok {
		return realIP.String()
	}
	return remoteIP.String()
}

func resolveTrustedProto(r *http.Request, directProto string) string {
	vals := r.Header.Values("X-Forwarded-Proto")
	if len(vals) == 0 {
		return directProto
	}
	for i := len(vals) - 1; i >= 0; i-- {
		parts := strings.Split(vals[i], ",")
		for j := len(parts) - 1; j >= 0; j-- {
			token := strings.ToLower(strings.TrimSpace(parts[j]))
			if token == "" {
				continue
			}
			if token == "https" || token == "http" {
				return token
			}
			return directProto
		}
	}
	return directProto
}

func parseIPString(raw string) (netip.Addr, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return netip.Addr{}, false
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.TrimPrefix(strings.TrimSuffix(s, "]"), "[")
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap().WithZone(""), true
}

func isTrustedIP(addr netip.Addr, trusted []netip.Prefix) bool {
	if !addr.IsValid() {
		return false
	}
	unmapped := addr.Unmap()
	for _, p := range trusted {
		if p.Contains(addr) || p.Contains(unmapped) {
			return true
		}
	}
	return false
}

func rewriteSetCookieHeaders(resp *http.Response, scopePrefix, upstreamBasePath string, stripSecure bool) {
	rawCookies := resp.Header.Values("Set-Cookie")
	if len(rawCookies) == 0 {
		return
	}
	scopePrefix = strings.TrimRight(scopePrefix, "/")
	upstreamBasePath = strings.TrimRight(upstreamBasePath, "/")

	rewritten := make([]string, 0, len(rawCookies))
	for _, raw := range rawCookies {
		if out := rewriteSingleSetCookie(raw, scopePrefix, upstreamBasePath, stripSecure); out != "" {
			rewritten = append(rewritten, out)
		}
	}
	resp.Header.Del("Set-Cookie")
	for _, c := range rewritten {
		resp.Header.Add("Set-Cookie", c)
	}
}

func rewriteSingleSetCookie(raw, scopePrefix, upstreamBasePath string, stripSecure bool) string {
	c, err := http.ParseSetCookie(raw)
	if err != nil {
		return rewriteRawSetCookieFallback(raw, scopePrefix, upstreamBasePath, stripSecure)
	}
	c.Path = scopeCookiePath(c.Path, scopePrefix, upstreamBasePath)
	c.Domain = ""
	if stripSecure {
		c.Secure = false
	}
	return c.String()
}

func scopeCookiePath(origPath, scopePrefix, upstreamBasePath string) string {
	trimmed := strings.TrimSpace(origPath)
	if trimmed == "" || trimmed == "/" {
		return scopePrefix + "/"
	}
	hadTrailingSlash := strings.HasSuffix(trimmed, "/")
	cleaned := path.Clean("/" + trimmed)
	if upstreamBasePath != "" {
		if cleaned == upstreamBasePath {
			return scopePrefix + "/"
		}
		if strings.HasPrefix(cleaned, upstreamBasePath+"/") {
			cleaned = strings.TrimPrefix(cleaned, upstreamBasePath)
		}
	}
	if cleaned == "/" {
		return scopePrefix + "/"
	}
	if hadTrailingSlash {
		return scopePrefix + cleaned + "/"
	}
	return scopePrefix + cleaned
}

func rewriteRawSetCookieFallback(raw, scopePrefix, upstreamBasePath string, stripSecure bool) string {
	parts := strings.Split(raw, ";")
	if len(parts) == 0 {
		return raw
	}
	out := []string{strings.TrimSpace(parts[0])}
	existingPath := ""
	for _, attr := range parts[1:] {
		trimmed := strings.TrimSpace(attr)
		if trimmed == "" {
			continue
		}
		k, v, hasVal := strings.Cut(trimmed, "=")
		key := strings.ToLower(strings.TrimSpace(k))
		switch key {
		case "path":
			if hasVal {
				existingPath = strings.TrimSpace(v)
			}
		case "domain":
			// Strip Domain so proxied cookies stay host-only.
		case "secure":
			if !stripSecure {
				out = append(out, "Secure")
			}
		default:
			out = append(out, trimmed)
		}
	}
	out = append(out, "Path="+scopeCookiePath(existingPath, scopePrefix, upstreamBasePath))
	return strings.Join(out, "; ")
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
