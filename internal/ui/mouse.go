package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// pageHeaderLines counts the unframed page header: masthead, title, subtitle,
// and rule. The framed header drops the masthead and rule and replaces them
// with a single blank row, so it is one line shorter.
const pageHeaderLines = 4

// pageHeaderTop is the first content row of a page-based mode.
func (m Model) pageHeaderTop() int {
	if m.framed() {
		return pageHeaderLines - 1
	}
	return pageHeaderLines
}

func (m Model) updateMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if msg.Button != tea.MouseLeft {
		return m, nil
	}

	// Hit-testing works in content coordinates; translate screen coordinates
	// through the frame border and gutter, and ignore clicks on the chrome.
	x, y := msg.X, msg.Y
	if m.framed() {
		x -= framePadX
		y -= framePadY
	}
	if x < 0 || y < 0 || x >= m.w() || y >= m.h() {
		return m, nil
	}
	msg.X, msg.Y = x, y

	switch m.mode {
	case ModeBrowse, ModeSearch:
		return m.mouseBrowseClick(msg.X, msg.Y)
	case ModeTagPicker:
		return m.mouseTagClick(msg.Y)
	case ModeKeyPicker:
		return m.mouseKeyClick(msg.Y)
	case ModeHostPicker:
		return m.mouseHostClick(msg.X, msg.Y)
	case ModeGroupPicker:
		return m.mouseGroupClick(msg.Y)
	case ModeServerForm, ModeGroupForm, ModeSettings:
		return m.mouseFormClick(msg.Y)
	case ModeCredentialForm:
		return m.mouseCredentialFormClick(msg.Y)
	case ModeCredentials:
		return m.mouseCredentialsClick(msg.Y)
	case ModeCredentialPicker:
		return m.mouseCredentialPickerClick(msg.Y)
	case ModeSecret:
		return m.mouseSecretClick(msg.Y)
	case ModeConfirmDelete, ModeConfirmKill:
		return m.mouseConfirmClick(msg.X, msg.Y)
	case ModeConfirmDiscard:
		return m.mouseConfirmDiscardClick(msg.X, msg.Y)
	case ModeSessionChoice:
		return m.mouseSessionChoiceClick(msg.X, msg.Y)
	case ModeConfirmQuit:
		return m.mouseConfirmQuitClick(msg.X, msg.Y)
	case ModeKeys:
		return m, nil
	}
	return m, nil
}

func (m Model) updateMouseWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case ModeBrowse, ModeSearch:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.moveCursor(-1)
		case tea.MouseWheelDown:
			m.moveCursor(1)
		}
	case ModeTagPicker:
		m.mouseMoveTagCursor(msg.Button)
	case ModeKeyPicker:
		m.mouseMoveKeyCursor(msg.Button)
	case ModeHostPicker:
		m.mouseMoveHostCursor(msg.Button)
	case ModeGroupPicker:
		m.mouseMoveGroupCursor(msg.Button)
	case ModeConfirmDelete, ModeConfirmKill:
		m.mouseMoveConfirmCursor(msg.Button)
	case ModeConfirmDiscard:
		m.mouseMoveDiscardCursor(msg.Button)
	case ModeCredentials:
		m.mouseMoveCredentialCursor(msg.Button, len(m.cfg.Credentials))
	case ModeCredentialPicker:
		m.mouseMoveCredentialCursor(msg.Button, len(m.credentialChoices))
	case ModeSessionChoice:
		m.mouseMoveChoiceCursor(msg.Button)
	case ModeConfirmQuit:
		m.mouseMoveQuitCursor(msg.Button)
	case ModeHelp:
		m.mouseScrollHelp(msg.Button)
	case ModeKeys:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.keysOffset = max(0, m.keysOffset-3)
		case tea.MouseWheelDown:
			m.keysOffset = min(m.keysMaxOffset(), m.keysOffset+3)
		}
	}
	return m, nil
}

// rowAtY maps a screen row to a list index, accounting for the windowed list
// offset so clicks follow the same viewport as the renderer.
func rowAtY(y, top, height, start, count int) (int, bool) {
	if y < top || y >= top+height {
		return 0, false
	}
	idx := start + (y - top)
	if idx < 0 || idx >= count {
		return 0, false
	}
	return idx, true
}

// browseListBounds reports where the clickable list starts, how tall the
// visible slice is, its width, and the first row shown after scrolling.
func (m Model) browseListBounds() (top, height, width, start int, ok bool) {
	header := m.browseHeader()
	listW, _, _ := m.browsePaneWidths()
	listH := m.browseListHeight()
	if len(m.rows) == 0 {
		return blockHeight(header), listH, listW, 0, false
	}
	return blockHeight(header), listH, listW, windowStart(m.cursor, len(m.rows), listH), true
}

func (m Model) mouseBrowseClick(x, y int) (tea.Model, tea.Cmd) {
	top, height, width, start, ok := m.browseListBounds()
	if !ok || x < 0 || x >= width {
		return m, nil
	}
	idx, ok := rowAtY(y, top, height, start, len(m.rows))
	if !ok {
		return m, nil
	}
	if idx == m.cursor {
		return m.openSelection()
	}
	m.cursor = idx
	return m, nil
}

// --- tag picker ------------------------------------------------------------

func (m Model) mouseTagClick(y int) (tea.Model, tea.Cmd) {
	avail := m.pageBodyHeight(true)
	start := windowStart(m.tagCursor, len(m.tags), avail)
	idx, ok := rowAtY(y, m.pageHeaderTop(), avail, start, len(m.tags))
	if !ok {
		return m, nil
	}
	m.tagCursor = idx
	tag := m.tags[idx]
	if m.selected[tag] {
		delete(m.selected, tag)
	} else {
		m.selected[tag] = true
	}
	return m, nil
}

func (m Model) mouseMoveTagCursor(button tea.MouseButton) {
	switch button {
	case tea.MouseWheelUp:
		if m.tagCursor > 0 {
			m.tagCursor--
		}
	case tea.MouseWheelDown:
		if m.tagCursor < len(m.tags)-1 {
			m.tagCursor++
		}
	}
}

// --- key picker ------------------------------------------------------------

func (m Model) mouseKeyClick(y int) (tea.Model, tea.Cmd) {
	avail := m.pageBodyHeight(true)
	start := windowStart(m.keyCursor, len(m.keyChoices), avail)
	idx, ok := rowAtY(y, m.pageHeaderTop(), avail, start, len(m.keyChoices))
	if !ok {
		return m, nil
	}
	m.keyCursor = idx
	return m.chooseKey()
}

func (m Model) mouseMoveKeyCursor(button tea.MouseButton) {
	switch button {
	case tea.MouseWheelUp:
		if m.keyCursor > 0 {
			m.keyCursor--
		}
	case tea.MouseWheelDown:
		if m.keyCursor < len(m.keyChoices)-1 {
			m.keyCursor++
		}
	}
}

// --- host picker -----------------------------------------------------------

func (m Model) mouseHostClick(x, y int) (tea.Model, tea.Cmd) {
	if m.hostFiltering && y == m.pageHeaderTop() {
		m.hostFilter.SetWidth(hostFilterWidth(m.w()))
		return m, m.hostFilter.Focus()
	}

	offset := 1
	if m.hostFiltering {
		offset = 2
	}
	avail := max(1, m.pageBodyHeight(true)-offset)
	choices := m.visibleHostChoices()
	start := windowStart(m.hostCursor, len(choices), avail)
	idx, ok := rowAtY(y, m.pageHeaderTop()+offset, avail, start, len(choices))
	if !ok {
		return m, nil
	}
	m.hostCursor = idx
	key := hostEntryKey(choices[idx])
	if m.hostSelected[key] {
		delete(m.hostSelected, key)
	} else {
		m.hostSelected[key] = true
	}
	return m, nil
}

func (m Model) mouseMoveHostCursor(button tea.MouseButton) {
	switch button {
	case tea.MouseWheelUp:
		if m.hostCursor > 0 {
			m.hostCursor--
		}
	case tea.MouseWheelDown:
		if m.hostCursor < len(m.visibleHostChoices())-1 {
			m.hostCursor++
		}
	}
}

// --- group picker ----------------------------------------------------------

func (m Model) mouseGroupClick(y int) (tea.Model, tea.Cmd) {
	avail := m.pageBodyHeight(true)
	start := windowStart(m.groupCursor, len(m.groupChoices), avail)
	idx, ok := rowAtY(y, m.pageHeaderTop(), avail, start, len(m.groupChoices))
	if !ok {
		return m, nil
	}
	m.groupCursor = idx
	return m.chooseGroup()
}

func (m Model) mouseMoveGroupCursor(button tea.MouseButton) {
	switch button {
	case tea.MouseWheelUp:
		if m.groupCursor > 0 {
			m.groupCursor--
		}
	case tea.MouseWheelDown:
		if m.groupCursor < len(m.groupChoices)-1 {
			m.groupCursor++
		}
	}
}

// --- forms and secret prompt ----------------------------------------------

func (m Model) mouseFormClick(y int) (tea.Model, tea.Cmd) {
	return m.mouseFormClickFor(m.form, y)
}

func (m Model) mouseFormClickFor(f *Form, y int) (tea.Model, tea.Cmd) {
	if f == nil {
		return m, nil
	}
	rows := f.formRows()
	avail := m.pageBodyHeight(true)
	start := windowStart(f.focusRowIndex(rows), len(rows), avail)
	pos, ok := rowAtY(y, m.pageHeaderTop(), avail, start, len(rows))
	if !ok || rows[pos].Separator || rows[pos].Note != "" || !f.fieldFocusable(rows[pos].Field) {
		return m, nil
	}
	return m, f.setFocus(rows[pos].Field)
}

func (m Model) mouseCredentialFormClick(y int) (tea.Model, tea.Cmd) {
	return m.mouseFormClickFor(m.credentialForm, y)
}

func (m Model) mouseCredentialsClick(y int) (tea.Model, tea.Cmd) {
	avail := m.pageBodyHeight(true)
	start := windowStart(m.credentialCursor, len(m.cfg.Credentials), avail)
	idx, ok := rowAtY(y, m.pageHeaderTop(), avail, start, len(m.cfg.Credentials))
	if !ok {
		return m, nil
	}
	if idx == m.credentialCursor {
		return m.openEditCredentialForm()
	}
	m.credentialCursor = idx
	return m, nil
}

func (m Model) mouseCredentialPickerClick(y int) (tea.Model, tea.Cmd) {
	avail := m.pageBodyHeight(true)
	start := windowStart(m.credentialCursor, len(m.credentialChoices), avail)
	idx, ok := rowAtY(y, m.pageHeaderTop(), avail, start, len(m.credentialChoices))
	if !ok {
		return m, nil
	}
	m.credentialCursor = idx
	return m.chooseCredential()
}

func (m *Model) mouseMoveCredentialCursor(button tea.MouseButton, count int) {
	switch button {
	case tea.MouseWheelUp:
		if m.credentialCursor > 0 {
			m.credentialCursor--
		}
	case tea.MouseWheelDown:
		if m.credentialCursor < count-1 {
			m.credentialCursor++
		}
	}
}

func (m Model) mouseSecretClick(y int) (tea.Model, tea.Cmd) {
	if m.secret == nil {
		return m, nil
	}
	switch y - m.pageHeaderTop() {
	case 0:
		m.secret.Focus = 0
		return m, m.secret.focusCmd()
	case 1:
		m.secret.Focus = 1
		return m, m.secret.focusCmd()
	}
	return m, nil
}

// --- confirm modal ---------------------------------------------------------

func (m Model) confirmInnerWidth() int {
	return min(60, max(16, m.w()-8))
}

func (m Model) confirmBodyLines() []string {
	if m.confirm == nil {
		return nil
	}
	inner := m.confirmInnerWidth()
	raw := strings.Split(m.confirm.Body, "\n")

	// The final non-empty line is the consequence (for example "This cannot be
	// undone."); emphasize it so the destructive outcome is not skimmed past.
	last := -1
	for i, line := range raw {
		if strings.TrimSpace(line) != "" {
			last = i
		}
	}

	lines := make([]string, 0, len(raw))
	for i, line := range raw {
		if strings.TrimSpace(line) == "" {
			lines = append(lines, "")
			continue
		}
		style := m.styles.Details
		if i == last {
			style = m.styles.StatusPending
		}
		for _, part := range wrapWords(line, inner) {
			lines = append(lines, style.Render(m.truncate(part, inner)))
		}
	}
	return lines
}

func (m Model) confirmDialogLines() []string {
	if m.confirm == nil {
		return nil
	}
	inner := m.confirmInnerWidth()
	lines := []string{m.styles.ModalTitle.Render(m.truncate(m.confirm.Title, inner))}
	lines = append(lines, m.confirmBodyLines()...)
	lines = append(lines, "")
	lines = append(lines, m.modalOptionLines(m.confirmOptions(), m.confirmCursor, inner)...)
	keysKey := m.keys.Keys.Help().Key
	lines = append(lines, "", m.styles.Faint.Render(m.truncate("↑↓/jk move   enter select   esc cancel   "+keysKey+" keys", inner)))
	return lines
}

func (m Model) confirmOptionsStart() int {
	return 1 + len(m.confirmBodyLines()) + 1
}

type confirmGeometry struct {
	contentX     int
	contentWidth int
	optionsTop   int
}

// confirmGeometry mirrors the centered overlay layout so hit-testing matches
// what the user sees.
func (m Model) confirmGeometry() (confirmGeometry, bool) {
	if m.confirm == nil || m.w() < 52 || m.h() < 18 {
		return confirmGeometry{}, false
	}
	lines := m.confirmDialogLines()
	if len(lines) == 0 {
		return confirmGeometry{}, false
	}
	contentW := 0
	for _, line := range lines {
		if w := lipgloss.Width(line); w > contentW {
			contentW = w
		}
	}
	dialogW := contentW + 6
	dialogH := len(lines) + 4
	x := max(0, (m.w()-dialogW)/2)
	y := max(0, (m.h()-dialogH)/2)

	return confirmGeometry{
		contentX:     x + 3,
		contentWidth: contentW,
		optionsTop:   y + 2 + m.confirmOptionsStart(),
	}, true
}

func (m Model) mouseConfirmClick(x, y int) (tea.Model, tea.Cmd) {
	g, ok := m.confirmGeometry()
	if !ok || x < g.contentX || x >= g.contentX+g.contentWidth {
		return m, nil
	}
	idx, ok := rowAtY(y, g.optionsTop, 2, 0, 2)
	if !ok {
		return m, nil
	}
	if idx != m.confirmCursor {
		m.confirmCursor = idx
		return m, nil
	}
	if idx == 0 {
		return m.cancelConfirm()
	}
	return m.applyConfirm()
}

func (m Model) mouseMoveConfirmCursor(button tea.MouseButton) {
	switch button {
	case tea.MouseWheelUp:
		if m.confirmCursor > 0 {
			m.confirmCursor--
		}
	case tea.MouseWheelDown:
		if m.confirmCursor < 1 {
			m.confirmCursor++
		}
	}
}

// --- discard modal ---------------------------------------------------------

type discardGeometry struct {
	contentX     int
	contentWidth int
	optionsTop   int
}

func (m Model) confirmDiscardGeometry() (discardGeometry, bool) {
	if m.form == nil || m.w() < 52 || m.h() < 18 {
		return discardGeometry{}, false
	}
	lines := m.discardDialogLines()
	if len(lines) == 0 {
		return discardGeometry{}, false
	}
	contentW := 0
	for _, line := range lines {
		if w := lipgloss.Width(line); w > contentW {
			contentW = w
		}
	}
	dialogW := contentW + 6
	dialogH := len(lines) + 4
	x := max(0, (m.w()-dialogW)/2)
	y := max(0, (m.h()-dialogH)/2)

	// title + body + blank
	const optionsStart = 3
	return discardGeometry{
		contentX:     x + 3,
		contentWidth: contentW,
		optionsTop:   y + 2 + optionsStart,
	}, true
}

func (m Model) mouseConfirmDiscardClick(x, y int) (tea.Model, tea.Cmd) {
	g, ok := m.confirmDiscardGeometry()
	if !ok || x < g.contentX || x >= g.contentX+g.contentWidth {
		return m, nil
	}
	idx, ok := rowAtY(y, g.optionsTop, 3, 0, 3)
	if !ok {
		return m, nil
	}
	if idx != m.confirmCursor {
		m.confirmCursor = idx
		return m, nil
	}
	switch idx {
	case 0:
		return m.saveFromDiscard()
	case 1:
		m.mode = ModeServerForm
		return m, nil
	default:
		m.form = nil
		m.mode = ModeBrowse
		return m, nil
	}
}

func (m Model) mouseMoveDiscardCursor(button tea.MouseButton) {
	switch button {
	case tea.MouseWheelUp:
		if m.confirmCursor > 0 {
			m.confirmCursor--
		}
	case tea.MouseWheelDown:
		if m.confirmCursor < 2 {
			m.confirmCursor++
		}
	}
}

// --- reconnect modal -------------------------------------------------------

type sessionChoiceGeometry struct {
	contentX     int
	contentWidth int
	rowsTop      int
	rowsHeight   int
	start        int
}

// sessionChoiceGeometry mirrors the centered reconnect dialog so clicks land on
// the rendered rows, including the trailing New session row.
func (m Model) sessionChoiceGeometry() (sessionChoiceGeometry, bool) {
	if m.sessionChoice == nil || m.w() < 52 || m.h() < 18 {
		return sessionChoiceGeometry{}, false
	}
	lines := m.sessionChoiceDialogLines(m.sessionChoice)
	if len(lines) == 0 {
		return sessionChoiceGeometry{}, false
	}
	contentW := 0
	for _, line := range lines {
		if w := lipgloss.Width(line); w > contentW {
			contentW = w
		}
	}
	dialogW := contentW + 6
	dialogH := len(lines) + 4
	x := max(0, (m.w()-dialogW)/2)
	y := max(0, (m.h()-dialogH)/2)

	// lines = [title, blank, rows..., blank, hint]
	const rowsStart = 2
	total := sessionChoiceRowCount(m.sessionChoice)
	maxRows := max(1, min(total, m.choiceListHeight()))
	start := windowStart(m.choiceCursor, total, maxRows)
	height := min(total, start+maxRows) - start

	return sessionChoiceGeometry{
		contentX:     x + 3,
		contentWidth: contentW,
		rowsTop:      y + 2 + rowsStart,
		rowsHeight:   height,
		start:        start,
	}, true
}

func (m Model) mouseSessionChoiceClick(x, y int) (tea.Model, tea.Cmd) {
	g, ok := m.sessionChoiceGeometry()
	if !ok || x < g.contentX || x >= g.contentX+g.contentWidth {
		return m, nil
	}
	idx, ok := rowAtY(y, g.rowsTop, g.rowsHeight, g.start, sessionChoiceRowCount(m.sessionChoice))
	if !ok {
		return m, nil
	}
	if idx == m.choiceCursor {
		return m.attachChoice()
	}
	m.choiceCursor = idx
	return m, nil
}

func (m Model) mouseMoveChoiceCursor(button tea.MouseButton) {
	if m.sessionChoice == nil {
		return
	}
	maxCursor := len(m.sessionChoice.Sessions)
	switch button {
	case tea.MouseWheelUp:
		if m.choiceCursor > 0 {
			m.choiceCursor--
		}
	case tea.MouseWheelDown:
		if m.choiceCursor < maxCursor {
			m.choiceCursor++
		}
	}
}

// --- quit modal ------------------------------------------------------------

type quitGeometry struct {
	contentX     int
	contentWidth int
	optionsTop   int
}

// confirmQuitGeometry mirrors the centered quit dialog so clicks land on the
// three choices.
func (m Model) confirmQuitGeometry() (quitGeometry, bool) {
	if m.w() < 52 || m.h() < 18 {
		return quitGeometry{}, false
	}
	lines := m.quitDialogLines()
	if len(lines) == 0 {
		return quitGeometry{}, false
	}
	contentW := 0
	for _, line := range lines {
		if w := lipgloss.Width(line); w > contentW {
			contentW = w
		}
	}
	dialogW := contentW + 6
	dialogH := len(lines) + 4
	x := max(0, (m.w()-dialogW)/2)
	y := max(0, (m.h()-dialogH)/2)

	names := 0
	if m.quitSessionNames() != "" {
		names = 1
	}
	if m.hasAISession() {
		names++
	}
	// title + intro + optional names/ai warning + blank
	optionsStart := 3 + names

	return quitGeometry{
		contentX:     x + 3,
		contentWidth: contentW,
		optionsTop:   y + 2 + optionsStart,
	}, true
}

func (m Model) mouseConfirmQuitClick(x, y int) (tea.Model, tea.Cmd) {
	g, ok := m.confirmQuitGeometry()
	if !ok || x < g.contentX || x >= g.contentX+g.contentWidth {
		return m, nil
	}
	idx, ok := rowAtY(y, g.optionsTop, 3, 0, 3)
	if !ok {
		return m, nil
	}
	if idx != m.quitCursor {
		m.quitCursor = idx
		return m, nil
	}
	switch idx {
	case 0:
		return m, tea.Quit
	case 1:
		return m.killAllAndQuit()
	default:
		return m.cancelQuit()
	}
}

func (m Model) mouseMoveQuitCursor(button tea.MouseButton) {
	switch button {
	case tea.MouseWheelUp:
		if m.quitCursor > 0 {
			m.quitCursor--
		}
	case tea.MouseWheelDown:
		if m.quitCursor < 2 {
			m.quitCursor++
		}
	}
}

// --- help ------------------------------------------------------------------

func (m Model) mouseScrollHelp(button tea.MouseButton) {
	switch button {
	case tea.MouseWheelUp:
		m.helpOffset = max(0, m.helpOffset-3)
	case tea.MouseWheelDown:
		m.helpOffset = min(m.helpMaxOffset(), m.helpOffset+3)
	}
}
