package ui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"ssherif/internal/hosts"
	"ssherif/internal/session"
)

// clickXY takes content coordinates and translates them to screen coordinates
// so tests stay in the same space as the render geometry.
func clickXY(m Model, x, y int) Model {
	if m.framed() {
		x += framePadX
		y += framePadY
	}
	updated, _ := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	return updated.(Model)
}

func wheel(m Model, button tea.MouseButton) Model {
	updated, _ := m.Update(tea.MouseWheelMsg{Button: button})
	return updated.(Model)
}

func TestViewEnablesMouse(t *testing.T) {
	m := testModel(t)
	if got := m.View().MouseMode; got != tea.MouseModeCellMotion {
		t.Fatalf("mouse mode = %v, want cell motion", got)
	}
}

func TestBrowseMouseSelectsThenOpens(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()
	m.cursor = 1

	top, _, _, _, ok := m.browseListBounds()
	if !ok {
		t.Fatal("list should be clickable")
	}

	m = clickXY(m, 2, top)
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, want 0 after first click", m.cursor)
	}
	if len(m.path) != 1 {
		t.Fatalf("first click opened the group: path = %v", m.path)
	}

	m = clickXY(m, 2, top)
	if len(m.path) != 2 || m.path[1] != "db" {
		t.Fatalf("second click did not open group: path = %v", m.path)
	}
}

func TestBrowseMouseIgnoresChrome(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()
	m.cursor = 1

	m = clickXY(m, 2, 0)
	if m.cursor != 1 {
		t.Fatalf("header click moved cursor to %d", m.cursor)
	}
	m = clickXY(m, 2, m.height-1)
	if m.cursor != 1 {
		t.Fatalf("footer click moved cursor to %d", m.cursor)
	}
}

func TestSidePaneMouseIgnoresCard(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	m.path = []string{"prod"}
	m.rebuildRows()
	m.cursor = 0

	top, _, listW, _, ok := m.browseListBounds()
	if !ok {
		t.Fatal("list should be clickable")
	}

	m = clickXY(m, listW+4, top+1)
	if m.cursor != 0 {
		t.Fatalf("side-card click moved cursor to %d", m.cursor)
	}

	m = clickXY(m, 2, top+1)
	if m.cursor != 1 {
		t.Fatalf("list click did not select row: cursor = %d", m.cursor)
	}
}

func TestBrowseMouseWheelMovesCursor(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()
	m.cursor = 0

	m = wheel(m, tea.MouseWheelDown)
	if m.cursor != 1 {
		t.Fatalf("wheel down: cursor = %d, want 1", m.cursor)
	}
	m = wheel(m, tea.MouseWheelUp)
	if m.cursor != 0 {
		t.Fatalf("wheel up: cursor = %d, want 0", m.cursor)
	}
}

func TestBrowseMouseMapsScrolledRows(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()
	m.rows = make([]Row, 50)
	for i := range m.rows {
		m.rows[i] = Row{Kind: RowGroup, GroupID: fmt.Sprintf("g%d", i)}
	}
	m.cursor = 20

	top, height, _, start, ok := m.browseListBounds()
	if !ok {
		t.Fatal("list should be clickable")
	}
	if start == 0 {
		t.Fatal("expected a scrolled window with cursor at row 20")
	}

	m.cursor = 20
	m = clickXY(m, 2, top)
	if m.cursor != start {
		t.Fatalf("top visible click: cursor = %d, want %d", m.cursor, start)
	}

	m.cursor = 20
	m = clickXY(m, 2, top+height-1)
	want := start + height - 1
	if m.cursor != want {
		t.Fatalf("bottom visible click: cursor = %d, want %d", m.cursor, want)
	}
}

func TestTagPickerMouseToggles(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.mode = ModeTagPicker
	m.refreshTags()
	m.tagCursor = 0
	if len(m.tags) < 2 {
		t.Fatalf("need at least two tags, have %v", m.tags)
	}

	target := m.tags[1]
	m = clickXY(m, 2, m.pageHeaderTop()+1)
	if !m.selected[target] || m.tagCursor != 1 {
		t.Fatalf("click did not toggle %q (selected=%v cursor=%d)", target, m.selected[target], m.tagCursor)
	}

	m = clickXY(m, 2, m.pageHeaderTop()+1)
	if m.selected[target] {
		t.Fatalf("second click did not untoggle %q", target)
	}
}

func TestHostPickerMouseToggles(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.mode = ModeHostPicker
	m.hostChoices = []hosts.Entry{
		{DisplayName: "one", Host: "one.example", Port: 22},
		{DisplayName: "two", Host: "two.example", Port: 22},
	}
	m.hostSelected = map[string]bool{}
	m.hostCursor = 0
	m.hostFiltering = false

	m = clickXY(m, 2, m.pageHeaderTop()+2)
	key := hostEntryKey(m.hostChoices[1])
	if !m.hostSelected[key] || m.hostCursor != 1 {
		t.Fatalf("click did not toggle row 1 (selected=%v cursor=%d)", m.hostSelected[key], m.hostCursor)
	}

	m = clickXY(m, 2, m.pageHeaderTop()+2)
	if m.hostSelected[key] {
		t.Fatal("second click did not untoggle row 1")
	}
}

func TestKeyPickerMouseSelects(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.form = newServerForm(nil, nil, 80)
	m.mode = ModeKeyPicker
	m.keyChoices = []string{"~/.ssh/a", "~/.ssh/b", "~/.ssh/c"}
	m.keyCursor = 0

	m = clickXY(m, 2, m.pageHeaderTop()+2)
	if m.mode != ModeServerForm {
		t.Fatalf("mode = %v, want server form", m.mode)
	}
	if got := m.form.Fields[serverFieldKeyPath].Input.Value(); got != "~/.ssh/c" {
		t.Fatalf("key path = %q, want ~/.ssh/c", got)
	}
}

func TestFormMouseFocusesField(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, 80)
	m.mode = ModeServerForm
	m.form.focusCmd(0)

	m = clickXY(m, 2, m.pageHeaderTop()+3)
	if m.form.Focus != serverFieldPort {
		t.Fatalf("focus = %d, want port field %d", m.form.Focus, serverFieldPort)
	}
}

func TestSecretMouseFocusesField(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.secret = newSecretPrompt("ref", "id")
	m.mode = ModeSecret

	m = clickXY(m, 2, m.pageHeaderTop()+1)
	if m.secret.Focus != 1 {
		t.Fatalf("focus = %d, want 1", m.secret.Focus)
	}
	m = clickXY(m, 2, m.pageHeaderTop())
	if m.secret.Focus != 0 {
		t.Fatalf("focus = %d, want 0", m.secret.Focus)
	}
}

func TestConfirmMouseButtons(t *testing.T) {
	newModel := func() Model {
		m := testModel(t)
		m.width, m.height = 120, 40
		m.path = []string{"prod"}
		m.rebuildRows()
		m.confirm = &Confirm{Title: `Delete server "Web"?`, Body: ""}
		m.mode = ModeConfirmDelete
		return m
	}

	m := newModel()
	g, ok := m.confirmGeometry()
	if !ok {
		t.Fatal("expected overlay geometry")
	}
	m = clickXY(m, g.contentX+1, g.optionsTop)
	if m.confirm != nil || m.mode != ModeBrowse {
		t.Fatalf("cancel click did not dismiss: mode=%v confirm=%v", m.mode, m.confirm)
	}

	m = newModel()
	g, ok = m.confirmGeometry()
	if !ok {
		t.Fatal("expected overlay geometry")
	}
	m = clickXY(m, g.contentX+1, g.optionsTop+1)
	if m.confirmCursor != 1 {
		t.Fatalf("first click should select the destructive option, cursor=%d", m.confirmCursor)
	}
	m = clickXY(m, g.contentX+1, g.optionsTop+1)
	if m.mode == ModeConfirmDelete {
		t.Fatal("second click did not trigger the action")
	}
}

func TestSessionChoiceMouseSelectsThenAttaches(t *testing.T) {
	m, _ := sessionTestModel(t, "")
	m.width, m.height = 80, 24
	m.sessionChoice = &sessionChoice{
		DisplayName: "Web", Target: "deploy@web",
		Sessions: []session.Info{
			{Name: "a", Label: "New", Created: time.Now()},
			{Name: "b", Label: "Old", Created: time.Now().Add(-time.Hour)},
		},
	}
	m.choiceCursor = 0
	m.mode = ModeSessionChoice

	g, ok := m.sessionChoiceGeometry()
	if !ok {
		t.Fatal("expected reconnect geometry")
	}
	m = clickXY(m, g.contentX+1, g.rowsTop+1)
	if m.choiceCursor != 1 {
		t.Fatalf("click did not select second row: cursor = %d", m.choiceCursor)
	}
	m = clickXY(m, g.contentX+1, g.rowsTop+1)
	if m.mode != ModeBrowse || m.sessionChoice != nil {
		t.Fatalf("second click did not attach: mode=%v choice=%v", m.mode, m.sessionChoice)
	}
}

func TestSessionChoiceMouseActivatesNewSessionRow(t *testing.T) {
	m, logPath := sessionTestModel(t, "")
	m.width, m.height = 80, 24
	m.sessionChoice = &sessionChoice{
		ServerID: "web", DisplayName: "Web", Target: "deploy@web",
		Sessions: []session.Info{
			{Name: "ssherif-web", Label: "Web", Created: time.Now()},
		},
		Cmd: exec.Command("ssh", "deploy@web"),
	}
	m.choiceCursor = 0
	m.mode = ModeSessionChoice

	g, ok := m.sessionChoiceGeometry()
	if !ok {
		t.Fatal("expected reconnect geometry")
	}
	m = clickXY(m, g.contentX+1, g.rowsTop+1)
	if m.choiceCursor != 1 {
		t.Fatalf("click did not select New session row: cursor = %d", m.choiceCursor)
	}
	m = clickXY(m, g.contentX+1, g.rowsTop+1)
	if m.mode != ModeBrowse || m.sessionChoice != nil {
		t.Fatalf("second click did not start new session: mode=%v choice=%v", m.mode, m.sessionChoice)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "new-session") {
		t.Fatalf("expected new-session call, got:\n%s", log)
	}
}

func TestQuitMouseSelectsThenActivates(t *testing.T) {
	list := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n"
	m, logPath := sessionTestModel(t, list)
	m.width, m.height = 80, 24
	updated, _ := m.requestQuit()
	m = updated.(Model)

	g, ok := m.confirmQuitGeometry()
	if !ok {
		t.Fatal("expected quit geometry")
	}

	// First click selects the danger option, second click activates it.
	m = clickXY(m, g.contentX+1, g.optionsTop+1)
	if m.quitCursor != 1 {
		t.Fatalf("click did not select kill option: cursor = %d", m.quitCursor)
	}
	x, y := g.contentX+1, g.optionsTop+1
	if m.framed() {
		x += framePadX
		y += framePadY
	}
	updated, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m = updated.(Model)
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

func TestFrameChromeClicksAreIgnored(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.cursor = 1
	m.rebuildRows()

	updated, _ := m.Update(tea.MouseClickMsg{X: 0, Y: 5, Button: tea.MouseLeft})
	if got := updated.(Model).cursor; got != 1 {
		t.Fatalf("frame rail click moved cursor to %d", got)
	}
}
