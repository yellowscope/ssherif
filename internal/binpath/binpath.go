// Package binpath resolves configured executable names or paths so SSH and
// tmux share identical lookup and expansion rules.
package binpath

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Expand resolves ~, environment variables, and relative paths against
// baseDir. It does not verify that the result exists.
func Expand(value, baseDir string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("path is empty")
	}
	value = os.ExpandEnv(value)
	if value == "~" || strings.HasPrefix(value, "~/") || strings.HasPrefix(value, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		value = filepath.Join(home, value[1:])
	}
	if !filepath.IsAbs(value) {
		if strings.TrimSpace(baseDir) == "" {
			baseDir = "."
		}
		value = filepath.Join(baseDir, value)
	}
	return filepath.Clean(value), nil
}

// Resolve returns an executable path. Empty values fall back to fallback and
// are looked up in PATH; values containing a separator, ~, or $ are expanded
// against baseDir first. The returned path is verified to be executable.
func Resolve(value, baseDir, fallback string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		value = fallback
	}
	if explicitPath(value) {
		expanded, err := Expand(value, baseDir)
		if err != nil {
			return "", err
		}
		value = expanded
	}
	path, err := exec.LookPath(value)
	if err != nil {
		return "", fmt.Errorf("%q not found: %w", value, err)
	}
	return path, nil
}

func explicitPath(value string) bool {
	return strings.HasPrefix(value, "~") ||
		strings.ContainsAny(value, `/\`) ||
		strings.Contains(value, "$")
}
