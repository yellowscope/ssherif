package ui

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"ssherif/internal/agent"
	"ssherif/internal/config"
	"ssherif/internal/credentials"
	"ssherif/internal/hosts"
	"ssherif/internal/probe"
	"ssherif/internal/session"
	"ssherif/internal/ssh"
)

type Mode int

const (
	ModeBrowse Mode = iota
	ModeSearch
	ModeTagPicker
	ModeKeyPicker
	ModeHostPicker
	ModeGroupPicker
	ModeServerForm
	ModeGroupForm
	ModeConfirmDelete
	ModeConfirmKill
	ModeConfirmDiscard
	ModeSecret
	ModeHelp
	ModeSettings
	ModeSessions
	ModeSessionChoice
	ModeConfirmQuit
	ModeCredentials
	ModeCredentialForm
	ModeCredentialPicker
	ModeAI
	ModeKeys
)

type RowKind int

const (
	RowParent RowKind = iota
	RowGroup
	RowServer
	RowLocal
)

type Row struct {
	Kind       RowKind
	GroupID    string
	ServerID   string
	GroupPath  []string
	Label      string
	Breadcrumb string
}

type probeResultMsg struct {
	ServerID string
	Result   probe.Result
}

type sshFinishedMsg struct {
	ServerID    string
	DisplayName string
	Err         error
}

type sessionFinishedMsg struct {
	Name string
	Err  error
}

type sessionsMsg struct {
	Sessions []session.Info
	Err      error
}

type sessionChoice struct {
	ServerID    string
	DisplayName string
	Target      string
	Sessions    []session.Info
	Cmd         *exec.Cmd
}

type Options struct {
	Config     *config.Config
	ConfigPath string
	Created    bool
	Notice     string
	Store      credentials.Store
	Prober     *probe.Prober
	Builder    *ssh.Builder
	Sessions   *session.Manager

	AIClientFactory   func(cfg *config.Config, apiKey string) agent.Client
	AIExecutorFactory func(server config.Server) (agent.Executor, error)
}

type Model struct {
	cfg               *config.Config
	cfgPath           string
	store             credentials.Store
	prober            *probe.Prober
	builder           *ssh.Builder
	sshErr            error
	keys              KeyMap
	styles            Styles
	search            textinput.Model
	spinner           spinner.Model
	isDark            bool
	width             int
	height            int
	mode              Mode
	path              []string
	rows              []Row
	cursor            int
	query             string
	tags              []string
	tagCursor         int
	selected          map[string]bool
	tagBackup         map[string]bool
	keyChoices        []string
	keyCursor         int
	hostChoices       []hosts.Entry
	hostSelected      map[string]bool
	hostCursor        int
	hostHidden        int
	hostFilter        textinput.Model
	hostFiltering     bool
	groupChoices      []groupChoice
	groupCursor       int
	form              *Form
	credentialForm    *Form
	credentialReturn  Mode
	credentialCursor  int
	credentialChoices []config.Credential
	confirm           *Confirm
	confirmReturn     Mode
	confirmCursor     int
	secret            *SecretPrompt
	secretReturn      Mode
	probes            map[string]probe.Result
	probing           map[string]bool
	notice            string
	errMsg            string
	sessionMode       string
	sessions          *session.Manager
	sessionList       []session.Info
	sessionCursor     int
	sessionChoice     *sessionChoice
	choiceCursor      int
	quitCount         int
	quitCursor        int
	quitReturn        Mode
	helpOffset        int
	helpReturn        Mode
	keysOffset        int
	keysReturn        Mode

	ai                *aiState
	aiCounter         int
	aiReady           bool
	aiClientFactory   func(cfg *config.Config, apiKey string) agent.Client
	aiExecutorFactory func(server config.Server) (agent.Executor, error)
}

func New(opts Options) Model {
	search := textinput.New()
	search.Prompt = ""
	search.Placeholder = "Search servers or #tags…"
	search.CharLimit = 200

	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))

	m := Model{
		cfg:      opts.Config,
		cfgPath:  opts.ConfigPath,
		store:    opts.Store,
		prober:   opts.Prober,
		builder:  opts.Builder,
		sessions: opts.Sessions,
		search:   search,
		spinner:  sp,
		isDark:   true,
		mode:     ModeBrowse,
		selected: map[string]bool{},
		probes:   map[string]probe.Result{},
		probing:  map[string]bool{},

		aiClientFactory:   opts.AIClientFactory,
		aiExecutorFactory: opts.AIExecutorFactory,
	}
	if m.cfg == nil {
		m.cfg = config.New()
	}
	m.keys = KeyMapForStyle(m.cfg.Settings.KeyStyle)
	m.sessionMode = resolveSessionMode(m.cfg.Settings.SessionMode, m.sessions)
	if m.prober == nil {
		m.prober = probe.New(
			timeoutFromConfig(m.cfg),
			m.cfg.Settings.ProbeConcurrency,
		)
	}
	if m.builder != nil {
		m.sshErr = m.builder.Err
	}
	m.applyTheme(true)
	m.refreshTags()
	m.rebuildRows()
	m.refreshAIStatus()
	if notice := strings.TrimSpace(opts.Notice); notice != "" {
		m.notice = notice
	}
	if opts.Created {
		m.notice = fmt.Sprintf("Created a new config at %s", opts.ConfigPath)
	}
	return m
}

// applyTheme rebuilds every style from the terminal background. It is called
// on startup and again whenever tea.BackgroundColorMsg arrives.
func (m *Model) applyTheme(isDark bool) {
	m.isDark = isDark
	m.styles = DefaultStyles(isDark)
	m.spinner.Style = m.styles.StatusPending
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		textinput.Blink,
		m.spinner.Tick,
		m.probeVisibleCmd(false),
	}
	if m.sessionsManaged() {
		cmds = append(cmds, m.refreshSessionsCmd())
	}
	return tea.Batch(cmds...)
}

func resolveSessionMode(mode string, mgr *session.Manager) string {
	switch mode {
	case config.SessionModeSingle:
		return config.SessionModeSingle
	case config.SessionModeTmux:
		return config.SessionModeTmux
	default:
		if mgr != nil && mgr.Available() {
			return config.SessionModeTmux
		}
		return config.SessionModeSingle
	}
}

func timeoutFromConfig(cfg *config.Config) time.Duration {
	ms := cfg.Settings.ProbeTimeoutMS
	if ms <= 0 {
		ms = config.DefaultProbeTimeoutMS
	}
	return time.Duration(ms) * time.Millisecond
}
