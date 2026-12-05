package ssh

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ssherif/internal/config"
)

func TestBuildCommand(t *testing.T) {
	dir := t.TempDir()
	b := &Builder{Binary: "ssh", SelfPath: "/tmp/ssherif"}
	server := config.Server{
		ID:          "s",
		DisplayName: "Server",
		Host:        "example.com",
		Port:        2222,
		Username:    "deploy",
		KeyPath:     "keys/id_ed25519",
		PasswordRef: "server/s",
	}
	cmd, err := b.Command(server, filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("Command: %v", err)
	}
	got := strings.Join(cmd.Args, " ")
	wantKey := filepath.Join(dir, "keys", "id_ed25519")
	for _, want := range []string{
		"ssh",
		"-p 2222",
		"-i " + wantKey,
		"-o IdentitiesOnly=yes",
		"deploy@example.com",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("args %q missing %q", got, want)
		}
	}

	env := envMap(cmd.Env)
	if env["SSHERIF_ASKPASS"] != "1" {
		t.Fatalf("SSHERIF_ASKPASS = %q", env["SSHERIF_ASKPASS"])
	}
	if env["SSHERIF_SECRET_REF"] != "server/s" {
		t.Fatalf("SSHERIF_SECRET_REF = %q", env["SSHERIF_SECRET_REF"])
	}
	if env["SSH_ASKPASS"] != "/tmp/ssherif" {
		t.Fatalf("SSH_ASKPASS = %q", env["SSH_ASKPASS"])
	}
	if env["SSH_ASKPASS_REQUIRE"] != "force" {
		t.Fatalf("SSH_ASKPASS_REQUIRE = %q", env["SSH_ASKPASS_REQUIRE"])
	}
}

func TestBuildCommandDefaults(t *testing.T) {
	b := &Builder{Binary: "ssh", SelfPath: "/tmp/ssherif"}
	cmd, err := b.Command(config.Server{Host: "h", Username: "u", Port: 22}, "/tmp/config.json")
	if err != nil {
		t.Fatalf("Command: %v", err)
	}
	got := strings.Join(cmd.Args, " ")
	if strings.Contains(got, "-p") {
		t.Fatalf("unexpected -p in %q", got)
	}
	if !strings.HasSuffix(got, "u@h") {
		t.Fatalf("target missing in %q", got)
	}
	if cmd.Env != nil {
		t.Fatalf("expected nil env without passwordRef")
	}
}

func TestNewBuilderUsesConfiguredBinary(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("Executable: %v", err)
	}
	b := NewBuilder(self, filepath.Join(t.TempDir(), "config.json"))
	if b.Err != nil {
		t.Fatalf("NewBuilder: %v", b.Err)
	}
	if b.Binary == "" {
		t.Fatal("expected a resolved binary")
	}
}

func TestNewBuilderReportsConfiguredBinary(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-ssh")
	b := NewBuilder(missing, filepath.Join(t.TempDir(), "config.json"))
	if b.Err == nil {
		t.Fatal("expected an error for a missing executable")
	}
	if !strings.Contains(b.Err.Error(), missing) {
		t.Fatalf("error %q does not name the configured binary", b.Err)
	}
}

func TestExpandPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSHERIF_TEST_KEY", "/tmp/some-key")
	base := t.TempDir()

	got, err := ExpandPath("~/keys/id", base)
	if err != nil {
		t.Fatalf("ExpandPath: %v", err)
	}
	if got != filepath.Join(home, "keys", "id") {
		t.Fatalf("tilde path = %q", got)
	}

	got, err = ExpandPath("$SSHERIF_TEST_KEY", base)
	if err != nil {
		t.Fatalf("ExpandPath: %v", err)
	}
	if got != "/tmp/some-key" {
		t.Fatalf("env path = %q", got)
	}

	got, err = ExpandPath("relative/key", base)
	if err != nil {
		t.Fatalf("ExpandPath: %v", err)
	}
	if got != filepath.Join(base, "relative", "key") {
		t.Fatalf("relative path = %q", got)
	}
}

func envMap(env []string) map[string]string {
	out := map[string]string{}
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			out[key] = value
		}
	}
	return out
}
