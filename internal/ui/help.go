package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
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
	key := func(b key.Binding) string { return b.Help().Key }
	helpKey := key(m.keys.Help)
	settingsKey := key(m.keys.Settings)
	searchKey := key(m.keys.Search)
	tagsKey := key(m.keys.Tags)
	refreshKey := key(m.keys.Refresh)
	reloadKey := key(m.keys.Reload)
	quitKey := key(m.keys.Quit)
	foregroundKey := key(m.keys.ForegroundOpen)
	sessionsKey := key(m.keys.Sessions)
	aiKey := key(m.keys.AI)
	typeToSearch := m.cfg.Settings.TypeToSearchEnabled()
	overviewMove := "move with the arrows or j/k"
	moveKey := "↑↓/jk"
	upKey := "←/h"
	searchHint := fmt.Sprintf("Search names, hosts, users, descriptions, tags, groups and credentials. Start with # to search tags only. Press %s or / for an empty search.", searchKey)
	if typeToSearch {
		overviewMove = "move with the arrows"
		moveKey = "↑↓"
		upKey = "←"
		searchHint = "Search names, hosts, users, descriptions, tags, groups and credentials. Start with # to search tags only. Typing starts a search; Esc clears it."
	}
	aiItems := []helpItem{}
	if m.aiReady {
		aiItems = append(aiItems,
			hp("With tmux and an OpenAI-compatible endpoint configured, SSHerif can ask a model to inspect the selected server and run commands in a dedicated AI tmux session."),
			hk(aiKey, "Open the AI overlay for the selected server, Local shell, or selected live session in the Sessions screen."),
			hk("Ctrl+O", "In the AI overlay, attach to its AI tmux session to watch; the turn pauses until you detach with Ctrl+]."),
			hn("If login needs interactive input (missing saved password, key passphrase, or host-key prompt), SSHerif shows an AI session needs login screen: Enter connects, complete login in the tmux session, then Ctrl+] returns to the AI overlay and resumes the pending prompt/command automatically. Esc backs out; Ctrl+O reopens the instructions."),
			hn("Closing the AI overlay with Esc prompts Close AI session (default; only the AI tmux connection is killed and the audit log remains), Keep AI session running, or Stay. With no live AI session the overlay closes immediately."),
			hk("Enter", "Send a prompt, or choose an approval option. In the overlay Esc closes and cancels the current turn."),
			hn("Approval options: Approve, Deny, Edit, Always, and Explain. A short What/Why/Risk summary loads automatically without blocking approval; Explain retries/regenerates it and Ctrl+T toggles an on-demand technical breakdown. Labels are highlighted and wrapped cleanly. Final answers are prompted to be short summaries with at most three bullets; Ctrl+T toggles a technical breakdown of the latest answer."),
			hn("Commands are proposed by the model. SSHerif auto-runs none by default; Always auto-approves only the read-only allowlist. Destructive patterns are flagged."),
			hn("For multi-step investigations the assistant continues within the same turn, shows a brief finding above each approval, and offers Continue/Stop when it needs a decision or reaches the step limit. Continue extends the same turn; Stop returns a brief summary."),
			hn("AI sessions are named ssherif-ai-<server>, have a distinct status bar, show an [AI] badge in Sessions and sessions list, and are skipped by the normal reconnect picker."),
			hn(fmt.Sprintf("Configure AI base URL, model, key reference, audit log, and auto-approve in Settings (%s). Focus AI key ref and press Enter to set or replace the API key in the OS keychain; you can also run ssherif secret set ai:api-key or set SSHERIF_AI_API_KEY.", settingsKey)),
			hn("AI commands are appended to ai-audit.log next to config.json when AI audit log is On; closing the overlay or quitting keeps AI sessions and the audit log unless you explicitly kill them."),
		)
	} else {
		aiItems = append(aiItems,
			hp("The experimental AI assistant is not configured yet. In Settings ("+settingsKey+") set AI base URL, AI model, and AI key reference (default ai:api-key), then set the API key in the OS keychain; tmux is also required."),
			hn("Once configured, the AI overlay shortcut appears in footers and this section lists its controls. AI sessions are named ssherif-ai-<server> and marked [AI]; commands are audited to ai-audit.log when enabled. Approval dialogs auto-load a concise Explain summary (labels highlighted; Explain retries; Ctrl+T technical breakdown); final answers use a short summary with at most three bullets and Ctrl+T toggles a technical breakdown. Multi-step investigations can offer Continue/Stop checkpoints."),
		)
	}
	return []helpSection{
		{
			title: "Overview",
			items: []helpItem{
				hp(fmt.Sprintf("SSHerif is a keyboard-driven SSH bookmark manager. Servers live in nested groups; %s, open a group or connect with Enter, and go back with Esc.", overviewMove)),
				hk(key(m.keys.Keys), "Show every shortcut available on the current page. The footer always reserves space for this key."),
				hn(fmt.Sprintf("Press %s at any time to open the full manual; Esc closes it.", helpKey)),
			},
		},
		{
			title: "Requirements",
			items: []helpItem{
				ht("ssh", fmt.Sprintf("An OpenSSH-compatible client. Change it in Settings (%s) if needed.", settingsKey)),
				ht("tmux", fmt.Sprintf("Optional; keeps sessions alive so you can detach and reattach. Change it in Settings (%s). Without tmux, connections use foreground ssh.", settingsKey)),
				hn("tmux keeps each connection running as a persistent session: switch between servers, detach with Ctrl+], and reattach later, even after closing SSHerif."),
				hn("Foreground ssh runs a normal ssh process in your terminal: it lasts only while open, only one runs at a time, and SSHerif returns when ssh exits."),
				ht("keychain", "Optional. Stores passwords and credentials in the OS keychain or a Secret Service provider."),
				ht("terminal", "A terminal with alternate-screen support. Mouse support varies by terminal."),
			},
		},
		{
			title: "Browsing",
			items: []helpItem{
				hk(moveKey, "Move the cursor up and down."),
				hk("pgup/pgdn", "Move one page up or down in long lists."),
				hk("Enter", "Open the selected group or connect to the selected server."),
				hk(foregroundKey, "Connect to the selected server with foreground ssh, bypassing tmux even when it is available."),
				hk(upKey, "Go up one group. Esc also goes back, and quits when you are already at the top level."),
				hk(searchKey, searchHint),
				hk(tagsKey, "Filter by tags. When several tags are selected, a server must match all of them."),
				hk(refreshKey, "Refresh the reachability status."),
				hk(reloadKey, "Reload the config from disk, picking up outside edits."),
				hk(quitKey, "Quit SSHerif (Ctrl+C also works). If sessions are running, you can keep them or kill them."),
				hn("The mouse works too: click a row to select it, click the selected row to open or connect, and scroll with the wheel."),
				hn("Local shell is a built-in top-level row: Enter opens a local tmux shell on this machine (your $SHELL in your home directory, no SSH); Ctrl+Y can target it with AI. Normal session pickers, attach/detach, and audit rules apply."),
				hn(func() string {
					if typeToSearch {
						return fmt.Sprintf("Typing a printable character in the branch list starts a search; %s or / opens an empty search.", searchKey)
					}
					return fmt.Sprintf("Press %s or / to search. Type to search is off unless enabled in Settings.", searchKey)
				}()),
			},
		},
		{
			title: "Managing servers",
			items: []helpItem{
				hk(key(m.keys.AddServer), "Add a server at the current location, including the top level."),
				hk(key(m.keys.AddGroup), "Add a group at the current location."),
				hk(key(m.keys.Edit), "Edit the selected server or group."),
				hk(key(m.keys.Delete), "Delete the selected server or group. Del also deletes."),
				hk(key(m.keys.ImportHosts), "Import hosts from ~/.ssh/known_hosts and ~/.ssh/config into the current location."),
				hk(key(m.keys.Password), "Set or replace the selected server's password (stored in the OS keychain)."),
				hk(key(m.keys.Credentials), "Manage saved username/password pairs that multiple servers can use."),
				hn("Deleting a group also deletes every server and subgroup inside it."),
				hn("To move a server, edit it and change its Group field."),
			},
		},
		{
			title: "Forms and pickers",
			items: []helpItem{
				hk(key(m.keys.Save), "Save the current form."),
				hk("Esc", "Cancel and close the form."),
				hk("tab", "Move to the next field."),
				hk("shift+tab", "Move to the previous field."),
				hk("enter", "On Group or Credential, open a picker; otherwise move to the next field."),
				hk("←/→", "Change a selectable field, such as the auth method, session mode, key style, or type to search."),
				hk(key(m.keys.BrowseKeys), "Browse SSH key files when the key path field is focused."),
				hk("space", "Toggle a selection in the tag or host picker."),
				hk(key(m.keys.Clear), "Clear all selected tags in the tag picker."),
				hn("For password auth, leave the password blank to be prompted at login; the username is still saved."),
				hn("Changes are written only on save. Closing a changed form asks whether to save, keep editing, or discard."),
			},
		},
		{
			title: "Live sessions (tmux)",
			items: []helpItem{
				hp("With tmux, SSHerif runs each connection in a separate tmux server, so sessions keep running while you work in SSHerif. These keys work in SSHerif's screens, not inside the session."),
				hk(key(m.keys.Sessions), "Open the Sessions screen to attach, kill, or refresh live sessions."),
				hk(key(m.keys.Kill), "In the Sessions screen, kill the selected session."),
				hn("If a server already has live sessions, opening it shows a picker: choose an existing session or New session, Enter to confirm, Esc cancels."),
				hn("Detaching from a session started on the command line opens the SSHerif TUI instead of returning to the shell."),
			},
		},
		{
			title: "AI assistant (experimental)",
			items: aiItems,
		},
		{
			title: "While connected (tmux)",
			items: []helpItem{
				hp("These keys work inside the live SSH session."),
				hk("Ctrl+]", "Detach and return to SSHerif; the session keeps running."),
				hk("Ctrl+b d", "The usual tmux detach sequence works too."),
				hk("exit", "Type exit or Ctrl+D to disconnect and end the SSH session instead of detaching."),
				hn(fmt.Sprintf("To reattach, open the Sessions screen (%s). The tmux status bar shows the detach and disconnect keys while you are attached.", sessionsKey)),
			},
		},
		{
			title: "Settings and binaries",
			items: []helpItem{
				hk(settingsKey, "Open Settings to choose the key style, type to search, session mode, AI endpoint/audit settings, and the ssh and tmux executables. Changes apply immediately and are saved."),
				ht("Auto", "Use tmux when it is installed. Otherwise connections use foreground ssh."),
				ht("Always", "Use tmux only. If tmux is missing, connecting shows an error."),
				ht("Never", "Always use foreground ssh. There is no detach; SSHerif returns when ssh exits."),
				hn("On Windows tmux is unavailable, so Auto behaves like Never."),
				hn("Warning: AI features are experimental. AI can propose and run commands that change or delete data; review every command carefully before approving."),
				hn("A bare name such as ssh is looked up in PATH; a path may use ~, $VAR, or be relative to the config file. Leave it blank to use the default."),
				hn("Each field takes one executable. Put extra SSH options in ~/.ssh/config; SSHerif passes OpenSSH-compatible flags such as -p, -i, and -o IdentitiesOnly=yes."),
			},
		},
		{
			title: "Files and data",
			items: []helpItem{
				ht("Config", m.cfgPath),
				ht("CLI", "ssherif servers, groups, and sessions manage bookmarks and live connections from a shell; run ssherif help for details."),
				hn("Passwords are stored in the OS keychain; the JSON config only holds references. Saved credentials (C) can be shared by many servers. The AI API key uses the aiKeyRef reference, e.g. ai:api-key."),
				ht("AI audit log", m.aiAuditLogPath()),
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
