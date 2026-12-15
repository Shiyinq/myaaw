//go:build windows

package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

var (
	userPath     string
	userPathOnce sync.Once
)

// resolveUserPath on Windows simply returns os.Getenv("PATH").
// Windows services typically inherit the system PATH which already
// includes globally installed tools like Node.js.
func resolveUserPath() string {
	userPathOnce.Do(func() {
		userPath = os.Getenv("PATH")
	})
	return userPath
}

// ResolveCommand resolves a command name to its absolute path.
// On Windows, also checks common extensions (.exe, .cmd, .bat).
func ResolveCommand(command string) string {
	if filepath.IsAbs(command) {
		return command
	}

	// Try exec.LookPath first (uses current PATH)
	if resolved, err := exec.LookPath(command); err == nil {
		return resolved
	}

	return command
}

// UserEnv returns the current process environment as-is on Windows; services
// already inherit the system PATH.
func UserEnv() []string {
	return os.Environ()
}
