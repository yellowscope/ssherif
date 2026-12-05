package config

import (
	"path/filepath"
	"testing"
)

func TestBinarySettingsDefaultEmpty(t *testing.T) {
	cfg := New()
	if cfg.Settings.SSHBinary != "" || cfg.Settings.TmuxBinary != "" {
		t.Fatalf("default binaries = %q, %q; want empty PATH lookup",
			cfg.Settings.SSHBinary, cfg.Settings.TmuxBinary)
	}
}

func TestNormalizeTrimsBinarySettings(t *testing.T) {
	cfg := New()
	cfg.Settings.SSHBinary = "  /usr/bin/ssh  "
	cfg.Settings.TmuxBinary = "\ttmux "

	changed, err := cfg.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if !changed {
		t.Fatal("expected changed=true")
	}
	if cfg.Settings.SSHBinary != "/usr/bin/ssh" {
		t.Fatalf("sshBinary = %q", cfg.Settings.SSHBinary)
	}
	if cfg.Settings.TmuxBinary != "tmux" {
		t.Fatalf("tmuxBinary = %q", cfg.Settings.TmuxBinary)
	}
}

func TestBinarySettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := New()
	cfg.Settings.SSHBinary = "~/bin/ssh"
	cfg.Settings.TmuxBinary = "/opt/tmux/bin/tmux"
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, created, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if created {
		t.Fatal("did not expect a newly created config")
	}
	if loaded.Settings.SSHBinary != cfg.Settings.SSHBinary {
		t.Fatalf("sshBinary = %q, want %q", loaded.Settings.SSHBinary, cfg.Settings.SSHBinary)
	}
	if loaded.Settings.TmuxBinary != cfg.Settings.TmuxBinary {
		t.Fatalf("tmuxBinary = %q, want %q", loaded.Settings.TmuxBinary, cfg.Settings.TmuxBinary)
	}
}

func TestValidateRejectsControlCharactersInBinaries(t *testing.T) {
	cfg := New()
	cfg.Settings.SSHBinary = "ssh\nother"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected an error for a multi-line sshBinary")
	}
}
