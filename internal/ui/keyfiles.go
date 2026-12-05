package ui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// discoverSSHKeys returns likely private-key files in ~/.ssh using
// config-friendly "~/.ssh/..." paths. Missing or unreadable directories yield
// an empty list rather than an error.
func discoverSSHKeys() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	dir := filepath.Join(home, ".ssh")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	keys := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !isLikelyKeyFile(name) {
			continue
		}
		keys = append(keys, "~/.ssh/"+name)
	}
	sort.Strings(keys)
	return keys
}

func isLikelyKeyFile(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(name, ".") || strings.HasSuffix(lower, ".pub") {
		return false
	}
	switch lower {
	case "config", "agent", "environment", "rc", "random_seed":
		return false
	}
	if strings.HasPrefix(lower, "known_hosts") || strings.HasPrefix(lower, "authorized_keys") {
		return false
	}
	// Common editor backups and generated host-key artifacts.
	if strings.HasSuffix(lower, "~") || strings.HasSuffix(lower, ".bak") || strings.HasSuffix(lower, ".old") {
		return false
	}
	return true
}
