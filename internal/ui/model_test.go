package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"ssherif/internal/config"
	"ssherif/internal/probe"
	"ssherif/internal/session"
	"ssherif/internal/ssh"
)

func testModel(t *testing.T) Model {
	t.Helper()
	cfg := config.New()
	cfg.Groups = []config.Group{
		{
			ID:   "prod",
			Name: "Production",
			Servers: []config.Server{
				{
					ID: "web", DisplayName: "Web", Host: "web.example.com",
					Port: 22, Username: "deploy", Tags: []string{"web", "prod"},
				},
			},
			Subgroups: []config.Group{
				{
					ID:   "db",
					Name: "Databases",
					Servers: []config.Server{
						{
							ID: "db1", DisplayName: "DB", Host: "db.example.com",
							Port: 22, Username: "dba", Tags: []string{"db", "prod"},
						},
					},
				},
			},
		},
	}
	if _, err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	return New(Options{
		Config:     cfg,
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Prober:     probe.New(100*time.Millisecond, 1),
	})
}

func TestBrowsePageKeys(t *testing.T) {
	cfg := config.New()
	for i := 0; i < 60; i++ {
		cfg.Servers = append(cfg.Servers, config.Server{
			ID:          fmt.Sprintf("s%02d", i),
			DisplayName: fmt.Sprintf("server-%02d", i),
			Host:        fmt.Sprintf("host-%02d.example.com", i),
			Port:        22,
		})
	}
	if _, err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	m := New(Options{
		Config:     cfg,
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Prober:     probe.New(100*time.Millisecond, 1),
	})
	m.width, m.height = 80, 24
	m.rebuildRows()
	if len(m.rows) != 61 {
		t.Fatalf("rows = %d, want 61 (60 servers + Local shell)", len(m.rows))
	}

	page := m.browseListHeight()
	if page <= 1 {
		t.Fatalf("page height = %d, want more than 1", page)
	}

	updated, _ := m.updateBrowse(tea.KeyPressMsg{Code: tea.KeyPgDown})
	m = updated.(Model)
	if m.cursor != page {
		t.Fatalf("pgdown cursor = %d, want %d", m.cursor, page)
	}

	updated, _ = m.updateBrowse(tea.KeyPressMsg{Code: tea.KeyPgUp})
	m = updated.(Model)
	if m.cursor != 0 {
		t.Fatalf("pgup cursor = %d, want 0", m.cursor)
	}

	m.mode = ModeSearch
	m.rebuildRows()
	page = m.browseListHeight()
	updated, _ = m.updateSearch(tea.KeyPressMsg{Code: tea.KeyPgDown})
	m = updated.(Model)
	if m.cursor != page {
		t.Fatalf("search pgdown cursor = %d, want %d", m.cursor, page)
	}
}

func TestHierarchicalNavigation(t *testing.T) {
	m := testModel(t)
	if len(m.rows) != 2 || m.rows[0].Kind != RowGroup || m.rows[0].GroupID != "prod" || m.rows[1].Kind != RowLocal {
		t.Fatalf("root rows = %#v", m.rows)
	}

	m.path = []string{"prod"}
	m.rebuildRows()
	if len(m.rows) != 2 {
		t.Fatalf("prod rows len = %d: %#v", len(m.rows), m.rows)
	}
	if m.rows[0].Kind != RowGroup || m.rows[0].GroupID != "db" {
		t.Fatalf("first row = %#v", m.rows[0])
	}
	if m.rows[1].Kind != RowServer || m.rows[1].ServerID != "web" {
		t.Fatalf("second row = %#v", m.rows[1])
	}
}

func TestGlobalSearch(t *testing.T) {
	m := testModel(t)
	m.mode = ModeSearch
	m.query = "db"
	m.rebuildRows()
	if len(m.rows) != 1 || m.rows[0].ServerID != "db1" {
		t.Fatalf("search rows = %#v", m.rows)
	}
	if m.rows[0].Breadcrumb != "Production / Databases" {
		t.Fatalf("breadcrumb = %q", m.rows[0].Breadcrumb)
	}

	m.query = "example.com"
	m.rebuildRows()
	if len(m.rows) != 2 {
		t.Fatalf("host search rows = %#v", m.rows)
	}
}

func TestTagFilterIsAND(t *testing.T) {
	m := testModel(t)
	m.mode = ModeBrowse
	m.selected["prod"] = true
	m.selected["db"] = true
	m.rebuildRows()
	if len(m.rows) != 1 || m.rows[0].ServerID != "db1" {
		t.Fatalf("filtered rows = %#v", m.rows)
	}

	delete(m.selected, "db")
	m.selected["web"] = true
	m.rebuildRows()
	if len(m.rows) != 1 || m.rows[0].ServerID != "web" {
		t.Fatalf("filtered rows = %#v", m.rows)
	}
}

func TestGroupTagSearchAndFilter(t *testing.T) {
	cfg := config.New()
	cfg.Groups = []config.Group{
		{
			ID:   "aws",
			Name: "Amazon Web Services",
			Tags: []string{"aws"},
			Servers: []config.Server{
				{ID: "web", DisplayName: "web", Host: "web.example.com", Port: 22},
			},
			Subgroups: []config.Group{
				{
					ID:   "rds",
					Name: "RDS",
					Tags: []string{"data"},
					Servers: []config.Server{
						{ID: "pg", DisplayName: "pg", Host: "pg.example.com", Port: 22},
					},
				},
			},
		},
	}
	if _, err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	m := New(Options{
		Config:     cfg,
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Prober:     probe.New(100*time.Millisecond, 1),
	})

	m.mode = ModeSearch
	m.query = "aws"
	m.rebuildRows()
	if len(m.rows) != 2 {
		t.Fatalf("group tag search rows = %#v", m.rows)
	}

	m.query = "amazon"
	m.rebuildRows()
	if len(m.rows) != 2 {
		t.Fatalf("group name search rows = %#v", m.rows)
	}

	m.query = ""
	m.mode = ModeBrowse
	m.selected["aws"] = true
	m.rebuildRows()
	if len(m.rows) != 2 {
		t.Fatalf("inherited tag filter rows = %#v", m.rows)
	}

	delete(m.selected, "aws")
	m.selected["data"] = true
	m.rebuildRows()
	if len(m.rows) != 1 || m.rows[0].ServerID != "pg" {
		t.Fatalf("subgroup tag filter rows = %#v", m.rows)
	}
}

func TestSaveGroupFormWithTags(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()

	m.form = newGroupForm(m.path, nil, 80)
	m.form.Fields[groupFieldName].Input.SetValue("Cloud")
	m.form.Fields[groupFieldTags].Input.SetValue("aws, cloud, AWS")
	updated, _ := m.saveGroupForm()
	m = updated.(Model)

	group := m.cfg.GroupAt([]string{"prod", "cloud"})
	if group == nil {
		t.Fatal("new group missing")
	}
	if len(group.Tags) != 2 || group.Tags[0] != "aws" || group.Tags[1] != "cloud" {
		t.Fatalf("group tags = %#v", group.Tags)
	}

	existing := *m.cfg.GroupAt([]string{"prod"})
	existing.Tags = []string{"prod"}
	m.form = newGroupForm([]string{"prod"}, &existing, 80)
	m.form.Fields[groupFieldTags].Input.SetValue("production")
	updated, _ = m.saveGroupForm()
	m = updated.(Model)

	if got := m.cfg.GroupAt([]string{"prod"}); got == nil || got.Name != "Production" || len(got.Tags) != 1 || got.Tags[0] != "production" {
		t.Fatalf("edited group = %#v", got)
	}
}

func TestSaveServerForm(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, 80)
	m.form.Fields[serverFieldDisplayName].Input.SetValue("New Web")
	m.form.Fields[serverFieldHost].Input.SetValue("new.example.com")
	m.form.Fields[serverFieldPort].Input.SetValue("2222")
	m.form.Fields[serverFieldUsername].Input.SetValue("deploy")
	m.form.Fields[serverFieldTags].Input.SetValue("web, prod")

	updated, _ := m.saveServerForm()
	m = updated.(Model)

	group := m.cfg.GroupAt([]string{"prod"})
	if group == nil {
		t.Fatal("prod group missing")
	}
	if len(group.Servers) != 2 {
		t.Fatalf("servers len = %d", len(group.Servers))
	}
	var found bool
	for _, s := range group.Servers {
		if s.DisplayName == "New Web" {
			found = true
			if s.Port != 2222 || s.ID != "new-web" {
				t.Fatalf("saved server = %#v", s)
			}
			if len(s.Tags) != 2 {
				t.Fatalf("tags = %#v", s.Tags)
			}
		}
	}
	if !found {
		t.Fatal("new server not found")
	}
	if _, _, err := config.Load(m.cfgPath); err != nil {
		t.Fatalf("saved config cannot be loaded: %v", err)
	}
}

func TestFormValidation(t *testing.T) {
	m := testModel(t)
	m.form = newServerForm([]string{"prod"}, nil, 80)
	m.form.Fields[serverFieldDisplayName].Input.SetValue("")
	m.form.Fields[serverFieldHost].Input.SetValue("host")
	updated, _ := m.saveServerForm()
	m = updated.(Model)
	if m.form == nil || m.form.Err == "" {
		t.Fatalf("expected form validation error, form=%#v", m.form)
	}
}

func TestEscapeQuitsAtTopLevel(t *testing.T) {
	m := testModel(t)
	if len(m.path) != 0 {
		t.Fatalf("expected top level, path = %v", m.path)
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd == nil {
		t.Fatal("esc at top level should quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("esc at top level returned %T, want tea.QuitMsg", cmd())
	}
}

func TestEscapeGoesUpInsideGroup(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got := updated.(Model)
	if len(got.path) != 0 {
		t.Fatalf("esc inside group should go up, path = %v", got.path)
	}
}

func TestRightArrowDoesNotConnectServer(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	m = updated.(Model)
	if m.mode != ModeBrowse || m.errMsg != "" {
		t.Fatalf("right arrow connected to server: mode=%v err=%q", m.mode, m.errMsg)
	}
}

func TestEnterConnectsServer(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.errMsg == "" {
		t.Fatal("enter did not attempt to connect")
	}
}

func TestForegroundOpenBypassesTmux(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()
	m.builder = &ssh.Builder{Binary: "/bin/ssh", SelfPath: "/bin/ssherif"}
	m.sessions = session.NewManager("/bin/tmux", "test")
	m.sessionMode = config.SessionModeTmux

	updated, cmd := m.Update(press("ctrl+f"))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("foreground open did not start a command")
	}
	if !strings.Contains(m.notice, "tmux bypassed") {
		t.Fatalf("foreground open notice = %q", m.notice)
	}
	if m.sessionChoice != nil {
		t.Fatal("foreground open should not show the tmux reconnect picker")
	}
}

func TestForegroundOpenIgnoresGroups(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.builder = &ssh.Builder{Binary: "/bin/ssh", SelfPath: "/bin/ssherif"}
	m.sessions = session.NewManager("/bin/tmux", "test")
	m.sessionMode = config.SessionModeTmux

	updated, cmd := m.Update(press("ctrl+f"))
	m = updated.(Model)
	if cmd != nil || m.errMsg != "" {
		t.Fatalf("foreground open on a group should be a no-op: cmd=%v err=%q", cmd, m.errMsg)
	}
}

func TestRightArrowStillOpensGroup(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 0
	m.rebuildRows()

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	m = updated.(Model)
	if len(m.path) != 2 || m.path[1] != "db" {
		t.Fatalf("right arrow did not open group: path=%v", m.path)
	}
}

func TestHashSearchMatchesTagsOnly(t *testing.T) {
	m := testModel(t)
	m.mode = ModeSearch

	m.query = "#prod"
	m.rebuildRows()
	if len(m.rows) != 2 {
		t.Fatalf("#prod rows = %#v", m.rows)
	}

	m.query = "#db"
	m.rebuildRows()
	if len(m.rows) != 1 || m.rows[0].ServerID != "db1" {
		t.Fatalf("#db rows = %#v", m.rows)
	}

	m.query = "#web"
	m.rebuildRows()
	if len(m.rows) != 1 || m.rows[0].ServerID != "web" {
		t.Fatalf("#web rows = %#v", m.rows)
	}

	m.query = "#example.com"
	m.rebuildRows()
	if len(m.rows) != 0 {
		t.Fatalf("#example.com should not match hosts: %#v", m.rows)
	}

	m.query = "#"
	m.rebuildRows()
	if len(m.rows) != 2 {
		t.Fatalf("bare # should show all servers: %#v", m.rows)
	}
}

func TestHashSearchMultipleTagTerms(t *testing.T) {
	m := testModel(t)
	m.mode = ModeSearch

	m.query = "#prod web"
	m.rebuildRows()
	if len(m.rows) != 1 || m.rows[0].ServerID != "web" {
		t.Fatalf("#prod web rows = %#v", m.rows)
	}

	m.query = "#prod missing"
	m.rebuildRows()
	if len(m.rows) != 0 {
		t.Fatalf("#prod missing rows = %#v", m.rows)
	}
}

func TestHashSearchIncludesGroupTags(t *testing.T) {
	cfg := config.New()
	cfg.Groups = []config.Group{{
		ID:   "aws",
		Name: "Amazon Web Services",
		Tags: []string{"cloud"},
		Servers: []config.Server{
			{ID: "web", DisplayName: "web", Host: "web.example.com", Port: 22},
		},
	}}
	if _, err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	m := New(Options{
		Config:     cfg,
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		Prober:     probe.New(100*time.Millisecond, 1),
	})
	m.mode = ModeSearch
	m.query = "#cloud"
	m.rebuildRows()
	if len(m.rows) != 1 || m.rows[0].ServerID != "web" {
		t.Fatalf("#cloud rows = %#v", m.rows)
	}
}

func TestDeleteConfirmUsesArrowSelection(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	updated, _ := m.openDeleteConfirm()
	m = updated.(Model)
	if m.mode != ModeConfirmDelete || m.confirmCursor != 0 {
		t.Fatalf("delete confirm should default to cancel: mode=%v cursor=%d", m.mode, m.confirmCursor)
	}

	// Enter on the default option cancels.
	updated, _ = m.updateConfirm(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeBrowse || m.confirm != nil {
		t.Fatalf("cancel: mode=%v confirm=%v", m.mode, m.confirm)
	}
	if _, ok := m.cfg.FindServerByID("web"); !ok {
		t.Fatal("cancel should not delete the server")
	}

	// Down selects the destructive option; Enter applies it.
	updated, _ = m.openDeleteConfirm()
	m = updated.(Model)
	updated, _ = m.updateConfirm(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(Model)
	if m.confirmCursor != 1 {
		t.Fatalf("down did not select destructive option: cursor=%d", m.confirmCursor)
	}
	updated, _ = m.updateConfirm(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("delete: mode=%v", m.mode)
	}
	if _, ok := m.cfg.FindServerByID("web"); ok {
		t.Fatal("destructive option should delete the server")
	}
}

func TestDeleteConfirmNamesServerOnceAndShowsHost(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.cursor = 1 // web
	m.rebuildRows()

	updated, _ := m.openDeleteConfirm()
	m = updated.(Model)
	if m.confirm == nil {
		t.Fatal("confirm missing")
	}
	if m.confirm.Title != `Delete server "Web"?` {
		t.Fatalf("confirm title = %q", m.confirm.Title)
	}
	if strings.Contains(m.confirm.Body, "Delete") {
		t.Fatalf("body should not repeat the action: %q", m.confirm.Body)
	}
	lines := strings.Split(m.confirm.Body, "\n")
	if len(lines) < 1 || lines[0] != "deploy@web.example.com" {
		t.Fatalf("first body line should be the connection host: %q", m.confirm.Body)
	}
	if strings.Contains(m.confirm.Body, "(deploy@") {
		t.Fatalf("host should not be in parentheses: %q", m.confirm.Body)
	}
}

func TestDeleteGroupConfirmSpellsOutCascade(t *testing.T) {
	m := testModel(t)
	m.selectGroup("prod") // Production (Local shell is the first root row)

	updated, _ := m.openDeleteConfirm()
	m = updated.(Model)
	if m.confirm == nil || !m.confirm.IsGroup {
		t.Fatalf("expected a group confirm: %#v", m.confirm)
	}
	if m.confirm.Title != `Delete group "Production"?` {
		t.Fatalf("confirm title = %q", m.confirm.Title)
	}
	if want := "2 servers and 1 subgroup will be deleted with it."; !strings.Contains(m.confirm.Body, want) {
		t.Fatalf("confirm body = %q, want %q", m.confirm.Body, want)
	}
	if !strings.Contains(m.confirm.Body, "This cannot be undone.") {
		t.Fatalf("confirm body missing irreversibility note: %q", m.confirm.Body)
	}
}

func TestDeleteEmptyGroupConfirmOmitsCounts(t *testing.T) {
	m := testModel(t)
	m.cfg.Groups = append(m.cfg.Groups, config.Group{ID: "empty", Name: "Empty"})
	m.rebuildRows()
	m.cursor = 0
	for i, row := range m.rows {
		if row.Kind == RowGroup && row.GroupID == "empty" {
			m.cursor = i
			break
		}
	}

	updated, _ := m.openDeleteConfirm()
	m = updated.(Model)
	if m.confirm == nil || !m.confirm.IsGroup {
		t.Fatalf("expected a group confirm: %#v", m.confirm)
	}
	if strings.Contains(m.confirm.Body, "will be deleted with it") {
		t.Fatalf("empty group should not list contents: %q", m.confirm.Body)
	}
	if m.confirm.Body != "This cannot be undone." {
		t.Fatalf("empty group body = %q", m.confirm.Body)
	}
}

func TestDeleteAndDelKeysOpenDeleteConfirm(t *testing.T) {
	cases := map[string]tea.KeyPressMsg{
		"ctrl+d": press("ctrl+d"),
		"delete": {Code: tea.KeyDelete},
	}
	for name, msg := range cases {
		t.Run(name, func(t *testing.T) {
			m := testModel(t)
			m.path = []string{"prod"}
			m.cursor = 1 // web
			m.rebuildRows()

			updated, _ := m.Update(msg)
			m = updated.(Model)
			if m.mode != ModeConfirmDelete || m.confirm == nil {
				t.Fatalf("%s did not open the delete confirm: mode=%v confirm=%v", name, m.mode, m.confirm)
			}
			if !strings.Contains(m.confirm.Title, "Web") {
				t.Fatalf("%s confirm title = %q, want the selected server", name, m.confirm.Title)
			}
		})
	}
}
