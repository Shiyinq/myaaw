package webuiserver

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"myaaw/internal/ports"
)

const setupTokenTTL = 10 * time.Minute

type SetupStatus struct {
	BinaryInstalled       bool   `json:"binaryInstalled"`
	ControlPlaneReachable bool   `json:"controlPlaneReachable"`
	BinaryPath            string `json:"binaryPath"`
}

type InstallProgress struct {
	Phase   string `json:"phase"`
	Percent int    `json:"percent"`
	Error   string `json:"error,omitempty"`
}

type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type githubRelease struct {
	Assets []releaseAsset `json:"assets"`
}

type setupManager struct {
	opts Options

	mu       sync.Mutex
	token    string
	tokenExp time.Time
	progress InstallProgress
}

func newSetupManager(opts Options) *setupManager {
	return &setupManager{
		opts:     opts,
		progress: InstallProgress{Phase: "idle", Percent: 0},
	}
}

func (s *setupManager) httpClient() *http.Client {
	if s.opts.HTTPClient != nil {
		return s.opts.HTTPClient
	}
	return http.DefaultClient
}

func (s *setupManager) releaseAPIURL() string {
	if u := strings.TrimSpace(s.opts.ReleaseAPIURL); u != "" {
		return u
	}
	return DefaultReleaseAPIURL
}

func (s *setupManager) issueToken() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if s.token != "" && !now.After(s.tokenExp) {
		return s.token, nil
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	s.token = hex.EncodeToString(buf)
	s.tokenExp = now.Add(setupTokenTTL)
	return s.token, nil
}

func (s *setupManager) checkToken(provided string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.token == "" || provided == "" {
		return false
	}
	if time.Now().After(s.tokenExp) {
		s.token = ""
		return false
	}
	return subtle.ConstantTimeCompare([]byte(s.token), []byte(provided)) == 1
}

func (s *setupManager) consumeToken(provided string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.token != "" && provided != "" && subtle.ConstantTimeCompare([]byte(s.token), []byte(provided)) == 1 {
		s.token = ""
	}
}

func (s *setupManager) currentProgress() InstallProgress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.progress
}

func (s *setupManager) setProgress(phase string, percent int, errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress = InstallProgress{
		Phase:   phase,
		Percent: percent,
		Error:   errMsg,
	}
}

func (s *setupManager) failProgress(errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress.Phase = "error"
	s.progress.Error = errMsg
}

func (s *setupManager) handleToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	var tokenPtr *string
	if !s.opts.isBinaryInstalled() {
		tok, err := s.issueToken()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to issue setup token")
			return
		}
		tokenPtr = &tok
	}
	writeJSON(w, http.StatusOK, map[string]*string{"token": tokenPtr})
}

func (s *setupManager) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	apiURL := s.opts.resolveAPIBaseURL()
	status := SetupStatus{
		BinaryInstalled:       s.opts.isBinaryInstalled(),
		ControlPlaneReachable: s.checkControlPlane(r.Context(), apiURL),
		BinaryPath:            s.opts.resolveBinaryPath(),
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *setupManager) handleProgress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, s.currentProgress())
}

func (s *setupManager) handleInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	if !s.isAllowedInstallOrigin(r) {
		writeJSONError(w, http.StatusForbidden, "Cross-origin install is not allowed")
		return
	}
	if s.opts.isBinaryInstalled() {
		writeJSONError(w, http.StatusConflict, "Myaaw is already installed")
		return
	}

	token := r.Header.Get("x-setup-token")
	if !s.checkToken(token) {
		writeJSONError(w, http.StatusForbidden, "Invalid or expired setup token")
		return
	}

	apiURL := s.opts.resolveAPIBaseURL()
	binary, err := s.installBinary(r.Context())
	if err != nil {
		s.failProgress(err.Error())
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.setProgress("start", 93, "")
	s.consumeToken(token)

	if err := s.startControlPlane(binary, apiURL); err != nil {
		s.failProgress(err.Error())
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.setProgress("done", 100, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"binary": binary,
	})
}

func (s *setupManager) isAllowedInstallOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	if s.opts.Desktop {
		switch origin {
		case "wails://wails.localhost", "http://wails.localhost", "https://wails.localhost":
			return true
		}
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func (s *setupManager) checkControlPlane(parent context.Context, apiURL string) bool {
	ctx, cancel := context.WithTimeout(parent, 1500*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(apiURL, "/")+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func binaryAssetName() (string, error) {
	var osName string
	switch runtime.GOOS {
	case "darwin", "linux", "windows":
		osName = runtime.GOOS
	default:
		return "", fmt.Errorf("unsupported platform: %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	var archName string
	switch runtime.GOARCH {
	case "amd64", "arm64":
		archName = runtime.GOARCH
	default:
		return "", fmt.Errorf("unsupported platform: %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	ext := ""
	if osName == "windows" {
		ext = ".exe"
	}
	return fmt.Sprintf("myaaw-%s-%s%s", osName, archName, ext), nil
}

func (s *setupManager) installBinary(ctx context.Context) (string, error) {
	assetName, err := binaryAssetName()
	if err != nil {
		return "", err
	}

	s.setProgress("release", 3, "")
	rel, err := s.fetchRelease(ctx)
	if err != nil {
		return "", err
	}

	var asset *releaseAsset
	for i := range rel.Assets {
		if rel.Assets[i].Name == assetName {
			asset = &rel.Assets[i]
			break
		}
	}
	if asset == nil {
		return "", fmt.Errorf("no %s binary in the latest release", assetName)
	}

	s.setProgress("download", 5, "")
	data, err := s.downloadWithProgress(ctx, asset.BrowserDownloadURL)
	if err != nil {
		return "", err
	}

	s.setProgress("verify", 75, "")
	if err := s.verifyChecksum(ctx, rel, asset.Name, data); err != nil {
		return "", err
	}

	s.setProgress("write", 88, "")
	target := s.opts.resolveBinaryPath()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	tmp := target + ".tmp"
	mode := os.FileMode(0o644)
	if runtime.GOOS != "windows" {
		mode = 0o755
	}
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmp, 0o755); err != nil {
			_ = os.Remove(tmp)
			return "", err
		}
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return target, nil
}

func (s *setupManager) fetchRelease(ctx context.Context) (*githubRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.releaseAPIURL(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "myaaw-webui-setup")

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GitHub API returned %d", resp.StatusCode)
	}
	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

func (s *setupManager) downloadWithProgress(ctx context.Context, downloadURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download failed (%d)", resp.StatusCode)
	}

	total := resp.ContentLength
	var out []byte
	buf := make([]byte, 32*1024)
	var received int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			out = append(out, buf[:n]...)
			received += int64(n)
			ratio := 0.0
			if total > 0 {
				ratio = math.Min(float64(received)/float64(total), 1.0)
			}
			s.setProgress("download", 5+int(math.Round(ratio*65)), "")
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
	}
	return out, nil
}

func (s *setupManager) verifyChecksum(ctx context.Context, rel *githubRelease, assetName string, data []byte) error {
	var sumsURL string
	for _, a := range rel.Assets {
		if a.Name == "SHA256SUMS" {
			sumsURL = a.BrowserDownloadURL
			break
		}
	}
	if sumsURL == "" {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sumsURL, nil)
	if err != nil {
		return err
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("checksum download failed (%d)", resp.StatusCode)
	}

	var expected string
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == assetName {
			expected = strings.ToLower(fields[0])
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if expected == "" {
		return fmt.Errorf("SHA256SUMS does not list %s", assetName)
	}

	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if actual != expected {
		return fmt.Errorf("checksum mismatch for %s", assetName)
	}
	return nil
}

func (s *setupManager) startControlPlane(binaryPath, apiURL string) error {
	if s.opts.StartControlPlane != nil {
		return s.opts.StartControlPlane(binaryPath, apiURL)
	}
	port := ports.ControlPlaneStr
	if u, err := url.Parse(apiURL); err == nil && u.Port() != "" {
		port = u.Port()
	}
	cmd := exec.Command(binaryPath, "api", "start", "--port", port)
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("failed to start control plane: %s (%w)", msg, err)
		}
		return fmt.Errorf("failed to start control plane: %w", err)
	}
	return nil
}
