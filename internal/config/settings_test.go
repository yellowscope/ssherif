package config

import (
	"os"
	"path/filepath"
	"strings"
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

func TestAIAuditLogDefaultsOnAndCanBeDisabled(t *testing.T) {
	if cfg := New(); !cfg.Settings.AIAuditLog {
		t.Fatal("new config should enable AI audit log by default")
	}
	// Old config without aiAuditLog defaults to on.
	oldJSON := []byte(`{"version":1,"settings":{"probeMode":"tcp","probeTimeoutMs":1500,"probeConcurrency":8,"sessionMode":"auto","sessionSocket":"ssherif","keyStyle":"ctrl","typeToSearch":"auto"},"groups":[]}`)
	cfg, err := Parse(oldJSON)
	if err != nil {
		t.Fatalf("Parse old config: %v", err)
	}
	if !cfg.Settings.AIAuditLog {
		t.Fatal("omitted aiAuditLog should default to true")
	}
	// Explicit false must survive round trip.
	path := filepath.Join(t.TempDir(), "config.json")
	cfg.Settings.AIAuditLog = false
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"aiAuditLog": false`) {
		t.Fatalf("saved config should include explicit false:\n%s", data)
	}
	loaded, _, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Settings.AIAuditLog {
		t.Fatal("explicit false aiAuditLog was not preserved")
	}
}

func TestAISettingsNormalizeValidateAndRoundTrip(t *testing.T) {
	cfg := New()
	if cfg.Settings.AIKeyRef != DefaultAIKeyRef {
		t.Fatalf("default aiKeyRef = %q, want %q", cfg.Settings.AIKeyRef, DefaultAIKeyRef)
	}
	cfg.Settings.AIBaseURL = "  https://api.example.test/v1/  "
	cfg.Settings.AIModel = "  model-x  "
	cfg.Settings.AIKeyRef = "  ai:custom  "
	cfg.Settings.AIAutoApproveReadOnly = true
	changed, err := cfg.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if !changed {
		t.Fatal("expected changed=true")
	}
	if cfg.Settings.AIBaseURL != "https://api.example.test/v1" || cfg.Settings.AIModel != "model-x" || cfg.Settings.AIKeyRef != "ai:custom" {
		t.Fatalf("normalized AI settings = %#v", cfg.Settings)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, _, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Settings.AIBaseURL != cfg.Settings.AIBaseURL ||
		loaded.Settings.AIModel != cfg.Settings.AIModel ||
		loaded.Settings.AIKeyRef != cfg.Settings.AIKeyRef ||
		!loaded.Settings.AIAutoApproveReadOnly {
		t.Fatalf("round trip AI settings = %#v", loaded.Settings)
	}

	bad := New()
	bad.Settings.AIBaseURL = "ftp://example.test/v1"
	bad.Settings.AIModel = "m"
	if err := bad.Validate(); err == nil {
		t.Fatal("expected invalid aiBaseUrl error")
	}
	partial := New()
	partial.Settings.AIBaseURL = "https://api.example.test/v1"
	if err := partial.Validate(); err == nil {
		t.Fatal("expected partial AI settings error")
	}
	emptyRef := New()
	emptyRef.Settings.AIKeyRef = " "
	if err := emptyRef.Validate(); err == nil {
		t.Fatal("expected empty aiKeyRef error")
	}
}
