package ui

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"ssherif/internal/config"
	"ssherif/internal/probe"
	"ssherif/internal/session"
)

func TestBrowseLegendShowsNativeConnect(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 100, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()
	m.sessions = session.NewManager("/bin/tmux", "test")
	m.sessionMode = config.SessionModeTmux

	foregroundKey := m.keys.ForegroundOpen.Help().Key
	found := false
	for _, h := range m.browseHints() {
		if h.key == foregroundKey && h.desc == "foreground ssh" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("legend is missing the foreground ssh hint: %#v", m.browseHints())
	}
}

func TestBrowseLegendShowsNativeConnectWithoutTmux(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 100, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	foregroundKey := m.keys.ForegroundOpen.Help().Key
	found := false
	for _, h := range m.browseHints() {
		if h.key == "enter" && h.desc == "foreground ssh" {
			found = true
		}
		if h.key == foregroundKey {
			t.Fatalf("without tmux there should be no separate foreground ssh key hint: %#v", m.browseHints())
		}
	}
	if !found {
		t.Fatalf("legend should label enter as foreground ssh: %#v", m.browseHints())
	}
}

func TestRenderFillsTerminalHeight(t *testing.T) {
	sizes := [][2]int{{40, 15}, {80, 24}, {120, 40}}
	for _, size := range sizes {
		m := testModel(t)
		m.width, m.height = size[0], size[1]
		m.path = []string{"prod"}
		m.cursor = 1
		m.rebuildRows()

		if got := blockHeight(m.render()); got != m.height {
			t.Fatalf("%dx%d: browse rendered %d lines, want %d", m.width, m.height, got, m.height)
		}
	}
}

func TestRootFooterPinsHelpAndSettingsOnLeft(t *testing.T) {
	for _, width := range []int{40, 80, 120} {
		m := testModel(t)
		m.width, m.height = width, 24
		m.path = nil
		m.rebuildRows()

		lines := strings.Split(ansi.Strip(m.renderMode(ModeBrowse)), "\n")
		got := lines[len(lines)-1]
		keys := m.keys.Keys.Help().Key
		help := m.keys.Help.Help().Key
		settings := m.keys.Settings.Help().Key
		wants := []string{keys + " keys", settings + " settings"}
		if width >= 80 {
			wants = []string{keys + " keys", help + " help", settings + " settings"}
		}
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Fatalf("width %d root footer missing %q: %q", width, want, got)
			}
		}
		if width >= 80 {
			if ki, hi, si := strings.Index(got, keys+" keys"), strings.Index(got, help+" help"), strings.Index(got, settings+" settings"); !(ki < hi && hi < si) {
				t.Fatalf("width %d help/settings not ordered on the left: %q", width, got)
			}
		} else if ki, si := strings.Index(got, keys+" keys"), strings.Index(got, settings+" settings"); !(ki < si) {
			t.Fatalf("width %d settings not ordered after keys: %q", width, got)
		}
		if strings.Contains(got, "tags") {
			t.Fatalf("width %d root footer should not reserve space for tags: %q", width, got)
		}
	}
}

func TestEmptyRootFooterKeepsSettings(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.cfg.Groups = nil
	m.cfg.Servers = nil
	m.path = nil
	m.rebuildRows()

	lines := strings.Split(ansi.Strip(m.renderMode(ModeBrowse)), "\n")
	got := lines[len(lines)-1]
	if !strings.Contains(got, m.keys.Settings.Help().Key+" settings") {
		t.Fatalf("empty root footer missing settings: %q", got)
	}
}

func TestFooterPinnedToBottom(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	m.path = []string{"prod"}
	m.rebuildRows()

	out := m.renderMode(ModeBrowse)
	lines := strings.Split(out, "\n")
	if !strings.Contains(lines[len(lines)-1], "↑↓") {
		t.Fatalf("idle footer should end on the legend, got %q", lines[len(lines)-1])
	}
	if strings.TrimSpace(lines[len(lines)-2]) != "" {
		t.Fatalf("idle status row should be blank, got %q", lines[len(lines)-2])
	}
	if strings.Contains(out, m.cfgPath) {
		t.Fatal("config path should not be shown at the bottom of the screen")
	}
	idleHeight := blockHeight(out)

	m.notice = "Saved server web-01."
	out = m.renderMode(ModeBrowse)
	lines = strings.Split(out, "\n")
	if !strings.Contains(lines[len(lines)-2], "Saved server web-01.") {
		t.Fatalf("notice should sit above the legend, got %q", lines[len(lines)-2])
	}
	if !strings.Contains(lines[len(lines)-1], "↑↓") {
		t.Fatalf("legend should stay pinned below the notice, got %q", lines[len(lines)-1])
	}
	if got := blockHeight(out); got != idleHeight {
		t.Fatalf("footer height changed with a notice: %d vs %d", got, idleHeight)
	}
}

func TestOverlaysAndPagesFillHeight(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()

	m.confirm = &Confirm{Title: `Delete server "Web"?`, Body: "web.example.com\n\nThis cannot be undone."}
	m.mode = ModeConfirmDelete
	if got := blockHeight(m.render()); got != m.height {
		t.Fatalf("confirm rendered %d lines, want %d", got, m.height)
	}

	m.width, m.height = 40, 15
	if got := blockHeight(m.render()); got != m.height {
		t.Fatalf("small confirm rendered %d lines, want %d", got, m.height)
	}

	m = testModel(t)
	m.width, m.height = 80, 24
	m.mode = ModeTagPicker
	m.refreshTags()
	if got := blockHeight(m.render()); got != m.height {
		t.Fatalf("tag picker rendered %d lines, want %d", got, m.height)
	}

	m = testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, 80)
	m.mode = ModeServerForm
	m.form.focusCmd(0)
	if got := blockHeight(m.render()); got != m.height {
		t.Fatalf("form rendered %d lines, want %d", got, m.height)
	}
}

func TestSidePaneOnWideTerminals(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {120, 40}, {160, 50}} {
		m := testModel(t)
		m.width, m.height = size[0], size[1]
		m.path = []string{"prod"}
		m.cursor = 1
		m.rebuildRows()

		out := m.render()
		if got := blockHeight(out); got != m.height {
			t.Fatalf("%dx%d: rendered %d lines, want %d", size[0], size[1], got, m.height)
		}
		if !strings.Contains(out, "╭─ ") || !strings.Contains(out, "╰") {
			t.Fatalf("%dx%d: expected a rounded side card", size[0], size[1])
		}
		if !strings.Contains(out, "host") || !strings.Contains(out, "status") {
			t.Fatalf("%dx%d: side card missing labelled fields", size[0], size[1])
		}
		for i, line := range strings.Split(out, "\n") {
			if w := lipgloss.Width(line); w > m.width {
				t.Fatalf("%dx%d: line %d is %d cols, want <= %d", size[0], size[1], i, w, m.width)
			}
		}
	}
}

func TestBottomStripBelowSideBreakpoint(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 95, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	out := m.render()
	if strings.Contains(out, " │ ") {
		t.Fatal("side pane should not appear below the breakpoint")
	}
	if !strings.Contains(out, "ssh config/agent") {
		t.Fatal("bottom detail strip missing")
	}
	if got := blockHeight(out); got != m.height {
		t.Fatalf("rendered %d lines, want %d", got, m.height)
	}
}

func TestSidePaneTracksSelection(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	m.path = []string{"prod"}
	m.rebuildRows()

	m.cursor = 0 // Databases group
	if out := m.render(); !strings.Contains(out, "path") || !strings.Contains(out, "Databases") {
		t.Fatal("group card missing group summary")
	}

	m.cursor = 1 // Web server
	if out := m.render(); !strings.Contains(out, "host") || !strings.Contains(out, "web.example.com") {
		t.Fatal("server pane missing connection details")
	}
}

func TestEmptyRootRenders(t *testing.T) {
	m := New(Options{
		Config:     config.New(),
		ConfigPath: "/tmp/config.json",
		Prober:     probe.New(100*time.Millisecond, 1),
	})
	m.width, m.height = 80, 24
	if got := blockHeight(m.render()); got != m.height {
		t.Fatalf("empty root rendered %d lines, want %d", got, m.height)
	}
}

func TestInspectorCardAtNarrowWidths(t *testing.T) {
	for _, size := range [][2]int{{40, 15}, {60, 20}, {80, 24}, {95, 24}} {
		m := testModel(t)
		m.width, m.height = size[0], size[1]
		m.path = []string{"prod"}
		m.cursor = 1
		m.rebuildRows()

		out := m.render()
		if got := blockHeight(out); got != m.height {
			t.Fatalf("%dx%d: rendered %d lines, want %d", size[0], size[1], got, m.height)
		}
		if !strings.Contains(out, "╭─ ") || !strings.Contains(out, "╰") {
			t.Fatalf("%dx%d: inspector card missing", size[0], size[1])
		}
		if !strings.Contains(out, "web.example.com") {
			t.Fatalf("%dx%d: inspector card missing host", size[0], size[1])
		}
		for i, line := range strings.Split(out, "\n") {
			if w := lipgloss.Width(line); w > m.width {
				t.Fatalf("%dx%d: line %d is %d cols, want <= %d", size[0], size[1], i, w, m.width)
			}
		}
	}
}

func TestInspectorCardSeparatedFromLegend(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	lines := strings.Split(m.renderMode(ModeBrowse), "\n")
	bottom := -1
	for i, line := range lines {
		if strings.Contains(line, "╰") {
			bottom = i
		}
	}
	if bottom < 0 {
		t.Fatal("card bottom border not found")
	}
	if bottom+4 >= len(lines) {
		t.Fatal("card is too close to the bottom of the frame")
	}
	if lines[bottom+1] != "" {
		t.Fatalf("expected a blank row after the card, got %q", lines[bottom+1])
	}
	if !strings.Contains(lines[bottom+2], "─") {
		t.Fatalf("expected a rule above the footer, got %q", lines[bottom+2])
	}
	if strings.TrimSpace(lines[bottom+3]) != "" {
		t.Fatalf("expected a reserved blank status row, got %q", lines[bottom+3])
	}
	if !strings.Contains(lines[bottom+4], "↑↓") {
		t.Fatalf("expected the key legend after the status row, got %q", lines[bottom+4])
	}
}

func TestInspectorCardGroup(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 0
	m.rebuildRows()

	out := m.render()
	if !strings.Contains(out, "╭─ ") || !strings.Contains(out, "Databases") {
		t.Fatal("group card missing title")
	}
	if !strings.Contains(out, "path") {
		t.Fatal("group card missing path row")
	}
}

func TestInspectorCardStableHeight(t *testing.T) {
	cardTop := func(m Model) int {
		lines := strings.Split(m.render(), "\n")
		for i, line := range lines {
			if strings.Contains(line, "╭─ ") {
				return i
			}
		}
		return -1
	}

	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()

	m.cursor = 0 // group
	groupTop := cardTop(m)
	m.cursor = 1 // server
	serverTop := cardTop(m)

	if groupTop != serverTop {
		t.Fatalf("card top moved between group (%d) and server (%d)", groupTop, serverTop)
	}
}

func TestInspectorCardCollapses(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 11
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	out := m.render()
	if !strings.Contains(out, "╭─ ") {
		t.Fatal("expected compact card on a short terminal")
	}
	if strings.Contains(out, "note") {
		t.Fatal("compact card should not show the note row")
	}
	if got := blockHeight(out); got != m.height {
		t.Fatalf("compact card rendered %d lines, want %d", got, m.height)
	}
}

func TestInspectorCardHiddenWhenTooShort(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 7
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	out := m.render()
	if strings.Contains(out, "╭─ ") {
		t.Fatal("card should be hidden when the terminal is too short")
	}
	if got := blockHeight(out); got != m.height {
		t.Fatalf("rendered %d lines, want %d", got, m.height)
	}
}

func TestSideCardCollapsesOnShortTerminals(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 9
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	out := m.render()
	if !strings.Contains(out, "╭─ ") {
		t.Fatal("expected a side card on a short wide terminal")
	}
	if strings.Contains(out, "note") {
		t.Fatal("short side card should drop the note row")
	}
	if got := blockHeight(out); got != m.height {
		t.Fatalf("rendered %d lines, want %d", got, m.height)
	}
	for i, line := range strings.Split(out, "\n") {
		if w := lipgloss.Width(line); w > m.width {
			t.Fatalf("line %d is %d cols, want <= %d", i, w, m.width)
		}
	}
}

func TestSidePaneStaysNextToList(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 200, 50
	m.path = []string{"prod"}
	m.rebuildRows()

	listW, sideW, side := m.browsePaneWidths()
	if !side {
		t.Fatal("expected side mode on a wide terminal")
	}
	if listW > maxSideListWidth {
		t.Fatalf("list width = %d, want <= %d", listW, maxSideListWidth)
	}
	if listW+2+sideW >= m.width {
		t.Fatalf("card should leave a right margin, got columns %d-%d of %d",
			listW+2, listW+2+sideW, m.width)
	}
}

func TestLongConnectionStringUsesAvailableWidth(t *testing.T) {
	cfg := config.New()
	cfg.Groups = []config.Group{{
		ID:   "prod",
		Name: "Production",
		Servers: []config.Server{{
			ID: "db1", DisplayName: "db-primary", Host: "db1.internal.example.com",
			Port: 2222, Username: "dba", Tags: []string{"db", "prod"},
		}},
	}}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	m := New(Options{Config: cfg, ConfigPath: "/tmp/config.json", Prober: probe.New(100*time.Millisecond, 1)})
	m.path = []string{"prod"}
	m.cursor = 0

	for _, width := range []int{80, 120, 160} {
		m.width, m.height = width, 20
		m.rebuildRows()
		if out := m.render(); !strings.Contains(out, "dba@db1.internal.example.com:2222") {
			t.Fatalf("%d cols: long connection string was truncated", width)
		}
	}
}

func TestSideCardOnlyShowsKeyWhenConfigured(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	m.path = []string{"prod"}
	m.cursor = 1 // Web has no key path
	m.rebuildRows()

	if out := m.render(); strings.Contains(out, "key ") {
		t.Fatal("key row should be hidden when no key path is configured")
	}

	group := m.cfg.GroupAt([]string{"prod"})
	group.Servers[0].KeyPath = "~/.ssh/id_ed25519"
	m.rebuildRows()
	if out := m.render(); !strings.Contains(out, "key ") {
		t.Fatal("key row should appear when a key path is configured")
	}
}

func TestSessionChoiceModalFillsAndFits(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()
	m.sessionChoice = &sessionChoice{
		ServerID: "web", DisplayName: "Web", Target: "deploy@web.example.com",
		Sessions: []session.Info{
			{Name: "s3", Label: "Web", Target: "deploy@web.example.com", Created: time.Now()},
			{Name: "s2", Label: "Web", Target: "deploy@web.example.com", Created: time.Now().Add(-2 * time.Minute)},
			{Name: "s1", Label: "Web", Target: "deploy@web.example.com", Created: time.Now().Add(-5 * time.Minute)},
		},
	}
	m.choiceCursor = 0
	m.mode = ModeSessionChoice

	out := m.render()
	if got := blockHeight(out); got != m.height {
		t.Fatalf("rendered %d lines, want %d", got, m.height)
	}
	for i, line := range strings.Split(out, "\n") {
		if w := lipgloss.Width(line); w > m.width {
			t.Fatalf("line %d is %d cols, want <= %d", i, w, m.width)
		}
	}
	for _, want := range []string{"Web", "New session", "enter select", "esc cancel"} {
		if !strings.Contains(out, want) {
			t.Fatalf("modal missing %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"Reconnect to", "started", "live session"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("modal still contains %q:\n%s", unwanted, out)
		}
	}
}

func TestQuitModalFillsAndFits(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.sessionList = []session.Info{
		{Name: "a", Label: "web", Created: time.Now()},
		{Name: "b", Label: "db", Created: time.Now()},
		{Name: "c", Label: "staging", Created: time.Now()},
	}
	m.quitCount = len(m.sessionList)
	m.quitReturn = ModeBrowse
	m.quitCursor = 0
	m.mode = ModeConfirmQuit

	out := m.render()
	if got := blockHeight(out); got != m.height {
		t.Fatalf("rendered %d lines, want %d", got, m.height)
	}
	for i, line := range strings.Split(out, "\n") {
		if w := lipgloss.Width(line); w > m.width {
			t.Fatalf("line %d is %d cols, want <= %d", i, w, m.width)
		}
	}
	for _, want := range []string{"Quit SSHerif?", "Keep them running and quit", "Kill all sessions and quit", "Stay in SSHerif", "web · db · staging"} {
		if !strings.Contains(out, want) {
			t.Fatalf("quit modal missing %q:\n%s", want, out)
		}
	}
}

func TestKillConfirmModalFillsAndFits(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.sessionList = []session.Info{{Name: "s", Label: "DB", Target: "deploy@db.example.com", Created: time.Now()}}
	m.confirm = &Confirm{
		Kind:         confirmKillSession,
		Title:        `Kill session "DB"?`,
		Body:         "deploy@db.example.com\n\nThe SSH connection will be terminated.",
		SessionName:  "s",
		SessionLabel: "DB",
	}
	m.confirmReturn = ModeSessions
	m.mode = ModeConfirmKill

	out := m.render()
	if got := blockHeight(out); got != m.height {
		t.Fatalf("rendered %d lines, want %d", got, m.height)
	}
	for i, line := range strings.Split(out, "\n") {
		if w := lipgloss.Width(line); w > m.width {
			t.Fatalf("line %d is %d cols, want <= %d", i, w, m.width)
		}
	}
	for _, want := range []string{"Kill session", "Cancel", "esc", "deploy@db.example.com"} {
		if !strings.Contains(out, want) {
			t.Fatalf("kill confirm missing %q:\n%s", want, out)
		}
	}
}

func TestSessionModalsFallBackOnSmallTerminals(t *testing.T) {
	cases := []struct {
		name string
		set  func(*Model)
	}{
		{"reconnect", func(m *Model) {
			m.sessionChoice = &sessionChoice{
				DisplayName: "Web", Target: "deploy@web",
				Sessions: []session.Info{{Name: "s", Label: "Web", Created: time.Now()}},
			}
			m.mode = ModeSessionChoice
		}},
		{"quit", func(m *Model) {
			m.sessionList = []session.Info{{Name: "s", Label: "Web", Created: time.Now()}}
			m.quitCount = 1
			m.quitReturn = ModeBrowse
			m.mode = ModeConfirmQuit
		}},
		{"kill", func(m *Model) {
			m.sessionList = []session.Info{{Name: "s", Label: "Web", Target: "deploy@web"}}
			m.confirm = &Confirm{Kind: confirmKillSession, Title: `Kill session "Web"?`, Body: "", SessionName: "s", SessionLabel: "Web"}
			m.confirmReturn = ModeSessions
			m.mode = ModeConfirmKill
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := testModel(t)
			m.width, m.height = 40, 15
			m.path = []string{"prod"}
			m.rebuildRows()
			tc.set(&m)

			out := m.render()
			if got := blockHeight(out); got != m.height {
				t.Fatalf("rendered %d lines, want %d", got, m.height)
			}
			for i, line := range strings.Split(out, "\n") {
				if w := lipgloss.Width(line); w > m.width {
					t.Fatalf("line %d is %d cols, want <= %d", i, w, m.width)
				}
			}
		})
	}
}

func TestHeaderBrandAndLocation(t *testing.T) {
	framed := testModel(t)
	framed.width, framed.height = 80, 24
	framed.rebuildRows()
	plain := ansi.Strip(framed.render())
	if !strings.Contains(plain, "╭─ SSHerif ") {
		t.Fatalf("frame label missing:\n%s", plain)
	}
	if got := ansi.Strip(framed.browseCrumb()); got != "/" {
		t.Fatalf("root location = %q, want /", got)
	}

	unframed := testModel(t)
	unframed.width, unframed.height = 40, 15
	unframed.rebuildRows()
	plain = ansi.Strip(unframed.render())
	if !strings.Contains(plain, "▌ SSHerif") {
		t.Fatalf("unframed masthead missing:\n%s", plain)
	}
}

func TestBrowseHeaderHeightIsStable(t *testing.T) {
	framed := testModel(t)
	framed.width, framed.height = 80, 24
	framed.rebuildRows()
	if got := blockHeight(framed.browseHeader()); got != 2 {
		t.Fatalf("framed header = %d rows, want 2", got)
	}

	unframed := testModel(t)
	unframed.width, unframed.height = 40, 15
	unframed.rebuildRows()
	if got := blockHeight(unframed.browseHeader()); got != 3 {
		t.Fatalf("unframed header = %d rows, want 3", got)
	}

	for _, filter := range []func(*Model){
		func(m *Model) { m.selected["prod"] = true; m.rebuildRows() },
		func(m *Model) { m.mode = ModeSearch; m.query = "web"; m.rebuildRows() },
	} {
		m := testModel(t)
		m.width, m.height = 80, 24
		m.rebuildRows()
		filter(&m)
		if got := blockHeight(m.browseHeader()); got != 2 {
			t.Fatalf("framed filtered header = %d rows, want 2", got)
		}
	}
}

func TestTagFilterKeepsLocation(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.selected["prod"] = true
	m.rebuildRows()

	plain := ansi.Strip(m.render())
	if strings.Contains(plain, "Search") {
		t.Fatalf("tag filter mislabeled as Search:\n%s", plain)
	}
	if got := ansi.Strip(m.browseCrumb()); got != "/" || !strings.Contains(plain, "#prod") {
		t.Fatalf("filter header missing location/chip: crumb=%q\n%s", got, plain)
	}
	if !strings.Contains(plain, "2 results") {
		t.Fatalf("filter header missing result count:\n%s", plain)
	}
}

func TestSearchHeaderInline(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.mode = ModeSearch
	m.query = "web"
	m.search.SetValue("web")
	m.rebuildRows()

	plain := ansi.Strip(m.render())
	if !strings.Contains(plain, "Search  / web") {
		t.Fatalf("inline search missing:\n%s", plain)
	}
	if !strings.Contains(plain, "1 result") {
		t.Fatalf("search result count missing:\n%s", plain)
	}
}

func TestPageHeaderUsesFrameLabel(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.sessionList = []session.Info{{Name: "s", Label: "Web", Created: time.Now()}}
	m.mode = ModeSessions

	plain := ansi.Strip(m.render())
	if !strings.Contains(plain, "╭─ SSHerif ") {
		t.Fatalf("frame label missing:\n%s", plain)
	}
	if !strings.Contains(plain, "Sessions") {
		t.Fatalf("page title missing:\n%s", plain)
	}
}

func TestFrameBreakpoint(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 60, 16
	if !m.framed() {
		t.Fatal("frame should be on at 60x16")
	}
	m.width, m.height = 59, 16
	if m.framed() {
		t.Fatal("frame should be off below 60 columns")
	}
	m.width, m.height = 60, 15
	if m.framed() {
		t.Fatal("frame should be off below 16 rows")
	}
}

func TestFramedRenderFillsTerminal(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 60, 16
	m.path = []string{"prod"}
	m.rebuildRows()

	out := m.render()
	if got := blockHeight(out); got != m.height {
		t.Fatalf("rendered %d rows, want %d", got, m.height)
	}
	for i, line := range strings.Split(out, "\n") {
		if w := lipgloss.Width(line); w != m.width {
			t.Fatalf("line %d is %d cols, want %d", i, w, m.width)
		}
	}
}

func TestGroupHeaderShowsPathPrefix(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod", "db"}
	m.rebuildRows()
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	if len(lines) < 2 || !strings.Contains(lines[1], "/ Production / Databases") {
		t.Fatalf("group path prefix missing from header: %q", lines)
	}

	root := testModel(t)
	root.width, root.height = 80, 24
	root.rebuildRows()
	if got := ansi.Strip(root.browseCrumb()); got != "/" {
		t.Fatalf("root location = %q, want bare root", got)
	}

	narrow := testModel(t)
	narrow.width, narrow.height = 40, 15
	narrow.path = []string{"prod"}
	narrow.rebuildRows()
	lines = strings.Split(ansi.Strip(narrow.render()), "\n")
	if len(lines) < 2 || !strings.Contains(lines[1], "/ Production") {
		t.Fatalf("narrow group header missing path prefix: %q", lines)
	}
}

func TestFramedHeaderAndFooterDividers(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.rebuildRows()

	lines := strings.Split(m.render(), "\n")
	dividers := 0
	for _, line := range lines {
		if strings.Contains(line, "├") && strings.Contains(line, "┤") {
			dividers++
		}
	}
	if dividers != 2 {
		t.Fatalf("got %d rail dividers, want header and footer (2)", dividers)
	}
	if !strings.Contains(lines[2], "├") {
		t.Fatalf("header divider is not directly under the breadcrumb: %q", lines[2])
	}
}

func TestFormFooterReservesStatusRow(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, m.w())
	m.mode = ModeServerForm

	m.form.focusCmd(0)
	idle := strings.Split(m.formFooter(m.form), "\n")
	if len(idle) != 3 {
		t.Fatalf("idle form footer = %d lines, want 3", len(idle))
	}
	if strings.TrimSpace(idle[1]) != "" {
		t.Fatalf("idle status row should be blank, got %q", idle[1])
	}
	if !strings.Contains(idle[2], "tab") {
		t.Fatalf("idle legend missing: %q", idle[2])
	}

	m.form.focusCmd(serverFieldAuth)
	auth := strings.Split(m.formFooter(m.form), "\n")
	if len(auth) != 3 {
		t.Fatalf("auth form footer = %d lines, want 3", len(auth))
	}
	if !strings.Contains(auth[1], "ssh config") {
		t.Fatalf("auth description should sit above the legend: %q", auth[1])
	}
	if !strings.Contains(auth[2], "tab") {
		t.Fatalf("auth legend should stay visible: %q", auth[2])
	}
}

func TestBrowseSearchHintReflectsTypeToSearch(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 100, 24
	findSearchHint := func() hint {
		for _, h := range m.browseHints() {
			if h.desc == "search" {
				return h
			}
		}
		t.Fatalf("search hint missing: %#v", m.browseHints())
		return hint{}
	}

	if got := findSearchHint(); got.key != "type" {
		t.Fatalf("type-to-search hint = %#v, want type", got)
	}

	m.cfg.Settings.TypeToSearch = config.TypeToSearchOff
	if got := findSearchHint(); got.key != m.keys.Search.Help().Key {
		t.Fatalf("disabled search hint = %#v, want %q", got, m.keys.Search.Help().Key)
	}
}
