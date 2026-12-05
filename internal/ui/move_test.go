package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"ssherif/internal/config"
)

func TestServerFormGroupFieldDefaults(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()

	add := newServerForm(m.path, nil, m.w())
	if add.Fields[serverFieldGroup].Kind != fieldGroup {
		t.Fatalf("group field kind = %v", add.Fields[serverFieldGroup].Kind)
	}
	if !samePath(add.DestPath, m.path) {
		t.Fatalf("add DestPath = %v, want %v", add.DestPath, m.path)
	}

	ref, ok := m.cfg.FindServerByID("web")
	if !ok {
		t.Fatal("test server missing")
	}
	server := ref.Server
	edit := newServerForm(ref.Path, &server, m.w())
	if !samePath(edit.DestPath, ref.Path) {
		t.Fatalf("edit DestPath = %v, want %v", edit.DestPath, ref.Path)
	}
}

func TestGroupFieldOpensPickerAndSelects(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, m.w())
	m.mode = ModeServerForm
	m.form.setFocus(serverFieldGroup)

	updated, _ := m.updateForm(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeGroupPicker {
		t.Fatalf("mode = %v, want group picker", m.mode)
	}
	if len(m.groupChoices) != 3 {
		t.Fatalf("group choices = %d, want 3", len(m.groupChoices))
	}

	for i, choice := range m.groupChoices {
		if samePath(choice.Path, []string{"prod", "db"}) {
			m.groupCursor = i
		}
	}
	updated, _ = m.updateGroupPicker(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeServerForm {
		t.Fatalf("mode = %v, want server form", m.mode)
	}
	if !samePath(m.form.DestPath, []string{"prod", "db"}) {
		t.Fatalf("DestPath = %v, want prod/db", m.form.DestPath)
	}
	if m.form.Focus != serverFieldGroup {
		t.Fatalf("focus = %d, want group field", m.form.Focus)
	}
}

func TestGroupPickerCancelKeepsDestination(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, m.w())
	m.mode = ModeServerForm
	m.form.setFocus(serverFieldGroup)

	updated, _ := m.openGroupPicker()
	m = updated.(Model)
	for i, choice := range m.groupChoices {
		if samePath(choice.Path, []string{"prod", "db"}) {
			m.groupCursor = i
		}
	}
	updated, _ = m.updateGroupPicker(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.mode != ModeServerForm || !samePath(m.form.DestPath, []string{"prod"}) {
		t.Fatalf("cancel: mode=%v dest=%v", m.mode, m.form.DestPath)
	}
}

func TestAddServerToChosenGroup(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, m.w())
	m.form.Fields[serverFieldDisplayName].Input.SetValue("New Box")
	m.form.Fields[serverFieldHost].Input.SetValue("new.example.com")
	m.form.DestPath = []string{"prod", "db"}

	updated, _ := m.saveServerForm()
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("mode = %v", m.mode)
	}
	ref, ok := m.cfg.FindServerByID("new-box")
	if !ok {
		t.Fatal("new server missing")
	}
	if !samePath(ref.Path, []string{"prod", "db"}) {
		t.Fatalf("server path = %v, want prod/db", ref.Path)
	}
	if !samePath(m.path, []string{"prod"}) {
		t.Fatalf("browse path = %v, want to stay in prod", m.path)
	}
	if !strings.Contains(m.notice, "Production / Databases") {
		t.Fatalf("notice = %q", m.notice)
	}
	loaded, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatalf("saved config: %v", err)
	}
	if got, ok := loaded.FindServerByID("new-box"); !ok || !samePath(got.Path, []string{"prod", "db"}) {
		t.Fatalf("persisted server = %#v, %v", got, ok)
	}
}

func TestEditServerMovesGroup(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	ref, ok := m.cfg.FindServerByID("web")
	if !ok {
		t.Fatal("test server missing")
	}
	server := ref.Server
	m.form = newServerForm(ref.Path, &server, m.w())
	m.form.DestPath = []string{"prod", "db"}

	updated, _ := m.saveServerForm()
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("mode = %v", m.mode)
	}
	moved, ok := m.cfg.FindServerByID("web")
	if !ok || !samePath(moved.Path, []string{"prod", "db"}) {
		t.Fatalf("moved server = %#v, %v", moved, ok)
	}
	if prod := m.cfg.GroupAt([]string{"prod"}); len(prod.Servers) != 0 {
		t.Fatalf("source group still has servers: %#v", prod.Servers)
	}
	if !samePath(m.path, []string{"prod"}) {
		t.Fatalf("browse path = %v, want to stay in prod", m.path)
	}
	if !strings.Contains(m.notice, "Moved to") {
		t.Fatalf("notice = %q", m.notice)
	}
	loaded, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatalf("saved config: %v", err)
	}
	if got, ok := loaded.FindServerByID("web"); !ok || !samePath(got.Path, []string{"prod", "db"}) {
		t.Fatalf("persisted server = %#v, %v", got, ok)
	}
}

func TestGroupPickerViewFillsTerminal(t *testing.T) {
	for _, size := range [][2]int{{40, 15}, {80, 24}, {120, 40}} {
		m := testModel(t)
		m.width, m.height = size[0], size[1]
		m.path = []string{"prod"}
		m.rebuildRows()
		m.form = newServerForm(m.path, nil, m.w())
		m.mode = ModeServerForm
		updated, _ := m.openGroupPicker()
		m = updated.(Model)

		out := m.render()
		if got := blockHeight(out); got != m.height {
			t.Fatalf("%dx%d: rendered %d rows, want %d", size[0], size[1], got, m.height)
		}
		if !strings.Contains(out, "Choose destination") || !strings.Contains(out, "Destination:") {
			t.Fatalf("%dx%d: picker content missing", size[0], size[1])
		}
	}
}

func TestGroupPickerMouseSelects(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, m.w())
	m.mode = ModeServerForm
	updated, _ := m.openGroupPicker()
	m = updated.(Model)

	m = clickXY(m, 2, m.pageHeaderTop()+2)
	if m.mode != ModeServerForm {
		t.Fatalf("mouse select did not return to form: mode=%v", m.mode)
	}
	if !samePath(m.form.DestPath, []string{"prod", "db"}) {
		t.Fatalf("DestPath = %v, want prod/db", m.form.DestPath)
	}
}

func TestAddServerAtRoot(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.rebuildRows()

	updated, _ := m.openNewServerForm()
	m = updated.(Model)
	if m.mode != ModeServerForm {
		t.Fatalf("mode = %v, want server form", m.mode)
	}
	if !samePath(m.form.DestPath, nil) {
		t.Fatalf("root add DestPath = %v, want top level", m.form.DestPath)
	}

	m.form.Fields[serverFieldDisplayName].Input.SetValue("Root Box")
	m.form.Fields[serverFieldHost].Input.SetValue("root.example.com")
	updated, _ = m.saveServerForm()
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("mode = %v, want browse", m.mode)
	}

	ref, ok := m.cfg.FindServerByID("root-box")
	if !ok || len(ref.Path) != 0 {
		t.Fatalf("root server = %#v, %v", ref, ok)
	}
	found := false
	for _, row := range m.rows {
		if row.Kind == RowServer && row.ServerID == "root-box" {
			found = true
		}
	}
	if !found {
		t.Fatalf("root server missing from browse rows: %#v", m.rows)
	}

	loaded, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got, ok := loaded.FindServerByID("root-box"); !ok || len(got.Path) != 0 {
		t.Fatalf("persisted root server = %#v, %v", got, ok)
	}
}

func TestMoveServerToTopLevel(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()

	ref, ok := m.cfg.FindServerByID("web")
	if !ok {
		t.Fatal("test server missing")
	}
	server := ref.Server
	m.form = newServerForm(ref.Path, &server, m.w())
	m.form.DestPath = nil

	updated, _ := m.saveServerForm()
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("mode = %v, want browse", m.mode)
	}
	moved, ok := m.cfg.FindServerByID("web")
	if !ok || len(moved.Path) != 0 {
		t.Fatalf("moved server = %#v, %v", moved, ok)
	}
	if len(m.cfg.Servers) != 1 || m.cfg.Servers[0].ID != "web" {
		t.Fatalf("root servers = %#v", m.cfg.Servers)
	}
}

func TestGroupPickerOffersTopLevel(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, m.w())
	m.mode = ModeServerForm

	updated, _ := m.openGroupPicker()
	m = updated.(Model)
	if len(m.groupChoices) == 0 || !m.groupChoices[0].Root {
		t.Fatalf("first group choice = %#v, want top level", m.groupChoices)
	}

	m.groupCursor = 0
	updated, _ = m.chooseGroup()
	m = updated.(Model)
	if m.form == nil || !samePath(m.form.DestPath, nil) {
		t.Fatalf("chosen DestPath = %v, want top level", m.form.DestPath)
	}
}
