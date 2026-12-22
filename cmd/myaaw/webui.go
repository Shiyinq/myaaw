package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"myaaw/internal/agentdir"
	"myaaw/internal/cli/theme"
	"myaaw/internal/daemon"
	"myaaw/internal/ports"
	"myaaw/internal/webuiserver"

	"github.com/go-resty/resty/v2"
	"github.com/spf13/cobra"
)

const (
	webuiDaemonName  = "myaaw-webui"
	webuiAssetPrefix = "myaaw-webui-"
	webuiAssetSuffix = ".tar.gz"
)

var (
	webuiDefaultPort   = ports.WebUIStr
	webuiDefaultAPIURL = ports.ControlPlaneURL
)

// minNodeMajor is the oldest Node.js the dashboard bundle supports. The bundle
// is server-rendered, so the runtime has to be a version it was verified
// against; Node 20 is end-of-life and has no global `navigator`.
const minNodeMajor = 22

// findNode locates node in PATH and rejects versions older than minNodeMajor.
func findNode() (string, error) {
	path, err := exec.LookPath("node")
	if err != nil {
		return "", fmt.Errorf("node was not found in PATH (%s); Node.js %d+ is required, install it or start the daemon from a shell that has it", os.Getenv("PATH"), minNodeMajor)
	}
	return checkNode(path)
}

// checkNode verifies that path is a usable Node.js binary of a supported version.
func checkNode(path string) (string, error) {
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("could not read the Node.js version from %q: %w", path, err)
	}
	major, ok := parseNodeMajor(string(out))
	if !ok {
		// An unexpected format is not a reason to block an otherwise working install.
		return path, nil
	}
	if major < minNodeMajor {
		return "", fmt.Errorf("Node.js %d+ is required, found %s", minNodeMajor, strings.TrimSpace(string(out)))
	}
	return path, nil
}

// nodeForConfig prefers the binary pinned when the daemon was registered.
// launchd and systemd start the daemon without the shell PATH, so a node
// installed by nvm or asdf is invisible to `webui run` unless its absolute
// path is saved. The PATH lookup remains the fallback for a direct
// `webui run` and for a pinned binary that a Node upgrade removed.
func nodeForConfig(cfg webUIConfig) (string, error) {
	if pinned := strings.TrimSpace(cfg.NodePath); pinned != "" {
		if node, err := checkNode(pinned); err == nil {
			return node, nil
		}
	}
	return findNode()
}

// parseNodeMajor reads the major version from `node --version` output (`v22.14.0`).
func parseNodeMajor(out string) (int, bool) {
	v := strings.TrimPrefix(strings.TrimSpace(out), "v")
	dot := strings.IndexByte(v, '.')
	if dot <= 0 {
		return 0, false
	}
	major, err := strconv.Atoi(v[:dot])
	if err != nil {
		return 0, false
	}
	return major, true
}

// webUIConfig is stored in ~/.myaaw/webui/config.json. It holds the settings the
// daemon starts with; the browser keeps the user's last choice in localStorage.
type webUIConfig struct {
	Port    string `json:"port"`
	APIURL  string `json:"api_url"`
	Version string `json:"version"`
	// NodePath pins the Node.js binary resolved when the daemon was started.
	// Service managers do not inherit the shell PATH, so an nvm or asdf node is
	// otherwise unreachable from `webui run`.
	NodePath string `json:"node_path,omitempty"`
	// Public disables /setup and the host hints on the login page, for a
	// dashboard served to other people through a tunnel.
	Public bool `json:"public"`
}

var (
	webuiVersion        string
	webuiRollbackTarget string
	webuiPort           string
	webuiAPIURL         string
	webuiDir            string
	webuiPurge          bool
	webuiPublic         bool
)

var webuiCmd = &cobra.Command{
	Use:   "webui",
	Short: "Manage the Myaaw dashboard (WebUI)",
	Long:  "Install, run, and manage the optional Myaaw dashboard separately from the binary.",
}

var webuiInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Download and install the WebUI bundle",
	Run: func(cmd *cobra.Command, args []string) {
		if _, err := installWebUI(webuiVersion, true); err != nil {
			log.Fatalf("%s: %v", theme.RenderError("Install failed"), err)
		}
	},
}

var webuiRunCmd = &cobra.Command{
	Use:   "run",
	Short: "Run the WebUI in the foreground",
	Run: func(cmd *cobra.Command, args []string) {
		if err := runWebUI(); err != nil {
			log.Fatalf("%s: %v", theme.RenderError("WebUI failed"), err)
		}
	},
}

var webuiStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the WebUI as a background daemon",
	Run: func(cmd *cobra.Command, args []string) {
		cfg := effectiveWebUIConfig()
		if err := startWebUI(cfg); err != nil {
			log.Fatalf("%s: %v", theme.RenderError("Failed to start WebUI"), err)
		}
	},
}

var webuiStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the WebUI daemon",
	Run: func(cmd *cobra.Command, args []string) {
		dm, err := daemon.NewGlobalManager(webuiDaemonName)
		if err != nil {
			log.Fatalf("Error: %v", err)
		}
		if err := dm.Stop(); err != nil {
			log.Fatalf("Failed to stop WebUI: %v", err)
		}
	},
}

var webuiRestartCmd = &cobra.Command{
	Use:   "restart",
	Short: "Restart the WebUI daemon",
	Run: func(cmd *cobra.Command, args []string) {
		cfg := effectiveWebUIConfig()
		if err := restartWebUI(cfg); err != nil {
			log.Fatalf("Failed to restart WebUI: %v", err)
		}
	},
}

var webuiStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check WebUI daemon status",
	Run: func(cmd *cobra.Command, args []string) {
		cfg := effectiveWebUIConfig()
		dm, err := daemon.NewGlobalManager(webuiDaemonName)
		if err != nil {
			log.Fatalf("Error: %v", err)
		}
		pid, running, err := dm.Status()
		if err != nil {
			log.Fatalf("Error checking status: %v", err)
		}
		if running {
			fmt.Printf("%s (PID: %d)\n", theme.RenderSuccess("WebUI is running"), pid)
			fmt.Printf("   http://127.0.0.1:%s\n", cfg.Port)
			if cfg.Public {
				fmt.Println(theme.RenderMuted("   public hosting: /setup is disabled"))
			}
		} else {
			fmt.Println(theme.RenderError("WebUI is stopped"))
		}
	},
}

var webuiVersionJSON bool

var webuiVersionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show the installed WebUI bundle version and its config",
	Run: func(cmd *cobra.Command, args []string) {
		cfg, err := loadWebUIConfig()
		if err != nil {
			log.Fatalf("Error: %v", err)
		}
		current, err := webUICurrentDir()
		if err != nil {
			log.Fatalf("Error: %v", err)
		}
		staticDir, isStatic := resolveStaticBundleDir(current)
		legacyEntry := filepath.Join(current, "build", "index.js")
		_, legacyErr := os.Stat(legacyEntry)
		if !isStatic && legacyErr != nil {
			fmt.Println(theme.RenderError("WebUI is not installed"))
			fmt.Println(theme.RenderMuted("   run 'myaaw webui install' first"))
			return
		}
		installPath := current
		configPath, _ := webUIConfigPath()

		if webuiVersionJSON {
			// Marshal the stored config itself, so a field added later shows up
			// without touching this command.
			out := struct {
				Version     string      `json:"version"`
				InstallPath string      `json:"install_path"`
				ConfigPath  string      `json:"config_path"`
				Config      webUIConfig `json:"config"`
			}{webuiBundleVersion(cfg), installPath, configPath, cfg}
			data, err := json.MarshalIndent(out, "", "  ")
			if err != nil {
				log.Fatalf("Error: %v", err)
			}
			fmt.Println(string(data))
			return
		}

		fmt.Printf("%s %s\n", theme.RenderSecondary("WebUI bundle:"), webuiBundleVersion(cfg))
		fmt.Printf("%s %s\n", theme.RenderSecondary("Install path:"), installPath)
		fmt.Printf("%s %s\n", theme.RenderSecondary("Config:"), configPath)
		fmt.Printf("%s %s\n", theme.RenderSecondary("Port:"), cfg.Port)
		fmt.Printf("%s %s\n", theme.RenderSecondary("API URL:"), cfg.APIURL)
		if isStatic {
			fmt.Printf("%s Go static PWA (%s)\n", theme.RenderSecondary("Runtime:"), staticDir)
		} else {
			node := cfg.NodePath
			if node == "" {
				node = "(not pinned, resolved from PATH)"
			}
			fmt.Printf("%s %s\n", theme.RenderSecondary("Node.js:"), node)
		}
		fmt.Printf("%s %t\n", theme.RenderSecondary("Public:"), cfg.Public)
	},
}

var webuiUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update the WebUI bundle to the latest release",
	Run: func(cmd *cobra.Command, args []string) {
		cfg := effectiveWebUIConfig()
		running := isWebUIRunning()
		changed, err := installWebUI(webuiVersion, false)
		if err != nil {
			log.Fatalf("%s: %v", theme.RenderError("Update failed"), err)
		}
		if !changed {
			return
		}
		if running {
			if err := restartWebUI(cfg); err != nil {
				log.Fatalf("WebUI updated but restart failed: %v", err)
			}
		}
	},
}

var webuiRollbackCmd = &cobra.Command{
	Use:   "rollback",
	Short: "Restore a previously installed WebUI bundle",
	Run: func(cmd *cobra.Command, args []string) {
		if err := rollbackWebUI(webuiRollbackTarget); err != nil {
			log.Fatalf("%s: %v", theme.RenderError("Rollback failed"), err)
		}
	},
}

var webuiUninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Stop and remove the WebUI bundle",
	Run: func(cmd *cobra.Command, args []string) {
		if dm, err := daemon.NewGlobalManager(webuiDaemonName); err == nil {
			_ = dm.Stop()
		}

		root, err := webUIRoot()
		if err != nil {
			log.Fatalf("Error: %v", err)
		}

		if webuiPurge {
			dbPath, pathErr := agentdir.ControlPlaneDBPath()
			if pathErr != nil {
				log.Fatalf("Could not resolve control-plane database path: %v", pathErr)
			}
			prompt := fmt.Sprintf(
				"WARNING: Also delete the control-plane database (%s)? This permanently deletes login credentials, UI settings, and all multi-agent group chats.",
				dbPath,
			)
			if askYesNo(prompt, false) {
				for _, target := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
					if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
						log.Fatalf("Could not remove %s: %v", target, err)
					}
				}
				fmt.Println(theme.RenderMuted("Removed " + dbPath))
			}
		}

		if err := os.RemoveAll(root); err != nil {
			log.Fatalf("Could not remove %s: %v", root, err)
		}
		fmt.Println(theme.RenderSuccess("WebUI removed from " + root))
	},
}

var webuiOpenCmd = &cobra.Command{
	Use:   "open",
	Short: "Open the dashboard in your browser",
	Run: func(cmd *cobra.Command, args []string) {
		cfg := effectiveWebUIConfig()
		if !isWebUIRunning() {
			if err := startWebUI(cfg); err != nil {
				log.Fatalf("Failed to start WebUI: %v", err)
			}
		}
		url := fmt.Sprintf("http://127.0.0.1:%s", cfg.Port)
		fmt.Printf("%s %s\n", theme.RenderSecondary("Opening"), url)
		if err := openBrowser(url); err != nil {
			log.Fatalf("Could not open a browser: %v", err)
		}
	},
}

func init() {
	webuiCmd.PersistentFlags().StringVar(&webuiPort, "port", "", "port to listen on (default "+webuiDefaultPort+")")
	webuiCmd.PersistentFlags().StringVar(&webuiAPIURL, "api-url", "", "control-plane URL (default "+webuiDefaultAPIURL+")")
	webuiCmd.PersistentFlags().BoolVar(&webuiPublic, "public", false, "public hosting: disable /setup and hide host hints")
	webuiRunCmd.Flags().StringVar(&webuiDir, "dir", "", "serve static WebUI assets from a local directory instead of ~/.myaaw/webui/current")
	webuiInstallCmd.Flags().StringVar(&webuiVersion, "version", "", "install a specific release tag (default: latest)")
	webuiUpdateCmd.Flags().StringVar(&webuiVersion, "version", "", "update to a specific release tag (default: latest)")
	webuiRollbackCmd.Flags().StringVar(&webuiRollbackTarget, "version", "", "release tag to restore (default: list available versions)")
	webuiUninstallCmd.Flags().BoolVar(&webuiPurge, "purge", false, "also delete control-plane database (login credentials, UI settings, and group chats)")

	webuiVersionCmd.Flags().BoolVar(&webuiVersionJSON, "json", false, "print the config as JSON")

	webuiCmd.AddCommand(webuiInstallCmd)
	webuiCmd.AddCommand(webuiRunCmd)
	webuiCmd.AddCommand(webuiStartCmd)
	webuiCmd.AddCommand(webuiStopCmd)
	webuiCmd.AddCommand(webuiRestartCmd)
	webuiCmd.AddCommand(webuiStatusCmd)
	webuiCmd.AddCommand(webuiVersionCmd)
	webuiCmd.AddCommand(webuiUpdateCmd)
	webuiCmd.AddCommand(webuiRollbackCmd)
	webuiCmd.AddCommand(webuiUninstallCmd)
	webuiCmd.AddCommand(webuiOpenCmd)

	rootCmd.AddCommand(webuiCmd)
}

func webUIRoot() (string, error) {
	root, err := agentdir.MyaawRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "webui"), nil
}

func webUICurrentDir() (string, error) {
	root, err := webUIRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "current"), nil
}

func webUIConfigPath() (string, error) {
	root, err := webUIRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "config.json"), nil
}

func webuiEntryPath() (string, error) {
	current, err := webUICurrentDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(current, "build", "index.js"), nil
}

// resolveStaticBundleDir checks whether baseDir contains a static SPA bundle
// (either `<baseDir>/build/index.html` or `<baseDir>/index.html`) and returns
// the directory holding `index.html`.
func resolveStaticBundleDir(baseDir string) (string, bool) {
	candidates := []string{
		filepath.Join(baseDir, "build"),
		baseDir,
	}
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && !info.IsDir() {
			return dir, true
		}
	}
	return "", false
}

func loadWebUIConfig() (webUIConfig, error) {
	cfg := webUIConfig{Port: webuiDefaultPort, APIURL: webuiDefaultAPIURL}

	path, err := webUIConfigPath()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	if cfg.Port == "" {
		cfg.Port = webuiDefaultPort
	}
	if cfg.APIURL == "" {
		cfg.APIURL = webuiDefaultAPIURL
	}
	return cfg, nil
}

func effectiveWebUIConfig() webUIConfig {
	cfg, _ := loadWebUIConfig()
	if envAPI := strings.TrimSpace(os.Getenv("MYAAW_API_BASE_URL")); envAPI != "" {
		cfg.APIURL = envAPI
	}
	if envPub := strings.TrimSpace(strings.ToLower(os.Getenv("MYAAW_WEBUI_PUBLIC"))); envPub != "" {
		cfg.Public = envPub == "1" || envPub == "true" || envPub == "yes"
	}
	if webuiPort != "" {
		cfg.Port = webuiPort
	}
	if webuiAPIURL != "" {
		cfg.APIURL = webuiAPIURL
	}
	// Only override the saved value when the flag was actually passed, so
	// `--public=false` can turn the mode off again.
	if webuiCmd.PersistentFlags().Changed("public") {
		cfg.Public = webuiPublic
	}
	return cfg
}

func saveWebUIConfig(cfg webUIConfig) error {
	path, err := webUIConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func isWebUIRunning() bool {
	dm, err := daemon.NewGlobalManager(webuiDaemonName)
	if err != nil {
		return false
	}
	_, running, _ := dm.Status()
	return running
}

// isWebUIInstalled reports whether a bundle is present, so `myaaw start` can
// skip the dashboard on machines that never installed it.
func isWebUIInstalled() bool {
	current, err := webUICurrentDir()
	if err != nil {
		return false
	}
	if _, ok := resolveStaticBundleDir(current); ok {
		return true
	}
	_, err = os.Stat(filepath.Join(current, "build", "index.js"))
	return err == nil
}

func stopWebUIDaemon() error {
	dm, err := daemon.NewGlobalManager(webuiDaemonName)
	if err != nil {
		return err
	}
	return dm.Stop()
}

func webUIDaemonStatus() (int, bool, error) {
	dm, err := daemon.NewGlobalManager(webuiDaemonName)
	if err != nil {
		return 0, false, err
	}
	return dm.Status()
}

func startWebUI(cfg webUIConfig) error {
	current, err := webUICurrentDir()
	if err != nil {
		return err
	}
	_, isStatic := resolveStaticBundleDir(current)
	legacyEntry := filepath.Join(current, "build", "index.js")
	_, legacyErr := os.Stat(legacyEntry)
	if !isStatic && legacyErr != nil {
		return fmt.Errorf("WebUI is not installed; run 'myaaw webui install' first")
	}

	var node string
	if !isStatic {
		node, err = findNode()
		if err != nil {
			return err
		}
	}

	dm, err := daemon.NewGlobalManager(webuiDaemonName)
	if err != nil {
		return err
	}

	// Merge into the config on disk instead of overwriting it: `webui update`
	// records the new bundle version before restarting, and the copy captured
	// before that install would revert it. Version also names the rollback
	// backup, so a stale value corrupts the version history. The merge pins the
	// Node.js binary resolved above as well, because the service manager starts
	// the daemon with a minimal PATH where an nvm or asdf node is unreachable.
	stored, err := loadWebUIConfig()
	if err != nil {
		stored = cfg
	}
	cfg = startWebUIConfig(stored, cfg, node)
	if err := saveWebUIConfig(cfg); err != nil {
		return fmt.Errorf("could not save the WebUI config: %w", err)
	}

	args := []string{"webui", "run", "--port", cfg.Port, "--api-url", cfg.APIURL}
	if err := dm.Start(args); err != nil {
		return err
	}

	// Registering the service succeeds even when the child exits immediately
	// (KeepAlive then retries every few seconds), so wait for a live process
	// before reporting success.
	if !waitWebUIRunning(3 * time.Second) {
		return fmt.Errorf("WebUI exited right after starting; check %s", dm.LogFile)
	}

	fmt.Printf("%s http://127.0.0.1:%s\n", theme.RenderSuccess("WebUI started"), cfg.Port)
	return nil
}

// waitWebUIRunning polls the daemon until it reports a live process.
func waitWebUIRunning(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if isWebUIRunning() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// webuiBundleVersion reports the installed bundle tag, or "unknown" for a
// config written before the version was tracked.
func webuiBundleVersion(cfg webUIConfig) string {
	if v := strings.TrimSpace(cfg.Version); v != "" {
		return v
	}
	return "unknown"
}

// startWebUIConfig overlays the values `webui start` owns onto the config read
// from disk, keeping fields written by another command such as the bundle
// version recorded by `webui update`.
func startWebUIConfig(stored, desired webUIConfig, nodePath string) webUIConfig {
	stored.Port = desired.Port
	stored.APIURL = desired.APIURL
	stored.Public = desired.Public
	stored.NodePath = nodePath
	return stored
}

func restartWebUI(cfg webUIConfig) error {
	dm, err := daemon.NewGlobalManager(webuiDaemonName)
	if err != nil {
		return err
	}
	if _, running, _ := dm.Status(); running {
		fmt.Println(theme.RenderSecondary("Stopping WebUI..."))
		_ = dm.Stop()
		time.Sleep(1 * time.Second)
	}
	fmt.Println(theme.RenderPrimary("Starting WebUI..."))
	return startWebUI(cfg)
}

func runWebUI() error {
	cfg := effectiveWebUIConfig()

	if dir := strings.TrimSpace(webuiDir); dir != "" {
		staticDir, ok := resolveStaticBundleDir(dir)
		if !ok {
			return fmt.Errorf("directory %q does not contain index.html", dir)
		}
		return serveStaticWebUI(staticDir, cfg)
	}

	current, err := webUICurrentDir()
	if err != nil {
		return err
	}
	if staticDir, ok := resolveStaticBundleDir(current); ok {
		return serveStaticWebUI(staticDir, cfg)
	}

	entry := filepath.Join(current, "build", "index.js")
	if _, err := os.Stat(entry); err != nil {
		return fmt.Errorf("WebUI is not installed; run 'myaaw webui install' first")
	}

	node, err := nodeForConfig(cfg)
	if err != nil {
		return err
	}

	// Legacy Node.js bundle fallback for installations created before static PWA migration.
	env := append(os.Environ(),
		"PORT="+cfg.Port,
		"HOST=127.0.0.1",
		"MYAAW_API_BASE_URL="+cfg.APIURL,
	)
	if cfg.Public {
		env = append(env, "MYAAW_WEBUI_PUBLIC=1")
	}

	if err := os.Chdir(filepath.Dir(filepath.Dir(entry))); err != nil {
		return err
	}
	return launchNode(node, entry, env)
}

func serveStaticWebUI(staticDir string, cfg webUIConfig) error {
	pub := cfg.Public
	handler := webuiserver.NewHandler(webuiserver.Options{
		Assets:       os.DirFS(staticDir),
		APIBaseURL:   cfg.APIURL,
		PublicMode:   &pub,
		WebUIVersion: strings.TrimSpace(cfg.Version),
	})

	host := strings.TrimSpace(os.Getenv("HOST"))
	if host == "" {
		host = "127.0.0.1"
	}
	addr := net.JoinHostPort(host, cfg.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		fmt.Printf("%s http://%s\n", theme.RenderSuccess("WebUI listening on"), addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case err := <-errCh:
		return err
	case <-sigCh:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(ctx)
	}
}

// installWebUI downloads and installs the bundle for version. With force it
// always downloads; without it, an install that already matches the release is
// reported and skipped, returning changed=false so callers do not restart the
// daemon for nothing.
func installWebUI(version string, force bool) (changed bool, err error) {
	root, err := webUIRoot()
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return false, err
	}

	rel, err := webuiRelease(version)
	if err != nil {
		return false, err
	}
	if current, installed := installedWebUIVersion(); webUIUpToDate(current, rel.Tag, installed, force) {
		fmt.Printf("%s (Version: %s)\n", theme.RenderSuccess("WebUI is already up to date"), rel.Tag)
		return false, nil
	}
	fmt.Printf("%s %s\n", theme.RenderSecondary("Downloading WebUI"), rel.Tag)

	tmpFile, err := os.CreateTemp(root, "webui-*.tar.gz")
	if err != nil {
		return false, err
	}
	tmpName := tmpFile.Name()
	_ = tmpFile.Close()
	defer os.Remove(tmpName)

	if err := downloadFile(rel.DownloadURL, tmpName); err != nil {
		return false, err
	}
	if err := verifyBundleChecksum(tmpName, rel); err != nil {
		return false, err
	}

	extractDir, err := os.MkdirTemp(root, "current-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(extractDir)

	if err := extractTarGz(tmpName, extractDir); err != nil {
		return false, err
	}
	_, isStatic := resolveStaticBundleDir(extractDir)
	_, legacyErr := os.Stat(filepath.Join(extractDir, "build", "index.js"))
	if !isStatic && legacyErr != nil {
		return false, fmt.Errorf("downloaded bundle is missing build/index.html (or legacy build/index.js)")
	}
	if !isStatic {
		if _, err := findNode(); err != nil {
			return false, err
		}
	}

	current := filepath.Join(root, "current")
	oldCfg, _ := loadWebUIConfig()
	backup, err := backupCurrentBundle(current, oldCfg.Version)
	if err != nil {
		return false, err
	}
	if err := os.Rename(extractDir, current); err != nil {
		_ = restoreBundle(current, backup)
		return false, err
	}

	cfg := effectiveWebUIConfig()
	cfg.Version = rel.Tag
	if err := saveWebUIConfig(cfg); err != nil {
		return false, err
	}
	pruneVersionBackups()

	fmt.Printf("%s %s\n", theme.RenderSuccess("WebUI installed"), rel.Tag)
	fmt.Printf("   %s\n", current)
	return true, nil
}

// installedWebUIVersion reports the tag recorded for the bundle on disk. The
// second value is false when no bundle is installed, so a stale config cannot
// make an update look unnecessary.
func installedWebUIVersion() (string, bool) {
	if !isWebUIInstalled() {
		return "", false
	}
	cfg, err := loadWebUIConfig()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(cfg.Version), true
}

// webUIUpToDate reports whether an update should skip the download.
func webUIUpToDate(current, tag string, installed, force bool) bool {
	if force || !installed || current == "" {
		return false
	}
	return strings.EqualFold(current, strings.TrimSpace(tag))
}

type webuiReleaseInfo struct {
	Tag         string
	AssetName   string
	DownloadURL string
	ChecksumURL string
}

// webuiRelease resolves the WebUI bundle asset for a release. The bundle is
// platform-independent (pure JS), so there is exactly one asset per release.
func webuiRelease(version string) (webuiReleaseInfo, error) {
	api := githubAPI
	if v := strings.TrimSpace(version); v != "" && v != "latest" {
		api = "https://api.github.com/repos/Shiyinq/myaaw/releases/tags/" + v
	}

	client := resty.New()
	var result struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}

	resp, err := client.R().SetResult(&result).Get(api)
	if err != nil {
		return webuiReleaseInfo{}, err
	}
	if resp.StatusCode() != http.StatusOK {
		if resp.StatusCode() == http.StatusNotFound {
			return webuiReleaseInfo{}, fmt.Errorf("no release found at %s", api)
		}
		return webuiReleaseInfo{}, fmt.Errorf("GitHub API returned status %d", resp.StatusCode())
	}

	info := webuiReleaseInfo{Tag: result.TagName}
	for _, asset := range result.Assets {
		switch {
		case matchWebUIAssetName(asset.Name):
			info.AssetName = asset.Name
			info.DownloadURL = asset.BrowserDownloadURL
		case asset.Name == "SHA256SUMS":
			info.ChecksumURL = asset.BrowserDownloadURL
		}
	}
	if info.DownloadURL == "" {
		return webuiReleaseInfo{}, fmt.Errorf("no WebUI bundle found in release %s (expected Myaaw-webui-*%s)", result.TagName, webuiAssetSuffix)
	}
	return info, nil
}

// matchWebUIAssetName matches both capitalized ("Myaaw-webui-<tag>.tar.gz")
// and legacy lowercase ("myaaw-webui-<tag>.tar.gz") release archives.
func matchWebUIAssetName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, webuiAssetPrefix) && strings.HasSuffix(lower, webuiAssetSuffix)
}

func verifyBundleChecksum(filePath string, rel webuiReleaseInfo) error {
	if rel.ChecksumURL == "" {
		return nil
	}
	expected, err := fetchChecksum(rel.ChecksumURL, rel.AssetName)
	if err != nil {
		return err
	}

	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return err
	}
	actual := hex.EncodeToString(sum.Sum(nil))
	if !strings.EqualFold(actual, expected) {
		return fmt.Errorf("checksum mismatch for %s", rel.AssetName)
	}
	return nil
}

func fetchChecksum(url, assetName string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksum download failed with status %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == assetName {
			return fields[0], nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("SHA256SUMS does not list %s", assetName)
}

func webUIVersionsDir() (string, error) {
	root, err := webUIRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "versions"), nil
}

func sanitizeVersion(version string) string {
	v := strings.TrimSpace(version)
	v = strings.ReplaceAll(v, "/", "_")
	v = strings.ReplaceAll(v, "\\", "_")
	if v == "" || v == "." || v == ".." {
		return ""
	}
	return v
}

// backupCurrentBundle moves the installed bundle into versions/<version> so it
// can be restored with `webui rollback`. It returns the backup path (empty when
// there was nothing to back up).
func backupCurrentBundle(current, version string) (string, error) {
	if _, err := os.Stat(current); err != nil {
		return "", nil
	}
	versions, err := webUIVersionsDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(versions, 0o755); err != nil {
		return "", err
	}

	name := sanitizeVersion(version)
	if name == "" {
		name = "previous"
	}
	target := filepath.Join(versions, name)
	_ = os.RemoveAll(target)
	if err := os.Rename(current, target); err != nil {
		return "", err
	}
	return target, nil
}

func restoreBundle(current, backup string) error {
	_ = os.RemoveAll(current)
	if backup == "" {
		return nil
	}
	return os.Rename(backup, current)
}

func listWebUIVersions() ([]string, error) {
	versions, err := webUIVersionsDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(versions)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func pruneVersionBackups() {
	names, err := listWebUIVersions()
	if err != nil || len(names) <= 3 {
		return
	}
	versions, err := webUIVersionsDir()
	if err != nil {
		return
	}
	for _, name := range names[:len(names)-3] {
		_ = os.RemoveAll(filepath.Join(versions, name))
	}
}

func rollbackWebUI(version string) error {
	names, err := listWebUIVersions()
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return fmt.Errorf("no previous versions available")
	}
	if version == "" {
		fmt.Println(theme.RenderPrimary("Available versions:"))
		for _, name := range names {
			fmt.Println("  " + name)
		}
		return nil
	}

	target := sanitizeVersion(version)
	versions, err := webUIVersionsDir()
	if err != nil {
		return err
	}
	backup := filepath.Join(versions, target)
	if _, err := os.Stat(backup); err != nil {
		return fmt.Errorf("version %q is not available", version)
	}

	current, err := webUICurrentDir()
	if err != nil {
		return err
	}
	cfg, _ := loadWebUIConfig()
	if _, err := os.Stat(current); err == nil {
		keep := sanitizeVersion(cfg.Version)
		if keep == "" || keep == target {
			keep = "current-" + time.Now().Format("20060102-150405")
		}
		keepPath := filepath.Join(versions, keep)
		_ = os.RemoveAll(keepPath)
		if err := os.Rename(current, keepPath); err != nil {
			return err
		}
	}
	if err := os.Rename(backup, current); err != nil {
		return err
	}

	cfg.Version = target
	if err := saveWebUIConfig(cfg); err != nil {
		return err
	}

	fmt.Printf("%s %s\n", theme.RenderSuccess("Rolled back to"), target)
	if isWebUIRunning() {
		return restartWebUI(cfg)
	}
	return nil
}

func downloadFile(url, dest string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed with status %d", resp.StatusCode)
	}

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	// The bundle is several MB and GitHub redirects the asset to a CDN, so show
	// the same percentage line `myaaw update` uses instead of staying silent
	// until the file is complete. Content-Length may be missing; progressWriter
	// then reports bytes instead.
	pw := newProgressWriter(resp.ContentLength)
	_, err = io.Copy(out, io.TeeReader(resp.Body, pw))
	pw.Finish()
	return err
}

// extractTarGz safely extracts a .tar.gz archive into dest, rejecting entries
// that escape the destination directory.
func extractTarGz(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	cleanDest := filepath.Clean(dest)
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		name := filepath.Clean(hdr.Name)
		if name == "." {
			continue
		}
		if filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("unexpected path in archive: %q", hdr.Name)
		}
		target := filepath.Join(cleanDest, name)
		if target != cleanDest && !strings.HasPrefix(target, cleanDest+string(os.PathSeparator)) {
			return fmt.Errorf("unexpected path in archive: %q", hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(hdr.Mode)&0o777)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			// .bin symlinks are optional, and Windows needs privileges to create
			// them; a failure must not abort the install.
			_ = os.Symlink(hdr.Linkname, target)
		case tar.TypeLink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			linkName := filepath.Clean(hdr.Linkname)
			if filepath.IsAbs(linkName) || linkName == ".." || strings.HasPrefix(linkName, ".."+string(os.PathSeparator)) {
				return fmt.Errorf("unexpected link target in archive: %q", hdr.Linkname)
			}
			_ = os.Link(filepath.Join(cleanDest, linkName), target)
		}
	}
	return nil
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
