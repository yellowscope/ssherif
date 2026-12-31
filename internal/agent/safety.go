package agent

import (
	"path"
	"strings"
)

// CommandInfo summarizes the local safety classification of a shell command.
type CommandInfo struct {
	ReadOnly    bool
	Destructive bool
	Reason      string
}

// ClassifyCommand conservatively decides whether a command is clearly
// read-only. Anything not on the small allowlist needs user approval, and
// destructive patterns are flagged separately so the UI can warn loudly.
func ClassifyCommand(command string) CommandInfo {
	command = strings.TrimSpace(command)
	if command == "" {
		return CommandInfo{Reason: "empty command"}
	}
	destructive, reason := isDestructive(command)
	if destructive {
		return CommandInfo{Destructive: true, Reason: reason}
	}
	segments, ok := splitSegments(command)
	if !ok || len(segments) == 0 {
		return CommandInfo{Reason: "shell operators or syntax require approval"}
	}
	for _, seg := range segments {
		fields, ok := splitFields(seg)
		if !ok || len(fields) == 0 {
			return CommandInfo{Reason: "could not parse command safely"}
		}
		name := strings.ToLower(path.Base(fields[0]))
		check, allowed := readOnlyCommands[name]
		if !allowed || !check(fields[1:]) {
			return CommandInfo{Reason: "not on the read-only allowlist"}
		}
	}
	return CommandInfo{ReadOnly: true, Reason: "read-only command"}
}

type argCheck func(args []string) bool

var readOnlyCommands = map[string]argCheck{
	"ls":         anyArgs,
	"ll":         anyArgs,
	"cat":        anyArgs,
	"head":       anyArgs,
	"tail":       anyArgs,
	"pwd":        anyArgs,
	"wc":         anyArgs,
	"grep":       anyArgs,
	"egrep":      anyArgs,
	"fgrep":      anyArgs,
	"rg":         checkRG,
	"df":         anyArgs,
	"du":         anyArgs,
	"free":       anyArgs,
	"uptime":     anyArgs,
	"whoami":     anyArgs,
	"id":         anyArgs,
	"uname":      anyArgs,
	"stat":       anyArgs,
	"file":       anyArgs,
	"hostname":   checkHostname,
	"ps":         anyArgs,
	"pgrep":      anyArgs,
	"ss":         anyArgs,
	"netstat":    anyArgs,
	"echo":       anyArgs,
	"printf":     anyArgs,
	"w":          anyArgs,
	"who":        anyArgs,
	"last":       anyArgs,
	"which":      anyArgs,
	"whereis":    anyArgs,
	"sort":       checkSort,
	"uniq":       anyArgs,
	"cut":        anyArgs,
	"tr":         anyArgs,
	"readlink":   anyArgs,
	"realpath":   anyArgs,
	"dirname":    anyArgs,
	"basename":   anyArgs,
	"date":       checkDate,
	"find":       checkFind,
	"ip":         checkIP,
	"systemctl":  checkSystemctl,
	"journalctl": checkJournalctl,
	"docker":     checkDocker,
}

func anyArgs([]string) bool { return true }

func checkSort(args []string) bool {
	for _, arg := range args {
		if arg == "-o" || strings.HasPrefix(arg, "--output") || strings.HasPrefix(arg, "-o") {
			return false
		}
		if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(strings.TrimPrefix(arg, "-"), "o") {
			return false
		}
	}
	return true
}

func checkDate(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-d" || arg == "--date":
			i++
			if i >= len(args) {
				return false
			}
		case strings.HasPrefix(arg, "--date="):
		case arg == "-u" || arg == "-R" || strings.HasPrefix(arg, "--rfc-3339") || strings.HasPrefix(arg, "--iso-8601") || strings.HasPrefix(arg, "-I") || strings.HasPrefix(arg, "+"):
		default:
			return false
		}
	}
	return true
}

func checkHostname(args []string) bool {
	if len(args) > 1 {
		return false
	}
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "-f", "-s", "-d", "-i", "-I", "--fqdn", "--short", "--domain", "--ip-address", "--all-ip-addresses":
		return true
	}
	return false
}

func checkFind(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "-delete", "-exec", "-execdir", "-ok", "-okdir", "-fls", "-fprint", "-fprint0", "-fprintf":
			return false
		}
	}
	return true
}

func checkRG(args []string) bool {
	for _, arg := range args {
		if arg == "--pre" || strings.HasPrefix(arg, "--pre=") || arg == "--pre-glob" || strings.HasPrefix(arg, "--pre-glob=") {
			return false
		}
	}
	return true
}

func checkIP(args []string) bool {
	sub := ""
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		sub = strings.ToLower(arg)
		break
	}
	switch sub {
	case "", "a", "addr", "address", "r", "route", "l", "link", "n", "neigh", "neighbour":
	default:
		return false
	}
	for _, arg := range args {
		switch strings.ToLower(arg) {
		case "set", "add", "del", "delete", "change", "replace", "flush", "up", "down", "append":
			return false
		}
	}
	return true
}

func checkSystemctl(args []string) bool {
	sub := ""
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		sub = strings.ToLower(arg)
		break
	}
	switch sub {
	case "status", "show", "list-units", "list-timers", "is-active", "is-enabled", "is-failed", "list-sockets", "list-jobs":
		return true
	}
	return false
}

func checkJournalctl(args []string) bool {
	for _, arg := range args {
		lower := strings.ToLower(arg)
		for _, bad := range []string{"--vacuum", "--rotate", "--flush", "--sync", "--relinquish-var", "--smart-relinquish-var", "--setup-keys"} {
			if strings.HasPrefix(lower, bad) {
				return false
			}
		}
	}
	return true
}

func checkDocker(args []string) bool {
	var words []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		words = append(words, strings.ToLower(arg))
	}
	if len(words) == 0 {
		return false
	}
	switch words[0] {
	case "ps", "images", "logs", "inspect", "info", "version":
		return true
	case "volume":
		return len(words) >= 2 && (words[1] == "ls" || words[1] == "list" || words[1] == "inspect")
	case "image":
		return len(words) >= 2 && (words[1] == "ls" || words[1] == "list" || words[1] == "inspect")
	case "system":
		return len(words) >= 2 && words[1] == "df"
	}
	return false
}

func isDestructive(command string) (bool, string) {
	lower := strings.ToLower(strings.TrimSpace(command))
	patterns := []struct {
		needle string
		reason string
	}{
		{"rm -rf", "destructive rm command"},
		{"rm -fr", "destructive rm command"},
		{"mkfs", "filesystem creation command"},
		{"dd if=", "raw disk write command"},
		{"dd of=", "raw disk write command"},
		{"wipefs", "disk wipe command"},
		{"shutdown", "system shutdown command"},
		{"reboot", "system reboot command"},
		{"poweroff", "system poweroff command"},
		{"halt", "system halt command"},
		{":(){", "fork bomb pattern"},
		{"chmod -r", "recursive permission change"},
		{"chown -r", "recursive ownership change"},
		{"crontab -r", "crontab removal"},
		{"truncate", "file truncation command"},
		{"-delete", "find delete action"},
		{"-exec", "find exec action"},
		{"> /dev/", "raw device redirection"},
		{"of=/dev/", "raw device write"},
	}
	for _, pattern := range patterns {
		if strings.Contains(lower, pattern.needle) {
			return true, pattern.reason
		}
	}
	for _, seg := range destroySegments(lower) {
		if len(seg) == 0 {
			continue
		}
		base := path.Base(seg[0])
		switch base {
		case "rm", "rmdir", "shred", "fdisk", "parted", "cfdisk", "sgdisk", "killall", "pkill", "userdel", "groupdel":
			return true, "destructive command " + base
		case "systemctl":
			for _, w := range seg[1:] {
				switch w {
				case "stop", "restart", "disable", "mask", "kill", "poweroff", "reboot":
					return true, "systemctl " + w
				}
			}
		case "docker":
			for _, w := range seg[1:] {
				switch w {
				case "rm", "rmi", "prune", "run", "exec", "stop", "kill":
					return true, "docker " + w
				}
			}
		case "git":
			joined := " " + strings.Join(seg[1:], " ")
			if strings.Contains(joined, " reset --hard") || strings.Contains(joined, " clean -f") {
				return true, "destructive git command"
			}
		}
	}
	return false, ""
}

// destroySegments is a forgiving splitter used only for destructive flagging.
func destroySegments(command string) [][]string {
	parts := strings.FieldsFunc(command, func(r rune) bool {
		return r == ';' || r == '|' || r == '&' || r == '\n'
	})
	out := make([][]string, 0, len(parts))
	for _, part := range parts {
		fields := strings.Fields(strings.ReplaceAll(part, "(", " "))
		if len(fields) > 0 {
			fields[0] = strings.Trim(fields[0], `"'`)
			out = append(out, fields)
		}
	}
	return out
}

// splitSegments splits a command on unquoted shell separators and rejects
// redirections, command substitution, background jobs, and grouping.
func splitSegments(command string) ([]string, bool) {
	if strings.Contains(command, "`") || strings.Contains(command, "$(") {
		return nil, false
	}
	var segments []string
	var cur strings.Builder
	var quote rune
	escaped := false
	flush := func() bool {
		seg := strings.TrimSpace(cur.String())
		cur.Reset()
		if seg != "" {
			segments = append(segments, seg)
		}
		return true
	}
	runes := []rune(command)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' {
			cur.WriteRune(r)
			escaped = true
			continue
		}
		if quote != 0 {
			cur.WriteRune(r)
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
			cur.WriteRune(r)
		case ';':
			flush()
		case '|':
			if i+1 < len(runes) && runes[i+1] == '|' {
				i++
			}
			flush()
		case '&':
			if i+1 < len(runes) && runes[i+1] == '&' {
				i++
				flush()
				continue
			}
			return nil, false

		case '>', '<', '(', ')':
			return nil, false
		default:
			if r == 0 || r == '\n' || r == '\r' {
				return nil, false
			}
			cur.WriteRune(r)
		}
	}
	if quote != 0 || escaped {
		return nil, false
	}
	flush()
	return segments, true
}

// splitFields performs minimal POSIX-style field splitting, honoring single
// and double quotes. It does not expand variables or globs.
func splitFields(segment string) ([]string, bool) {
	var fields []string
	var cur strings.Builder
	var quote rune
	escaped := false
	started := false
	flush := func() {
		if started {
			fields = append(fields, cur.String())
			cur.Reset()
			started = false
		}
	}
	for _, r := range segment {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			started = true
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			started = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
				continue
			}
			if r == '\n' || r == '\r' || r == 0 {
				return nil, false
			}
			cur.WriteRune(r)
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
			started = true
		case ' ', '\t':
			flush()
		default:
			if r == '\n' || r == '\r' || r == 0 {
				return nil, false
			}
			cur.WriteRune(r)
			started = true
		}
	}
	if quote != 0 || escaped {
		return nil, false
	}
	flush()
	return fields, true
}
