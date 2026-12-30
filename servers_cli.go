package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"ssherif/internal/config"
	"ssherif/internal/credentials"
	"ssherif/internal/ssh"
)

func runServers(args []string, store credentials.Store) int {
	if len(args) == 0 {
		return serversList(nil)
	}
	switch args[0] {
	case "list":
		return serversList(args[1:])
	case "add":
		return serversAdd(args[1:])
	case "connect":
		return serversConnect(args[1:], store)
	}
	if strings.HasPrefix(args[0], "-") {
		return serversList(args)
	}
	fmt.Fprintf(os.Stderr, "ssherif: unknown servers command %q\n", args[0])
	return 2
}

func serversList(args []string) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{"--config": "config"},
		map[string]string{"-h": "help", "--help": "help"},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printServersUsage()
		return 0
	}
	if len(positionals) > 0 {
		fmt.Fprintf(os.Stderr, "ssherif: unexpected argument %q\n", positionals[0])
		return 2
	}
	_, cfg, err := loadCLIConfig(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	refs := cfg.AllServersSorted()
	if len(refs) == 0 {
		fmt.Fprintln(os.Stdout, "No saved servers.")
		return 0
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "#\tNAME\tID\tTARGET\tGROUP")
	for i, ref := range refs {
		name := strings.TrimSpace(ref.Server.DisplayName)
		if name == "" {
			name = ref.Server.Host
		}
		group := ref.BreadcrumbString()
		if group == "" {
			group = "(top level)"
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n", i+1, name, ref.Server.ID, formatServerTarget(ref.Server), group)
	}
	if err := w.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	return 0
}

func serversAdd(args []string) int {
	values, flags, provided, positionals, err := parseOptions(args,
		map[string]string{
			"--config":      "config",
			"-i":            "identity",
			"--identity":    "identity",
			"-p":            "port",
			"--port":        "port",
			"-l":            "user",
			"--user":        "user",
			"--name":        "name",
			"--group":       "group",
			"--tags":        "tags",
			"--description": "description",
		},
		map[string]string{"-h": "help", "--help": "help"},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printServersUsage()
		return 0
	}
	if len(positionals) != 1 {
		fmt.Fprintln(os.Stderr, "usage: ssherif servers add [options] [user@]host")
		return 2
	}

	username, host, err := parseTarget(positionals[0], values["user"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	port := config.DefaultSSHPort
	if provided["port"] {
		port, err = parsePort(values["port"])
		if err != nil {
			fmt.Fprintln(os.Stderr, "ssherif:", err)
			return 2
		}
	}
	identity, err := resolveIdentity(values["identity"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	displayName := strings.TrimSpace(values["name"])
	if displayName == "" {
		displayName = host
	}
	description := strings.TrimSpace(values["description"])
	tags := parseTags(values["tags"])

	cfgPath, cfg, err := loadCLIConfig(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	if ref, ok := findExactServer(cfg, host, port, username); ok {
		name := strings.TrimSpace(ref.Server.DisplayName)
		if name == "" {
			name = ref.Server.Host
		}
		fmt.Fprintf(os.Stderr, "ssherif: server %s already exists as %q (%s).\n", targetWithPort(username, host, port), name, ref.Server.ID)
		return 1
	}

	loc, err := resolveGroupPath(cfg, values["group"], true)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	server := config.Server{
		ID:          cfg.NewServerID(displayName),
		DisplayName: displayName,
		Host:        host,
		Port:        port,
		Username:    username,
		KeyPath:     identity,
		Description: description,
		Tags:        tags,
	}
	if err := cfg.AddServer(loc.Path, server); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif: add server:", err)
		return 1
	}
	if _, err := cfg.Normalize(); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif: normalize config:", err)
		return 1
	}
	if err := cfg.Validate(); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif: validate config:", err)
		return 1
	}
	if err := cfg.Save(cfgPath); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	fmt.Fprintf(os.Stdout, "Added server %q (%s) to %s.\n", server.DisplayName, server.ID, groupPathLabel(loc.Breadcrumb))
	return 0
}

func serversConnect(args []string, store credentials.Store) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{"--config": "config"},
		map[string]string{
			"-h":           "help",
			"--help":       "help",
			"--tmux":       "tmux",
			"--foreground": "foreground",
		},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printServersUsage()
		return 0
	}
	if flags["tmux"] && flags["foreground"] {
		fmt.Fprintln(os.Stderr, "ssherif: --tmux and --foreground cannot be used together")
		return 2
	}
	if len(positionals) != 1 {
		fmt.Fprintln(os.Stderr, "usage: ssherif servers connect <server> [--tmux|--foreground]")
		return 2
	}

	cfgPath, cfg, err := loadCLIConfig(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	ref, err := resolveSavedServer(cfg, positionals[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	server, err := cfg.ResolveAuth(ref.Server)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	server = withAvailablePassword(server, store)

	builder := ssh.NewBuilder(cfg.Settings.SSHBinary, cfgPath)
	if builder.Err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", builder.Err)
		return 1
	}
	cmd, err := builder.Command(server, cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif: could not build ssh command:", err)
		return 1
	}
	label := strings.TrimSpace(server.DisplayName)
	if label == "" {
		label = server.Host
	}
	return runSSH(cfg, cfgPath, server, cmd, label, flags["tmux"], flags["foreground"], store)
}

func resolveSavedServer(cfg *config.Config, arg string) (config.ServerRef, error) {
	arg = strings.TrimSpace(arg)
	refs := cfg.AllServersSorted()
	if index, err := strconv.Atoi(arg); err == nil {
		if index < 1 || index > len(refs) {
			return config.ServerRef{}, fmt.Errorf("server index %d is out of range (1-%d)", index, len(refs))
		}
		return refs[index-1], nil
	}
	if ref, ok := cfg.FindServerByID(arg); ok {
		return ref, nil
	}

	var matches []config.ServerRef
	for _, ref := range refs {
		if strings.EqualFold(strings.TrimSpace(ref.Server.DisplayName), arg) {
			matches = append(matches, ref)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return config.ServerRef{}, fmt.Errorf("server %q not found; run 'ssherif servers' to list saved servers", arg)
	default:
		ids := make([]string, 0, len(matches))
		for _, ref := range matches {
			ids = append(ids, ref.Server.ID)
		}
		return config.ServerRef{}, fmt.Errorf("server name %q is ambiguous (%s); use an ID or index", arg, strings.Join(ids, ", "))
	}
}

func formatServerTarget(server config.Server) string {
	return targetWithPort(strings.TrimSpace(server.Username), strings.TrimSpace(server.Host), server.EffectivePort())
}

func targetWithPort(username, host string, port int) string {
	target := host
	if username != "" {
		target = username + "@" + host
	}
	if port != config.DefaultSSHPort {
		target += ":" + strconv.Itoa(port)
	}
	return target
}

func printServersUsage() {
	fmt.Fprint(os.Stdout, `Usage:
  ssherif servers [list]
  ssherif servers add [options] [user@]host
  ssherif servers connect <server> [--tmux|--foreground]

Options for add:
  -i, --identity <path>   private key file
  -p, --port <port>       SSH port
  -l, --user <user>       username
      --name <name>       display name (default: host)
      --group <A/B>       group path (default: top level)
      --tags <a,b>        comma-separated tags
      --description <text>
      --config <path>
`)
}
