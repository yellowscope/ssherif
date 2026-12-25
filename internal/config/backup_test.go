package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCreateBackupMissingConfigFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if _, err := CreateBackup(path); err == nil {
		t.Fatal("expected missing config to fail")
	}
}

func TestCreateBackupPreservesRawBytesAndListsNewestFirst(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	first := []byte("{\"version\":1}\n")
	if err := os.WriteFile(path, first, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	firstBackup, err := CreateBackup(path)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	if filepath.Dir(firstBackup) != BackupDir(path) {
		t.Fatalf("backup dir = %q, want %q", filepath.Dir(firstBackup), BackupDir(path))
	}
	got, err := os.ReadFile(firstBackup)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(got) != string(first) {
		t.Fatalf("backup bytes = %q, want %q", got, first)
	}
	if info, err := os.Stat(firstBackup); err != nil {
		t.Fatalf("stat backup: %v", err)
	} else if info.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode = %o, want 600", info.Mode().Perm())
	}

	time.Sleep(2 * time.Millisecond)
	second := []byte("{\"version\":1,\"settings\":{}}\n")
	if err := os.WriteFile(path, second, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	secondBackup, err := CreateBackup(path)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}

	backups, err := ListBackups(path)
	if err != nil {
		t.Fatalf("ListBackups: %v", err)
	}
	if len(backups) != 2 {
		t.Fatalf("backups = %v", backups)
	}
	if backups[0] != secondBackup || backups[1] != firstBackup {
		t.Fatalf("backups order = %v, want newest %s then %s", backups, secondBackup, firstBackup)
	}

	other := filepath.Join(dir, "other.json")
	if err := os.WriteFile(other, first, 0o600); err != nil {
		t.Fatalf("write other config: %v", err)
	}
	if _, err := CreateBackup(other); err != nil {
		t.Fatalf("CreateBackup other: %v", err)
	}
	backups, err = ListBackups(path)
	if err != nil {
		t.Fatalf("ListBackups: %v", err)
	}
	if len(backups) != 2 {
		t.Fatalf("other config backup leaked into list: %v", backups)
	}
}

func TestPruneBackupsKeepsRetentionLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	var created []string
	for i := 0; i < BackupRetention+2; i++ {
		backup, err := CreateBackup(path)
		if err != nil {
			t.Fatalf("CreateBackup %d: %v", i, err)
		}
		created = append(created, backup)
	}
	if err := PruneBackups(path); err != nil {
		t.Fatalf("PruneBackups: %v", err)
	}
	backups, err := ListBackups(path)
	if err != nil {
		t.Fatalf("ListBackups: %v", err)
	}
	if len(backups) != BackupRetention {
		t.Fatalf("backup count = %d, want %d", len(backups), BackupRetention)
	}
	for _, old := range created[:2] {
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Fatalf("old backup %s was not pruned", old)
		}
	}
	for _, kept := range created[2:] {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("new backup %s missing: %v", kept, err)
		}
	}
}
