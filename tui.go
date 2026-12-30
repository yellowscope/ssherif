package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"

	"ssherif/internal/config"
	"ssherif/internal/credentials"
	"ssherif/internal/probe"
	"ssherif/internal/session"
	"ssherif/internal/ssh"
	"ssherif/internal/ui"
)

// runTUI starts the interactive SSHerif interface.
func runTUI(cfg *config.Config, cfgPath string, store credentials.Store, created bool, notice string) error {
	timeout := time.Duration(cfg.Settings.ProbeTimeoutMS) * time.Millisecond
	prober := probe.New(timeout, cfg.Settings.ProbeConcurrency)
	model := ui.New(ui.Options{
		Config:     cfg,
		ConfigPath: cfgPath,
		Created:    created,
		Notice:     notice,
		Store:      store,
		Prober:     prober,
		Builder:    ssh.NewBuilder(cfg.Settings.SSHBinary, cfgPath),
		Sessions:   session.Discover(cfg.Settings.TmuxBinary, cfgPath, cfg.Settings.SessionSocket),
	})
	_, err := tea.NewProgram(model).Run()
	return err
}

// isInteractiveTerminal gates the CLI-to-TUI handoff so piped or scripted
// invocations still exit normally.
var isInteractiveTerminal = func() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

// openTUIAfterAttach is replaced in tests to observe the CLI handoff without
// starting a Bubble Tea program.
var openTUIAfterAttach = func(cfg *config.Config, cfgPath string, store credentials.Store, notice string) int {
	if !isInteractiveTerminal() {
		return 0
	}
	if err := runTUI(cfg, cfgPath, store, false, notice); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	return 0
}

// finishCLIAttach handles the end of a tmux attach started from the command
// line. A successful detach returns to the TUI; failures keep their exit code.
func finishCLIAttach(mgr *session.Manager, name, label string, cfg *config.Config, cfgPath string, store credentials.Store, code int) int {
	if code != 0 {
		return code
	}
	if strings.TrimSpace(label) == "" {
		label = name
	}
	notice := fmt.Sprintf("Detached from %s.", label)
	if !sessionAlive(mgr, name) {
		notice = fmt.Sprintf("Session %s ended.", label)
	}
	return openTUIAfterAttach(cfg, cfgPath, store, notice)
}

func sessionAlive(mgr *session.Manager, name string) bool {
	if mgr == nil {
		return false
	}
	infos, err := mgr.List()
	if err != nil {
		return false
	}
	for _, info := range infos {
		if info.Name == name {
			return true
		}
	}
	return false
}
