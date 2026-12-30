//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

const (
	winDetachedProcess       = 0x00000008
	winCreateNewProcessGroup = 0x00000200
)

const windowsNSISScript = `
$pidToWait = [int]$env:MYAAW_UPD_PID
$setup = $env:MYAAW_UPD_SETUP
$installDir = $env:MYAAW_UPD_DIR
$exe = $env:MYAAW_UPD_EXE
$relaunch = $env:MYAAW_UPD_RELAUNCH
try {
	for ($i = 0; $i -lt 300; $i++) {
		if (-not (Get-Process -Id $pidToWait -ErrorAction SilentlyContinue)) { break }
		Start-Sleep -Milliseconds 100
	}
	$p = Start-Process -FilePath $setup -ArgumentList "/S /D=$installDir" -Wait -PassThru
	if ($relaunch -eq "1" -and $p -and $p.ExitCode -eq 0 -and (Test-Path -LiteralPath $exe)) {
		Start-Process -FilePath $exe
	}
} finally {
	Remove-Item -LiteralPath $setup -Force -ErrorAction SilentlyContinue
}
`

const windowsPortableRelaunchScript = `
$pidToWait = [int]$env:MYAAW_UPD_PID
$exe = $env:MYAAW_UPD_EXE
for ($i = 0; $i -lt 300; $i++) {
	if (-not (Get-Process -Id $pidToWait -ErrorAction SilentlyContinue)) { break }
	Start-Sleep -Milliseconds 100
}
if (Test-Path -LiteralPath $exe) {
	Start-Process -FilePath $exe
}
`

func cleanupStaleUpdateFiles() {
	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return
	}
	_ = os.Remove(exePath + ".old")
	_ = os.Remove(exePath + ".new")
}

func isWindowsNSISInstall(exePath string) bool {
	if exePath == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(filepath.Dir(exePath), "Uninstall.exe"))
	return err == nil && !info.IsDir()
}

func platformDesktopAssetName() string {
	switch runtime.GOARCH {
	case "amd64", "arm64":
	default:
		return ""
	}
	exePath, err := os.Executable()
	if err == nil && isWindowsNSISInstall(exePath) {
		return fmt.Sprintf("Myaaw-windows-%s-setup.exe", runtime.GOARCH)
	}
	return fmt.Sprintf("Myaaw-windows-%s.exe", runtime.GOARCH)
}

func platformSelfUpdateCapability() (bool, string) {
	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return false, "Unable to determine the running executable path."
	}
	dir := filepath.Dir(exePath)
	probe, err := os.CreateTemp(dir, ".myaaw-upd-check-*")
	if err != nil {
		return false, fmt.Sprintf("Install directory %s is not writable.", dir)
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)
	return true, ""
}

func (u *desktopUpdater) installDesktopUpdate(_ context.Context, downloadedPath, _ string, relaunch bool) error {
	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return errors.New("unable to determine running executable path")
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}

	if isWindowsNSISInstall(exePath) {
		return u.installWindowsNSIS(downloadedPath, exePath, relaunch)
	}
	return u.installWindowsPortable(downloadedPath, exePath, relaunch)
}

func (u *desktopUpdater) installWindowsNSIS(setupPath, exePath string, relaunch bool) error {
	installDir := filepath.Dir(exePath)
	if strings.ContainsAny(installDir, "\r\n\x00\"") {
		return errors.New("install directory contains unsupported characters")
	}

	relaunchVal := "0"
	if relaunch {
		relaunchVal = "1"
	}

	u.appendLog("Scheduling silent NSIS installer update...")
	cmd := exec.Command(
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle", "Hidden",
		"-Command", windowsNSISScript,
	)
	cmd.Env = append(
		os.Environ(),
		"MYAAW_UPD_PID="+strconv.Itoa(os.Getpid()),
		"MYAAW_UPD_SETUP="+setupPath,
		"MYAAW_UPD_DIR="+installDir,
		"MYAAW_UPD_EXE="+exePath,
		"MYAAW_UPD_RELAUNCH="+relaunchVal,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNewProcessGroup | winDetachedProcess,
	}
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to launch Windows update helper: %w", err)
	}
	return nil
}

func (u *desktopUpdater) installWindowsPortable(downloadedPath, exePath string, relaunch bool) error {
	stagePath := exePath + ".new"
	oldPath := exePath + ".old"

	u.appendLog("Replacing portable Myaaw executable...")
	if err := copyFileToPath(downloadedPath, stagePath); err != nil {
		return fmt.Errorf("failed to stage new executable: %w", err)
	}
	_ = os.Remove(downloadedPath)

	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		_ = os.Remove(stagePath)
		return fmt.Errorf("failed to move current executable aside: %w", err)
	}
	if err := os.Rename(stagePath, exePath); err != nil {
		_ = os.Rename(oldPath, exePath)
		_ = os.Remove(stagePath)
		return fmt.Errorf("failed to move updated executable into place: %w", err)
	}

	if !relaunch {
		return nil
	}

	u.appendLog("Scheduling relaunch...")
	cmd := exec.Command(
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle", "Hidden",
		"-Command", windowsPortableRelaunchScript,
	)
	cmd.Env = append(
		os.Environ(),
		"MYAAW_UPD_PID="+strconv.Itoa(os.Getpid()),
		"MYAAW_UPD_EXE="+exePath,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNewProcessGroup | winDetachedProcess,
	}
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil

	if err := cmd.Start(); err != nil {
		// Fallback to direct detached launch if PowerShell is unavailable.
		direct := exec.Command(exePath)
		direct.SysProcAttr = &syscall.SysProcAttr{
			CreationFlags: winCreateNewProcessGroup | winDetachedProcess,
		}
		if directErr := direct.Start(); directErr != nil {
			return fmt.Errorf("update installed, but failed to relaunch Myaaw: %w", directErr)
		}
	}
	return nil
}

func copyFileToPath(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}
