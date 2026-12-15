package service

import (
	"strings"
	"testing"
)

func TestTrustedProxiesResolveClientIP(t *testing.T) {
	tp := ParseTrustedProxies("")

	tests := []struct {
		name   string
		remote string
		xff    string
		realIP string
		want   string
	}{
		{
			name:   "full local loopback",
			remote: "127.0.0.1:54321",
			want:   "127.0.0.1",
		},
		{
			name:   "nginx X-Real-IP from localhost",
			remote: "127.0.0.1:1234",
			realIP: "100.64.1.23",
			want:   "100.64.1.23",
		},
		{
			name:   "ngrok XFF from localhost",
			remote: "127.0.0.1:1234",
			xff:    "203.0.113.5",
			want:   "203.0.113.5",
		},
		{
			name:   "right-to-left skips trusted proxies and ignores left spoof",
			remote: "127.0.0.1:1234",
			xff:    "1.2.3.4, 203.0.113.9, 127.0.0.1",
			want:   "203.0.113.9",
		},
		{
			name:   "direct Tailscale connection without proxy ignores spoofed headers",
			remote: "100.64.1.23:5555",
			xff:    "198.51.100.1",
			realIP: "198.51.100.2",
			want:   "100.64.1.23",
		},
		{
			name:   "untrusted remote sending spoofed XFF",
			remote: "198.51.100.7:4444",
			xff:    "127.0.0.1, 10.0.0.1",
			realIP: "127.0.0.1",
			want:   "198.51.100.7",
		},
		{
			name:   "IPv6 loopback trusted with IPv6 client XFF",
			remote: "[::1]:9999",
			xff:    "2001:db8::42, ::1",
			want:   "2001:db8::42",
		},
		{
			name:   "malformed right XFF entry falls back safely",
			remote: "127.0.0.1:9999",
			xff:    "203.0.113.5, not-an-ip",
			realIP: "198.51.100.9",
			want:   "198.51.100.9",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tp.ResolveClientIP(tc.remote, tc.xff, tc.realIP)
			if got != tc.want {
				t.Fatalf("ResolveClientIP(%q, %q, %q) = %q, want %q", tc.remote, tc.xff, tc.realIP, got, tc.want)
			}
		})
	}
}

func TestTrustedProxiesCustomCIDRAndHTTPS(t *testing.T) {
	tp := ParseTrustedProxies("127.0.0.1/32, 172.17.0.0/16")

	if got := tp.ResolveClientIP("172.17.0.2:8080", "198.51.100.55, 172.17.0.1", ""); got != "198.51.100.55" {
		t.Fatalf("docker bridge XFF = %q, want 198.51.100.55", got)
	}

	// X-Forwarded-Proto trusted only from trusted proxies, using the rightmost proxy-appended value.
	if !tp.IsHTTPS("127.0.0.1:1234", "http", "https", false) {
		t.Fatal("expected HTTPS from trusted proxy X-Forwarded-Proto")
	}
	if !tp.IsHTTPS("172.17.0.5:1234", "http", "http, https", false) {
		t.Fatal("expected HTTPS when rightmost X-Forwarded-Proto is https")
	}
	if tp.IsHTTPS("172.17.0.5:1234", "http", "https, http", false) {
		t.Fatal("spoofed leftmost https must be ignored when proxy appended http")
	}
	if tp.IsHTTPS("203.0.113.10:1234", "http", "https", false) {
		t.Fatal("untrusted remote must not spoof X-Forwarded-Proto=https")
	}
	if !tp.IsHTTPS("203.0.113.10:1234", "https", "", true) {
		t.Fatal("direct TLS connection must be treated as HTTPS")
	}
}

func TestDisplayIP(t *testing.T) {
	for _, local := range []string{"127.0.0.1", "127.0.1.1", "::1", "::ffff:127.0.0.1"} {
		disp, isLocal := DisplayIP(local)
		if disp != "Lokal" || !isLocal {
			t.Fatalf("DisplayIP(%q) = (%q, %v), want (Lokal, true)", local, disp, isLocal)
		}
	}
	disp, isLocal := DisplayIP("100.64.1.23")
	if disp != "100.64.1.23" || isLocal {
		t.Fatalf("DisplayIP(100.64.1.23) = (%q, %v), want (100.64.1.23, false)", disp, isLocal)
	}
}

func TestParseUserAgent(t *testing.T) {
	tests := []struct {
		ua          string
		wantBrowser string
		wantOS      string
	}{
		{"", "Other", "Other"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "Chrome", "macOS"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0", "Edge", "Windows"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1", "Safari", "iOS"},
		{"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36", "Chrome", "Android"},
		{"Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:132.0) Gecko/20100101 Firefox/132.0", "Firefox", "Linux"},
		{"curl/8.7.1", "Other", "Other"},
	}
	for _, tc := range tests {
		b, osName := ParseUserAgent(tc.ua)
		if b != tc.wantBrowser || osName != tc.wantOS {
			t.Fatalf("ParseUserAgent(%q) = (%q, %q), want (%q, %q)", tc.ua, b, osName, tc.wantBrowser, tc.wantOS)
		}
	}
}

func TestSanitizeDeviceNameAndUA(t *testing.T) {
	got := SanitizeDeviceName("  MacBook\x00-\nPro\tAndi\x7f  ")
	if got != "MacBook-ProAndi" {
		t.Fatalf("SanitizeDeviceName = %q, want %q", got, "MacBook-ProAndi")
	}

	longName := strings.Repeat("a", 100)
	if truncated := SanitizeDeviceName(longName); len(truncated) != maxDeviceNameRunes {
		t.Fatalf("len(SanitizeDeviceName(100)) = %d, want %d", len(truncated), maxDeviceNameRunes)
	}

	longUA := strings.Repeat("x", 400)
	if truncated := SanitizeUserAgent(longUA); len(truncated) != maxUserAgentRunes {
		t.Fatalf("len(SanitizeUserAgent(400)) = %d, want %d", len(truncated), maxUserAgentRunes)
	}
}
