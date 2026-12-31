package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"ssherif/internal/agent"
	"ssherif/internal/config"
	"ssherif/internal/llm"
	"ssherif/internal/session"
)

type fakeAIClient struct {
	responses []llm.Message
	errQueue  []error
	calls     int
}

func (f *fakeAIClient) Chat(ctx context.Context, messages []llm.Message, tools []llm.Tool) (llm.Message, error) {
	f.calls++
	if len(f.errQueue) > 0 {
		err := f.errQueue[0]
		f.errQueue = f.errQueue[1:]
		if err != nil {
			return llm.Message{}, err
		}
	}
	if len(f.responses) == 0 {
		return llm.Message{Role: "assistant", Content: "done"}, nil
	}
	resp := f.responses[0]
	f.responses = f.responses[1:]
	return resp, nil
}

type fakeAIExecutor struct {
	sessions []session.Info
	outputs  map[string]string
	cmds     []string
}

func (f *fakeAIExecutor) ListSessions() ([]session.Info, error) {
	return f.sessions, nil
}

func (f *fakeAIExecutor) RunCommand(ctx context.Context, command string) (string, error) {
	f.cmds = append(f.cmds, command)
	if out, ok := f.outputs[command]; ok {
		return out, nil
	}
	return "ok", nil
}

func aiOverlayModel(t *testing.T, list string, client *fakeAIClient, exec *fakeAIExecutor) Model {
	t.Helper()
	m, _ := sessionTestModel(t, list)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()
	m.cfg.Settings.AIBaseURL = "http://127.0.0.1:9/v1"
	m.cfg.Settings.AIModel = "test-model"
	m.cfg.Settings.AIKeyRef = config.DefaultAIKeyRef
	m.store = &fakeStore{secrets: map[string]string{config.DefaultAIKeyRef: "test-key"}}
	m.aiClientFactory = func(cfg *config.Config, apiKey string) agent.Client {
		return client
	}
	m.aiExecutorFactory = func(server config.Server) (agent.Executor, error) {
		return exec, nil
	}
	return m
}

func TestAIUnconfiguredShowsGuidance(t *testing.T) {
	m, _ := sessionTestModel(t, "")
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()
	updated, _ := m.updateBrowse(press("ctrl+y"))
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("mode = %v, want browse", m.mode)
	}
	if !strings.Contains(m.errMsg, "AI is not configured") {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
	if !strings.Contains(m.errMsg, "ai:api-key") {
		t.Fatalf("errMsg should mention default key ref: %q", m.errMsg)
	}

	// tmux unavailable guidance
	m2 := testModel(t)
	m2.width, m2.height = 80, 24
	m2.path = []string{"prod"}
	m2.cursor = 1
	m2.rebuildRows()
	m2.cfg.Settings.AIBaseURL = "http://127.0.0.1:9/v1"
	m2.cfg.Settings.AIModel = "m"
	updated, _ = m2.updateBrowse(press("ctrl+y"))
	m2 = updated.(Model)
	if !strings.Contains(m2.errMsg, "tmux") {
		t.Fatalf("tmux guidance errMsg = %q", m2.errMsg)
	}
}

func TestAIMissingKeyShowsGuidance(t *testing.T) {
	m, _ := sessionTestModel(t, "")
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()
	m.cfg.Settings.AIBaseURL = "http://127.0.0.1:9/v1"
	m.cfg.Settings.AIModel = "m"
	m.store = &fakeStore{}
	t.Setenv("SSHERIF_AI_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	updated, _ := m.updateBrowse(press("ctrl+y"))
	m = updated.(Model)
	if !strings.Contains(m.errMsg, "API key not found") || !strings.Contains(m.errMsg, "ai:api-key") {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
}

func TestAIOverlayPromptApprovalAndFinal(t *testing.T) {
	client := &fakeAIClient{responses: []llm.Message{
		{
			Role: "assistant",
			ToolCalls: []llm.ToolCall{{
				ID: "c1", Type: "function",
				Function: llm.ToolCallFunction{Name: "run_command", Arguments: `{"command":"df -h"}`},
			}},
		},
		{Role: "assistant", Content: "Disk looks healthy."},
	}}
	exec := &fakeAIExecutor{outputs: map[string]string{"df -h": "Filesystem Use%\n/dev/sda1 50%"}}
	m := aiOverlayModel(t, "", client, exec)

	updated, _ := m.Update(press("ctrl+y"))
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil {
		t.Fatalf("mode=%v ai=%#v err=%q", m.mode, m.ai, m.errMsg)
	}
	if !strings.Contains(ansi.Strip(m.render()), "AI Assistant · Web") {
		t.Fatalf("overlay render missing title:\n%s", ansi.Strip(m.render()))
	}

	m.ai.input.SetValue("check disk space")
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.ai.phase != aiPhaseWaiting || cmd == nil {
		t.Fatalf("phase=%v cmd=%v", m.ai.phase, cmd)
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseApproval || m.ai.approval == nil {
		t.Fatalf("phase=%v approval=%#v", m.ai.phase, m.ai.approval)
	}
	if m.ai.approval.Command != "df -h" || !m.ai.approval.ReadOnly {
		t.Fatalf("approval = %#v", m.ai.approval)
	}
	plain := ansi.Strip(m.render())
	for _, want := range []string{"Approval required", "df -h", "Approve", "Deny", "Edit", "Always"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("approval overlay missing %q:\n%s", want, plain)
		}
	}
	if len(exec.cmds) != 0 {
		t.Fatalf("command ran before approval: %#v", exec.cmds)
	}

	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.ai.phase != aiPhaseWaiting || cmd == nil {
		t.Fatalf("after approve phase=%v cmd=%v", m.ai.phase, cmd)
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseIdle {
		t.Fatalf("phase = %v, want idle (err=%q)", m.ai.phase, m.ai.err)
	}
	if len(exec.cmds) != 1 || exec.cmds[0] != "df -h" {
		t.Fatalf("cmds = %#v", exec.cmds)
	}
	if client.calls != 2 {
		t.Fatalf("llm calls = %d, want 2", client.calls)
	}
	plain = ansi.Strip(m.render())
	if !strings.Contains(plain, "Disk looks healthy.") {
		t.Fatalf("final transcript missing:\n%s", plain)
	}

	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != ModeBrowse || m.ai != nil {
		t.Fatalf("esc close: mode=%v ai=%#v", m.mode, m.ai)
	}
}

func TestAIOverlayDenyEditAndAlways(t *testing.T) {
	newApprovalModel := func(t *testing.T, cmd string) (Model, *fakeAIClient, *fakeAIExecutor) {
		t.Helper()
		client := &fakeAIClient{responses: []llm.Message{
			{
				Role: "assistant",
				ToolCalls: []llm.ToolCall{{
					ID: "c1", Type: "function",
					Function: llm.ToolCallFunction{Name: "run_command", Arguments: `{"command":` + `"` + cmd + `"` + `}`},
				}},
			},
			{Role: "assistant", Content: "ok"},
		}}
		exec := &fakeAIExecutor{outputs: map[string]string{cmd: "ok", "ls -la": "total 0"}}
		m := aiOverlayModel(t, "", client, exec)
		updated, _ := m.Update(press("ctrl+y"))
		m = updated.(Model)
		m.ai.input.SetValue("go")
		updated, cmdRun := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		m = updated.(Model)
		updated, _ = m.Update(cmdRun())
		m = updated.(Model)
		if m.ai.phase != aiPhaseApproval {
			t.Fatalf("phase = %v, want approval (err=%q)", m.ai.phase, m.ai.err)
		}
		return m, client, exec
	}

	// Deny sends a denial to the model and returns to idle.
	m, client, exec := newApprovalModel(t, "df -h")
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if len(exec.cmds) != 0 {
		t.Fatalf("denied command ran: %#v", exec.cmds)
	}
	if client.calls != 2 || m.ai.phase != aiPhaseIdle {
		t.Fatalf("calls=%d phase=%v", client.calls, m.ai.phase)
	}

	// Edit lets the user modify the approved command.
	m, _, exec = newApprovalModel(t, "ls")
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.ai.phase != aiPhaseEditing {
		t.Fatalf("phase = %v, want editing", m.ai.phase)
	}
	m.ai.editInput.SetValue("ls -la")
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if len(exec.cmds) != 1 || exec.cmds[0] != "ls -la" {
		t.Fatalf("edited command cmds = %#v", exec.cmds)
	}

	// Always turns on read-only auto-approval and saves the config.
	m, _, exec = newApprovalModel(t, "df -h")
	for i := 0; i < 3; i++ {
		updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		m = updated.(Model)
	}
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if !m.cfg.Settings.AIAutoApproveReadOnly || !m.ai.engine.AutoApproveReadOnly() {
		t.Fatalf("Always did not enable auto-approve: cfg=%v engine=%v",
			m.cfg.Settings.AIAutoApproveReadOnly, m.ai.engine.AutoApproveReadOnly())
	}
	if len(exec.cmds) != 1 || exec.cmds[0] != "df -h" {
		t.Fatalf("Always current command cmds = %#v", exec.cmds)
	}
	loaded, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !loaded.Settings.AIAutoApproveReadOnly {
		t.Fatal("aiAutoApproveReadOnly was not persisted")
	}
}

func TestAIOpenFromSessionsAndWatch(t *testing.T) {
	list := "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n"
	client := &fakeAIClient{}
	exec := &fakeAIExecutor{}
	m := aiOverlayModel(t, list, client, exec)

	updated, _ := m.openSessions()
	m = updated.(Model)
	updated, _ = m.updateSessions(press("ctrl+y"))
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil || m.ai.returnMode != ModeSessions {
		t.Fatalf("mode=%v ai=%#v return=%v", m.mode, m.ai, func() Mode {
			if m.ai == nil {
				return -1
			}
			return m.ai.returnMode
		}())
	}
	updated, cmd := m.updateAI(press("ctrl+o"))
	m = updated.(Model)
	if cmd == nil || !strings.Contains(m.notice, "Attached") {
		t.Fatalf("watch did not attach: cmd=%v notice=%q err=%q", cmd, m.notice, m.errMsg)
	}
	updated, _ = m.updateAI(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil || !m.ai.closeConfirm {
		t.Fatalf("esc should open close confirmation: mode=%v ai=%#v", m.mode, m.ai)
	}
	plain := ansi.Strip(m.render())
	for _, want := range []string{"Close AI Assistant?", "Close AI session and close", "Keep AI session running and close", "Stay in AI Assistant"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("close confirm missing %q:\n%s", want, plain)
		}
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeSessions || m.ai != nil {
		t.Fatalf("close from sessions: mode=%v ai=%#v", m.mode, m.ai)
	}
}

func aiCloseTestModel(t *testing.T, list string) (Model, string) {
	t.Helper()
	m, logPath := sessionTestModel(t, list)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()
	m.cfg.Settings.AIBaseURL = "http://127.0.0.1:9/v1"
	m.cfg.Settings.AIModel = "test-model"
	m.cfg.Settings.AIKeyRef = config.DefaultAIKeyRef
	m.store = &fakeStore{secrets: map[string]string{config.DefaultAIKeyRef: "test-key"}}
	client := &fakeAIClient{}
	exec := &fakeAIExecutor{}
	m.aiClientFactory = func(cfg *config.Config, apiKey string) agent.Client { return client }
	m.aiExecutorFactory = func(server config.Server) (agent.Executor, error) { return exec, nil }
	return m, logPath
}

func TestAICloseConfirmDefaultClosesOnlyAISession(t *testing.T) {
	list := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tuser\n" +
		"ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000100\tai\n"
	m, logPath := aiCloseTestModel(t, list)
	updated, _ := m.Update(press("ctrl+y"))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil || !m.ai.closeConfirm || m.ai.closeCursor != 0 {
		t.Fatalf("close confirm state: mode=%v ai=%#v", m.mode, m.ai)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeBrowse || m.ai != nil {
		t.Fatalf("default close result: mode=%v ai=%#v", m.mode, m.ai)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "kill-session -t ssherif-ai-web") {
		t.Fatalf("expected AI session kill, log:\n%s", log)
	}
	if strings.Contains(string(log), "kill-session -t ssherif-web") {
		t.Fatalf("normal user session must not be killed:\n%s", log)
	}
}

func TestAICloseConfirmKeepAndStay(t *testing.T) {
	list := "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000100\tai\n"
	m, logPath := aiCloseTestModel(t, list)
	updated, _ := m.Update(press("ctrl+y"))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	if !m.ai.closeConfirm {
		t.Fatal("expected close confirmation")
	}

	// Esc on the confirmation stays in the overlay.
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil || m.ai.closeConfirm {
		t.Fatalf("esc stay state: mode=%v ai=%#v", m.mode, m.ai)
	}

	// Keep running and close does not kill the session.
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	if m.ai.closeCursor != 1 {
		t.Fatalf("cursor = %d, want Keep running", m.ai.closeCursor)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeBrowse || m.ai != nil {
		t.Fatalf("keep close result: mode=%v ai=%#v", m.mode, m.ai)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "kill-session") {
		t.Fatalf("keep running should not kill session:\n%s", log)
	}

	// Stay option cancels the dialog and keeps the overlay.
	m, _ = aiCloseTestModel(t, list)
	updated, _ = m.Update(press("ctrl+y"))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	if m.ai.closeCursor != 2 {
		t.Fatalf("cursor = %d, want Stay", m.ai.closeCursor)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil || m.ai.closeConfirm {
		t.Fatalf("stay result: mode=%v ai=%#v", m.mode, m.ai)
	}
}

func TestAICloseConfirmNoLiveSessionClosesImmediately(t *testing.T) {
	m := openAIOverlay(t, aiOverlayModel(t, "", &fakeAIClient{}, &fakeAIExecutor{}))
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != ModeBrowse || m.ai != nil {
		t.Fatalf("no-session close should be immediate: mode=%v ai=%#v", m.mode, m.ai)
	}
}

func TestAICloseConfirmKillErrorStaysInline(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	logPath := filepath.Join(dir, "log")
	script := filepath.Join(dir, "tmux")
	if err := os.WriteFile(state, []byte("ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000100\tai\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	body := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logPath + "\ncase \"$*\" in\n  *list-sessions*) cat " + state + " ;;\n  *kill-session*) exit 1 ;;\nesac\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()
	m.cfg.Settings.AIBaseURL = "http://127.0.0.1:9/v1"
	m.cfg.Settings.AIModel = "test-model"
	m.cfg.Settings.AIKeyRef = config.DefaultAIKeyRef
	m.store = &fakeStore{secrets: map[string]string{config.DefaultAIKeyRef: "test-key"}}
	m.sessions = session.NewManager(script, "test")
	m.sessionMode = config.SessionModeTmux
	m.aiClientFactory = func(cfg *config.Config, apiKey string) agent.Client { return &fakeAIClient{} }
	m.aiExecutorFactory = func(server config.Server) (agent.Executor, error) { return &fakeAIExecutor{}, nil }
	updated, _ := m.Update(press("ctrl+y"))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil || m.ai.closeConfirm {
		t.Fatalf("kill error state: mode=%v ai=%#v", m.mode, m.ai)
	}
	if !strings.Contains(m.ai.err, "Could not close AI session") || !strings.Contains(ansi.Strip(m.render()), "Could not close AI session") {
		t.Fatalf("kill error not shown inline: err=%q\n%s", m.ai.err, ansi.Strip(m.render()))
	}
}

func TestAISessionsBadgeAndExcludedFromPicker(t *testing.T) {
	list := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tuser\n" +
		"ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000100\tai\n"
	m, _ := sessionTestModel(t, list)
	m.width, m.height = 80, 24
	updated, _ := m.openSessions()
	m = updated.(Model)
	plain := ansi.Strip(m.render())
	if !strings.Contains(plain, "[AI]") {
		t.Fatalf("sessions screen missing AI badge:\n%s", plain)
	}
	if got := m.sessions.ForServer("web"); len(got) != 1 || got[0].IsAI() {
		t.Fatalf("ForServer = %#v, AI session should be excluded", got)
	}
}

type fakePreparedExecutor struct {
	sessions          []session.Info
	outputs           map[string]string
	cmds              []string
	prepareNeedsLogin bool
	prepareCalls      int
	expectLog         []bool
	loginOnce         bool
	runCalls          int
}

func (f *fakePreparedExecutor) ListSessions() ([]session.Info, error) {
	return f.sessions, nil
}

func (f *fakePreparedExecutor) RunCommand(ctx context.Context, command string) (string, error) {
	f.runCalls++
	f.cmds = append(f.cmds, command)
	if f.loginOnce && f.runCalls == 1 {
		return "", session.ErrLoginRequired
	}
	if out, ok := f.outputs[command]; ok {
		return out, nil
	}
	return "ok", nil
}

func (f *fakePreparedExecutor) PrepareSession(ctx context.Context, expectLogin bool) (session.Info, bool, error) {
	f.prepareCalls++
	f.expectLog = append(f.expectLog, expectLogin)
	return session.Info{
		Name: "ssherif-ai-web", ServerID: "web", Label: "Web box",
		Target: "deploy@example", Kind: session.KindAI,
	}, f.prepareNeedsLogin, nil
}

func preparedAIModel(t *testing.T, client *fakeAIClient, exec *fakePreparedExecutor, autoApprove, missingPassword bool) Model {
	t.Helper()
	m, _ := sessionTestModel(t, "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n")
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()
	m.cfg.Settings.AIBaseURL = "http://127.0.0.1:9/v1"
	m.cfg.Settings.AIModel = "test-model"
	m.cfg.Settings.AIKeyRef = config.DefaultAIKeyRef
	m.cfg.Settings.AIAutoApproveReadOnly = autoApprove
	if missingPassword {
		ref, ok := m.cfg.FindServerByID("web")
		if !ok {
			t.Fatal("web server missing")
		}
		server := ref.Server
		server.PasswordRef = "server/web"
		if !m.cfg.UpdateServer(ref.Path, server) {
			t.Fatal("UpdateServer failed")
		}
	}
	m.store = &fakeStore{secrets: map[string]string{config.DefaultAIKeyRef: "test-key"}}
	m.aiClientFactory = func(cfg *config.Config, apiKey string) agent.Client {
		return client
	}
	m.aiExecutorFactory = func(server config.Server) (agent.Executor, error) {
		return exec, nil
	}
	return m
}

func openPreparedAI(t *testing.T, m Model) (Model, tea.Cmd) {
	t.Helper()
	updated, prepCmd := m.Update(press("ctrl+y"))
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil || m.ai.phase != aiPhaseConnecting || prepCmd == nil {
		t.Fatalf("open state: mode=%v ai=%#v cmd=%v err=%q", m.mode, m.ai, prepCmd, m.errMsg)
	}
	updated, _ = m.Update(prepCmd())
	m = updated.(Model)
	return m, prepCmd
}

func TestAIOpenAutoAttachesWhenLoginExpected(t *testing.T) {
	client := &fakeAIClient{}
	exec := &fakePreparedExecutor{prepareNeedsLogin: true}
	m := preparedAIModel(t, client, exec, false, true)

	updated, prepCmd := m.Update(press("ctrl+y"))
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil || m.ai.phase != aiPhaseConnecting || prepCmd == nil {
		t.Fatalf("open state: mode=%v ai=%#v cmd=%v err=%q", m.mode, m.ai, prepCmd, m.errMsg)
	}
	if got := ansi.Strip(m.render()); !strings.Contains(got, "Preparing AI session") {
		t.Fatalf("connecting overlay missing status:\n%s", got)
	}
	updated, attachCmd := m.Update(prepCmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseLoginPrompt {
		t.Fatalf("phase = %v, want login prompt (err=%q)", m.ai.phase, m.ai.err)
	}
	if attachCmd != nil {
		t.Fatalf("login prompt should wait for Enter before attaching: %v", attachCmd)
	}
	if len(exec.expectLog) != 1 || !exec.expectLog[0] {
		t.Fatalf("expectLogin log = %#v, want [true]", exec.expectLog)
	}
	plain := ansi.Strip(m.render())
	for _, want := range []string{
		"AI session needs login",
		"needs you to sign in manually",
		"Press Enter to connect to the AI tmux session",
		"Enter your password or passphrase",
		"Press Ctrl+] to return to the AI overlay",
		"resume automatically",
		"enter connect",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("login prompt missing %q:\n%s", want, plain)
		}
	}

	// Esc backs out to the needs-login overlay, and Ctrl+O brings the
	// instructions back without attaching.
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	if m.ai.phase != aiPhaseNeedsLogin {
		t.Fatalf("esc from login prompt: phase=%v", m.ai.phase)
	}
	if !strings.Contains(ansi.Strip(m.render()), "ctrl+o connect") {
		t.Fatalf("needs-login overlay missing guidance:\n%s", ansi.Strip(m.render()))
	}
	updated, _ = m.Update(press("ctrl+o"))
	m = updated.(Model)
	if m.ai.phase != aiPhaseLoginPrompt {
		t.Fatalf("ctrl+o should reopen login prompt: phase=%v", m.ai.phase)
	}

	// Enter attaches to the AI session for manual login.
	updated, attachCmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.ai.phase != aiPhaseNeedsLogin || attachCmd == nil {
		t.Fatalf("enter on login prompt: phase=%v cmd=%v err=%q", m.ai.phase, attachCmd, m.ai.err)
	}
	if !strings.Contains(m.notice, "Attached") {
		t.Fatalf("notice = %q", m.notice)
	}

	// User logs in and detaches; the overlay rechecks readiness and becomes idle.
	exec.prepareNeedsLogin = false
	updated, prepCmd = m.Update(sessionFinishedMsg{Name: "AI · Web"})
	m = updated.(Model)
	if m.ai == nil || m.ai.phase != aiPhaseConnecting || prepCmd == nil {
		t.Fatalf("after detach: ai=%#v cmd=%v", m.ai, prepCmd)
	}
	updated, _ = m.Update(prepCmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseIdle {
		t.Fatalf("phase after login = %v, want idle (err=%q)", m.ai.phase, m.ai.err)
	}
	if exec.prepareCalls != 2 || len(exec.expectLog) != 2 || exec.expectLog[1] {
		t.Fatalf("prepare calls/log = %d %#v", exec.prepareCalls, exec.expectLog)
	}
	// The prompt input must be focused and usable immediately after detach.
	updated, _ = m.Update(press("h"))
	m = updated.(Model)
	if m.ai.input.Value() != "h" {
		t.Fatalf("prompt input not accepting typing after login: value=%q", m.ai.input.Value())
	}
}

func TestAIPendingCommandAutoRetriesAfterLogin(t *testing.T) {
	client := &fakeAIClient{responses: []llm.Message{
		{
			Role: "assistant",
			ToolCalls: []llm.ToolCall{{
				ID: "c1", Type: "function",
				Function: llm.ToolCallFunction{Name: "run_command", Arguments: `{"command":"df -h"}`},
			}},
		},
		{Role: "assistant", Content: "Disk looks healthy."},
	}}
	exec := &fakePreparedExecutor{
		outputs:   map[string]string{"df -h": "Filesystem Use%"},
		loginOnce: true,
	}
	m := preparedAIModel(t, client, exec, true, false)
	m, _ = openPreparedAI(t, m)
	if m.ai.phase != aiPhaseIdle {
		t.Fatalf("phase after prepare = %v (err=%q)", m.ai.phase, m.ai.err)
	}
	if len(exec.expectLog) != 1 || exec.expectLog[0] {
		t.Fatalf("expectLogin log = %#v, want [false]", exec.expectLog)
	}

	m.ai.input.SetValue("check disk")
	updated, runCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.ai.phase != aiPhaseWaiting || runCmd == nil {
		t.Fatalf("submit: phase=%v cmd=%v", m.ai.phase, runCmd)
	}
	updated, attachCmd := m.Update(runCmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseLoginPrompt {
		t.Fatalf("phase after login error = %v, want login prompt (err=%q)", m.ai.phase, m.ai.err)
	}
	if attachCmd != nil {
		t.Fatalf("login prompt should wait for Enter, got cmd=%v", attachCmd)
	}
	if yes := strings.Contains(ansi.Strip(m.render()), "Press Enter to connect"); !yes {
		t.Fatalf("missing login instructions:\n%s", ansi.Strip(m.render()))
	}
	if exec.runCalls != 1 || len(exec.cmds) != 1 || exec.cmds[0] != "df -h" {
		t.Fatalf("run calls = %d %#v", exec.runCalls, exec.cmds)
	}
	updated, attachCmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if attachCmd == nil || m.ai.phase != aiPhaseNeedsLogin {
		t.Fatalf("connect from login prompt: phase=%v cmd=%v err=%q", m.ai.phase, attachCmd, m.ai.err)
	}

	exec.prepareNeedsLogin = false
	updated, prepCmd := m.Update(sessionFinishedMsg{Name: "AI · Web"})
	m = updated.(Model)
	if prepCmd == nil || m.ai.phase != aiPhaseConnecting {
		t.Fatalf("after detach: phase=%v cmd=%v", m.ai.phase, prepCmd)
	}
	updated, retryCmd := m.Update(prepCmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseWaiting || retryCmd == nil {
		t.Fatalf("auto retry: phase=%v cmd=%v err=%q", m.ai.phase, retryCmd, m.ai.err)
	}
	updated, _ = m.Update(retryCmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseIdle {
		t.Fatalf("final phase = %v (err=%q)", m.ai.phase, m.ai.err)
	}
	if !strings.Contains(ansi.Strip(m.render()), "Disk looks healthy.") {
		t.Fatalf("final transcript missing:\n%s", ansi.Strip(m.render()))
	}
	if exec.runCalls != 2 || len(exec.cmds) != 2 {
		t.Fatalf("run calls = %d cmds=%#v", exec.runCalls, exec.cmds)
	}
	if client.calls != 2 {
		t.Fatalf("llm calls = %d, want 2", client.calls)
	}
}

func TestAIPendingApprovalAutoRetriesAfterLogin(t *testing.T) {
	client := &fakeAIClient{responses: []llm.Message{
		{
			Role: "assistant",
			ToolCalls: []llm.ToolCall{{
				ID: "c1", Type: "function",
				Function: llm.ToolCallFunction{Name: "run_command", Arguments: `{"command":"df -h"}`},
			}},
		},
		{Role: "assistant", Content: "Done after approval."},
	}}
	exec := &fakePreparedExecutor{
		outputs:   map[string]string{"df -h": "Filesystem Use%"},
		loginOnce: true,
	}
	m := preparedAIModel(t, client, exec, false, false)
	m, _ = openPreparedAI(t, m)

	m.ai.input.SetValue("check disk")
	updated, runCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(runCmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseApproval {
		t.Fatalf("phase = %v, want approval", m.ai.phase)
	}
	updated, approveCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	updated, attachCmd := m.Update(approveCmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseLoginPrompt || attachCmd != nil {
		t.Fatalf("after approve login error: phase=%v cmd=%v err=%q", m.ai.phase, attachCmd, m.ai.err)
	}
	plain := ansi.Strip(m.render())
	if !strings.Contains(plain, "Pending: $ df -h") || !strings.Contains(plain, "Press Enter to connect") {
		t.Fatalf("login prompt should show pending command and instructions:\n%s", plain)
	}
	updated, attachCmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if attachCmd == nil || m.ai.phase != aiPhaseNeedsLogin {
		t.Fatalf("connect from login prompt: phase=%v cmd=%v err=%q", m.ai.phase, attachCmd, m.ai.err)
	}

	updated, prepCmd := m.Update(sessionFinishedMsg{Name: "AI · Web"})
	m = updated.(Model)
	updated, retryCmd := m.Update(prepCmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseWaiting || retryCmd == nil {
		t.Fatalf("retry after login: phase=%v cmd=%v err=%q", m.ai.phase, retryCmd, m.ai.err)
	}
	updated, _ = m.Update(retryCmd())
	m = updated.(Model)
	if m.ai.phase != aiPhaseIdle {
		t.Fatalf("final phase = %v (err=%q)", m.ai.phase, m.ai.err)
	}
	if !strings.Contains(ansi.Strip(m.render()), "Done after approval.") {
		t.Fatalf("final transcript missing:\n%s", ansi.Strip(m.render()))
	}
	if exec.runCalls != 2 || len(exec.cmds) != 2 || exec.cmds[0] != "df -h" || exec.cmds[1] != "df -h" {
		t.Fatalf("run calls/cmds = %d %#v", exec.runCalls, exec.cmds)
	}
}

func TestAIKeyEnvFallback(t *testing.T) {
	m := testModel(t)
	m.store = &fakeStore{}
	t.Setenv("SSHERIF_AI_API_KEY", "env-key")
	got, err := m.resolveAIKey(config.DefaultAIKeyRef)
	if err != nil || got != "env-key" {
		t.Fatalf("resolveAIKey = %q, %v", got, err)
	}
	t.Setenv("SSHERIF_AI_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "openai-key")
	got, err = m.resolveAIKey(config.DefaultAIKeyRef)
	if err != nil || got != "openai-key" {
		t.Fatalf("resolveAIKey fallback = %q, %v", got, err)
	}
}

func TestAIConfigSettingsSave(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings
	m.form.Fields[settingsFieldAIBaseURL].Input.SetValue("https://api.example.test/v1/")
	m.form.Fields[settingsFieldAIModel].Input.SetValue("model-x")
	m.form.Fields[settingsFieldAIKeyRef].Input.SetValue("ai:custom")
	m.form.Fields[settingsFieldAIAuditLog].Value = 0 // Off
	m.form.Fields[settingsFieldAIAutoApprove].Value = 1

	updated, _ := m.saveSettingsForm()
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("mode = %v, formErr=%q", m.mode, func() string {
			if m.form != nil {
				return m.form.Err
			}
			return ""
		}())
	}
	if m.cfg.Settings.AIBaseURL != "https://api.example.test/v1" {
		t.Fatalf("aiBaseUrl = %q", m.cfg.Settings.AIBaseURL)
	}
	if m.cfg.Settings.AIModel != "model-x" || m.cfg.Settings.AIKeyRef != "ai:custom" || !m.cfg.Settings.AIAutoApproveReadOnly || m.cfg.Settings.AIAuditLog {
		t.Fatalf("saved AI settings = %#v", m.cfg.Settings)
	}
	if m.aiAuditLogger() != nil {
		t.Fatal("audit logger should be nil when AI audit log is off")
	}
	loaded, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.AIModel != "model-x" || !loaded.Settings.AIAutoApproveReadOnly || loaded.Settings.AIAuditLog {
		t.Fatalf("loaded AI settings = %#v", loaded.Settings)
	}
}

func TestAISetKeyFromSettings(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	store := &fakeStore{}
	m.store = store
	updated, _ := m.openSettings()
	m = updated.(Model)
	m.form.setFocus(settingsFieldAIKeyRef)
	m.form.Fields[settingsFieldAIKeyRef].Input.SetValue("ai:custom")

	updated, _ = m.updateForm(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeSecret || m.secret == nil {
		t.Fatalf("mode=%v secret=%#v", m.mode, m.secret)
	}
	if m.secret.Target != secretTargetAI || m.secret.Ref != "ai:custom" {
		t.Fatalf("secret prompt = %#v", m.secret)
	}
	plain := ansi.Strip(m.render())
	for _, want := range []string{"Set AI API key", "AI assistant", "ai:custom", "API key"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("AI key prompt missing %q:\n%s", want, plain)
		}
	}

	m.secret.First.SetValue("sk-test")
	m.secret.Second.SetValue("sk-test")
	updated, _ = m.updateSecret(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.secret == nil || m.secret.Focus != 1 {
		t.Fatalf("second field should be focused: %#v", m.secret)
	}
	updated, _ = m.updateSecret(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if store.secrets["ai:custom"] != "sk-test" {
		t.Fatalf("stored secrets = %#v", store.secrets)
	}
	if m.mode != ModeSettings || m.secret != nil || m.form == nil {
		t.Fatalf("after save mode=%v secret=%#v form=%#v", m.mode, m.secret, m.form)
	}
	if !strings.Contains(m.notice, "AI API key saved") {
		t.Fatalf("notice = %q", m.notice)
	}
}

func TestAISetKeyFromSettingsUsesDefaultRef(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.store = &fakeStore{}
	updated, _ := m.openSettings()
	m = updated.(Model)
	m.form.setFocus(settingsFieldAIKeyRef)
	m.form.Fields[settingsFieldAIKeyRef].Input.SetValue("")
	updated, _ = m.updateForm(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.secret == nil || m.secret.Ref != config.DefaultAIKeyRef {
		t.Fatalf("secret = %#v, want default ref %q", m.secret, config.DefaultAIKeyRef)
	}
	updated, _ = m.updateSecret(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != ModeSettings || m.secret != nil {
		t.Fatalf("cancel: mode=%v secret=%#v", m.mode, m.secret)
	}
	if !strings.Contains(m.notice, "not saved") {
		t.Fatalf("cancel notice = %q", m.notice)
	}
}

func TestAISettingsValidationRequiresBothURLAndModel(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings
	m.form.Fields[settingsFieldAIBaseURL].Input.SetValue("https://api.example.test/v1")
	updated, _ := m.saveSettingsForm()
	m = updated.(Model)
	if m.mode != ModeSettings || m.form == nil || m.form.Err == "" {
		t.Fatalf("expected form error, mode=%v form=%#v", m.mode, m.form)
	}
	if !strings.Contains(m.form.Err, "aiBaseUrl and aiModel") {
		t.Fatalf("form err = %q", m.form.Err)
	}
}
