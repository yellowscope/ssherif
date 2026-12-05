package ui

import (
	"bytes"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTitledExecSetsAndRestoresWindowTitle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell")
	}

	var out bytes.Buffer
	te := &titledExec{
		Cmd:   exec.Command("sh", "-c", "printf child"),
		title: "SSHerif · ssh · web",
	}
	te.SetStdout(&out)
	if err := te.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}

	got := out.String()
	if want := ansi.SetWindowTitle("SSHerif · ssh · web"); !strings.HasPrefix(got, want) {
		t.Fatalf("output does not start with the session title: %q", got)
	}
	if !strings.Contains(got, "child") {
		t.Fatalf("child output missing: %q", got)
	}
	if want := ansi.SetWindowTitle("SSHerif"); !strings.HasSuffix(got, want) {
		t.Fatalf("output does not restore the SSHerif title: %q", got)
	}
}
