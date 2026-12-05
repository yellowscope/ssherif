package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"ssherif/internal/config"
)

func writeKnownHosts(t *testing.T, hosts ...string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var lines []string
	for _, host := range hosts {
		lines = append(lines, host+" ssh-ed25519 AAAA")
	}
	if err := os.WriteFile(filepath.Join(sshDir, "known_hosts"), []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatalf("write known_hosts: %v", err)
	}
}

func TestImportHostsIntoCurrentGroup(t *testing.T) {
	writeKnownHosts(t, "web.example.com", "new.example.com")

	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()

	updated, _ := m.openHostPicker()
	m = updated.(Model)
	if m.mode != ModeHostPicker {
		t.Fatalf("mode = %v, want ModeHostPicker", m.mode)
	}
	if len(m.hostChoices) != 1 || m.hostChoices[0].Host != "new.example.com" {
		t.Fatalf("hostChoices = %#v", m.hostChoices)
	}
	if m.hostHidden != 1 {
		t.Fatalf("hostHidden = %d, want 1", m.hostHidden)
	}

	updated, _ = m.importHosts()
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("mode = %v, want ModeBrowse", m.mode)
	}

	cfg, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	ref, ok := cfg.FindServerByID("new-example-com")
	if !ok {
		t.Fatalf("imported server not saved: %#v", cfg.AllServers())
	}
	if ref.Server.Host != "new.example.com" || len(ref.Path) != 1 || ref.Path[0] != "prod" {
		t.Fatalf("imported server = %#v", ref)
	}
}

func TestImportHostsCreatesImportedGroupAtRoot(t *testing.T) {
	writeKnownHosts(t, "alpha.example.com")

	m := testModel(t)
	updated, _ := m.openHostPicker()
	m = updated.(Model)
	updated, _ = m.importHosts()
	m = updated.(Model)

	if len(m.path) != 1 || m.path[0] != "imported" {
		t.Fatalf("path after import = %#v, want imported group", m.path)
	}

	cfg, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	group := cfg.GroupAt([]string{"imported"})
	if group == nil || group.Name != "Imported" {
		t.Fatalf("imported group = %#v", group)
	}
	if len(group.Servers) != 1 || group.Servers[0].Host != "alpha.example.com" {
		t.Fatalf("imported servers = %#v", group.Servers)
	}
}

func TestHostPickerRendersFullHeight(t *testing.T) {
	writeKnownHosts(t, "alpha.example.com", "beta.example.com")

	m := testModel(t)
	m.width, m.height = 80, 24
	updated, _ := m.openHostPicker()
	m = updated.(Model)
	if got := blockHeight(m.render()); got != m.height {
		t.Fatalf("host picker rendered %d lines, want %d", got, m.height)
	}
}

func TestImportHostsFilter(t *testing.T) {
	writeKnownHosts(t, "alpha.example.com", "beta.example.com")

	m := testModel(t)
	updated, _ := m.openHostPicker()
	m = updated.(Model)
	m.hostFilter.SetValue("beta")

	choices := m.visibleHostChoices()
	if len(choices) != 1 || choices[0].Host != "beta.example.com" {
		t.Fatalf("visibleHostChoices() = %#v", choices)
	}

	updated, _ = m.importHosts()
	m = updated.(Model)
	cfg, _, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, ok := cfg.FindServerByID("beta-example-com"); !ok {
		t.Fatalf("highlighted filtered host was not imported: %#v", cfg.AllServers())
	}
	if _, ok := cfg.FindServerByID("alpha-example-com"); ok {
		t.Fatal("filtered-out host should not be imported")
	}
}

func TestHostPickerSlashSearchBySlash(t *testing.T) {
	writeKnownHosts(t, "alpha.example.com", "beta.example.com")

	m := testModel(t)
	updated, _ := m.openHostPicker()
	m = updated.(Model)
	if m.hostFiltering {
		t.Fatal("host filter should not be active until / is pressed")
	}

	updated, _ = m.updateHostPicker(tea.KeyPressMsg{Code: '/', Text: "/"})
	m = updated.(Model)
	if !m.hostFiltering {
		t.Fatal("/ did not start host search")
	}

	for _, r := range "beta" {
		updated, _ = m.updateHostPicker(tea.KeyPressMsg{Code: r, Text: string(r)})
		m = updated.(Model)
	}
	choices := m.visibleHostChoices()
	if len(choices) != 1 || choices[0].Host != "beta.example.com" {
		t.Fatalf("visibleHostChoices() = %#v", choices)
	}

	updated, _ = m.updateHostPicker(tea.KeyPressMsg{Code: tea.KeyTab})
	m = updated.(Model)
	if !m.hostSelected[hostEntryKey(choices[0])] {
		t.Fatal("tab did not toggle the highlighted host while searching")
	}

	updated, _ = m.updateHostPicker(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.hostFiltering || m.hostFilter.Value() != "" {
		t.Fatal("esc should clear and stop the host search")
	}
	if m.mode != ModeHostPicker {
		t.Fatalf("mode = %v, want ModeHostPicker", m.mode)
	}

	updated, _ = m.updateHostPicker(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("second esc should cancel the picker, mode = %v", m.mode)
	}
}
