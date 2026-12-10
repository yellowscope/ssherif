package main

import (
	"testing"

	"ssherif/internal/config"
)

func TestResolveSavedServer(t *testing.T) {
	cfg := config.New()
	cfg.Servers = []config.Server{
		{ID: "root", DisplayName: "Root", Host: "root.example.com", Port: 22},
	}
	cfg.Groups = []config.Group{
		{
			ID:   "prod",
			Name: "Prod",
			Servers: []config.Server{
				{ID: "web", DisplayName: "Web box", Host: "web.example.com", Port: 22},
				{ID: "db", DisplayName: "DB", Host: "db.example.com", Port: 22},
			},
		},
	}

	if ref, err := resolveSavedServer(cfg, "1"); err != nil || ref.Server.ID != "root" {
		t.Fatalf("index 1 = %#v err = %v", ref, err)
	}
	if ref, err := resolveSavedServer(cfg, "web"); err != nil || ref.Server.ID != "web" {
		t.Fatalf("id web = %#v err = %v", ref, err)
	}
	if ref, err := resolveSavedServer(cfg, "web BOX"); err != nil || ref.Server.ID != "web" {
		t.Fatalf("name = %#v err = %v", ref, err)
	}
	for _, arg := range []string{"0", "99", "missing"} {
		if _, err := resolveSavedServer(cfg, arg); err == nil {
			t.Fatalf("expected %q to fail", arg)
		}
	}

	cfg.Groups = append(cfg.Groups, config.Group{
		ID:      "other",
		Name:    "Other",
		Servers: []config.Server{{ID: "web-2", DisplayName: "Web box", Host: "web2.example.com", Port: 22}},
	})
	if _, err := resolveSavedServer(cfg, "Web box"); err == nil {
		t.Fatal("expected ambiguous name error")
	}
}

func TestResolveSavedServerUsesSortedIndexes(t *testing.T) {
	cfg := config.New()
	cfg.Servers = []config.Server{
		{ID: "z", DisplayName: "Zulu", Host: "z.example.com"},
		{ID: "a", DisplayName: "Alpha", Host: "a.example.com"},
	}
	cfg.Groups = []config.Group{{
		ID: "g", Name: "Group",
		Servers: []config.Server{{ID: "m", DisplayName: "Mike", Host: "m.example.com"}},
	}}

	for index, want := range map[string]string{"1": "a", "2": "z", "3": "m"} {
		ref, err := resolveSavedServer(cfg, index)
		if err != nil || ref.Server.ID != want {
			t.Fatalf("index %s = %#v err = %v, want %s", index, ref, err, want)
		}
	}
}

func TestServersAddSavesAndRejectsDuplicate(t *testing.T) {
	path, _ := newTestConfig(t)
	code := serversAdd([]string{
		"--config", path,
		"--name", "Web box",
		"--group", "Production/Web",
		"--tags", "prod,web",
		"--description", "primary",
		"-p", "2222",
		"deploy@example.com",
	})
	if code != 0 {
		t.Fatalf("serversAdd code = %d", code)
	}

	loaded := reloadTestConfig(t, path)
	refs := loaded.AllServers()
	if len(refs) != 1 {
		t.Fatalf("servers = %#v", refs)
	}
	ref := refs[0]
	if ref.Server.DisplayName != "Web box" || ref.Server.Host != "example.com" {
		t.Fatalf("server = %#v", ref.Server)
	}
	if ref.Server.Username != "deploy" || ref.Server.EffectivePort() != 2222 {
		t.Fatalf("server target = %#v", ref.Server)
	}
	if ref.Server.Description != "primary" || len(ref.Server.Tags) != 2 {
		t.Fatalf("metadata = %#v", ref.Server)
	}
	if ref.BreadcrumbString() != "Production / Web" {
		t.Fatalf("breadcrumb = %q", ref.BreadcrumbString())
	}
	if ref.Server.PasswordRef != "" {
		t.Fatalf("password ref should be empty: %#v", ref.Server)
	}

	code = serversAdd([]string{
		"--config", path,
		"--name", "Duplicate",
		"-p", "2222",
		"deploy@example.com",
	})
	if code == 0 {
		t.Fatal("expected duplicate add to fail")
	}
	if got := len(reloadTestConfig(t, path).AllServers()); got != 1 {
		t.Fatalf("servers after duplicate = %d", got)
	}
}

func TestFormatServerTarget(t *testing.T) {
	if got := formatServerTarget(config.Server{Host: "example.com", Port: 22}); got != "example.com" {
		t.Fatalf("target = %q", got)
	}
	if got := formatServerTarget(config.Server{Username: "deploy", Host: "example.com", Port: 2222}); got != "deploy@example.com:2222" {
		t.Fatalf("target = %q", got)
	}
}
