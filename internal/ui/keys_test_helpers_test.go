package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"ssherif/internal/config"
	"ssherif/internal/session"
)

func footerLine(m Model) string {
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}

func TestFooterAlwaysShowsKeysHint(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 40, 15
	m.path = []string{"prod"}
	m.rebuildRows()
	if got := footerLine(m); !strings.Contains(got, "F1 keys") {
		t.Fatalf("browse narrow footer missing F1 keys: %q\n%s", got, ansi.Strip(m.render()))
	}

	sm, _ := sessionTestModel(t, "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tuser\n")
	sm.width, sm.height = 40, 15
	updated, _ := sm.openSessions()
	sm = updated.(Model)
	if got := footerLine(sm); !strings.Contains(got, "F1 keys") {
		t.Fatalf("sessions narrow footer missing F1 keys: %q\n%s", got, ansi.Strip(sm.render()))
	}

	fm := testModel(t)
	fm.width, fm.height = 40, 15
	updated, _ = fm.openSettings()
	fm = updated.(Model)
	if got := footerLine(fm); !strings.Contains(got, "F1 keys") {
		t.Fatalf("settings narrow footer missing F1 keys: %q\n%s", got, ansi.Strip(fm.render()))
	}
}

func TestBrowseKeysSheetListsSettings(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.rebuildRows()

	plain := ansi.Strip(strings.Join(m.keysLines(), "\n"))
	if !strings.Contains(plain, m.keys.Settings.Help().Key) || !strings.Contains(plain, "settings (options)") {
		t.Fatalf("browse keys sheet missing settings shortcut:\n%s", plain)
	}
}

func TestF1OpensContextKeysAndReturns(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	m = updated.(Model)
	if m.mode != ModeKeys {
		t.Fatalf("F1 mode = %v, want keys", m.mode)
	}
	plain := ansi.Strip(m.render())
	for _, want := range []string{"Keys", "Shortcuts for Browse", "open group or connect", "F1 close"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("keys sheet missing %q:\n%s", want, plain)
		}
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("esc from keys: mode = %v, want browse", m.mode)
	}

	// From Sessions, F1 toggles keys and returns to Sessions.
	sm, _ := sessionTestModel(t, "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tuser\n")
	sm.width, sm.height = 80, 24
	updated, _ = sm.openSessions()
	sm = updated.(Model)
	updated, _ = sm.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	sm = updated.(Model)
	if sm.mode != ModeKeys || !strings.Contains(ansi.Strip(sm.render()), "Shortcuts for Live sessions") {
		t.Fatalf("sessions keys state mode=%v:\n%s", sm.mode, ansi.Strip(sm.render()))
	}
	updated, _ = sm.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	sm = updated.(Model)
	if sm.mode != ModeSessions {
		t.Fatalf("F1 close from keys: mode = %v, want sessions", sm.mode)
	}

	// From Settings, state and focus are preserved.
	fm := testModel(t)
	fm.width, fm.height = 80, 24
	updated, _ = fm.openSettings()
	fm = updated.(Model)
	fm.form.setFocus(settingsFieldAIModel)
	beforeFocus := fm.form.Focus
	updated, _ = fm.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	fm = updated.(Model)
	if fm.mode != ModeKeys {
		t.Fatalf("settings F1 mode = %v", fm.mode)
	}
	if !strings.Contains(ansi.Strip(fm.render()), "Shortcuts for Settings") {
		t.Fatalf("settings keys sheet missing title:\n%s", ansi.Strip(fm.render()))
	}
	updated, _ = fm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	fm = updated.(Model)
	if fm.mode != ModeSettings || fm.form == nil || fm.form.Focus != beforeFocus {
		t.Fatalf("settings restore: mode=%v form=%#v focus=%d want %d", fm.mode, fm.form, func() int {
			if fm.form == nil {
				return -1
			}
			return fm.form.Focus
		}(), beforeFocus)
	}
}

func TestKeysSheetShowsAIPhaseShortcuts(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.mode = ModeAI
	m.ai = &aiState{phase: aiPhaseApproval}
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	m = updated.(Model)
	if m.mode != ModeKeys {
		t.Fatalf("mode = %v, want keys", m.mode)
	}
	plain := ansi.Strip(m.render())
	for _, want := range []string{"Shortcuts for AI overlay", "Approve/Deny/Edit/Always", "watch AI session"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("AI keys sheet missing %q:\n%s", want, plain)
		}
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = updated.(Model)
	if m.mode != ModeAI || m.ai == nil || m.ai.phase != aiPhaseApproval {
		t.Fatalf("AI state lost after keys sheet: mode=%v ai=%#v", m.mode, m.ai)
	}
}

func TestF2OpensManualAndReturnsToPreviousMode(t *testing.T) {
	sm, _ := sessionTestModel(t, "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tuser\n")
	sm.width, sm.height = 80, 24
	updated, _ := sm.openSessions()
	sm = updated.(Model)
	updated, _ = sm.Update(tea.KeyPressMsg{Code: tea.KeyF2})
	sm = updated.(Model)
	if sm.mode != ModeHelp {
		t.Fatalf("F2 mode = %v, want manual", sm.mode)
	}
	updated, _ = sm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	sm = updated.(Model)
	if sm.mode != ModeSessions {
		t.Fatalf("manual close mode = %v, want sessions", sm.mode)
	}
}

func TestKeysSheetScrolls(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 18
	m.path = []string{"prod"}
	m.rebuildRows()
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	m = updated.(Model)
	if m.keysMaxOffset() == 0 {
		t.Fatal("expected keys sheet to be scrollable at 80x18")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	if m.keysOffset != 1 {
		t.Fatalf("down offset = %d, want 1", m.keysOffset)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	m = updated.(Model)
	if m.keysOffset <= 1 {
		t.Fatalf("pgdown offset = %d", m.keysOffset)
	}
	m.keysOffset = 0
	updated, _ = m.Update(press("G"))
	m = updated.(Model)
	if m.keysOffset != m.keysMaxOffset() {
		t.Fatalf("end offset = %d, want %d", m.keysOffset, m.keysMaxOffset())
	}
}

func TestKeysSheetAndFooterHideAIUntilConfigured(t *testing.T) {
	m, _ := sessionTestModel(t, "")
	m.width, m.height = 120, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()
	m.cfg.Settings.AIBaseURL = "http://127.0.0.1:9/v1"
	m.cfg.Settings.AIModel = "m"
	m.cfg.Settings.AIKeyRef = config.DefaultAIKeyRef
	m.store = &fakeStore{}
	t.Setenv("SSHERIF_AI_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	m.refreshAIStatus()
	if m.aiReady {
		t.Fatal("AI should not be ready without a key")
	}
	for _, h := range m.browseHints() {
		if h.desc == "AI" {
			t.Fatalf("browse hints should hide AI when unconfigured: %#v", m.browseHints())
		}
	}
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	m = updated.(Model)
	if strings.Contains(strings.Join(m.keysLines(), "\n"), "AI assistant for selected server") {
		t.Fatalf("keys sheet should hide AI shortcut when unconfigured:\n%s", strings.Join(m.keysLines(), "\n"))
	}

	m.store = &fakeStore{secrets: map[string]string{config.DefaultAIKeyRef: "key"}}
	m.refreshAIStatus()
	if !m.aiReady {
		t.Fatal("AI should be ready with URL, model, tmux, and key")
	}
	aiFound := false
	for _, h := range m.browseHints() {
		if h.desc == "AI" {
			aiFound = true
		}
	}
	if !aiFound {
		t.Fatalf("browse hints should show AI when configured: %#v", m.browseHints())
	}
	if m.mode == ModeKeys {
		// Re-read the context by closing/reopening after the mode changed.
		updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
		m = updated.(Model)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	m = updated.(Model)
	if !strings.Contains(strings.Join(m.keysLines(), "\n"), "AI assistant for selected server") {
		t.Fatalf("keys sheet should show AI shortcut when configured:\n%s", strings.Join(m.keysLines(), "\n"))
	}
	other := m
	other.mode = ModeSessions
	other.width, other.height = 120, 24
	other.sessionList = []session.Info{{Name: "ssherif-web", ServerID: "web", Label: "Web", Kind: session.KindUser}}
	if footer := ansi.Strip(other.sessionFooter()); !strings.Contains(footer, m.keys.AI.Help().Key) {
		t.Fatalf("sessions footer should show AI when configured: %q", footer)
	}
}

func TestAIAuditLoggerPathAndToggle(t *testing.T) {
	m := testModel(t)
	m.cfgPath = filepath.Join(t.TempDir(), "config.json")
	m.cfg.Settings.AIAuditLog = true
	logger := m.aiAuditLogger()
	if logger == nil {
		t.Fatal("expected audit logger when enabled")
	}
	if got, want := logger.Path(), filepath.Join(filepath.Dir(m.cfgPath), "ai-audit.log"); got != want {
		t.Fatalf("audit log path = %q, want %q", got, want)
	}
	m.cfg.Settings.AIAuditLog = false
	if m.aiAuditLogger() != nil {
		t.Fatal("expected nil audit logger when disabled")
	}
}

func TestAIKillAndQuitDialogsShowWarnings(t *testing.T) {
	list := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tuser\n" +
		"ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000100\tai\n"
	m, _ := sessionTestModel(t, list)
	m.width, m.height = 80, 24
	updated, _ := m.openSessions()
	m = updated.(Model)
	if len(m.sessionList) < 1 || !m.sessionList[0].IsAI() {
		t.Fatalf("expected newest AI session first: %#v", m.sessionList)
	}
	updated, _ = m.openKillConfirm()
	m = updated.(Model)
	if m.confirm == nil || !m.confirm.SessionAI {
		t.Fatalf("kill confirm = %#v", m.confirm)
	}
	if !strings.Contains(m.confirm.Title, "Kill AI session") || !strings.Contains(m.confirm.Body, "audit log remains") {
		t.Fatalf("AI kill warning missing: title=%q body=%q", m.confirm.Title, m.confirm.Body)
	}
	if got := m.confirm.destructiveLabel(); got != "Kill AI session" {
		t.Fatalf("destructive label = %q", got)
	}

	updated, _ = m.requestQuit()
	m = updated.(Model)
	body := ansi.Strip(strings.Join(m.confirmQuitBody(78, true), "\n"))
	for _, want := range []string{"[AI]", "Kill all also terminates AI audit sessions", "including AI"} {
		if !strings.Contains(body, want) {
			t.Fatalf("quit dialog missing %q:\n%s", want, body)
		}
	}
	if m.quitCursor != 0 {
		t.Fatalf("quit cursor = %d, want 0 (keep running default)", m.quitCursor)
	}
}
