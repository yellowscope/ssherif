package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"ssherif/internal/config"
	"ssherif/internal/probe"
	"ssherif/internal/session"
	"ssherif/internal/version"
)

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "SSHerif"
	if m.mode == ModeAI {
		v.WindowTitle = "SSHerif · AI Assistant"
	}
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m Model) render() string {
	content := m.renderMode(m.mode)
	if m.framed() {
		return m.frameView(content)
	}
	return content
}

// renderMode renders a specific mode. It lets overlays draw the screen they sit
// on without recursing into themselves.
func (m Model) renderMode(mode Mode) string {
	switch mode {
	case ModeHelp:
		return m.viewHelp()
	case ModeTagPicker:
		return m.viewTagPicker()
	case ModeKeyPicker:
		return m.viewKeyPicker()
	case ModeHostPicker:
		return m.viewHostPicker()
	case ModeGroupPicker:
		return m.viewGroupPicker()
	case ModeServerForm, ModeGroupForm, ModeSettings:
		return m.viewForm()
	case ModeCredentialForm:
		return m.viewFormFor(m.credentialForm)
	case ModeCredentials:
		return m.viewCredentials()
	case ModeCredentialPicker:
		return m.viewCredentialPicker()
	case ModeConfirmDelete, ModeConfirmKill:
		return m.viewConfirm()
	case ModeConfirmDiscard:
		return m.viewConfirmDiscard()
	case ModeSecret:
		return m.viewSecret()
	case ModeSessions:
		return m.viewSessions()
	case ModeSessionChoice:
		return m.viewSessionChoice()
	case ModeAI:
		return m.viewAI()
	case ModeKeys:
		return m.viewKeys()
	case ModeConfirmQuit:
		return m.viewConfirmQuit()
	default:
		return m.viewBrowse()
	}
}

// The outer frame is a window chrome, not decoration: it is disabled on small
// terminals so content keeps the available room.
const (
	frameMinWidth  = 60
	frameMinHeight = 16
	framePadX      = 2 // left/right border + one-cell gutter
	framePadY      = 1 // top/bottom border
)

func (m Model) outerW() int {
	if m.width > 0 {
		return m.width
	}
	return 80
}

func (m Model) outerH() int {
	if m.height > 0 {
		return m.height
	}
	return 24
}

func (m Model) framed() bool {
	return m.width >= frameMinWidth && m.height >= frameMinHeight
}

// w and h are the content dimensions. When the frame is on they exclude the
// border and gutter; View draws the chrome around this content.
func (m Model) w() int {
	if m.framed() {
		return max(1, m.outerW()-2*framePadX)
	}
	return m.outerW()
}

func (m Model) h() int {
	if m.framed() {
		return max(1, m.outerH()-2*framePadY)
	}
	return m.outerH()
}

// headerIndentWidth offsets header text so it lines up with the list. The
// frame already provides a gutter, so the extra indent is dropped when framed.
func (m Model) headerIndentWidth() int {
	if m.framed() {
		return 0
	}
	return 2
}

func (m Model) headerIndent() string {
	return strings.Repeat(" ", m.headerIndentWidth())
}

// --- layout primitives -----------------------------------------------------

func blockHeight(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

// padToHeight grows a block to exactly n lines without touching line content.
func padToHeight(s string, n int) string {
	if n <= 0 {
		return s
	}
	have := blockHeight(s)
	if have >= n {
		return s
	}
	if s == "" {
		return strings.Repeat("\n", n-1)
	}
	return s + strings.Repeat("\n", n-have)
}

// clipHeight limits a block to at most n lines.
func clipHeight(s string, n int) string {
	if n <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[:n], "\n")
}

// --- outer frame -----------------------------------------------------------

// frameView wraps rendered content in the app window. The label in the top
// border carries the app name; the rails stay faint so content stays primary.
func (m Model) frameView(content string) string {
	w := m.outerW()
	contentW, contentH := m.w(), m.h()

	lines := strings.Split(content, "\n")
	if len(lines) > contentH {
		lines = lines[:contentH]
	}
	for len(lines) < contentH {
		lines = append(lines, "")
	}

	// Header and footer rules become full dividers that join the side rails
	// instead of stopping at the content gutter.
	ruleLine := m.rule()
	divider := m.styles.Frame.Render("├" + strings.Repeat("─", max(1, w-2)) + "┤")

	rail := m.styles.Frame.Render("│")
	var b strings.Builder
	b.WriteString(m.frameTop(w))
	b.WriteByte('\n')
	for _, line := range lines {
		if line == ruleLine {
			b.WriteString(divider)
			b.WriteByte('\n')
			continue
		}
		b.WriteString(rail)
		b.WriteByte(' ')
		b.WriteString(fitLine(line, contentW))
		b.WriteByte(' ')
		b.WriteString(rail)
		b.WriteByte('\n')
	}
	b.WriteString(m.styles.Frame.Render("╰" + strings.Repeat("─", max(1, w-2)) + "╯"))
	return b.String()
}

func (m Model) frameTop(width int) string {
	left := m.styles.Frame.Render("╭─ ")
	label := m.styles.Brand.Render("SSHerif")
	right := m.styles.Frame.Render("╮")
	rightPart := ""
	if ver := m.versionLabel(); ver != "" {
		rightPart = m.styles.Frame.Render(" ") + ver + m.styles.Frame.Render(" ─")
	}
	fill := width - lipgloss.Width(left) - lipgloss.Width(label) - 1 - lipgloss.Width(rightPart) - lipgloss.Width(right)
	if fill < 1 {
		fill = 1
	}
	return left + label + m.styles.Frame.Render(" "+strings.Repeat("─", fill)) + rightPart + right
}

// fitLine truncates and pads a rendered line to an exact display width.
func fitLine(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "…")
	if pad := width - lipgloss.Width(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

func (m Model) truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(s, width, "…")
}

func (m Model) rule() string {
	return m.styles.Rule.Render(strings.Repeat("─", max(1, m.w())))
}

// lineLR places right at the end of the row, keeping at least one column
// between it and left. If they cannot both fit, left is truncated.
func (m Model) lineLR(left, right string, width int) string {
	if right == "" {
		return m.truncate(left, width)
	}
	rw := lipgloss.Width(right)
	if rw+1 >= width {
		return m.truncate(right, width)
	}
	lw := lipgloss.Width(left)
	if lw+rw+1 > width {
		left = m.truncate(left, width-rw-1)
		lw = lipgloss.Width(left)
	}
	gap := width - lw - rw
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

// masthead is the app identity line, kept above the location so the brand
// reads as the app name rather than part of the path.
func (m Model) masthead() string {
	brand := m.styles.BrandMark.Render("▌") + " " + m.styles.Brand.Render("SSHerif")
	return m.lineLR(brand, m.versionLabel(), m.w())
}

func (m Model) versionLabel() string {
	if version.Version == "" {
		return ""
	}
	return m.styles.Faint.Render(version.Version)
}

// pageCrumb styles a single page title as the current location.
func (m Model) pageCrumb(title string) string {
	return m.styles.CrumbCurrent.Render(title)
}

// groupPathLabel renders a plain group path for form fields and subtitles.
func (m Model) groupPathLabel(path []string) string {
	names := m.cfg.GroupPathNames(path)
	if len(names) == 0 {
		return "top level"
	}
	return strings.Join(names, " / ")
}

// browseCrumb renders the current group path, muting parents and emphasising
// the group you are actually in.
func (m Model) browseCrumb() string {
	if len(m.path) == 0 {
		return m.styles.CrumbCurrent.Render("/")
	}
	names := m.breadcrumb()
	if m.w() < 64 && len(names) > 1 {
		names = names[len(names)-1:]
	}
	parts := make([]string, 0, len(names))
	for i, name := range names {
		style := m.styles.CrumbParent
		if i == len(names)-1 {
			style = m.styles.CrumbCurrent
		}
		parts = append(parts, style.Render(name))
	}
	// A leading root slash makes it obvious this is a group path rather than a
	// server title. Deeper levels are separated by the same slash so the
	// breadcrumb reads as one absolute path from the root.
	path := m.styles.CrumbSep.Render("/") + " " + strings.Join(parts, m.styles.CrumbSep.Render(" / "))
	return path
}

type hint struct {
	key  string
	desc string
}

func (m Model) hintLine(hints []hint) string {
	parts := make([]string, 0, len(hints))
	for _, h := range hints {
		parts = append(parts, m.styles.FooterKey.Render(h.key)+" "+m.styles.FooterDesc.Render(h.desc))
	}
	return m.truncate(strings.Join(parts, m.styles.FooterSep.Render("   ")), m.w())
}

// statusLine is empty when there is nothing to report, so the footer does not
// leave a blank row at the bottom of the screen.
func (m Model) statusLine() string {
	switch {
	case m.errMsg != "":
		return m.truncate(m.styles.Error.Render(m.errMsg), m.w())
	case m.notice != "":
		return m.truncate(m.styles.Notice.Render(m.notice), m.w())
	default:
		return ""
	}
}

// footer reserves one status row above the navigation legend so notices and
// errors never reflow the body. The row is blank when there is nothing to say.
func (m Model) footer(hints []hint) string {
	return m.footerWithStatus(hints, m.statusLine())
}

func (m Model) footerWithStatus(hints []hint, status string) string {
	return m.rule() + "\n" + status + "\n" + m.hintLine(m.fitFooterHints(hints))
}

// keysHint is the always-visible shortcut-sheet affordance.
func (m Model) keysHint() hint {
	desc := "keys"
	if m.mode == ModeKeys {
		desc = "close"
	}
	return hint{m.keys.Keys.Help().Key, desc}
}

func (m Model) keysHintReserveWidth() int {
	h := m.keysHint()
	return 3 + lipgloss.Width(h.key) + 1 + lipgloss.Width(h.desc)
}

// fitFooterHints reserves space for the keys hint and drops lower-priority
// hints only when the footer is too narrow.
func (m Model) fitFooterHints(hints []hint) []hint {
	keys := m.keysHint()
	const sep = 3
	keyW := lipgloss.Width(keys.key) + 1 + lipgloss.Width(keys.desc)
	if m.w() <= keyW {
		return []hint{keys}
	}
	budget := m.w() - sep - keyW
	out := make([]hint, 0, len(hints)+1)
	used := 0
	for _, h := range hints {
		step := lipgloss.Width(h.key) + 1 + lipgloss.Width(h.desc)
		if len(out) > 0 {
			step += sep
		}
		if used+step > budget {
			break
		}
		out = append(out, h)
		used += step
	}
	return append(out, keys)
}

// page renders a standard header/body/footer page with the body padded so the
// footer stays pinned to the bottom.
func (m Model) page(title, subtitle, body, footer string) string {
	return m.pageSummary(title, subtitle, "", body, footer)
}

// pageSummary is page with an optional right-aligned header summary.
func (m Model) pageSummary(title, subtitle, summary, body, footer string) string {
	indent := m.headerIndent()
	innerW := max(1, m.w()-m.headerIndentWidth())

	var header string
	if m.framed() {
		header = indent + m.lineLR(m.pageCrumb(title), summary, innerW)
	} else {
		header = m.masthead() + "\n" + indent + m.lineLR(m.pageCrumb(title), summary, innerW)
	}
	if subtitle != "" {
		header += "\n" + indent + m.styles.Subtle.Render(m.truncate(subtitle, innerW))
	}

	header += "\n" + m.rule()

	bh := m.h() - blockHeight(header) - blockHeight(footer)
	if bh < 1 {
		bh = 1
	}
	body = padToHeight(body, bh)
	out := header + "\n" + body
	if footer != "" {
		out += "\n" + footer
	}
	return clipHeight(out, m.h())
}

// pageFooterLines is rule + reserved status row + legend.
const pageFooterLines = 3

// pageHeaderHeight is the number of rows pageSummary spends on chrome.
func (m Model) pageHeaderHeight(hasSubtitle bool) int {
	h := 2 // title + rule
	if hasSubtitle {
		h++
	}
	if !m.framed() {
		h++ // masthead
	}
	return h
}

// pageBodyHeight is the usable list area for a standard page. The footer is
// rule + reserved status row + legend.
func (m Model) pageBodyHeight(hasSubtitle bool) int {
	return max(1, m.h()-m.pageHeaderHeight(hasSubtitle)-pageFooterLines)
}

func windowStart(cursor, length, height int) int {
	if height < 1 {
		height = 1
	}
	start := cursor - height/2
	if start < 0 {
		start = 0
	}
	if start+height > length {
		start = length - height
	}
	if start < 0 {
		start = 0
	}
	return start
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// --- browse ----------------------------------------------------------------

// sideDetailMinWidth is the terminal width at which the detail strip moves
// into a right-hand pane next to the list.
const sideDetailMinWidth = 96

// maxSideListWidth keeps the list from stretching so wide that the detail card
// is pushed to the far edge of an extra-wide terminal. The pair stays
// left-aligned, with any spare room kept to the right of the card.
const maxSideListWidth = 84

func (m Model) browsePaneWidths() (listW, sideW int, side bool) {
	if m.w() < sideDetailMinWidth {
		return m.w(), 0, false
	}
	sideW = min(46, max(34, m.w()/3))
	listW = m.w() - sideW - 2 // list + two-column gutter
	if listW > maxSideListWidth {
		listW = maxSideListWidth
	}
	if listW < 24 {
		return m.w(), 0, false
	}
	return listW, sideW, true
}

// browseListHeight is the number of server rows visible at once, accounting
// for the header, footer, and the detail card when it sits below the list.
func (m Model) browseListHeight() int {
	header := m.browseHeader()
	footer := m.footer(m.browseHints())
	bodyH := max(1, m.h()-blockHeight(header)-blockHeight(footer))
	if _, _, side := m.browsePaneWidths(); !side {
		bodyH -= len(m.detailSection(bodyH))
	}
	return max(1, bodyH)
}

func (m Model) viewBrowse() string {
	header := m.browseHeader()
	footer := m.footer(m.browseHints())

	headerH := blockHeight(header)
	footerH := blockHeight(footer)
	bodyH := m.h() - headerH - footerH
	if bodyH < 1 {
		bodyH = 1
	}

	listW, sideW, side := m.browsePaneWidths()

	var parts []string
	parts = append(parts, header)

	if side {
		parts = append(parts, m.browseBody(listW, sideW, bodyH))
	} else {
		section := m.detailSection(bodyH)
		listH := bodyH - len(section)
		if listH < 1 {
			listH = 1
			section = nil
		}
		parts = append(parts, padToHeight(m.listView(listH, listW), listH))
		if len(section) > 0 {
			parts = append(parts, strings.Join(section, "\n"))
		}
	}

	parts = append(parts, footer)
	return clipHeight(strings.Join(parts, "\n"), m.h())
}

// browseBody joins the list and the inspector card with a two-column gutter.
func (m Model) browseBody(listW, sideW, height int) string {
	list := strings.Split(padToHeight(m.listView(height, listW), height), "\n")
	pane := strings.Split(padToHeight(m.sideCard(height, sideW), height), "\n")

	rows := make([]string, 0, height)
	for i := 0; i < height; i++ {
		left := ""
		if i < len(list) {
			left = list[i]
		}
		if pad := listW - lipgloss.Width(left); pad > 0 {
			left += strings.Repeat(" ", pad)
		}
		right := ""
		if i < len(pane) {
			right = pane[i]
		}
		rows = append(rows, left+"  "+right)
	}
	return strings.Join(rows, "\n")
}

func (m Model) browseHeader() string {
	indent := m.headerIndent()
	innerW := max(1, m.w()-m.headerIndentWidth())

	var lines []string
	if !m.framed() {
		lines = append(lines, m.masthead())
	}

	if m.mode == ModeSearch {
		lines = append(lines, indent+m.searchHeaderLine())
	} else {
		location := m.browseCrumb()
		if chips := m.filterChips(); chips != "" {
			location += "   " + chips
		}
		lines = append(lines, indent+m.lineLR(location, m.headerSummary(), innerW))
	}

	lines = append(lines, m.rule())
	return strings.Join(lines, "\n")
}

// searchHeaderLine renders the search input inline with the location so the
// header keeps a stable three-row height.
func (m Model) searchHeaderLine() string {
	summary := ""
	if m.w() >= 64 {
		summary = m.styles.Faint.Render(plural(len(m.rows), "result"))
	}

	prefix := m.styles.CrumbCurrent.Render("Search") + "  " + m.styles.Accent.Render("/") + " "
	m.search.SetWidth(m.searchInputWidth())

	return m.lineLR(prefix+m.search.View(), summary, max(1, m.w()-m.headerIndentWidth()))
}

// searchInputWidth reserves room for the "Search / " prefix and the
// right-aligned result count. Update and View share it so the input scrolls at
// the width it is actually drawn at.
func (m Model) searchInputWidth() int {
	prefixW := lipgloss.Width(m.styles.CrumbCurrent.Render("Search") + "  " + m.styles.Accent.Render("/") + " ")
	avail := m.w() - m.headerIndentWidth() - prefixW - 1
	if m.w() >= 64 {
		avail -= 14
	}
	return max(8, avail)
}

func (m Model) headerSummary() string {
	if m.w() < 64 {
		return ""
	}
	if n := m.probingCount(); n > 0 {
		return m.styles.StatusPending.Render(m.spinner.View() + " probing " + strconv.Itoa(n))
	}
	if m.isFiltering() {
		return m.styles.Faint.Render(plural(len(m.rows), "result"))
	}

	if len(m.path) == 0 {
		servers := len(m.cfg.AllServers())
		groups := len(m.cfg.Groups)
		return m.styles.Faint.Render(m.countString(servers, groups, "group"))
	}
	if group := m.currentGroup(); group != nil {
		return m.styles.Faint.Render(m.countString(len(group.Servers), len(group.Subgroups), "subgroup"))
	}
	return ""
}

func (m Model) countString(servers, groups int, groupWord string) string {
	var parts []string
	if servers > 0 {
		parts = append(parts, plural(servers, "server"))
	}
	if groups > 0 {
		parts = append(parts, plural(groups, groupWord))
	}
	return strings.Join(parts, " · ")
}

// filterChips renders active query/tag filters without their own result count;
// the count lives on the right side of the location line.
func (m Model) filterChips() string {
	var parts []string
	if m.query != "" && m.mode != ModeSearch {
		label := "search "
		if strings.HasPrefix(strings.TrimSpace(m.query), "#") {
			label = "tags "
		}
		parts = append(parts, m.styles.Subtle.Render(label)+m.styles.Accent.Render(m.query))
	}
	if tags := m.activeTagsString(); tags != "" {
		parts = append(parts, m.styles.Tag.Render(tags))
	}
	return strings.Join(parts, m.styles.Faint.Render("   ·   "))
}

func (m Model) browseHints() []hint {
	w := m.w()

	if m.mode == ModeSearch {
		if w < 60 {
			return []hint{{"↑↓", "move"}, {"enter", "connect"}, {"esc", "clear"}}
		}
		hints := []hint{
			{"type", "to filter"}, {"↑↓", "move"},
			{"enter", "connect"}, {"esc", "clear"},
		}
		if w >= 72 {
			hints = append(hints, hint{"#", "tag search"})
		}
		return hints
	}

	if len(m.rows) == 0 {
		tags := m.keys.Tags.Help().Key
		help := m.keys.Help.Help().Key
		addServer := m.keys.AddServer.Help().Key
		addGroup := m.keys.AddGroup.Help().Key
		quit := m.keys.Quit.Help().Key
		switch {
		case m.isFiltering():
			return []hint{{"esc", "clear"}, {tags, "tags"}, {help, "help"}}
		case len(m.path) == 0:
			return []hint{{addServer, "new server"}, {addGroup, "new group"}, {help, "help"}, {quit, "quit"}}
		default:
			if w < 60 {
				return []hint{{addServer, "add server"}, {"←", "back"}}
			}
			return []hint{{addServer, "add server"}, {addGroup, "subgroup"}, {"←", "back"}}
		}
	}

	openVerb := "open"
	isLocal := false
	if row, ok := m.selectedRow(); ok && (row.Kind == RowServer || row.Kind == RowLocal) {
		openVerb = "connect"
		isLocal = row.Kind == RowLocal
	}

	up := hint{"↑↓", "move"}
	open := hint{"enter", openVerb}
	foreground := hint{m.keys.ForegroundOpen.Help().Key, "foreground ssh"}
	if openVerb == "connect" {
		if m.sessionsManaged() {
			if isLocal {
				open = hint{"enter", "local tmux"}
			} else {
				open = hint{"enter", "connect tmux"}
			}
		} else if isLocal {
			open = hint{"enter", "local shell"}
		} else {
			open = hint{"enter", "foreground ssh"}
		}
	}
	search := hint{m.keys.Search.Help().Key, "search"}
	if m.cfg.Settings.TypeToSearchEnabled() {
		search = hint{"type", "search"}
	}
	tags := hint{m.keys.Tags.Help().Key, "tags"}
	addConnection := hint{m.keys.AddServer.Help().Key, "add connection"}
	addGroup := hint{m.keys.AddGroup.Help().Key, "add group"}
	importHosts := hint{m.keys.ImportHosts.Help().Key, "import"}
	sessions := hint{m.keys.Sessions.Help().Key, "sessions"}
	aiHint := hint{m.keys.AI.Help().Key, "AI"}
	full := hint{m.keys.Help.Help().Key, "help"}
	quit := hint{m.keys.Quit.Help().Key, "quit"}
	if len(m.path) == 0 {
		quit = hint{"esc/" + m.keys.Quit.Help().Key, "quit"}
	}
	back := hint{"←", "back"}

	switch {
	case w < 52:
		return []hint{up, open, search}
	case w < 80:
		hints := []hint{up, open, search, tags, full}
		if m.sessionsManaged() && openVerb == "connect" && !isLocal {
			hints = []hint{up, open, foreground, search, full}
		}
		return hints
	default:
		// Wide legend: grow with the terminal. Add connection and add group are
		// kept together as a pair, and quit is always reserved so there is never
		// a dead end.
		priority := []hint{up, open}
		if m.sessionsManaged() && openVerb == "connect" && !isLocal {
			priority = append(priority, foreground)
		}
		if m.sessionsManaged() {
			priority = append(priority, sessions)
			if openVerb == "connect" && m.aiReady {
				priority = append(priority, aiHint)
			}
		}
		priority = append(priority, search, addConnection, addGroup, full, tags)
		if len(m.path) > 0 {
			priority = append(priority, back)
		}
		priority = append(priority, importHosts)
		return fitHints(max(1, w-m.keysHintReserveWidth()), priority, quit)
	}
}

// fitHints returns the longest prefix of priority that fits in width, followed
// by quit. Widths use the same "   " separator as hintLine so the result never
// truncates.
func fitHints(width int, priority []hint, quit hint) []hint {
	const sep = 3
	used := lipgloss.Width(quit.key) + 1 + lipgloss.Width(quit.desc)
	out := make([]hint, 0, len(priority)+1)
	for _, h := range priority {
		step := sep + lipgloss.Width(h.key) + 1 + lipgloss.Width(h.desc)
		if used+step > width {
			break
		}
		out = append(out, h)
		used += step
	}
	return append(out, quit)
}

func (m Model) probingCount() int {
	n := 0
	for _, pending := range m.probing {
		if pending {
			n++
		}
	}
	return n
}

func (m Model) listView(height, width int) string {
	if len(m.rows) == 0 {
		return m.emptyView(height, width)
	}
	start := windowStart(m.cursor, len(m.rows), height)
	end := start + height
	if end > len(m.rows) {
		end = len(m.rows)
	}

	lines := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		lines = append(lines, m.renderRow(m.rows[i], i == m.cursor, width))
	}
	return strings.Join(lines, "\n")
}

func (m Model) emptyView(height, width int) string {
	addServer := m.keys.AddServer.Help().Key
	addGroup := m.keys.AddGroup.Help().Key
	tags := m.keys.Tags.Help().Key
	var lines []string
	switch {
	case m.isFiltering() && m.query == "" && len(m.selected) == 0:
		lines = []string{
			m.styles.Details.Render("No servers in the config yet."),
			"",
			m.styles.Subtle.Render(fmt.Sprintf("Press %s to add a server, or %s to create a group.", addServer, addGroup)),
		}
	case m.isFiltering():
		lines = []string{
			m.styles.Details.Render("No servers match the current filter."),
			"",
			m.styles.Subtle.Render(fmt.Sprintf("esc clears the search   ·   %s changes tags", tags)),
		}
	case len(m.path) == 0:
		lines = []string{
			m.styles.Details.Render("Nothing here yet."),
			"",
			m.styles.Subtle.Render(fmt.Sprintf("Press %s to add a server   ·   %s to create a group", addServer, addGroup)),
		}
	default:
		lines = []string{
			m.styles.Details.Render("This group is empty."),
			"",
			m.styles.Subtle.Render(fmt.Sprintf("Press %s to add a server   ·   %s for a subgroup   ·   ← to go back", addServer, addGroup)),
		}
	}
	text := strings.Join(lines, "\n")
	return lipgloss.Place(width, max(1, height), lipgloss.Center, lipgloss.Center, text)
}

func (m Model) renderRow(row Row, selected bool, width int) string {
	switch row.Kind {
	case RowGroup:
		return m.renderGroupRow(row, selected, width)
	case RowServer:
		return m.renderServerRow(row, selected, width)
	case RowLocal:
		return m.renderLocalRow(row, selected, width)
	}
	return ""
}

func (m Model) renderLocalRow(row Row, selected bool, width int) string {
	nameW, addrW, showAddr, _, _ := m.serverLayout(width)
	nameStyle := m.styles.Server
	if selected {
		nameStyle = m.styles.Selected
	}
	nameRaw := m.truncate(row.Label, nameW)
	name := nameStyle.Render(nameRaw) + strings.Repeat(" ", max(0, nameW-lipgloss.Width(nameRaw)))
	left := m.cursorCell(selected) + m.styles.Tag.Render("⌂") + " " + name
	if showAddr {
		addrRaw := m.truncate("local machine", addrW)
		addr := m.styles.Subtle.Render(addrRaw) + strings.Repeat(" ", max(0, addrW-lipgloss.Width(addrRaw)))
		left += "  " + addr
	}
	return m.lineLR(left, "", width)
}

func (m Model) cursorCell(selected bool) string {
	if selected {
		return m.styles.Cursor.Render("›") + " "
	}
	return "  "
}

func (m Model) renderGroupRow(row Row, selected bool, width int) string {
	nameStyle := m.styles.Group
	if selected {
		nameStyle = m.styles.Selected
	}
	left := m.cursorCell(selected) + m.styles.Faint.Render("▸ ") + nameStyle.Render(row.Label)

	var counts string
	if group := m.cfg.GroupAt(row.GroupPath); group != nil {
		if len(group.Tags) > 0 {
			left += "  " + m.styles.Tag.Render("#"+strings.Join(group.Tags, " #"))
		}
		if servers, groups := config.CountDescendants(*group); servers > 0 || groups > 0 {
			counts = m.styles.Faint.Render(m.countString(servers, groups, "subgroup"))
		}
	}
	return m.lineLR(left, counts, width)
}

func (m Model) serverLayout(width int) (nameW, addrW int, showAddr, showTags, showLatency bool) {
	switch {
	case width >= 76:
		return 16, 34, true, true, true
	case width >= 64:
		return 14, 28, true, true, true
	case width >= 56:
		return 14, 20, true, true, true
	case width >= 48:
		return 14, 0, false, true, true
	default:
		return max(6, width-6), 0, false, false, false
	}
}

func (m Model) renderServerRow(row Row, selected bool, width int) string {
	ref, ok := m.cfg.FindServerByID(row.ServerID)
	if !ok {
		return m.truncate(m.cursorCell(selected)+m.styles.Faint.Render("missing server"), width)
	}

	nameW, addrW, showAddr, showTags, showLatency := m.serverLayout(width)

	nameStyle := m.styles.Server
	if selected {
		nameStyle = m.styles.Selected
	}
	nameRaw := m.truncate(ref.Server.DisplayName, nameW)
	name := nameStyle.Render(nameRaw) + strings.Repeat(" ", max(0, nameW-lipgloss.Width(nameRaw)))

	left := m.cursorCell(selected) + m.statusIcon(ref.Server.ID) + " " + name

	if showAddr {
		address := ref.Server.Target()
		if port := ref.Server.EffectivePort(); port != config.DefaultSSHPort {
			address += ":" + strconv.Itoa(port)
		}
		addrRaw := m.truncate(address, addrW)
		addr := m.styles.Subtle.Render(addrRaw) + strings.Repeat(" ", max(0, addrW-lipgloss.Width(addrRaw)))
		left += "  " + addr
	}

	if showTags && len(ref.Server.Tags) > 0 {
		left += "  " + m.styles.Tag.Render("#"+strings.Join(ref.Server.Tags, " #"))
	}

	latency := ""
	if showLatency {
		if result := m.probeFor(ref.Server.ID); result.State == probe.Up {
			latency = m.styles.Faint.Render(formatLatency(result.Latency))
		}
	}
	return m.lineLR(left, latency, width)
}

func (m Model) statusIcon(serverID string) string {
	result := m.probeFor(serverID)
	switch result.State {
	case probe.Pending:
		return m.spinner.View()
	case probe.Up:
		return m.styles.StatusUp.Render("●")
	case probe.Down:
		return m.styles.StatusDown.Render("●")
	default:
		return m.styles.StatusUnknown.Render("○")
	}
}

func (m Model) probeStatus(result probe.Result) string {
	switch result.State {
	case probe.Up:
		return m.styles.StatusUp.Render("● up") + m.styles.Faint.Render("  "+formatLatency(result.Latency))
	case probe.Down:
		return m.styles.StatusDown.Render("● down")
	case probe.Pending:
		return m.styles.StatusPending.Render(m.spinner.View() + " pending")
	default:
		return m.styles.StatusUnknown.Render("○ unknown")
	}
}

// detailVariant is the responsive form of the bottom inspector card.
type detailVariant int

const (
	detailNone detailVariant = iota
	detailCompact
	detailSingle
	detailFull
)

func (m Model) detailVariant(bodyH int) detailVariant {
	switch {
	case bodyH < 5:
		return detailNone
	case bodyH < 8:
		return detailCompact
	case m.w() < 60:
		return detailSingle
	default:
		return detailFull
	}
}

// detailSection renders the bottom inspector card, including a trailing blank
// row when there is room so it reads as its own section above the key legend.
func (m Model) detailSection(bodyH int) []string {
	row, ok := m.selectedRow()
	if !ok || len(m.rows) == 0 {
		return nil
	}
	variant := m.detailVariant(bodyH)
	if variant == detailNone {
		return nil
	}

	contentW := max(8, m.w()-4)
	var lines []string

	switch row.Kind {
	case RowGroup:
		group := m.cfg.GroupAt(row.GroupPath)
		if group == nil {
			return nil
		}
		body := m.groupCardRows(*group, row.GroupPath, variant, contentW)
		lines = m.inspectorCard(group.Name, m.styles.Subtle.Render("group"), body, m.w())

	case RowServer:
		ref, ok := m.cfg.FindServerByID(row.ServerID)
		if !ok {
			return nil
		}
		result := m.probeFor(ref.Server.ID)
		body := m.serverCardRows(ref.Server, result, variant, contentW)
		lines = m.inspectorCard(ref.Server.DisplayName, m.probeStatus(result), body, m.w())

	case RowLocal:
		body := m.localCardRows(variant, contentW)
		lines = m.inspectorCard(session.LocalDisplayName, m.styles.Subtle.Render("local"), body, m.w())

	default:
		return nil
	}

	if len(lines) == 0 {
		return nil
	}
	if bodyH >= len(lines)+4 {
		lines = append(lines, "")
	}
	return lines
}

func (m Model) groupCardRows(group config.Group, path []string, variant detailVariant, contentW int) []string {
	servers, groups := config.CountDescendants(group)
	pathText := "/"
	if names := m.cfg.GroupPathNames(path); len(names) > 0 {
		pathText = "/ " + strings.Join(names, " / ")
	}
	counts := m.countString(servers, groups, "subgroup")
	if counts == "" {
		counts = "empty"
	}
	tags := "—"
	if len(group.Tags) > 0 {
		tags = "#" + strings.Join(group.Tags, " #")
	}

	if variant == detailCompact {
		summary := pathText
		if len(group.Tags) > 0 {
			summary += "  " + tags
		}
		return []string{m.cardSpan("", summary, m.styles.Details, contentW)}
	}
	return []string{
		m.cardSpan("path", pathText, m.styles.Details, contentW),
		m.cardSpan("", counts, m.styles.Details, contentW),
		m.cardSpan("tags", tags, m.styles.Tag, contentW),
	}
}

func (m Model) serverCardRows(server config.Server, result probe.Result, variant detailVariant, contentW int) []string {
	host := server.Host
	if port := server.EffectivePort(); port != config.DefaultSSHPort {
		host += ":" + strconv.Itoa(port)
	}
	user := strings.TrimSpace(m.effectiveUser(server))
	if user == "" {
		user = "—"
	}
	tags := "—"
	if len(server.Tags) > 0 {
		tags = "#" + strings.Join(server.Tags, " #")
	}
	note := strings.TrimSpace(server.Description)
	if note == "" {
		note = "—"
	}
	if result.State == probe.Down && result.Err != nil {
		note = note + "  ·  " + result.Err.Error()
	}

	switch variant {
	case detailCompact:
		summary := host
		if tags != "—" {
			summary += "  " + tags
		}
		return []string{m.cardSpan("", summary, m.styles.Details, contentW)}
	case detailSingle:
		return []string{
			m.cardSpan("host", host, m.styles.Details, contentW),
			m.cardSpan("auth", m.authLabel(server), m.styles.Details, contentW),
			m.cardSpan("tags", tags, m.styles.Tag, contentW),
		}
	default:
		return []string{
			m.cardTwo("host", host, "user", user, m.styles.Details, m.styles.Details, contentW),
			m.cardTwo("auth", m.authLabel(server), "tags", tags, m.styles.Details, m.styles.Tag, contentW),
			m.cardSpan("note", note, m.styles.Details, contentW),
		}
	}
}

func (m Model) inspectorCard(name, right string, body []string, width int) []string {
	if width < 12 {
		return nil
	}
	lines := []string{m.cardTop(name, right, width)}
	for _, content := range body {
		lines = append(lines, m.cardRow(content, width))
	}
	lines = append(lines, m.cardBottom(width))
	return lines
}

// cardTop builds a rounded top border with the selected name and optional
// right-aligned status. right is already styled; its display width is measured.
func (m Model) cardTop(name, right string, width int) string {
	rw := lipgloss.Width(right)
	maxName := width - rw - 9
	if right != "" && maxName < 1 {
		right = ""
		rw = 0
		maxName = width - 8
	}
	if maxName < 1 {
		maxName = 1
	}
	name = m.truncate(name, maxName)

	left := m.styles.Faint.Render("╭─ ") + m.styles.Selected.Render(name) + m.styles.Faint.Render(" ")
	rightPart := m.styles.Faint.Render(" ─╮")
	if right != "" {
		rightPart = m.styles.Faint.Render(" ") + right + m.styles.Faint.Render(" ─╮")
	}
	gap := width - lipgloss.Width(left) - lipgloss.Width(rightPart)
	if gap < 1 {
		gap = 1
	}
	return left + m.styles.Faint.Render(strings.Repeat("─", gap)) + rightPart
}

func (m Model) cardRow(content string, width int) string {
	inner := max(1, width-4)
	content = m.truncate(content, inner)
	if pad := inner - lipgloss.Width(content); pad > 0 {
		content += strings.Repeat(" ", pad)
	}
	return m.styles.Faint.Render("│ ") + content + m.styles.Faint.Render(" │")
}

func (m Model) cardBottom(width int) string {
	return m.styles.Faint.Render("╰" + strings.Repeat("─", max(1, width-2)) + "╯")
}

const cardLabelW = 5

func (m Model) cardCell(label, value string, style lipgloss.Style, width int) string {
	if width < 1 {
		return ""
	}
	prefix := ""
	if label != "" {
		prefix = m.styles.Faint.Render(label + strings.Repeat(" ", max(0, cardLabelW-len(label))) + " ")
	}
	return m.truncate(prefix+style.Render(value), width)
}

func (m Model) cardSpan(label, value string, style lipgloss.Style, width int) string {
	return m.cardCell(label, value, style, width)
}

func (m Model) cardTwo(l1, v1, l2, v2 string, s1, s2 lipgloss.Style, width int) string {
	const gap = 3
	if width <= gap+4 {
		return m.cardCell(l1, v1, s1, width)
	}
	colW := (width - gap) / 2
	left := m.cardCell(l1, v1, s1, colW)
	right := m.cardCell(l2, v2, s2, colW)
	if pad := colW - lipgloss.Width(left); pad > 0 {
		left += strings.Repeat(" ", pad)
	}
	return left + strings.Repeat(" ", gap) + right
}

// --- side card -------------------------------------------------------------

func (m Model) sideCard(height, width int) string {
	if width < 12 || height < 3 {
		return ""
	}
	contentW := max(1, width-4)

	row, ok := m.selectedRow()
	if !ok || len(m.rows) == 0 {
		body := []string{m.cardSpan("", "Nothing selected", m.styles.Faint, contentW)}
		return strings.Join(m.fitCard("Selected", "", body, width, height), "\n")
	}

	var name, right string
	var body []string

	switch row.Kind {
	case RowGroup:
		group := m.cfg.GroupAt(row.GroupPath)
		if group == nil {
			return ""
		}
		servers, groups := config.CountDescendants(*group)
		path := "/"
		if names := m.cfg.GroupPathNames(row.GroupPath); len(names) > 0 {
			path = "/ " + strings.Join(names, " / ")
		}
		name = group.Name
		right = m.styles.Subtle.Render("group")
		body = []string{
			m.cardSpan("path", path, m.styles.Details, contentW),
			m.cardSpan("servers", strconv.Itoa(servers), m.styles.Details, contentW),
			m.cardSpan("groups", strconv.Itoa(groups), m.styles.Details, contentW),
		}

	case RowServer:
		ref, ok := m.cfg.FindServerByID(row.ServerID)
		if !ok {
			return ""
		}
		result := m.probeFor(ref.Server.ID)
		name = ref.Server.DisplayName
		right = m.probeStatus(result)
		body = m.sideServerRows(ref.Server, result, contentW)

	case RowLocal:
		name = session.LocalDisplayName
		right = m.styles.Subtle.Render("local")
		body = m.localSideRows(contentW)

	default:
		return ""
	}

	return strings.Join(m.fitCard(name, right, body, width, height), "\n")
}

func (m Model) sideServerRows(server config.Server, result probe.Result, contentW int) []string {
	host := server.Host
	if port := server.EffectivePort(); port != config.DefaultSSHPort {
		host += ":" + strconv.Itoa(port)
	}
	user := strings.TrimSpace(m.effectiveUser(server))
	if user == "" {
		user = "—"
	}
	tags := "—"
	if len(server.Tags) > 0 {
		tags = "#" + strings.Join(server.Tags, " #")
	}
	note := strings.TrimSpace(server.Description)
	if note == "" {
		note = "—"
	}
	if result.State == probe.Down && result.Err != nil {
		note += "  ·  " + result.Err.Error()
	}

	rows := []string{
		m.cardSpan("host", host, m.styles.Details, contentW),
		m.cardSpan("auth", m.authLabel(server), m.styles.Details, contentW),
		m.cardCellRaw("status", m.probeStatus(result), contentW),
		m.cardSpan("user", user, m.styles.Details, contentW),
	}
	if key := strings.TrimSpace(server.KeyPath); key != "" {
		rows = append(rows, m.cardSpan("key", key, m.styles.Details, contentW))
	}
	return append(rows,
		m.cardSpan("tags", tags, m.styles.Tag, contentW),
		m.cardSpan("note", note, m.styles.Details, contentW),
	)
}

func (m Model) localCardRows(variant detailVariant, contentW int) []string {
	switch variant {
	case detailCompact:
		return []string{m.cardSpan("", "local tmux shell on this machine", m.styles.Details, contentW)}
	case detailSingle:
		return []string{
			m.cardSpan("host", "this machine", m.styles.Details, contentW),
			m.cardSpan("shell", session.LocalShellPath(), m.styles.Details, contentW),
			m.cardSpan("access", "local tmux (no SSH)", m.styles.Details, contentW),
		}
	default:
		return []string{
			m.cardTwo("host", "this machine", "shell", session.LocalShellPath(), m.styles.Details, m.styles.Details, contentW),
			m.cardSpan("access", "local tmux shell, not SSH", m.styles.Details, contentW),
			m.cardSpan("note", "AI can target this machine", m.styles.Details, contentW),
		}
	}
}

func (m Model) localSideRows(contentW int) []string {
	return []string{
		m.cardSpan("host", "this machine", m.styles.Details, contentW),
		m.cardSpan("shell", session.LocalShellPath(), m.styles.Details, contentW),
		m.cardSpan("access", "local tmux (no SSH)", m.styles.Details, contentW),
		m.cardSpan("note", "AI can target this machine", m.styles.Details, contentW),
	}
}

func (m Model) cardCellRaw(label, value string, width int) string {
	if width < 1 {
		return ""
	}
	prefix := ""
	if label != "" {
		prefix = m.styles.Faint.Render(label + strings.Repeat(" ", max(0, cardLabelW-len(label))) + " ")
	}
	return m.truncate(prefix+value, width)
}

// fitCard trims optional rows from the bottom until the card fits the pane.
func (m Model) fitCard(name, right string, body []string, width, height int) []string {
	if height < 3 {
		return nil
	}
	for len(body) > 1 && len(body)+2 > height {
		body = body[:len(body)-1]
	}
	lines := m.inspectorCard(name, right, body, width)
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines
}

// --- tag picker ------------------------------------------------------------

func (m Model) viewTagPicker() string {
	subtitle := "Selected tags must all match; space toggles a tag."
	footer := m.footer([]hint{
		{"space", "toggle"}, {m.keys.Clear.Help().Key, "clear"}, {"enter", "apply"}, {"esc", "cancel"},
	})

	if len(m.tags) == 0 {
		body := lipgloss.Place(m.w(), m.pageBodyHeight(true), lipgloss.Center, lipgloss.Center,
			m.styles.Details.Render("No tags in the config yet.")+"\n\n"+
				m.styles.Subtle.Render("Add tags to servers to filter by them."))
		return m.page("Filter by tags", subtitle, body, footer)
	}

	avail := m.pageBodyHeight(true)
	start := windowStart(m.tagCursor, len(m.tags), avail)
	end := min(len(m.tags), start+avail)

	var lines []string
	for i := start; i < end; i++ {
		tag := m.tags[i]
		mark := m.styles.Faint.Render("○")
		label := m.styles.Server.Render(tag)
		if m.selected[tag] {
			mark = m.styles.StatusUp.Render("✓")
			label = m.styles.Selected.Render(tag)
		}
		cursor := m.cursorCell(i == m.tagCursor)
		lines = append(lines, m.truncate(cursor+mark+" "+label, m.w()))
	}
	return m.page("Filter by tags", subtitle, strings.Join(lines, "\n"), footer)
}

// --- key picker ------------------------------------------------------------

func (m Model) viewKeyPicker() string {
	footer := m.footer([]hint{
		{"↑↓/jk", "move"}, {"enter", "select"}, {"esc", "cancel"},
	})

	if len(m.keyChoices) == 0 {
		body := lipgloss.Place(m.w(), m.pageBodyHeight(true), lipgloss.Center, lipgloss.Center,
			m.styles.Details.Render("No candidate keys found in ~/.ssh.")+"\n\n"+
				m.styles.Subtle.Render("Press esc and type a path manually."))
		return m.page("Select SSH key", "Candidate private keys from ~/.ssh", body, footer)
	}

	avail := m.pageBodyHeight(true)
	start := windowStart(m.keyCursor, len(m.keyChoices), avail)
	end := min(len(m.keyChoices), start+avail)

	var lines []string
	for i := start; i < end; i++ {
		label := m.styles.Server.Render(m.keyChoices[i])
		if i == m.keyCursor {
			label = m.styles.Selected.Render(m.keyChoices[i])
		}
		lines = append(lines, m.truncate(m.cursorCell(i == m.keyCursor)+label, m.w()))
	}
	return m.page("Select SSH key", "Candidate private keys from ~/.ssh", strings.Join(lines, "\n"), footer)
}

// --- host picker -----------------------------------------------------------

func (m Model) viewHostPicker() string {
	subtitle := "Discovered from ~/.ssh/known_hosts and ~/.ssh/config"
	if m.hostHidden > 0 {
		subtitle += "  ·  " + plural(m.hostHidden, "host") + " already configured"
	}
	var footer string
	if m.hostFiltering {
		footer = m.footer([]hint{
			{"type", "filter"}, {"tab", "toggle"}, {"enter", "import"}, {"esc", "clear"},
		})
	} else {
		footer = m.footer([]hint{
			{m.keys.Search.Help().Key, "search"}, {"space", "toggle"}, {"enter", "import"}, {"esc", "cancel"},
		})
	}

	choices := m.visibleHostChoices()
	body := []string{}
	if m.hostFiltering {
		m.hostFilter.SetWidth(hostFilterWidth(m.w()))
		body = append(body,
			m.truncate("  "+m.styles.Accent.Render(m.keys.Search.Help().Key)+" "+m.hostFilter.View(), m.w()))
	}
	body = append(body, "")

	switch {
	case len(m.hostChoices) == 0 && m.hostHidden > 0:
		body = append(body,
			m.styles.Details.Render("All discovered hosts are already configured."),
			"",
			m.styles.Subtle.Render("Press esc to go back."))
	case len(m.hostChoices) == 0:
		body = append(body,
			m.styles.Details.Render("No importable hosts found."),
			"",
			m.styles.Subtle.Render("known_hosts entries may be hashed; add Host blocks to ~/.ssh/config."))
	case len(choices) == 0:
		body = append(body, m.styles.Details.Render("No hosts match the filter."))
	default:
		avail := m.pageBodyHeight(true) - 1
		if m.hostFiltering {
			avail--
		}
		avail = max(1, avail)
		start := windowStart(m.hostCursor, len(choices), avail)
		end := min(len(choices), start+avail)
		for i := start; i < end; i++ {
			entry := choices[i]
			mark := m.styles.Faint.Render("○")
			if m.hostSelected[hostEntryKey(entry)] {
				mark = m.styles.StatusUp.Render("✓")
			}
			labelStyle := m.styles.Server
			if i == m.hostCursor {
				labelStyle = m.styles.Selected
			}
			left := m.cursorCell(i == m.hostCursor) + mark + " " + labelStyle.Render(entry.DisplayName)

			var meta []string
			if !strings.EqualFold(entry.DisplayName, entry.Host) {
				meta = append(meta, entry.Host)
			}
			if entry.Port != config.DefaultSSHPort {
				meta = append(meta, "port "+strconv.Itoa(entry.Port))
			}
			if entry.Username != "" {
				meta = append(meta, "user "+entry.Username)
			}
			if entry.Source != "" {
				meta = append(meta, entry.Source)
			}
			right := m.styles.Faint.Render(strings.Join(meta, " · "))
			body = append(body, m.truncate(m.lineLR(left, right, m.w()), m.w()))
		}
	}

	return m.page("Import hosts", subtitle, strings.Join(body, "\n"), footer)
}

// --- group picker ----------------------------------------------------------

func (m Model) viewGroupPicker() string {
	if m.form == nil {
		return m.viewBrowse()
	}

	subtitle := "new server · defaults to " + m.groupPathLabel(m.form.Path)
	if m.form.Editing {
		name := strings.TrimSpace(m.form.Fields[serverFieldDisplayName].Input.Value())
		if name == "" {
			name = "server"
		}
		subtitle = name + " · currently in " + m.groupPathLabel(m.form.Path)
	}
	footer := m.footerWithStatus(m.groupPickerHints(), m.groupPickerStatus())

	avail := m.pageBodyHeight(true)
	start := windowStart(m.groupCursor, len(m.groupChoices), avail)
	end := min(len(m.groupChoices), start+avail)

	var lines []string
	for i := start; i < end; i++ {
		lines = append(lines, m.groupChoiceRow(m.groupChoices[i], i == m.groupCursor))
	}
	return m.page("Choose destination", subtitle, strings.Join(lines, "\n"), footer)
}

func (m Model) groupPickerHints() []hint {
	return []hint{
		{"↑↓/jk", "move"}, {"enter", "select"}, {"esc", "cancel"},
	}
}

func (m Model) groupPickerStatus() string {
	if m.errMsg != "" {
		return m.truncate(m.styles.Error.Render(m.errMsg), m.w())
	}
	if len(m.groupChoices) == 0 || m.groupCursor < 0 || m.groupCursor >= len(m.groupChoices) {
		return ""
	}
	choice := m.groupChoices[m.groupCursor]
	label := m.styles.Subtle.Render("Destination: ") + m.styles.Details.Render(m.groupPathLabel(choice.Path))
	return m.truncate(label, m.w())
}

func (m Model) groupChoiceRow(choice groupChoice, selected bool) string {
	style := m.styles.Group
	if choice.Current {
		style = m.styles.Faint
	}
	if selected {
		style = m.styles.Selected
	}

	cursor := m.cursorCell(selected)
	indent := strings.Repeat("  ", choice.Depth)
	marker := m.styles.Faint.Render("▸ ")
	if choice.Root {
		marker = m.styles.Faint.Render("/ ")
	}
	left := cursor + indent + marker + style.Render(choice.Name)

	right := ""
	if choice.Current {
		label := "current"
		if m.form != nil && !m.form.Editing {
			label = "default"
		}
		right = m.styles.Faint.Render(label)
	}
	return m.truncate(m.lineLR(left, right, m.w()), m.w())
}

// --- forms -----------------------------------------------------------------

func (m Model) credentialRow(cred config.Credential, selected bool, width int) string {
	cursor := "  "
	style := m.styles.Server
	if selected {
		cursor = m.styles.Cursor.Render("›") + " "
		style = m.styles.Selected
	}
	nameW := min(28, max(12, width/3))
	name := padRight(cred.Name, nameW)
	user := cred.Username
	line := cursor + style.Render(m.truncate(name, nameW)) + "  " + m.styles.Details.Render(user)
	return m.truncate(line, width)
}

func (m Model) viewCredentials() string {
	if len(m.cfg.Credentials) == 0 {
		body := m.styles.Subtle.Render("No saved credentials yet.") + "\n\n" +
			m.styles.Faint.Render(fmt.Sprintf("Press %s to create a named username/password pair.", m.keys.AddServer.Help().Key))
		return m.page(
			"Saved credentials",
			"Reusable username/password pairs",
			body,
			m.footer([]hint{{m.keys.AddServer.Help().Key, "add"}, {"esc", "back"}}),
		)
	}

	avail := m.pageBodyHeight(true)
	start := windowStart(m.credentialCursor, len(m.cfg.Credentials), avail)
	end := min(len(m.cfg.Credentials), start+avail)
	var lines []string
	for i := start; i < end; i++ {
		lines = append(lines, m.credentialRow(m.cfg.Credentials[i], i == m.credentialCursor, m.w()))
	}
	if m.errMsg != "" {
		lines = append(lines, "", m.truncate(m.styles.Error.Render(m.errMsg), m.w()))
	}
	footer := m.footer([]hint{
		{m.keys.AddServer.Help().Key, "add"}, {m.keys.Edit.Help().Key, "edit"},
		{m.keys.Password.Help().Key, "password"}, {m.keys.Delete.Help().Key, "delete"}, {"esc", "back"},
	})
	return m.page("Saved credentials", "Reusable username/password pairs", strings.Join(lines, "\n"), footer)
}

func (m Model) viewCredentialPicker() string {
	if len(m.credentialChoices) == 0 {
		body := m.styles.Subtle.Render("No saved credentials yet.") + "\n\n" +
			m.styles.Faint.Render(fmt.Sprintf("Press %s to create one, then it is selected automatically.", m.keys.New.Help().Key))
		return m.page(
			"Choose credential",
			"Saved username/password pairs",
			body,
			m.footer([]hint{{m.keys.New.Help().Key, "new credential"}, {"esc", "back"}}),
		)
	}
	avail := m.pageBodyHeight(true)
	start := windowStart(m.credentialCursor, len(m.credentialChoices), avail)
	end := min(len(m.credentialChoices), start+avail)
	var lines []string
	for i := start; i < end; i++ {
		lines = append(lines, m.credentialRow(m.credentialChoices[i], i == m.credentialCursor, m.w()))
	}
	footer := m.footer([]hint{
		{"enter", "choose"}, {m.keys.New.Help().Key, "new"}, {"esc", "back"},
	})
	return m.page("Choose credential", "Saved username/password pairs", strings.Join(lines, "\n"), footer)
}

func padRight(s string, width int) string {
	n := lipgloss.Width(s)
	if n >= width {
		return s
	}
	return s + strings.Repeat(" ", width-n)
}

func (m Model) viewForm() string {
	return m.viewFormFor(m.form)
}

func (m Model) viewFormFor(f *Form) string {
	if f == nil {
		return ""
	}

	subtitle := "Group: " + m.formLocation()
	switch f.Kind {
	case formServer:
		if f.Editing {
			subtitle = "Currently in " + m.groupPathLabel(f.Path)
		} else {
			subtitle = "Defaults to " + m.groupPathLabel(f.Path)
		}
	case formCredential:
		subtitle = "Reusable username and password"
	case formSettings:
		subtitle = "Keys · sessions · AI · binaries · blank uses PATH lookup"
	}
	footer := m.formFooter(f)

	avail := m.pageBodyHeight(true)
	rows := f.formRows()
	start := windowStart(f.focusRowIndex(rows), len(rows), avail)
	end := min(len(rows), start+avail)

	labelW := f.labelWidth()
	var lines []string
	for _, row := range rows[start:end] {
		if row.Separator {
			lines = append(lines, "")
			continue
		}
		if row.Note != "" {
			style := m.styles.Faint
			if strings.HasPrefix(row.Note, "⚠") {
				style = m.styles.StatusPending
			}
			lines = append(lines, m.truncate("  "+style.Render(row.Note), m.w()))
			continue
		}
		idx := row.Field
		field := f.Fields[idx]
		focused := idx == f.Focus
		labelStyle := m.styles.FormLabel
		cursor := "  "
		if focused {
			cursor = m.styles.Cursor.Render("›") + " "
			labelStyle = m.styles.FormFocused
		}
		label := field.Label + strings.Repeat(" ", max(0, labelW-len(field.Label)))

		var value string
		switch field.Kind {
		case fieldSelect:
			valueStyle := m.styles.Subtle
			if focused {
				valueStyle = m.styles.Accent
			}
			option := ""
			if field.Value >= 0 && field.Value < len(field.Options) {
				option = field.Options[field.Value]
			}
			value = m.styles.Faint.Render("‹ ") + valueStyle.Render(option) + m.styles.Faint.Render(" ›")
		case fieldGroup:
			valueStyle := m.styles.Details
			if focused {
				valueStyle = m.styles.Accent
			}
			value = valueStyle.Render(m.groupPathLabel(f.DestPath))
		case fieldCredential:
			valueStyle := m.styles.Details
			if focused {
				valueStyle = m.styles.Accent
			}
			label := f.Credential
			if label == "" {
				label = "none — press enter to choose"
			}
			value = valueStyle.Render(label)
		case fieldText:
			if f.Kind == formServer && idx == serverFieldUsername && f.Auth.hasCredential() {
				user := strings.TrimSpace(f.CredentialUsername)
				if user == "" {
					user = "—"
				}
				value = m.styles.Details.Render(user) + "  " + m.styles.Faint.Render("(from credential)")
				break
			}
			value = field.Input.View()
		default:
			value = field.Input.View()
		}

		line := cursor + labelStyle.Render(label) + "  " + value
		lines = append(lines, m.truncate(line, m.w()))
	}
	if f.Err != "" {
		lines = append(lines, "", m.truncate(m.styles.FormError.Render(f.Err), m.w()))
	}
	return m.page(f.Title, subtitle, strings.Join(lines, "\n"), footer)
}

func (m Model) formFooter(f *Form) string {
	status := m.statusLine()
	if f.Kind == formServer {
		switch f.Focus {
		case serverFieldAuth:
			status = m.truncate(m.styles.Faint.Render(f.Auth.description()), m.w())
		case serverFieldGroup:
			if status == "" {
				status = m.truncate(m.styles.Faint.Render("Enter to choose a destination group."), m.w())
			}
		case serverFieldCredential:
			if status == "" {
				status = m.truncate(m.styles.Faint.Render("Enter to choose a saved credential."), m.w())
			}
		case serverFieldPassword:
			if status == "" {
				msg := "Optional; leave blank to be prompted at login."
				if f.PasswordSet {
					msg = "Leave blank to keep the stored password."
				}
				status = m.truncate(m.styles.Faint.Render(msg), m.w())
			}
		}
	}
	if f.Kind == formSettings && status == "" {
		switch f.Focus {
		case settingsFieldSessions:
			status = m.truncate(m.styles.Faint.Render("Auto uses tmux when installed; Never runs ssh directly."), m.w())
		case settingsFieldKeyStyle:
			status = m.truncate(m.styles.Faint.Render("Ctrl shortcuts require Ctrl for actions; Single keys match older versions."), m.w())
		case settingsFieldTypeToSearch:
			status = m.truncate(m.styles.Faint.Render("Auto enables typing to search with Ctrl shortcuts; Single keys always use letters as actions."), m.w())
		case settingsFieldAIBaseURL:
			status = m.truncate(m.styles.Faint.Render("OpenAI-compatible base URL, e.g. https://api.openai.com/v1 or http://localhost:11434/v1."), m.w())
		case settingsFieldAIModel:
			status = m.truncate(m.styles.Faint.Render("Model name sent to the endpoint; set both URL and model to enable AI."), m.w())
		case settingsFieldAIKeyRef:
			status = m.truncate(m.styles.Faint.Render("Press enter to set/replace the API key in the keychain; falls back to SSHERIF_AI_API_KEY."), m.w())
		case settingsFieldAIAuditLog:
			if m.cfg.Settings.AIAuditLog {
				status = m.truncate(m.styles.Faint.Render("On: append each AI command/output to "+m.aiAuditLogPath()+"."), m.w())
			} else {
				status = m.truncate(m.styles.Faint.Render("Off: no AI audit log file is created or appended to."), m.w())
			}
		case settingsFieldAIAutoApprove:
			status = m.truncate(m.styles.Faint.Render("Read-only runs automatically only when set to Read-only; other commands always ask."), m.w())
		default:
			status = m.truncate(m.styles.Faint.Render("Paths may use ~, $VAR, or be relative to the config file."), m.w())
		}
	}
	return m.footerWithStatus(m.formHints(f), status)
}

func (m Model) formHints(f *Form) []hint {
	narrow := m.w() < 70
	if f.Kind == formSettings && isSettingsSelectField(f.Focus) {
		label := "change"
		if narrow && f.Focus == settingsFieldSessions {
			label = "tmux"
		}
		if narrow {
			return []hint{{"←/→", label}, {"ctrl+s", "save"}, {"esc", "cancel"}}
		}
		return []hint{
			{"←/→", "change"}, {"tab", "next"}, {"ctrl+s", "save"}, {"esc", "cancel"},
		}
	}
	if f.Kind == formSettings && f.Focus == settingsFieldAIKeyRef {
		if narrow {
			return []hint{{"enter", "set key"}, {"ctrl+s", "save"}, {"esc", "cancel"}}
		}
		return []hint{
			{"enter", "set key in keychain"}, {"tab", "next"}, {"ctrl+s", "save"}, {"esc", "cancel"},
		}
	}
	if f.Kind == formServer {
		switch {
		case f.Focus == serverFieldGroup:
			if narrow {
				return []hint{{"enter", "choose"}, {"ctrl+s", "save"}, {"esc", "cancel"}}
			}
			return []hint{
				{"enter", "choose group"}, {"tab", "next"}, {"ctrl+s", "save"}, {"esc", "cancel"},
			}
		case f.Focus == serverFieldAuth:
			if narrow {
				return []hint{{"←/→", "auth"}, {"ctrl+s", "save"}, {"esc", "cancel"}}
			}
			return []hint{
				{"←/→", "change auth"}, {"tab", "next"}, {"ctrl+s", "save"}, {"esc", "cancel"},
			}
		case f.Focus == serverFieldCredential:
			if narrow {
				return []hint{{"enter", "choose"}, {"ctrl+s", "save"}, {"esc", "cancel"}}
			}
			return []hint{
				{"enter", "choose credential"}, {"tab", "next"}, {"ctrl+s", "save"}, {"esc", "cancel"},
			}
		}
	}
	if f.keyPathFocused() {
		if narrow {
			return []hint{{"tab", "complete"}, {"ctrl+s", "save"}, {"esc", "cancel"}}
		}
		return []hint{
			{"tab", "complete"}, {"ctrl+o", "browse keys"}, {"ctrl+s", "save"}, {"esc", "cancel"},
		}
	}
	if narrow {
		return []hint{{"tab", "next"}, {"ctrl+s", "save"}, {"esc", "cancel"}}
	}
	return []hint{
		{"tab", "next"}, {"shift+tab", "prev"}, {"ctrl+s", "save"}, {"esc", "cancel"},
	}
}

func (m Model) formLocation() string {
	if m.form == nil {
		return "/"
	}
	if m.form.Kind == formGroup && m.form.Editing {
		return strings.Join(m.cfg.GroupPathNames(m.form.Path), " / ")
	}
	names := m.cfg.GroupPathNames(m.form.Path)
	if len(names) == 0 {
		return "/"
	}
	return strings.Join(names, " / ")
}

// --- confirm (modal) -------------------------------------------------------

type modalOption struct {
	label  string
	danger bool
}

func (m Model) modalOptionLines(options []modalOption, cursor, width int) []string {
	lines := make([]string, 0, len(options))
	for i, option := range options {
		selected := i == cursor
		cell := "  "
		if selected {
			cell = m.styles.Cursor.Render("›") + " "
		}

		var label string
		switch {
		case option.danger && selected:
			label = m.styles.Error.Underline(true).Render(option.label)
		case option.danger:
			label = m.styles.Error.Render(option.label)
		case selected:
			label = m.styles.Selected.Render(option.label)
		default:
			label = m.styles.Details.Render(option.label)
		}
		lines = append(lines, m.truncate(cell+label, width))
	}
	return lines
}

func (m Model) confirmOptions() []modalOption {
	if m.confirm == nil {
		return nil
	}
	return []modalOption{
		{label: "Cancel"},
		{label: m.confirm.destructiveLabel(), danger: true},
	}
}

func (m Model) discardOptions() []modalOption {
	return []modalOption{
		{label: "Save and close"},
		{label: "Keep editing"},
		{label: "Discard changes"},
	}
}

func (m Model) quitOptions() []modalOption {
	killLabel := "Kill all sessions and quit"
	if m.hasAISession() {
		killLabel = "Kill all sessions (including AI) and quit"
	}
	return []modalOption{
		{label: "Keep them running and quit"},
		{label: killLabel, danger: true},
		{label: "Stay in SSHerif"},
	}
}

func (m Model) hasAISession() bool {
	for _, info := range m.sessionList {
		if info.IsAI() {
			return true
		}
	}
	return false
}

func (m Model) viewConfirm() string {
	if m.confirm == nil {
		return m.viewBrowse()
	}

	// Very small terminals get a plain page; a centered overlay would clip
	// into the header and footer.
	if m.w() < 52 || m.h() < 18 {
		body := append(m.confirmBodyLines(), "")
		body = append(body, m.modalOptionLines(m.confirmOptions(), m.confirmCursor, m.w())...)
		footer := m.footer([]hint{
			{"↑↓/jk", "move"}, {"enter", "select"}, {"esc", "cancel"},
		})
		return m.page(m.confirm.Title, "", strings.Join(body, "\n"), footer)
	}

	bgMode := m.confirmReturn
	switch bgMode {
	case ModeConfirmDelete, ModeConfirmKill, ModeConfirmQuit, ModeSessionChoice, ModeConfirmDiscard:
		bgMode = ModeBrowse
	}
	bg := m.renderMode(bgMode)
	if bg == "" {
		bg = m.viewBrowse()
	}

	lines := m.confirmDialogLines()
	dialog := m.styles.Modal.Render(strings.Join(lines, "\n"))
	return m.overlay(bg, dialog)
}

func (m Model) discardText() (string, string) {
	name := "this server"
	if m.form != nil && m.form.Kind == formServer && len(m.form.Fields) > serverFieldDisplayName {
		if value := strings.TrimSpace(m.form.Fields[serverFieldDisplayName].Input.Value()); value != "" {
			name = value
		}
	}
	return "Unsaved changes", fmt.Sprintf("Save changes to %s before closing?", name)
}

func (m Model) discardDialogLines() []string {
	inner := min(58, max(20, m.w()-10))
	_, body := m.discardText()
	lines := []string{
		m.styles.ModalTitle.Render("Unsaved changes"),
		m.styles.Details.Render(m.truncate(body, inner)),
		"",
	}
	lines = append(lines, m.modalOptionLines(m.discardOptions(), m.confirmCursor, inner)...)
	keysKey := m.keys.Keys.Help().Key
	lines = append(lines, "", m.styles.Faint.Render(m.truncate("↑↓/jk move   enter select   esc cancel   "+keysKey+" keys", inner)))
	return lines
}

func (m Model) viewConfirmDiscard() string {
	if m.form == nil {
		return m.viewBrowse()
	}
	title, body := m.discardText()

	if m.w() < 52 || m.h() < 18 {
		bodyLines := []string{m.styles.Details.Render(m.truncate(body, m.w())), ""}
		bodyLines = append(bodyLines, m.modalOptionLines(m.discardOptions(), m.confirmCursor, m.w())...)
		footer := m.footer([]hint{
			{"↑↓/jk", "move"}, {"enter", "select"}, {"esc", "cancel"},
		})
		return m.page(title, "", strings.Join(bodyLines, "\n"), footer)
	}

	dialog := m.styles.Modal.Render(strings.Join(m.discardDialogLines(), "\n"))
	return m.overlay(m.renderMode(ModeServerForm), dialog)
}

func (m Model) overlay(background, foreground string) string {
	w, h := m.w(), m.h()
	x := max(0, (w-lipgloss.Width(foreground))/2)
	y := max(0, (h-lipgloss.Height(foreground))/2)

	comp := lipgloss.NewCompositor(
		lipgloss.NewLayer(background).Z(0),
		lipgloss.NewLayer(foreground).X(x).Y(y).Z(1),
	)
	return padToHeight(comp.Render(), h)
}

// --- sessions --------------------------------------------------------------

func (m Model) viewSessions() string {
	subtitle := "Live SSH sessions · Ctrl+] detach (keeps running) · " + m.keys.Kill.Help().Key + " kill"
	footer := m.sessionFooter()
	summary := m.sessionSummary()

	if len(m.sessionList) == 0 {
		body := lipgloss.Place(m.w(), m.pageBodyHeight(true), lipgloss.Center, lipgloss.Center,
			m.styles.Details.Render("No live sessions.")+"\n\n"+
				m.styles.Subtle.Render("Press enter on a server to start one."))
		return m.pageSummary("Sessions", subtitle, summary, body, footer)
	}

	avail := m.pageBodyHeight(true)
	start := windowStart(m.sessionCursor, len(m.sessionList), avail)
	end := min(len(m.sessionList), start+avail)

	var lines []string
	for i := start; i < end; i++ {
		lines = append(lines, m.sessionRow(m.sessionList[i], i == m.sessionCursor))
	}
	return m.pageSummary("Sessions", subtitle, summary, strings.Join(lines, "\n"), footer)
}

func (m Model) sessionFooter() string {
	hints := []hint{{"↑↓/jk", "move"}, {"enter", "attach"}, {m.keys.Kill.Help().Key, "kill"}}
	if m.w() >= 64 {
		if m.aiReady {
			hints = append(hints, hint{m.keys.AI.Help().Key, "AI"})
		}
		hints = append(hints, hint{m.keys.Refresh.Help().Key, "refresh"}, hint{m.keys.Quit.Help().Key, "quit"})
	}
	hints = append(hints, hint{"esc", "back"})
	return m.footer(hints)
}

func (m Model) sessionRow(info session.Info, selected bool) string {
	mark := m.styles.Faint.Render("○")
	if info.Attached {
		mark = m.styles.StatusUp.Render("●")
	}
	labelStyle := m.styles.Server
	if selected {
		labelStyle = m.styles.Selected
	}
	left := m.cursorCell(selected) + mark + " " + labelStyle.Render(info.DisplayName())
	if info.IsAI() {
		left += " " + m.styles.Tag.Render("[AI]")
	}
	if info.IsLocal() {
		left += " " + m.styles.Tag.Render("[local]")
	}

	var meta []string
	if info.Target != "" {
		meta = append(meta, info.Target)
	}
	if age := sessionAge(info.Created); age != "" {
		meta = append(meta, age)
	}
	if info.Attached {
		meta = append(meta, "attached")
	}
	right := m.styles.Faint.Render(strings.Join(meta, " · "))
	return m.truncate(m.lineLR(left, right, m.w()), m.w())
}

func (m Model) viewSessionChoice() string {
	choice := m.sessionChoice
	if choice == nil {
		return m.viewBrowse()
	}

	// Small terminals get a plain page; a centered dialog would clip the
	// header and footer.
	if m.w() < 52 || m.h() < 18 {
		return m.sessionChoicePage(choice)
	}

	dialog := m.styles.Modal.Render(strings.Join(m.sessionChoiceDialogLines(choice), "\n"))
	return m.overlay(m.viewBrowse(), dialog)
}

// sessionChoiceDialogLines builds the reconnect modal content. The mouse
// hit-testing mirrors this layout.
func (m Model) sessionChoiceDialogLines(choice *sessionChoice) []string {
	inner := m.choiceInnerWidth()
	lines := []string{
		m.styles.ModalTitle.Render(m.truncate(choice.DisplayName, inner)),
		"",
	}
	return append(lines, m.sessionChoiceBody(choice, inner, true)...)
}

func (m Model) choiceInnerWidth() int {
	return min(58, max(20, m.w()-10))
}

func (m Model) choiceListHeight() int {
	return max(1, m.h()-12)
}

// sessionChoiceRowCount includes the trailing "New session" action row.
func sessionChoiceRowCount(choice *sessionChoice) int {
	if choice == nil {
		return 1
	}
	return len(choice.Sessions) + 1
}

// sessionChoiceBody renders the shared rows for the modal and the
// small-terminal page fallback.
func (m Model) sessionChoiceBody(choice *sessionChoice, width int, showHint bool) []string {
	total := sessionChoiceRowCount(choice)
	labels := sessionChoiceLabels(choice.Sessions)
	maxRows := max(1, min(total, m.choiceListHeight()))
	start := windowStart(m.choiceCursor, total, maxRows)
	end := min(total, start+maxRows)

	lines := make([]string, 0, end-start+2)
	for i := start; i < end; i++ {
		if i < len(choice.Sessions) {
			lines = append(lines, m.sessionChoiceRow(labels[i], i == m.choiceCursor, width))
		} else {
			lines = append(lines, m.sessionChoiceNewRow(i == m.choiceCursor, width))
		}
	}

	if showHint {
		keysKey := m.keys.Keys.Help().Key
		lines = append(lines, "",
			m.styles.Faint.Render(m.truncate("↑↓/jk move   enter select   esc cancel   "+keysKey+" keys", width)))
	}
	return lines
}

// sessionChoiceLabels keeps rows short, only appending the tmux session name
// when two live sessions share a display label.
func sessionChoiceLabels(infos []session.Info) []string {
	counts := make(map[string]int, len(infos))
	for _, info := range infos {
		counts[info.DisplayName()]++
	}
	labels := make([]string, len(infos))
	for i, info := range infos {
		label := info.DisplayName()
		if counts[label] > 1 && info.Name != "" {
			label = fmt.Sprintf("%s (%s)", label, info.Name)
		}
		labels[i] = label
	}
	return labels
}

func (m Model) sessionChoiceRow(label string, selected bool, width int) string {
	nameStyle := m.styles.Server
	if selected {
		nameStyle = m.styles.Selected
	}
	return m.truncate(m.cursorCell(selected)+nameStyle.Render(label), width)
}

func (m Model) sessionChoiceNewRow(selected bool, width int) string {
	style := m.styles.Details
	if selected {
		style = m.styles.Selected
	}
	return m.truncate(m.cursorCell(selected)+style.Render("New session"), width)
}

func (m Model) sessionChoicePage(choice *sessionChoice) string {
	body := m.sessionChoiceBody(choice, m.w(), false)
	footer := m.footer([]hint{
		{"↑↓/jk", "move"}, {"enter", "select"}, {"esc", "cancel"},
	})
	return m.page(choice.DisplayName, "", strings.Join(body, "\n"), footer)
}

func (m Model) viewConfirmQuit() string {
	if m.w() < 52 || m.h() < 18 {
		footer := m.footer([]hint{
			{"↑↓/jk", "move"}, {"enter", "choose"}, {"esc", "stay"},
		})
		return m.page("Quit SSHerif?", "", strings.Join(m.confirmQuitBody(m.w(), false), "\n"), footer)
	}

	bgMode := m.quitReturn
	switch bgMode {
	case ModeConfirmQuit, ModeConfirmDelete, ModeConfirmKill, ModeSessionChoice:
		bgMode = ModeBrowse
	}
	bg := m.renderMode(bgMode)
	if bg == "" {
		bg = m.viewBrowse()
	}

	dialog := m.styles.Modal.Render(strings.Join(m.quitDialogLines(), "\n"))
	return m.overlay(bg, dialog)
}

// quitDialogLines builds the quit modal content. The mouse hit-testing mirrors
// this layout.
func (m Model) quitDialogLines() []string {
	inner := min(54, max(20, m.w()-10))
	lines := []string{m.styles.ModalTitle.Render(m.truncate("Quit SSHerif?", inner))}
	return append(lines, m.confirmQuitBody(inner, true)...)
}

func (m Model) confirmQuitBody(width int, showHint bool) []string {
	lines := []string{m.styles.Details.Render(m.truncate(
		plural(m.quitCount, "live session")+" still running.", width,
	))}
	if names := m.quitSessionNames(); names != "" {
		lines = append(lines, m.styles.Faint.Render(m.truncate(names, width)))
	}
	if m.hasAISession() {
		lines = append(lines, m.styles.StatusPending.Render(m.truncate(
			"Kill all also terminates AI audit sessions; the audit log remains.", width,
		)))
	}
	lines = append(lines, "")
	lines = append(lines, m.modalOptionLines(m.quitOptions(), m.quitCursor, width)...)

	if showHint {
		keysKey := m.keys.Keys.Help().Key
		lines = append(lines, "",
			m.styles.Faint.Render(m.truncate("↑↓/jk move   enter choose   esc stay   "+keysKey+" keys", width)))
	}
	return lines
}

func (m Model) quitSessionNames() string {
	if len(m.sessionList) == 0 {
		return ""
	}
	const maxNames = 4
	names := make([]string, 0, maxNames+1)
	for i, info := range m.sessionList {
		if i == maxNames {
			names = append(names, fmt.Sprintf("+%d more", len(m.sessionList)-maxNames))
			break
		}
		label := info.DisplayName()
		if info.IsAI() {
			label += " [AI]"
		}
		names = append(names, label)
	}
	return strings.Join(names, " · ")
}

func (m Model) viewSecret() string {
	if m.secret == nil {
		return ""
	}
	isAI := m.secret.Target == secretTargetAI
	name := ""
	if isAI {
		name = "AI assistant"
	} else if m.secret.Target == secretTargetCredential {
		name = m.cfg.CredentialName(m.secret.TargetID)
		if name != "" {
			name = "Credential: " + name
		}
	} else if ref, ok := m.cfg.FindServerByID(m.secret.TargetID); ok {
		name = "Server: " + ref.Server.DisplayName
	}
	subtitle := "keychain ref: " + m.secret.Ref
	if name != "" {
		subtitle = name + "  ·  " + subtitle
	}
	footer := m.footer([]hint{
		{"enter", "next/save"}, {"ctrl+s", "save"}, {"esc", "cancel"},
	})

	labels := []string{"Password", "Repeat"}
	title := "Set password"
	if isAI {
		labels = []string{"API key", "Repeat"}
		title = "Set AI API key"
	}
	inputs := []string{m.secret.First.View(), m.secret.Second.View()}
	labelW := 8

	var lines []string
	for i := range labels {
		labelStyle := m.styles.FormLabel
		cursor := "  "
		if i == m.secret.Focus {
			cursor = m.styles.Cursor.Render("›") + " "
			labelStyle = m.styles.FormFocused
		}
		label := labels[i] + strings.Repeat(" ", max(0, labelW-len(labels[i])))
		line := cursor + labelStyle.Render(label) + "  " + inputs[i]
		lines = append(lines, m.truncate(line, m.w()))
	}
	if m.secret.Err != "" {
		lines = append(lines, "", m.truncate(m.styles.FormError.Render(m.secret.Err), m.w()))
	}
	return m.page(title, subtitle, strings.Join(lines, "\n"), footer)
}

// --- help ------------------------------------------------------------------

// --- small formatters ------------------------------------------------------

func (m Model) activeTagsString() string {
	if len(m.selected) == 0 {
		return ""
	}
	tags := make([]string, 0, len(m.selected))
	for tag := range m.selected {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	return "#" + strings.Join(tags, " #")
}

func (m Model) authLabel(server config.Server) string {
	if id := strings.TrimSpace(server.CredentialID); id != "" {
		name := m.cfg.CredentialName(id)
		if name == "" {
			name = "missing"
		}
		if strings.TrimSpace(server.KeyPath) != "" {
			return "key + credential: " + name
		}
		return "credential: " + name
	}
	switch {
	case server.KeyPath != "" && server.PasswordRef != "":
		return "key + password"
	case server.KeyPath != "":
		return "key file"
	case server.PasswordRef != "":
		return "password"
	default:
		return "ssh config/agent"
	}
}

// effectiveUser reports the login user a server will use when connecting.
func (m Model) effectiveUser(server config.Server) string {
	if cred, ok := m.cfg.CredentialByID(server.CredentialID); ok {
		return cred.Username
	}
	return server.Username
}

func formatLatency(d time.Duration) string {
	if d < time.Millisecond {
		return "<1ms"
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

func formatAge(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// sessionAge renders a session's age as a readable phrase rather than a bare
// duration.
func sessionAge(t time.Time) string {
	age := formatAge(t)
	switch age {
	case "", "just now":
		return age
	default:
		return age + " ago"
	}
}

// sessionSummary is the right-aligned header count for the Sessions screen.
func (m Model) sessionSummary() string {
	n := len(m.sessionList)
	if n == 0 || m.w() < 56 {
		return ""
	}
	attached := 0
	for _, info := range m.sessionList {
		if info.Attached {
			attached++
		}
	}
	summary := plural(n, "session")
	if attached > 0 {
		summary += " · " + strconv.Itoa(attached) + " attached"
	}
	return m.styles.Faint.Render(summary)
}
