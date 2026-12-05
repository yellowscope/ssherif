package ui

import (
	"fmt"
	"io"
	"os/exec"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// titledExec runs a foreground process and labels the terminal window for the
// duration, restoring SSHerif's own title when it returns. Bubble Tea clears
// tea.View.WindowTitle before releasing the terminal for an ExecProcess, so the
// title has to be written around the child instead of through the view.
type titledExec struct {
	*exec.Cmd
	title string
	out   io.Writer
}

func (t *titledExec) SetStdin(r io.Reader) {
	if t.Cmd.Stdin == nil {
		t.Cmd.Stdin = r
	}
}

func (t *titledExec) SetStdout(w io.Writer) {
	if t.Cmd.Stdout == nil {
		t.Cmd.Stdout = w
	}
	t.out = w
}

func (t *titledExec) SetStderr(w io.Writer) {
	if t.Cmd.Stderr == nil {
		t.Cmd.Stderr = w
	}
}

func (t *titledExec) Run() error {
	if t.out != nil {
		fmt.Fprint(t.out, ansi.SetWindowTitle(t.title))
		defer fmt.Fprint(t.out, ansi.SetWindowTitle("SSHerif"))
	}
	return t.Cmd.Run()
}

// titledProcess is tea.ExecProcess with a temporary window title.
func titledProcess(cmd *exec.Cmd, title string, fn tea.ExecCallback) tea.Cmd {
	return tea.Exec(&titledExec{Cmd: cmd, title: title}, fn)
}
