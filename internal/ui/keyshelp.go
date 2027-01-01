package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type shortcutSection struct {
	title string
	items []hint
}

func sk(b key.Binding, desc string) hint { return hint{b.Help().Key, desc} }
func hk2(k, desc string) hint            { return hint{k, desc} }

// contextShortcutSections lists every shortcut available from the given mode.
func (m Model) contextShortcutSections(mode Mode) []shortcutSection {
	k := m.keys
	nav := shortcutSection{"Navigation", []hint{
		sk(k.Up, "move up"), sk(k.Down, "move down"),
		hk2("pgup/pgdn", "move one page"),
	}}
	app := shortcutSection{"App", []hint{
		sk(k.Keys, "show all shortcuts for this page"),
		sk(k.Help, "full manual"),
		sk(k.Quit, "quit / close"),
	}}

	switch mode {
	case ModeBrowse:
		browseApp := shortcutSection{"App", []hint{
			sk(k.Keys, "show all shortcuts for this page"),
			sk(k.Help, "full manual"),
			sk(k.Settings, "settings (options)"),
			sk(k.Quit, "quit / close"),
		}}
		sections := []shortcutSection{
			{"Navigation", []hint{
				sk(k.Up, "move up"), sk(k.Down, "move down"),
				hk2("pgup/pgdn", "move one page"),
				sk(k.Open, "open group or connect"),
				sk(k.ForegroundOpen, "foreground ssh"),
				sk(k.Back, "go up (esc quits at top level)"),
			}},
			{"Find and filter", []hint{
				sk(k.Search, "search all servers"),
				sk(k.Tags, "filter by tags"),
				sk(k.Refresh, "refresh reachability status"),
				sk(k.Reload, "reload config from disk"),
			}},
			{"Manage", []hint{
				sk(k.AddServer, "add server"), sk(k.AddGroup, "add group"),
				sk(k.ImportHosts, "import hosts from ~/.ssh"),
				sk(k.Edit, "edit selected server/group"),
				sk(k.Delete, "delete selected server/group"),
				sk(k.Password, "set or rotate password"),
				sk(k.Credentials, "manage saved credentials"),
			}},
			{"Sessions and AI", []hint{
				sk(k.Sessions, "live sessions (attach / kill / refresh)"),
			}},
			browseApp,
			{"Mouse", []hint{
				hk2("click", "select or open a row"), hk2("wheel", "scroll lists"),
			}},
		}
		if m.aiReady {
			sections[3].items = append(sections[3].items, sk(k.AI, "AI assistant for selected server"))
		}
		return sections
	case ModeSearch:
		return []shortcutSection{
			{"Search", []hint{
				hk2("type", "filter results"),
				sk(k.Up, "move up"), sk(k.Down, "move down"),
				hk2("pgup/pgdn", "move one page"),
				sk(k.Open, "open group or connect"),
				sk(k.Back, "clear search and go back"),
			}},
			app,
		}
	case ModeTagPicker:
		return []shortcutSection{
			nav,
			{"Tags", []hint{
				sk(k.Toggle, "toggle tag"), sk(k.Clear, "clear selected tags"),
				sk(k.Open, "apply filter"), sk(k.Cancel, "cancel"),
			}},
			app,
		}
	case ModeKeyPicker:
		return []shortcutSection{
			nav,
			{"Key picker", []hint{
				sk(k.Open, "select key"), sk(k.Cancel, "cancel"),
			}},
			app,
		}
	case ModeHostPicker:
		items := []hint{
			sk(k.Up, "move up"), sk(k.Down, "move down"),
			sk(k.Search, "filter hosts"),
			sk(k.Toggle, "toggle host selection"),
			sk(k.Open, "import selected/current host"),
			sk(k.Cancel, "clear filter or cancel"),
		}
		if m.hostFiltering {
			items = []hint{
				hk2("type", "filter hosts"),
				hk2("tab", "toggle host selection"),
				sk(k.Open, "import selected/current host"),
				sk(k.Cancel, "clear filter"),
			}
		}
		return []shortcutSection{{"Import hosts", items}, app}
	case ModeGroupPicker:
		return []shortcutSection{
			nav,
			{"Choose destination", []hint{
				sk(k.Open, "choose group"), sk(k.Cancel, "back to server form"),
			}},
			app,
		}
	case ModeServerForm, ModeGroupForm, ModeSettings, ModeCredentialForm:
		return append(m.formShortcutSections(mode), app)
	case ModeCredentials:
		return []shortcutSection{
			nav,
			{"Credentials", []hint{
				sk(k.Open, "edit selected credential"),
				sk(k.AddServer, "add credential"),
				sk(k.Edit, "edit credential"),
				sk(k.Password, "rotate password"),
				sk(k.Delete, "delete credential"),
				sk(k.Cancel, "back"),
			}},
			app,
		}
	case ModeCredentialPicker:
		return []shortcutSection{
			nav,
			{"Credential picker", []hint{
				sk(k.Open, "choose credential"),
				sk(k.New, "create new credential"),
				sk(k.Cancel, "back to server form"),
			}},
			app,
		}
	case ModeSecret:
		return []shortcutSection{
			{"Secret prompt", []hint{
				hk2("tab/enter", "next field / save"),
				hk2("shift+tab/up", "previous field"),
				sk(k.Save, "save in keychain"),
				sk(k.Cancel, "cancel without saving"),
			}},
			app,
		}
	case ModeSessions:
		items := []hint{
			sk(k.Up, "move up"), sk(k.Down, "move down"),
			sk(k.Open, "attach session"),
			sk(k.Kill, "kill selected session"),
			sk(k.Refresh, "refresh sessions"),
			sk(k.Cancel, "back"),
		}
		if m.aiReady {
			items = append(items, sk(k.AI, "AI assistant for selected session"))
		}
		return []shortcutSection{{"Live sessions", items}, app}
	case ModeSessionChoice:
		return []shortcutSection{
			nav,
			{"Reconnect", []hint{
				sk(k.Open, "attach selected session / start new"),
				sk(k.New, "start new session"),
				sk(k.Cancel, "cancel"),
			}},
			app,
		}
	case ModeConfirmDelete, ModeConfirmKill:
		return []shortcutSection{
			{"Confirm", []hint{
				sk(k.Up, "move up"), sk(k.Down, "move down"),
				hk2("enter/space", "select option"),
				sk(k.Cancel, "cancel"),
			}},
			app,
		}
	case ModeConfirmDiscard:
		return []shortcutSection{
			{"Unsaved changes", []hint{
				sk(k.Up, "move up"), sk(k.Down, "move down"),
				hk2("enter/space", "select option"),
				sk(k.Cancel, "cancel"),
			}},
			app,
		}
	case ModeConfirmQuit:
		return []shortcutSection{
			{"Quit", []hint{
				sk(k.Up, "move up"), sk(k.Down, "move down"),
				hk2("enter/space", "select option"),
				hk2("esc", "stay in SSHerif"),
			}},
			app,
		}
	case ModeHelp:
		return []shortcutSection{
			{"Manual", []hint{
				sk(k.Up, "scroll up"), sk(k.Down, "scroll down"),
				hk2("pgup/pgdn", "page up/down"),
				hk2("home/end", "top/bottom"),
				hk2("esc/q/enter", "close manual"),
			}},
			app,
		}
	case ModeKeys:
		return []shortcutSection{
			{"Keys sheet", []hint{
				sk(k.Up, "scroll up"), sk(k.Down, "scroll down"),
				hk2("pgup/pgdn", "page up/down"),
				hk2("home/end", "top/bottom"),
				sk(k.Keys, "close keys sheet"),
				sk(k.Help, "full manual"),
			}},
		}
	case ModeAI:
		return m.aiShortcutSections()
	default:
		return []shortcutSection{app}
	}
}

func (m Model) formShortcutSections(mode Mode) []shortcutSection {
	k := m.keys
	form := m.form
	items := []hint{
		sk(k.Save, "save"),
		sk(k.Cancel, "cancel/close"),
		hk2("tab", "next field"),
		hk2("shift+tab", "previous field"),
		hk2("up/down", "previous/next field"),
	}
	if mode == ModeCredentialForm {
		return []shortcutSection{{"Credential form", items}}
	}
	if form == nil {
		return []shortcutSection{{"Form", items}}
	}
	if form.Kind == formServer {
		items = append(items,
			hk2("enter", "next field / open Group or Credential picker"),
			hk2("←/→ or space", "change Auth"),
		)
		if form.keyPathFocused() {
			items = append(items, hk2("tab", "complete key path"), sk(k.BrowseKeys, "browse SSH keys"))
		}
	}
	if form.Kind == formSettings {
		items = append(items,
			hk2("←/→ or space", "change selected option"),
			hk2("enter", "on AI key ref: set/rotate API key in keychain"),
		)
	}
	if form.Kind == formGroup {
		items = append(items, hk2("tab/enter", "next field"))
	}
	return []shortcutSection{{"Form", items}}
}

func (m Model) aiShortcutSections() []shortcutSection {
	if m.ai != nil && m.ai.closeConfirm {
		return []shortcutSection{{"Close AI Assistant", []hint{
			{"↑/↓ or k/j", "move option"},
			{"enter/space", "choose Close AI session / Keep running / Stay"},
			{"esc", "stay in AI Assistant"},
		}}, appSection(m)}
	}
	watch := hk2("ctrl+o", "attach to AI tmux session to watch")
	if m.ai != nil && m.ai.phase != aiPhaseIdle {
		watch = hk2("ctrl+o", "watch AI session")
	}
	var items []hint
	phase := aiPhaseIdle
	if m.ai != nil {
		phase = m.ai.phase
	}
	switch phase {
	case aiPhaseConnecting:
		items = []hint{
			{"esc", "cancel/close"},
			watch,
		}
	case aiPhaseNeedsLogin:
		items = []hint{
			{"ctrl+o", "connect to AI session and show login instructions"},
			{"esc", "close"},
		}
	case aiPhaseLoginPrompt:
		items = []hint{
			{"enter", "connect to AI session to log in manually"},
			{"esc", "cancel/back to needs-login state"},
		}
	case aiPhaseApproval:
		items = []hint{
			{"↑/↓ or k/j", "move approval option"},
			{"enter/space", "select Approve/Deny/Edit/Always/Explain (Explain retries)"},
			{"esc", "cancel approval and close"},
			{m.keys.AITechnical.Help().Key, "toggle technical breakdown"},
			watch,
		}
	case aiPhaseExplaining:
		items = []hint{
			{"esc", "cancel explanation and return to approval"},
			watch,
		}
	case aiPhaseOffer:
		items = []hint{
			{"↑/↓ or k/j", "move Continue/Stop option"},
			{"enter/space", "choose Continue or Stop"},
			{"esc", "close overlay"},
			watch,
		}
	case aiPhaseTechnical:
		items = []hint{
			{"esc", "cancel technical breakdown request"},
			watch,
		}
	case aiPhaseEditing:
		items = []hint{
			{"enter", "run edited command"},
			{"esc", "back to approval"},
			watch,
		}
	case aiPhaseWaiting:
		items = []hint{
			watch,
			{"esc", "cancel/close"},
		}
	default:
		items = []hint{
			{"type", "enter prompt"},
			{"enter", "send prompt"},
			{m.keys.AITechnical.Help().Key, "toggle technical breakdown of latest answer"},
			watch,
			{"esc", "close overlay"},
		}
	}
	return []shortcutSection{{"AI overlay", items}, appSection(m)}
}

func appSection(m Model) shortcutSection {
	return shortcutSection{"App", []hint{
		sk(m.keys.Keys, "show all shortcuts for this page"),
		sk(m.keys.Help, "full manual"),
		sk(m.keys.Quit, "quit"),
	}}
}

func contextLabel(mode Mode) string {
	switch mode {
	case ModeBrowse:
		return "Browse"
	case ModeSearch:
		return "Search"
	case ModeTagPicker:
		return "Tag filter"
	case ModeKeyPicker:
		return "SSH key picker"
	case ModeHostPicker:
		return "Import hosts"
	case ModeGroupPicker:
		return "Destination group"
	case ModeServerForm:
		return "Server form"
	case ModeGroupForm:
		return "Group form"
	case ModeSettings:
		return "Settings"
	case ModeCredentialForm:
		return "Credential form"
	case ModeCredentials:
		return "Credentials"
	case ModeCredentialPicker:
		return "Credential picker"
	case ModeSecret:
		return "Secret prompt"
	case ModeSessions:
		return "Live sessions"
	case ModeSessionChoice:
		return "Reconnect picker"
	case ModeConfirmDelete, ModeConfirmKill, ModeConfirmDiscard, ModeConfirmQuit:
		return "Confirmation"
	case ModeHelp:
		return "Manual"
	case ModeKeys:
		return "Keys"
	case ModeAI:
		return "AI overlay"
	default:
		return "Current page"
	}
}

func (m Model) openKeys() (tea.Model, tea.Cmd) {
	if m.mode != ModeKeys {
		m.keysReturn = m.mode
	}
	m.mode = ModeKeys
	m.keysOffset = 0
	m.errMsg = ""
	return m, nil
}

func (m Model) closeKeys() (tea.Model, tea.Cmd) {
	ret := m.keysReturn
	if ret == ModeKeys {
		ret = ModeBrowse
	}
	m.mode = ret
	m.keysReturn = ModeBrowse
	return m, m.restoreFocusCmd()
}

func (m Model) openHelp() (tea.Model, tea.Cmd) {
	if m.mode == ModeKeys {
		m.helpReturn = m.keysReturn
	} else if m.mode != ModeHelp {
		m.helpReturn = m.mode
	}
	m.mode = ModeHelp
	m.helpOffset = 0
	m.errMsg = ""
	return m, nil
}

func (m Model) closeHelp() (tea.Model, tea.Cmd) {
	ret := m.helpReturn
	if ret == ModeHelp || ret == ModeKeys {
		ret = ModeBrowse
	}
	m.mode = ret
	m.helpReturn = ModeBrowse
	return m, m.restoreFocusCmd()
}

func (m Model) restoreFocusCmd() tea.Cmd {
	switch m.mode {
	case ModeServerForm, ModeGroupForm, ModeSettings:
		if m.form != nil {
			return m.form.focusCmd(m.form.Focus)
		}
	case ModeCredentialForm:
		if m.credentialForm != nil {
			return m.credentialForm.focusCmd(m.credentialForm.Focus)
		}
	case ModeSecret:
		if m.secret != nil {
			return m.secret.focusCmd()
		}
	case ModeSearch:
		return m.search.Focus()
	case ModeHostPicker:
		if m.hostFiltering {
			m.hostFilter.SetWidth(hostFilterWidth(m.w()))
			return m.hostFilter.Focus()
		}
	case ModeAI:
		if m.ai != nil && m.ai.phase == aiPhaseIdle {
			return m.ai.input.Focus()
		}
	}
	return nil
}

func (m Model) updateKeys(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Cancel), key.Matches(msg, m.keys.Keys), key.Matches(msg, m.keys.Quit):
		return m.closeKeys()
	case key.Matches(msg, m.keys.Up):
		m.keysOffset = max(0, m.keysOffset-1)
	case key.Matches(msg, m.keys.Down):
		m.keysOffset = min(m.keysMaxOffset(), m.keysOffset+1)
	case msg.String() == "pgup", msg.String() == "b":
		m.keysOffset = max(0, m.keysOffset-m.keysPageSize())
	case msg.String() == "pgdown", msg.String() == "f", msg.String() == " ":
		m.keysOffset = min(m.keysMaxOffset(), m.keysOffset+m.keysPageSize())
	case msg.String() == "home", msg.String() == "g":
		m.keysOffset = 0
	case msg.String() == "end", msg.String() == "G":
		m.keysOffset = m.keysMaxOffset()
	}
	return m, nil
}

const (
	keysSheetIndent = 2
	keysSheetKeyW   = 14
	keysMaxMeasure  = 90
)

func (m Model) keysLines() []string {
	mode := m.keysReturn
	if mode == ModeKeys {
		mode = ModeBrowse
	}
	bodyW := max(20, min(m.w(), keysMaxMeasure))
	indent := strings.Repeat(" ", keysSheetIndent)
	descIndent := indent + strings.Repeat(" ", keysSheetKeyW)
	descW := max(8, bodyW-keysSheetIndent-keysSheetKeyW)

	var lines []string
	for i, section := range m.contextShortcutSections(mode) {
		if i > 0 {
			lines = append(lines, "")
		}
		heading := m.styles.Accent.Render("▸") + " " + m.styles.Section.Render(section.title)
		lines = append(lines, heading)
		for _, item := range section.items {
			keyText := m.styles.FooterKey.Render(item.key)
			pad := strings.Repeat(" ", max(1, keysSheetKeyW-lipgloss.Width(item.key)))
			wrapped := wrapWords(item.desc, descW)
			lines = append(lines, indent+keyText+pad+m.styles.Body.Render(wrapped[0]))
			for _, part := range wrapped[1:] {
				lines = append(lines, descIndent+m.styles.Body.Render(part))
			}
		}
	}
	for i, line := range lines {
		lines[i] = m.truncate(line, bodyW)
	}
	return lines
}

func (m Model) keysPageSize() int {
	return max(1, m.pageBodyHeight(true))
}

func (m Model) keysMaxOffset() int {
	return max(0, len(m.keysLines())-m.keysPageSize())
}

func (m Model) viewKeys() string {
	mode := m.keysReturn
	if mode == ModeKeys {
		mode = ModeBrowse
	}
	avail := m.keysPageSize()
	lines := m.keysLines()
	scrollable := len(lines) > avail
	offset := min(max(0, m.keysOffset), m.keysMaxOffset())
	end := min(len(lines), offset+avail)
	summary := ""
	if scrollable {
		summary = m.styles.Faint.Render(fmt.Sprintf("%d-%d of %d", offset+1, end, len(lines)))
	}
	hints := []hint{{"↑↓/jk", "scroll"}}
	if scrollable {
		hints = []hint{{"↑↓/jk", "scroll"}, {"pgup/pgdn", "page"}}
	}
	footer := m.footer(hints)
	return m.pageSummary("Keys", "Shortcuts for "+contextLabel(mode), summary, strings.Join(lines[offset:end], "\n"), footer)
}
