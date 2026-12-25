package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BackupRetention is the number of timestamped config backups kept on disk.
const BackupRetention = 10

// BackupDir returns the directory holding backups for configPath.
func BackupDir(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "backups")
}

// CreateBackup saves the current raw bytes of configPath as a dated backup and
// returns the backup path. It does not prune older backups.
func CreateBackup(configPath string) (string, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("no config file at %s to back up", configPath)
		}
		return "", fmt.Errorf("read config: %w", err)
	}
	return createBackupData(configPath, data)
}

func createBackupData(configPath string, data []byte) (string, error) {
	dir := BackupDir(configPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	prefix := backupPrefix(configPath)
	base := time.Now().UTC().Format("20060102-150405.000000000")
	name := fmt.Sprintf("%s-%s.json", prefix, base)
	for n := 2; ; n++ {
		if _, err := os.Stat(filepath.Join(dir, name)); errors.Is(err, os.ErrNotExist) {
			break
		}
		name = fmt.Sprintf("%s-%s-%d.json", prefix, base, n)
	}
	path := filepath.Join(dir, name)
	if err := writeFileAtomic(path, data); err != nil {
		return "", fmt.Errorf("create backup: %w", err)
	}
	return path, nil
}

func backupPrefix(configPath string) string {
	base := filepath.Base(configPath)
	prefix := strings.TrimSuffix(base, filepath.Ext(base))
	if prefix == "" {
		return "config"
	}
	return prefix
}

// ListBackups returns backup paths for configPath, newest first.
func ListBackups(configPath string) ([]string, error) {
	dir := BackupDir(configPath)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read backups: %w", err)
	}
	prefix := backupPrefix(configPath) + "-"
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".json") {
			continue
		}
		names = append(names, name)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	paths := make([]string, 0, len(names))
	for _, name := range names {
		paths = append(paths, filepath.Join(dir, name))
	}
	return paths, nil
}

// PruneBackups keeps only the newest BackupRetention backups for configPath.
func PruneBackups(configPath string) error {
	backups, err := ListBackups(configPath)
	if err != nil {
		return err
	}
	if len(backups) <= BackupRetention {
		return nil
	}
	for _, path := range backups[BackupRetention:] {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("prune backup: %w", err)
		}
	}
	return nil
}
