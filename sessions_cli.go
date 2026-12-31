package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"ssherif/internal/credentials"
	"ssherif/internal/session"
)

func runSessions(args []string, store credentials.Store) int {
	if len(args) == 0 {
		return sessionsList(nil)
	}
	switch args[0] {
	case "list":
		return sessionsList(args[1:])
	case "attach":
		return sessionsAttach(args[1:], store)
	}
	if strings.HasPrefix(args[0], "-") {
		return sessionsList(args)
	}
	fmt.Fprintf(os.Stderr, "ssherif: unknown sessions command %q\n", args[0])
	return 2
}

func sessionsList(args []string) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{"--config": "config"},
		map[string]string{"-h": "help", "--help": "help"},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printSessionsUsage()
		return 0
	}
	if len(positionals) > 0 {
		fmt.Fprintf(os.Stderr, "ssherif: unexpected argument %q\n", positionals[0])
		return 2
	}
	cfgPath, cfg, err := loadCLIConfig(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	mgr := session.Discover(cfg.Settings.TmuxBinary, cfgPath, cfg.Settings.SessionSocket)
	if !mgr.Available() {
		fmt.Fprintf(os.Stderr, "ssherif: tmux unavailable: %v\n", mgr.Err)
		return 1
	}
	infos, err := mgr.List()
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif: could not list sessions:", err)
		return 1
	}
	if len(infos) == 0 {
		fmt.Fprintln(os.Stdout, "No live sessions.")
		return 0
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "#\tNAME\tLABEL\tTARGET\tSTATE\tAGE")
	for i, info := range infos {
		state := "detached"
		if info.Attached {
			state = "attached"
		}
		target := info.Target
		if target == "" {
			target = "-"
		}
		label := info.DisplayName()
		if info.IsLocal() {
			label += " [local]"
		}
		if info.IsAI() {
			label += " [AI]"
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\n", i+1, info.Name, label, target, state, formatSessionAge(info.Created))
	}
	if err := w.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	return 0
}

func sessionsAttach(args []string, store credentials.Store) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{"--config": "config"},
		map[string]string{"-h": "help", "--help": "help"},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printSessionsUsage()
		return 0
	}
	if len(positionals) != 1 {
		fmt.Fprintln(os.Stderr, "usage: ssherif sessions attach <session-name|server-id|index>")
		return 2
	}
	cfgPath, cfg, err := loadCLIConfig(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	mgr := session.Discover(cfg.Settings.TmuxBinary, cfgPath, cfg.Settings.SessionSocket)
	if !mgr.Available() {
		fmt.Fprintf(os.Stderr, "ssherif: tmux unavailable: %v\n", mgr.Err)
		return 1
	}
	infos, err := mgr.List()
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif: could not list sessions:", err)
		return 1
	}
	if len(infos) == 0 {
		fmt.Fprintln(os.Stderr, "ssherif: no live sessions")
		return 1
	}
	info, err := resolveSessionTarget(infos, positionals[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	attach, err := mgr.AttachCmd(info.Name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	code := runProcess(attach)
	return finishCLIAttach(mgr, info.Name, info.DisplayName(), cfg, cfgPath, store, code)
}

func resolveSessionTarget(infos []session.Info, arg string) (session.Info, error) {
	arg = strings.TrimSpace(arg)
	if index, err := strconv.Atoi(arg); err == nil {
		if index < 1 || index > len(infos) {
			return session.Info{}, fmt.Errorf("session index %d is out of range (1-%d)", index, len(infos))
		}
		return infos[index-1], nil
	}
	for _, info := range infos {
		if info.Name == arg {
			return info, nil
		}
	}
	for _, info := range infos {
		if info.ServerID == arg {
			return info, nil
		}
	}

	names := make([]string, 0, len(infos))
	for _, info := range infos {
		names = append(names, info.Name)
	}
	return session.Info{}, fmt.Errorf("session %q not found (available: %s)", arg, strings.Join(names, ", "))
}

func formatSessionAge(created time.Time) string {
	if created.IsZero() {
		return "-"
	}
	age := time.Since(created)
	if age < 0 {
		return "just now"
	}
	switch {
	case age < time.Minute:
		return "just now"
	case age < time.Hour:
		return fmt.Sprintf("%dm ago", int(age.Minutes()))
	case age < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(age.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(age.Hours()/24))
	}
}

func printSessionsUsage() {
	fmt.Fprint(os.Stdout, `Usage:
  ssherif sessions [list]
  ssherif sessions attach <session-name|server-id|index>

Sessions are the tmux sessions managed by SSHerif. Ctrl+] detaches.
  --config <path>   path to config file
`)
}
