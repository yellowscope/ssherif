package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"ssherif/internal/config"
	"ssherif/internal/credentials"
	"ssherif/internal/session"
)

func fakeTmux(t *testing.T, list string) (script, logPath string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake tmux is a shell script")
	}
	dir := t.TempDir()
	state := filepath.Join(dir, "list")
	logPath = filepath.Join(dir, "log")
	if err := os.WriteFile(state, []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	script = filepath.Join(dir, "tmux")
	body := fmt.Sprintf(`#!/bin/sh
case "$*" in
  *list-sessions*) cat %q ;;
esac
printf '%%s\n' "$*" >> %q
exit 0
`, state, logPath)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return script, logPath
}

func stubTUIHandoff(t *testing.T) *string {
	t.Helper()
	old := openTUIAfterAttach
	t.Cleanup(func() { openTUIAfterAttach = old })
	var notice string
	openTUIAfterAttach = func(cfg *config.Config, cfgPath string, store credentials.Store, msg string) int {
		notice = msg
		return 0
	}
	return &notice
}

func TestFinishCLIAttachOpensTUIAfterDetach(t *testing.T) {
	script, _ := fakeTmux(t, "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n")
	mgr := session.NewManager(script, "test")
	oldHook := openTUIAfterAttach
	t.Cleanup(func() { openTUIAfterAttach = oldHook })
	var gotNotice string
	calls := 0
	openTUIAfterAttach = func(cfg *config.Config, cfgPath string, store credentials.Store, notice string) int {
		calls++
		gotNotice = notice
		return 7
	}

	cfg, path := config.New(), "/tmp/config.json"
	code := finishCLIAttach(mgr, "ssherif-web", "Web box", cfg, path, nil, 0)
	if code != 7 || calls != 1 {
		t.Fatalf("code=%d calls=%d", code, calls)
	}
	if gotNotice != "Detached from Web box." {
		t.Fatalf("notice = %q", gotNotice)
	}
}

func TestFinishCLIAttachReportsEndedSession(t *testing.T) {
	script, _ := fakeTmux(t, "")
	mgr := session.NewManager(script, "test")
	oldHook := openTUIAfterAttach
	t.Cleanup(func() { openTUIAfterAttach = oldHook })
	var gotNotice string
	openTUIAfterAttach = func(cfg *config.Config, cfgPath string, store credentials.Store, notice string) int {
		gotNotice = notice
		return 0
	}

	cfg, path := config.New(), "/tmp/config.json"
	if code := finishCLIAttach(mgr, "ssherif-web", "Web box", cfg, path, nil, 0); code != 0 {
		t.Fatalf("code = %d", code)
	}
	if gotNotice != "Session Web box ended." {
		t.Fatalf("notice = %q", gotNotice)
	}
}

func TestFinishCLIAttachSkipsTUIOnFailure(t *testing.T) {
	script, _ := fakeTmux(t, "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n")
	mgr := session.NewManager(script, "test")
	oldHook := openTUIAfterAttach
	t.Cleanup(func() { openTUIAfterAttach = oldHook })
	calls := 0
	openTUIAfterAttach = func(cfg *config.Config, cfgPath string, store credentials.Store, notice string) int {
		calls++
		return 0
	}

	cfg, path := config.New(), "/tmp/config.json"
	if code := finishCLIAttach(mgr, "ssherif-web", "Web box", cfg, path, nil, 3); code != 3 {
		t.Fatalf("code = %d, want 3", code)
	}
	if calls != 0 {
		t.Fatalf("TUI opened %d times after failed attach", calls)
	}
}

func TestOpenTUIAfterAttachSkipsNonTerminal(t *testing.T) {
	oldTerm := isInteractiveTerminal
	t.Cleanup(func() { isInteractiveTerminal = oldTerm })
	isInteractiveTerminal = func() bool { return false }

	oldHook := openTUIAfterAttach
	t.Cleanup(func() { openTUIAfterAttach = oldHook })
	if code := openTUIAfterAttach(config.New(), "/tmp/config.json", nil, "Detached from Web box."); code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
}

func TestRunSSHDetachReturnsToTUI(t *testing.T) {
	script, logPath := fakeTmux(t, "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n")
	notice := stubTUIHandoff(t)
	path, cfg := newTestConfig(t)
	cfg.Settings.SessionMode = config.SessionModeTmux
	cfg.Settings.TmuxBinary = script
	cfg.Settings.SessionSocket = "test"

	server := config.Server{ID: "web", DisplayName: "Web box", Host: "example.com", Username: "deploy"}
	if code := runSSH(cfg, path, server, exec.Command("true"), "Web box", false, false, nil); code != 0 {
		t.Fatalf("runSSH = %d", code)
	}
	if *notice != "Detached from Web box." {
		t.Fatalf("notice = %q", *notice)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "attach-session") {
		t.Fatalf("expected attach-session call, got:\n%s", log)
	}
}

func TestSessionsAttachDetachReturnsToTUI(t *testing.T) {
	script, _ := fakeTmux(t, "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n")
	notice := stubTUIHandoff(t)
	path, cfg := newTestConfig(t)
	cfg.Settings.TmuxBinary = script
	cfg.Settings.SessionSocket = "test"
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if code := sessionsAttach([]string{"--config", path, "ssherif-web"}, nil); code != 0 {
		t.Fatalf("sessionsAttach = %d", code)
	}
	if *notice != "Detached from Web box." {
		t.Fatalf("notice = %q", *notice)
	}
}
