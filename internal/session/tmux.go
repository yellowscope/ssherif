// Package session keeps SSH connections alive in a dedicated tmux server so
// the TUI can detach from one connection and attach to another.
package session

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"ssherif/internal/binpath"
)

const (
	// DefaultSocket isolates SSHerif's sessions from the user's own tmux
	// server. All tmux commands for managed sessions use this socket.
	DefaultSocket = "ssherif"

	// DetachKey returns from a live session to the SSHerif TUI.
	DetachKey = "C-]"

	optionServerID = "@ssherif_server_id"
	optionLabel    = "@ssherif_label"
	optionTarget   = "@ssherif_target"
	optionKind     = "@ssherif_kind"

	KindUser  = "user"
	KindAI    = "ai"
	KindLocal = "local"

	// LocalServerID is the reserved identity for the built-in local shell
	// target. It cannot be generated from a config server slug.
	LocalServerID    = "@local"
	LocalDisplayName = "Local shell"
	LocalTarget      = "local"

	// The dedicated socket lets SSHerif label its own status line without
	// touching the user's tmux setup. The window title is set separately by
	// the TUI around the attach process. Each managed session runs a single
	// command, so the window list is dropped: it only added an index and a
	// command name that are not useful while attached.
	statusLeft   = " #[bold]SSHerif#[nobold] · tmux session "
	statusLeftAI = " #[bold]SSHerif AI#[nobold] · agent session "
	statusRight  = " Ctrl+] detach · Ctrl+D disconnect "
	statusFormat = "#[align=left]#{status-left}#[align=right]#{status-right}"

	// statusStyle keeps the status row distinct from the session content
	// while using only the terminal's default colours. Reverse video follows
	// any custom colour scheme instead of imposing SSHerif's palette.
	statusStyle = "bg=default,fg=default,reverse"
)

// ErrUnavailable reports that no tmux binary could be found.
var ErrUnavailable = errors.New("tmux not found in PATH")

// ErrLoginRequired reports that the remote side is waiting for interactive
// authentication (password, key passphrase, or host-key confirmation).
var ErrLoginRequired = errors.New("remote session needs interactive login")

// Info describes one live managed session.
type Info struct {
	Name     string
	ServerID string
	Label    string
	Target   string
	Kind     string
	Attached bool
	Created  time.Time
}

// IsAI reports whether this is an experimental AI-operated session.
func (i Info) IsAI() bool {
	return i.Kind == KindAI
}

// IsLocal reports whether this session targets the local machine rather than
// an SSH server.
func (i Info) IsLocal() bool {
	return i.Kind == KindLocal || i.ServerID == LocalServerID
}

// LocalShellPath returns the interactive shell used for local tmux sessions.
func LocalShellPath() string {
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		shell = "sh"
	}
	return shell
}

// LocalShellCommand builds the command used to open a local shell in tmux.
func LocalShellCommand() *exec.Cmd {
	cmd := exec.Command(LocalShellPath())
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	return cmd
}

// DisplayName is the human label shown in the UI, falling back to the tmux
// session name when metadata is missing.
func (i Info) DisplayName() string {
	if strings.TrimSpace(i.Label) != "" {
		return i.Label
	}
	return i.Name
}

// CreateOptions customizes how a managed session is created.
type CreateOptions struct {
	// Kind is KindUser (default) or KindAI.
	Kind string
	// NamePrefix overrides the default tmux name prefix ("ssherif-").
	NamePrefix string
	// Prefix is an alias for NamePrefix.
	Prefix string
}

// Manager owns the lifecycle of sessions on one tmux socket.
type Manager struct {
	Binary string
	Socket string
	Err    error
}

// Discover locates tmux and creates a manager for socket. An empty binary
// falls back to tmux in PATH; paths may use ~, $VAR, or be relative to the
// config file. An empty socket falls back to DefaultSocket.
func Discover(binary, cfgPath, socket string) *Manager {
	socket = sanitizeSocket(socket)
	if socket == "" {
		socket = DefaultSocket
	}
	resolved, err := binpath.Resolve(binary, filepath.Dir(cfgPath), "tmux")
	if err != nil {
		command := strings.TrimSpace(binary)
		if command == "" {
			command = "tmux"
		}
		err = fmt.Errorf("tmux client %q: %w", command, err)
	}
	return &Manager{Binary: resolved, Socket: socket, Err: err}
}

// NewManager builds a manager without touching the filesystem. It is used by
// tests and by callers that already validated the binary.
func NewManager(binary, socket string) *Manager {
	socket = sanitizeSocket(socket)
	if socket == "" {
		socket = DefaultSocket
	}
	m := &Manager{Binary: binary, Socket: socket}
	if binary == "" {
		m.Err = ErrUnavailable
	}
	return m
}

// Available reports whether tmux can be used.
func (m *Manager) Available() bool {
	return m != nil && m.Err == nil && m.Binary != ""
}

// List returns every live session on the managed socket.
func (m *Manager) List() ([]Info, error) {
	if !m.Available() {
		return nil, ErrUnavailable
	}
	format := strings.Join([]string{
		"#{session_name}",
		"#{?session_attached,1,0}",
		"#{" + optionServerID + "}",
		"#{" + optionLabel + "}",
		"#{" + optionTarget + "}",
		"#{session_created}",
		"#{" + optionKind + "}",
	}, "\t")
	out, err := m.run("list-sessions", "-F", format)
	if err != nil {
		if isNoServer(err, out) {
			return nil, nil
		}
		return nil, err
	}
	infos := parseList(out)
	// Newest first: the most recent session is the most likely attach target.
	sort.SliceStable(infos, func(i, j int) bool {
		return infos[i].Created.After(infos[j].Created)
	})
	return infos, nil
}

// ForServer returns live user sessions belonging to a server ID. AI sessions
// are intentionally excluded so the normal reconnect chooser never attaches
// to an agent shell by mistake.
func (m *Manager) ForServer(serverID string) []Info {
	all, err := m.List()
	if err != nil {
		return nil
	}
	var out []Info
	for _, info := range all {
		if info.ServerID == serverID && !info.IsAI() {
			out = append(out, info)
		}
	}
	return out
}

// AIForServer returns live AI sessions belonging to a server ID.
func (m *Manager) AIForServer(serverID string) []Info {
	all, err := m.List()
	if err != nil {
		return nil
	}
	var out []Info
	for _, info := range all {
		if info.ServerID == serverID && info.IsAI() {
			out = append(out, info)
		}
	}
	return out
}

// FindAI returns the newest live AI session for a server, if one exists.
func (m *Manager) FindAI(serverID string) (Info, bool) {
	infos := m.AIForServer(serverID)
	if len(infos) == 0 {
		return Info{}, false
	}
	return infos[0], true
}

// Create starts cmd detached in a new user tmux session and returns its metadata.
func (m *Manager) Create(serverID, label, target string, cmd *exec.Cmd) (Info, error) {
	return m.CreateWithOptions(serverID, label, target, cmd, CreateOptions{})
}

// CreateWithOptions starts cmd detached in a new tmux session.
func (m *Manager) CreateWithOptions(serverID, label, target string, cmd *exec.Cmd, opts CreateOptions) (Info, error) {
	if !m.Available() {
		return Info{}, ErrUnavailable
	}
	if cmd == nil || len(cmd.Args) == 0 {
		return Info{}, fmt.Errorf("empty command")
	}
	kind := strings.TrimSpace(opts.Kind)
	if kind == "" {
		kind = KindUser
	}
	prefix := strings.TrimSpace(opts.NamePrefix)
	if prefix == "" {
		prefix = strings.TrimSpace(opts.Prefix)
	}
	if prefix == "" {
		if kind == KindAI {
			prefix = "ssherif-ai-"
		} else {
			prefix = "ssherif-"
		}
	}

	existing, err := m.existingNames()
	if err != nil {
		return Info{}, err
	}
	name := nextNameWithPrefix(prefix, serverID, existing)

	args := []string{"-L", m.Socket, "-f", os.DevNull, "new-session", "-d", "-s", name}
	if dir := strings.TrimSpace(cmd.Dir); dir != "" {
		args = append(args, "-c", dir)
	}
	args = append(args, "--")
	if env := filteredEnv(cmd.Env); len(env) > 0 {
		args = append(args, "env")
		args = append(args, env...)
	}
	args = append(args, cmd.Args...)

	if out, err := runCommand(m.Binary, args...); err != nil {
		return Info{}, fmt.Errorf("start tmux session: %w%s", err, formatOutput(out))
	}

	m.prepare()
	_ = m.setOption(name, optionServerID, sanitizeField(serverID))
	_ = m.setOption(name, optionLabel, sanitizeField(label))
	_ = m.setOption(name, optionTarget, sanitizeField(target))
	_ = m.setOption(name, optionKind, sanitizeField(kind))
	if kind == KindAI {
		m.applyAIStatus(name)
	}

	return Info{
		Name:     name,
		ServerID: serverID,
		Label:    label,
		Target:   target,
		Kind:     kind,
		Created:  time.Now(),
	}, nil
}

func (m *Manager) applyAIStatus(name string) {
	_, _ = m.run("set-option", "-t", name, "status-left", statusLeftAI)
	_, _ = m.run("set-option", "-t", name, "status-style", statusStyle)
	_, _ = m.run("set-option", "-t", name, "status-right", statusRight)
}

// AttachCmd returns the command that attaches the terminal to a session. Run
// it through tea.ExecProcess; it returns when the user detaches.
func (m *Manager) AttachCmd(name string) (*exec.Cmd, error) {
	if !m.Available() {
		return nil, ErrUnavailable
	}
	m.prepare()
	cmd := exec.Command(m.Binary, "-L", m.Socket, "attach-session", "-t", name)
	// Allow nesting when SSHerif itself runs inside tmux: the dedicated
	// server would otherwise refuse to attach because $TMUX is set.
	cmd.Env = withoutEnv(os.Environ(), "TMUX", "TMUX_PANE")
	return cmd, nil
}

// Kill terminates one session.
func (m *Manager) Kill(name string) error {
	if !m.Available() {
		return ErrUnavailable
	}
	out, err := m.run("kill-session", "-t", name)
	if err != nil && !isNoServer(err, out) {
		return err
	}
	return nil
}

// KillAll tears down the managed tmux server and every session on it.
func (m *Manager) KillAll() error {
	if !m.Available() {
		return ErrUnavailable
	}
	out, err := m.run("kill-server")
	if err != nil && !isNoServer(err, out) {
		return err
	}
	return nil
}

func (m *Manager) prepare() {
	// The socket is dedicated to SSHerif, so changing keys here cannot affect
	// the user's own tmux setup.
	_, _ = m.run("bind-key", "-n", DetachKey, "detach-client")
	_, _ = m.run("set-option", "-g", "destroy-unattached", "off")

	// Identify the wrapper and keep the escape hatch visible while attached.
	// The status row is shaded so it reads as chrome rather than session
	// output; reverse video uses the terminal's own colours so custom colour
	// schemes stay intact.
	_, _ = m.run("set-option", "-g", "status", "on")
	_, _ = m.run("set-option", "-g", "status-style", statusStyle)
	_, _ = m.run("set-option", "-g", "status-left", statusLeft)
	_, _ = m.run("set-option", "-g", "status-right", statusRight)
	_, _ = m.run("set-option", "-g", "status-format[0]", statusFormat)
}

func (m *Manager) setOption(name, key, value string) error {
	_, err := m.run("set-option", "-t", name, key, value)
	return err
}

func (m *Manager) existingNames() (map[string]bool, error) {
	all, err := m.List()
	if err != nil {
		return nil, err
	}
	names := make(map[string]bool, len(all))
	for _, info := range all {
		names[info.Name] = true
	}
	return names, nil
}

func (m *Manager) run(args ...string) (string, error) {
	full := append([]string{"-L", m.Socket}, args...)
	return runCommand(m.Binary, full...)
}

func runCommand(binary string, args ...string) (string, error) {
	out, err := exec.Command(binary, args...).CombinedOutput()
	return string(out), err
}

func parseList(out string) []Info {
	var infos []Info
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		for len(fields) < 7 {
			fields = append(fields, "")
		}
		created := time.Time{}
		if secs, err := strconv.ParseInt(strings.TrimSpace(fields[5]), 10, 64); err == nil && secs > 0 {
			created = time.Unix(secs, 0)
		}
		kind := strings.TrimSpace(fields[6])
		if kind == "" {
			kind = KindUser
		}
		infos = append(infos, Info{
			Name:     fields[0],
			Attached: fields[1] == "1",
			ServerID: fields[2],
			Label:    fields[3],
			Target:   fields[4],
			Kind:     kind,
			Created:  created,
		})
	}
	return infos
}

func nextName(serverID string, existing map[string]bool) string {
	return nextNameWithPrefix("ssherif-", serverID, existing)
}

func nextNameWithPrefix(prefix, serverID string, existing map[string]bool) string {
	base := prefix + sanitizeName(serverID)
	if base == prefix {
		base = strings.TrimRight(prefix, "-") + "-session"
	}
	if !existing[base] {
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		if !existing[candidate] {
			return candidate
		}
	}
}

// filteredEnv keeps only the variables needed by SSH authentication. Passing
// the full environment would put unrelated secrets into the tmux command line
// where other users could see them via ps.
func filteredEnv(env []string) []string {
	if len(env) == 0 {
		return nil
	}
	allowed := map[string]bool{
		"DISPLAY":             true,
		"SSH_ASKPASS":         true,
		"SSH_ASKPASS_REQUIRE": true,
		"SSH_ASKPASS_ENV":     true,
		"SSHERIF_ASKPASS":     true,
		"SSHERIF_SECRET_REF":  true,
		"SSH_AUTH_SOCK":       true,
	}
	out := make([]string, 0, len(allowed))
	for _, entry := range env {
		key, _, ok := strings.Cut(entry, "=")
		if ok && allowed[key] {
			out = append(out, entry)
		}
	}
	return out
}

func withoutEnv(env []string, keys ...string) []string {
	drop := make(map[string]bool, len(keys))
	for _, key := range keys {
		drop[key] = true
	}
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, ok := strings.Cut(entry, "=")
		if ok && drop[key] {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func sanitizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_':
			b.WriteRune(r)
		case r == '.', r == ':':
			b.WriteByte('-')
		default:
			if r == ' ' || (r > ' ' && r != 0x7f) {
				b.WriteByte('-')
			}
		}
	}
	name := strings.Trim(b.String(), "-")
	if len(name) > 48 {
		name = strings.TrimRight(name[:48], "-")
	}
	return name
}

func sanitizeSocket(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sanitizeField keeps metadata on one tab-free line so list parsing stays
// reliable.
func sanitizeField(s string) string {
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func isNoServer(err error, out string) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(out)
	if msg == "" {
		msg = strings.ToLower(err.Error())
	}
	for _, needle := range []string{
		"no server running",
		"no such file or directory",
		"error connecting to",
		"failed to connect to server",
		"server exited unexpectedly",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

func formatOutput(out string) string {
	out = strings.TrimSpace(out)
	if out == "" {
		return ""
	}
	return ": " + out
}
