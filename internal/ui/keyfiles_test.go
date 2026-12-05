package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDiscoverSSHKeys(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	for _, name := range []string{
		"id_ed25519",
		"id_ed25519.pub",
		"id_rsa",
		"work.pem",
		"config",
		"known_hosts",
		"known_hosts.old",
		"authorized_keys",
		".keep",
		"backup.bak",
	} {
		if err := os.WriteFile(filepath.Join(sshDir, name), []byte("x"), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	got := discoverSSHKeys()
	want := []string{"~/.ssh/id_ed25519", "~/.ssh/id_rsa", "~/.ssh/work.pem"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("discoverSSHKeys() = %#v, want %#v", got, want)
	}
}

func TestKeyPathAutocomplete(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "id_ed25519"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	form := newServerForm(nil, nil, 100)
	form.Auth = authKey
	form.Focus = serverFieldKeyPath
	input := &form.Fields[serverFieldKeyPath].Input
	input.SetValue("~/.ssh/id_")
	if got := input.CurrentSuggestion(); got != "~/.ssh/id_ed25519" {
		t.Fatalf("suggestion = %q", got)
	}
	if !form.canCompleteKeyPath() {
		t.Fatal("expected key path completion to be available")
	}

	input.SetValue("~/.ssh/id_ed25519")
	if form.canCompleteKeyPath() {
		t.Fatal("completion should not be offered when the value already matches")
	}
}
