//go:build linux

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

const linuxRelaunchScript = `
pid="$1"
exe="$2"

i=0
while kill -0 "$pid" 2>/dev/null; do
	i=$((i + 1))
	if [ "$i" -ge 300 ]; then
		break
	fi
	sleep 0.1
done

exec "$exe" >/dev/null 2>&1
`

func cleanupStaleUpdateFiles() {
	// No stale sidecar binaries are left by dpkg-based updates on Linux.
}

func platformDesktopAssetName() string {
	switch runtime.GOARCH {
	case "amd64", "arm64":
		return fmt.Sprintf("Myaaw-linux-%s.deb", runtime.GOARCH)
	default:
		return ""
	}
}

func platformSelfUpdateCapability() (bool, string) {
	if _, err := exec.LookPath("dpkg"); err != nil {
		return false, "In-app updates require dpkg (Debian/Ubuntu). Download the latest release from GitHub."
	}
	if _, err := exec.LookPath("pkexec"); err != nil {
		return false, "In-app updates require pkexec (polkit) to install .deb packages. Download the latest release from GitHub and install it manually."
	}
	return true, ""
}

func (u *desktopUpdater) installDesktopUpdate(ctx context.Context, debPath, _ string, relaunch bool) error {
	defer os.Remove(debPath)

	pkexecPath, err := exec.LookPath("pkexec")
	if err != nil {
		return fmt.Errorf("pkexec not found: install %s manually or download from GitHub", debPath)
	}
	dpkgPath, err := exec.LookPath("dpkg")
	if err != nil {
		return fmt.Errorf("dpkg not found: install the latest release manually from GitHub")
	}

	// Capture executable path before dpkg replaces the file on disk.
	exePath, _ := os.Executable()
	exePath = strings.TrimSuffix(strings.TrimSpace(exePath), " (deleted)")
	if exePath == "" {
		exePath = "/usr/bin/myaaw-desktop"
	}

	u.appendLog("Installing Debian package via pkexec dpkg -i...")
	cmd := exec.CommandContext(ctx, pkexecPath, dpkgPath, "-i", debPath)
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return fmt.Errorf("failed to start pkexec dpkg -i: %w", err)
	}

	doneReading := make(chan struct{})
	go func() {
		defer close(doneReading)
		scanner := bufio.NewScanner(pr)
		scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
		for scanner.Scan() {
			u.appendLog(scanner.Text())
		}
	}()

	waitErr := cmd.Wait()
	_ = pw.Close()
	<-doneReading
	_ = pr.Close()

	if waitErr != nil {
		return fmt.Errorf("package installation failed: %w", waitErr)
	}

	if !relaunch {
		return nil
	}

	u.appendLog("Scheduling application relaunch...")
	helper := exec.Command(
		"/bin/sh",
		"-c",
		linuxRelaunchScript,
		"myaaw-updater",
		strconv.Itoa(os.Getpid()),
		exePath,
	)
	helper.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	helper.Stdin = nil
	helper.Stdout = nil
	helper.Stderr = nil

	if err := helper.Start(); err != nil {
		return fmt.Errorf("package installed, but failed to schedule relaunch: %w", err)
	}
	return nil
}
