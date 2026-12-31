package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"ssherif/internal/agent"
	"ssherif/internal/audit"
	"ssherif/internal/config"
	"ssherif/internal/llm"
	"ssherif/internal/remote"
	"ssherif/internal/session"
)

const (
	aiExplainCommandSummary   = "command-summary"
	aiExplainCommandTechnical = "command-technical"
	aiExplainAnswerTechnical  = "answer-technical"
)

var aiApprovalOptions = []string{"Approve", "Deny", "Edit", "Always", "Explain"}
var aiOfferOptions = []string{"Continue", "Stop"}
var aiCloseOptions = []string{"Close AI session and close", "Keep AI session running and close", "Stay in AI Assistant"}

type aiPhase int

const (
	aiPhaseIdle aiPhase = iota
	aiPhaseConnecting
	aiPhaseNeedsLogin
	aiPhaseLoginPrompt
	aiPhaseWaiting
	aiPhaseApproval
	aiPhaseEditing
	aiPhaseExplaining
	aiPhaseOffer
	aiPhaseTechnical
)

type aiResumeKind int

const (
	aiResumeNext aiResumeKind = iota
	aiResumeApprove
)

type aiPending struct {
	kind    aiResumeKind
	command string
}

// aiSessionPreparer is implemented by remote.TmuxExecutor. Tests can omit it
// to keep the overlay immediately ready.
type aiSessionPreparer interface {
	PrepareSession(ctx context.Context, expectLogin bool) (session.Info, bool, error)
}

type aiEntry struct {
	role            string
	text            string
	technical       string
	technicalLoaded bool
}

type aiState struct {
	id                         int
	serverID                   string
	serverName                 string
	target                     string
	sessionName                string
	returnMode                 Mode
	engine                     *agent.Engine
	preparer                   aiSessionPreparer
	transcript                 []aiEntry
	input                      textinput.Model
	editInput                  textinput.Model
	phase                      aiPhase
	approval                   *agent.Request
	approvalCursor             int
	explanation                string
	explanationLoading         bool
	explanationTechnical       string
	explanationTechnicalLoaded bool
	explanationTechnicalOpen   bool
	explainTarget              string
	offer                      *agent.Offer
	offerCursor                int
	answerTechnicalOpen        bool
	closeConfirm               bool
	closeCursor                int
	err                        string
	status                     string
	cancel                     context.CancelFunc
	seq                        int
	resume                     *aiPending
	autoAttachUsed             bool
}

type aiResultMsg struct {
	aiID  int
	seq   int
	event agent.Event
	err   error
}

type aiExplainMsg struct {
	aiID   int
	seq    int
	target string
	text   string
	err    error
}

type aiPreparedMsg struct {
	aiID       int
	seq        int
	info       session.Info
	needsLogin bool
	err        error
}

func (m Model) openAI() (tea.Model, tea.Cmd) {
	m.errMsg = ""
	m.notice = ""

	var serverID string
	local := false
	switch m.mode {
	case ModeSessions:
		if len(m.sessionList) == 0 {
			m.errMsg = "No live session selected for AI."
			return m, nil
		}
		if m.sessionCursor < 0 || m.sessionCursor >= len(m.sessionList) {
			m.errMsg = "No live session selected for AI."
			return m, nil
		}
		selected := m.sessionList[m.sessionCursor]
		serverID = selected.ServerID
		local = selected.IsLocal() || serverID == session.LocalServerID
		if local && strings.TrimSpace(serverID) == "" {
			serverID = session.LocalServerID
		}
		if strings.TrimSpace(serverID) == "" {
			m.errMsg = "This session has no saved server to target."
			return m, nil
		}
	default:
		row, ok := m.selectedRow()
		if !ok || (row.Kind != RowServer && row.Kind != RowLocal) {
			m.errMsg = "Select a server or Local shell to use AI."
			return m, nil
		}
		if row.Kind == RowLocal {
			serverID = session.LocalServerID
			local = true
		} else {
			serverID = row.ServerID
		}
	}

	if !m.sessionsEnabled() {
		msg := "AI requires tmux sessions. Install tmux or check settings.tmuxBinary."
		if m.sessions != nil && m.sessions.Err != nil {
			msg += " (" + m.sessions.Err.Error() + ")"
		}
		m.errMsg = msg
		return m, nil
	}

	if strings.TrimSpace(m.cfg.Settings.AIBaseURL) == "" || strings.TrimSpace(m.cfg.Settings.AIModel) == "" {
		m.errMsg = fmt.Sprintf("AI is not configured. Open Settings (%s), set AI base URL and model, then store a key with `ssherif secret set %s` or set SSHERIF_AI_API_KEY.",
			m.keys.Settings.Help().Key, config.DefaultAIKeyRef)
		return m, nil
	}
	var server config.Server
	expectLogin := false
	if local {
		server = config.Server{
			ID:          session.LocalServerID,
			DisplayName: session.LocalDisplayName,
			Host:        session.LocalTarget,
		}
	} else {
		ref, ok := m.cfg.FindServerByID(serverID)
		if !ok {
			m.errMsg = "Server no longer exists in the config."
			return m, nil
		}
		var err error
		server, err = m.cfg.ResolveAuth(ref.Server)
		if err != nil {
			m.errMsg = "Saved credential not found. Edit the server and choose one."
			return m, nil
		}
		passwordConfigured := strings.TrimSpace(server.PasswordRef) != ""
		server = m.withAvailablePassword(server)
		expectLogin = passwordConfigured && strings.TrimSpace(server.PasswordRef) == ""
	}

	keyRef := strings.TrimSpace(m.cfg.Settings.AIKeyRef)
	if keyRef == "" {
		keyRef = config.DefaultAIKeyRef
	}
	apiKey, err := m.resolveAIKey(keyRef)
	if err != nil {
		m.errMsg = err.Error()
		return m, nil
	}

	var client agent.Client
	if m.aiClientFactory != nil {
		client = m.aiClientFactory(m.cfg, apiKey)
	} else {
		client = llm.New(m.cfg.Settings.AIBaseURL, m.cfg.Settings.AIModel, apiKey)
	}
	var executor agent.Executor
	if m.aiExecutorFactory != nil {
		executor, err = m.aiExecutorFactory(server)
	} else if local {
		executor, err = remote.NewTmuxExecutor(m.sessions, remote.Options{
			ServerID: session.LocalServerID,
			Label:    session.LocalDisplayName,
			Target:   session.LocalTarget,
			NewCommand: func() (*exec.Cmd, error) {
				return session.LocalShellCommand(), nil
			},
			AuditLog: m.aiAuditLogger(),
		})
	} else {
		if m.builder == nil || m.sshErr != nil {
			m.errMsg = "SSH support is unavailable."
			if m.sshErr != nil {
				m.errMsg = fmt.Sprintf("SSH client unavailable: %v", m.sshErr)
			}
			return m, nil
		}
		executor, err = remote.NewTmuxExecutor(m.sessions, remote.Options{
			ServerID: server.ID,
			Label:    server.DisplayName,
			Target:   server.Target(),
			NewCommand: func() (*exec.Cmd, error) {
				return m.builder.Command(server, m.cfgPath)
			},
			AuditLog: m.aiAuditLogger(),
		})
	}
	if err != nil {
		m.errMsg = fmt.Sprintf("Could not prepare AI: %v", err)
		return m, nil
	}

	promptTarget := server.Target()
	if local {
		promptTarget = "local machine"
	}
	placeholder := "Ask about this server…"
	if local {
		placeholder = "Ask about the local machine…"
	}
	input := textinput.New()
	input.Prompt = "› "
	input.Placeholder = placeholder
	input.CharLimit = 2000
	input.SetWidth(aiInputWidth(m.w()))

	edit := textinput.New()
	edit.Prompt = ""
	edit.CharLimit = 4000
	edit.SetWidth(aiInputWidth(m.w()))

	engine := agent.New(agent.Options{
		Client:              client,
		Executor:            executor,
		SystemPrompt:        agent.DefaultSystemPrompt(server.DisplayName, promptTarget),
		AutoApproveReadOnly: m.cfg.Settings.AIAutoApproveReadOnly,
	})
	m.aiCounter++
	ai := &aiState{
		id:         m.aiCounter,
		serverID:   server.ID,
		serverName: server.DisplayName,
		target:     promptTarget,
		returnMode: m.mode,
		engine:     engine,
		input:      input,
		editInput:  edit,
		phase:      aiPhaseIdle,
	}
	if info, ok := m.sessions.FindAI(server.ID); ok {
		ai.sessionName = info.Name
	}
	if preparer, ok := executor.(aiSessionPreparer); ok {
		ai.preparer = preparer
		ai.phase = aiPhaseConnecting
		ai.status = "Preparing AI session…"
		m.ai = ai
		m.mode = ModeAI
		ai.input.Blur()
		return m, m.aiStartPrepare(ai, expectLogin)
	}

	focusCmd := ai.input.Focus()
	m.ai = ai
	m.mode = ModeAI
	return m, focusCmd
}

// aiAuditLogPath is the fixed audit log location next to config.json.
func (m Model) aiAuditLogPath() string {
	dir := filepath.Dir(m.cfgPath)
	if strings.TrimSpace(m.cfgPath) == "" {
		dir = "."
	}
	return filepath.Join(dir, "ai-audit.log")
}

// aiAuditLogger returns nil when AI audit logging is disabled.
func (m Model) aiAuditLogger() *audit.Logger {
	if !m.cfg.Settings.AIAuditLog {
		return nil
	}
	return audit.NewLogger(m.aiAuditLogPath())
}

// refreshAIStatus caches whether the experimental AI feature is fully set up
// so footers and help only advertise AI shortcuts when they will work.
func (m *Model) refreshAIStatus() {
	if m == nil || m.cfg == nil {
		return
	}
	ready := false
	defer func() { m.aiReady = ready }()
	if !m.sessionsEnabled() {
		return
	}
	if strings.TrimSpace(m.cfg.Settings.AIBaseURL) == "" || strings.TrimSpace(m.cfg.Settings.AIModel) == "" {
		return
	}
	ref := strings.TrimSpace(m.cfg.Settings.AIKeyRef)
	if ref == "" {
		ref = config.DefaultAIKeyRef
	}
	if _, err := m.resolveAIKey(ref); err != nil {
		return
	}
	ready = true
}

func (m Model) resolveAIKey(ref string) (string, error) {
	if m.store != nil {
		if secret, err := m.store.Get(ref); err == nil && strings.TrimSpace(secret) != "" {
			return strings.TrimSpace(secret), nil
		}
	}
	for _, env := range []string{"SSHERIF_AI_API_KEY", "OPENAI_API_KEY"} {
		if value := strings.TrimSpace(os.Getenv(env)); value != "" {
			return value, nil
		}
	}
	return "", fmt.Errorf("AI API key not found: run `ssherif secret set %s` or set SSHERIF_AI_API_KEY", ref)
}

func (m Model) updateAI(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	if ai.closeConfirm {
		return m.updateAICloseConfirm(msg)
	}
	if ai.phase == aiPhaseLoginPrompt {
		return m.updateAILoginPrompt(msg)
	}
	if key.Matches(msg, m.keys.Watch) {
		if ai.phase == aiPhaseNeedsLogin {
			return m.openAILoginPrompt()
		}
		return m.watchAISession()
	}
	if key.Matches(msg, m.keys.AITechnical) {
		return m.toggleAITechnical()
	}
	switch ai.phase {
	case aiPhaseApproval:
		return m.updateAIApproval(msg)
	case aiPhaseEditing:
		return m.updateAIEditing(msg)
	case aiPhaseExplaining, aiPhaseTechnical:
		if msg.String() == "esc" {
			return m.cancelAIExplain()
		}
		return m, nil
	case aiPhaseOffer:
		return m.updateAIOffer(msg)
	case aiPhaseIdle:
		if msg.String() == "esc" {
			return m.requestCloseAI()
		}
		if msg.String() == "enter" {
			return m.submitAIPrompt()
		}
		var cmd tea.Cmd
		ai.input, cmd = ai.input.Update(msg)
		return m, cmd
	default: // connecting, needs login, or waiting
		if msg.String() == "esc" {
			return m.requestCloseAI()
		}
		return m, nil
	}
}

func (m Model) updateAIApproval(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil || ai.approval == nil {
		return m.closeAI()
	}
	switch msg.String() {
	case "esc":
		return m.requestCloseAI()
	case "up", "k":
		if ai.approvalCursor > 0 {
			ai.approvalCursor--
		}
		return m, nil
	case "down", "j":
		if ai.approvalCursor < len(aiApprovalOptions)-1 {
			ai.approvalCursor++
		}
		return m, nil
	case "enter", " ":
		return m.chooseAIApproval()
	}
	return m, nil
}

func (m Model) updateAIOffer(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil || ai.offer == nil {
		return m.closeAI()
	}
	switch msg.String() {
	case "esc":
		return m.requestCloseAI()
	case "up", "k":
		if ai.offerCursor > 0 {
			ai.offerCursor--
		}
		return m, nil
	case "down", "j":
		if ai.offerCursor < len(aiOfferOptions)-1 {
			ai.offerCursor++
		}
		return m, nil
	case "enter", " ":
		accept := ai.offerCursor == 0
		ai.offer = nil
		ai.phase = aiPhaseWaiting
		ai.err = ""
		if accept {
			ai.status = "Continuing…"
		} else {
			ai.status = "Summarizing…"
		}
		var resume *aiPending
		if accept {
			resume = &aiPending{kind: aiResumeNext}
		}
		cmd := m.aiStartNext(ai, resume, func(ctx context.Context) (agent.Event, error) {
			return ai.engine.RespondOffer(ctx, accept)
		})
		return m, cmd
	}
	return m, nil
}

func (m Model) openAILoginPrompt() (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m, nil
	}
	ai.phase = aiPhaseLoginPrompt
	ai.autoAttachUsed = true
	ai.status = ""
	ai.err = ""
	ai.input.Blur()
	return m, nil
}

func (m Model) updateAILoginPrompt(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m.closeAI()
	}
	switch {
	case key.Matches(msg, m.keys.Cancel):
		ai.phase = aiPhaseNeedsLogin
		ai.err = ""
		return m, nil
	case msg.String() == "enter", msg.String() == " ", key.Matches(msg, m.keys.Watch):
		name, ok := m.liveAISessionName(ai)
		if !ok {
			ai.phase = aiPhaseNeedsLogin
			ai.err = "AI session is not ready yet; press Ctrl+O to connect when it starts."
			return m, nil
		}
		ai.phase = aiPhaseNeedsLogin
		ai.err = ""
		return m.attachAIByName(name)
	}
	return m, nil
}

func (m Model) liveAISessionName(ai *aiState) (string, bool) {
	if ai == nil || m.sessions == nil {
		return "", false
	}
	if info, ok := m.sessions.FindAI(ai.serverID); ok {
		ai.sessionName = info.Name
		return info.Name, true
	}
	return "", false
}

func (m Model) requestCloseAI() (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m.closeAI()
	}
	if _, ok := m.liveAISessionName(ai); !ok {
		return m.closeAI()
	}
	ai.closeConfirm = true
	ai.closeCursor = 0
	ai.err = ""
	return m, nil
}

func (m Model) updateAICloseConfirm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m.closeAI()
	}
	switch msg.String() {
	case "esc":
		ai.closeConfirm = false
		ai.closeCursor = 0
		return m, nil
	case "up", "k":
		if ai.closeCursor > 0 {
			ai.closeCursor--
		}
		return m, nil
	case "down", "j":
		if ai.closeCursor < len(aiCloseOptions)-1 {
			ai.closeCursor++
		}
		return m, nil
	case "enter", " ":
		switch ai.closeCursor {
		case 0:
			name, ok := m.liveAISessionName(ai)
			if ok && m.sessions != nil {
				if err := m.sessions.Kill(name); err != nil {
					ai.closeConfirm = false
					ai.closeCursor = 0
					ai.err = fmt.Sprintf("Could not close AI session: %v", err)
					return m, nil
				}
			}
			ai.closeConfirm = false
			return m.closeAI()
		case 1:
			ai.closeConfirm = false
			return m.closeAI()
		default:
			ai.closeConfirm = false
			ai.closeCursor = 0
			return m, nil
		}
	}
	return m, nil
}

func (m Model) updateAIEditing(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	switch msg.String() {
	case "esc":
		ai.phase = aiPhaseApproval
		ai.editInput.Blur()
		return m, nil
	case "enter":
		command := strings.TrimSpace(ai.editInput.Value())
		if command == "" {
			ai.err = "Command is empty."
			return m, nil
		}
		ai.err = ""
		ai.editInput.Blur()
		return m.approveAICurrent(command)
	}
	var cmd tea.Cmd
	ai.editInput, cmd = ai.editInput.Update(msg)
	return m, cmd
}

func (m Model) chooseAIApproval() (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil || ai.approval == nil {
		return m.closeAI()
	}
	switch ai.approvalCursor {
	case 0:
		return m.approveAICurrent("")
	case 1:
		clearAIExplanation(ai)
		ai.approval = nil
		ai.phase = aiPhaseWaiting
		ai.status = "Waiting for model…"
		ai.transcript = append(ai.transcript, aiEntry{role: "note", text: "Denied command."})
		resume := &aiPending{kind: aiResumeNext}
		cmd := m.aiStartNext(ai, resume, func(ctx context.Context) (agent.Event, error) {
			return ai.engine.Deny(ctx, "user denied the command")
		})
		return m, cmd
	case 2:
		clearAIExplanation(ai)
		ai.phase = aiPhaseEditing
		ai.editInput.SetValue(ai.approval.Command)
		ai.editInput.CursorEnd()
		ai.editInput.SetWidth(aiInputWidth(m.w()))
		cmd := ai.editInput.Focus()
		return m, cmd
	case 3: // Always
		ai.engine.SetAutoApproveReadOnly(true)
		m.cfg.Settings.AIAutoApproveReadOnly = true
		if err := m.cfg.Save(m.cfgPath); err != nil {
			ai.err = fmt.Sprintf("Could not save AI setting: %v", err)
		}
		return m.approveAICurrent("")
	default: // Explain (regenerate/retry)
		clearAIExplanation(ai)
		return m.startAIExplain(aiExplainCommandSummary)
	}
}

func (m Model) approveAICurrent(edited string) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil || ai.approval == nil {
		return m.closeAI()
	}
	command := edited
	if strings.TrimSpace(command) == "" {
		command = ai.approval.Command
	}
	ai.approval = nil
	clearAIExplanation(ai)
	ai.phase = aiPhaseWaiting
	ai.status = "Running command…"
	ai.err = ""
	ai.transcript = append(ai.transcript, aiEntry{role: "tool", text: "$ " + command})
	resume := &aiPending{kind: aiResumeApprove, command: command}
	cmd := m.aiStartNext(ai, resume, func(ctx context.Context) (agent.Event, error) {
		return ai.engine.Approve(ctx, command)
	})
	return m, cmd
}

func (m Model) submitAIPrompt() (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	prompt := strings.TrimSpace(ai.input.Value())
	if prompt == "" {
		return m, nil
	}
	if err := ai.engine.Begin(prompt); err != nil {
		ai.err = err.Error()
		return m, nil
	}
	ai.err = ""
	ai.transcript = append(ai.transcript, aiEntry{role: "you", text: prompt})
	ai.input.SetValue("")
	ai.input.Blur()
	ai.answerTechnicalOpen = false
	ai.phase = aiPhaseWaiting
	ai.status = "Thinking…"
	resume := &aiPending{kind: aiResumeNext}
	cmd := m.aiStartNext(ai, resume, ai.engine.Next)
	return m, cmd
}

func (m Model) startAIExplain(target string) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m, nil
	}
	if target != aiExplainAnswerTechnical && ai.approval == nil {
		return m, nil
	}
	if ai.cancel != nil {
		ai.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	ai.cancel = cancel
	ai.explainTarget = target
	ai.err = ""
	switch target {
	case aiExplainCommandSummary, aiExplainCommandTechnical:
		// Keep the approval dialog interactive while the explanation loads.
		ai.phase = aiPhaseApproval
		ai.explanationLoading = true
		ai.status = ""
	default:
		ai.explanationLoading = false
		ai.phase = aiPhaseTechnical
		ai.status = "Asking AI for technical breakdown…"
		ai.input.Blur()
	}
	ai.seq++
	id, seq := ai.id, ai.seq
	engine := ai.engine
	var req agent.Request
	if ai.approval != nil {
		req = *ai.approval
	}
	return m, func() tea.Msg {
		var text string
		var err error
		switch target {
		case aiExplainCommandSummary:
			text, err = engine.ExplainCommand(ctx, &req, false)
		case aiExplainCommandTechnical:
			text, err = engine.ExplainCommand(ctx, &req, true)
		default:
			text, err = engine.ExplainAnswerTechnical(ctx)
		}
		return aiExplainMsg{aiID: id, seq: seq, target: target, text: text, err: err}
	}
}

func stopAIApprovalExplain(ai *aiState) {
	if ai == nil {
		return
	}
	if ai.cancel != nil {
		ai.cancel()
		ai.cancel = nil
	}
	ai.seq++
	ai.explanationLoading = false
	ai.explainTarget = ""
	ai.status = ""
}

func clearAIExplanation(ai *aiState) {
	stopAIApprovalExplain(ai)
	ai.explanation = ""
	ai.explanationTechnical = ""
	ai.explanationTechnicalLoaded = false
	ai.explanationTechnicalOpen = false
	ai.err = ""
}

func (m Model) toggleAITechnical() (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m, nil
	}
	switch ai.phase {
	case aiPhaseApproval:
		if ai.explanationLoading || strings.TrimSpace(ai.explanation) == "" {
			return m, nil
		}
		if ai.explanationTechnicalOpen {
			ai.explanationTechnicalOpen = false
			return m, nil
		}
		if ai.explanationTechnicalLoaded {
			ai.explanationTechnicalOpen = true
			return m, nil
		}
		return m.startAIExplain(aiExplainCommandTechnical)
	case aiPhaseIdle:
		idx := latestAIEntryIndex(ai)
		if idx < 0 {
			return m, nil
		}
		if ai.answerTechnicalOpen {
			ai.answerTechnicalOpen = false
			return m, nil
		}
		if ai.transcript[idx].technicalLoaded {
			ai.answerTechnicalOpen = true
			return m, nil
		}
		return m.startAIExplain(aiExplainAnswerTechnical)
	}
	return m, nil
}

func (m Model) cancelAIExplain() (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m.closeAI()
	}
	if ai.cancel != nil {
		ai.cancel()
		ai.cancel = nil
	}
	ai.seq++
	ai.err = ""
	ai.explainTarget = ""
	ai.status = ""
	switch ai.phase {
	case aiPhaseTechnical:
		ai.phase = aiPhaseIdle
		return m, ai.input.Focus()
	default:
		ai.phase = aiPhaseApproval
		return m, nil
	}
}

func latestAIEntryIndex(ai *aiState) int {
	if ai == nil {
		return -1
	}
	for i := len(ai.transcript) - 1; i >= 0; i-- {
		if ai.transcript[i].role == "ai" {
			return i
		}
	}
	return -1
}

func (m Model) aiStartNext(ai *aiState, resume *aiPending, fn func(context.Context) (agent.Event, error)) tea.Cmd {
	if ai.cancel != nil {
		ai.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	ai.cancel = cancel
	ai.resume = resume
	ai.seq++
	id, seq := ai.id, ai.seq
	return func() tea.Msg {
		ev, err := fn(ctx)
		return aiResultMsg{aiID: id, seq: seq, event: ev, err: err}
	}
}

func (m Model) aiStartPrepare(ai *aiState, expectLogin bool) tea.Cmd {
	if ai.cancel != nil {
		ai.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	ai.cancel = cancel
	ai.seq++
	id, seq := ai.id, ai.seq
	preparer := ai.preparer
	return func() tea.Msg {
		info, needsLogin, err := preparer.PrepareSession(ctx, expectLogin)
		return aiPreparedMsg{aiID: id, seq: seq, info: info, needsLogin: needsLogin, err: err}
	}
}

func (m Model) applyAIResult(msg aiResultMsg) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil || ai.id != msg.aiID || ai.seq != msg.seq {
		return m, nil
	}
	ai.cancel = nil
	if msg.err != nil {
		if errors.Is(msg.err, context.Canceled) {
			return m, nil
		}
		if errors.Is(msg.err, session.ErrLoginRequired) {
			ai.phase = aiPhaseLoginPrompt
			ai.status = ""
			ai.err = ""
			ai.approval = nil
			ai.autoAttachUsed = true
			ai.input.Blur()
			return m, nil
		}
		ai.resume = nil
		ai.phase = aiPhaseIdle
		ai.status = ""
		ai.approval = nil
		ai.err = msg.err.Error()
		return m, ai.input.Focus()
	}
	switch msg.event.Kind {
	case agent.EventFinal:
		ai.resume = nil
		text := strings.TrimSpace(msg.event.Text)
		if text == "" {
			text = "(empty response)"
		}
		ai.transcript = append(ai.transcript, aiEntry{role: "ai", text: text})
		ai.phase = aiPhaseIdle
		ai.status = ""
		ai.approval = nil
		ai.offer = nil
		clearAIExplanation(ai)
		ai.answerTechnicalOpen = false
		ai.err = ""
		return m, ai.input.Focus()
	case agent.EventApproval:
		ai.resume = nil
		if msg.event.Request == nil {
			ai.phase = aiPhaseIdle
			ai.err = "AI requested approval without a command."
			return m, ai.input.Focus()
		}
		ai.phase = aiPhaseApproval
		ai.approval = msg.event.Request
		ai.approvalCursor = 0
		clearAIExplanation(ai)
		ai.offer = nil
		ai.status = ""
		ai.input.Blur()
		return m.startAIExplain(aiExplainCommandSummary)
	case agent.EventOffer:
		ai.resume = nil
		if msg.event.Offer == nil {
			ai.phase = aiPhaseIdle
			ai.err = "AI returned an empty offer."
			return m, ai.input.Focus()
		}
		ai.phase = aiPhaseOffer
		ai.offer = msg.event.Offer
		ai.offerCursor = 0
		ai.approval = nil
		clearAIExplanation(ai)
		ai.status = ""
		ai.err = ""
		ai.input.Blur()
		return m, nil
	}
	return m, nil
}

func (m Model) applyAIExplain(msg aiExplainMsg) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil || ai.id != msg.aiID || ai.seq != msg.seq {
		return m, nil
	}
	ai.cancel = nil
	ai.explainTarget = ""
	if msg.err != nil {
		if errors.Is(msg.err, context.Canceled) {
			return m, nil
		}
		ai.explanationLoading = false
		ai.status = ""
		if msg.target == aiExplainAnswerTechnical {
			ai.phase = aiPhaseIdle
			ai.err = "Could not get technical breakdown: " + msg.err.Error()
			return m, ai.input.Focus()
		}
		ai.phase = aiPhaseApproval
		if msg.target == aiExplainCommandTechnical {
			ai.err = "Could not get technical breakdown: " + msg.err.Error()
		} else {
			ai.err = "Could not explain command: " + msg.err.Error()
		}
		return m, nil
	}
	ai.explanationLoading = false
	ai.err = ""
	switch msg.target {
	case aiExplainCommandSummary:
		ai.phase = aiPhaseApproval
		ai.explanation = strings.TrimSpace(msg.text)
		ai.explanationTechnicalOpen = false
		return m, nil
	case aiExplainCommandTechnical:
		ai.phase = aiPhaseApproval
		ai.explanationTechnical = strings.TrimSpace(msg.text)
		ai.explanationTechnicalLoaded = true
		ai.explanationTechnicalOpen = true
		return m, nil
	default:
		ai.phase = aiPhaseIdle
		if idx := latestAIEntryIndex(ai); idx >= 0 {
			ai.transcript[idx].technical = strings.TrimSpace(msg.text)
			ai.transcript[idx].technicalLoaded = true
			ai.answerTechnicalOpen = true
		}
		return m, ai.input.Focus()
	}
}

func (m Model) applyAIPrepared(msg aiPreparedMsg) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil || ai.id != msg.aiID || ai.seq != msg.seq {
		return m, nil
	}
	ai.cancel = nil
	if msg.err != nil {
		if errors.Is(msg.err, context.Canceled) {
			return m, nil
		}
		ai.resume = nil
		ai.phase = aiPhaseIdle
		ai.status = ""
		ai.err = fmt.Sprintf("Could not prepare AI session: %v", msg.err)
		return m, ai.input.Focus()
	}
	if strings.TrimSpace(msg.info.Name) != "" {
		ai.sessionName = msg.info.Name
	}
	if msg.needsLogin {
		ai.phase = aiPhaseNeedsLogin
		ai.status = ""
		ai.err = ""
		if !ai.autoAttachUsed {
			ai.autoAttachUsed = true
			ai.phase = aiPhaseLoginPrompt
			ai.input.Blur()
		}
		return m, nil
	}
	ai.autoAttachUsed = false
	if ai.resume != nil {
		return m.retryAIPending()
	}
	ai.phase = aiPhaseIdle
	ai.status = ""
	ai.err = ""
	return m, ai.input.Focus()
}

func (m Model) retryAIPending() (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m, nil
	}
	resume := ai.resume
	if resume == nil {
		ai.phase = aiPhaseIdle
		ai.status = ""
		return m, ai.input.Focus()
	}
	ai.phase = aiPhaseWaiting
	ai.err = ""
	if resume.kind == aiResumeApprove {
		ai.status = "Running command…"
		command := resume.command
		cmd := m.aiStartNext(ai, resume, func(ctx context.Context) (agent.Event, error) {
			return ai.engine.Approve(ctx, command)
		})
		return m, cmd
	}
	ai.status = "Resuming…"
	cmd := m.aiStartNext(ai, resume, ai.engine.Next)
	return m, cmd
}

func (m Model) autoAttachAI() (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m, nil
	}
	name := strings.TrimSpace(ai.sessionName)
	if name == "" && m.sessions != nil {
		if info, ok := m.sessions.FindAI(ai.serverID); ok {
			name = info.Name
			ai.sessionName = name
		}
	}
	ai.autoAttachUsed = true
	if name == "" {
		ai.phase = aiPhaseNeedsLogin
		ai.err = "AI session needs login; press Ctrl+O to connect when it is ready."
		return m, nil
	}
	return m.attachAIByName(name)
}

func (m Model) attachAIByName(name string) (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m, nil
	}
	ai.err = ""
	updated, cmd := m.attachSession(name, "AI · "+ai.serverName)
	if cmd == nil {
		if u, ok := updated.(Model); ok && u.errMsg != "" {
			ai.err = u.errMsg
			u.errMsg = ""
			return u, nil
		}
	}
	return updated, cmd
}

func (m Model) aiResumeAfterAttachCmd() tea.Cmd {
	ai := m.ai
	if ai == nil || ai.preparer == nil {
		return nil
	}
	ai.phase = aiPhaseConnecting
	ai.status = "Checking AI session…"
	ai.err = ""
	return m.aiStartPrepare(ai, false)
}

func (m Model) closeAI() (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		m.mode = ModeBrowse
		return m, nil
	}
	if ai.cancel != nil {
		ai.cancel()
		ai.cancel = nil
	}
	ret := ai.returnMode
	if ret == ModeAI || ret == ModeConfirmQuit {
		ret = ModeBrowse
	}
	m.ai = nil
	m.mode = ret
	if ret == ModeSessions {
		return m, m.refreshSessionsCmd()
	}
	return m, nil
}

func (m Model) watchAISession() (tea.Model, tea.Cmd) {
	ai := m.ai
	if ai == nil {
		return m, nil
	}
	if m.sessions == nil {
		ai.err = "tmux is unavailable."
		return m, nil
	}
	name := strings.TrimSpace(ai.sessionName)
	if name == "" {
		info, ok := m.sessions.FindAI(ai.serverID)
		if !ok {
			ai.err = "AI session has not started yet. Wait for the connection or ask the assistant to run a command."
			return m, nil
		}
		name = info.Name
		ai.sessionName = name
	}
	return m.attachAIByName(name)
}

func (m *Model) resizeAI(width int) {
	if m.ai == nil {
		return
	}
	m.ai.input.SetWidth(aiInputWidth(width))
	m.ai.editInput.SetWidth(aiInputWidth(width))
}

func aiInputWidth(width int) int {
	if width <= 0 {
		width = 80
	}
	return max(12, min(76, width-16))
}

func aiInnerWidth(width int) int {
	if width <= 0 {
		width = 80
	}
	return max(24, min(84, width-16))
}

func (m Model) viewAI() string {
	ai := m.ai
	if ai == nil {
		return m.viewBrowse()
	}
	inner := aiInnerWidth(m.w())
	maxBody := max(3, m.h()-14)
	switch ai.phase {
	case aiPhaseApproval:
		if m.h() < 34 {
			maxBody = 0
		} else if strings.TrimSpace(ai.explanation) != "" || ai.explanationLoading {
			maxBody = max(1, m.h()-30)
		} else {
			maxBody = max(2, m.h()-20)
		}
	case aiPhaseEditing, aiPhaseOffer, aiPhaseTechnical, aiPhaseLoginPrompt:
		maxBody = max(2, m.h()-20)
	}
	if ai.closeConfirm {
		maxBody = max(1, m.h()-18)
	}
	lines := m.aiDialogLines(ai, inner, maxBody)
	if m.w() < 60 || m.h() < 18 {
		footer := m.footer(m.aiHints(ai))
		return m.page("AI Assistant · "+ai.serverName, "", strings.Join(lines, "\n"), footer)
	}
	bgMode := ai.returnMode
	if bgMode == ModeAI || bgMode == ModeConfirmQuit {
		bgMode = ModeBrowse
	}
	bg := m.renderMode(bgMode)
	if bg == "" {
		bg = m.viewBrowse()
	}
	dialog := m.titledModalBox(strings.Join(lines, "\n"), "AI Assistant · "+ai.serverName)
	return m.overlay(bg, dialog)
}

// titledModalBox renders content in the standard modal frame and places a
// brand-style label in the top border, matching the main app frame's label.
func (m Model) titledModalBox(content, label string) string {
	box := m.styles.Modal.Render(content)
	if strings.TrimSpace(label) == "" {
		return box
	}
	lines := strings.Split(box, "\n")
	if len(lines) == 0 {
		return box
	}
	width := lipgloss.Width(lines[0])
	left := m.styles.ModalBorder.Render("╭─ ")
	right := m.styles.ModalBorder.Render("╮")
	maxLabel := width - lipgloss.Width(left) - 1 - lipgloss.Width(right) - 1
	if maxLabel < 1 {
		return box
	}
	label = ansi.Truncate(label, maxLabel, "…")
	styledLabel := m.styles.Brand.Render(label)
	used := lipgloss.Width(left) + lipgloss.Width(styledLabel) + 1 + lipgloss.Width(right)
	fill := width - used
	if fill < 1 {
		return box
	}
	lines[0] = left + styledLabel + m.styles.ModalBorder.Render(" "+strings.Repeat("─", fill)) + right
	return strings.Join(lines, "\n")
}

func (m Model) aiDialogLines(ai *aiState, inner, maxBody int) []string {
	keysKey := m.keys.Keys.Help().Key
	techKey := m.keys.AITechnical.Help().Key
	var lines []string

	transcript := m.aiTranscriptLines(ai, inner, maxBody)
	if len(transcript) == 0 && ai.phase != aiPhaseApproval && ai.phase != aiPhaseOffer && ai.phase != aiPhaseLoginPrompt && !ai.closeConfirm {
		transcript = []string{
			m.styles.Details.Render(m.truncate("Ask the assistant to inspect this server, for example:", inner)),
			m.styles.Body.Render(m.truncate(`  "help me free up disk space"`, inner)),
		}
	}
	lines = append(lines, transcript...)
	if ai.closeConfirm {
		lines = append(lines, m.aiCloseConfirmLines(ai, inner)...)
		return m.finishAIDialogLines(lines, inner)
	}

	switch ai.phase {
	case aiPhaseApproval:
		req := ai.approval
		if req != nil {
			compact := m.h() < 30
			lines = append(lines, "")
			if finding := strings.TrimSpace(req.Finding); finding != "" {
				maxFinding := 3
				if compact {
					maxFinding = 1
				}
				for _, part := range m.aiFormattedExplanationLines("Finding: "+finding, max(8, inner-2), maxFinding) {
					lines = append(lines, m.truncate(part, inner))
				}
				if !compact {
					lines = append(lines, "")
				}
			}
			label := "Approval required"
			if req.Destructive {
				label = "DANGER · destructive command"
			} else if !req.ReadOnly {
				label = "Approval required · command may change the server"
			}
			style := m.styles.StatusPending
			if req.Destructive {
				style = m.styles.Error
			}
			lines = append(lines, style.Render(m.truncate(label, inner)))
			if !compact && strings.TrimSpace(req.Reason) != "" {
				lines = append(lines, m.styles.Faint.Render(m.truncate(req.Reason, inner)))
			}
			for _, part := range wrapWords(req.Command, max(8, inner-2)) {
				lines = append(lines, m.styles.Body.Render(m.truncate("  "+part, inner)))
			}
			if ai.explanationLoading && ai.explainTarget == aiExplainCommandSummary {
				if !compact {
					lines = append(lines, "")
				}
				lines = append(lines, m.truncate(m.spinner.View()+" "+m.styles.Subtle.Render("Generating explanation…"), inner))
			} else if strings.TrimSpace(ai.explanation) != "" {
				if !compact {
					lines = append(lines, "")
				}
				if ai.explanationTechnicalOpen && ai.explanationTechnicalLoaded {
					lines = append(lines, m.truncate(m.styles.Accent.Render("Technical breakdown")+"  "+m.styles.Faint.Render(techKey+" summary"), inner))
					for _, part := range m.aiFormattedExplanationLines(ai.explanationTechnical, max(8, inner-2), 6) {
						lines = append(lines, m.truncate(part, inner))
					}
				} else {
					lines = append(lines, m.truncate(m.styles.Accent.Render("Explanation")+"  "+m.styles.Faint.Render(techKey+" technical"), inner))
					for _, part := range m.aiFormattedExplanationLines(ai.explanation, max(8, inner-2), 4) {
						lines = append(lines, m.truncate(part, inner))
					}
				}
			}
			if ai.explanationLoading && ai.explainTarget == aiExplainCommandTechnical {
				if !compact {
					lines = append(lines, "")
				}
				lines = append(lines, m.truncate(m.spinner.View()+" "+m.styles.Subtle.Render("Generating technical breakdown…"), inner))
			}
			if ai.err != "" {
				lines = append(lines, m.styles.FormError.Render(m.truncate(ai.err, inner)))
			}
			if !compact {
				lines = append(lines, "")
			}
			for i, opt := range aiApprovalOptions {
				selected := i == ai.approvalCursor
				style := m.styles.Details
				if selected {
					style = m.styles.Selected
				}
				prefix := "  "
				if selected {
					prefix = m.styles.Cursor.Render("›") + " "
				}
				lines = append(lines, m.truncate(prefix+style.Render(opt), inner))
			}
			hint := "↑↓/jk move   enter select   esc cancel"
			if ai.explanationLoading {
				hint += "   generating explanation…"
			} else if strings.TrimSpace(ai.explanation) != "" {
				if ai.explanationTechnicalOpen {
					hint += "   " + techKey + " summary"
				} else {
					hint += "   " + techKey + " technical"
				}
			}
			if compact {
				lines = append(lines, m.styles.Faint.Render(m.truncate(hint+"   "+keysKey+" keys", inner)))
			} else {
				lines = append(lines, "", m.styles.Faint.Render(m.truncate(hint+"   "+keysKey+" keys", inner)))
			}
		}
	case aiPhaseExplaining:
		lines = append(lines, "",
			m.truncate(m.spinner.View()+" "+m.styles.Subtle.Render(ai.status), inner),
			m.styles.Faint.Render(m.truncate("esc back to approval   "+keysKey+" keys", inner)))
	case aiPhaseOffer:
		if offer := ai.offer; offer != nil {
			lines = append(lines, "")
			if offer.StepLimit {
				lines = append(lines, m.styles.StatusPending.Render(m.truncate("Step limit reached", inner)))
			}
			fields := []struct{ label, text string }{
				{"Finding", offer.Finding},
				{"Proposed next step", offer.NextStep},
				{"Why", offer.Why},
			}
			for _, field := range fields {
				if strings.TrimSpace(field.text) == "" {
					continue
				}
				text := strings.ReplaceAll(strings.TrimSpace(field.text), "\n", " ")
				for _, part := range m.aiFormattedExplanationLines(field.label+": "+text, max(8, inner-2), 3) {
					lines = append(lines, m.truncate(part, inner))
				}
			}
			lines = append(lines, "")
			for i, opt := range aiOfferOptions {
				selected := i == ai.offerCursor
				style := m.styles.Details
				if selected {
					style = m.styles.Selected
				}
				prefix := "  "
				if selected {
					prefix = m.styles.Cursor.Render("›") + " "
				}
				lines = append(lines, m.truncate(prefix+style.Render(opt), inner))
			}
			lines = append(lines, "", m.styles.Faint.Render(m.truncate("↑↓/jk move   enter select   esc close   "+keysKey+" keys", inner)))
		}
	case aiPhaseTechnical:
		lines = append(lines, "",
			m.truncate(m.spinner.View()+" "+m.styles.Subtle.Render(ai.status), inner),
			m.styles.Faint.Render(m.truncate("esc cancel   "+keysKey+" keys", inner)))
	case aiPhaseEditing:
		lines = append(lines, "", m.styles.Section.Render("Edit command"))
		lines = append(lines, m.truncate(ai.editInput.View(), inner))
		if ai.err != "" {
			lines = append(lines, m.styles.FormError.Render(m.truncate(ai.err, inner)))
		}
		lines = append(lines, m.styles.Faint.Render(m.truncate("enter run edited command   esc back   "+keysKey+" keys", inner)))
	case aiPhaseConnecting:
		lines = append(lines, "",
			m.truncate(m.spinner.View()+" "+m.styles.Subtle.Render(ai.status), inner),
			m.styles.Faint.Render(m.truncate("esc cancel/close   "+keysKey+" keys", inner)))
	case aiPhaseNeedsLogin:
		lines = append(lines, "",
			m.styles.StatusPending.Render(m.truncate("AI session needs login.", inner)))
		if ai.resume != nil && ai.resume.kind == aiResumeApprove && strings.TrimSpace(ai.resume.command) != "" {
			lines = append(lines, m.styles.Details.Render(m.truncate("Pending: $ "+ai.resume.command, inner)))
		}
		if ai.err != "" {
			lines = append(lines, m.styles.FormError.Render(m.truncate(ai.err, inner)))
		}
		lines = append(lines, m.styles.Faint.Render(m.truncate("ctrl+o connect   esc close   "+keysKey+" keys", inner)))
	case aiPhaseLoginPrompt:
		lines = append(lines, "",
			m.styles.StatusPending.Render(m.truncate("AI session needs login", inner)),
			m.styles.Details.Render(m.truncate(ai.serverName+" needs you to sign in manually.", inner)),
			"")
		steps := []string{
			"1. Press Enter to connect to the AI tmux session.",
			"2. Enter your password or passphrase and wait for the shell prompt.",
			"3. Press Ctrl+] to return to the AI overlay.",
			"Your pending prompt or command will resume automatically.",
		}
		for _, step := range steps {
			for _, part := range wrapWords(step, max(8, inner-2)) {
				style := m.styles.Body
				if strings.HasPrefix(step, "Your pending") {
					style = m.styles.Faint
				}
				lines = append(lines, style.Render(m.truncate("  "+part, inner)))
			}
		}
		if ai.resume != nil && ai.resume.kind == aiResumeApprove && strings.TrimSpace(ai.resume.command) != "" {
			lines = append(lines, m.styles.Details.Render(m.truncate("Pending: $ "+ai.resume.command, inner)))
		}
		if ai.err != "" {
			lines = append(lines, m.styles.FormError.Render(m.truncate(ai.err, inner)))
		}
		lines = append(lines, "", m.styles.Faint.Render(m.truncate("enter connect   esc cancel/back   "+keysKey+" keys", inner)))
	case aiPhaseWaiting:
		lines = append(lines, "",
			m.truncate(m.spinner.View()+" "+m.styles.Subtle.Render(ai.status), inner),
			m.styles.Faint.Render(m.truncate("ctrl+o watch   esc cancel/close   "+keysKey+" keys", inner)))
	default:
		lines = append(lines, "", m.truncate(ai.input.View(), inner))
		if ai.err != "" {
			lines = append(lines, m.styles.FormError.Render(m.truncate(ai.err, inner)))
		}
		hint := "enter send   ctrl+o watch   esc close"
		if idx := latestAIEntryIndex(ai); idx >= 0 {
			if ai.answerTechnicalOpen && ai.transcript[idx].technicalLoaded {
				hint += "   " + techKey + " summary"
			} else if ai.transcript[idx].text != "" {
				hint += "   " + techKey + " technical"
			}
		}
		lines = append(lines, m.styles.Faint.Render(m.truncate(hint+"   "+keysKey+" keys", inner)))
	}
	return m.finishAIDialogLines(lines, inner)
}

func (m Model) finishAIDialogLines(lines []string, inner int) []string {
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		lines[i] = m.truncate(line, inner)
	}
	return lines
}

func (m Model) aiCloseConfirmLines(ai *aiState, inner int) []string {
	keysKey := m.keys.Keys.Help().Key
	lines := []string{
		"",
		m.styles.Section.Render(m.truncate("Close AI Assistant?", inner)),
		m.styles.Details.Render(m.truncate("Close the AI tmux session, or leave it running after closing?", inner)),
	}
	if ai.err != "" {
		lines = append(lines, m.styles.FormError.Render(m.truncate(ai.err, inner)))
	}
	lines = append(lines, "")
	for i, opt := range aiCloseOptions {
		selected := i == ai.closeCursor
		style := m.styles.Details
		if selected {
			style = m.styles.Selected
		}
		prefix := "  "
		if selected {
			prefix = m.styles.Cursor.Render("›") + " "
		}
		lines = append(lines, m.truncate(prefix+style.Render(opt), inner))
	}
	lines = append(lines, "", m.styles.Faint.Render(m.truncate("↑↓/jk move   enter select   esc stay   "+keysKey+" keys", inner)))
	return lines
}

func (m Model) aiTranscriptLines(ai *aiState, inner, maxBody int) []string {
	if maxBody <= 0 {
		return nil
	}
	w := max(8, inner-4)
	latestAI := latestAIEntryIndex(ai)
	var out []string
	for idx, entry := range ai.transcript {
		var prefix, styleName string
		switch entry.role {
		case "you":
			prefix = "You: "
			styleName = "you"
		case "ai":
			prefix = "AI: "
			styleName = "ai"
		case "tool":
			prefix = ""
			styleName = "tool"
		case "note":
			prefix = "· "
			styleName = "note"
		default:
			prefix = ""
			styleName = "note"
		}
		if idx == latestAI && ai.answerTechnicalOpen && entry.technicalLoaded {
			out = append(out, m.styles.Accent.Render("AI technical:"))
			for _, part := range m.aiFormattedExplanationLines(entry.technical, max(8, inner-4), 10) {
				out = append(out, m.truncate("  "+part, inner))
			}
			out = append(out, "")
			continue
		}
		text := entry.text
		label := strings.TrimSpace(prefix)
		rawLines := strings.Split(strings.TrimRight(text, "\r\n"), "\n")
		for i, raw := range rawLines {
			lead := ""
			if i == 0 {
				lead = prefix
			}
			wrapped := wrapWords(lead+raw, w)
			for j, part := range wrapped {
				line := part
				if i > 0 && j == 0 {
					line = "   " + line
				}
				if styleName == "you" && i == 0 && j == 0 && strings.HasPrefix(line, label) {
					line = m.styles.Accent.Render(label) + m.styles.Body.Render(line[len(label):])
				} else if styleName == "ai" && i == 0 && j == 0 && strings.HasPrefix(line, label) {
					line = m.styles.Accent.Render(label) + m.styles.Body.Render(line[len(label):])
				} else if styleName == "tool" {
					line = m.styles.Details.Render(line)
				} else if styleName == "note" {
					line = m.styles.Faint.Render(line)
				} else {
					line = m.styles.Body.Render(line)
				}
				out = append(out, m.truncate(line, inner))
			}
		}
		out = append(out, "")
	}
	if len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) > maxBody {
		hidden := len(out) - maxBody
		out = out[len(out)-maxBody:]
		out = append([]string{m.styles.Faint.Render(m.truncate(fmt.Sprintf("… %d earlier lines", hidden), inner))}, out...)
	}
	return out
}

func (m Model) aiHints(ai *aiState) []hint {
	if ai.closeConfirm {
		return []hint{{"↑↓/jk", "move"}, {"enter", "select"}, {"esc", "stay"}}
	}
	switch ai.phase {
	case aiPhaseApproval:
		hints := []hint{{"↑↓/jk", "move"}, {"enter", "select"}, {"esc", "cancel"}}
		if strings.TrimSpace(ai.explanation) != "" {
			if ai.explanationTechnicalOpen {
				hints = append(hints, hint{m.keys.AITechnical.Help().Key, "summary"})
			} else {
				hints = append(hints, hint{m.keys.AITechnical.Help().Key, "technical"})
			}
		}
		return hints
	case aiPhaseExplaining:
		return []hint{{"esc", "back to approval"}}
	case aiPhaseOffer:
		return []hint{{"↑↓/jk", "move"}, {"enter", "select"}, {"esc", "close"}}
	case aiPhaseTechnical:
		return []hint{{"esc", "cancel"}}
	case aiPhaseEditing:
		return []hint{{"enter", "run"}, {"esc", "back"}}
	case aiPhaseConnecting:
		return []hint{{"esc", "cancel"}}
	case aiPhaseNeedsLogin:
		return []hint{{"ctrl+o", "connect"}, {"esc", "close"}}
	case aiPhaseLoginPrompt:
		return []hint{{"enter", "connect"}, {"esc", "cancel"}}
	case aiPhaseWaiting:
		return []hint{{"ctrl+o", "watch"}, {"esc", "cancel"}}
	default:
		hints := []hint{{"enter", "send"}, {"ctrl+o", "watch"}}
		if idx := latestAIEntryIndex(ai); idx >= 0 {
			if ai.answerTechnicalOpen && ai.transcript[idx].technicalLoaded {
				hints = append(hints, hint{m.keys.AITechnical.Help().Key, "summary"})
			} else {
				hints = append(hints, hint{m.keys.AITechnical.Help().Key, "technical"})
			}
		}
		hints = append(hints, hint{"esc", "close"})
		return hints
	}
}

var aiExplanationLabels = map[string]bool{
	"what it does":       true,
	"why":                true,
	"risk":               true,
	"operation":          true,
	"targets":            true,
	"side effects":       true,
	"reversible":         true,
	"assumptions/risks":  true,
	"assumptions":        true,
	"risks":              true,
	"actions":            true,
	"evidence":           true,
	"details":            true,
	"caveats":            true,
	"finding":            true,
	"proposed next step": true,
}

func parseAILabelLine(line string) (label, value string, ok bool) {
	line = strings.TrimSpace(line)
	line = strings.TrimLeft(line, "-*• ")
	idx := strings.Index(line, ":")
	if idx <= 0 {
		return "", "", false
	}
	candidate := strings.TrimSpace(line[:idx])
	if !aiExplanationLabels[strings.ToLower(candidate)] {
		return "", "", false
	}
	return candidate + ":", strings.TrimSpace(line[idx+1:]), true
}

// aiFormattedExplanationLines cleans model formatting and renders recognized
// labels in a bold accent style with hanging indents for wrapped values.
func (m Model) aiFormattedExplanationLines(text string, width, maxLines int) []string {
	width = max(8, width)
	text = strings.ReplaceAll(text, "```", "")
	text = strings.ReplaceAll(text, "**", "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	rawLines := strings.Split(text, "\n")
	var out []string
	truncated := false
	for _, raw := range rawLines {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if label, value, ok := parseAILabelLine(raw); ok {
			labelStyle := m.styles.Accent
			if strings.HasPrefix(strings.ToLower(label), "risk") {
				low := strings.ToLower(value)
				switch {
				case strings.Contains(low, "destructive"), strings.Contains(low, "irreversible"), strings.Contains(low, "delete"):
					labelStyle = m.styles.Error
				case strings.Contains(low, "change"), strings.Contains(low, "modif"), strings.Contains(low, "write"), strings.Contains(low, "impact"):
					labelStyle = m.styles.StatusPending
				}
			}
			labelW := lipgloss.Width(label)
			if strings.TrimSpace(value) == "" {
				if maxLines > 0 && len(out) >= maxLines {
					truncated = true
					break
				}
				out = append(out, labelStyle.Render(label))
				continue
			}
			valueW := max(4, width-labelW-1)
			parts := wrapWords(value, valueW)
			if len(parts) == 0 {
				parts = []string{""}
			}
			first := labelStyle.Render(label) + " " + m.styles.Body.Render(parts[0])
			if maxLines > 0 && len(out) >= maxLines {
				truncated = true
				break
			}
			out = append(out, m.truncate(first, width))
			indent := strings.Repeat(" ", labelW+1)
			for _, part := range parts[1:] {
				if maxLines > 0 && len(out) >= maxLines {
					truncated = true
					break
				}
				out = append(out, m.truncate(indent+m.styles.Body.Render(part), width))
			}
			if truncated {
				break
			}
			continue
		}
		for _, part := range wrapWords(strings.TrimLeft(raw, "-*• "), width) {
			if maxLines > 0 && len(out) >= maxLines {
				truncated = true
				break
			}
			out = append(out, m.styles.Body.Render(part))
		}
		if truncated {
			break
		}
	}
	if truncated && len(out) > 0 {
		out[len(out)-1] = m.truncate(out[len(out)-1]+"…", width)
	}
	return out
}
