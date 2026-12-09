package main

import (
	"path/filepath"
	"testing"

	"ssherif/internal/config"
)

func newTestConfig(t *testing.T) (string, *config.Config) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	cfg, _, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return path, cfg
}

func reloadTestConfig(t *testing.T, path string) *config.Config {
	t.Helper()
	cfg, _, err := config.Load(path)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	return cfg
}
