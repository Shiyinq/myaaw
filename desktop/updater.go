package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"myaaw/internal/webuiserver"
)

const (
	desktopInfoPath          = "/_desktop/info"
	desktopUpdateCheckPath   = "/_desktop/update/check"
	desktopUpdateApplyPath   = "/_desktop/update/apply"
	desktopUpdateRestartPath = "/_desktop/update/restart"
	desktopUpdateStatusPath  = "/_desktop/update/status"
	desktopUpdateEventsPath  = "/_desktop/update/events"

	pendingUpdateManifestFile = "pending-update.json"
	maxPendingStartupAttempts = 1

	updaterUserAgent         = "myaaw-desktop-updater"
	maxUpdateLogLines        = 500
	maxReleaseJSONBytes      = 4 << 20
	maxChecksumsBytes        = 1 << 20
	maxApplyRequestBytes     = 16 << 10
	localCLICheckTimeout     = 15 * time.Second
	localCLIUpgradeTimeout   = 5 * time.Minute
	maxCLISegmentBytes       = 64 * 1024
	desktopProgressEnv       = "MYAAW_DESKTOP_UPDATER"
	desktopProgressPrefix    = "MYAAW_PROGRESS "
	releaseFetchTimeout      = 30 * time.Second
	assetDownloadTimeout     = 15 * time.Minute
	defaultRestartFlushDelay = 400 * time.Millisecond
)

var defaultTrustedDownloadHosts = map[string]struct{}{
	"github.com":                           {},
	"api.github.com":                       {},
	"objects.githubusercontent.com":        {},
	"release-assets.githubusercontent.com": {},
}

var (
	ansiCSIRegex = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	ansiOSCRegex = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
)

// desktopUpdaterOptions configures the desktop in-app updater.
type desktopUpdaterOptions struct {
	Version       string
	Commit        string
	QuitFunc      func()
	ReleaseAPIURL string // optional; defaults to webuiserver.DefaultReleaseAPIURL
}

type desktopInfoResponse struct {
	Version            string `json:"version"`
	Commit             string `json:"commit"`
	OS                 string `json:"os"`
	Arch               string `json:"arch"`
	LocalCLIInstalled  bool   `json:"localCliInstalled"`
	LocalCLIPath       string `json:"localCliPath"`
	CanSelfUpdate      bool   `json:"canSelfUpdate"`
	CannotUpdateReason string `json:"cannotUpdateReason"`
}

type localCLIUpdateInfo struct {
	Installed            bool   `json:"installed"`
	CurrentVersion       string `json:"currentVersion"`
	UpdateAvailable      bool   `json:"updateAvailable"`
	WebUIInstalled       bool   `json:"webuiInstalled"`
	WebUIVersion         string `json:"webuiVersion"`
	WebUIUpdateAvailable bool   `json:"webuiUpdateAvailable"`
}

type desktopUpdateCheckResponse struct {
	CheckedAt              string             `json:"checkedAt"`
	CurrentVersion         string             `json:"currentVersion"`
	Commit                 string             `json:"commit"`
	OS                     string             `json:"os"`
	Arch                   string             `json:"arch"`
	LatestVersion          string             `json:"latestVersion"`
	ReleaseURL             string             `json:"releaseUrl"`
	ReleaseNotes           string             `json:"releaseNotes"`
	DesktopUpdateAvailable bool               `json:"desktopUpdateAvailable"`
	DesktopAssetName       string             `json:"desktopAssetName"`
	DesktopAssetSize       int64              `json:"desktopAssetSize"`
	CanSelfUpdate          bool               `json:"canSelfUpdate"`
	CannotUpdateReason     string             `json:"cannotUpdateReason"`
	LocalCLI               localCLIUpdateInfo `json:"localCli"`
}

type desktopUpdateApplyRequest struct {
	UpdateDesktop   bool `json:"updateDesktop"`
	UpgradeLocalCLI bool `json:"upgradeLocalCli"`
}

type desktopUpdateStatus struct {
	Running         bool     `json:"running"`
	Phase           string   `json:"phase"`
	Message         string   `json:"message"`
	Error           string   `json:"error"`
	BytesDownloaded int64    `json:"bytesDownloaded"`
	BytesTotal      int64    `json:"bytesTotal"`
	ProgressPercent *int     `json:"progressPercent,omitempty"`
	Logs            []string `json:"logs"`
	CLIUpgraded     bool     `json:"cliUpgraded"`
	DesktopUpdated  bool     `json:"desktopUpdated"`
	PendingVersion  string   `json:"pendingVersion,omitempty"`
}

type pendingDesktopUpdate struct {
	TargetVersion string `json:"targetVersion"`
	FromVersion   string `json:"fromVersion"`
	AssetName     string `json:"assetName"`
	SHA256        string `json:"sha256"`
	StagedAt      string `json:"stagedAt"`
	Attempts      int    `json:"attempts"`
}

type updaterReleaseAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type updaterGithubRelease struct {
	TagName string                `json:"tag_name"`
	HTMLURL string                `json:"html_url"`
	Body    string                `json:"body"`
	Assets  []updaterReleaseAsset `json:"assets"`
}

type desktopUpdater struct {
	version       string
	commit        string
	quitFunc      func()
	releaseAPIURL string
	customAPIURL  *url.URL

	// Overridable hooks for deterministic unit testing.
	httpTransport    http.RoundTripper
	lookPathFn       func(string) (string, error)
	defaultBinPathFn func() string
	platformCapFn    func() (bool, string)
	assetNameFn      func() string
	pendingDirFn     func() (string, error)
	installDesktopFn func(ctx context.Context, assetPath, assetName string, relaunch bool) error
	runCLICheckFn    func(ctx context.Context, cliPath string) (string, error)
	runCLIUpgradeFn  func(ctx context.Context, cliPath string, logLine func(string)) error
	restartDelay     time.Duration
	deferApplyOnQuit bool

	mu        sync.Mutex
	status    desktopUpdateStatus
	pending   *pendingDesktopUpdate
	jobCancel context.CancelFunc
	clients   map[chan desktopUpdateStatus]struct{}
	closed    bool
	lastEmit  time.Time
	lastBytes int64
}

func newDesktopUpdater(opts desktopUpdaterOptions) *desktopUpdater {
	version := strings.TrimSpace(opts.Version)
	if version == "" {
		version = "dev"
	}
	commit := trimShortCommit(opts.Commit)

	apiURL := strings.TrimSpace(opts.ReleaseAPIURL)
	var customParsed *url.URL
	if apiURL == "" {
		apiURL = webuiserver.DefaultReleaseAPIURL
	} else if parsed, err := url.Parse(apiURL); err == nil && parsed.Scheme != "" && parsed.Host != "" {
		customParsed = parsed
	}

	u := &desktopUpdater{
		version:          version,
		commit:           commit,
		quitFunc:         opts.QuitFunc,
		releaseAPIURL:    apiURL,
		customAPIURL:     customParsed,
		lookPathFn:       exec.LookPath,
		defaultBinPathFn: webuiserver.DefaultBinaryPath,
		platformCapFn:    platformSelfUpdateCapability,
		assetNameFn:      platformDesktopAssetName,
		pendingDirFn:     defaultPendingUpdateDir,
		restartDelay:     defaultRestartFlushDelay,
		deferApplyOnQuit: runtime.GOOS == "linux",
		status: desktopUpdateStatus{
			Phase: "idle",
			Logs:  []string{},
		},
		clients: make(map[chan desktopUpdateStatus]struct{}),
	}
	u.installDesktopFn = u.installDesktopUpdate
	return u
}

// IsBusy reports whether an update job is actively downloading, upgrading, or
// installing (excluding the terminal restarting handoff).
func (u *desktopUpdater) IsBusy() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status.Running && u.status.Phase != "restarting"
}

// ActivePhase returns the updater's current phase string.
func (u *desktopUpdater) ActivePhase() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status.Phase
}

// HasPendingRestart reports whether a verified desktop update is staged and
// waiting for the user to restart or quit the application.
func (u *desktopUpdater) HasPendingRestart() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return !u.status.Running && u.status.Phase == "ready_to_restart" && u.pending != nil
}

// Cancel aborts any active update download or job so the app can quit cleanly.
func (u *desktopUpdater) Cancel() {
	u.mu.Lock()
	cancel := u.jobCancel
	u.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Close terminates all active SSE status streams.
func (u *desktopUpdater) Close() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closed {
		return
	}
	u.closed = true
	if u.jobCancel != nil {
		u.jobCancel()
		u.jobCancel = nil
	}
	for ch := range u.clients {
		close(ch)
		delete(u.clients, ch)
	}
}

func trimShortCommit(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

func cloneStatus(s desktopUpdateStatus) desktopUpdateStatus {
	out := s
	if s.ProgressPercent != nil {
		p := *s.ProgressPercent
		out.ProgressPercent = &p
	}
	if len(s.Logs) == 0 {
		out.Logs = []string{}
	} else {
		out.Logs = make([]string, len(s.Logs))
		copy(out.Logs, s.Logs)
	}
	return out
}

func (u *desktopUpdater) snapshot() desktopUpdateStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	return cloneStatus(u.status)
}

func (u *desktopUpdater) broadcastLocked() {
	snap := cloneStatus(u.status)
	for ch := range u.clients {
		select {
		case ch <- snap:
		default:
			// Drop one stale snapshot so slow clients still receive the latest state.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- snap:
			default:
			}
		}
	}
}

func (u *desktopUpdater) updateStatus(fn func(s *desktopUpdateStatus)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	fn(&u.status)
	u.broadcastLocked()
}

func (u *desktopUpdater) updateDownloadProgress(downloaded, total int64, force bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.status.BytesDownloaded = downloaded
	if total > 0 {
		u.status.BytesTotal = total
	}
	u.status.ProgressPercent = nil
	now := time.Now()
	if !force && now.Sub(u.lastEmit) < 100*time.Millisecond && downloaded-u.lastBytes < 64*1024 {
		return
	}
	u.lastEmit = now
	u.lastBytes = downloaded
	u.broadcastLocked()
}

func (u *desktopUpdater) updateProgressPercent(pct int, force bool) {
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	prev := -1
	if u.status.ProgressPercent != nil {
		prev = *u.status.ProgressPercent
	}
	u.status.BytesDownloaded = 0
	u.status.BytesTotal = 0
	p := pct
	u.status.ProgressPercent = &p
	now := time.Now()
	if !force && pct == prev {
		return
	}
	if !force && prev != -1 && now.Sub(u.lastEmit) < 100*time.Millisecond {
		return
	}
	u.lastEmit = now
	u.broadcastLocked()
}

func (u *desktopUpdater) resetDownloadProgress(message string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.status.BytesDownloaded = 0
	u.status.BytesTotal = 0
	u.status.ProgressPercent = nil
	u.lastBytes = 0
	if message != "" {
		u.status.Message = message
	}
	u.broadcastLocked()
}

func (u *desktopUpdater) appendLog(line string) {
	clean := sanitizeLogLine(line)
	if clean == "" {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.status.Logs) >= maxUpdateLogLines {
		u.status.Logs = append(u.status.Logs[1:], clean)
	} else {
		u.status.Logs = append(u.status.Logs, clean)
	}
	u.broadcastLocked()
}

func (u *desktopUpdater) failJob(err error) {
	msg := "update failed"
	if err != nil {
		msg = err.Error()
	}
	u.updateStatus(func(s *desktopUpdateStatus) {
		s.Running = false
		s.Phase = "error"
		s.Message = "Update failed"
		s.Error = msg
	})
}

func (u *desktopUpdater) addClient() (chan desktopUpdateStatus, desktopUpdateStatus, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closed {
		return nil, desktopUpdateStatus{}, false
	}
	ch := make(chan desktopUpdateStatus, 16)
	u.clients[ch] = struct{}{}
	return ch, cloneStatus(u.status), true
}

func (u *desktopUpdater) removeClient(ch chan desktopUpdateStatus) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, ok := u.clients[ch]; ok {
		delete(u.clients, ch)
		close(ch)
	}
}

// withDesktopUpdater serves the /_desktop/info and /_desktop/update/* endpoints
// with strict same-origin checks and passes all other requests through.
func withDesktopUpdater(next http.Handler, localOrigin string, u *desktopUpdater) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case desktopInfoPath:
			w.Header().Set("Cache-Control", "no-store")
			if u == nil {
				http.Error(w, "updater unavailable", http.StatusServiceUnavailable)
				return
			}
			u.handleInfo(w, r, localOrigin)
		case desktopUpdateCheckPath:
			w.Header().Set("Cache-Control", "no-store")
			if u == nil {
				http.Error(w, "updater unavailable", http.StatusServiceUnavailable)
				return
			}
			u.handleCheck(w, r, localOrigin)
		case desktopUpdateApplyPath:
			w.Header().Set("Cache-Control", "no-store")
			if u == nil {
				http.Error(w, "updater unavailable", http.StatusServiceUnavailable)
				return
			}
			u.handleApply(w, r, localOrigin)
		case desktopUpdateRestartPath:
			w.Header().Set("Cache-Control", "no-store")
			if u == nil {
				http.Error(w, "updater unavailable", http.StatusServiceUnavailable)
				return
			}
			u.handleRestart(w, r, localOrigin)
		case desktopUpdateStatusPath:
			w.Header().Set("Cache-Control", "no-store")
			if u == nil {
				http.Error(w, "updater unavailable", http.StatusServiceUnavailable)
				return
			}
			u.handleStatus(w, r, localOrigin)
		case desktopUpdateEventsPath:
			w.Header().Set("Cache-Control", "no-store")
			if u == nil {
				http.Error(w, "updater unavailable", http.StatusServiceUnavailable)
				return
			}
			u.handleEvents(w, r, localOrigin)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func validateUpdaterRequest(r *http.Request, localOrigin string, isPost bool) (int, string) {
	if isPost {
		if r.Method != http.MethodPost {
			return http.StatusMethodNotAllowed, "method not allowed"
		}
	} else {
		if r.Method != http.MethodGet {
			return http.StatusMethodNotAllowed, "method not allowed"
		}
	}

	if site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); site != "" && site != "same-origin" && site != "none" {
		return http.StatusForbidden, "forbidden"
	}

	if ref := r.Header.Get("Referer"); ref != "" && ref != localOrigin && !strings.HasPrefix(ref, localOrigin+"/") {
		return http.StatusForbidden, "forbidden"
	}

	if isPost {
		if r.Header.Get("Origin") != localOrigin {
			return http.StatusForbidden, "forbidden"
		}
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "application/json") {
			return http.StatusUnsupportedMediaType, "unsupported media type"
		}
	} else {
		if origin := r.Header.Get("Origin"); origin != "" && origin != localOrigin {
			return http.StatusForbidden, "forbidden"
		}
	}

	return 0, ""
}

func writeUpdaterJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeUpdaterJSONError(w http.ResponseWriter, statusCode int, message string) {
	writeUpdaterJSON(w, statusCode, map[string]string{"error": message})
}

func (u *desktopUpdater) handleInfo(w http.ResponseWriter, r *http.Request, localOrigin string) {
	if code, msg := validateUpdaterRequest(r, localOrigin, false); code != 0 {
		http.Error(w, msg, code)
		return
	}
	cliPath, cliInstalled := u.detectLocalCLI()
	canUpdate, reason := u.platformCapFn()
	writeUpdaterJSON(w, http.StatusOK, desktopInfoResponse{
		Version:            u.version,
		Commit:             u.commit,
		OS:                 runtime.GOOS,
		Arch:               runtime.GOARCH,
		LocalCLIInstalled:  cliInstalled,
		LocalCLIPath:       cliPath,
		CanSelfUpdate:      canUpdate,
		CannotUpdateReason: reason,
	})
}

func (u *desktopUpdater) handleCheck(w http.ResponseWriter, r *http.Request, localOrigin string) {
	if code, msg := validateUpdaterRequest(r, localOrigin, false); code != 0 {
		http.Error(w, msg, code)
		return
	}

	rel, err := u.fetchLatestRelease(r.Context())
	if err != nil {
		writeUpdaterJSONError(w, http.StatusBadGateway, fmt.Sprintf("failed to check latest release: %v", err))
		return
	}

	expectedAsset := u.assetNameFn()
	matchedAsset := findDesktopReleaseAsset(rel.Assets, rel.TagName, expectedAsset)

	canUpdate, cannotReason := u.platformCapFn()
	assetName := expectedDesktopAssetLabel(rel.TagName, expectedAsset)
	var assetSize int64
	if matchedAsset != nil {
		assetName = matchedAsset.Name
		assetSize = matchedAsset.Size
	} else if canUpdate && expectedAsset != "" {
		canUpdate = false
		cannotReason = fmt.Sprintf("Release %s does not include %s.", rel.TagName, assetName)
	}

	desktopAvailable := isNewerVersion(u.version, rel.TagName)

	localCLI := localCLIUpdateInfo{}
	if cliPath, installed := u.detectLocalCLI(); installed {
		localCLI = u.checkLocalCLI(r.Context(), cliPath)
	}

	writeUpdaterJSON(w, http.StatusOK, desktopUpdateCheckResponse{
		CheckedAt:              time.Now().UTC().Format(time.RFC3339),
		CurrentVersion:         u.version,
		Commit:                 u.commit,
		OS:                     runtime.GOOS,
		Arch:                   runtime.GOARCH,
		LatestVersion:          rel.TagName,
		ReleaseURL:             rel.HTMLURL,
		ReleaseNotes:           rel.Body,
		DesktopUpdateAvailable: desktopAvailable,
		DesktopAssetName:       assetName,
		DesktopAssetSize:       assetSize,
		CanSelfUpdate:          canUpdate,
		CannotUpdateReason:     cannotReason,
		LocalCLI:               localCLI,
	})
}

func (u *desktopUpdater) handleApply(w http.ResponseWriter, r *http.Request, localOrigin string) {
	if code, msg := validateUpdaterRequest(r, localOrigin, true); code != 0 {
		http.Error(w, msg, code)
		return
	}

	var req desktopUpdateApplyRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, maxApplyRequestBytes)).Decode(&req); err != nil {
		writeUpdaterJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !req.UpdateDesktop && !req.UpgradeLocalCLI {
		writeUpdaterJSONError(w, http.StatusBadRequest, "select at least one update target")
		return
	}

	ctx, cancel := context.WithCancel(context.Background())

	u.mu.Lock()
	if u.status.Running {
		current := cloneStatus(u.status)
		u.mu.Unlock()
		cancel()
		writeUpdaterJSON(w, http.StatusConflict, current)
		return
	}
	u.pending = nil
	u.jobCancel = cancel
	u.status = desktopUpdateStatus{
		Running: true,
		Phase:   "checking",
		Message: "Preparing update...",
		Logs:    []string{},
	}
	u.lastEmit = time.Time{}
	u.lastBytes = 0
	u.broadcastLocked()
	initial := cloneStatus(u.status)
	u.mu.Unlock()

	go u.runApplyJob(ctx, cancel, req)

	writeUpdaterJSON(w, http.StatusAccepted, initial)
}

func (u *desktopUpdater) handleRestart(w http.ResponseWriter, r *http.Request, localOrigin string) {
	if code, msg := validateUpdaterRequest(r, localOrigin, true); code != 0 {
		http.Error(w, msg, code)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())

	u.mu.Lock()
	if u.status.Running {
		current := cloneStatus(u.status)
		u.mu.Unlock()
		cancel()
		writeUpdaterJSON(w, http.StatusConflict, current)
		return
	}

	var pending *pendingDesktopUpdate
	if u.pending != nil {
		cp := *u.pending
		pending = &cp
	}
	u.mu.Unlock()

	if pending == nil {
		if dir, err := u.pendingDir(); err == nil {
			if loaded, err := loadPendingUpdate(dir); err == nil {
				pending = loaded
			}
		}
	}
	if pending == nil {
		cancel()
		writeUpdaterJSONError(w, http.StatusBadRequest, "no pending update ready to install")
		return
	}

	u.mu.Lock()
	if u.status.Running {
		current := cloneStatus(u.status)
		u.mu.Unlock()
		cancel()
		writeUpdaterJSON(w, http.StatusConflict, current)
		return
	}
	u.jobCancel = cancel
	u.status.Running = true
	u.status.Phase = "installing"
	u.status.Message = fmt.Sprintf("Installing %s...", pending.AssetName)
	u.status.Error = ""
	u.status.PendingVersion = pending.TargetVersion
	u.broadcastLocked()
	initial := cloneStatus(u.status)
	u.mu.Unlock()

	go u.runRestartInstallJob(ctx, cancel, *pending)

	writeUpdaterJSON(w, http.StatusAccepted, initial)
}

func (u *desktopUpdater) handleStatus(w http.ResponseWriter, r *http.Request, localOrigin string) {
	if code, msg := validateUpdaterRequest(r, localOrigin, false); code != 0 {
		http.Error(w, msg, code)
		return
	}
	writeUpdaterJSON(w, http.StatusOK, u.snapshot())
}

func (u *desktopUpdater) handleEvents(w http.ResponseWriter, r *http.Request, localOrigin string) {
	if code, msg := validateUpdaterRequest(r, localOrigin, false); code != 0 {
		http.Error(w, msg, code)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	ch, initial, alive := u.addClient()
	if !alive {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer u.removeClient(ch)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	if !writeStatusSSE(w, flusher, initial) {
		return
	}

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case snap, open := <-ch:
			if !open {
				return
			}
			if !writeStatusSSE(w, flusher, snap) {
				return
			}
		}
	}
}

func writeStatusSSE(w http.ResponseWriter, flusher http.Flusher, snap desktopUpdateStatus) bool {
	payload, err := json.Marshal(snap)
	if err != nil {
		return false
	}
	if _, err := fmt.Fprintf(w, "event: status\ndata: %s\n\n", payload); err != nil {
		return false
	}
	flusher.Flush()
	return true
}

func (u *desktopUpdater) clearJobCancel(cancel context.CancelFunc) {
	cancel()
	u.mu.Lock()
	u.jobCancel = nil
	u.mu.Unlock()
}

func (u *desktopUpdater) pendingDir() (string, error) {
	if u.pendingDirFn != nil {
		return u.pendingDirFn()
	}
	return defaultPendingUpdateDir()
}

func defaultPendingUpdateDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(base) == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "myaaw-desktop", "pending-update"), nil
}

func isSafePendingAssetName(name string) bool {
	if name == "" || name == "." || name == ".." || name == pendingUpdateManifestFile {
		return false
	}
	if strings.ContainsAny(name, `/\`) || filepath.Base(name) != name {
		return false
	}
	return strings.HasPrefix(name, "Myaaw-")
}

func isValidSHA256Hex(digest string) bool {
	if len(digest) != 64 {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

func computeFileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func savePendingUpdate(dir string, p pendingDesktopUpdate) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".pending-manifest-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	manifestPath := filepath.Join(dir, pendingUpdateManifestFile)
	if err := os.Rename(tmpPath, manifestPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func loadPendingUpdate(dir string) (*pendingDesktopUpdate, error) {
	manifestPath := filepath.Join(dir, pendingUpdateManifestFile)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	var p pendingDesktopUpdate
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	if !isSafePendingAssetName(p.AssetName) || !isValidSHA256Hex(strings.ToLower(strings.TrimSpace(p.SHA256))) {
		return nil, errors.New("invalid pending update manifest")
	}
	p.SHA256 = strings.ToLower(strings.TrimSpace(p.SHA256))
	return &p, nil
}

func clearPendingUpdate(dir string) {
	if dir == "" {
		return
	}
	_ = os.RemoveAll(dir)
}

func removePendingManifest(dir string) {
	if dir == "" {
		return
	}
	_ = os.Remove(filepath.Join(dir, pendingUpdateManifestFile))
}

func moveFileIntoPendingDir(dir, srcPath, assetName string) (string, error) {
	if !isSafePendingAssetName(assetName) {
		return "", fmt.Errorf("invalid desktop update asset name %q", assetName)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("failed to create pending update directory: %w", err)
	}
	// Remove any older staged assets or manifests before placing the new asset.
	if entries, err := os.ReadDir(dir); err == nil {
		srcBase := filepath.Base(srcPath)
		for _, entry := range entries {
			if entry.Name() == srcBase {
				continue
			}
			_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
		}
	}
	dstPath := filepath.Join(dir, assetName)
	if err := os.Rename(srcPath, dstPath); err == nil {
		return dstPath, nil
	}
	// Fallback for cross-device moves.
	in, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer in.Close()

	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dstPath)
		return "", err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dstPath)
		return "", err
	}
	_ = os.Remove(srcPath)
	return dstPath, nil
}

func (u *desktopUpdater) verifyPendingAsset(dir string, pending pendingDesktopUpdate) (string, error) {
	if !isSafePendingAssetName(pending.AssetName) {
		return "", fmt.Errorf("invalid pending asset name %q", pending.AssetName)
	}
	expectedSHA := strings.ToLower(strings.TrimSpace(pending.SHA256))
	if !isValidSHA256Hex(expectedSHA) {
		return "", errors.New("invalid pending update SHA-256 digest")
	}
	assetPath := filepath.Join(dir, pending.AssetName)
	actualSHA, err := computeFileSHA256(assetPath)
	if err != nil {
		return "", fmt.Errorf("failed to read staged update asset: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(actualSHA), []byte(expectedSHA)) != 1 {
		return "", fmt.Errorf("SHA-256 checksum mismatch for %s", pending.AssetName)
	}
	return assetPath, nil
}

func (u *desktopUpdater) runApplyJob(ctx context.Context, cancel context.CancelFunc, req desktopUpdateApplyRequest) {
	defer u.clearJobCancel(cancel)

	// Validate desktop self-update capability upfront before touching anything if
	// a desktop update was requested.
	if req.UpdateDesktop {
		if canUpdate, reason := u.platformCapFn(); !canUpdate {
			if reason == "" {
				reason = "In-app desktop update is not supported in this installation."
			}
			u.failJob(errors.New(reason))
			return
		}
	}

	// Step 1: Upgrade local CLI first if requested and installed.
	if req.UpgradeLocalCLI {
		if cliPath, installed := u.detectLocalCLI(); installed {
			upgraded, err := u.upgradeLocalCLI(ctx, cliPath)
			if err != nil {
				u.failJob(err)
				return
			}
			if upgraded {
				u.updateStatus(func(s *desktopUpdateStatus) {
					s.CLIUpgraded = true
				})
			}
		} else {
			u.appendLog("Local myaaw CLI not found; skipping CLI upgrade.")
		}
	}

	if !req.UpdateDesktop {
		u.updateStatus(func(s *desktopUpdateStatus) {
			s.Running = false
			s.Phase = "done"
			if s.CLIUpgraded {
				s.Message = "Local myaaw CLI upgrade complete."
			} else {
				s.Message = "Everything is already up to date."
			}
		})
		return
	}

	// Step 2: Fetch latest release, verify SHA256SUMS, download & verify asset,
	// then stage it in the persistent pending-update cache for manual restart
	// (or automatic application on quit / next launch).
	u.updateStatus(func(s *desktopUpdateStatus) {
		s.Phase = "checking"
		s.Message = "Fetching latest release metadata..."
	})

	rel, err := u.fetchLatestRelease(ctx)
	if err != nil {
		u.failJob(fmt.Errorf("failed to fetch release metadata: %w", err))
		return
	}

	expectedAsset := u.assetNameFn()
	if expectedAsset == "" {
		u.failJob(fmt.Errorf("unsupported platform %s/%s", runtime.GOOS, runtime.GOARCH))
		return
	}

	desktopAsset := findDesktopReleaseAsset(rel.Assets, rel.TagName, expectedAsset)
	var sumsAsset *updaterReleaseAsset
	for i := range rel.Assets {
		if rel.Assets[i].Name == "SHA256SUMS" {
			sumsAsset = &rel.Assets[i]
			break
		}
	}
	if desktopAsset == nil {
		u.failJob(fmt.Errorf("release %s does not include %s", rel.TagName, expectedDesktopAssetLabel(rel.TagName, expectedAsset)))
		return
	}
	assetName := desktopAsset.Name
	if !isSafePendingAssetName(assetName) {
		u.failJob(fmt.Errorf("unexpected desktop release asset name %q", assetName))
		return
	}
	if sumsAsset == nil {
		u.failJob(fmt.Errorf("release %s is missing required SHA256SUMS file", rel.TagName))
		return
	}

	if err := u.validateDownloadURL(sumsAsset.BrowserDownloadURL); err != nil {
		u.failJob(fmt.Errorf("invalid SHA256SUMS URL: %w", err))
		return
	}
	if err := u.validateDownloadURL(desktopAsset.BrowserDownloadURL); err != nil {
		u.failJob(fmt.Errorf("invalid desktop asset URL: %w", err))
		return
	}

	u.appendLog(fmt.Sprintf("Downloading SHA256SUMS for %s...", rel.TagName))
	expectedSHA, err := u.fetchExpectedSHA256(ctx, sumsAsset.BrowserDownloadURL, assetName)
	if err != nil {
		u.failJob(err)
		return
	}

	u.updateStatus(func(s *desktopUpdateStatus) {
		s.Phase = "downloading"
		s.Message = fmt.Sprintf("Downloading %s...", assetName)
		s.BytesDownloaded = 0
		s.BytesTotal = desktopAsset.Size
		s.ProgressPercent = nil
	})

	downloadedPath, actualSHA, err := u.downloadAssetToTemp(ctx, desktopAsset.BrowserDownloadURL, assetName, desktopAsset.Size)
	if err != nil {
		u.failJob(err)
		return
	}

	u.updateStatus(func(s *desktopUpdateStatus) {
		s.Phase = "verifying"
		s.Message = "Verifying SHA-256 checksum..."
	})

	if subtle.ConstantTimeCompare([]byte(actualSHA), []byte(expectedSHA)) != 1 {
		_ = os.Remove(downloadedPath)
		u.failJob(fmt.Errorf("SHA-256 checksum mismatch for %s", assetName))
		return
	}
	u.appendLog(fmt.Sprintf("Verified SHA-256 checksum for %s.", assetName))

	pendingDir, err := u.pendingDir()
	if err != nil {
		_ = os.Remove(downloadedPath)
		u.failJob(fmt.Errorf("failed to resolve pending update directory: %w", err))
		return
	}

	stagedPath, err := moveFileIntoPendingDir(pendingDir, downloadedPath, assetName)
	if err != nil {
		_ = os.Remove(downloadedPath)
		u.failJob(fmt.Errorf("failed to stage downloaded update: %w", err))
		return
	}

	pending := pendingDesktopUpdate{
		TargetVersion: rel.TagName,
		FromVersion:   u.version,
		AssetName:     assetName,
		SHA256:        expectedSHA,
		StagedAt:      time.Now().UTC().Format(time.RFC3339),
		Attempts:      0,
	}
	if err := savePendingUpdate(pendingDir, pending); err != nil {
		_ = os.Remove(stagedPath)
		u.failJob(fmt.Errorf("failed to record pending update manifest: %w", err))
		return
	}

	u.appendLog(fmt.Sprintf("Myaaw %s downloaded and verified. Click Restart to Update when ready.", rel.TagName))
	u.mu.Lock()
	pendingCopy := pending
	u.pending = &pendingCopy
	u.status.Running = false
	u.status.Phase = "ready_to_restart"
	u.status.PendingVersion = rel.TagName
	u.status.Message = fmt.Sprintf("Myaaw %s is ready to install.", rel.TagName)
	u.status.Error = ""
	u.broadcastLocked()
	u.mu.Unlock()
}

func (u *desktopUpdater) runRestartInstallJob(ctx context.Context, cancel context.CancelFunc, pending pendingDesktopUpdate) {
	defer u.clearJobCancel(cancel)

	if canUpdate, reason := u.platformCapFn(); !canUpdate {
		if reason == "" {
			reason = "In-app desktop update is not supported in this installation."
		}
		u.failJob(errors.New(reason))
		return
	}

	pendingDir, err := u.pendingDir()
	if err != nil {
		u.failJob(fmt.Errorf("failed to resolve pending update directory: %w", err))
		return
	}

	assetPath, err := u.verifyPendingAsset(pendingDir, pending)
	if err != nil {
		clearPendingUpdate(pendingDir)
		u.mu.Lock()
		u.pending = nil
		u.mu.Unlock()
		u.failJob(err)
		return
	}

	if err := u.installDesktopFn(ctx, assetPath, pending.AssetName, true); err != nil {
		u.failJob(err)
		return
	}

	// Remove the manifest now that the swap/relaunch helper is scheduled so the
	// newly launched version does not re-trigger startup recovery.
	removePendingManifest(pendingDir)
	u.mu.Lock()
	u.pending = nil
	u.mu.Unlock()

	u.updateStatus(func(s *desktopUpdateStatus) {
		s.DesktopUpdated = true
		s.Phase = "restarting"
		s.Message = "Restarting Myaaw..."
	})

	if u.restartDelay > 0 {
		time.Sleep(u.restartDelay)
	}
	if u.quitFunc != nil {
		u.quitFunc()
	}
}

// ApplyPendingOnQuit installs a verified pending update without relaunching
// when the user quits the app normally while in ready_to_restart state.
// On Linux (where pkexec prompts interactively), it returns false and leaves
// pending-update.json on disk so the next startup applies it cleanly.
func (u *desktopUpdater) ApplyPendingOnQuit() bool {
	u.mu.Lock()
	if u.status.Running || u.status.Phase != "ready_to_restart" || u.pending == nil {
		u.mu.Unlock()
		return false
	}
	pending := *u.pending
	deferOnQuit := u.deferApplyOnQuit
	u.mu.Unlock()

	if deferOnQuit {
		return false
	}

	if canUpdate, _ := u.platformCapFn(); !canUpdate {
		return false
	}

	pendingDir, err := u.pendingDir()
	if err != nil {
		return false
	}
	assetPath, err := u.verifyPendingAsset(pendingDir, pending)
	if err != nil {
		clearPendingUpdate(pendingDir)
		u.mu.Lock()
		u.pending = nil
		u.mu.Unlock()
		return false
	}

	if err := u.installDesktopFn(context.Background(), assetPath, pending.AssetName, false); err != nil {
		// Leave pending-update.json intact so next startup can still apply it.
		return false
	}

	removePendingManifest(pendingDir)
	u.mu.Lock()
	u.pending = nil
	u.mu.Unlock()
	return true
}

// applyPendingUpdateOnStartup checks for a verified update left on disk from
// a previous session (e.g. after a force-quit or Linux deferred quit), installs
// it with relaunch=true, and returns true when the caller should exit immediately
// so the newly installed version can take over.
func applyPendingUpdateOnStartup(currentVersion string) bool {
	u := newDesktopUpdater(desktopUpdaterOptions{Version: currentVersion})
	return u.applyPendingOnStartup()
}

func (u *desktopUpdater) applyPendingOnStartup() bool {
	pendingDir, err := u.pendingDir()
	if err != nil {
		return false
	}

	manifestPath := filepath.Join(pendingDir, pendingUpdateManifestFile)
	if _, err := os.Stat(manifestPath); err != nil {
		return false
	}

	pending, err := loadPendingUpdate(pendingDir)
	if err != nil {
		clearPendingUpdate(pendingDir)
		return false
	}

	// Already updated (or dev build) or exceeded anti-loop retry budget.
	if !isNewerVersion(u.version, pending.TargetVersion) || pending.Attempts >= maxPendingStartupAttempts {
		clearPendingUpdate(pendingDir)
		return false
	}

	assetPath, err := u.verifyPendingAsset(pendingDir, *pending)
	if err != nil {
		clearPendingUpdate(pendingDir)
		return false
	}

	if canUpdate, _ := u.platformCapFn(); !canUpdate {
		clearPendingUpdate(pendingDir)
		return false
	}

	// Persist attempt increment before running the installer to guarantee we
	// never get stuck in a startup update loop if installation fails or crashes.
	pending.Attempts++
	if err := savePendingUpdate(pendingDir, *pending); err != nil {
		clearPendingUpdate(pendingDir)
		return false
	}

	if err := u.installDesktopFn(context.Background(), assetPath, pending.AssetName, true); err != nil {
		clearPendingUpdate(pendingDir)
		return false
	}

	removePendingManifest(pendingDir)
	return true
}

func (u *desktopUpdater) detectLocalCLI() (string, bool) {
	if u.lookPathFn != nil {
		if path, err := u.lookPathFn("myaaw"); err == nil && isExecutableFile(path) {
			return path, true
		}
	}
	if u.defaultBinPathFn != nil {
		fallback := strings.TrimSpace(u.defaultBinPathFn())
		if fallback != "" && isExecutableFile(fallback) {
			return fallback, true
		}
	}
	return "", false
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}

func (u *desktopUpdater) checkLocalCLI(parent context.Context, cliPath string) localCLIUpdateInfo {
	ctx, cancel := context.WithTimeout(parent, localCLICheckTimeout)
	defer cancel()

	var raw string
	var err error
	if u.runCLICheckFn != nil {
		raw, err = u.runCLICheckFn(ctx, cliPath)
	} else {
		cmd := exec.CommandContext(ctx, cliPath, "upgrade", "--check")
		cmd.Env = append(os.Environ(), "NO_COLOR=1")
		var out []byte
		out, err = cmd.CombinedOutput()
		raw = string(out)
	}
	if err != nil && strings.TrimSpace(raw) == "" {
		return localCLIUpdateInfo{Installed: true}
	}
	info := parseLocalCLIUpgradeCheck(raw)
	info.Installed = true
	return info
}

func (u *desktopUpdater) upgradeLocalCLI(parent context.Context, cliPath string) (bool, error) {
	u.updateStatus(func(s *desktopUpdateStatus) {
		s.Phase = "checking"
		s.Message = "Checking local myaaw CLI status..."
	})

	checkInfo := u.checkLocalCLI(parent, cliPath)
	if checkInfo.CurrentVersion != "" && !checkInfo.UpdateAvailable && !checkInfo.WebUIUpdateAvailable {
		u.appendLog(fmt.Sprintf("Local myaaw CLI (%s) and WebUI are already up to date.", checkInfo.CurrentVersion))
		return false, nil
	}

	u.updateStatus(func(s *desktopUpdateStatus) {
		s.Phase = "upgrading_cli"
		s.Message = "Upgrading local myaaw CLI & services..."
		s.BytesDownloaded = 0
		s.BytesTotal = 0
		s.ProgressPercent = nil
	})

	ctx, cancel := context.WithTimeout(parent, localCLIUpgradeTimeout)
	defer cancel()

	if u.runCLIUpgradeFn != nil {
		if err := u.runCLIUpgradeFn(ctx, cliPath, u.handleCLILogSegment); err != nil {
			return false, fmt.Errorf("local CLI upgrade failed: %w", err)
		}
		u.resetDownloadProgress("")
		return true, nil
	}

	cmd := exec.CommandContext(ctx, cliPath, "upgrade")
	cmd.Env = append(os.Environ(), "NO_COLOR=1", desktopProgressEnv+"=1")

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return false, fmt.Errorf("failed to start local CLI upgrade: %w", err)
	}

	doneReading := make(chan struct{})
	go func() {
		defer close(doneReading)
		consumeCLIOutput(pr, u.handleCLILogSegment)
	}()

	waitErr := cmd.Wait()
	_ = pw.Close()
	<-doneReading
	_ = pr.Close()

	if waitErr != nil {
		return false, fmt.Errorf("local CLI upgrade failed: %w", waitErr)
	}
	u.resetDownloadProgress("")
	return true, nil
}

// consumeCLIOutput drains r until EOF, splitting on both '\r' and '\n'.
// Unlike bufio.Scanner, oversized segments never abort reading so an
// unbuffered io.Pipe attached to a subprocess can never deadlock even if an
// older CLI emits carriage-return progress updates without newlines.
func consumeCLIOutput(r io.Reader, onSegment func(string)) {
	buf := make([]byte, 8*1024)
	var seg []byte
	overflowed := false

	flush := func() {
		if len(seg) > 0 && !overflowed {
			onSegment(string(seg))
		}
		seg = seg[:0]
		overflowed = false
	}

	for {
		n, err := r.Read(buf)
		for i := 0; i < n; i++ {
			b := buf[i]
			if b == '\r' || b == '\n' {
				flush()
				continue
			}
			if !overflowed {
				if len(seg) < maxCLISegmentBytes {
					seg = append(seg, b)
				} else {
					overflowed = true
					seg = seg[:0]
				}
			}
		}
		if err != nil {
			flush()
			return
		}
	}
}

func parseStructuredCLIProgress(clean string) (downloaded, total int64, ok bool) {
	if !strings.HasPrefix(clean, desktopProgressPrefix) {
		return 0, 0, false
	}
	fields := strings.Fields(strings.TrimPrefix(clean, desktopProgressPrefix))
	if len(fields) != 2 {
		return 0, 0, false
	}
	dl, err1 := strconv.ParseInt(fields[0], 10, 64)
	tot, err2 := strconv.ParseInt(fields[1], 10, 64)
	if err1 != nil || err2 != nil || dl < 0 || tot < 0 {
		return 0, 0, false
	}
	return dl, tot, true
}

func parseLegacyCLIProgress(clean string) (percent int, hasPercent bool, downloadedBytes int64, ok bool) {
	if clean == "Downloading..." {
		return 0, false, 0, true
	}
	if !strings.HasPrefix(clean, "Downloading... ") {
		return 0, false, 0, false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(clean, "Downloading... "))
	if strings.HasSuffix(rest, "%") {
		numStr := strings.TrimSpace(strings.TrimSuffix(rest, "%"))
		if n, err := strconv.Atoi(numStr); err == nil && n >= 0 && n <= 100 {
			return n, true, 0, true
		}
	}
	if strings.HasSuffix(rest, " bytes") {
		numStr := strings.TrimSpace(strings.TrimSuffix(rest, " bytes"))
		if n, err := strconv.ParseInt(numStr, 10, 64); err == nil && n >= 0 {
			return 0, false, n, true
		}
	}
	return 0, false, 0, false
}

func (u *desktopUpdater) handleCLILogSegment(segment string) {
	clean := sanitizeLogLine(segment)
	if clean == "" {
		return
	}
	if dl, total, ok := parseStructuredCLIProgress(clean); ok {
		u.updateDownloadProgress(dl, total, total > 0 && dl >= total)
		return
	}
	if pct, hasPct, dlBytes, ok := parseLegacyCLIProgress(clean); ok {
		if hasPct {
			u.updateProgressPercent(pct, pct == 0 || pct == 100)
		} else if dlBytes > 0 {
			u.updateDownloadProgress(dlBytes, 0, false)
		}
		return
	}

	switch {
	case strings.HasPrefix(clean, "Downloading CLI"),
		strings.HasPrefix(clean, "Updating the CLI to"):
		u.resetDownloadProgress(strings.TrimSuffix(clean, "...") + "...")
	case strings.HasPrefix(clean, "Downloading WebUI"):
		u.resetDownloadProgress(strings.TrimSuffix(clean, "...") + "...")
	case strings.HasPrefix(clean, "Download Done"),
		strings.HasPrefix(clean, "Binary replaced"),
		strings.HasPrefix(clean, "Restarting running services"),
		strings.HasPrefix(clean, "Starting WebUI"),
		strings.HasPrefix(clean, "Upgrade finished"):
		u.resetDownloadProgress(clean)
	}
	u.appendLog(clean)
}

func (u *desktopUpdater) newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: u.httpTransport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			if err := u.validateDownloadURL(req.URL.String()); err != nil {
				return fmt.Errorf("blocked redirect to untrusted URL: %w", err)
			}
			return nil
		},
	}
}

func (u *desktopUpdater) validateDownloadURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("malformed URL: %w", err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return errors.New("URL must include scheme and host")
	}
	if parsed.User != nil {
		return errors.New("URL must not contain user credentials")
	}

	scheme := strings.ToLower(parsed.Scheme)
	if u.customAPIURL != nil &&
		scheme == strings.ToLower(u.customAPIURL.Scheme) &&
		strings.EqualFold(parsed.Host, u.customAPIURL.Host) {
		return nil
	}

	if scheme != "https" {
		return fmt.Errorf("unsupported URL scheme %q (HTTPS required)", parsed.Scheme)
	}
	if port := parsed.Port(); port != "" && port != "443" {
		return fmt.Errorf("unexpected port %q in download URL", port)
	}
	host := strings.ToLower(parsed.Hostname())
	if _, ok := defaultTrustedDownloadHosts[host]; !ok {
		return fmt.Errorf("untrusted download host %q", host)
	}
	return nil
}

func (u *desktopUpdater) fetchLatestRelease(ctx context.Context) (*updaterGithubRelease, error) {
	if err := u.validateDownloadURL(u.releaseAPIURL); err != nil {
		return nil, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, releaseFetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.releaseAPIURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", updaterUserAgent)

	resp, err := u.newHTTPClient(releaseFetchTimeout).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	var rel updaterGithubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxReleaseJSONBytes)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("failed to decode release response: %w", err)
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return nil, errors.New("release response missing tag_name")
	}
	return &rel, nil
}

func (u *desktopUpdater) fetchExpectedSHA256(ctx context.Context, sumsURL, assetName string) (string, error) {
	if err := u.validateDownloadURL(sumsURL); err != nil {
		return "", err
	}

	reqCtx, cancel := context.WithTimeout(ctx, releaseFetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, sumsURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", updaterUserAgent)

	resp, err := u.newHTTPClient(releaseFetchTimeout).Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to download SHA256SUMS: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("SHA256SUMS download returned HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxChecksumsBytes))
	if err != nil {
		return "", fmt.Errorf("failed to read SHA256SUMS: %w", err)
	}
	return parseSHA256Sums(string(data), assetName)
}

func (u *desktopUpdater) downloadAssetToTemp(ctx context.Context, assetURL, assetName string, fallbackSize int64) (string, string, error) {
	if err := u.validateDownloadURL(assetURL); err != nil {
		return "", "", err
	}

	reqCtx, cancel := context.WithTimeout(ctx, assetDownloadTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, assetURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", updaterUserAgent)

	resp, err := u.newHTTPClient(0).Do(req)
	if err != nil {
		return "", "", fmt.Errorf("failed to download %s: %w", assetName, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("download of %s returned HTTP %d", assetName, resp.StatusCode)
	}

	total := resp.ContentLength
	if total <= 0 {
		total = fallbackSize
	}

	safeSuffix := filepath.Base(assetName)
	tmpFile, err := os.CreateTemp("", "myaaw-update-*-"+safeSuffix)
	if err != nil {
		return "", "", fmt.Errorf("failed to create temporary update file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	writer := io.MultiWriter(tmpFile, hasher)
	buf := make([]byte, 32*1024)
	var downloaded int64

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := writer.Write(buf[:n]); wErr != nil {
				return "", "", fmt.Errorf("failed to write update file: %w", wErr)
			}
			downloaded += int64(n)
			u.updateDownloadProgress(downloaded, total, false)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", "", fmt.Errorf("download interrupted: %w", readErr)
		}
	}

	if err := tmpFile.Close(); err != nil {
		return "", "", fmt.Errorf("failed to close update file: %w", err)
	}
	cleanup = false

	u.updateDownloadProgress(downloaded, total, true)
	return tmpPath, hex.EncodeToString(hasher.Sum(nil)), nil
}

// parseSHA256Sums extracts the expected lowercase 64-char SHA-256 hex digest for assetName.
func parseSHA256Sums(content, assetName string) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sepIdx := strings.IndexAny(line, " \t")
		if sepIdx <= 0 {
			continue
		}
		digest := strings.ToLower(strings.TrimSpace(line[:sepIdx]))
		name := strings.TrimSpace(line[sepIdx:])
		name = strings.TrimPrefix(name, "*")
		name = strings.TrimPrefix(name, "./")
		if name != assetName {
			continue
		}
		if len(digest) != 64 {
			return "", fmt.Errorf("invalid SHA-256 digest length for %s", assetName)
		}
		if _, err := hex.DecodeString(digest); err != nil {
			return "", fmt.Errorf("invalid SHA-256 digest for %s", assetName)
		}
		return digest, nil
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("SHA256SUMS does not list %s", assetName)
}

type parsedVersion struct {
	parts         []int
	hasPrerelease bool
	prerelease    string
}

func parseVersion(raw string) (parsedVersion, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "dev") {
		return parsedVersion{}, false
	}
	if strings.HasPrefix(s, "v") || strings.HasPrefix(s, "V") {
		s = s[1:]
	}
	if plusIdx := strings.IndexByte(s, '+'); plusIdx >= 0 {
		s = s[:plusIdx]
	}
	var pre string
	hasPre := false
	if dashIdx := strings.IndexByte(s, '-'); dashIdx >= 0 {
		pre = s[dashIdx+1:]
		s = s[:dashIdx]
		hasPre = true
	}
	if s == "" {
		return parsedVersion{}, false
	}
	rawParts := strings.Split(s, ".")
	parts := make([]int, 0, len(rawParts))
	for _, p := range rawParts {
		if p == "" {
			return parsedVersion{}, false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return parsedVersion{}, false
		}
		parts = append(parts, n)
	}
	return parsedVersion{
		parts:         parts,
		hasPrerelease: hasPre,
		prerelease:    pre,
	}, true
}

// isNewerVersion reports whether latest is strictly newer than current.
// Development builds ("dev") never report an update available so they do not
// accidentally overwrite local dev binaries.
func isNewerVersion(current, latest string) bool {
	cur, okCur := parseVersion(current)
	lat, okLat := parseVersion(latest)
	if !okCur || !okLat {
		return false
	}

	maxLen := len(cur.parts)
	if len(lat.parts) > maxLen {
		maxLen = len(lat.parts)
	}
	for i := 0; i < maxLen; i++ {
		c := 0
		if i < len(cur.parts) {
			c = cur.parts[i]
		}
		l := 0
		if i < len(lat.parts) {
			l = lat.parts[i]
		}
		if l > c {
			return true
		}
		if l < c {
			return false
		}
	}

	if cur.hasPrerelease && !lat.hasPrerelease {
		return true
	}
	if !cur.hasPrerelease && lat.hasPrerelease {
		return false
	}
	if cur.hasPrerelease && lat.hasPrerelease {
		return lat.prerelease > cur.prerelease
	}
	return false
}

func stripANSI(s string) string {
	s = ansiOSCRegex.ReplaceAllString(s, "")
	s = ansiCSIRegex.ReplaceAllString(s, "")
	return s
}

func sanitizeLogLine(s string) string {
	s = stripANSI(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// parseLocalCLIUpgradeCheck parses the output of `myaaw upgrade --check`:
//
//	CLI: v2026.12.12 (v2026.12.14 available)
//	WebUI: v2026.12.12 (up to date)
//	WebUI: not installed
func parseLocalCLIUpgradeCheck(output string) localCLIUpdateInfo {
	info := localCLIUpdateInfo{Installed: true}
	clean := stripANSI(output)

	for _, rawLine := range strings.Split(clean, "\n") {
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "CLI:"):
			rest := strings.TrimSpace(strings.TrimPrefix(line, "CLI:"))
			ver, available := parseUpgradeCheckEntry(rest)
			info.CurrentVersion = ver
			info.UpdateAvailable = available
		case strings.HasPrefix(line, "WebUI:"):
			rest := strings.TrimSpace(strings.TrimPrefix(line, "WebUI:"))
			if rest == "" || strings.HasPrefix(strings.ToLower(rest), "not installed") {
				info.WebUIInstalled = false
				info.WebUIVersion = ""
				info.WebUIUpdateAvailable = false
			} else {
				info.WebUIInstalled = true
				ver, available := parseUpgradeCheckEntry(rest)
				info.WebUIVersion = ver
				info.WebUIUpdateAvailable = available
			}
		}
	}
	return info
}

func parseUpgradeCheckEntry(rest string) (version string, updateAvailable bool) {
	if idx := strings.IndexByte(rest, '('); idx >= 0 {
		version = strings.TrimSpace(rest[:idx])
		state := strings.TrimSpace(rest[idx+1:])
		if closeIdx := strings.LastIndexByte(state, ')'); closeIdx >= 0 {
			state = state[:closeIdx]
		}
		lower := strings.ToLower(strings.TrimSpace(state))
		updateAvailable = strings.Contains(lower, "available") && !strings.Contains(lower, "up to date")
		return version, updateAvailable
	}
	return strings.TrimSpace(rest), false
}

// expectedDesktopAssetLabel returns the preferred versioned release filename
// (e.g. "Myaaw-v2026.12.22-darwin-arm64.dmg") when tag and legacyName allow
// inserting the tag after "Myaaw-", or legacyName otherwise.
func expectedDesktopAssetLabel(tag, legacyName string) string {
	t := strings.TrimSpace(tag)
	if t != "" && strings.HasPrefix(legacyName, "Myaaw-") {
		return "Myaaw-" + t + "-" + strings.TrimPrefix(legacyName, "Myaaw-")
	}
	return legacyName
}

// findDesktopReleaseAsset locates the desktop release asset matching either the
// versioned filename ("Myaaw-<tag>-<platform>.<ext>") or the legacy unversioned
// filename ("Myaaw-<platform>.<ext>").
func findDesktopReleaseAsset(assets []updaterReleaseAsset, tag, legacyName string) *updaterReleaseAsset {
	if legacyName == "" {
		return nil
	}
	versionedName := expectedDesktopAssetLabel(tag, legacyName)
	if versionedName != legacyName {
		for i := range assets {
			if assets[i].Name == versionedName {
				return &assets[i]
			}
		}
	}
	for i := range assets {
		if assets[i].Name == legacyName {
			return &assets[i]
		}
	}
	if strings.HasPrefix(legacyName, "Myaaw-") {
		suffix := "-" + strings.TrimPrefix(legacyName, "Myaaw-")
		for i := range assets {
			name := assets[i].Name
			if strings.HasPrefix(name, "Myaaw-") && strings.HasSuffix(name, suffix) {
				return &assets[i]
			}
		}
	}
	return nil
}
