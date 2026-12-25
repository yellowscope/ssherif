package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"ssherif/internal/config"
	"ssherif/internal/credentials"
	"ssherif/internal/probe"
	"ssherif/internal/session"
	"ssherif/internal/ssh"
	"ssherif/internal/ui"
	"ssherif/internal/version"
)

func main() {
	store := credentials.KeyringStore{}
	if credentials.IsAskpass() {
		os.Exit(credentials.RunAskpass(store))
	}
	os.Exit(run(os.Args[1:], store))
}

func run(args []string, store credentials.Store) int {
	if len(args) > 0 {
		switch args[0] {
		case "secret":
			return runSecret(args[1:], store)
		case "servers":
			return runServers(args[1:], store)
		case "groups":
			return runGroups(args[1:])
		case "sessions":
			return runSessions(args[1:])
		case "config":
			return runConfig(args[1:], store)
		case "update":
			return runUpdate(args[1:])
		case "help":
			printUsage()
			return 0
		case "version", "--version", "-version":
			fmt.Println("SSHerif", version.Version)
			return 0
		}
	}

	if opts, handled, err := parseConnect(args); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, "ssherif:", err)
			return 2
		}
		if opts.Help {
			printUsage()
			return 0
		}
		return runConnect(opts, store)
	}

	fs := flag.NewFlagSet("ssherif", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = printUsage
	configFlag := fs.String("config", "", "path to config file")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "ssherif: unexpected argument(s): %s\n", strings.Join(fs.Args(), " "))
		fmt.Fprintln(os.Stderr, "Try 'ssherif help'.")
		return 2
	}

	cfgPath, err := config.ResolvePath(*configFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	cfg, created, err := config.Load(cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}

	timeout := time.Duration(cfg.Settings.ProbeTimeoutMS) * time.Millisecond
	prober := probe.New(timeout, cfg.Settings.ProbeConcurrency)
	model := ui.New(ui.Options{
		Config:     cfg,
		ConfigPath: cfgPath,
		Created:    created,
		Store:      store,
		Prober:     prober,
		Builder:    ssh.NewBuilder(cfg.Settings.SSHBinary, cfgPath),
		Sessions:   session.Discover(cfg.Settings.TmuxBinary, cfgPath, cfg.Settings.SessionSocket),
	})

	if _, err := tea.NewProgram(model).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	return 0
}

func printUsage() {
	fmt.Fprintf(os.Stdout, `SSHerif %s — SSH bookmark TUI

Usage:
  ssherif                       open the interactive TUI
  ssherif [--config path]       open the TUI with a custom config
  ssherif [options] [user@]host
  ssherif servers [list]
  ssherif servers add [options] [user@]host
  ssherif servers connect <server> [--tmux|--foreground]
  ssherif groups [list]
  ssherif groups add <A/B/C> [--tags a,b]
  ssherif sessions [list]
  ssherif sessions attach <session-name|server-id|index>
  ssherif secret set <ref> [--stdin]
  ssherif secret check <ref>
  ssherif secret delete <ref>
  ssherif config export [--config path] [file|-]
  ssherif config import [--config path] [--replace] [--settings] [file|-]
  ssherif config backup [--config path]
  ssherif config backups [--config path]
  ssherif config revert [--config path] [backup]
  ssherif config help
  ssherif update
  ssherif help
  ssherif version

Connect options:
  -i, --identity path   private key file
  -p, --port port       SSH port
  -l, --user user       username (overrides user@host)
      --save            save the connection if it is not already saved
      --group A/B       group path for --save (default: Saved)
      --tmux            force tmux when available
      --foreground      force foreground ssh

Server add options:
  -i, --identity path   private key file
  -p, --port port       SSH port
  -l, --user user       username
      --name name       display name (default: host)
      --group A/B       group path (default: top level)
      --tags a,b        comma-separated tags
      --description text

Config path resolution:
  --config, then SSHERIF_CONFIG, then the OS user config directory.
  The default is usually:
    Linux:   ~/.config/ssherif/config.json
    macOS:   ~/Library/Application Support/ssherif/config.json
    Windows: %%AppData%%\ssherif\config.json

TUI keys:
  arrows / j k       move
  enter              open group or connect
  left / h / backspace  go up
  /                  search all servers
  t                  filter by tags
  a / g              add server / group
  i                  import hosts from ~/.ssh
  e / d              edit / delete
  p                  set or rotate password in the keychain
  C                  manage saved credentials
  r / R              refresh status / reload config
  s                  live sessions (attach / kill)
  S                  settings (SSH and tmux binaries)
  ctrl+]             detach a live session (keeps it running); exit ends it
  ?                  manual and key reference
  q                  quit

Mouse:
  click              select a row; click again to open/connect
  wheel              move through lists
`, version.Version)
}

func runSecret(args []string, store credentials.Store) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: ssherif secret <set|check|delete> <ref>")
		return 2
	}
	switch args[0] {
	case "set":
		return secretSet(args[1:], store)
	case "check":
		return secretCheck(args[1:], store)
	case "delete":
		return secretDelete(args[1:], store)
	default:
		fmt.Fprintf(os.Stderr, "unknown secret command %q\n", args[0])
		return 2
	}
}

func secretSet(args []string, store credentials.Store) int {
	useStdin := false
	var ref string
	for _, arg := range args {
		if arg == "--stdin" {
			useStdin = true
			continue
		}
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(os.Stderr, "unknown flag %q\n", arg)
			return 2
		}
		if ref == "" {
			ref = arg
			continue
		}
		fmt.Fprintln(os.Stderr, "too many arguments")
		return 2
	}
	if ref == "" {
		fmt.Fprintln(os.Stderr, "usage: ssherif secret set <ref> [--stdin]")
		return 2
	}

	var secret string
	if useStdin {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ssherif:", err)
			return 1
		}
		secret = strings.TrimRight(string(data), "\r\n")
		if secret == "" {
			fmt.Fprintln(os.Stderr, "ssherif: refusing to store an empty secret")
			return 1
		}
	} else {
		value, err := credentials.PromptTwice("Password: ", "Repeat password: ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "ssherif:", err)
			return 1
		}
		secret = value
	}
	if secret == "" {
		fmt.Fprintln(os.Stderr, "ssherif: refusing to store an empty secret")
		return 1
	}
	if err := store.Set(ref, secret); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	fmt.Fprintf(os.Stdout, "Stored secret %q in the OS keychain.\n", ref)
	return 0
}

func secretCheck(args []string, store credentials.Store) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: ssherif secret check <ref>")
		return 2
	}
	if _, err := store.Get(args[0]); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	fmt.Fprintln(os.Stdout, "Secret found.")
	return 0
}

func secretDelete(args []string, store credentials.Store) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: ssherif secret delete <ref>")
		return 2
	}
	if err := store.Delete(args[0]); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	fmt.Fprintln(os.Stdout, "Secret deleted.")
	return 0
}
