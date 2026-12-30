package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unsafe"

	"myaaw/internal/ports"
	"myaaw/internal/webuiserver"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Version and Commit are set at build time via -ldflags "-X main.Version=... -X main.Commit=...".
var Version = "dev"
var Commit = ""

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

// runningInMacAppBundle reports whether exePath is launched from inside a
// packaged macOS .app bundle whose Info.plist already provides iconfile.icns.
// Passing Icon to Wails inside a bundle calls [NSApp setApplicationIconImage:]
// at startup, which replaces macOS's native IconServices bundle rendering with
// a raw bitmap and causes a visible Dock icon shape/size jump on launch.
func runningInMacAppBundle(goos, exePath string) bool {
	if goos != "darwin" || exePath == "" {
		return false
	}
	cleaned := filepath.Clean(exePath)
	marker := string(filepath.Separator) + "Contents" + string(filepath.Separator) + "MacOS" + string(filepath.Separator)
	idx := strings.LastIndex(cleaned, marker)
	if idx < 4 || !strings.HasSuffix(cleaned[:idx], ".app") {
		return false
	}
	icnsPath := filepath.Join(cleaned[:idx], "Contents", "Resources", "iconfile.icns")
	_, err := os.Stat(icnsPath)
	return err == nil
}

func desktopAppIcon(goos, exePath string) []byte {
	if goos != "darwin" {
		return appIcon
	}
	if runningInMacAppBundle(goos, exePath) {
		return nil
	}
	return appIconMacOS
}

func main() {
	cleanupStaleUpdateFiles()
	if applyPendingUpdateOnStartup(Version) {
		return
	}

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

	// app and mainWin are populated below before the window opens.
	var app *application.App
	var mainWin atomic.Pointer[application.WebviewWindow]
	var trayToggleItem atomic.Pointer[application.MenuItem]
	var trayMenuRef atomic.Pointer[application.Menu]
	var quitting atomic.Bool
	var forceQuit atomic.Bool
	var quitPromptOpen atomic.Bool
	var pendingAppliedOnQuit atomic.Bool

	syncTrayToggleLabel := func(visible bool) {
		item := trayToggleItem.Load()
		if item == nil {
			return
		}
		if visible {
			item.SetLabel("Hide Myaaw")
		} else {
			item.SetLabel("Open Myaaw")
		}
		if menu := trayMenuRef.Load(); menu != nil {
			menu.Update()
		}
	}

	showMainWindow := func() {
		if w := mainWin.Load(); w != nil {
			w.Show()
			w.UnMinimise()
			w.Focus()
			syncTrayToggleLabel(true)
		}
	}
	hideMainWindow := func() {
		if w := mainWin.Load(); w != nil {
			w.Hide()
			syncTrayToggleLabel(false)
		}
	}

	bridge := newDesktopBridge()
	openDesktopModal := func(eventName string) {
		showMainWindow()
		bridge.Send(eventName)
	}
	updater := newDesktopUpdater(desktopUpdaterOptions{
		Version: Version,
		Commit:  Commit,
		QuitFunc: func() {
			forceQuit.Store(true)
			quitting.Store(true)
			if app != nil {
				app.Quit()
			}
		},
	})

	applyPendingOnce := func() {
		if !forceQuit.Load() && updater.HasPendingRestart() && pendingAppliedOnQuit.CompareAndSwap(false, true) {
			updater.ApplyPendingOnQuit()
		}
	}

	showQuitDuringUpdateWarning := func() {
		if app == nil || !quitPromptOpen.CompareAndSwap(false, true) {
			return
		}
		msg := "A Myaaw update is still downloading in the background. Quitting now will cancel the update."
		if phase := updater.ActivePhase(); phase == "installing" || phase == "upgrading_cli" {
			msg = "Myaaw is currently installing an update. Quitting now may leave the update incomplete."
		}

		dlg := app.Dialog.Warning().
			SetTitle("Update in Progress").
			SetMessage(msg)

		if w := mainWin.Load(); w != nil && w.IsVisible() {
			dlg.AttachToWindow(w)
		}

		keepBtn := dlg.AddButton("Keep Updating").OnClick(func() {
			quitPromptOpen.Store(false)
		})
		dlg.AddButton("Quit Anyway").OnClick(func() {
			quitPromptOpen.Store(false)
			updater.Cancel()
			forceQuit.Store(true)
			quitting.Store(true)
			app.Quit()
		})
		dlg.SetDefaultButton(keepBtn)
		dlg.SetCancelButton(keepBtn)
		dlg.Show()
	}

	requestUserQuit := func() {
		if !forceQuit.Load() && updater.IsBusy() {
			showQuitDuringUpdateWarning()
			return
		}
		applyPendingOnce()
		quitting.Store(true)
		if app != nil {
			app.Quit()
		}
	}
	macChrome := newMacChromeReader(func() unsafe.Pointer {
		if w := mainWin.Load(); w != nil {
			return w.NativeWindow()
		}
		return nil
	})
	handler = withOpenExternal(handler, localOrigin, func(target string) error {
		if app == nil {
			return errors.New("desktop app is not ready")
		}
		return app.Browser.OpenURL(target)
	})
	handler = withMacChrome(handler, localOrigin, macChrome)
	handler = withDesktopBridge(handler, localOrigin, bridge, hideMainWindow)
	handler = withDesktopUpdater(handler, localOrigin, updater)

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
		bridge.Close()
		updater.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}()

	exePath, _ := os.Executable()
	iconBytes := desktopAppIcon(runtime.GOOS, exePath)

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
				showMainWindow()
			},
		},
		ShouldQuit: func() bool {
			if !forceQuit.Load() && updater.IsBusy() {
				showQuitDuringUpdateWarning()
				return false
			}
			applyPendingOnce()
			quitting.Store(true)
			return true
		},
		OnShutdown: func() {
			applyPendingOnce()
			quitting.Store(true)
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	if runtime.GOOS == "darwin" {
		app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(_ *application.ApplicationEvent) {
			showMainWindow()
		})
		app.Event.OnApplicationEvent(events.Mac.ApplicationWillTerminate, func(_ *application.ApplicationEvent) {
			quitting.Store(true)
		})
	}

	// Standard native menus ensure clipboard shortcuts (Cmd/Ctrl+C/V/X/A/Z)
	// work seamlessly inside the WebView across macOS, Windows, and Linux.
	// File -> Close Tab owns Cmd/Ctrl+W so active file/diff tabs close first
	// and the window hides only when no tab or modal handles the event.
	appMenu := app.NewMenu()
	if runtime.GOOS == "darwin" {
		myaawMenu := appMenu.AddSubmenu("Myaaw")
		myaawMenu.Add("About Myaaw").OnClick(func(_ *application.Context) {
			openDesktopModal("open-about")
		})
		myaawMenu.Add("Check for Updates...").OnClick(func(_ *application.Context) {
			openDesktopModal("open-updates")
		})
		myaawMenu.AddSeparator()
		myaawMenu.AddRole(application.Hide)
		myaawMenu.AddRole(application.HideOthers)
		myaawMenu.AddRole(application.UnHide)
		myaawMenu.AddSeparator()
		myaawMenu.Add("Quit Myaaw").
			SetAccelerator("CmdOrCtrl+q").
			OnClick(func(_ *application.Context) {
				requestUserQuit()
			})
	}
	fileMenu := appMenu.AddSubmenu("File")
	fileMenu.Add("Close Tab").
		SetAccelerator("CmdOrCtrl+w").
		OnClick(func(_ *application.Context) {
			if w := mainWin.Load(); w != nil && w.IsVisible() {
				if !bridge.Send("close-tab") {
					hideMainWindow()
				}
			}
		})
	fileMenu.Add("Reopen Closed Tab").
		SetAccelerator("CmdOrCtrl+Shift+t").
		OnClick(func(_ *application.Context) {
			if w := mainWin.Load(); w != nil && w.IsVisible() {
				bridge.Send("reopen-tab")
			}
		})
	appMenu.AddRole(application.EditMenu)
	if runtime.GOOS == "darwin" {
		appMenu.AddRole(application.WindowMenu)
	} else {
		// On Windows/Linux, application.WindowMenu includes CloseWindow (Ctrl+W),
		// which would conflict with File -> Close Tab.
		windowMenu := appMenu.AddSubmenu("Window")
		windowMenu.AddRole(application.Minimise)
		windowMenu.AddRole(application.Zoom)

		helpMenu := appMenu.AddSubmenu("Help")
		helpMenu.Add("Check for Updates...").OnClick(func(_ *application.Context) {
			openDesktopModal("open-updates")
		})
		helpMenu.Add("About Myaaw").OnClick(func(_ *application.Context) {
			openDesktopModal("open-about")
		})
	}
	app.Menu.Set(appMenu)

	// EnableFileDrop stays off: Wails' native file drop lays an overlay over the
	// WebView (macOS) that swallows OS drags and only reports file paths to Go,
	// so the HTML5 drop events the chat composer uploads from never fire.
	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:               "main",
		Title:              "Myaaw",
		Width:              1280,
		Height:             820,
		MinWidth:           900,
		MinHeight:          600,
		URL:                localOrigin + "/login",
		JS:                 desktopBootstrapJS(runtime.GOOS),
		UseApplicationMenu: true,
		EnableFileDrop:     false,
		BackgroundType:     application.BackgroundTypeSolid,
		BackgroundColour:   application.NewRGB(23, 29, 48),
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarHidden,
		},
	})
	mainWin.Store(mainWindow)

	// On macOS, clicking the red close button hides the window instead of
	// destroying it so clicking the Dock icon reopens the live session.
	// On Windows/Linux, closing the window exits the app, so guard active updates.
	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if runtime.GOOS == "darwin" && !quitting.Load() {
			e.Cancel()
			hideMainWindow()
			return
		}
		if runtime.GOOS != "darwin" && !quitting.Load() && !forceQuit.Load() && updater.IsBusy() {
			e.Cancel()
			showQuitDuringUpdateWarning()
		}
	})
	mainWindow.OnWindowEvent(events.Common.WindowShow, func(_ *application.WindowEvent) {
		syncTrayToggleLabel(true)
	})
	mainWindow.OnWindowEvent(events.Common.WindowRestore, func(_ *application.WindowEvent) {
		syncTrayToggleLabel(true)
	})
	mainWindow.OnWindowEvent(events.Common.WindowFocus, func(_ *application.WindowEvent) {
		syncTrayToggleLabel(true)
	})
	mainWindow.OnWindowEvent(events.Common.WindowHide, func(_ *application.WindowEvent) {
		syncTrayToggleLabel(false)
	})
	mainWindow.OnWindowEvent(events.Common.WindowMinimise, func(_ *application.WindowEvent) {
		syncTrayToggleLabel(false)
	})

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("Myaaw")

	trayMenu := app.NewMenu()
	toggleItem := trayMenu.Add("Hide Myaaw").OnClick(func(_ *application.Context) {
		if w := mainWin.Load(); w != nil && w.IsVisible() && !w.IsMinimised() {
			hideMainWindow()
		} else {
			showMainWindow()
		}
	})
	trayToggleItem.Store(toggleItem)
	trayMenuRef.Store(trayMenu)
	trayMenu.Add("Check for Updates...").OnClick(func(_ *application.Context) {
		openDesktopModal("open-updates")
	})
	trayMenu.AddSeparator()
	trayMenu.Add("Quit").OnClick(func(_ *application.Context) {
		requestUserQuit()
	})
	tray.SetMenu(trayMenu)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
