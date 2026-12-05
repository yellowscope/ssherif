package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"
)

func editWebForm(t *testing.T, m Model) Model {
	t.Helper()
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()
	ref, ok := m.cfg.FindServerByID("web")
	if !ok {
		t.Fatal("test server missing")
	}
	server := ref.Server
	m.form = newServerForm(ref.Path, &server, m.w())
	m.mode = ModeServerForm
	return m
}

func TestCleanServerFormClosesOnEscape(t *testing.T) {
	m := editWebForm(t, testModel(t))
	updated, _ := m.updateForm(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.form != nil || m.mode != ModeBrowse {
		t.Fatalf("clean form should close: form=%v mode=%v", m.form, m.mode)
	}
}

func TestDirtyServerFormPromptsOnEscape(t *testing.T) {
	m := editWebForm(t, testModel(t))
	m.form.Fields[serverFieldHost].Input.SetValue("changed.example.com")

	updated, _ := m.updateForm(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.mode != ModeConfirmDiscard || m.form == nil {
		t.Fatalf("dirty form should prompt: mode=%v form=%v", m.mode, m.form)
	}
	if m.confirmCursor != 0 {
		t.Fatalf("discard prompt should default to save and close: cursor=%d", m.confirmCursor)
	}
}

func TestDirtyIncludesGroupChange(t *testing.T) {
	m := editWebForm(t, testModel(t))
	if m.form.isDirty() {
		t.Fatal("fresh edit form should not be dirty")
	}
	m.form.DestPath = []string{"prod", "db"}
	if !m.form.isDirty() {
		t.Fatal("group change should make the form dirty")
	}
}

func TestAddFormDirtyAfterTyping(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, m.w())
	if m.form.isDirty() {
		t.Fatal("fresh add form should not be dirty")
	}
	m.form.Fields[serverFieldDisplayName].Input.SetValue("new")
	if !m.form.isDirty() {
		t.Fatal("typed add form should be dirty")
	}
	m.form.Fields[serverFieldDisplayName].Input.SetValue("")
	if m.form.isDirty() {
		t.Fatal("reverting the field should clear dirty state")
	}
}

func moveDiscardCursor(m Model, want int) Model {
	for m.confirmCursor > want {
		updated, _ := m.updateConfirmDiscard(tea.KeyPressMsg{Code: tea.KeyUp})
		m = updated.(Model)
	}
	for m.confirmCursor < want {
		updated, _ := m.updateConfirmDiscard(tea.KeyPressMsg{Code: tea.KeyDown})
		m = updated.(Model)
	}
	return m
}

func TestDiscardModalKeepEditing(t *testing.T) {
	m := editWebForm(t, testModel(t))
	m.form.Fields[serverFieldHost].Input.SetValue("changed.example.com")
	m.mode = ModeConfirmDiscard
	m = moveDiscardCursor(m, 1)

	updated, _ := m.updateConfirmDiscard(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeServerForm || m.form == nil {
		t.Fatalf("keep editing: mode=%v form=%v", m.mode, m.form)
	}
}

func TestDiscardModalKeepEditingOnEscape(t *testing.T) {
	m := editWebForm(t, testModel(t))
	m.form.Fields[serverFieldHost].Input.SetValue("changed.example.com")
	m.mode = ModeConfirmDiscard

	updated, _ := m.updateConfirmDiscard(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.mode != ModeServerForm || m.form == nil {
		t.Fatalf("escape: mode=%v form=%v", m.mode, m.form)
	}
}

func TestDiscardModalDiscard(t *testing.T) {
	m := editWebForm(t, testModel(t))
	m.form.Fields[serverFieldHost].Input.SetValue("changed.example.com")
	m.mode = ModeConfirmDiscard
	m = moveDiscardCursor(m, 2)

	updated, _ := m.updateConfirmDiscard(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeBrowse || m.form != nil {
		t.Fatalf("discard: mode=%v form=%v", m.mode, m.form)
	}
	ref, ok := m.cfg.FindServerByID("web")
	if !ok || ref.Server.Host != "web.example.com" {
		t.Fatalf("discard should not change config: %#v", ref.Server)
	}
}

func TestDiscardModalSave(t *testing.T) {
	m := editWebForm(t, testModel(t))
	m.form.Fields[serverFieldHost].Input.SetValue("changed.example.com")
	m.mode = ModeConfirmDiscard

	m = moveDiscardCursor(m, 0)
	updated, _ := m.updateConfirmDiscard(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeBrowse || m.form != nil {
		t.Fatalf("save: mode=%v form=%v", m.mode, m.form)
	}
	ref, ok := m.cfg.FindServerByID("web")
	if !ok || ref.Server.Host != "changed.example.com" {
		t.Fatalf("save should apply changes: %#v", ref.Server)
	}
}

func TestDiscardModalSaveFailureStaysInForm(t *testing.T) {
	m := editWebForm(t, testModel(t))
	m.form.Fields[serverFieldDisplayName].Input.SetValue("")
	m.mode = ModeConfirmDiscard

	m = moveDiscardCursor(m, 0)
	updated, _ := m.updateConfirmDiscard(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeServerForm || m.form == nil {
		t.Fatalf("failed save should return to form: mode=%v form=%v", m.mode, m.form)
	}
	if m.form.Err == "" {
		t.Fatal("expected a validation error")
	}
}

func TestDiscardModalViewFillsTerminal(t *testing.T) {
	for _, size := range [][2]int{{40, 15}, {80, 24}, {120, 40}} {
		m := editWebForm(t, testModel(t))
		m.width, m.height = size[0], size[1]
		m.form.Fields[serverFieldHost].Input.SetValue("changed.example.com")
		m.mode = ModeConfirmDiscard

		out := ansi.Strip(m.render())
		if got := blockHeight(out); got != m.height {
			t.Fatalf("%dx%d: rendered %d rows, want %d", size[0], size[1], got, m.height)
		}
		for _, want := range []string{"Unsaved changes", "Save and close", "Discard changes", "Keep editing"} {
			if !strings.Contains(out, want) {
				t.Fatalf("%dx%d: missing %q", size[0], size[1], want)
			}
		}
	}
}
