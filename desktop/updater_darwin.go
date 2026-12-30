//go:build darwin

package main

import (
	"bytes"
	"context"
	"encoding/xml"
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

const darwinSwapScript = `
pid="$1"
target="$2"
staged="$3"
backup="$4"
dmg="$5"
relaunch="$6"

i=0
while kill -0 "$pid" 2>/dev/null; do
	i=$((i + 1))
	if [ "$i" -ge 300 ]; then
		break
	fi
	sleep 0.1
done

rm -rf "$backup"
if ! mv "$target" "$backup"; then
	rm -rf "$staged" "$dmg"
	exit 1
fi
if ! mv "$staged" "$target"; then
	mv "$backup" "$target" 2>/dev/null || true
	rm -rf "$staged" "$dmg"
	exit 1
fi
rm -rf "$backup" "$dmg"
if [ "$relaunch" = "1" ]; then
	open -n "$target"
fi
`

func cleanupStaleUpdateFiles() {
	bundlePath, err := findRunningAppBundle()
	if err != nil {
		return
	}
	parentDir := filepath.Dir(bundlePath)
	base := filepath.Base(bundlePath)
	entries, err := os.ReadDir(parentDir)
	if err != nil {
		return
	}
	newPrefix := "." + base + ".new."
	bakPrefix := "." + base + ".bak."
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, newPrefix) || strings.HasPrefix(name, bakPrefix) {
			_ = os.RemoveAll(filepath.Join(parentDir, name))
		}
	}
}

func platformDesktopAssetName() string {
	switch runtime.GOARCH {
	case "arm64", "amd64":
		return fmt.Sprintf("Myaaw-darwin-%s.dmg", runtime.GOARCH)
	default:
		return ""
	}
}

func findRunningAppBundle() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to resolve executable path: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	return appBundleFromExecutable(exePath)
}

func appBundleFromExecutable(exePath string) (string, error) {
	clean := filepath.Clean(exePath)
	macosDir := filepath.Dir(clean)
	contentsDir := filepath.Dir(macosDir)
	bundleDir := filepath.Dir(contentsDir)
	if filepath.Base(macosDir) != "MacOS" ||
		filepath.Base(contentsDir) != "Contents" ||
		!strings.HasSuffix(bundleDir, ".app") {
		return "", errors.New("executable is not inside a macOS .app bundle")
	}
	return bundleDir, nil
}

func validateAppBundlePath(bundlePath string) (bool, string) {
	clean := filepath.Clean(bundlePath)
	if strings.HasPrefix(clean, "/Volumes/") {
		return false, "Move Myaaw.app out of the disk image into /Applications before updating."
	}
	if strings.Contains(clean, "/AppTranslocation/") {
		return false, "Myaaw is running from a read-only translocated path. Move Myaaw.app to /Applications and relaunch."
	}
	parentDir := filepath.Dir(clean)
	if err := syscall.Access(parentDir, 0x2); err != nil {
		return false, fmt.Sprintf("Install directory %s is not writable.", parentDir)
	}
	return true, ""
}

func platformSelfUpdateCapability() (bool, string) {
	bundlePath, err := findRunningAppBundle()
	if err != nil {
		return false, "In-app updates require running Myaaw from an installed .app bundle (e.g. /Applications/Myaaw.app)."
	}
	return validateAppBundlePath(bundlePath)
}

func parseHdiutilMountPoint(plistXML []byte) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(plistXML))
	expectMountPoint := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("failed to parse hdiutil plist output: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "key":
			var keyName string
			if err := dec.DecodeElement(&keyName, &se); err != nil {
				return "", fmt.Errorf("failed to decode plist key: %w", err)
			}
			expectMountPoint = strings.TrimSpace(keyName) == "mount-point"
		case "string":
			if expectMountPoint {
				var mp string
				if err := dec.DecodeElement(&mp, &se); err != nil {
					return "", fmt.Errorf("failed to decode mount-point: %w", err)
				}
				mp = strings.TrimSpace(mp)
				if mp != "" {
					return mp, nil
				}
			}
			expectMountPoint = false
		default:
			if expectMountPoint {
				expectMountPoint = false
			}
		}
	}
	return "", errors.New("hdiutil plist output did not contain a mount-point")
}

func (u *desktopUpdater) installDesktopUpdate(ctx context.Context, dmgPath, _ string, relaunch bool) error {
	targetApp, err := findRunningAppBundle()
	if err != nil {
		return errors.New("in-app updates require running from an installed .app bundle")
	}
	if ok, reason := validateAppBundlePath(targetApp); !ok {
		return errors.New(reason)
	}

	u.appendLog("Mounting update disk image...")
	attachCmd := exec.CommandContext(ctx, "hdiutil", "attach", "-nobrowse", "-readonly", "-plist", dmgPath)
	plistOut, err := attachCmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return fmt.Errorf("failed to mount DMG: %s", sanitizeLogLine(string(exitErr.Stderr)))
		}
		return fmt.Errorf("failed to mount DMG: %w", err)
	}

	mountPoint, err := parseHdiutilMountPoint(plistOut)
	if err != nil {
		return err
	}

	detached := false
	detach := func() {
		if detached {
			return
		}
		detached = true
		_ = exec.Command("hdiutil", "detach", "-force", mountPoint).Run()
	}
	defer detach()

	srcApp := filepath.Join(mountPoint, "Myaaw.app")
	if info, statErr := os.Stat(srcApp); statErr != nil || !info.IsDir() {
		entries, readErr := os.ReadDir(mountPoint)
		if readErr != nil {
			return fmt.Errorf("failed to inspect mounted DMG: %w", readErr)
		}
		srcApp = ""
		for _, entry := range entries {
			if entry.IsDir() && strings.HasSuffix(entry.Name(), ".app") {
				srcApp = filepath.Join(mountPoint, entry.Name())
				break
			}
		}
		if srcApp == "" {
			return errors.New("mounted DMG does not contain a .app bundle")
		}
	}

	parentDir := filepath.Dir(targetApp)
	baseName := filepath.Base(targetApp)
	pid := os.Getpid()
	stagedApp := filepath.Join(parentDir, fmt.Sprintf(".%s.new.%d", baseName, pid))
	backupApp := filepath.Join(parentDir, fmt.Sprintf(".%s.bak.%d", baseName, pid))

	_ = os.RemoveAll(stagedApp)
	u.appendLog("Staging updated application bundle...")
	dittoCmd := exec.CommandContext(ctx, "ditto", srcApp, stagedApp)
	if out, err := dittoCmd.CombinedOutput(); err != nil {
		_ = os.RemoveAll(stagedApp)
		msg := sanitizeLogLine(string(out))
		if msg != "" {
			return fmt.Errorf("failed to copy updated app bundle: %s", msg)
		}
		return fmt.Errorf("failed to copy updated app bundle: %w", err)
	}

	expectedBin := filepath.Join(stagedApp, "Contents", "MacOS", "Myaaw")
	if info, err := os.Stat(expectedBin); err != nil || info.IsDir() {
		_ = os.RemoveAll(stagedApp)
		return errors.New("staged app bundle is missing Contents/MacOS/Myaaw")
	}

	// Detach DMG before spawning the replacement helper so the DMG file can be removed cleanly.
	detach()

	relaunchArg := "0"
	if relaunch {
		relaunchArg = "1"
	}

	u.appendLog("Scheduling atomic swap and relaunch...")
	helper := exec.Command(
		"/bin/sh",
		"-c",
		darwinSwapScript,
		"myaaw-updater",
		strconv.Itoa(pid),
		targetApp,
		stagedApp,
		backupApp,
		dmgPath,
		relaunchArg,
	)
	helper.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	helper.Stdin = nil
	helper.Stdout = nil
	helper.Stderr = nil

	if err := helper.Start(); err != nil {
		_ = os.RemoveAll(stagedApp)
		return fmt.Errorf("failed to launch update swap helper: %w", err)
	}
	return nil
}
