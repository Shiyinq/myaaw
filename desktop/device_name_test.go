package main

import (
	"strings"
	"testing"

	"myaaw/internal/webuiserver"
)

func TestFormatDesktopDeviceName(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"macos mdns suffix", "MacBook-Pro-Andi.local", "MacBook-Pro-Andi"},
		{"uppercase mdns suffix", "STUDIO-MAC.LOCAL", "STUDIO-MAC"},
		{"mixed case with control chars", "  My-Laptop.Local\r\n\t\x00  ", "My-Laptop"},
		{"plain hostname", "workstation-linux", "workstation-linux"},
		{"only mdns suffix", ".local", ""},
		{"empty", "   \r\n  ", ""},
		{"embedded control chars", "bad\x07host\nname.local", "badhostname"},
		{"long hostname strips local before capping", strings.Repeat("a", 64) + ".local", strings.Repeat("a", webuiserver.MaxDeviceNameLength)},
		{"overlong hostname capped at 64 runes", strings.Repeat("b", 80), strings.Repeat("b", webuiserver.MaxDeviceNameLength)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatDesktopDeviceName(tc.in); got != tc.want {
				t.Fatalf("formatDesktopDeviceName(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
