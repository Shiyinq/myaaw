package main

import (
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/spf13/cobra"

	"myaaw/internal/cli/theme"
	"myaaw/internal/codesign"
	"myaaw/internal/daemon"
)

var autoConfirm bool

func init() {
	updateCmd.Flags().BoolVar(&autoConfirm, "auto-confirm", false, "Automatically confirm prompts")
	updateCmd.Flags().MarkHidden("auto-confirm")
}

var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update the CLI binary to the latest release",
	Run: func(cmd *cobra.Command, args []string) {
		if !autoConfirm {
			fmt.Printf("%s %s...\n", theme.RenderSecondary("Checking for updates at"), githubRepo)
		}

		latestVersion, downloadURL, err := getLatestReleaseInfo()
		if err != nil {
			log.Fatalf("%s checking for updates: %v", theme.RenderError("Error"), err)
		}

		if latestVersion == Version {
			if !autoConfirm {
				fmt.Printf("%s (Version: %s)\n", theme.RenderSuccess("Myaaw is already up to date"), Version)
			}
			return
		}

		if !autoConfirm {
			fmt.Printf("%s: %s (Current: %s)\n", theme.RenderPrimary("New version available"), latestVersion, Version)
			if !askYesNo("Would you like to download and install it?", true) {
				return
			}
		}

		if err := performUpdate(downloadURL); err != nil {
			log.Fatalf("%s: %v", theme.RenderError("Update failed"), err)
		}

		fmt.Println(theme.RenderSuccess("Update downloaded and installed!"))

		// Attempt to auto-restart if running as a daemon
		dm, err := daemon.NewManager("myaaw-server")
		if err == nil {
			if _, running, _ := dm.Status(); running {
				fmt.Println(theme.RenderSecondary("Restarting Myaaw background service..."))
				_ = dm.Stop()
				time.Sleep(1 * time.Second)
				if err := dm.Start([]string{"server", "run"}); err == nil {
					fmt.Println(theme.RenderSuccess("Service restarted successfully!"))
					return
				} else {
					fmt.Printf("%s: %v\n", theme.RenderError("Failed to start service automatically"), err)
				}
			}
		}

		fmt.Println(theme.RenderPrimary("If Myaaw is running in another terminal, please run 'myaaw restart' to apply the update."))
	},
}

const githubRepo = "https://github.com/Shiyinq/myaaw"
const githubAPI = "https://api.github.com/repos/Shiyinq/myaaw/releases/latest"

func getLatestReleaseInfo() (version string, downloadURL string, err error) {
	client := resty.New()
	var result struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}

	resp, err := client.R().
		SetResult(&result).
		Get(githubAPI)

	if err != nil {
		return "", "", err
	}

	if resp.StatusCode() != http.StatusOK {
		if resp.StatusCode() == http.StatusNotFound {
			return "", "", fmt.Errorf("no releases found at %s. Please ensure you have created at least one release on GitHub", githubRepo)
		}
		return "", "", fmt.Errorf("GitHub API returned status %d", resp.StatusCode())
	}

	version = result.TagName

	// Find asset for current platform
	expectedName := getBinaryNameForPlatform()
	for _, asset := range result.Assets {
		if strings.Contains(asset.Name, expectedName) {
			downloadURL = asset.BrowserDownloadURL
			break
		}
	}

	if downloadURL == "" {
		return version, "", fmt.Errorf("could not find binary for your platform (%s) in release %s", expectedName, version)
	}

	return version, downloadURL, nil
}

func getBinaryNameForPlatform() string {
	osName := runtime.GOOS
	archName := runtime.GOARCH

	name := fmt.Sprintf("myaaw-%s-%s", osName, archName)
	if osName == "windows" {
		name += ".exe"
	}
	return name
}

const (
	desktopProgressEnv    = "MYAAW_DESKTOP_UPDATER"
	desktopProgressPrefix = "MYAAW_PROGRESS "
)

type progressWriter struct {
	Total       int64
	Downloaded  int64
	Out         io.Writer
	DesktopMode bool

	lastPercent int
	lastBytes   int64
	lastEmit    time.Time
	emittedDone bool
}

func newProgressWriter(total int64) *progressWriter {
	return &progressWriter{
		Total:       total,
		Out:         os.Stdout,
		DesktopMode: os.Getenv(desktopProgressEnv) == "1",
		lastPercent: -1,
	}
}

func (pw *progressWriter) writer() io.Writer {
	if pw.Out != nil {
		return pw.Out
	}
	return os.Stdout
}

func (pw *progressWriter) Write(p []byte) (int, error) {
	pw.Downloaded += int64(len(p))
	now := time.Now()

	if pw.DesktopMode {
		done := pw.Total > 0 && pw.Downloaded >= pw.Total
		shouldEmit := pw.lastPercent == -1 ||
			done ||
			now.Sub(pw.lastEmit) >= 100*time.Millisecond ||
			pw.Downloaded-pw.lastBytes >= 128*1024
		if shouldEmit {
			fmt.Fprintf(pw.writer(), "%s%d %d\n", desktopProgressPrefix, pw.Downloaded, pw.Total)
			pw.lastPercent = 0
			pw.lastBytes = pw.Downloaded
			pw.lastEmit = now
			if done {
				pw.emittedDone = true
			}
		}
		return len(p), nil
	}

	if pw.Total > 0 {
		pct := int(math.Round(float64(pw.Downloaded) / float64(pw.Total) * 100))
		if pct < 0 {
			pct = 0
		} else if pct > 100 {
			pct = 100
		}
		if pct != pw.lastPercent {
			fmt.Fprintf(pw.writer(), "\r%s %d%%", theme.RenderSecondary("Downloading..."), pct)
			pw.lastPercent = pct
			pw.lastBytes = pw.Downloaded
			pw.lastEmit = now
		}
	} else if pw.lastPercent == -1 || pw.Downloaded-pw.lastBytes >= 256*1024 || now.Sub(pw.lastEmit) >= 200*time.Millisecond {
		fmt.Fprintf(pw.writer(), "\r%s %d bytes", theme.RenderSecondary("Downloading..."), pw.Downloaded)
		pw.lastPercent = 0
		pw.lastBytes = pw.Downloaded
		pw.lastEmit = now
	}
	return len(p), nil
}

func (pw *progressWriter) Finish() {
	if pw.Downloaded == 0 {
		return
	}
	if pw.DesktopMode {
		if !pw.emittedDone || pw.Downloaded != pw.lastBytes {
			fmt.Fprintf(pw.writer(), "%s%d %d\n", desktopProgressPrefix, pw.Downloaded, pw.Total)
			pw.lastBytes = pw.Downloaded
			pw.emittedDone = true
		}
		return
	}
	fmt.Fprintln(pw.writer())
}

func performUpdate(url string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}

	// 0. Check write permissions and elevate if needed
	dir := filepath.Dir(exe)
	testFile := filepath.Join(dir, ".myaaw_write_test")
	f, err := os.OpenFile(testFile, os.O_WRONLY|os.O_CREATE, 0666)
	if err != nil {
		if os.IsPermission(err) {
			if runtime.GOOS != "windows" {
				fmt.Println(theme.RenderSecondary("Administrator privileges required. Prompting for password..."))

				// Re-run the current command with sudo and --auto-confirm
				args := append([]string{exe}, os.Args[1:]...)
				args = append(args, "--auto-confirm")
				cmd := exec.Command("sudo", args...)
				cmd.Stdin = os.Stdin
				cmd.Stdout = os.Stdout
				cmd.Stderr = os.Stderr

				if err := cmd.Run(); err != nil {
					return fmt.Errorf("sudo failed: %w", err)
				}

				// Exit gracefully since the elevated child process completed the update
				os.Exit(0)
			}
			return fmt.Errorf("permission denied. Please run your terminal as Administrator")
		}
		return err
	}
	f.Close()
	os.Remove(testFile)

	// 1. Download to temporary file
	tempFile := exe + ".tmp"
	if os.Getenv(desktopProgressEnv) == "1" {
		fmt.Println(theme.RenderSecondary("Downloading CLI binary..."))
	} else {
		fmt.Print(theme.RenderSecondary("Downloading..."))
	}

	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed with status %d", resp.StatusCode)
	}

	out, err := os.Create(tempFile)
	if err != nil {
		return err
	}
	defer out.Close()

	pw := newProgressWriter(resp.ContentLength)
	_, err = io.Copy(out, io.TeeReader(resp.Body, pw))
	if err != nil {
		return err
	}
	pw.Finish()
	fmt.Println(theme.RenderSuccess("Download Done."))

	// 2. Make it executable
	if runtime.GOOS != "windows" {
		os.Chmod(tempFile, 0755)
	}

	// 3. Rename current binary to .old (safest for running processes)
	oldFile := exe + ".old"
	os.Remove(oldFile) // Clean up if exists
	err = os.Rename(exe, oldFile)
	if err != nil {
		return fmt.Errorf("failed to backup current binary: %w", err)
	}

	// 4. Move new binary to current location
	err = os.Rename(tempFile, exe)
	if err != nil {
		// Try to roll back
		os.Rename(oldFile, exe)
		return fmt.Errorf("failed to replace binary: %w", err)
	}

	fmt.Println(theme.RenderSuccess("Binary replaced successfully."))
	markUpgradeRestartPending()

	// 5. Re-sign with the local stable identity so macOS keeps the TCC grants
	// (Screen Recording, Accessibility, Automation) across updates.
	res := codesign.Ensure(exe)
	if res.Signed {
		fmt.Println(theme.RenderSuccess("Signed with \"" + res.Identity + "\" (macOS permissions stay valid)."))
	} else if res.Reason != "" {
		fmt.Println(theme.RenderMuted("Not re-signed: " + res.Reason))
	}
	return nil
}
