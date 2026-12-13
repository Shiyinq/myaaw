package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"
	"unicode"

	"myaaw/internal/ports"
	"myaaw/internal/webuiserver"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Version is set at build time via -ldflags "-X main.Version=...".
var Version = "dev"

// listenDesktopLoopback binds a deterministic loopback port so the desktop
// WebView keeps a stable origin (preserving HttpOnly refresh cookies and
// localStorage across launches on macOS WKWebView defaultDataStore, Windows
// WebView2 %APPDATA% user data dir, and Linux WebKitGTK persistent storage)
// while serving everything over real same-origin HTTP/TCP (avoiding macOS
// WKURLSchemeHandler POST body drops and opaque `wails://` origins).
func listenDesktopLoopback() (net.Listener, error) {
	for port := ports.DesktopBase; port <= ports.DesktopMax; port++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

func desktopDeviceName() string {
	host, err := os.Hostname()
	if err != nil {
		return ""
	}
	return formatDesktopDeviceName(host)
}

func formatDesktopDeviceName(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	name := strings.TrimSpace(b.String())
	const mdnsSuffix = ".local"
	if len(name) >= len(mdnsSuffix) && strings.EqualFold(name[len(name)-len(mdnsSuffix):], mdnsSuffix) {
		name = name[:len(name)-len(mdnsSuffix)]
	}
	return webuiserver.SanitizeDeviceName(name)
}

func main() {
	ln, err := listenDesktopLoopback()
	if err != nil {
		log.Fatalf("failed to bind local desktop server: %v", err)
	}
	localOrigin := "http://" + ln.Addr().String()

	handler := webuiserver.NewHandler(webuiserver.Options{
		Assets:                   webAssetsFS(),
		Desktop:                  true,
		DeviceName:               desktopDeviceName(),
		EnableDynamicRemoteProxy: true,
		WebUIVersion:             Version,
	})

	// app is assigned below; the open-external route only runs once the window
	// (and therefore the app) exists.
	var app *application.App
	handler = withOpenExternal(handler, localOrigin, func(target string) error {
		if app == nil {
			return errors.New("desktop app is not ready")
		}
		return app.Browser.OpenURL(target)
	})

	httpServer := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("desktop local server error: %v", err)
		}
	}()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}()

	var mainWindow *application.WebviewWindow

	iconBytes := appIcon
	if runtime.GOOS == "darwin" {
		iconBytes = appIconMacOS
	}

	app = application.New(application.Options{
		Name:        "Myaaw",
		Description: "Myaaw Desktop",
		Icon:        iconBytes,
		Assets: application.AssetOptions{
			Handler: handler,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.myaaw.desktop",
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				if mainWindow != nil {
					mainWindow.Show()
					mainWindow.UnMinimise()
					mainWindow.Focus()
				}
			},
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	// Standard native menus ensure clipboard shortcuts (Cmd/Ctrl+C/V/X/A/Z)
	// work seamlessly inside the WebView across macOS, Windows, and Linux.
	appMenu := app.NewMenu()
	if runtime.GOOS == "darwin" {
		appMenu.AddRole(application.AppMenu)
	}
	appMenu.AddRole(application.EditMenu)
	appMenu.AddRole(application.WindowMenu)
	app.Menu.Set(appMenu)

	// EnableFileDrop stays off: Wails' native file drop lays an overlay over the
	// WebView (macOS) that swallows OS drags and only reports file paths to Go,
	// so the HTML5 drop events the chat composer uploads from never fire.
	mainWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "Myaaw",
		Width:            1280,
		Height:           820,
		MinWidth:         900,
		MinHeight:        600,
		URL:              localOrigin + "/login",
		JS:               fmt.Sprintf("window.__MYAAW_DESKTOP__ = true; window.__MYAAW_PLATFORM__ = %q;", runtime.GOOS),
		EnableFileDrop:   false,
		BackgroundType:   application.BackgroundTypeSolid,
		BackgroundColour: application.NewRGB(23, 29, 48),
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHidden,
			InvisibleTitleBarHeight: 32,
		},
	})

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("Myaaw")

	trayMenu := app.NewMenu()
	trayMenu.Add("Open Myaaw").OnClick(func(_ *application.Context) {
		mainWindow.Show()
		mainWindow.UnMinimise()
		mainWindow.Focus()
	})
	trayMenu.Add("Hide Window").OnClick(func(_ *application.Context) {
		mainWindow.Hide()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("Quit").OnClick(func(_ *application.Context) {
		app.Quit()
	})
	tray.SetMenu(trayMenu)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
