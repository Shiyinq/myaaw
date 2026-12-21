package main

import (
	"embed"
	"io/fs"
)

//go:embed all:assets
var embeddedAssets embed.FS

//go:embed build/appicon.png
var appIcon []byte

//go:embed build/appicon-macos.png
var appIconMacOS []byte

//go:embed tray_icon.png
var trayIcon []byte

//go:embed tray_icon_macos.png
var trayIconMacOS []byte

func webAssetsFS() fs.FS {
	sub, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		return embeddedAssets
	}
	return sub
}
