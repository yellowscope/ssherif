package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"ssherif/internal/config"
)

func TestCtrlStyleTypingStartsSearch(t *testing.T) {
	plainKeys := []string{
		"a", "g", "i", "e", "d", "p", "C", "r", "R", "s", "S", "?", "q", "f", "t",
		"j", "k", "h", "l", "x", "c", "n", "b",
	}
	for _, raw := range plainKeys {
		t.Run(raw, func(t *testing.T) {
			m := testModel(t)
			m.width, m.height = 80, 24
			updated, _ := m.Update(press(raw))
			got := updated.(Model)
			if got.mode != ModeSearch {
				t.Fatalf("typing %q: mode = %v, want search", raw, got.mode)
			}
			if got.query != raw {
				t.Fatalf("typing %q: query = %q, want %q", raw, got.query, raw)
			}
		})
	}
}

func TestCtrlStyleTypeToSearchDisabledIgnoresPlainActionLetters(t *testing.T) {
	plainKeys := []string{
		"t", "a", "g", "i", "e", "d", "p", "C", "r", "R", "s", "S", "?", "q", "f",
	}
	for _, raw := range plainKeys {
		t.Run(raw, func(t *testing.T) {
			m := testModel(t)
			m.width, m.height = 80, 24
			m.cfg.Settings.TypeToSearch = config.TypeToSearchOff
			before := m.mode
			_, cmd := m.Update(press(raw))
			if m.mode != before {
				t.Fatalf("plain %q changed mode from %v to %v", raw, before, m.mode)
			}
			if cmd != nil {
				t.Fatalf("plain %q returned a command with type-to-search off", raw)
			}
		})
	}
}

func TestTypeToSearchSequenceAndFiltering(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24

	updated, _ := m.Update(press("d"))
	m = updated.(Model)
	if m.mode != ModeSearch || m.query != "d" {
		t.Fatalf("first char: mode=%v query=%q", m.mode, m.query)
	}

	updated, _ = m.Update(press("b"))
	m = updated.(Model)
	if m.mode != ModeSearch || m.query != "db" {
		t.Fatalf("second char: mode=%v query=%q", m.mode, m.query)
	}
	if len(m.rows) != 1 || m.rows[0].ServerID != "db1" {
		t.Fatalf("filtered rows = %#v, want db1", m.rows)
	}
}

func TestTypeToSearchInputRules(t *testing.T) {
	cases := []struct {
		name      string
		msg       tea.KeyPressMsg
		wantMode  Mode
		wantQuery string
	}{
		{"unicode", press("é"), ModeSearch, "é"},
		{"paste", press("web prod"), ModeSearch, "web prod"},
		{"space", press(" "), ModeBrowse, ""},
		{"newline", tea.KeyPressMsg{Code: 'a', Text: "a\n"}, ModeBrowse, ""},
		{"slash opens empty search", press("/"), ModeSearch, ""},
		{"ctrl+w opens empty search", press("ctrl+w"), ModeSearch, ""},
		{"ctrl+a still adds server", press("ctrl+a"), ModeServerForm, ""},
		{"f1 opens keys", tea.KeyPressMsg{Code: tea.KeyF1}, ModeKeys, ""},
		{"f2 opens manual", tea.KeyPressMsg{Code: tea.KeyF2}, ModeHelp, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := testModel(t)
			m.width, m.height = 80, 24
			updated, _ := m.Update(tc.msg)
			got := updated.(Model)
			if got.mode != tc.wantMode {
				t.Fatalf("mode = %v, want %v", got.mode, tc.wantMode)
			}
			if got.query != tc.wantQuery {
				t.Fatalf("query = %q, want %q", got.query, tc.wantQuery)
			}
		})
	}
}

func TestTypeToSearchCanBeDisabledAndIgnoresSingleStyle(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.cfg.Settings.TypeToSearch = config.TypeToSearchOff
	updated, _ := m.Update(press("a"))
	m = updated.(Model)
	if m.mode != ModeBrowse || m.query != "" {
		t.Fatalf("disabled type-to-search: mode=%v query=%q", m.mode, m.query)
	}

	// Bare / still opens an empty search when type-to-search is off.
	updated, _ = m.Update(press("/"))
	m = updated.(Model)
	if m.mode != ModeSearch || m.query != "" {
		t.Fatalf("slash with type-to-search off: mode=%v query=%q", m.mode, m.query)
	}

	m = testModel(t)
	m.width, m.height = 80, 24
	m.cfg.Settings.KeyStyle = config.KeyStyleSingle
	m.cfg.Settings.TypeToSearch = config.TypeToSearchOn
	m.keys = KeyMapForStyle(config.KeyStyleSingle)
	updated, _ = m.Update(press("a"))
	m = updated.(Model)
	if m.mode != ModeServerForm || m.query != "" {
		t.Fatalf("single-key auto/explicit type-to-search: mode=%v query=%q", m.mode, m.query)
	}
}

func TestCtrlStyleActionShortcuts(t *testing.T) {
	cases := []struct {
		name string
		msg  tea.KeyPressMsg
		mode Mode
	}{
		{"search", press("ctrl+w"), ModeSearch},
		{"tags", press("ctrl+t"), ModeTagPicker},
		{"add server", press("ctrl+a"), ModeServerForm},
		{"add group", press("ctrl+g"), ModeGroupForm},
		{"delete", press("ctrl+d"), ModeConfirmDelete},
		{"settings", press("ctrl+s"), ModeSettings},
		{"keys", tea.KeyPressMsg{Code: tea.KeyF1}, ModeKeys},
		{"manual", tea.KeyPressMsg{Code: tea.KeyF2}, ModeHelp},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := testModel(t)
			m.width, m.height = 80, 24
			m.selectGroup("prod")
			updated, _ := m.Update(tc.msg)
			got := updated.(Model)
			if got.mode != tc.mode {
				t.Fatalf("mode = %v, want %v", got.mode, tc.mode)
			}
		})
	}
}

func TestCtrlStyleQuitShortcut(t *testing.T) {
	m := testModel(t)
	_, cmd := m.Update(press("ctrl+q"))
	if cmd == nil {
		t.Fatal("ctrl+q should quit when no sessions are running")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("ctrl+q returned %T, want tea.QuitMsg", cmd())
	}
}

func TestSingleKeyStylePreservesLetterShortcuts(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.cfg.Settings.KeyStyle = config.KeyStyleSingle
	m.keys = KeyMapForStyle(config.KeyStyleSingle)

	updated, _ := m.Update(press("a"))
	m = updated.(Model)
	if m.mode != ModeServerForm {
		t.Fatalf("single-key a: mode = %v, want server form", m.mode)
	}

	m = testModel(t)
	m.width, m.height = 80, 24
	m.cfg.Settings.KeyStyle = config.KeyStyleSingle
	m.keys = KeyMapForStyle(config.KeyStyleSingle)
	updated, _ = m.Update(press("ctrl+a"))
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("ctrl+a in single-key style changed mode to %v", m.mode)
	}

	m = testModel(t)
	m.width, m.height = 80, 24
	m.cfg.Settings.KeyStyle = config.KeyStyleSingle
	m.keys = KeyMapForStyle(config.KeyStyleSingle)
	updated, _ = m.Update(press("?"))
	m = updated.(Model)
	if m.mode != ModeHelp {
		t.Fatalf("single-key ?: mode = %v, want help", m.mode)
	}
}

func TestModalScreensFollowKeyStyle(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.mode = ModeCredentials

	updated, _ := m.updateCredentials(press("a"))
	m = updated.(Model)
	if m.mode != ModeCredentials {
		t.Fatalf("plain a in credentials opened mode %v in Ctrl style", m.mode)
	}
	updated, _ = m.updateCredentials(press("ctrl+a"))
	m = updated.(Model)
	if m.mode != ModeCredentialForm {
		t.Fatalf("ctrl+a in credentials: mode = %v, want credential form", m.mode)
	}

	m.keys = KeyMapForStyle(config.KeyStyleSingle)
	m.mode = ModeCredentials
	updated, _ = m.updateCredentials(press("a"))
	m = updated.(Model)
	if m.mode != ModeCredentialForm {
		t.Fatalf("single-key a in credentials: mode = %v, want credential form", m.mode)
	}
}

func TestTagPickerClearFollowsKeyStyle(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.mode = ModeTagPicker
	m.refreshTags()
	m.selected = map[string]bool{"prod": true}

	updated, _ := m.updateTagPicker(press("c"))
	m = updated.(Model)
	if len(m.selected) != 1 {
		t.Fatalf("plain c cleared tags in Ctrl style: %#v", m.selected)
	}
	updated, _ = m.updateTagPicker(press("ctrl+x"))
	m = updated.(Model)
	if len(m.selected) != 0 {
		t.Fatalf("ctrl+x did not clear tags: %#v", m.selected)
	}

	m.keys = KeyMapForStyle(config.KeyStyleSingle)
	m.selected = map[string]bool{"prod": true}
	updated, _ = m.updateTagPicker(press("c"))
	m = updated.(Model)
	if len(m.selected) != 0 {
		t.Fatalf("single-key c did not clear tags: %#v", m.selected)
	}
}

func TestSessionsKeysFollowKeyStyle(t *testing.T) {
	list := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n"
	m, _ := sessionTestModel(t, list)
	updated, _ := m.openSessions()
	m = updated.(Model)

	updated, _ = m.updateSessions(press("x"))
	m = updated.(Model)
	if m.mode != ModeSessions {
		t.Fatalf("plain x opened mode %v in Ctrl style", m.mode)
	}
	updated, _ = m.updateSessions(press("ctrl+x"))
	m = updated.(Model)
	if m.mode != ModeConfirmKill {
		t.Fatalf("ctrl+x: mode = %v, want kill confirm", m.mode)
	}

	m.keys = KeyMapForStyle(config.KeyStyleSingle)
	m.mode = ModeSessions
	updated, _ = m.updateSessions(press("x"))
	m = updated.(Model)
	if m.mode != ModeConfirmKill {
		t.Fatalf("single-key x: mode = %v, want kill confirm", m.mode)
	}
}

func TestReloadAppliesKeyStyle(t *testing.T) {
	m := testModel(t)
	cfg := m.cfg.Clone()
	cfg.Settings.KeyStyle = config.KeyStyleSingle
	if err := cfg.Save(m.cfgPath); err != nil {
		t.Fatalf("Save: %v", err)
	}

	updated, _ := m.reload()
	m = updated.(Model)
	if keys := m.keys.AddServer.Keys(); len(keys) != 1 || keys[0] != "a" {
		t.Fatalf("reloaded add-server keys = %#v, want single-key style", keys)
	}
}
