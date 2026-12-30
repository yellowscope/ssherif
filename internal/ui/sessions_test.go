package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"ssherif/internal/config"
	"ssherif/internal/session"
)

func press(s string) tea.KeyPressMsg {
	if strings.HasPrefix(s, "ctrl+") {
		r := []rune(strings.TrimPrefix(s, "ctrl+"))[0]
		return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

func sessionTestModel(t *testing.T, list string) (Model, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake tmux is a shell script")
	}
	dir := t.TempDir()
	state := filepath.Join(dir, "list")
	log := filepath.Join(dir, "log")
	if err := os.WriteFile(state, []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "tmux")
	body := fmt.Sprintf(`#!/bin/sh
case "$*" in
  *list-sessions*) cat %q ;;
esac
printf '%%s\n' "$*" >> %q
exit 0
`, state, log)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	m := testModel(t)
	m.sessionMode = config.SessionModeTmux
	m.sessions = session.NewManager(script, "test")
	return m, log
}

func TestResolveSessionMode(t *testing.T) {
	if got := resolveSessionMode(config.SessionModeSingle, nil); got != config.SessionModeSingle {
		t.Fatalf("single: %q", got)
	}
	if got := resolveSessionMode(config.SessionModeAuto, nil); got != config.SessionModeSingle {
		t.Fatalf("auto without manager: %q", got)
	}
	if got := resolveSessionMode(config.SessionModeAuto, session.NewManager("/bin/tmux", "")); got != config.SessionModeTmux {
		t.Fatalf("auto with manager: %q", got)
	}
	if got := resolveSessionMode(config.SessionModeTmux, nil); got != config.SessionModeTmux {
		t.Fatalf("explicit tmux: %q", got)
	}
}

func TestOpenSessionsListsAndKills(t *testing.T) {
	list := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n" +
		"ssherif-db\t1\tdb\tDB\t\t1700000100\n"
	m, _ := sessionTestModel(t, list)

	updated, _ := m.openSessions()
	m = updated.(Model)
	if m.mode != ModeSessions {
		t.Fatalf("mode = %v", m.mode)
	}
	if len(m.sessionList) != 2 {
		t.Fatalf("sessions = %d", len(m.sessionList))
	}

	updated, _ = m.updateSessions(press("ctrl+x"))
	m = updated.(Model)
	if m.mode != ModeConfirmKill {
		t.Fatalf("x should open the kill confirmation, mode = %v", m.mode)
	}
	updated, _ = m.updateConfirm(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	updated, _ = m.updateConfirm(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeSessions {
		t.Fatalf("after confirm mode = %v, want sessions", m.mode)
	}
	if len(m.sessionList) != 1 || m.sessionList[0].ServerID != "web" {
		t.Fatalf("after kill = %#v", m.sessionList)
	}
	if !strings.Contains(m.notice, "Killed") {
		t.Fatalf("notice = %q", m.notice)
	}
}

func TestSessionAttachReturnsToBrowse(t *testing.T) {
	list := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n"
	m, _ := sessionTestModel(t, list)
	updated, _ := m.openSessions()
	m = updated.(Model)

	updated, cmd := m.updateSessions(press("enter"))
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("mode = %v", m.mode)
	}
	if cmd == nil {
		t.Fatal("expected attach command")
	}
	if !strings.Contains(m.notice, "Attached") {
		t.Fatalf("notice = %q", m.notice)
	}
}

func TestSessionChoiceSelectsNewSessionRow(t *testing.T) {
	m, logPath := sessionTestModel(t, "")
	info := session.Info{
		Name: "ssherif-web", ServerID: "web", Label: "Web box",
		Target: "deploy@example", Created: time.Unix(1700000000, 0),
	}
	m.sessionChoice = &sessionChoice{
		ServerID: "web", DisplayName: "Web box", Target: "deploy@example",
		Sessions: []session.Info{info},
		Cmd:      exec.Command("ssh", "deploy@example"),
	}
	m.choiceCursor = 0
	m.mode = ModeSessionChoice

	updated, _ := m.updateSessionChoice(press("down"))
	m = updated.(Model)
	if m.choiceCursor != 1 {
		t.Fatalf("cursor = %d, want New session row", m.choiceCursor)
	}
	updated, _ = m.updateSessionChoice(press("down"))
	m = updated.(Model)
	if m.choiceCursor != 1 {
		t.Fatalf("cursor = %d, should stay on New session row", m.choiceCursor)
	}
	updated, _ = m.updateSessionChoice(press("enter"))
	m = updated.(Model)
	if m.mode != ModeBrowse || m.sessionChoice != nil {
		t.Fatalf("new row: mode=%v choice=%#v", m.mode, m.sessionChoice)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "new-session") {
		t.Fatalf("expected new-session call, got:\n%s", log)
	}
}

func TestSessionChoiceLabelsDisambiguateDuplicates(t *testing.T) {
	labels := sessionChoiceLabels([]session.Info{
		{Name: "ssherif-web", Label: "Web"},
		{Name: "ssherif-web-2", Label: "Web"},
		{Name: "ssherif-db", Label: "DB"},
	})
	want := []string{"Web (ssherif-web)", "Web (ssherif-web-2)", "DB"}
	for i := range want {
		if labels[i] != want[i] {
			t.Fatalf("labels = %#v, want %#v", labels, want)
		}
	}
}

func TestSessionChoiceAttachAndNew(t *testing.T) {
	m, logPath := sessionTestModel(t, "")
	info := session.Info{
		Name: "ssherif-web", ServerID: "web", Label: "Web box",
		Target: "deploy@example", Created: time.Unix(1700000000, 0),
	}

	m.sessionChoice = &sessionChoice{
		ServerID: "web", DisplayName: "Web box", Target: "deploy@example",
		Sessions: []session.Info{info},
		Cmd:      exec.Command("ssh", "deploy@example"),
	}
	m.mode = ModeSessionChoice

	updated, _ := m.updateSessionChoice(press("enter"))
	m = updated.(Model)
	if m.mode != ModeBrowse || m.sessionChoice != nil {
		t.Fatalf("attach: mode=%v choice=%#v", m.mode, m.sessionChoice)
	}

	m.sessionChoice = &sessionChoice{
		ServerID: "web", DisplayName: "Web box", Target: "deploy@example",
		Cmd: exec.Command("ssh", "deploy@example"),
	}
	m.mode = ModeSessionChoice
	updated, _ = m.updateSessionChoice(press("ctrl+n"))
	m = updated.(Model)
	if m.mode != ModeBrowse || m.sessionChoice != nil {
		t.Fatalf("new: mode=%v choice=%#v", m.mode, m.sessionChoice)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "new-session") {
		t.Fatalf("expected new-session call, got:\n%s", log)
	}
}

func TestQuitPromptsForLiveSessions(t *testing.T) {
	list := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n"
	m, _ := sessionTestModel(t, list)

	updated, _ := m.requestQuit()
	m = updated.(Model)
	if m.mode != ModeConfirmQuit || m.quitCount != 1 {
		t.Fatalf("mode=%v quitCount=%d", m.mode, m.quitCount)
	}

	updated, cmd := m.updateConfirmQuit(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected quit command")
	}
}

func TestQuitKillAll(t *testing.T) {
	list := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n"
	m, logPath := sessionTestModel(t, list)

	updated, _ := m.requestQuit()
	m = updated.(Model)
	updated, _ = m.updateConfirmQuit(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	updated, cmd := m.updateConfirmQuit(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected quit command")
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "kill-server") {
		t.Fatalf("expected kill-server call, got:\n%s", log)
	}
}

func TestQuitWithoutSessionsSkipsPrompt(t *testing.T) {
	m := testModel(t)
	updated, cmd := m.requestQuit()
	if updated.(Model).mode == ModeConfirmQuit {
		t.Fatal("unexpected quit prompt")
	}
	if cmd == nil {
		t.Fatal("expected quit command")
	}
}

func TestSessionsSortedNewestFirst(t *testing.T) {
	list := "old\t0\told\tOld\t\t1700000000\nnew\t0\tnew\tNew\t\t1700000200\n"
	m, _ := sessionTestModel(t, list)
	updated, _ := m.openSessions()
	m = updated.(Model)
	if len(m.sessionList) != 2 || m.sessionList[0].ServerID != "new" {
		t.Fatalf("sessions not newest-first: %#v", m.sessionList)
	}
}

func TestSessionChoiceSelectsHighlighted(t *testing.T) {
	m, _ := sessionTestModel(t, "")
	newer := session.Info{Name: "s-new", ServerID: "web", Label: "Newer", Target: "deploy@example", Created: time.Unix(1700000200, 0)}
	older := session.Info{Name: "s-old", ServerID: "web", Label: "Older", Target: "deploy@example", Created: time.Unix(1700000000, 0)}
	m.sessionChoice = &sessionChoice{
		ServerID: "web", DisplayName: "Web box", Target: "deploy@example",
		Sessions: []session.Info{newer, older},
		Cmd:      exec.Command("ssh", "deploy@example"),
	}
	m.choiceCursor = 0
	m.mode = ModeSessionChoice

	updated, _ := m.updateSessionChoice(press("down"))
	m = updated.(Model)
	if m.choiceCursor != 1 {
		t.Fatalf("cursor = %d, want 1", m.choiceCursor)
	}

	updated, cmd := m.updateSessionChoice(press("enter"))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected attach command")
	}
	if !strings.Contains(m.notice, "Older") {
		t.Fatalf("attached wrong session: %q", m.notice)
	}
}

func TestKillSessionCancelLeavesItRunning(t *testing.T) {
	list := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n"
	m, logPath := sessionTestModel(t, list)
	updated, _ := m.openSessions()
	m = updated.(Model)

	updated, _ = m.updateSessions(press("ctrl+x"))
	m = updated.(Model)
	if m.mode != ModeConfirmKill {
		t.Fatalf("mode = %v, want kill confirm", m.mode)
	}

	updated, _ = m.updateConfirm(press("esc"))
	m = updated.(Model)
	if m.mode != ModeSessions || m.confirm != nil {
		t.Fatalf("cancel: mode=%v confirm=%v", m.mode, m.confirm)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "kill-session") {
		t.Fatalf("cancel should not kill:\n%s", log)
	}
}
