package main

import (
	"testing"

	"ssherif/internal/config"
)

func TestParseConnect(t *testing.T) {
	opts, handled, err := parseConnect([]string{"-i", "key", "user@host", "--save", "--group", "Work/Prod"})
	if err != nil {
		t.Fatalf("parseConnect: %v", err)
	}
	if !handled {
		t.Fatal("expected handled")
	}
	if opts.Target != "user@host" || opts.Identity != "key" || !opts.Save || opts.Group != "Work/Prod" {
		t.Fatalf("opts = %#v", opts)
	}

	opts, _, err = parseConnect([]string{"--port=2222", "host"})
	if err != nil {
		t.Fatalf("parseConnect port: %v", err)
	}
	if opts.Port != 2222 {
		t.Fatalf("port = %d", opts.Port)
	}

	if _, handled, err := parseConnect([]string{"--config", "x"}); err != nil || handled {
		t.Fatalf("config-only handled=%v err=%v", handled, err)
	}
	if _, _, err := parseConnect([]string{"--tmux", "--foreground", "host"}); err == nil {
		t.Fatal("expected conflicting mode error")
	}
	if _, _, err := parseConnect([]string{"host", "extra"}); err == nil {
		t.Fatal("expected too many arguments error")
	}
	if _, _, err := parseConnect([]string{"--bogus", "host"}); err == nil {
		t.Fatal("expected unknown option error")
	}
}

func TestSelectConnectionMode(t *testing.T) {
	cases := []struct {
		name          string
		mode          string
		forceTmux     bool
		foreground    bool
		tmuxAvailable bool
		want          string
		wantWarn      bool
	}{
		{name: "auto with tmux", mode: config.SessionModeAuto, tmuxAvailable: true, want: config.SessionModeTmux},
		{name: "auto without tmux", mode: config.SessionModeAuto, want: config.SessionModeSingle},
		{name: "single", mode: config.SessionModeSingle, tmuxAvailable: true, want: config.SessionModeSingle},
		{name: "tmux configured", mode: config.SessionModeTmux, tmuxAvailable: true, want: config.SessionModeTmux},
		{name: "force tmux available", mode: config.SessionModeSingle, forceTmux: true, tmuxAvailable: true, want: config.SessionModeTmux},
		{name: "force tmux missing", mode: config.SessionModeSingle, forceTmux: true, want: config.SessionModeSingle, wantWarn: true},
		{name: "foreground", mode: config.SessionModeTmux, foreground: true, tmuxAvailable: true, want: config.SessionModeSingle},
	}
	for _, tc := range cases {
		got, warn := selectConnectionMode(tc.mode, tc.forceTmux, tc.foreground, tc.tmuxAvailable)
		if got != tc.want || warn != tc.wantWarn {
			t.Fatalf("%s: mode=%q warn=%v, want %q/%v", tc.name, got, warn, tc.want, tc.wantWarn)
		}
	}
}

func TestPrepareAdhocSaveNew(t *testing.T) {
	path, cfg := newTestConfig(t)
	server, existing, err := prepareAdhocServer(cfg, path, "example.com", 22, "deploy", "/keys/id", connectOptions{
		Save:  true,
		Group: "Saved/Prod",
	})
	if err != nil {
		t.Fatalf("prepareAdhocServer: %v", err)
	}
	if existing {
		t.Fatal("expected a new server")
	}
	if server.ID == "" || server.DisplayName != "example.com" || server.Username != "deploy" {
		t.Fatalf("server = %#v", server)
	}
	if server.KeyPath != "/keys/id" || server.PasswordRef != "" {
		t.Fatalf("server auth = %#v", server)
	}

	loaded := reloadTestConfig(t, path)
	if len(loaded.Groups) != 1 || loaded.Groups[0].Name != "Saved" {
		t.Fatalf("groups = %#v", loaded.Groups)
	}
	prod := loaded.Groups[0].Subgroups
	if len(prod) != 1 || prod[0].Name != "Prod" || len(prod[0].Servers) != 1 {
		t.Fatalf("nested groups = %#v", prod)
	}
	saved := prod[0].Servers[0]
	if saved.Host != "example.com" || saved.Username != "deploy" || saved.KeyPath != "/keys/id" {
		t.Fatalf("saved server = %#v", saved)
	}
	if saved.PasswordRef != "" {
		t.Fatalf("password ref should be empty: %#v", saved)
	}
}

func TestPrepareAdhocExistingDoesNotOverwrite(t *testing.T) {
	path, cfg := newTestConfig(t)
	cfg.Servers = append(cfg.Servers, config.Server{
		ID:          "web",
		DisplayName: "Web",
		Host:        "example.com",
		Port:        22,
		Username:    "deploy",
		KeyPath:     "/old/key",
	})
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	server, existing, err := prepareAdhocServer(cfg, path, "example.com", 22, "deploy", "/new/key", connectOptions{
		Save:  true,
		Group: "Other",
	})
	if err != nil {
		t.Fatalf("prepareAdhocServer: %v", err)
	}
	if !existing {
		t.Fatal("expected existing server for connection")
	}
	if server.KeyPath != "/new/key" {
		t.Fatalf("connection key = %q", server.KeyPath)
	}

	loaded := reloadTestConfig(t, path)
	if len(loaded.Servers) != 1 || loaded.Servers[0].KeyPath != "/old/key" {
		t.Fatalf("saved config was modified: %#v", loaded.Servers)
	}
	if len(loaded.Groups) != 0 {
		t.Fatalf("unexpected groups created: %#v", loaded.Groups)
	}
}

func TestAdhocServerID(t *testing.T) {
	if got := adhocServerID("deploy", "db.example.com"); got != "cli-deploy-db-example-com" {
		t.Fatalf("id = %q", got)
	}
	if got := adhocServerID("", "example.com"); got != "cli-example-com" {
		t.Fatalf("id = %q", got)
	}
}

func TestFindReusableAndExact(t *testing.T) {
	cfg := config.New()
	cfg.Servers = []config.Server{
		{ID: "a", Host: "example.com", Port: 22, Username: "deploy"},
		{ID: "b", Host: "example.com", Port: 22},
	}
	if ref, ok := findReusableServer(cfg, "example.com", 22, ""); !ok || ref.Server.ID != "b" {
		t.Fatalf("empty user should prefer empty saved user: %#v %v", ref, ok)
	}
	if ref, ok := findReusableServer(cfg, "example.com", 22, "deploy"); !ok || ref.Server.ID != "a" {
		t.Fatalf("deploy match = %#v %v", ref, ok)
	}
	if _, ok := findExactServer(cfg, "example.com", 22, ""); !ok {
		t.Fatal("expected exact empty-user match")
	}
	if _, ok := findExactServer(cfg, "example.com", 2222, "deploy"); ok {
		t.Fatal("unexpected port match")
	}
}
