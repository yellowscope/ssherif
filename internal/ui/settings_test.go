package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"ssherif/internal/config"
)

func TestSettingsOpensWithSAndPrefillsBinaries(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("Executable: %v", err)
	}
	m.cfg.Settings.SSHBinary = self
	m.cfg.Settings.TmuxBinary = self

	updated, _ := m.Update(press("ctrl+o"))
	got := updated.(Model)
	if got.mode != ModeSettings {
		t.Fatalf("mode = %v, want settings", got.mode)
	}
	if got.form == nil || got.form.Kind != formSettings {
		t.Fatalf("form = %#v", got.form)
	}
	if value := got.form.Fields[settingsFieldSSH].Input.Value(); value != self {
		t.Fatalf("ssh field = %q, want %q", value, self)
	}
	if value := got.form.Fields[settingsFieldTmux].Input.Value(); value != self {
		t.Fatalf("tmux field = %q, want %q", value, self)
	}

	plain := ansi.Strip(got.render())
	for _, want := range []string{"Settings", "SSH binary", "Tmux binary", "Use tmux", "Key style", "Type to search",
		"AI base URL", "AI model", "AI key ref", "AI audit log", "AI auto-approve", "blank uses PATH lookup"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("settings page missing %q:\n%s", want, plain)
		}
	}
}

func TestSettingsShowsAIExperimentalWarning(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	updated, _ := m.openSettings()
	m = updated.(Model)
	m.form.setFocus(settingsFieldAIBaseURL)
	plain := ansi.Strip(m.render())
	for _, want := range []string{"AI is experimental", "review every command carefully"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("settings warning missing %q:\n%s", want, plain)
		}
	}

	// The warning must remain visible when scrolled to the AI fields on a
	// narrow terminal (including its truncated form).
	m.width, m.height = 40, 15
	m.form.resize(m.w())
	plain = ansi.Strip(m.render())
	if !strings.Contains(plain, "AI is experimental") {
		t.Fatalf("narrow settings warning missing:\n%s", plain)
	}
}

func TestSaveSettingsAppliesBinaries(t *testing.T) {
	m := testModel(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("Executable: %v", err)
	}
	m.width, m.height = 80, 24
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings
	m.form.Fields[settingsFieldSSH].Input.SetValue(self)
	m.form.Fields[settingsFieldTmux].Input.SetValue(self)

	updated, _ := m.saveSettingsForm()
	got := updated.(Model)
	if got.mode != ModeBrowse {
		t.Fatalf("mode = %v, want browse", got.mode)
	}
	if got.cfg.Settings.SSHBinary != self || got.cfg.Settings.TmuxBinary != self {
		t.Fatalf("saved settings = %q, %q", got.cfg.Settings.SSHBinary, got.cfg.Settings.TmuxBinary)
	}
	if got.builder == nil || got.builder.Err != nil {
		t.Fatalf("builder = %#v", got.builder)
	}
	if got.sessions == nil || !got.sessions.Available() {
		t.Fatalf("sessions = %#v", got.sessions)
	}

	loaded, _, err := config.Load(filepath.Clean(got.cfgPath))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Settings.SSHBinary != self || loaded.Settings.TmuxBinary != self {
		t.Fatalf("persisted settings = %q, %q", loaded.Settings.SSHBinary, loaded.Settings.TmuxBinary)
	}
}

func TestSaveSettingsReportsMissingExplicitTmux(t *testing.T) {
	m := testModel(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("Executable: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "missing-tmux")
	m.width, m.height = 80, 24
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings
	m.form.Fields[settingsFieldSSH].Input.SetValue(self)
	m.form.Fields[settingsFieldTmux].Input.SetValue(missing)

	updated, _ := m.saveSettingsForm()
	got := updated.(Model)
	if !strings.Contains(strings.ToLower(got.errMsg), "tmux") {
		t.Fatalf("errMsg = %q, want a tmux error", got.errMsg)
	}
}

func TestSaveSettingsKeepsConfigWhenSSHMissing(t *testing.T) {
	m := testModel(t)
	missing := filepath.Join(t.TempDir(), "missing-ssh")
	m.width, m.height = 80, 24
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings
	m.form.Fields[settingsFieldSSH].Input.SetValue(missing)

	updated, _ := m.saveSettingsForm()
	got := updated.(Model)
	if got.cfg.Settings.SSHBinary != missing {
		t.Fatalf("sshBinary = %q, want %q", got.cfg.Settings.SSHBinary, missing)
	}
	if got.errMsg == "" || !strings.Contains(strings.ToLower(got.errMsg), "ssh client") {
		t.Fatalf("errMsg = %q, want an SSH client error", got.errMsg)
	}
}

func TestSettingsSessionModePrefillsCyclesAndSaves(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.cfg.Settings.SessionMode = config.SessionModeTmux
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings

	if got := m.form.Fields[settingsFieldSessions].Value; got != 1 {
		t.Fatalf("session select value = %d, want 1 (Always)", got)
	}
	if value := m.form.Fields[settingsFieldSessions].Options[m.form.Fields[settingsFieldSessions].Value]; value != "Always" {
		t.Fatalf("session label = %q, want Always", value)
	}

	m.form.setFocus(settingsFieldSessions)
	updated, _ := m.updateForm(tea.KeyPressMsg{Code: tea.KeyRight})
	m = updated.(Model)
	if got := m.form.Fields[settingsFieldSessions].Value; got != 2 {
		t.Fatalf("session select value after right = %d, want 2 (Never)", got)
	}

	updated, _ = m.updateForm(tea.KeyPressMsg{Code: tea.KeyRight})
	m = updated.(Model)
	if got := m.form.Fields[settingsFieldSessions].Value; got != 0 {
		t.Fatalf("session select value after wrap = %d, want 0 (Auto)", got)
	}

	m.form.Fields[settingsFieldSessions].Value = 2 // Never
	updated, _ = m.saveSettingsForm()
	m = updated.(Model)
	if m.cfg.Settings.SessionMode != config.SessionModeSingle {
		t.Fatalf("saved sessionMode = %q, want single", m.cfg.Settings.SessionMode)
	}
	if m.sessionMode != config.SessionModeSingle {
		t.Fatalf("effective sessionMode = %q, want single", m.sessionMode)
	}

	loaded, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Settings.SessionMode != config.SessionModeSingle {
		t.Fatalf("persisted sessionMode = %q, want single", loaded.Settings.SessionMode)
	}
}

func TestSettingsSingleModeSkipsMissingTmuxWarning(t *testing.T) {
	m := testModel(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("Executable: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "missing-tmux")
	m.width, m.height = 80, 24
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings
	m.form.Fields[settingsFieldSSH].Input.SetValue(self)
	m.form.Fields[settingsFieldTmux].Input.SetValue(missing)
	m.form.Fields[settingsFieldSessions].Value = 2 // Never

	updated, _ := m.saveSettingsForm()
	got := updated.(Model)
	if got.cfg.Settings.SessionMode != config.SessionModeSingle {
		t.Fatalf("sessionMode = %q, want single", got.cfg.Settings.SessionMode)
	}
	if strings.Contains(strings.ToLower(got.errMsg), "tmux") {
		t.Fatalf("errMsg = %q, should not warn about tmux in foreground ssh mode", got.errMsg)
	}
}

func TestSettingsKeyStylePrefillsCyclesAndApplies(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings

	if got := m.form.Fields[settingsFieldKeyStyle].Value; got != 0 {
		t.Fatalf("key style select value = %d, want 0 (Ctrl shortcuts)", got)
	}
	if value := m.form.Fields[settingsFieldKeyStyle].Options[m.form.Fields[settingsFieldKeyStyle].Value]; value != "Ctrl shortcuts" {
		t.Fatalf("key style label = %q, want Ctrl shortcuts", value)
	}

	m.form.setFocus(settingsFieldKeyStyle)
	updated, _ := m.updateForm(tea.KeyPressMsg{Code: tea.KeyRight})
	m = updated.(Model)
	if got := m.form.Fields[settingsFieldKeyStyle].Value; got != 1 {
		t.Fatalf("key style select value after right = %d, want 1 (Single keys)", got)
	}

	updated, _ = m.saveSettingsForm()
	m = updated.(Model)
	if m.cfg.Settings.KeyStyle != config.KeyStyleSingle {
		t.Fatalf("saved keyStyle = %q, want single", m.cfg.Settings.KeyStyle)
	}
	if keys := m.keys.AddServer.Keys(); len(keys) != 1 || keys[0] != "a" {
		t.Fatalf("active add-server keys = %#v, want single-key style", keys)
	}
	if keys := m.keys.Search.Keys(); len(keys) != 1 || keys[0] != "/" {
		t.Fatalf("active search keys = %#v, want single-key style", keys)
	}
	if m.cfg.Settings.TypeToSearchEnabled() {
		t.Fatal("auto type-to-search should be disabled in single-key style")
	}

	loaded, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Settings.KeyStyle != config.KeyStyleSingle {
		t.Fatalf("persisted keyStyle = %q, want single", loaded.Settings.KeyStyle)
	}

	// Switching back to Ctrl style restores the default bindings immediately.
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings
	m.form.Fields[settingsFieldKeyStyle].Value = 0
	updated, _ = m.saveSettingsForm()
	m = updated.(Model)
	if m.cfg.Settings.KeyStyle != config.KeyStyleCtrl {
		t.Fatalf("saved keyStyle = %q, want ctrl", m.cfg.Settings.KeyStyle)
	}
	if keys := m.keys.AddServer.Keys(); len(keys) != 1 || keys[0] != "ctrl+a" {
		t.Fatalf("active add-server keys = %#v, want Ctrl style", keys)
	}
	if !m.cfg.Settings.TypeToSearchEnabled() {
		t.Fatal("auto type-to-search should be enabled in Ctrl style")
	}
}

func TestSettingsTypeToSearchPrefillsCyclesAndSaves(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings

	if got := m.form.Fields[settingsFieldTypeToSearch].Value; got != 0 {
		t.Fatalf("type-to-search select value = %d, want 0 (Auto)", got)
	}
	if value := m.form.Fields[settingsFieldTypeToSearch].Options[m.form.Fields[settingsFieldTypeToSearch].Value]; value != "Auto" {
		t.Fatalf("type-to-search label = %q, want Auto", value)
	}

	m.form.setFocus(settingsFieldTypeToSearch)
	updated, _ := m.updateForm(tea.KeyPressMsg{Code: tea.KeyRight})
	m = updated.(Model)
	if got := m.form.Fields[settingsFieldTypeToSearch].Value; got != 1 {
		t.Fatalf("type-to-search value after right = %d, want 1 (On)", got)
	}
	updated, _ = m.updateForm(tea.KeyPressMsg{Code: tea.KeyRight})
	m = updated.(Model)
	if got := m.form.Fields[settingsFieldTypeToSearch].Value; got != 2 {
		t.Fatalf("type-to-search value after second right = %d, want 2 (Off)", got)
	}

	updated, _ = m.saveSettingsForm()
	m = updated.(Model)
	if m.cfg.Settings.TypeToSearch != config.TypeToSearchOff {
		t.Fatalf("saved typeToSearch = %q, want off", m.cfg.Settings.TypeToSearch)
	}
	if m.cfg.Settings.TypeToSearchEnabled() {
		t.Fatal("type-to-search should be disabled after saving Off")
	}

	loaded, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Settings.TypeToSearch != config.TypeToSearchOff {
		t.Fatalf("persisted typeToSearch = %q, want off", loaded.Settings.TypeToSearch)
	}
}
