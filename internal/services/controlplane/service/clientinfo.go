package service

import (
	"net"
	"net/netip"
	"os"
	"strings"
	"unicode"
)

const (
	// DefaultTrustedProxies trusts only loopback proxies (nginx, webuiserver) on
	// the same host. Never default to 0.0.0.0/0.
	DefaultTrustedProxies = "127.0.0.1/32,::1/128"

	maxUserAgentRunes  = 256
	maxDeviceNameRunes = 64
)

// ClientMeta carries normalized client identity metadata for login & refresh.
type ClientMeta struct {
	Client     string // web | desktop | api
	DeviceName string
	UserAgent  string
	IP         string
}

// TrustedProxies holds parsed CIDR prefixes allowed to supply forwarded headers.
type TrustedProxies struct {
	prefixes []netip.Prefix
}

// ParseTrustedProxies parses a comma-separated list of CIDRs or single IPs.
// When raw is blank, DefaultTrustedProxies is used.
func ParseTrustedProxies(raw string) *TrustedProxies {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = DefaultTrustedProxies
	}
	parts := strings.Split(raw, ",")
	prefixes := make([]netip.Prefix, 0, len(parts))
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		if pfx, err := netip.ParsePrefix(token); err == nil {
			prefixes = append(prefixes, normalizePrefix(pfx))
			continue
		}
		if addr, err := netip.ParseAddr(token); err == nil {
			addr = addr.Unmap()
			prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return &TrustedProxies{prefixes: prefixes}
}

// TrustedProxiesFromEnv reads MYAAW_TRUSTED_PROXIES (defaulting to loopback).
func TrustedProxiesFromEnv() *TrustedProxies {
	return ParseTrustedProxies(os.Getenv("MYAAW_TRUSTED_PROXIES"))
}

func normalizePrefix(pfx netip.Prefix) netip.Prefix {
	addr := pfx.Addr()
	if addr.Is4In6() {
		bits := pfx.Bits() - 96
		if bits < 0 {
			bits = 0
		}
		return netip.PrefixFrom(addr.Unmap(), bits).Masked()
	}
	return pfx.Masked()
}

// IsTrusted reports whether ipStr (with or without :port) belongs to a trusted proxy CIDR.
func (tp *TrustedProxies) IsTrusted(ipStr string) bool {
	if tp == nil || len(tp.prefixes) == 0 {
		return false
	}
	addr, ok := parseAddr(ipStr)
	if !ok {
		return false
	}
	for _, pfx := range tp.prefixes {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}

// ResolveClientIP determines the real client IP while preventing header spoofing.
// Forwarded headers are consulted ONLY when remoteAddr is in TrustedProxies.
func (tp *TrustedProxies) ResolveClientIP(remoteAddr, xForwardedFor, xRealIP string) string {
	remoteIP, hasRemote := parseAddr(remoteAddr)
	if !hasRemote {
		return strings.TrimSpace(remoteAddr)
	}
	if !tp.contains(remoteIP) {
		return remoteIP.String()
	}

	if xff := strings.TrimSpace(xForwardedFor); xff != "" {
		parts := strings.Split(xff, ",")
		var lastValid netip.Addr
		var haveValid bool
		for i := len(parts) - 1; i >= 0; i-- {
			addr, ok := parseAddr(parts[i])
			if !ok {
				// Stop walking on malformed entries so spoofed values to the left cannot be trusted.
				break
			}
			lastValid = addr
			haveValid = true
			if !tp.contains(addr) {
				return addr.String()
			}
		}
		if haveValid {
			return lastValid.String()
		}
	}

	if realIP, ok := parseAddr(xRealIP); ok {
		return realIP.String()
	}

	return remoteIP.String()
}

// IsHTTPS reports whether the original client request used HTTPS.
// X-Forwarded-Proto is trusted ONLY when remoteAddr is in TrustedProxies.
func (tp *TrustedProxies) IsHTTPS(remoteAddr, directScheme, xForwardedProto string, isTLS bool) bool {
	if isTLS || strings.EqualFold(strings.TrimSpace(directScheme), "https") {
		return true
	}
	remoteIP, ok := parseAddr(remoteAddr)
	if !ok || !tp.contains(remoteIP) {
		return false
	}
	if xfp := strings.TrimSpace(xForwardedProto); xfp != "" {
		parts := strings.Split(xfp, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			token := strings.TrimSpace(parts[i])
			if token == "" {
				continue
			}
			return strings.EqualFold(token, "https")
		}
	}
	return false
}

func (tp *TrustedProxies) contains(addr netip.Addr) bool {
	if tp == nil {
		return false
	}
	addr = addr.Unmap()
	for _, pfx := range tp.prefixes {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}

func parseAddr(raw string) (netip.Addr, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return netip.Addr{}, false
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	// Strip IPv6 zone identifier if present.
	if idx := strings.IndexByte(s, '%'); idx >= 0 {
		s = s[:idx]
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

// IsLoopbackIP reports whether ipStr is a loopback address (127.0.0.0/8 or ::1).
func IsLoopbackIP(ipStr string) bool {
	addr, ok := parseAddr(ipStr)
	if !ok {
		return false
	}
	return addr.IsLoopback()
}

// DisplayIP maps loopback addresses to "Lokal" (with isLocal=true) and leaves
// non-loopback addresses untouched.
func DisplayIP(ipStr string) (string, bool) {
	if IsLoopbackIP(ipStr) {
		return "Lokal", true
	}
	return strings.TrimSpace(ipStr), false
}

// ValidateCSRFClientHeader validates X-Myaaw-Client for CSRF-protected auth
// endpoints (/auth/refresh, /auth/logout with cookie). Only "web" and "desktop"
// are accepted.
func ValidateCSRFClientHeader(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "web":
		return "web", true
	case "desktop":
		return "desktop", true
	default:
		return "", false
	}
}

// NormalizeLoginClient normalizes X-Myaaw-Client for POST /auth/login.
// Unknown or empty values map to "api" (which never receives a refresh token).
func NormalizeLoginClient(raw string) string {
	if client, ok := ValidateCSRFClientHeader(raw); ok {
		return client
	}
	return "api"
}

// SanitizeDeviceName trims whitespace, removes control characters, and truncates
// to 64 runes. It is purely a display label and must never be used for authz.
func SanitizeDeviceName(raw string) string {
	return sanitizeText(raw, maxDeviceNameRunes)
}

// SanitizeUserAgent removes control characters and truncates User-Agent to 256 runes.
func SanitizeUserAgent(raw string) string {
	return sanitizeText(raw, maxUserAgentRunes)
}

func sanitizeText(raw string, maxRunes int) string {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw)
	cleaned = strings.TrimSpace(cleaned)
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(cleaned)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}
	return cleaned
}

// ParseUserAgent extracts coarse browser and OS labels from a User-Agent string.
// Returns ("Other", "Other") when empty or unrecognized.
func ParseUserAgent(ua string) (browser, osName string) {
	s := SanitizeUserAgent(ua)
	if s == "" {
		return "Other", "Other"
	}

	// Browser detection (order matters: Edge & Chrome UAs include "Safari").
	switch {
	case strings.Contains(s, "Edg/") || strings.Contains(s, "EdgA/") || strings.Contains(s, "EdgiOS/") || strings.Contains(s, "Edge/"):
		browser = "Edge"
	case strings.Contains(s, "Firefox/") || strings.Contains(s, "FxiOS/"):
		browser = "Firefox"
	case strings.Contains(s, "Chrome/") || strings.Contains(s, "CriOS/") || strings.Contains(s, "Chromium/"):
		browser = "Chrome"
	case strings.Contains(s, "Safari/"):
		browser = "Safari"
	default:
		browser = "Other"
	}

	// OS detection (order matters: iOS includes "like Mac OS X"; Android includes "Linux").
	switch {
	case strings.Contains(s, "iPhone") || strings.Contains(s, "iPad") || strings.Contains(s, "iPod") || strings.Contains(s, "CPU OS "):
		osName = "iOS"
	case strings.Contains(s, "Android"):
		osName = "Android"
	case strings.Contains(s, "Macintosh") || strings.Contains(s, "Mac OS X") || strings.Contains(s, "macOS"):
		osName = "macOS"
	case strings.Contains(s, "Windows"):
		osName = "Windows"
	case strings.Contains(s, "Linux") || strings.Contains(s, "X11"):
		osName = "Linux"
	default:
		osName = "Other"
	}

	return browser, osName
}
