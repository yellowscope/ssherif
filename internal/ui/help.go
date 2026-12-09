package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

type helpKind int

const (
	helpKey  helpKind = iota // a key binding, shown in the accent key column
	helpTerm                 // a non-key term (binary, mode, label)
	helpText                 // a primary paragraph
	helpNote                 // secondary fine print
)

type helpItem struct {
	key  string
	desc string
	kind helpKind
}

func hk(key, desc string) helpItem { return helpItem{key: key, desc: desc, kind: helpKey} }
func ht(term, desc string) helpItem {
	return helpItem{key: term, desc: desc, kind: helpTerm}
}
func hp(desc string) helpItem { return helpItem{desc: desc, kind: helpText} }
func hn(desc string) helpItem { return helpItem{desc: desc, kind: helpNote} }

type helpSection struct {
	title string
	items []helpItem
}

// helpSections is the manual content, ordered workflow first. Keys sit in a
// fixed column so the page reads as a reference as well as a guide; non-key
// labels use the same column but a calmer style so they are not mistaken for
// shortcuts.
func (m Model) helpSections() []helpSection {
	return []helpSection{
		{
			title: "Overview",
			items: []helpItem{
				hp("SSHerif is a keyboard-driven SSH bookmark manager. Servers live in nested groups; move with the arrows or j/k, open a group or connect with Enter, and go back with Esc."),
				hn("Press ? at any time to reopen this manual; Esc or q closes it."),
			},
		},
		{
			title: "Requirements",
			items: []helpItem{
				ht("ssh", "An OpenSSH-compatible client. Change it in Settings (S) if needed."),
				ht("tmux", "Optional; keeps sessions alive so you can detach and reattach. Change it in Settings (S). Without tmux, connections use foreground ssh."),
				hn("tmux keeps each connection running as a persistent session: switch between servers, detach with Ctrl+], and reattach later, even after closing SSHerif."),
				hn("Foreground ssh runs a normal ssh process in your terminal: it lasts only while open, only one runs at a time, and SSHerif returns when ssh exits."),
				ht("keychain", "Optional. Stores passwords and credentials in the OS keychain or a Secret Service provider."),
				ht("terminal", "A terminal with alternate-screen support. Mouse support varies by terminal."),
			},
		},
		{
			title: "Browsing",
			items: []helpItem{
				hk("↑↓/jk", "Move the cursor up and down."),
				hk("pgup/pgdn", "Move one page up or down in long lists."),
				hk("Enter", "Open the selected group or connect to the selected server."),
				hk("f", "Connect to the selected server with foreground ssh, bypassing tmux even when it is available."),
				hk("←/h", "Go up one group. Esc also goes back, and quits when you are already at the top level."),
				hk("/", "Search names, hosts, users, descriptions, tags, groups and credentials. Start with # to search tags only."),
				hk("t", "Filter by tags. When several tags are selected, a server must match all of them."),
				hk("r", "Refresh the reachability status."),
				hk("R", "Reload the config from disk, picking up outside edits."),
				hk("q", "Quit SSHerif (Ctrl+C also works). If sessions are running, you can keep them or kill them."),
				hn("The mouse works too: click a row to select it, click the selected row to open or connect, and scroll with the wheel."),
			},
		},
		{
			title: "Managing servers",
			items: []helpItem{
				hk("a", "Add a server at the current location, including the top level."),
				hk("g", "Add a group at the current location."),
				hk("e", "Edit the selected server or group."),
				hk("d", "Delete the selected server or group. Del also deletes."),
				hk("i", "Import hosts from ~/.ssh/known_hosts and ~/.ssh/config into the current location."),
				hk("p", "Set or replace the selected server's password (stored in the OS keychain)."),
				hk("C", "Manage saved username/password pairs that multiple servers can use."),
				hn("Deleting a group also deletes every server and subgroup inside it."),
				hn("To move a server, edit it and change its Group field."),
			},
		},
		{
			title: "Forms and pickers",
			items: []helpItem{
				hk("ctrl+s", "Save the current form."),
				hk("Esc", "Cancel and close the form."),
				hk("tab", "Move to the next field."),
				hk("shift+tab", "Move to the previous field."),
				hk("enter", "On Group or Credential, open a picker; otherwise move to the next field."),
				hk("←/→", "Change a selectable field, such as the auth method or session mode."),
				hk("ctrl+o", "Browse SSH key files when the key path field is focused."),
				hk("space", "Toggle a selection in the tag or host picker."),
				hk("c", "Clear all selected tags in the tag picker."),
				hn("For password auth, leave the password blank to be prompted at login; the username is still saved."),
				hn("Changes are written only on save. Closing a changed form asks whether to save, keep editing, or discard."),
			},
		},
		{
			title: "Live sessions (tmux)",
			items: []helpItem{
				hp("With tmux, SSHerif runs each connection in a separate tmux server, so sessions keep running while you work in SSHerif. These keys work in SSHerif's screens, not inside the session."),
				hk("s", "Open the Sessions screen to attach, kill, or refresh live sessions."),
				hk("x", "In the Sessions screen, kill the selected session."),
				hn("If a server already has live sessions, opening it shows a picker: Enter attaches, n starts a new session, Esc cancels."),
			},
		},
		{
			title: "While connected (tmux)",
			items: []helpItem{
				hp("These keys work inside the live SSH session."),
				hk("Ctrl+]", "Detach and return to SSHerif; the session keeps running."),
				hk("Ctrl+b d", "The usual tmux detach sequence works too."),
				hk("exit", "Type exit or Ctrl+D to disconnect and end the SSH session instead of detaching."),
				hn("To reattach, open the Sessions screen (s). The tmux status bar shows the detach and disconnect keys while you are attached."),
			},
		},
		{
			title: "Settings and binaries",
			items: []helpItem{
				hk("S", "Open Settings to choose the session mode and the ssh and tmux executables. Changes apply immediately and are saved."),
				ht("Auto", "Use tmux when it is installed. Otherwise connections use foreground ssh."),
				ht("Always", "Use tmux only. If tmux is missing, connecting shows an error."),
				ht("Never", "Always use foreground ssh. There is no detach; SSHerif returns when ssh exits."),
				hn("On Windows tmux is unavailable, so Auto behaves like Never."),
				hn("A bare name such as ssh is looked up in PATH; a path may use ~, $VAR, or be relative to the config file. Leave it blank to use the default."),
				hn("Each field takes one executable. Put extra SSH options in ~/.ssh/config; SSHerif passes OpenSSH-compatible flags such as -p, -i, and -o IdentitiesOnly=yes."),
			},
		},
		{
			title: "Files and data",
			items: []helpItem{
				ht("Config", m.cfgPath),
				ht("CLI", "ssherif servers, groups, and sessions manage bookmarks and live connections from a shell; run ssherif help for details."),
				hn("Passwords are stored in the OS keychain; the JSON config only holds references. Saved credentials (C) can be shared by many servers."),
			},
		},
	}
}

const (
	helpIndent     = 2
	helpKeyW       = 10
	helpMaxMeasure = 90
)

func wrapWords(text string, width int) []string {
	if width < 1 {
		return []string{text}
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}
	lines := make([]string, 0, 1+len(words)/8)
	line := words[0]
	for _, word := range words[1:] {
		if lipgloss.Width(line)+1+lipgloss.Width(word) <= width {
			line += " " + word
			continue
		}
		lines = append(lines, line)
		line = word
	}
	return append(lines, line)
}

// helpLines renders the full manual as a flat list of terminal lines so the
// view can scroll it with a simple offset.
func (m Model) helpLines() []string {
	bodyW := max(20, min(m.w(), helpMaxMeasure))
	indent := strings.Repeat(" ", helpIndent)
	descIndent := indent + strings.Repeat(" ", helpKeyW)
	descW := max(8, bodyW-helpIndent-helpKeyW)
	proseW := max(8, bodyW-helpIndent)

	var lines []string
	for i, section := range m.helpSections() {
		if i > 0 {
			lines = append(lines, "")
		}
		heading := m.styles.Accent.Render("▸") + " " + m.styles.Section.Render(section.title)
		lines = append(lines, heading)

		for _, item := range section.items {
			switch item.kind {
			case helpKey, helpTerm:
				keyStyle := m.styles.FooterKey
				if item.kind == helpTerm {
					keyStyle = m.styles.Section
				}
				key := keyStyle.Render(item.key)
				pad := strings.Repeat(" ", max(1, helpKeyW-lipgloss.Width(item.key)))
				wrapped := wrapWords(item.desc, descW)
				lines = append(lines, indent+key+pad+m.styles.Body.Render(wrapped[0]))
				for _, part := range wrapped[1:] {
					lines = append(lines, descIndent+m.styles.Body.Render(part))
				}
			case helpNote:
				for _, part := range wrapWords(item.desc, proseW) {
					lines = append(lines, indent+m.styles.Subtle.Render(part))
				}
			default:
				for _, part := range wrapWords(item.desc, proseW) {
					lines = append(lines, indent+m.styles.Body.Render(part))
				}
			}
		}
	}

	for i, line := range lines {
		lines[i] = m.truncate(line, bodyW)
	}
	return lines
}

func (m Model) helpPageSize() int {
	return max(1, m.pageBodyHeight(false))
}

func (m Model) helpMaxOffset() int {
	return max(0, len(m.helpLines())-m.helpPageSize())
}

func (m Model) viewHelp() string {
	avail := m.helpPageSize()
	lines := m.helpLines()
	scrollable := len(lines) > avail

	offset := min(max(0, m.helpOffset), m.helpMaxOffset())
	end := min(len(lines), offset+avail)

	summary := ""
	if scrollable {
		summary = m.styles.Faint.Render(fmt.Sprintf("%d-%d of %d", offset+1, end, len(lines)))
	}

	hints := []hint{{"esc/q", "close"}}
	if scrollable {
		hints = []hint{{"↑↓/jk", "scroll"}, {"esc/q", "close"}}
		if m.w() >= 56 {
			hints = []hint{
				{"↑↓/jk", "scroll"}, {"pgup/pgdn", "page"}, {"esc/q", "close"},
			}
		}
	}

	return m.pageSummary("Manual", "", summary, strings.Join(lines[offset:end], "\n"), m.footer(hints))
}
