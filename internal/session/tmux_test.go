package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDiscoverUsesConfiguredBinary(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("Executable: %v", err)
	}
	m := Discover(self, filepath.Join(t.TempDir(), "config.json"), "")
	if !m.Available() {
		t.Fatalf("manager unavailable: %v", m.Err)
	}
	if m.Socket != DefaultSocket {
		t.Fatalf("socket = %q", m.Socket)
	}
}

func TestDiscoverReportsConfiguredBinary(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-tmux")
	m := Discover(missing, filepath.Join(t.TempDir(), "config.json"), "")
	if m.Err == nil {
		t.Fatal("expected an error for a missing executable")
	}
	if !strings.Contains(m.Err.Error(), missing) {
		t.Fatalf("error %q does not name the configured binary", m.Err)
	}
}

func TestParseList(t *testing.T) {
	out := "ssherif-web\t1\tweb\tWeb box\tdeploy@example\t1700000000\n" +
		"ssherif-db-2\t0\tdb\tDB\t\t1700000100\n"
	infos := parseList(out)
	if len(infos) != 2 {
		t.Fatalf("len = %d", len(infos))
	}
	if infos[0].Name != "ssherif-web" || !infos[0].Attached || infos[0].ServerID != "web" {
		t.Fatalf("first = %#v", infos[0])
	}
	if infos[0].Created.Unix() != 1700000000 {
		t.Fatalf("created = %v", infos[0].Created)
	}
	if infos[1].Attached || infos[1].Label != "DB" || infos[1].Target != "" {
		t.Fatalf("second = %#v", infos[1])
	}
}

func TestParseListSkipsBlankLines(t *testing.T) {
	if got := parseList("\n\n"); len(got) != 0 {
		t.Fatalf("got %#v", got)
	}
}

func TestDisplayNameFallsBackToName(t *testing.T) {
	if got := (Info{Name: "ssherif-web"}).DisplayName(); got != "ssherif-web" {
		t.Fatalf("got %q", got)
	}
	if got := (Info{Name: "ssherif-web", Label: "Web"}).DisplayName(); got != "Web" {
		t.Fatalf("got %q", got)
	}
}

func TestNextName(t *testing.T) {
	existing := map[string]bool{"ssherif-web": true, "ssherif-web-2": true}
	if got := nextName("web", existing); got != "ssherif-web-3" {
		t.Fatalf("got %q", got)
	}
	if got := nextName("db", existing); got != "ssherif-db" {
		t.Fatalf("got %q", got)
	}
}

func TestSanitizeName(t *testing.T) {
	cases := map[string]string{
		"Web 01":            "web-01",
		"prod.web:01":       "prod-web-01",
		"  --hello-- ":      "hello",
		"UPPER_case":        "upper_case",
		"weird/thing\\here": "weird-thing-here",
		"":                  "",
	}
	for in, want := range cases {
		if got := sanitizeName(in); got != want {
			t.Errorf("sanitizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSanitizeSocket(t *testing.T) {
	if got := sanitizeSocket(" ssherif$bad "); got != "ssherifbad" {
		t.Fatalf("got %q", got)
	}
	if got := sanitizeSocket(""); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestIsNoServer(t *testing.T) {
	if !isNoServer(os.ErrNotExist, "no server running on /tmp/tmux-1000/ssherif") {
		t.Fatal("expected no server")
	}
	if isNoServer(os.ErrNotExist, "permission denied") {
		t.Fatal("unexpected no server")
	}
}

func TestDiscoverEmptySocketDefaults(t *testing.T) {
	m := NewManager("/bin/tmux", "")
	if m.Socket != DefaultSocket {
		t.Fatalf("socket = %q", m.Socket)
	}
	if !m.Available() {
		t.Fatal("expected available")
	}
}

func TestUnavailable(t *testing.T) {
	m := NewManager("", "")
	if m.Available() {
		t.Fatal("expected unavailable")
	}
	if _, err := m.List(); err != ErrUnavailable {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateBuildsDetachedCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake tmux")
	}
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")
	script := filepath.Join(dir, "tmux")
	body := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logPath + "\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	m := NewManager(script, "test-socket")
	cmd := exec.Command("ssh", "deploy@example.com")
	cmd.Dir = "/tmp"
	cmd.Env = []string{"SSH_ASKPASS=/bin/ssherif", "SSH_ASKPASS_REQUIRE=force", "SECRET_TOKEN=hunter2"}

	info, err := m.Create("web", "Web box", "deploy@example.com", cmd)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if info.Name != "ssherif-web" {
		t.Fatalf("name = %q", info.Name)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	calls := string(data)
	for _, want := range []string{
		"-L test-socket",
		"new-session -d -s ssherif-web",
		"-c /tmp",
		"-- env SSH_ASKPASS=/bin/ssherif SSH_ASKPASS_REQUIRE=force ssh deploy@example.com",
		"bind-key -n " + DetachKey + " detach-client",
		"set-option -g status-left",
		"SSHerif",
		"tmux session",
		"set-option -g status-right",
		"Ctrl+] detach",
		"Ctrl+D disconnect",
		"set-option -g status-style bg=default,fg=default,reverse",
		"status-format[0]",
		"@ssherif_server_id web",
		"@ssherif_label Web box",
		"@ssherif_target deploy@example.com",
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("calls missing %q:\n%s", want, calls)
		}
	}
	if strings.Contains(calls, "SECRET_TOKEN") {
		t.Errorf("unrelated environment leaked into argv:\n%s", calls)
	}
}

func TestParseListIncludesKind(t *testing.T) {
	infos := parseList("ssherif-ai-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\tai\n")
	if len(infos) != 1 || infos[0].Kind != KindAI || !infos[0].IsAI() {
		t.Fatalf("infos = %#v", infos)
	}
	legacy := parseList("ssherif-web\t0\tweb\tWeb box\tdeploy@example\t1700000000\n")
	if len(legacy) != 1 || legacy[0].Kind != KindUser || legacy[0].IsAI() {
		t.Fatalf("legacy infos = %#v", legacy)
	}
}

func TestLocalShellCommandUsesShellAndHome(t *testing.T) {
	t.Setenv("SHELL", "/bin/test-shell")
	cmd := LocalShellCommand()
	if len(cmd.Args) == 0 || cmd.Args[0] != "/bin/test-shell" {
		t.Fatalf("args = %#v", cmd.Args)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Dir != home {
		t.Fatalf("dir = %q, want %q", cmd.Dir, home)
	}
	t.Setenv("SHELL", "")
	if got := LocalShellPath(); got != "sh" {
		t.Fatalf("fallback shell = %q, want sh", got)
	}
}

func TestCreateWithOptionsAISession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake tmux")
	}
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")
	script := filepath.Join(dir, "tmux")
	body := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logPath + "\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	m := NewManager(script, "test-socket")
	info, err := m.CreateWithOptions("web", "Web box", "deploy@example.com", exec.Command("ssh", "deploy@example.com"), CreateOptions{Kind: KindAI})
	if err != nil {
		t.Fatalf("CreateWithOptions: %v", err)
	}
	if info.Name != "ssherif-ai-web" || info.Kind != KindAI {
		t.Fatalf("info = %#v", info)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	calls := string(data)
	for _, want := range []string{
		"new-session -d -s ssherif-ai-web",
		"@ssherif_kind ai",
		"set-option -t ssherif-ai-web status-left",
		"SSHerif AI",
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("calls missing %q:\n%s", want, calls)
		}
	}
}

func TestParseListCreatedZero(t *testing.T) {
	infos := parseList("s\t0\tid\tlabel\ttarget\t\n")
	if len(infos) != 1 {
		t.Fatalf("len = %d", len(infos))
	}
	if !infos[0].Created.Equal(time.Time{}) {
		t.Fatalf("created = %v", infos[0].Created)
	}
}

func TestWithoutEnv(t *testing.T) {
	got := withoutEnv([]string{"A=1", "TMUX=/tmp/x", "TMUX_PANE=%1", "B=2"}, "TMUX", "TMUX_PANE")
	want := []string{"A=1", "B=2"}
	if len(got) != len(want) {
		t.Fatalf("got %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %#v", got)
		}
	}
}

func TestManagerIntegration(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tmux integration on unix only")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	m := NewManager("tmux", "ssherif-test-"+strconv.Itoa(os.Getpid()))
	t.Cleanup(func() { _ = m.KillAll() })

	info, err := m.Create("web", "Web box", "deploy@example", exec.Command("sleep", "30"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _ = m.Kill(info.Name) })

	list, err := m.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	found := false
	for _, got := range list {
		if got.Name == info.Name {
			found = true
			if got.ServerID != "web" || got.Label != "Web box" || got.Target != "deploy@example" {
				t.Fatalf("metadata = %#v", got)
			}
		}
	}
	if !found {
		t.Fatalf("session %q not listed: %#v", info.Name, list)
	}

	if got := m.ForServer("web"); len(got) != 1 {
		t.Fatalf("ForServer = %#v", got)
	}
	if err := m.Kill(info.Name); err != nil {
		t.Fatalf("Kill: %v", err)
	}
	list, err = m.List()
	if err != nil {
		t.Fatalf("List after kill: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("sessions after kill = %#v", list)
	}
}
