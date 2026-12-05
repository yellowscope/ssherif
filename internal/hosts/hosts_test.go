package hosts

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseKnownHosts(t *testing.T) {
	input := strings.Join([]string{
		"# hashed entries cannot be reversed",
		"github.com ssh-ed25519 AAAA",
		"example.com,1.2.3.4 ecdsa-sha2-nistp256 AAAA",
		"[db.internal]:2222 ssh-rsa AAAA",
		"|1|abc=|def= ssh-ed25519 AAAA",
		"*.wild.example ssh-ed25519 AAAA",
		"@revoked bad.example ssh-ed25519 AAAA",
		"example.com ssh-ed25519 AAAA",
	}, "\n")

	got := parseKnownHosts(strings.NewReader(input))
	want := []Entry{
		{DisplayName: "github.com", Host: "github.com", ResolvedHost: "github.com", Port: 22, Source: SourceKnownHosts},
		{DisplayName: "example.com", Host: "example.com", ResolvedHost: "example.com", Port: 22, Source: SourceKnownHosts},
		{DisplayName: "1.2.3.4", Host: "1.2.3.4", ResolvedHost: "1.2.3.4", Port: 22, Source: SourceKnownHosts},
		{DisplayName: "db.internal:2222", Host: "db.internal", ResolvedHost: "db.internal", Port: 2222, Source: SourceKnownHosts},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseKnownHosts() = %#v, want %#v", got, want)
	}
}

func TestParseSSHConfig(t *testing.T) {
	input := strings.Join([]string{
		"Host *",
		"  ServerAliveInterval 60",
		"",
		"Host prod prod-alias",
		"  HostName 10.0.0.5   # primary",
		"  User deploy",
		"  Port 2222",
		"",
		"Host bastion",
		"  HostName bastion.example.com",
		"",
		"Host *.internal !bad",
		"  User nobody",
		"",
		"Match host foo",
		"  User ignored",
		"",
		"Host db",
		"  HostName db.example.com",
		"  Port 2200",
	}, "\n")

	got := parseSSHConfig(strings.NewReader(input))
	want := []Entry{
		{DisplayName: "prod", Host: "prod", ResolvedHost: "10.0.0.5", Port: 2222, Username: "deploy", Source: SourceSSHConfig},
		{DisplayName: "bastion", Host: "bastion", ResolvedHost: "bastion.example.com", Port: 22, Source: SourceSSHConfig},
		{DisplayName: "db", Host: "db", ResolvedHost: "db.example.com", Port: 2200, Source: SourceSSHConfig},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseSSHConfig() = %#v, want %#v", got, want)
	}
}

func TestDiscoverInMergesSources(t *testing.T) {
	sshDir := t.TempDir()
	config := strings.Join([]string{
		"Host prod",
		"  HostName 10.0.0.5",
		"  User deploy",
	}, "\n")
	known := strings.Join([]string{
		"10.0.0.5 ssh-ed25519 AAAA",
		"prod ssh-ed25519 AAAA",
		"other.example ssh-ed25519 AAAA",
	}, "\n")
	if err := os.WriteFile(filepath.Join(sshDir, "config"), []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "known_hosts"), []byte(known), 0o600); err != nil {
		t.Fatalf("write known_hosts: %v", err)
	}

	got := DiscoverIn(sshDir)
	want := []Entry{
		{DisplayName: "prod", Host: "prod", ResolvedHost: "10.0.0.5", Port: 22, Username: "deploy", Source: SourceSSHConfig},
		{DisplayName: "other.example", Host: "other.example", ResolvedHost: "other.example", Port: 22, Source: SourceKnownHosts},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DiscoverIn() = %#v, want %#v", got, want)
	}
}

func TestDiscoverInMissingFiles(t *testing.T) {
	if got := DiscoverIn(t.TempDir()); len(got) != 0 {
		t.Fatalf("DiscoverIn(empty) = %#v, want empty", got)
	}
}
