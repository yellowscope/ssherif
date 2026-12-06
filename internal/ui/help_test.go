package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestHelpManualCoversWorkflowsAndTmuxDetach(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 100, 40

	plain := ansi.Strip(strings.Join(m.helpLines(), "\n"))
	for _, want := range []string{
		"Overview",
		"Requirements",
		"Browsing",
		"Managing servers",
		"Forms and pickers",
		"Live sessions (tmux)",
		"While connected (tmux)",
		"Settings and binaries",
		"Files and data",
		"OpenSSH-compatible client",
		"tmux",
		"keychain",
		"Ctrl+]",
		"Detach and return",
		"Ctrl+b d",
		"Type exit",
		"disconnect",
		"Sessions screen",
		"Auto",
		"Always",
		"Never",
		"ctrl+s",
		"shift+tab",
		"foreground ssh",
		"normal ssh process",
		"persistent session",
		"bypassing tmux",
		m.cfgPath,
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("manual is missing %q:\n%s", want, plain)
		}
	}

	for _, unwanted := range []string{
		"after connecting with Enter",
		"Connect to a server. If it already has sessions",
		"a / g",
		"e / d",
	} {
		if strings.Contains(plain, unwanted) {
			t.Fatalf("manual still contains %q:\n%s", unwanted, plain)
		}
	}
}

func TestHelpSectionOrderFollowsWorkflow(t *testing.T) {
	m := testModel(t)
	want := []string{
		"Overview",
		"Requirements",
		"Browsing",
		"Managing servers",
		"Forms and pickers",
		"Live sessions (tmux)",
		"While connected (tmux)",
		"Settings and binaries",
		"Files and data",
	}

	sections := m.helpSections()
	if len(sections) != len(want) {
		t.Fatalf("got %d help sections, want %d", len(sections), len(want))
	}
	for i, title := range want {
		if sections[i].title != title {
			t.Fatalf("section %d = %q, want %q", i, sections[i].title, title)
		}
	}
}

func TestHelpManualScrolls(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.mode = ModeHelp

	if m.helpMaxOffset() == 0 {
		t.Fatal("manual should be scrollable at 80x24")
	}

	top := ansi.Strip(m.render())
	m.helpOffset = m.helpMaxOffset()
	bottom := ansi.Strip(m.render())

	if top == bottom {
		t.Fatal("scrolling to the end should change the rendered manual")
	}
	if !strings.Contains(bottom, "Files and data") {
		t.Fatalf("manual end should show the final section:\n%s", bottom)
	}
}

func TestHelpUpdateScrollsAndCloses(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.mode = ModeHelp

	updated, _ := m.updateHelp(tea.KeyPressMsg{Code: tea.KeyDown})
	if got := updated.(Model).helpOffset; got != 1 {
		t.Fatalf("down scrolled to %d, want 1", got)
	}

	m.helpOffset = m.helpMaxOffset()
	updated, _ = m.updateHelp(tea.KeyPressMsg{Code: tea.KeyDown})
	if got := updated.(Model).helpOffset; got != m.helpMaxOffset() {
		t.Fatalf("down past the end scrolled to %d, want %d", got, m.helpMaxOffset())
	}

	updated, _ = m.updateHelp(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := updated.(Model).mode; got != ModeBrowse {
		t.Fatalf("esc left mode %v, want browse", got)
	}
}
