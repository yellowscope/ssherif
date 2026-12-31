package ui

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"ssherif/internal/config"
	"ssherif/internal/credentials"
	"ssherif/internal/hosts"
	"ssherif/internal/session"
	"ssherif/internal/ssh"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	if nextModel, ok := next.(Model); ok && nextModel.mode == ModeBrowse {
		enteredBrowse := m.mode != ModeBrowse
		pathChanged := !samePath(m.path, nextModel.path)
		if enteredBrowse || pathChanged {
			cmd = tea.Batch(cmd, nextModel.probeVisibleCmd(true))
		}
	}
	return next, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.applyTheme(msg.IsDark())
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.search.SetWidth(m.searchInputWidth())
		m.hostFilter.SetWidth(hostFilterWidth(m.w()))
		if m.form != nil {
			m.form.resize(m.w())
		}
		if m.secret != nil {
			m.secret.First.SetWidth(secretWidth(m.w()))
			m.secret.Second.SetWidth(secretWidth(m.w()))
		}
		m.resizeAI(m.w())
		return m, nil

	case tea.MouseClickMsg:
		return m.updateMouseClick(msg)

	case tea.MouseWheelMsg:
		return m.updateMouseWheel(msg)

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m.requestQuit()
		}
		if key.Matches(msg, m.keys.Keys) {
			if m.mode == ModeKeys {
				return m.closeKeys()
			}
			return m.openKeys()
		}
		if msg.String() == "f2" {
			if m.mode == ModeHelp {
				return m.closeHelp()
			}
			return m.openHelp()
		}
		switch m.mode {
		case ModeBrowse:
			return m.updateBrowse(msg)
		case ModeSearch:
			return m.updateSearch(msg)
		case ModeTagPicker:
			return m.updateTagPicker(msg)
		case ModeKeyPicker:
			return m.updateKeyPicker(msg)
		case ModeHostPicker:
			return m.updateHostPicker(msg)
		case ModeGroupPicker:
			return m.updateGroupPicker(msg)
		case ModeServerForm, ModeGroupForm:
			return m.updateForm(msg)
		case ModeCredentialForm:
			return m.updateCredentialForm(msg)
		case ModeConfirmDelete, ModeConfirmKill:
			return m.updateConfirm(msg)
		case ModeConfirmDiscard:
			return m.updateConfirmDiscard(msg)
		case ModeSecret:
			return m.updateSecret(msg)
		case ModeHelp:
			return m.updateHelp(msg)
		case ModeSettings:
			return m.updateForm(msg)
		case ModeSessions:
			return m.updateSessions(msg)
		case ModeSessionChoice:
			return m.updateSessionChoice(msg)
		case ModeConfirmQuit:
			return m.updateConfirmQuit(msg)
		case ModeCredentials:
			return m.updateCredentials(msg)
		case ModeCredentialPicker:
			return m.updateCredentialPicker(msg)
		case ModeAI:
			return m.updateAI(msg)
		case ModeKeys:
			return m.updateKeys(msg)
		}
		return m, nil

	case probeResultMsg:
		m.probes[msg.ServerID] = msg.Result
		delete(m.probing, msg.ServerID)
		return m, nil

	case sshFinishedMsg:
		if msg.Err != nil {
			m.errMsg = fmt.Sprintf("SSH session to %s ended with error: %v", msg.DisplayName, msg.Err)
			m.notice = ""
		} else {
			m.notice = fmt.Sprintf("SSH session to %s ended.", msg.DisplayName)
			m.errMsg = ""
		}
		return m, m.probeOneCmd(msg.ServerID, true)

	case sessionFinishedMsg:
		if msg.Err != nil {
			m.errMsg = fmt.Sprintf("Session %s ended with error: %v", msg.Name, msg.Err)
			m.notice = ""
		} else {
			m.notice = fmt.Sprintf("Detached from %s. Press s to switch sessions.", msg.Name)
			m.errMsg = ""
		}
		if m.mode == ModeAI && m.ai != nil && m.ai.phase == aiPhaseNeedsLogin {
			if prep := m.aiResumeAfterAttachCmd(); prep != nil {
				return m, prep
			}
		}
		return m, m.refreshSessionsCmd()

	case sessionsMsg:
		m.sessionList = msg.Sessions
		m.clampSessionCursor()
		if msg.Err != nil {
			m.errMsg = fmt.Sprintf("Could not list sessions: %v", msg.Err)
		}
		return m, nil

	case aiResultMsg:
		return m.applyAIResult(msg)

	case aiExplainMsg:
		return m.applyAIExplain(msg)

	case aiPreparedMsg:
		return m.applyAIPrepared(msg)

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	default:
		return m.updateFocusedComponent(msg)
	}
}

func (m Model) updateFocusedComponent(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case ModeSearch:
		old := m.query
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		m.query = m.search.Value()
		if m.query != old {
			m.rebuildRows()
			return m, tea.Batch(cmd, m.probeVisibleCmd(false))
		}
		return m, cmd
	case ModeHostPicker:
		var cmd tea.Cmd
		m.hostFilter, cmd = m.hostFilter.Update(msg)
		m.clampHostCursor()
		return m, cmd
	case ModeServerForm, ModeGroupForm, ModeSettings:
		if m.form != nil && len(m.form.Fields) > 0 && m.form.Fields[m.form.Focus].Kind == fieldText {
			var cmd tea.Cmd
			m.form.Fields[m.form.Focus].Input, cmd = m.form.Fields[m.form.Focus].Input.Update(msg)
			return m, cmd
		}
	case ModeCredentialForm:
		if m.credentialForm != nil && len(m.credentialForm.Fields) > 0 && m.credentialForm.Fields[m.credentialForm.Focus].Kind == fieldText {
			var cmd tea.Cmd
			m.credentialForm.Fields[m.credentialForm.Focus].Input, cmd = m.credentialForm.Fields[m.credentialForm.Focus].Input.Update(msg)
			return m, cmd
		}
	case ModeSecret:
		if m.secret != nil {
			var cmd tea.Cmd
			if m.secret.Focus == 0 {
				m.secret.First, cmd = m.secret.First.Update(msg)
			} else {
				m.secret.Second, cmd = m.secret.Second.Update(msg)
			}
			return m, cmd
		}
	case ModeAI:
		if m.ai != nil {
			var cmd tea.Cmd
			switch m.ai.phase {
			case aiPhaseEditing:
				m.ai.editInput, cmd = m.ai.editInput.Update(msg)
			case aiPhaseIdle:
				m.ai.input, cmd = m.ai.input.Update(msg)
			}
			return m, cmd
		}
	}
	return m, nil
}

func (m Model) updateBrowse(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.errMsg = ""
	m.notice = ""
	if m.cfg.Settings.TypeToSearchEnabled() {
		if text, ok := typeToSearchText(msg); ok {
			return m.openSearchWith(text)
		}
	}
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m.requestQuit()
	case key.Matches(msg, m.keys.Up):
		m.moveCursor(-1)
	case key.Matches(msg, m.keys.Down):
		m.moveCursor(1)
	case msg.String() == "pgup":
		m.moveCursor(-m.browseListHeight())
	case msg.String() == "pgdown":
		m.moveCursor(m.browseListHeight())
	case key.Matches(msg, m.keys.Open):
		// Connecting is deliberate: require enter for servers. Right/l still
		// open groups, but must not launch an SSH session by accident.
		if row, ok := m.selectedRow(); ok && (row.Kind == RowServer || row.Kind == RowLocal) && msg.String() != "enter" {
			return m, nil
		}
		return m.openSelection()
	case key.Matches(msg, m.keys.ForegroundOpen):
		// Force a foreground ssh, bypassing tmux even when it is available.
		if row, ok := m.selectedRow(); ok && row.Kind == RowServer {
			return m.connect(row.ServerID, true)
		}
	case key.Matches(msg, m.keys.Back):
		if len(m.path) == 0 && msg.String() == "esc" {
			return m.requestQuit()
		}
		return m.goUp()
	case key.Matches(msg, m.keys.Search):
		return m.openSearch()
	case key.Matches(msg, m.keys.Tags):
		return m.openTagPicker()
	case key.Matches(msg, m.keys.Sessions):
		return m.openSessions()
	case key.Matches(msg, m.keys.AddServer):
		return m.openNewServerForm()
	case key.Matches(msg, m.keys.AddGroup):
		return m.openNewGroupForm()
	case key.Matches(msg, m.keys.ImportHosts):
		return m.openHostPicker()
	case key.Matches(msg, m.keys.Edit):
		return m.openEditSelection()
	case key.Matches(msg, m.keys.Delete):
		return m.openDeleteConfirm()
	case key.Matches(msg, m.keys.Password):
		return m.startPasswordPrompt()
	case key.Matches(msg, m.keys.Credentials):
		return m.openCredentials()
	case key.Matches(msg, m.keys.Refresh):
		return m, m.probeVisibleCmd(true)
	case key.Matches(msg, m.keys.Reload):
		return m.reload()
	case key.Matches(msg, m.keys.Settings):
		return m.openSettings()
	case key.Matches(msg, m.keys.AI):
		return m.openAI()
	case key.Matches(msg, m.keys.Help):
		return m.openHelp()
	}
	return m, nil
}

func (m Model) openSelection() (tea.Model, tea.Cmd) {
	row, ok := m.selectedRow()
	if !ok {
		return m, nil
	}
	switch row.Kind {
	case RowParent:
		return m.goUp()
	case RowGroup:
		m.path = append([]string(nil), row.GroupPath...)
		m.cursor = 0
		m.rebuildRows()
		return m, nil
	case RowServer:
		return m.connect(row.ServerID, false)
	case RowLocal:
		return m.connectLocal()
	}
	return m, nil
}

func (m Model) goUp() (tea.Model, tea.Cmd) {
	if len(m.path) == 0 {
		return m, nil
	}
	child := m.path[len(m.path)-1]
	m.path = m.path[:len(m.path)-1]
	m.rebuildRows()
	for i, row := range m.rows {
		if row.Kind == RowGroup && row.GroupID == child {
			m.cursor = i
			break
		}
	}
	return m, nil
}

// withAvailablePassword drops a keychain reference when no secret is stored,
// so ssh prompts for the password directly instead of running askpass with a
// missing secret.
func (m Model) withAvailablePassword(server config.Server) config.Server {
	if strings.TrimSpace(server.PasswordRef) == "" {
		return server
	}
	if m.store == nil {
		server.PasswordRef = ""
		return server
	}
	if _, err := m.store.Get(server.PasswordRef); err != nil {
		server.PasswordRef = ""
	}
	return server
}

func (m Model) connect(serverID string, forceForeground bool) (tea.Model, tea.Cmd) {
	ref, ok := m.cfg.FindServerByID(serverID)
	if !ok {
		m.errMsg = "Server no longer exists in the config."
		return m, nil
	}
	if m.builder == nil {
		m.errMsg = "SSH support is unavailable."
		return m, nil
	}
	if m.sshErr != nil {
		m.errMsg = fmt.Sprintf("SSH client unavailable: %v", m.sshErr)
		return m, nil
	}
	server, err := m.cfg.ResolveAuth(ref.Server)
	if err != nil {
		m.errMsg = "Saved credential not found. Edit the server and choose one."
		return m, nil
	}
	server = m.withAvailablePassword(server)
	cmd, err := m.builder.Command(server, m.cfgPath)
	if err != nil {
		m.errMsg = fmt.Sprintf("Could not build ssh command: %v", err)
		return m, nil
	}
	name := ref.Server.DisplayName

	if forceForeground || m.sessionMode != config.SessionModeTmux {
		if forceForeground {
			m.notice = fmt.Sprintf("Connecting to %s with foreground ssh (tmux bypassed). Type exit or Ctrl+D to end it.", name)
		} else {
			m.notice = fmt.Sprintf("Connecting to %s (foreground ssh, no tmux). Type exit or Ctrl+D to end it.", name)
		}
		m.errMsg = ""
		return m, titledProcess(cmd, "SSHerif · ssh · "+name, func(err error) tea.Msg {
			return sshFinishedMsg{ServerID: serverID, DisplayName: name, Err: err}
		})
	}
	if !m.sessionsEnabled() {
		m.errMsg = fmt.Sprintf("tmux unavailable: %v. Set sessionMode to \"single\" to connect without it.", m.sessions.Err)
		return m, nil
	}

	m.errMsg = ""
	existing := m.sessions.ForServer(serverID)
	if len(existing) > 0 {
		m.sessionChoice = &sessionChoice{
			ServerID:    serverID,
			DisplayName: name,
			Target:      server.Target(),
			Sessions:    existing,
			Cmd:         cmd,
		}
		// List() is newest-first, so the first entry is the most recent.
		m.choiceCursor = 0
		m.mode = ModeSessionChoice
		return m, nil
	}
	return m.startSession(serverID, name, server.Target(), cmd)
}

func (m Model) connectLocal() (tea.Model, tea.Cmd) {
	if !m.sessionsManaged() {
		m.errMsg = "Local shell requires tmux. Install tmux or choose a tmux-enabled session mode."
		return m, nil
	}
	if !m.sessionsEnabled() {
		msg := "Local shell requires tmux. Install tmux or check settings.tmuxBinary."
		if m.sessions != nil && m.sessions.Err != nil {
			msg += " (" + m.sessions.Err.Error() + ")"
		}
		m.errMsg = msg
		return m, nil
	}
	m.errMsg = ""
	cmd := session.LocalShellCommand()
	existing := m.sessions.ForServer(session.LocalServerID)
	if len(existing) > 0 {
		m.sessionChoice = &sessionChoice{
			ServerID:    session.LocalServerID,
			DisplayName: session.LocalDisplayName,
			Target:      session.LocalTarget,
			Sessions:    existing,
			Cmd:         cmd,
		}
		m.choiceCursor = 0
		m.mode = ModeSessionChoice
		return m, nil
	}
	return m.startSession(session.LocalServerID, session.LocalDisplayName, session.LocalTarget, cmd)
}

func (m Model) startSession(serverID, displayName, target string, cmd *exec.Cmd) (tea.Model, tea.Cmd) {
	var info session.Info
	var err error
	if serverID == session.LocalServerID {
		info, err = m.sessions.CreateWithOptions(serverID, displayName, target, cmd, session.CreateOptions{
			Kind: session.KindLocal,
		})
	} else {
		info, err = m.sessions.Create(serverID, displayName, target, cmd)
	}
	if err != nil {
		m.errMsg = fmt.Sprintf("Could not start session: %v", err)
		return m, nil
	}
	return m.attachSession(info.Name, info.DisplayName())
}

func (m Model) attachSession(name, label string) (tea.Model, tea.Cmd) {
	cmd, err := m.sessions.AttachCmd(name)
	if err != nil {
		m.errMsg = fmt.Sprintf("Could not attach to session: %v", err)
		return m, nil
	}
	m.notice = fmt.Sprintf("Attached to %s. Ctrl+] detaches and keeps it running; type exit in the shell to end it.", label)
	m.errMsg = ""
	return m, titledProcess(cmd, "SSHerif · tmux · "+label, func(err error) tea.Msg {
		return sessionFinishedMsg{Name: label, Err: err}
	})
}

func (m Model) sessionsManaged() bool {
	return m.sessionMode == config.SessionModeTmux && m.sessions != nil
}

func (m Model) sessionsEnabled() bool {
	return m.sessionsManaged() && m.sessions.Available()
}

func (m Model) refreshSessionsCmd() tea.Cmd {
	mgr := m.sessions
	if mgr == nil {
		return nil
	}
	return func() tea.Msg {
		list, err := mgr.List()
		return sessionsMsg{Sessions: list, Err: err}
	}
}

func (m Model) openSessions() (tea.Model, tea.Cmd) {
	if !m.sessionsManaged() {
		m.errMsg = "Session switching is disabled (sessionMode is \"single\")."
		return m, nil
	}
	if !m.sessions.Available() {
		m.errMsg = fmt.Sprintf("tmux unavailable: %v. Install tmux or check settings.tmuxBinary.", m.sessions.Err)
		return m, nil
	}
	list, err := m.sessions.List()
	if err != nil {
		m.errMsg = fmt.Sprintf("Could not list sessions: %v", err)
		return m, nil
	}
	m.sessionList = list
	m.clampSessionCursor()
	m.mode = ModeSessions
	m.errMsg = ""
	m.notice = ""
	return m, nil
}

func (m Model) updateSessions(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Cancel):
		m.mode = ModeBrowse
		return m, nil
	case key.Matches(msg, m.keys.Quit):
		return m.requestQuit()
	case key.Matches(msg, m.keys.Up):
		if m.sessionCursor > 0 {
			m.sessionCursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.sessionCursor < len(m.sessionList)-1 {
			m.sessionCursor++
		}
	case key.Matches(msg, m.keys.Refresh):
		return m, m.refreshSessionsCmd()
	case key.Matches(msg, m.keys.Open):
		return m.attachSelectedSession()
	case key.Matches(msg, m.keys.AI):
		return m.openAI()
	case key.Matches(msg, m.keys.Kill):
		return m.openKillConfirm()
	}
	return m, nil
}

func (m Model) attachSelectedSession() (tea.Model, tea.Cmd) {
	if len(m.sessionList) == 0 {
		return m, nil
	}
	info := m.sessionList[m.sessionCursor]
	m.mode = ModeBrowse
	return m.attachSession(info.Name, info.DisplayName())
}

// openKillConfirm names the session and asks before terminating its connection.
func (m Model) openKillConfirm() (tea.Model, tea.Cmd) {
	if len(m.sessionList) == 0 {
		return m, nil
	}
	info := m.sessionList[m.sessionCursor]
	body := "The SSH connection will be terminated."
	title := fmt.Sprintf("Kill session %q?", info.DisplayName())
	if info.IsAI() {
		body = "This AI audit session will be terminated. The audit log remains, but its live scrollback ends."
		title = fmt.Sprintf("Kill AI session %q?", info.DisplayName())
	}
	if info.Target != "" {
		body = info.Target + "\n\n" + body
	}
	m.confirm = &Confirm{
		Kind:         confirmKillSession,
		Title:        title,
		Body:         body,
		SessionName:  info.Name,
		SessionLabel: info.DisplayName(),
		SessionAI:    info.IsAI(),
	}
	m.confirmReturn = ModeSessions
	m.confirmCursor = 0 // default to cancel
	m.mode = ModeConfirmKill
	return m, nil
}

func (m *Model) clampSessionCursor() {
	if len(m.sessionList) == 0 {
		m.sessionCursor = 0
		return
	}
	if m.sessionCursor >= len(m.sessionList) {
		m.sessionCursor = len(m.sessionList) - 1
	}
	if m.sessionCursor < 0 {
		m.sessionCursor = 0
	}
}

func (m Model) updateSessionChoice(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	choice := m.sessionChoice
	if choice == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	switch {
	case key.Matches(msg, m.keys.Up):
		if m.choiceCursor > 0 {
			m.choiceCursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.choiceCursor < len(choice.Sessions) {
			m.choiceCursor++
		}
	case key.Matches(msg, m.keys.Open):
		return m.attachChoice()
	case key.Matches(msg, m.keys.New):
		m.sessionChoice = nil
		m.mode = ModeBrowse
		if choice.Cmd == nil {
			return m, nil
		}
		return m.startSession(choice.ServerID, choice.DisplayName, choice.Target, choice.Cmd)
	case key.Matches(msg, m.keys.Cancel), key.Matches(msg, m.keys.Quit):
		m.sessionChoice = nil
		m.mode = ModeBrowse
		m.notice = "Connection cancelled."
	}
	return m, nil
}

// attachChoice opens the selected live session, or starts a new session when
// the New session row is selected (or there is nothing to attach).
func (m Model) attachChoice() (tea.Model, tea.Cmd) {
	choice := m.sessionChoice
	if choice == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	if len(choice.Sessions) == 0 || m.choiceCursor >= len(choice.Sessions) {
		m.sessionChoice = nil
		m.mode = ModeBrowse
		if choice.Cmd == nil {
			return m, nil
		}
		return m.startSession(choice.ServerID, choice.DisplayName, choice.Target, choice.Cmd)
	}
	if m.choiceCursor < 0 {
		m.choiceCursor = 0
	}
	info := choice.Sessions[m.choiceCursor]
	m.sessionChoice = nil
	m.mode = ModeBrowse
	return m.attachSession(info.Name, info.DisplayName())
}

func (m Model) requestQuit() (tea.Model, tea.Cmd) {
	if !m.sessionsEnabled() {
		return m, tea.Quit
	}
	list, err := m.sessions.List()
	if err != nil || len(list) == 0 {
		return m, tea.Quit
	}
	m.sessionList = list
	m.quitCount = len(list)
	if m.mode != ModeConfirmQuit {
		m.quitReturn = m.mode
	}
	m.quitCursor = 0
	m.mode = ModeConfirmQuit
	return m, nil
}

func (m Model) updateConfirmQuit(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.quitCursor > 0 {
			m.quitCursor--
		}
	case "down", "j":
		if m.quitCursor < 2 {
			m.quitCursor++
		}
	case "enter", "space":
		switch m.quitCursor {
		case 0:
			return m, tea.Quit
		case 1:
			return m.killAllAndQuit()
		default:
			return m.cancelQuit()
		}
	case "esc":
		return m.cancelQuit()
	}
	return m, nil
}

func (m Model) killAllAndQuit() (tea.Model, tea.Cmd) {
	if err := m.sessions.KillAll(); err != nil {
		m.errMsg = fmt.Sprintf("Could not kill sessions: %v", err)
		m.mode = m.quitReturn
		m.quitCount = 0
		m.quitCursor = 0
		return m, nil
	}
	return m, tea.Quit
}

func (m Model) cancelQuit() (tea.Model, tea.Cmd) {
	m.mode = m.quitReturn
	m.quitCount = 0
	m.quitCursor = 0
	return m, nil
}

func (m Model) openSearch() (tea.Model, tea.Cmd) {
	return m.openSearchWith("")
}

func (m Model) openSearchWith(initial string) (tea.Model, tea.Cmd) {
	m.mode = ModeSearch
	if initial != "" {
		m.query += initial
	}
	m.search.SetValue(m.query)
	m.search.CursorEnd()
	m.search.SetWidth(m.searchInputWidth())
	m.rebuildRows()
	return m, tea.Batch(m.search.Focus(), m.probeVisibleCmd(false))
}

// typeToSearchText reports whether a key press starts a search from browse
// mode. Printable text with no command modifier qualifies, except bare "/"
// (which opens an empty search) and whitespace-only input.
func typeToSearchText(msg tea.KeyPressMsg) (string, bool) {
	if msg.Text == "" || msg.Text == "/" {
		return "", false
	}
	if msg.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModMeta|tea.ModSuper|tea.ModHyper) != 0 {
		return "", false
	}
	if strings.TrimSpace(msg.Text) == "" {
		return "", false
	}
	for _, r := range msg.Text {
		if !unicode.IsPrint(r) {
			return "", false
		}
	}
	return msg.Text, true
}

func (m Model) updateSearch(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.query = ""
		m.search.SetValue("")
		m.mode = ModeBrowse
		m.rebuildRows()
		return m, m.probeVisibleCmd(false)
	case "up", "ctrl+p":
		m.moveCursor(-1)
		return m, nil
	case "down", "ctrl+n":
		m.moveCursor(1)
		return m, nil
	case "pgup":
		m.moveCursor(-m.browseListHeight())
		return m, nil
	case "pgdown":
		m.moveCursor(m.browseListHeight())
		return m, nil
	case "enter":
		return m.openSelection()
	}
	old := m.query
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)
	m.query = m.search.Value()
	if m.query != old {
		m.rebuildRows()
		return m, tea.Batch(cmd, m.probeVisibleCmd(false))
	}
	return m, cmd
}

func (m Model) openTagPicker() (tea.Model, tea.Cmd) {
	m.mode = ModeTagPicker
	m.tagBackup = copyBoolMap(m.selected)
	m.refreshTags()
	m.tagCursor = 0
	for i, tag := range m.tags {
		if m.selected[tag] {
			m.tagCursor = i
			break
		}
	}
	return m, nil
}

func (m Model) updateTagPicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Up):
		if m.tagCursor > 0 {
			m.tagCursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.tagCursor < len(m.tags)-1 {
			m.tagCursor++
		}
	case key.Matches(msg, m.keys.Toggle):
		if len(m.tags) > 0 {
			tag := m.tags[m.tagCursor]
			if m.selected[tag] {
				delete(m.selected, tag)
			} else {
				m.selected[tag] = true
			}
		}
	case key.Matches(msg, m.keys.Clear):
		m.selected = map[string]bool{}
	case key.Matches(msg, m.keys.Cancel):
		m.selected = copyBoolMap(m.tagBackup)
		m.tagBackup = nil
		m.mode = ModeBrowse
		m.rebuildRows()
		return m, m.probeVisibleCmd(false)
	case key.Matches(msg, m.keys.Open):
		m.tagBackup = nil
		m.mode = ModeBrowse
		m.rebuildRows()
		return m, m.probeVisibleCmd(false)
	}
	return m, nil
}

func (m Model) openNewServerForm() (tea.Model, tea.Cmd) {
	m.form = newServerForm(m.path, nil, m.w())
	m.mode = ModeServerForm
	return m, m.form.focusCmd(0)
}

func (m Model) openEditSelection() (tea.Model, tea.Cmd) {
	row, ok := m.selectedRow()
	if !ok {
		return m, nil
	}
	switch row.Kind {
	case RowServer:
		ref, ok := m.cfg.FindServerByID(row.ServerID)
		if !ok {
			return m, nil
		}
		server := ref.Server
		m.form = newServerForm(ref.Path, &server, m.w())
		if server.CredentialID != "" {
			cred, ok := m.cfg.CredentialByID(server.CredentialID)
			if ok {
				m.form.setCredential(cred.ID, cred.Name, cred.Username)
			} else {
				m.form.setCredential(server.CredentialID, server.CredentialID, server.Username)
			}
		}
		if m.form.Auth.hasPassword() && m.store != nil && strings.TrimSpace(server.PasswordRef) != "" {
			if _, err := m.store.Get(server.PasswordRef); err == nil {
				m.form.markPasswordSet(true)
			}
		}
	case RowGroup:
		group := m.cfg.GroupAt(row.GroupPath)
		if group == nil {
			return m, nil
		}
		g := *group
		m.form = newGroupForm(row.GroupPath, &g, m.w())
	case RowParent:
		return m, nil
	case RowLocal:
		m.errMsg = "Local shell is built in and cannot be edited."
		return m, nil
	}
	m.mode = ModeServerForm
	if m.form.Kind == formGroup {
		m.mode = ModeGroupForm
	}
	return m, m.form.focusCmd(0)
}

func (m Model) openNewGroupForm() (tea.Model, tea.Cmd) {
	m.form = newGroupForm(m.path, nil, m.w())
	m.mode = ModeGroupForm
	return m, m.form.focusCmd(0)
}

func (m Model) openSettings() (tea.Model, tea.Cmd) {
	m.form = newSettingsForm(m.cfg, m.w())
	m.mode = ModeSettings
	m.errMsg = ""
	return m, m.form.focusCmd(settingsFieldSSH)
}

func (m Model) updateForm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.form == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	if m.form.Kind == formServer && m.form.Focus == serverFieldAuth {
		switch {
		case key.Matches(msg, m.keys.AuthPrev):
			m.form.cycleAuth(-1)
			return m, nil
		case key.Matches(msg, m.keys.AuthNext):
			m.form.cycleAuth(1)
			return m, nil
		}
	}
	if m.form.Kind == formServer && m.form.Focus == serverFieldGroup {
		switch msg.String() {
		case "enter", "right", "l", " ":
			return m.openGroupPicker()
		}
	}
	if m.form.Kind == formServer && m.form.Focus == serverFieldCredential {
		switch msg.String() {
		case "enter", "right", "l", " ":
			return m.openCredentialPicker()
		}
	}
	if m.form.Kind == formSettings && isSettingsSelectField(m.form.Focus) {
		switch {
		case key.Matches(msg, m.keys.AuthPrev):
			m.form.cycleField(m.form.Focus, -1)
			return m, nil
		case key.Matches(msg, m.keys.AuthNext):
			m.form.cycleField(m.form.Focus, 1)
			return m, nil
		}
	}
	if m.form.Kind == formSettings && m.form.Focus == settingsFieldAIKeyRef && msg.String() == "enter" {
		ref := strings.TrimSpace(m.form.Fields[settingsFieldAIKeyRef].Input.Value())
		if ref == "" {
			ref = config.DefaultAIKeyRef
		}
		m.form.Fields[m.form.Focus].Input.Blur()
		m.secret = newAISecretPrompt(ref)
		m.secretReturn = ModeSettings
		m.mode = ModeSecret
		m.notice = ""
		m.errMsg = ""
		return m, m.secret.focusCmd()
	}
	switch {
	case key.Matches(msg, m.keys.Cancel):
		if m.form.isDirty() {
			m.confirmCursor = 0 // default to "Save and close"
			m.mode = ModeConfirmDiscard
			return m, nil
		}
		m.form = nil
		m.mode = ModeBrowse
		return m, nil
	case key.Matches(msg, m.keys.Save):
		return m.saveForm()
	case key.Matches(msg, m.keys.BrowseKeys):
		if m.form.keyPathFocused() {
			return m.openKeyPicker()
		}
		return m, nil
	case msg.String() == "tab" && m.form.canCompleteKeyPath():
		var cmd tea.Cmd
		m.form.Fields[m.form.Focus].Input, cmd = m.form.Fields[m.form.Focus].Input.Update(msg)
		return m, cmd
	case key.Matches(msg, m.keys.PrevField):
		return m, m.form.prev()
	case key.Matches(msg, m.keys.NextField):
		if m.form.Focus == len(m.form.Fields)-1 {
			return m, nil
		}
		return m, m.form.next()
	}
	if m.form.Fields[m.form.Focus].Kind != fieldText {
		return m, nil
	}
	var cmd tea.Cmd
	m.form.Fields[m.form.Focus].Input, cmd = m.form.Fields[m.form.Focus].Input.Update(msg)
	return m, cmd
}

func (m Model) openKeyPicker() (tea.Model, tea.Cmd) {
	m.keyChoices = discoverSSHKeys()
	m.keyCursor = 0
	if m.form != nil && m.form.Kind == formServer {
		current := m.form.Fields[serverFieldKeyPath].Input.Value()
		for i, choice := range m.keyChoices {
			if choice == current {
				m.keyCursor = i
				break
			}
		}
	}
	m.mode = ModeKeyPicker
	return m, nil
}

func (m Model) updateKeyPicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Cancel):
		if m.form == nil {
			m.mode = ModeBrowse
			return m, nil
		}
		m.mode = ModeServerForm
		return m, m.form.focusCmd(serverFieldKeyPath)
	case key.Matches(msg, m.keys.Up):
		if m.keyCursor > 0 {
			m.keyCursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.keyCursor < len(m.keyChoices)-1 {
			m.keyCursor++
		}
	case key.Matches(msg, m.keys.Open):
		return m.chooseKey()
	}
	return m, nil
}

func (m Model) chooseKey() (tea.Model, tea.Cmd) {
	if len(m.keyChoices) > 0 && m.form != nil {
		input := &m.form.Fields[serverFieldKeyPath].Input
		input.SetValue(m.keyChoices[m.keyCursor])
		input.CursorEnd()
	}
	if m.form == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	m.mode = ModeServerForm
	return m, m.form.focusCmd(serverFieldKeyPath)
}

func (m Model) openGroupPicker() (tea.Model, tea.Cmd) {
	if m.form == nil || m.form.Kind != formServer {
		return m, nil
	}
	m.groupChoices = m.groupChoicesFor(m.form.Path)
	m.groupCursor = 0
	for i, choice := range m.groupChoices {
		if samePath(choice.Path, m.form.DestPath) {
			m.groupCursor = i
			break
		}
	}
	m.mode = ModeGroupPicker
	return m, nil
}

func (m Model) updateGroupPicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Up):
		if m.groupCursor > 0 {
			m.groupCursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.groupCursor < len(m.groupChoices)-1 {
			m.groupCursor++
		}
	case key.Matches(msg, m.keys.Open):
		return m.chooseGroup()
	case key.Matches(msg, m.keys.Cancel):
		if m.form == nil {
			m.mode = ModeBrowse
			return m, nil
		}
		m.mode = ModeServerForm
		return m, m.form.focusCmd(serverFieldGroup)
	}
	return m, nil
}

func (m Model) chooseGroup() (tea.Model, tea.Cmd) {
	if m.form == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	if len(m.groupChoices) == 0 {
		m.mode = ModeServerForm
		return m, m.form.focusCmd(serverFieldGroup)
	}
	if m.groupCursor >= len(m.groupChoices) {
		m.groupCursor = len(m.groupChoices) - 1
	}
	m.form.DestPath = append([]string(nil), m.groupChoices[m.groupCursor].Path...)
	m.mode = ModeServerForm
	return m, m.form.focusCmd(serverFieldGroup)
}

func (m Model) openHostPicker() (tea.Model, tea.Cmd) {
	discovered := hosts.Discover()
	m.hostChoices = nil
	m.hostSelected = map[string]bool{}
	m.hostHidden = 0
	m.hostCursor = 0

	seen := map[string]bool{}
	for _, entry := range discovered {
		if m.hostConfigured(entry) {
			m.hostHidden++
			continue
		}
		key := hostEntryKey(entry)
		if seen[key] {
			continue
		}
		seen[key] = true
		m.hostChoices = append(m.hostChoices, entry)
	}

	m.hostFilter = textinput.New()
	m.hostFilter.Prompt = ""
	m.hostFilter.Placeholder = "Search hosts by name…"
	m.hostFilter.CharLimit = 200
	m.hostFilter.Blur()
	m.hostFiltering = false
	m.mode = ModeHostPicker
	m.errMsg = ""
	m.notice = ""
	return m, nil
}

func (m Model) updateHostPicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		if m.hostFiltering {
			m.hostFilter.SetValue("")
			m.hostFilter.Blur()
			m.hostFiltering = false
			m.clampHostCursor()
			return m, nil
		}
		m.mode = ModeBrowse
		m.hostChoices = nil
		m.hostSelected = nil
		m.hostFiltering = false
		m.hostFilter.Blur()
		return m, nil
	case "up", "ctrl+p":
		if m.hostCursor > 0 {
			m.hostCursor--
		}
		return m, nil
	case "down", "ctrl+n":
		if m.hostCursor < len(m.visibleHostChoices())-1 {
			m.hostCursor++
		}
		return m, nil
	case "enter":
		return m.importHosts()
	}

	if m.hostFiltering {
		if msg.String() == "tab" {
			return m.toggleHostChoice()
		}
		var cmd tea.Cmd
		m.hostFilter, cmd = m.hostFilter.Update(msg)
		m.clampHostCursor()
		return m, cmd
	}

	if key.Matches(msg, m.keys.Search) {
		m.hostFiltering = true
		return m, m.hostFilter.Focus()
	}
	if key.Matches(msg, m.keys.Up) {
		if m.hostCursor > 0 {
			m.hostCursor--
		}
		return m, nil
	}
	if key.Matches(msg, m.keys.Down) {
		if m.hostCursor < len(m.visibleHostChoices())-1 {
			m.hostCursor++
		}
		return m, nil
	}
	if key.Matches(msg, m.keys.Toggle) {
		return m.toggleHostChoice()
	}
	return m, nil
}

func (m Model) toggleHostChoice() (tea.Model, tea.Cmd) {
	choices := m.visibleHostChoices()
	if len(choices) > 0 && m.hostCursor < len(choices) {
		key := hostEntryKey(choices[m.hostCursor])
		if m.hostSelected[key] {
			delete(m.hostSelected, key)
		} else {
			m.hostSelected[key] = true
		}
	}
	return m, nil
}

func (m Model) visibleHostChoices() []hosts.Entry {
	query := strings.ToLower(strings.TrimSpace(m.hostFilter.Value()))
	if query == "" {
		return m.hostChoices
	}
	out := make([]hosts.Entry, 0, len(m.hostChoices))
	for _, entry := range m.hostChoices {
		fields := []string{entry.DisplayName, entry.Host, entry.ResolvedHost}
		for _, field := range fields {
			if strings.Contains(strings.ToLower(field), query) {
				out = append(out, entry)
				break
			}
		}
	}
	return out
}

func (m *Model) clampHostCursor() {
	choices := m.visibleHostChoices()
	if len(choices) == 0 {
		m.hostCursor = 0
		return
	}
	if m.hostCursor >= len(choices) {
		m.hostCursor = len(choices) - 1
	}
	if m.hostCursor < 0 {
		m.hostCursor = 0
	}
}

func (m Model) importHosts() (tea.Model, tea.Cmd) {
	choices := m.visibleHostChoices()
	selected := make([]hosts.Entry, 0, len(m.hostChoices))
	for _, entry := range m.hostChoices {
		if m.hostSelected[hostEntryKey(entry)] {
			selected = append(selected, entry)
		}
	}
	if len(selected) == 0 {
		if len(choices) == 0 {
			m.notice = "No hosts match the filter."
			return m, nil
		}
		selected = append(selected, choices[m.hostCursor])
	}
	if len(selected) == 0 {
		m.notice = "No hosts available to import."
		return m, nil
	}

	clone := m.cfg.Clone()
	destPath := append([]string(nil), m.path...)
	if clone.GroupAt(destPath) == nil {
		groupID := ""
		for i := range clone.Groups {
			if strings.EqualFold(strings.TrimSpace(clone.Groups[i].Name), "Imported") {
				groupID = clone.Groups[i].ID
				break
			}
		}
		if groupID == "" {
			groupID = clone.NewGroupID("Imported")
			clone.Groups = append(clone.Groups, config.Group{ID: groupID, Name: "Imported"})
		}
		destPath = []string{groupID}
	}

	existing := map[string]bool{}
	for _, ref := range clone.AllServers() {
		existing[hostKey(ref.Server.Host, ref.Server.EffectivePort())] = true
	}

	imported := 0
	skipped := 0
	for _, entry := range selected {
		key := hostEntryKey(entry)
		resolvedKey := hostKey(entry.ResolvedHost, entry.Port)
		if existing[key] || (entry.ResolvedHost != "" && existing[resolvedKey]) {
			skipped++
			continue
		}
		displayName := strings.TrimSpace(entry.DisplayName)
		if displayName == "" {
			displayName = entry.Host
		}
		server := config.Server{
			ID:          clone.NewServerID(displayName),
			DisplayName: displayName,
			Host:        entry.Host,
			Port:        entry.Port,
			Username:    strings.TrimSpace(entry.Username),
		}
		if err := clone.AddServer(destPath, server); err != nil {
			m.errMsg = "Import target no longer exists."
			return m, nil
		}
		existing[key] = true
		existing[resolvedKey] = true
		imported++
	}

	if imported == 0 {
		m.mode = ModeBrowse
		m.hostChoices = nil
		m.hostSelected = nil
		m.notice = fmt.Sprintf("No new hosts to import (%d already configured).", skipped)
		m.errMsg = ""
		return m, nil
	}
	if _, err := clone.Normalize(); err != nil {
		m.errMsg = err.Error()
		return m, nil
	}
	if err := clone.Validate(); err != nil {
		m.errMsg = err.Error()
		return m, nil
	}
	if err := clone.Save(m.cfgPath); err != nil {
		m.errMsg = err.Error()
		return m, nil
	}

	m.cfg = clone
	m.mode = ModeBrowse
	m.hostChoices = nil
	m.hostSelected = nil
	m.path = destPath
	m.refreshTags()
	m.rebuildRows()
	m.cursor = 0
	m.notice = fmt.Sprintf("Imported %s.", plural(imported, "host"))
	if skipped > 0 {
		m.notice += fmt.Sprintf(" Skipped %s already configured.", plural(skipped, "host"))
	}
	m.errMsg = ""
	return m, m.probeVisibleCmd(false)
}

func (m Model) hostConfigured(entry hosts.Entry) bool {
	for _, ref := range m.cfg.AllServers() {
		if ref.Server.EffectivePort() != entry.Port {
			continue
		}
		host := hostKey(ref.Server.Host, ref.Server.EffectivePort())
		if host == hostEntryKey(entry) {
			return true
		}
		if entry.ResolvedHost != "" && host == hostKey(entry.ResolvedHost, entry.Port) {
			return true
		}
	}
	return false
}

func hostEntryKey(entry hosts.Entry) string {
	return hostKey(entry.Host, entry.Port)
}

func hostKey(host string, port int) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if port == 0 {
		port = config.DefaultSSHPort
	}
	return fmt.Sprintf("%s:%d", host, port)
}

func (m Model) saveForm() (tea.Model, tea.Cmd) {
	if m.form == nil {
		return m, nil
	}
	switch m.form.Kind {
	case formServer:
		return m.saveServerForm()
	case formGroup:
		return m.saveGroupForm()
	case formSettings:
		return m.saveSettingsForm()
	}
	return m, nil
}

func (m Model) saveSettingsForm() (tea.Model, tea.Cmd) {
	form := m.form
	sshBinary := strings.TrimSpace(form.Fields[settingsFieldSSH].Input.Value())
	tmuxBinary := strings.TrimSpace(form.Fields[settingsFieldTmux].Input.Value())
	sessionMode := sessionModeAt(form.Fields[settingsFieldSessions].Value)
	keyStyle := keyStyleAt(form.Fields[settingsFieldKeyStyle].Value)
	typeToSearch := typeToSearchAt(form.Fields[settingsFieldTypeToSearch].Value)
	aiBaseURL := strings.TrimSpace(form.Fields[settingsFieldAIBaseURL].Input.Value())
	aiModel := strings.TrimSpace(form.Fields[settingsFieldAIModel].Input.Value())
	aiKeyRef := strings.TrimSpace(form.Fields[settingsFieldAIKeyRef].Input.Value())
	aiAuditLog := aiAuditLogAt(form.Fields[settingsFieldAIAuditLog].Value)
	aiAutoApprove := aiAutoApproveAt(form.Fields[settingsFieldAIAutoApprove].Value)

	clone := m.cfg.Clone()
	clone.Settings.SSHBinary = sshBinary
	clone.Settings.TmuxBinary = tmuxBinary
	clone.Settings.SessionMode = sessionMode
	clone.Settings.KeyStyle = keyStyle
	clone.Settings.TypeToSearch = typeToSearch
	clone.Settings.AIBaseURL = aiBaseURL
	clone.Settings.AIModel = aiModel
	clone.Settings.AIKeyRef = aiKeyRef
	clone.Settings.AIAuditLog = aiAuditLog
	clone.Settings.AIAutoApproveReadOnly = aiAutoApprove
	if _, err := clone.Normalize(); err != nil {
		form.Err = err.Error()
		return m, nil
	}
	if err := clone.Validate(); err != nil {
		form.Err = err.Error()
		return m, nil
	}
	if err := clone.Save(m.cfgPath); err != nil {
		form.Err = err.Error()
		return m, nil
	}

	m.cfg = clone
	m.keys = KeyMapForStyle(clone.Settings.KeyStyle)
	m.builder = ssh.NewBuilder(clone.Settings.SSHBinary, m.cfgPath)
	m.sshErr = m.builder.Err
	m.sessions = session.Discover(clone.Settings.TmuxBinary, m.cfgPath, clone.Settings.SessionSocket)
	m.sessionMode = resolveSessionMode(clone.Settings.SessionMode, m.sessions)
	m.refreshAIStatus()
	m.form = nil
	m.mode = ModeBrowse
	m.notice = "Settings saved."
	m.errMsg = ""
	if m.sshErr != nil {
		m.errMsg = fmt.Sprintf("Settings saved, but %v", m.sshErr)
	}
	if sessionMode != config.SessionModeSingle && strings.TrimSpace(clone.Settings.TmuxBinary) != "" && m.sessions != nil && m.sessions.Err != nil && m.errMsg == "" {
		m.errMsg = fmt.Sprintf("Settings saved, but %v", m.sessions.Err)
	}
	return m, nil
}

func (m Model) saveServerForm() (tea.Model, tea.Cmd) {
	form := m.form
	server, err := form.serverValue()
	if err != nil {
		form.Err = err.Error()
		return m, nil
	}

	clone := m.cfg.Clone()
	if form.Editing {
		server.ID = form.TargetID
	} else {
		server.ID = clone.NewServerID(server.DisplayName)
	}
	var newPassword string
	if form.Auth.hasPassword() {
		newPassword = form.typedPassword()
		if strings.TrimSpace(server.PasswordRef) == "" {
			server.PasswordRef = "server/" + server.ID
		}
	}

	destPath := form.DestPath
	moved := !samePath(form.Path, destPath)
	if form.Editing {
		if !clone.MoveServer(form.Path, destPath, server) {
			form.Err = "Server or destination group no longer exists."
			return m, nil
		}
	} else if err := clone.AddServer(destPath, server); err != nil {
		form.Err = "Destination group no longer exists."
		return m, nil
	}
	if _, err := clone.Normalize(); err != nil {
		form.Err = err.Error()
		return m, nil
	}
	if err := clone.Validate(); err != nil {
		form.Err = err.Error()
		return m, nil
	}
	if err := clone.Save(m.cfgPath); err != nil {
		form.Err = err.Error()
		return m, nil
	}

	m.cfg = clone
	m.form = nil
	m.mode = ModeBrowse
	m.refreshTags()
	m.rebuildRows()
	m.selectServer(server.ID)
	switch {
	case moved && form.Editing:
		m.notice = fmt.Sprintf("Saved %s. Moved to %s.", server.DisplayName, m.groupPathLabel(destPath))
	case moved:
		m.notice = fmt.Sprintf("Saved server %s in %s.", server.DisplayName, m.groupPathLabel(destPath))
	default:
		m.notice = fmt.Sprintf("Saved server %s.", server.DisplayName)
	}
	m.errMsg = ""

	if form.Auth.hasPassword() && newPassword != "" {
		if m.store == nil {
			m.errMsg = "Server saved, but the password store is unavailable."
		} else if err := m.store.Set(server.PasswordRef, newPassword); err != nil {
			m.errMsg = fmt.Sprintf("Server saved, but the password could not be stored: %v", err)
		}
	}

	if form.Auth.hasCredential() && m.store != nil {
		resolved, err := m.cfg.ResolveAuth(server)
		ref := resolved.PasswordRef
		if err == nil && ref != "" {
			if _, getErr := m.store.Get(ref); getErr != nil {
				if errors.Is(getErr, credentials.ErrNotFound) {
					m.secretReturn = ModeBrowse
					m.mode = ModeSecret
					m.secret = newCredentialSecretPrompt(ref, server.CredentialID)
					m.notice = fmt.Sprintf("Set the password for credential %s.", m.cfg.CredentialName(server.CredentialID))
					return m, m.secret.focusCmd()
				}
				m.errMsg = fmt.Sprintf("Server saved, but password store is unavailable: %v", getErr)
			}
		}
	}
	return m, m.probeOneCmd(server.ID, true)
}

func (m Model) saveGroupForm() (tea.Model, tea.Cmd) {
	form := m.form
	name, tags, err := form.groupValue()
	if err != nil {
		form.Err = err.Error()
		return m, nil
	}
	clone := m.cfg.Clone()
	groupID := form.TargetID
	if form.Editing {
		group := config.Group{Name: name, Tags: tags}
		if !clone.UpdateGroup(form.Path, group) {
			form.Err = "Group no longer exists."
			return m, nil
		}
	} else {
		groupID = clone.NewGroupID(name)
		g := config.Group{ID: groupID, Name: name, Tags: tags}
		if err := clone.AddGroup(form.Path, g); err != nil {
			form.Err = "Target group no longer exists."
			return m, nil
		}
	}
	if _, err := clone.Normalize(); err != nil {
		form.Err = err.Error()
		return m, nil
	}
	if err := clone.Validate(); err != nil {
		form.Err = err.Error()
		return m, nil
	}
	if err := clone.Save(m.cfgPath); err != nil {
		form.Err = err.Error()
		return m, nil
	}

	m.cfg = clone
	m.form = nil
	m.mode = ModeBrowse
	m.refreshTags()
	m.rebuildRows()
	m.selectGroup(groupID)
	m.notice = fmt.Sprintf("Saved group %s.", name)
	m.errMsg = ""
	return m, nil
}

// --- saved credentials -----------------------------------------------------

func (m Model) openCredentials() (tea.Model, tea.Cmd) {
	m.clampCredentialCursor()
	m.mode = ModeCredentials
	m.errMsg = ""
	m.notice = ""
	return m, nil
}

func (m *Model) clampCredentialCursor() {
	if len(m.cfg.Credentials) == 0 {
		m.credentialCursor = 0
		return
	}
	if m.credentialCursor >= len(m.cfg.Credentials) {
		m.credentialCursor = len(m.cfg.Credentials) - 1
	}
	if m.credentialCursor < 0 {
		m.credentialCursor = 0
	}
}

func (m Model) selectedCredential() (config.Credential, bool) {
	if m.credentialCursor < 0 || m.credentialCursor >= len(m.cfg.Credentials) {
		return config.Credential{}, false
	}
	return m.cfg.Credentials[m.credentialCursor], true
}

func (m Model) updateCredentials(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Cancel), key.Matches(msg, m.keys.Quit):
		m.mode = ModeBrowse
		m.errMsg = ""
		return m, nil
	case key.Matches(msg, m.keys.Up):
		if m.credentialCursor > 0 {
			m.credentialCursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.credentialCursor < len(m.cfg.Credentials)-1 {
			m.credentialCursor++
		}
	case key.Matches(msg, m.keys.AddServer):
		return m.openNewCredentialForm(ModeCredentials)
	case key.Matches(msg, m.keys.Edit), msg.String() == "enter":
		return m.openEditCredentialForm()
	case key.Matches(msg, m.keys.Delete):
		return m.deleteSelectedCredential()
	case key.Matches(msg, m.keys.Password):
		return m.rotateSelectedCredential()
	}
	return m, nil
}

func (m Model) openNewCredentialForm(returnMode Mode) (tea.Model, tea.Cmd) {
	m.credentialForm = newCredentialForm(nil, m.w())
	m.credentialReturn = returnMode
	m.mode = ModeCredentialForm
	m.errMsg = ""
	return m, m.credentialForm.focusCmd(0)
}

func (m Model) openEditCredentialForm() (tea.Model, tea.Cmd) {
	cred, ok := m.selectedCredential()
	if !ok {
		m.errMsg = "Select a credential to edit."
		return m, nil
	}
	m.credentialForm = newCredentialForm(&cred, m.w())
	m.credentialReturn = ModeCredentials
	m.mode = ModeCredentialForm
	m.errMsg = ""
	return m, m.credentialForm.focusCmd(0)
}

func (m Model) updateCredentialForm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.credentialForm == nil {
		m.mode = m.credentialReturn
		return m, nil
	}
	switch {
	case key.Matches(msg, m.keys.Cancel):
		m.credentialForm = nil
		m.mode = m.credentialReturn
		return m, nil
	case key.Matches(msg, m.keys.Save):
		return m.saveCredentialForm()
	case key.Matches(msg, m.keys.PrevField):
		return m, m.credentialForm.prev()
	case key.Matches(msg, m.keys.NextField):
		if m.credentialForm.Focus == len(m.credentialForm.Fields)-1 {
			return m.saveCredentialForm()
		}
		return m, m.credentialForm.next()
	}
	if m.credentialForm.Fields[m.credentialForm.Focus].Kind != fieldText {
		return m, nil
	}
	var cmd tea.Cmd
	m.credentialForm.Fields[m.credentialForm.Focus].Input, cmd =
		m.credentialForm.Fields[m.credentialForm.Focus].Input.Update(msg)
	return m, cmd
}

func (m Model) saveCredentialForm() (tea.Model, tea.Cmd) {
	form := m.credentialForm
	if form == nil {
		return m, nil
	}
	cred, err := form.credentialValue()
	if err != nil {
		form.Err = err.Error()
		return m, nil
	}

	clone := m.cfg.Clone()
	created := !form.Editing
	if form.Editing {
		if !clone.UpdateCredential(cred) {
			form.Err = "Credential no longer exists."
			return m, nil
		}
	} else {
		cred = clone.AddCredential(cred)
	}
	if _, err := clone.Normalize(); err != nil {
		form.Err = err.Error()
		return m, nil
	}
	if err := clone.Validate(); err != nil {
		form.Err = err.Error()
		return m, nil
	}
	if err := clone.Save(m.cfgPath); err != nil {
		form.Err = err.Error()
		return m, nil
	}

	m.cfg = clone
	m.credentialForm = nil
	m.errMsg = ""
	ret := m.credentialReturn

	if ret == ModeServerForm && m.form != nil {
		m.form.setCredential(cred.ID, cred.Name, cred.Username)
	}

	if created {
		m.secret = newCredentialSecretPrompt(cred.PasswordRef, cred.ID)
		m.secretReturn = ret
		m.mode = ModeSecret
		m.notice = fmt.Sprintf("Saved credential %s. Set its password.", cred.Name)
		return m, m.secret.focusCmd()
	}

	m.mode = ret
	m.notice = fmt.Sprintf("Saved credential %s.", cred.Name)
	if ret == ModeServerForm && m.form != nil {
		return m, m.form.focusCmd(serverFieldCredential)
	}
	m.clampCredentialCursor()
	return m, nil
}

func (m Model) deleteSelectedCredential() (tea.Model, tea.Cmd) {
	cred, ok := m.selectedCredential()
	if !ok {
		return m, nil
	}
	if n := m.cfg.CountServersUsingCredential(cred.ID); n > 0 {
		m.errMsg = fmt.Sprintf(
			"Credential %q is used by %s; reassign or delete those servers first.",
			cred.Name, plural(n, "server"),
		)
		return m, nil
	}
	clone := m.cfg.Clone()
	if !clone.RemoveCredential(cred.ID) {
		m.errMsg = "Credential no longer exists."
		return m, nil
	}
	if err := clone.Save(m.cfgPath); err != nil {
		m.errMsg = fmt.Sprintf("Could not save config: %v", err)
		return m, nil
	}
	if m.store != nil && cred.PasswordRef != "" {
		_ = m.store.Delete(cred.PasswordRef)
	}
	m.cfg = clone
	m.clampCredentialCursor()
	m.notice = fmt.Sprintf("Deleted credential %s.", cred.Name)
	m.errMsg = ""
	return m, nil
}

func (m Model) rotateSelectedCredential() (tea.Model, tea.Cmd) {
	cred, ok := m.selectedCredential()
	if !ok {
		return m, nil
	}
	m.secret = newCredentialSecretPrompt(cred.PasswordRef, cred.ID)
	m.secretReturn = ModeCredentials
	m.mode = ModeSecret
	m.errMsg = ""
	return m, m.secret.focusCmd()
}

func (m Model) openCredentialPicker() (tea.Model, tea.Cmd) {
	if m.form == nil || m.form.Kind != formServer {
		return m, nil
	}
	m.credentialChoices = append([]config.Credential(nil), m.cfg.Credentials...)
	m.credentialCursor = 0
	for i, cred := range m.credentialChoices {
		if cred.ID == m.form.CredentialID {
			m.credentialCursor = i
			break
		}
	}
	m.mode = ModeCredentialPicker
	m.errMsg = ""
	return m, nil
}

func (m Model) updateCredentialPicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Cancel):
		m.mode = ModeServerForm
		if m.form != nil {
			return m, m.form.focusCmd(serverFieldCredential)
		}
		return m, nil
	case key.Matches(msg, m.keys.New), key.Matches(msg, m.keys.AddServer):
		return m.openNewCredentialForm(ModeServerForm)
	case key.Matches(msg, m.keys.Up):
		if m.credentialCursor > 0 {
			m.credentialCursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.credentialCursor < len(m.credentialChoices)-1 {
			m.credentialCursor++
		}
	case key.Matches(msg, m.keys.Open):
		return m.chooseCredential()
	}
	return m, nil
}

func (m Model) chooseCredential() (tea.Model, tea.Cmd) {
	if len(m.credentialChoices) == 0 {
		return m.openNewCredentialForm(ModeServerForm)
	}
	if m.credentialCursor >= len(m.credentialChoices) {
		m.credentialCursor = len(m.credentialChoices) - 1
	}
	cred := m.credentialChoices[m.credentialCursor]
	if m.form != nil {
		m.form.setCredential(cred.ID, cred.Name, cred.Username)
	}
	m.mode = ModeServerForm
	if m.form != nil {
		return m, m.form.focusCmd(serverFieldCredential)
	}
	return m, nil
}

func (m Model) openDeleteConfirm() (tea.Model, tea.Cmd) {
	row, ok := m.selectedRow()
	if !ok {
		return m, nil
	}
	switch row.Kind {
	case RowServer:
		ref, ok := m.cfg.FindServerByID(row.ServerID)
		if !ok {
			return m, nil
		}
		m.confirm = &Confirm{
			Title: fmt.Sprintf("Delete server %q?", ref.Server.DisplayName),
			Body: fmt.Sprintf(
				"%s\n\nThis cannot be undone.",
				ref.Server.Target(),
			),
			Path: ref.Path,
			ID:   ref.Server.ID,
		}
	case RowLocal:
		m.errMsg = "Local shell is built in and cannot be deleted."
		return m, nil
	case RowGroup:
		group := m.cfg.GroupAt(row.GroupPath)
		if group == nil {
			return m, nil
		}
		servers, groups := config.CountDescendants(*group)
		body := "This cannot be undone."
		if servers > 0 || groups > 0 {
			parts := make([]string, 0, 2)
			if servers > 0 {
				parts = append(parts, plural(servers, "server"))
			}
			if groups > 0 {
				parts = append(parts, plural(groups, "subgroup"))
			}
			body = strings.Join(parts, " and ") + " will be deleted with it.\n\nThis cannot be undone."
		}
		m.confirm = &Confirm{
			Title:   fmt.Sprintf("Delete group %q?", group.Name),
			Body:    body,
			Path:    append([]string(nil), row.GroupPath[:len(row.GroupPath)-1]...),
			ID:      group.ID,
			IsGroup: true,
		}
	default:
		return m, nil
	}
	m.confirmReturn = ModeBrowse
	m.confirmCursor = 0 // default to cancel
	m.mode = ModeConfirmDelete
	return m, nil
}

func (m Model) updateConfirm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.confirmCursor > 0 {
			m.confirmCursor--
		}
	case "down", "j":
		if m.confirmCursor < 1 {
			m.confirmCursor++
		}
	case "enter", "space":
		if m.confirmCursor == 0 {
			return m.cancelConfirm()
		}
		return m.applyConfirm()
	case "esc":
		return m.cancelConfirm()
	}
	return m, nil
}

func (m Model) updateConfirmDiscard(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.confirmCursor > 0 {
			m.confirmCursor--
		}
	case "down", "j":
		if m.confirmCursor < 2 {
			m.confirmCursor++
		}
	case "enter", "space":
		switch m.confirmCursor {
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
	case "ctrl+s":
		return m.saveFromDiscard()
	case "esc":
		m.mode = ModeServerForm
		return m, nil
	}
	return m, nil
}

func (m Model) saveFromDiscard() (tea.Model, tea.Cmd) {
	updated, cmd := m.saveForm()
	m = updated.(Model)
	if m.form != nil {
		m.mode = ModeServerForm
	}
	return m, cmd
}

func (m Model) cancelConfirm() (tea.Model, tea.Cmd) {
	m.confirm = nil
	m.mode = m.confirmReturn
	m.confirmReturn = ModeBrowse
	return m, nil
}

func (m Model) applyConfirm() (tea.Model, tea.Cmd) {
	if m.confirm == nil {
		m.mode = m.confirmReturn
		m.confirmReturn = ModeBrowse
		return m, nil
	}
	if m.confirm.Kind == confirmKillSession {
		return m.applyKillSession()
	}
	return m.applyDelete()
}

func (m Model) applyKillSession() (tea.Model, tea.Cmd) {
	confirmed := m.confirm
	m.confirm = nil
	m.confirmReturn = ModeBrowse
	m.mode = ModeSessions
	if confirmed == nil {
		return m, nil
	}
	if err := m.sessions.Kill(confirmed.SessionName); err != nil {
		m.errMsg = fmt.Sprintf("Could not kill session: %v", err)
		return m, nil
	}
	for i, info := range m.sessionList {
		if info.Name == confirmed.SessionName {
			m.sessionList = append(m.sessionList[:i], m.sessionList[i+1:]...)
			break
		}
	}
	m.clampSessionCursor()
	m.notice = fmt.Sprintf("Killed session %s.", confirmed.SessionLabel)
	m.errMsg = ""
	return m, m.refreshSessionsCmd()
}

func (m Model) applyDelete() (tea.Model, tea.Cmd) {
	if m.confirm == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	clone := m.cfg.Clone()
	ok := false
	if m.confirm.IsGroup {
		ok = clone.RemoveGroup(m.confirm.Path, m.confirm.ID)
	} else {
		ok = clone.RemoveServer(m.confirm.Path, m.confirm.ID)
	}
	if !ok {
		m.errMsg = "Item no longer exists."
		m.confirm = nil
		m.mode = ModeBrowse
		return m, nil
	}
	if err := clone.Save(m.cfgPath); err != nil {
		m.errMsg = fmt.Sprintf("Could not save config: %v", err)
		m.confirm = nil
		m.mode = ModeBrowse
		return m, nil
	}
	m.cfg = clone
	m.confirm = nil
	m.mode = ModeBrowse
	m.ensurePath()
	m.refreshTags()
	m.rebuildRows()
	m.notice = "Deleted."
	m.errMsg = ""
	return m, nil
}

func (m Model) startPasswordPrompt() (tea.Model, tea.Cmd) {
	if row, ok := m.selectedRow(); ok && row.Kind == RowLocal {
		m.errMsg = "Local shell has no password to set."
		return m, nil
	}
	ref, ok := m.selectedServer()
	if !ok {
		m.errMsg = "Select a server to set a password."
		return m, nil
	}
	server := ref.Server
	m.errMsg = ""
	m.secretReturn = ModeBrowse

	if strings.TrimSpace(server.CredentialID) != "" {
		cred, ok := m.cfg.CredentialByID(server.CredentialID)
		if !ok {
			m.errMsg = "Saved credential not found. Edit the server and choose one."
			return m, nil
		}
		if strings.TrimSpace(cred.PasswordRef) == "" {
			cred.PasswordRef = "credential/" + cred.ID
			clone := m.cfg.Clone()
			if !clone.UpdateCredential(cred) {
				m.errMsg = "Credential no longer exists."
				return m, nil
			}
			if err := clone.Save(m.cfgPath); err != nil {
				m.errMsg = fmt.Sprintf("Could not save config: %v", err)
				return m, nil
			}
			m.cfg = clone
		}
		m.secret = newCredentialSecretPrompt(cred.PasswordRef, cred.ID)
		m.mode = ModeSecret
		n := m.cfg.CountServersUsingCredential(cred.ID)
		m.notice = fmt.Sprintf("Rotating %s used by %s.", cred.Name, plural(n, "server"))
		return m, m.secret.focusCmd()
	}

	if strings.TrimSpace(server.PasswordRef) == "" {
		server.PasswordRef = "server/" + server.ID
		clone := m.cfg.Clone()
		if !clone.UpdateServer(ref.Path, server) {
			m.errMsg = "Server no longer exists."
			return m, nil
		}
		if err := clone.Save(m.cfgPath); err != nil {
			m.errMsg = fmt.Sprintf("Could not save config: %v", err)
			return m, nil
		}
		m.cfg = clone
	}
	m.secret = newSecretPrompt(server.PasswordRef, server.ID)
	m.mode = ModeSecret
	return m, m.secret.focusCmd()
}

func (m Model) updateSecret(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.secret == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	switch {
	case key.Matches(msg, m.keys.Cancel):
		serverID := ""
		if m.secret.Target == secretTargetServer {
			serverID = m.secret.TargetID
		}
		isAI := m.secret.Target == secretTargetAI
		m.secret = nil
		m.mode = m.secretReturn
		if isAI {
			m.notice = "AI API key was not saved."
		} else {
			m.notice = "Password was not saved."
		}
		if serverID != "" {
			return m, m.probeOneCmd(serverID, true)
		}
		if m.mode == ModeSettings && m.form != nil {
			return m, m.form.focusCmd(m.form.Focus)
		}
		return m, nil
	case key.Matches(msg, m.keys.PrevField):
		m.secret.Focus = 0
		return m, m.secret.focusCmd()
	case key.Matches(msg, m.keys.NextField):
		if m.secret.Focus == 0 {
			m.secret.Focus = 1
			return m, m.secret.focusCmd()
		}
		return m.saveSecret()
	case key.Matches(msg, m.keys.Save):
		return m.saveSecret()
	}
	var cmd tea.Cmd
	if m.secret.Focus == 0 {
		m.secret.First, cmd = m.secret.First.Update(msg)
	} else {
		m.secret.Second, cmd = m.secret.Second.Update(msg)
	}
	return m, cmd
}

func (m Model) saveSecret() (tea.Model, tea.Cmd) {
	isAI := m.secret.Target == secretTargetAI
	first := m.secret.First.Value()
	second := m.secret.Second.Value()
	if first == "" {
		if isAI {
			m.secret.Err = "API key cannot be empty."
		} else {
			m.secret.Err = "Password cannot be empty."
		}
		return m, nil
	}
	if first != second {
		if isAI {
			m.secret.Err = "API keys do not match."
		} else {
			m.secret.Err = "Passwords do not match."
		}
		return m, nil
	}
	if m.store == nil {
		m.secret.Err = "Credential store is unavailable."
		return m, nil
	}
	if err := m.store.Set(m.secret.Ref, first); err != nil {
		m.secret.Err = err.Error()
		return m, nil
	}
	target := m.secret.Target
	targetID := m.secret.TargetID
	ref := m.secret.Ref
	m.secret = nil
	m.mode = m.secretReturn
	if isAI {
		m.notice = fmt.Sprintf("AI API key saved securely in the OS keychain (%s).", ref)
		m.refreshAIStatus()
	} else {
		m.notice = "Password saved securely in the OS keychain."
	}
	m.errMsg = ""
	if target == secretTargetServer {
		return m, m.probeOneCmd(targetID, true)
	}
	if m.mode == ModeSettings && m.form != nil {
		return m, m.form.focusCmd(m.form.Focus)
	}
	m.clampCredentialCursor()
	return m, nil
}

func (m Model) updateHelp(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Cancel),
		msg.String() == "enter",
		key.Matches(msg, m.keys.Help),
		key.Matches(msg, m.keys.Quit):
		return m.closeHelp()
	case key.Matches(msg, m.keys.Up):
		m.helpOffset = max(0, m.helpOffset-1)
	case key.Matches(msg, m.keys.Down):
		m.helpOffset = min(m.helpMaxOffset(), m.helpOffset+1)
	case msg.String() == "pgup", msg.String() == "b":
		m.helpOffset = max(0, m.helpOffset-m.helpPageSize())
	case msg.String() == "pgdown", msg.String() == "f", msg.String() == " ":
		m.helpOffset = min(m.helpMaxOffset(), m.helpOffset+m.helpPageSize())
	case msg.String() == "home", msg.String() == "g":
		m.helpOffset = 0
	case msg.String() == "end", msg.String() == "G":
		m.helpOffset = m.helpMaxOffset()
	}
	return m, nil
}

func (m Model) reload() (tea.Model, tea.Cmd) {
	cfg, _, err := config.Load(m.cfgPath)
	if err != nil {
		m.errMsg = fmt.Sprintf("Reload failed: %v", err)
		return m, nil
	}
	m.cfg = cfg
	m.keys = KeyMapForStyle(cfg.Settings.KeyStyle)
	m.builder = ssh.NewBuilder(cfg.Settings.SSHBinary, m.cfgPath)
	m.sshErr = m.builder.Err
	m.sessions = session.Discover(cfg.Settings.TmuxBinary, m.cfgPath, cfg.Settings.SessionSocket)
	m.sessionMode = resolveSessionMode(cfg.Settings.SessionMode, m.sessions)
	m.refreshAIStatus()
	m.sessionList = nil
	m.sessionCursor = 0
	m.ensurePath()
	m.refreshTags()
	m.rebuildRows()
	m.notice = "Config reloaded."
	m.errMsg = ""
	return m, m.probeVisibleCmd(true)
}

func (m *Model) selectServer(id string) {
	for i, row := range m.rows {
		if row.Kind == RowServer && row.ServerID == id {
			m.cursor = i
			return
		}
	}
}

func (m *Model) selectGroup(id string) {
	for i, row := range m.rows {
		if row.Kind == RowGroup && row.GroupID == id {
			m.cursor = i
			return
		}
	}
}

func copyBoolMap(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func secretWidth(width int) int {
	if width <= 20 {
		return 20
	}
	w := width - 10
	if w > 50 {
		w = 50
	}
	return w
}

func hostFilterWidth(width int) int {
	if width <= 20 {
		return 20
	}
	w := width - 10
	if w > 60 {
		w = 60
	}
	return w
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
