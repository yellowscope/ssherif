// Package remote runs commands on a server through a dedicated, watchable
// tmux session. It is used by the experimental AI assistant.
package remote

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"

	"ssherif/internal/audit"
	"ssherif/internal/session"
)

const (
	DefaultTimeout        = 60 * time.Second
	DefaultMaxOutputBytes = 32 * 1024
	DefaultReadyDelay     = 100 * time.Millisecond
	DefaultReadyTimeout   = 1500 * time.Millisecond
	pollInterval          = 20 * time.Millisecond
)

// Options configures a TmuxExecutor.
type Options struct {
	ServerID       string
	Label          string
	Target         string
	NewCommand     func() (*exec.Cmd, error)
	TempDir        string
	Timeout        time.Duration
	MaxOutputBytes int
	ReadyDelay     time.Duration
	ReadyTimeout   time.Duration
	AuditLog       *audit.Logger
}

// TmuxExecutor executes one shell command at a time inside a per-server AI
// tmux session named ssherif-ai-<serverID>.
type TmuxExecutor struct {
	mgr            *session.Manager
	serverID       string
	label          string
	target         string
	newCommand     func() (*exec.Cmd, error)
	tempDir        string
	timeout        time.Duration
	maxOutputBytes int
	readyDelay     time.Duration
	readyTimeout   time.Duration
	auditLog       *audit.Logger
}

// NewTmuxExecutor validates opts and builds an executor.
func NewTmuxExecutor(mgr *session.Manager, opts Options) (*TmuxExecutor, error) {
	if mgr == nil || !mgr.Available() {
		if mgr != nil && mgr.Err != nil {
			return nil, fmt.Errorf("tmux unavailable: %w", mgr.Err)
		}
		return nil, session.ErrUnavailable
	}
	if strings.TrimSpace(opts.ServerID) == "" {
		return nil, errors.New("remote: server id is required")
	}
	if opts.NewCommand == nil {
		return nil, errors.New("remote: command builder is required")
	}
	label := strings.TrimSpace(opts.Label)
	if label == "" {
		label = opts.ServerID
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	maxOutput := opts.MaxOutputBytes
	if maxOutput <= 0 {
		maxOutput = DefaultMaxOutputBytes
	}
	readyDelay := opts.ReadyDelay
	if readyDelay <= 0 {
		readyDelay = DefaultReadyDelay
	}
	readyTimeout := opts.ReadyTimeout
	if readyTimeout <= 0 {
		readyTimeout = DefaultReadyTimeout
	}
	return &TmuxExecutor{
		mgr:            mgr,
		serverID:       strings.TrimSpace(opts.ServerID),
		label:          label,
		target:         strings.TrimSpace(opts.Target),
		newCommand:     opts.NewCommand,
		tempDir:        opts.TempDir,
		timeout:        timeout,
		maxOutputBytes: maxOutput,
		readyDelay:     readyDelay,
		readyTimeout:   readyTimeout,
		auditLog:       opts.AuditLog,
	}, nil
}

// ListSessions returns every live session for this executor's server so the
// model can see both normal sessions and its own AI session.
func (e *TmuxExecutor) ListSessions() ([]session.Info, error) {
	all, err := e.mgr.List()
	if err != nil {
		return nil, err
	}
	out := make([]session.Info, 0, len(all))
	for _, info := range all {
		if info.ServerID == e.serverID {
			out = append(out, info)
		}
	}
	return out, nil
}

// RunCommand sends one single-line shell command to the AI session and
// returns its captured output with ANSI escapes stripped.
func (e *TmuxExecutor) RunCommand(ctx context.Context, command string) (output string, retErr error) {
	originalCommand := strings.TrimSpace(command)
	command = originalCommand
	sessionName := ""
	status := ""
	truncated := false
	originalBytes := 0
	start := time.Now()
	defer func() {
		if e.auditLog == nil || originalCommand == "" {
			return
		}
		if status == "" {
			switch {
			case retErr == nil:
				status = "ok"
			case errors.Is(retErr, session.ErrLoginRequired):
				status = "login_required"
			case errors.Is(retErr, context.DeadlineExceeded):
				status = "timeout"
			default:
				status = "error"
			}
		}
		errText := ""
		if retErr != nil {
			errText = retErr.Error()
		}
		_ = e.auditLog.Log(audit.Entry{
			Time:          start.UTC(),
			ServerID:      e.serverID,
			Server:        e.label,
			Target:        e.target,
			Session:       sessionName,
			Command:       originalCommand,
			Status:        status,
			DurationMS:    time.Since(start).Milliseconds(),
			Output:        output,
			Error:         errText,
			Truncated:     truncated,
			OriginalBytes: originalBytes,
		})
	}()

	if command == "" {
		return "", errors.New("command is empty")
	}
	if strings.ContainsAny(command, "\n\r\x00") {
		return "", errors.New("command must be a single line")
	}
	if len(command) > 8192 {
		return "", errors.New("command is too long")
	}
	command = strings.TrimRight(command, "; \t")
	if command == "" {
		return "", errors.New("command is empty")
	}

	runCtx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()

	info, err := e.ensureSession(runCtx)
	if err != nil {
		return "", err
	}
	name := info.Name
	sessionName = name

	mu := lockFor("cmd:" + e.mgr.Socket + ":" + name)
	mu.Lock()
	defer mu.Unlock()

	if pane, err := e.capturePane(name); err == nil && looksLikeLoginPrompt(pane) {
		return "", session.ErrLoginRequired
	}

	// Stop any stale capture from an earlier timed-out command.
	_, _ = e.tmux("pipe-pane", "-t", name)

	tmp, err := os.CreateTemp(e.tempDir, "ssherif-ai-*.log")
	if err != nil {
		return "", fmt.Errorf("create capture file: %w", err)
	}
	path := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("close capture file: %w", err)
	}
	_ = os.Remove(path)
	defer os.Remove(path)

	pipeCmd := "cat > " + shellQuote(path)
	if out, err := e.tmux("pipe-pane", "-t", name, pipeCmd); err != nil {
		return "", fmt.Errorf("start output capture: %w%s", err, tmuxOutput(out))
	}
	defer func() { _, _ = e.tmux("pipe-pane", "-t", name) }()

	if err := waitForFile(runCtx, path); err != nil {
		return "", fmt.Errorf("capture did not start: %w", err)
	}

	nonce, half1, half2, err := makeSentinel()
	if err != nil {
		return "", err
	}
	sentinel := fmt.Sprintf("printf '\\n%%s%%s\\n' %s %s", shellQuote(half1), shellQuote(half2))
	full := command + "; " + sentinel

	if out, err := e.tmux("send-keys", "-t", name, "-l", full); err != nil {
		return "", fmt.Errorf("send command: %w%s", err, tmuxOutput(out))
	}
	if out, err := e.tmux("send-keys", "-t", name, "Enter"); err != nil {
		return "", fmt.Errorf("send enter: %w%s", err, tmuxOutput(out))
	}

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		if data, err := os.ReadFile(path); err == nil {
			if rawOutput, found := extractOutput(string(data), nonce, half1, half2); found {
				limited, wasTruncated, totalBytes := e.limitOutputDetails(rawOutput)
				truncated = wasTruncated
				originalBytes = totalBytes
				return limited, nil
			}
		}
		select {
		case <-runCtx.Done():
			if pane, err := e.capturePane(name); err == nil && looksLikeLoginPrompt(pane) {
				// Clear any keys that may have reached the prompt without
				// cancelling the SSH login itself.
				_, _ = e.tmux("send-keys", "-t", name, "C-u")
				return "", session.ErrLoginRequired
			}
			_, _ = e.tmux("send-keys", "-t", name, "C-c")
			partial := ""
			if data, err := os.ReadFile(path); err == nil {
				partial, _ = extractOutput(string(data), nonce, half1, half2)
				limited, wasTruncated, totalBytes := e.limitOutputDetails(partial)
				partial = limited
				truncated = wasTruncated
				originalBytes = totalBytes
			}
			if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				status = "timeout"
				return partial, fmt.Errorf("command timed out after %s", e.timeout)
			}
			return partial, runCtx.Err()
		case <-ticker.C:
		}
	}
}

// EnsureSession reuses the live AI session for this server or starts a new one.
func (e *TmuxExecutor) EnsureSession(ctx context.Context) (session.Info, error) {
	return e.ensureSession(ctx)
}

// PrepareSession makes sure the AI session exists and reports whether it is
// sitting at an interactive login prompt. expectLogin biases an ambiguous
// timeout toward login-required (used when the server needs a password that is
// not in the keychain).
func (e *TmuxExecutor) PrepareSession(ctx context.Context, expectLogin bool) (session.Info, bool, error) {
	info, err := e.EnsureSession(ctx)
	if err != nil {
		return session.Info{}, false, err
	}
	needsLogin, ready := e.waitForShellOrLogin(ctx, info.Name, e.readyTimeout)
	if ready {
		return info, false, nil
	}
	if needsLogin {
		return info, true, nil
	}
	return info, expectLogin, nil
}

func (e *TmuxExecutor) waitForShellOrLogin(ctx context.Context, name string, timeout time.Duration) (needsLogin, ready bool) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		if pane, err := e.capturePane(name); err == nil {
			if looksLikeShellPrompt(pane) {
				return false, true
			}
			if looksLikeLoginPrompt(pane) {
				return true, false
			}
		}
		select {
		case <-ctx.Done():
			return false, false
		case <-deadline.C:
			return false, false
		case <-ticker.C:
		}
	}
}

func (e *TmuxExecutor) capturePane(name string) (string, error) {
	out, err := e.tmux("capture-pane", "-p", "-t", name)
	if err != nil {
		return "", err
	}
	return out, nil
}

func paneNonEmptyLines(pane string) []string {
	clean := ansi.Strip(pane)
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	clean = strings.ReplaceAll(clean, "\r", "\n")
	raw := strings.Split(clean, "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func lineEndsWithShellPrompt(line string) bool {
	line = strings.TrimRight(line, " \t")
	if strings.TrimSpace(line) == "" {
		return false
	}
	runes := []rune(line)
	last := runes[len(runes)-1]
	switch last {
	case '$', '#', '%', '>', '❯', '»':
		return true
	}
	return false
}

func looksLikeLoginPrompt(pane string) bool {
	lines := paneNonEmptyLines(pane)
	if len(lines) == 0 {
		return false
	}
	// After a successful login the old password prompt can remain in the
	// scrollback above the new shell prompt. Only inspect the current bottom
	// of the pane, and treat a bottom shell prompt as ready even when older
	// prompt text is still visible above it.
	if lineEndsWithShellPrompt(lines[len(lines)-1]) {
		return false
	}
	start := len(lines) - 4
	if start < 0 {
		start = 0
	}
	lower := strings.ToLower(strings.Join(lines[start:], "\n"))
	for _, needle := range []string{
		"password:",
		"password for ",
		"passphrase",
		"are you sure you want to continue connecting",
		"(yes/no",
		"(y/n)",
		"permission denied",
		"too many authentication failures",
		"enter passphrase for key",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func looksLikeShellPrompt(pane string) bool {
	lines := paneNonEmptyLines(pane)
	if len(lines) == 0 {
		return false
	}
	return lineEndsWithShellPrompt(lines[len(lines)-1])
}

func (e *TmuxExecutor) ensureSession(ctx context.Context) (session.Info, error) {
	mu := lockFor("ensure:" + e.mgr.Socket + ":" + e.serverID)
	mu.Lock()
	defer mu.Unlock()

	if info, ok := e.mgr.FindAI(e.serverID); ok {
		return info, nil
	}
	cmd, err := e.newCommand()
	if err != nil {
		return session.Info{}, fmt.Errorf("build SSH command for AI session: %w", err)
	}
	info, err := e.mgr.CreateWithOptions(e.serverID, e.label, e.target, cmd, session.CreateOptions{
		Kind: session.KindAI,
	})
	if err != nil {
		return session.Info{}, fmt.Errorf("start AI session: %w", err)
	}
	if e.readyDelay > 0 {
		timer := time.NewTimer(e.readyDelay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return session.Info{}, ctx.Err()
		case <-timer.C:
		}
	}
	return info, nil
}

func (e *TmuxExecutor) tmux(args ...string) (string, error) {
	full := append([]string{"-L", e.mgr.Socket}, args...)
	out, err := exec.Command(e.mgr.Binary, full...).CombinedOutput()
	return string(out), err
}

func (e *TmuxExecutor) limitOutput(output string) string {
	limited, _, _ := e.limitOutputDetails(output)
	return limited
}

func (e *TmuxExecutor) limitOutputDetails(output string) (string, bool, int) {
	total := len(output)
	if e.maxOutputBytes <= 0 || total <= e.maxOutputBytes {
		return output, false, total
	}
	cut := e.maxOutputBytes
	for cut > 0 && !utf8Start(output[cut]) {
		cut--
	}
	return output[:cut] + fmt.Sprintf("\n… output truncated (%d bytes total)", total), true, total
}

func utf8Start(b byte) bool {
	return b&0xC0 != 0x80
}

func makeSentinel() (nonce, half1, half2 string, err error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("generate command sentinel: %w", err)
	}
	nonce = hex.EncodeToString(buf)
	mid := len(nonce) / 2
	return nonce, nonce[:mid], nonce[mid:], nil
}

// extractOutput strips ANSI escapes and returns the captured output before the
// sentinel. The sentinel is printed via two printf arguments so the echoed
// command line never contains the complete sentinel token.
func extractOutput(raw, nonce, half1, half2 string) (string, bool) {
	clean := ansi.Strip(raw)
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	clean = strings.ReplaceAll(clean, "\r", "\n")
	idx := strings.Index(clean, nonce)
	found := idx >= 0
	if found {
		clean = clean[:idx]
	}
	// Remove the shell's echo of the typed command (the prompt and command may
	// share the first line). It contains both sentinel halves but not the full
	// sentinel token.
	lines := strings.Split(clean, "\n")
	if len(lines) > 0 && strings.Contains(lines[0], half1) && strings.Contains(lines[0], half2) {
		lines = lines[1:]
		clean = strings.Join(lines, "\n")
	}
	clean = strings.TrimRight(clean, "\r\n")
	return clean, found
}

func waitForFile(ctx context.Context, path string) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("timed out waiting for capture file")
		case <-ticker.C:
		}
	}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func tmuxOutput(out string) string {
	out = strings.TrimSpace(out)
	if out == "" {
		return ""
	}
	return ": " + out
}

var locks sync.Map

func lockFor(key string) *sync.Mutex {
	if value, ok := locks.Load(key); ok {
		return value.(*sync.Mutex)
	}
	mu := &sync.Mutex{}
	actual, _ := locks.LoadOrStore(key, mu)
	return actual.(*sync.Mutex)
}

// Compile-time check that the executor satisfies the agent tool contract.
var _ interface {
	ListSessions() ([]session.Info, error)
	RunCommand(context.Context, string) (string, error)
} = (*TmuxExecutor)(nil)
