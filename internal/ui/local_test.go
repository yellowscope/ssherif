package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"ssherif/internal/agent"
	"ssherif/internal/config"
	"ssherif/internal/session"
)

func TestLocalShellRowInRootSearchAndCards(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.rebuildRows()
	last := m.rows[len(m.rows)-1]
	if last.Kind != RowLocal || last.Label != "Local shell" {
		t.Fatalf("local row should be last in root list: %#v", m.rows)
	}
	m.cursor = len(m.rows) - 1
	plain := ansi.Strip(m.render())
	for _, want := range []string{"Local shell", "local machine", "local tmux"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("local row render missing %q:\n%s", want, plain)
		}
	}

	m.mode = ModeSearch
	m.query = "local"
	m.rebuildRows()
	if len(m.rows) != 1 || m.rows[0].Kind != RowLocal || m.rows[0].Breadcrumb != "local machine" {
		t.Fatalf("local search rows = %#v", m.rows)
	}
}

func TestLocalShellConnectStartsLocalTmuxSession(t *testing.T) {
	m, logPath := sessionTestModel(t, "")
	m.width, m.height = 80, 24
	m.rebuildRows()
	m.cursor = len(m.rows) - 1
	t.Setenv("SHELL", "/bin/test-local-shell")

	updated, cmd := m.openSelection()
	m = updated.(Model)
	if cmd == nil {
		t.Fatalf("local connect returned no attach cmd (err=%q)", m.errMsg)
	}
	if m.errMsg != "" {
		t.Fatalf("unexpected error: %q", m.errMsg)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	calls := string(data)
	for _, want := range []string{
		"new-session -d -s ssherif-local",
		"/bin/test-local-shell",
		"@ssherif_kind local",
		"@ssherif_label Local shell",
		"@ssherif_target local",
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("tmux calls missing %q:\n%s", want, calls)
		}
	}
	if strings.Contains(calls, "ssh ") {
		t.Fatalf("local shell must not invoke ssh:\n%s", calls)
	}
}

func TestLocalShellReusesExistingSessionPicker(t *testing.T) {
	list := "ssherif-local\t0\t@local\tLocal shell\tlocal\t1700000000\tlocal\n"
	m, _ := sessionTestModel(t, list)
	m.width, m.height = 80, 24
	m.rebuildRows()
	m.cursor = len(m.rows) - 1
	updated, _ := m.openSelection()
	m = updated.(Model)
	if m.mode != ModeSessionChoice || m.sessionChoice == nil {
		t.Fatalf("expected session picker, mode=%v choice=%#v err=%q", m.mode, m.sessionChoice, m.errMsg)
	}
	if m.sessionChoice.ServerID != session.LocalServerID || len(m.sessionChoice.Sessions) != 1 {
		t.Fatalf("local picker = %#v", m.sessionChoice)
	}
	// Choosing New session must create another local-kind session.
	updated, _ = m.updateSessionChoice(press("down"))
	m = updated.(Model)
	updated, cmd := m.updateSessionChoice(press("enter"))
	m = updated.(Model)
	if cmd == nil || m.sessionChoice != nil {
		t.Fatalf("new local session: cmd=%v choice=%#v", cmd, m.sessionChoice)
	}
}

func TestLocalShellRequiresTmux(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.rebuildRows()
	m.cursor = len(m.rows) - 1
	updated, _ := m.openSelection()
	m = updated.(Model)
	if !strings.Contains(m.errMsg, "tmux") {
		t.Fatalf("tmux guidance missing: %q", m.errMsg)
	}
}

func TestLocalRowEditDeletePasswordGuidance(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.rebuildRows()
	m.cursor = len(m.rows) - 1
	updated, _ := m.openEditSelection()
	m = updated.(Model)
	if !strings.Contains(m.errMsg, "built in") {
		t.Fatalf("edit guidance = %q", m.errMsg)
	}
	m.errMsg = ""
	updated, _ = m.openDeleteConfirm()
	m = updated.(Model)
	if !strings.Contains(m.errMsg, "built in") || m.confirm != nil {
		t.Fatalf("delete guidance = %q confirm=%#v", m.errMsg, m.confirm)
	}
	m.errMsg = ""
	updated, _ = m.startPasswordPrompt()
	m = updated.(Model)
	if !strings.Contains(m.errMsg, "no password") {
		t.Fatalf("password guidance = %q", m.errMsg)
	}
}

func TestLocalSessionBadge(t *testing.T) {
	list := "ssherif-local\t0\t@local\tLocal shell\tlocal\t1700000000\tlocal\n" +
		"ssherif-ai-local\t0\t@local\tLocal shell\tlocal\t1700000100\tai\n"
	m, _ := sessionTestModel(t, list)
	m.width, m.height = 80, 24
	updated, _ := m.openSessions()
	m = updated.(Model)
	plain := ansi.Strip(m.render())
	if !strings.Contains(plain, "[local]") || !strings.Contains(plain, "[AI]") {
		t.Fatalf("local/AI badges missing:\n%s", plain)
	}
}

func TestLocalAIOpensAgainstLocalMachineWithoutSSHBuilder(t *testing.T) {
	m, _ := sessionTestModel(t, "")
	m.width, m.height = 80, 24
	m.rebuildRows()
	m.cursor = len(m.rows) - 1
	m.cfg.Settings.AIBaseURL = "http://127.0.0.1:9/v1"
	m.cfg.Settings.AIModel = "test-model"
	m.cfg.Settings.AIKeyRef = config.DefaultAIKeyRef
	m.store = &fakeStore{secrets: map[string]string{config.DefaultAIKeyRef: "test-key"}}
	m.builder = nil // local AI must not require an SSH builder

	updated, cmd := m.Update(press("ctrl+y"))
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil {
		t.Fatalf("local AI did not open: mode=%v ai=%#v err=%q", m.mode, m.ai, m.errMsg)
	}
	if m.ai.serverID != session.LocalServerID || m.ai.serverName != session.LocalDisplayName || m.ai.target != "local machine" {
		t.Fatalf("local AI target = id=%q name=%q target=%q", m.ai.serverID, m.ai.serverName, m.ai.target)
	}
	if !strings.Contains(ansi.Strip(m.render()), "AI Assistant · Local shell") {
		t.Fatalf("local AI modal label missing:\n%s", ansi.Strip(m.render()))
	}
	if m.ai.preparer == nil || cmd == nil {
		t.Fatalf("expected real local session preparer: preparer=%#v cmd=%v", m.ai.preparer, cmd)
	}
}

func TestLocalAIUsesInjectedExecutorWithLocalServer(t *testing.T) {
	m, _ := sessionTestModel(t, "")
	m.width, m.height = 80, 24
	m.rebuildRows()
	m.cursor = len(m.rows) - 1
	m.cfg.Settings.AIBaseURL = "http://127.0.0.1:9/v1"
	m.cfg.Settings.AIModel = "test-model"
	m.cfg.Settings.AIKeyRef = config.DefaultAIKeyRef
	m.store = &fakeStore{secrets: map[string]string{config.DefaultAIKeyRef: "test-key"}}
	var gotServer config.Server
	client := &fakeAIClient{}
	exec := &fakeAIExecutor{}
	m.aiClientFactory = func(cfg *config.Config, apiKey string) agent.Client { return client }
	m.aiExecutorFactory = func(server config.Server) (agent.Executor, error) {
		gotServer = server
		return exec, nil
	}
	updated, _ := m.Update(press("ctrl+y"))
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil {
		t.Fatalf("local AI open failed: mode=%v ai=%#v err=%q", m.mode, m.ai, m.errMsg)
	}
	if gotServer.ID != session.LocalServerID || gotServer.DisplayName != session.LocalDisplayName {
		t.Fatalf("executor server = %#v", gotServer)
	}
	if m.ai.phase != aiPhaseIdle {
		t.Fatalf("phase = %v, want idle", m.ai.phase)
	}
	// Prompt submission works against the local target.
	m, msg := submitAIPrompt(t, m, "check disk")
	if msg == nil {
		t.Fatal("expected result message")
	}
	m, _ = advanceAI(t, m, msg)
	if m.ai.phase != aiPhaseIdle || !strings.Contains(ansi.Strip(m.render()), "done") {
		t.Fatalf("local AI turn failed: phase=%v err=%q", m.ai.phase, m.ai.err)
	}
}
