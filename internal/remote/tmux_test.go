package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"ssherif/internal/audit"
	"ssherif/internal/session"
)

type fakeTmuxEnv struct {
	script string
	log    string
	state  string
	pane   string
}

func newFakeTmux(t *testing.T, state string) fakeTmuxEnv {
	return newFakeTmuxWithPane(t, state, "user@host:~$ ")
}

func newFakeTmuxWithPane(t *testing.T, state, pane string) fakeTmuxEnv {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake tmux is a shell script")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	statePath := filepath.Join(dir, "state")
	pipeState := filepath.Join(dir, "pipe")
	panePath := filepath.Join(dir, "pane")
	script := filepath.Join(dir, "tmux")
	if err := os.WriteFile(statePath, []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(panePath, []byte(pane), 0o600); err != nil {
		t.Fatal(err)
	}
	body := `#!/bin/sh
LOG=__LOG__
STATE=__STATE__
PIPE=__PIPE__
PANE=__PANE__
printf '%s\n' "$*" >> "$LOG"
cmd=""
for a in "$@"; do
  case "$a" in
    list-sessions|capture-pane|new-session|pipe-pane|send-keys)
      cmd="$a"
      while [ $# -gt 0 ] && [ "$1" != "$a" ]; do shift; done
      shift
      break
      ;;
  esac
done
case "$cmd" in
  list-sessions)
    if [ -f "$STATE" ]; then cat "$STATE"; fi
    ;;
  capture-pane)
    cat "$PANE"
    ;;
  new-session)
    name=""
    while [ $# -gt 0 ]; do
      if [ "$1" = "-s" ]; then name="$2"; shift 2; continue; fi
      shift
    done
    if [ -n "$name" ]; then
      printf '%s\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n' "$name" >> "$STATE"
    fi
    ;;
  pipe-pane)
    pipe=""
    while [ $# -gt 0 ]; do
      case "$1" in
        -t) shift 2 ;;
        *) pipe="$1"; shift ;;
      esac
    done
    if [ -z "$pipe" ]; then
      rm -f "$PIPE"
    else
      path="${pipe#*> \'}"
      path="${path%\'}"
      printf '%s' "$path" > "$PIPE"
      : > "$path"
    fi
    ;;
  send-keys)
    literal=""
    arg=""
    full=""
    while [ $# -gt 0 ]; do
      case "$1" in
        -t) shift 2 ;;
        -l) literal="1"; shift; full="$1"; shift ;;
        *) arg="$1"; shift ;;
      esac
    done
    if [ "$literal" = "1" ] && [ -n "$full" ]; then
      path=$(cat "$PIPE" 2>/dev/null)
      if [ -n "$path" ]; then
        printf '%s\n' "${FAKE_OUTPUT:-fake output: ok}" >> "$path"
        suffix="${full#*; }"
        eval "$suffix" >> "$path"
      fi
    fi
    ;;
esac
exit 0
`
	body = strings.ReplaceAll(body, "__LOG__", log)
	body = strings.ReplaceAll(body, "__STATE__", statePath)
	body = strings.ReplaceAll(body, "__PIPE__", pipeState)
	body = strings.ReplaceAll(body, "__PANE__", panePath)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return fakeTmuxEnv{script: script, log: log, state: statePath, pane: panePath}
}

func newTestExecutor(t *testing.T, env fakeTmuxEnv, opts Options) *TmuxExecutor {
	t.Helper()
	mgr := session.NewManager(env.script, "test")
	if opts.ServerID == "" {
		opts.ServerID = "web"
	}
	if opts.Label == "" {
		opts.Label = "Web box"
	}
	if opts.Target == "" {
		opts.Target = "deploy@example"
	}
	if opts.NewCommand == nil {
		opts.NewCommand = func() (*exec.Cmd, error) {
			return exec.Command("ssh", "deploy@example"), nil
		}
	}
	if opts.ReadyDelay == 0 {
		opts.ReadyDelay = time.Millisecond
	}
	exec, err := NewTmuxExecutor(mgr, opts)
	if err != nil {
		t.Fatalf("NewTmuxExecutor: %v", err)
	}
	return exec
}

func TestRunCommandCreatesAIAndCapturesOutput(t *testing.T) {
	env := newFakeTmux(t, "")
	exec := newTestExecutor(t, env, Options{})

	out, err := exec.RunCommand(context.Background(), "df -h")
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if out != "fake output: ok" {
		t.Fatalf("output = %q", out)
	}
	log, err := os.ReadFile(env.log)
	if err != nil {
		t.Fatal(err)
	}
	calls := string(log)
	for _, want := range []string{
		"new-session -d -s ssherif-ai-web",
		"@ssherif_kind ai",
		"pipe-pane -t ssherif-ai-web",
		"send-keys -t ssherif-ai-web -l df -h; printf",
		"send-keys -t ssherif-ai-web Enter",
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("calls missing %q:\n%s", want, calls)
		}
	}
}

func TestRunCommandReusesExistingAISession(t *testing.T) {
	state := "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n"
	env := newFakeTmux(t, state)
	exec := newTestExecutor(t, env, Options{})
	if _, err := exec.RunCommand(context.Background(), "ls"); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	log, _ := os.ReadFile(env.log)
	if strings.Contains(string(log), "new-session") {
		t.Fatalf("should have reused existing AI session:\n%s", log)
	}
	if !strings.Contains(string(log), "pipe-pane -t ssherif-ai-web") {
		t.Fatalf("missing pipe-pane call:\n%s", log)
	}
}

func TestRunCommandRejectsMultilineBeforeTmux(t *testing.T) {
	env := newFakeTmux(t, "")
	exec := newTestExecutor(t, env, Options{})
	if _, err := exec.RunCommand(context.Background(), "echo hi\necho bye"); err == nil {
		t.Fatal("expected multiline error")
	}
	if _, err := os.Stat(env.log); !os.IsNotExist(err) {
		t.Fatalf("tmux should not have been called; log err=%v", err)
	}
}

func TestRunCommandTimeoutSendsCtrlC(t *testing.T) {
	env := newFakeTmux(t, "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n")
	// Suppress sentinel output by making the fake script's eval fail: replace
	// its pipe-pane handling so the capture file stays empty.
	data, _ := os.ReadFile(env.script)
	patched := strings.Replace(string(data), `eval "$suffix" >> "$path"`, `: no sentinel`, 1)
	if err := os.WriteFile(env.script, []byte(patched), 0o755); err != nil {
		t.Fatal(err)
	}
	exec := newTestExecutor(t, env, Options{Timeout: 80 * time.Millisecond})
	_, err := exec.RunCommand(context.Background(), "sleep 30")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want timeout", err)
	}
	log, _ := os.ReadFile(env.log)
	if !strings.Contains(string(log), "send-keys -t ssherif-ai-web C-c") {
		t.Fatalf("timeout should send C-c:\n%s", log)
	}
}

func TestRunCommandTruncatesOutput(t *testing.T) {
	env := newFakeTmux(t, "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n")
	t.Setenv("FAKE_OUTPUT", strings.Repeat("x", 100))
	exec := newTestExecutor(t, env, Options{MaxOutputBytes: 20})
	out, err := exec.RunCommand(context.Background(), "cat big")
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if !strings.HasPrefix(out, strings.Repeat("x", 20)) || !strings.Contains(out, "truncated") {
		t.Fatalf("output = %q", out)
	}
}

func TestRunCommandSerializesPerSession(t *testing.T) {
	env := newFakeTmux(t, "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n")
	exec := newTestExecutor(t, env, Options{})
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, cmd := range []string{"echo one", "echo two"} {
		wg.Add(1)
		go func(cmd string) {
			defer wg.Done()
			_, err := exec.RunCommand(context.Background(), cmd)
			errs <- err
		}(cmd)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("RunCommand: %v", err)
		}
	}
	log, _ := os.ReadFile(env.log)
	if got := strings.Count(string(log), "send-keys -t ssherif-ai-web -l"); got != 2 {
		t.Fatalf("send-keys count = %d:\n%s", got, log)
	}
}

func readAuditEntries(t *testing.T, path string) []audit.Entry {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open audit log: %v", err)
	}
	defer file.Close()
	var out []audit.Entry
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var entry audit.Entry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			t.Fatalf("invalid audit JSON %q: %v", scanner.Text(), err)
		}
		out = append(out, entry)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRunCommandAuditsSuccessAndKeepsSession(t *testing.T) {
	env := newFakeTmux(t, "")
	logPath := filepath.Join(t.TempDir(), "ai-audit.log")
	logger := audit.NewLogger(logPath)
	exec := newTestExecutor(t, env, Options{AuditLog: logger})
	if _, err := exec.RunCommand(context.Background(), "df -h"); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	entries := readAuditEntries(t, logPath)
	if len(entries) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.ServerID != "web" || entry.Server != "Web box" || entry.Target != "deploy@example" {
		t.Fatalf("server fields = %#v", entry)
	}
	if entry.Session != "ssherif-ai-web" || entry.Command != "df -h" || entry.Status != "ok" {
		t.Fatalf("entry = %#v", entry)
	}
	if entry.Output != "fake output: ok" || entry.Time.IsZero() {
		t.Fatalf("output/time = %#v", entry)
	}
	log, _ := os.ReadFile(env.log)
	if strings.Contains(string(log), "kill-session") {
		t.Fatalf("AI session should stay open after command:\n%s", log)
	}
	mgr := session.NewManager(env.script, "test")
	if info, ok := mgr.FindAI("web"); !ok || info.Name != "ssherif-ai-web" {
		t.Fatalf("AI session missing after command: %#v %v", info, ok)
	}
}

func TestRunCommandAuditsLoginRequiredAndTimeout(t *testing.T) {
	state := "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n"
	env := newFakeTmuxWithPane(t, state, "deploy@example's password: ")
	logPath := filepath.Join(t.TempDir(), "ai-audit.log")
	exec := newTestExecutor(t, env, Options{AuditLog: audit.NewLogger(logPath)})
	if _, err := exec.RunCommand(context.Background(), "df -h"); !errors.Is(err, session.ErrLoginRequired) {
		t.Fatalf("err = %v, want login required", err)
	}
	// Now simulate a command that hangs after producing partial output.
	if err := os.WriteFile(env.pane, []byte("user@host:~$ "), 0o600); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(env.script)
	patched := strings.Replace(string(data), `eval "$suffix" >> "$path"`, `: no sentinel`, 1)
	if err := os.WriteFile(env.script, []byte(patched), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_OUTPUT", "partial output before timeout")
	exec = newTestExecutor(t, env, Options{Timeout: 80 * time.Millisecond, AuditLog: audit.NewLogger(logPath)})
	if _, err := exec.RunCommand(context.Background(), "sleep 30"); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want timeout", err)
	}
	entries := readAuditEntries(t, logPath)
	if len(entries) != 2 {
		t.Fatalf("audit entries = %d, want 2: %#v", len(entries), entries)
	}
	if entries[0].Status != "login_required" || entries[0].Error == "" {
		t.Fatalf("login entry = %#v", entries[0])
	}
	if entries[1].Status != "timeout" || !strings.Contains(entries[1].Output, "partial output") {
		t.Fatalf("timeout entry = %#v", entries[1])
	}
}

func TestRunCommandAuditsTruncatedOutput(t *testing.T) {
	state := "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n"
	env := newFakeTmux(t, state)
	t.Setenv("FAKE_OUTPUT", strings.Repeat("x", 100))
	logPath := filepath.Join(t.TempDir(), "ai-audit.log")
	exec := newTestExecutor(t, env, Options{MaxOutputBytes: 20, AuditLog: audit.NewLogger(logPath)})
	if _, err := exec.RunCommand(context.Background(), "cat big"); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	entries := readAuditEntries(t, logPath)
	if len(entries) != 1 || !entries[0].Truncated || entries[0].OriginalBytes <= 20 {
		t.Fatalf("entries = %#v", entries)
	}
}

func TestPrepareSessionIgnoresOldPasswordPromptAboveShell(t *testing.T) {
	state := "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n"
	pane := "deploy@example's password: \r\nLast login: today\r\nuser@host:~$ "
	env := newFakeTmuxWithPane(t, state, pane)
	exec := newTestExecutor(t, env, Options{ReadyTimeout: 50 * time.Millisecond})
	info, needsLogin, err := exec.PrepareSession(context.Background(), true)
	if err != nil {
		t.Fatalf("PrepareSession: %v", err)
	}
	if needsLogin || info.Name != "ssherif-ai-web" {
		t.Fatalf("old password prompt should not block ready shell: info=%#v needsLogin=%v", info, needsLogin)
	}
	if out, err := exec.RunCommand(context.Background(), "df -h"); err != nil || out != "fake output: ok" {
		t.Fatalf("RunCommand after login: out=%q err=%v", out, err)
	}
}

func TestPrepareSessionPasswordPromptAfterOldOutputStillNeedsLogin(t *testing.T) {
	state := "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n"
	pane := "user@host:~$ logout\r\nConnection closed.\r\ndeploy@example's password: "
	env := newFakeTmuxWithPane(t, state, pane)
	exec := newTestExecutor(t, env, Options{ReadyTimeout: 50 * time.Millisecond})
	_, needsLogin, err := exec.PrepareSession(context.Background(), false)
	if err != nil {
		t.Fatalf("PrepareSession: %v", err)
	}
	if !needsLogin {
		t.Fatal("fresh password prompt at bottom should require login")
	}
}

func TestRunCommandReturnsLoginRequiredWithoutSending(t *testing.T) {
	state := "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n"
	env := newFakeTmuxWithPane(t, state, "deploy@example's password: ")
	exec := newTestExecutor(t, env, Options{})
	_, err := exec.RunCommand(context.Background(), "df -h")
	if !errors.Is(err, session.ErrLoginRequired) {
		t.Fatalf("err = %v, want login required", err)
	}
	log, _ := os.ReadFile(env.log)
	calls := string(log)
	if strings.Contains(calls, "send-keys") || strings.Contains(calls, "pipe-pane") {
		t.Fatalf("command should not be sent into a login prompt:\n%s", calls)
	}
	if !strings.Contains(calls, "capture-pane") {
		t.Fatalf("expected pane inspection:\n%s", calls)
	}
}

func TestPrepareSessionDetectsLoginAndReady(t *testing.T) {
	state := "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n"
	env := newFakeTmuxWithPane(t, state, "deploy@example's password: ")
	exec := newTestExecutor(t, env, Options{ReadyTimeout: 100 * time.Millisecond})
	info, needsLogin, err := exec.PrepareSession(context.Background(), false)
	if err != nil {
		t.Fatalf("PrepareSession: %v", err)
	}
	if !needsLogin || info.Name != "ssherif-ai-web" {
		t.Fatalf("info=%#v needsLogin=%v", info, needsLogin)
	}
	if err := os.WriteFile(env.pane, []byte("deploy@example:~$ "), 0o600); err != nil {
		t.Fatal(err)
	}
	_, needsLogin, err = exec.PrepareSession(context.Background(), false)
	if err != nil {
		t.Fatalf("PrepareSession after login: %v", err)
	}
	if needsLogin {
		t.Fatal("session should be ready after shell prompt")
	}
}

func TestPrepareSessionExpectLoginOnAmbiguousTimeout(t *testing.T) {
	state := "ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n"
	env := newFakeTmuxWithPane(t, state, "")
	exec := newTestExecutor(t, env, Options{ReadyTimeout: 30 * time.Millisecond})
	if _, needsLogin, err := exec.PrepareSession(context.Background(), true); err != nil || !needsLogin {
		t.Fatalf("expectLogin: needsLogin=%v err=%v", needsLogin, err)
	}
	if _, needsLogin, err := exec.PrepareSession(context.Background(), false); err != nil || needsLogin {
		t.Fatalf("no expectLogin: needsLogin=%v err=%v", needsLogin, err)
	}
}

func TestExtractOutputStripsANSIAndEchoedCommand(t *testing.T) {
	raw := "user@host:~$ df -h; printf '\\n%s%s\\n' 'abc' 'def'\r\n" +
		"\x1b[32mFilesystem\x1b[0m Size\r\n" +
		"abcdef\r\n"
	got, found := extractOutput(raw, "abcdef", "abc", "def")
	if !found {
		t.Fatal("sentinel not found")
	}
	if got != "Filesystem Size" {
		t.Fatalf("got %q", got)
	}
}

func TestManagerFindAIAndForServerFilters(t *testing.T) {
	state := "ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tuser\n" +
		"ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000100\tai\n"
	env := newFakeTmux(t, state)
	mgr := session.NewManager(env.script, "test")
	if got := mgr.ForServer("web"); len(got) != 1 || got[0].Kind != session.KindUser {
		t.Fatalf("ForServer = %#v", got)
	}
	if got := mgr.AIForServer("web"); len(got) != 1 || got[0].Kind != session.KindAI {
		t.Fatalf("AIForServer = %#v", got)
	}
	if info, ok := mgr.FindAI("web"); !ok || info.Name != "ssherif-ai-web" {
		t.Fatalf("FindAI = %#v, %v", info, ok)
	}
}

func TestTmuxExecutorIntegration(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tmux integration on unix only")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	socket := fmt.Sprintf("ssherif-ai-test-%d", os.Getpid())
	mgr := session.NewManager("tmux", socket)
	t.Cleanup(func() { _ = mgr.KillAll() })
	runner, err := NewTmuxExecutor(mgr, Options{
		ServerID:   "local",
		Label:      "Local",
		Target:     "local",
		NewCommand: func() (*exec.Cmd, error) { return exec.Command("sh"), nil },
		Timeout:    5 * time.Second,
		ReadyDelay: 250 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewTmuxExecutor: %v", err)
	}
	out, err := runner.RunCommand(context.Background(), "echo hello-ai")
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if !strings.Contains(out, "hello-ai") {
		t.Fatalf("output = %q", out)
	}
	info, ok := mgr.FindAI("local")
	if !ok || info.Name != "ssherif-ai-local" {
		t.Fatalf("FindAI = %#v, %v", info, ok)
	}
}
