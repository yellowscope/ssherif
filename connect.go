package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"ssherif/internal/config"
	"ssherif/internal/credentials"
	"ssherif/internal/session"
	"ssherif/internal/ssh"
)

type connectOptions struct {
	ConfigPath string
	Target     string
	Identity   string
	Port       int
	User       string
	Save       bool
	Group      string
	ForceTmux  bool
	Foreground bool
	Help       bool
}

func parseConnect(args []string) (connectOptions, bool, error) {
	values, flags, provided, positionals, err := parseOptions(args,
		map[string]string{
			"--config":   "config",
			"-i":         "identity",
			"--identity": "identity",
			"-p":         "port",
			"--port":     "port",
			"-l":         "user",
			"--user":     "user",
			"--group":    "group",
		},
		map[string]string{
			"-h":           "help",
			"--help":       "help",
			"--save":       "save",
			"--tmux":       "tmux",
			"--foreground": "foreground",
		},
	)
	if err != nil {
		return connectOptions{}, true, err
	}
	if len(positionals) == 0 {
		return connectOptions{}, false, nil
	}
	if len(positionals) > 1 {
		return connectOptions{}, true, fmt.Errorf("unexpected argument %q", positionals[1])
	}

	opts := connectOptions{
		ConfigPath: values["config"],
		Target:     positionals[0],
		Identity:   values["identity"],
		User:       values["user"],
		Save:       flags["save"],
		Group:      values["group"],
		ForceTmux:  flags["tmux"],
		Foreground: flags["foreground"],
		Help:       flags["help"],
	}
	if provided["port"] {
		port, err := parsePort(values["port"])
		if err != nil {
			return opts, true, err
		}
		opts.Port = port
	}
	if opts.ForceTmux && opts.Foreground {
		return opts, true, fmt.Errorf("--tmux and --foreground cannot be used together")
	}
	return opts, true, nil
}

func runConnect(opts connectOptions, store credentials.Store) int {
	cfgPath, err := config.ResolvePath(opts.ConfigPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	cfg, _, err := config.Load(cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}

	username, host, err := parseTarget(opts.Target, opts.User)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	port := config.DefaultSSHPort
	if opts.Port != 0 {
		port = opts.Port
	}
	identity, err := resolveIdentity(opts.Identity)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}

	server, existing, err := prepareAdhocServer(cfg, cfgPath, host, port, username, identity, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	if existing && opts.Save {
		fmt.Fprintf(os.Stdout, "Server %q is already saved as %q; it was not modified.\n", server.Target(), server.DisplayName)
		if strings.TrimSpace(opts.Group) != "" {
			fmt.Fprintln(os.Stderr, "ssherif: --group is ignored because the server is already saved.")
		}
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
		label = host
	}
	return runSSH(cfg, cfgPath, server, cmd, label, opts.ForceTmux, opts.Foreground, store)
}

// prepareAdhocServer reuses a saved server when one matches. When save is set
// and there is no match, it creates the bookmark. Existing bookmarks are never
// modified.
func prepareAdhocServer(cfg *config.Config, cfgPath, host string, port int, username, identity string, opts connectOptions) (config.Server, bool, error) {
	if ref, ok := findReusableServer(cfg, host, port, username); ok {
		server, err := cfg.ResolveAuth(ref.Server)
		if err != nil {
			return config.Server{}, false, fmt.Errorf("saved credential not found: %w", err)
		}
		if username != "" {
			server.Username = username
		}
		if identity != "" {
			server.KeyPath = identity
		}
		if opts.Port != 0 {
			server.Port = opts.Port
		}
		if strings.TrimSpace(server.DisplayName) == "" {
			server.DisplayName = host
		}
		return server, true, nil
	}

	server := config.Server{
		ID:          adhocServerID(username, host),
		DisplayName: host,
		Host:        host,
		Port:        port,
		Username:    username,
		KeyPath:     identity,
	}
	if !opts.Save {
		return server, false, nil
	}

	group := strings.TrimSpace(opts.Group)
	if group == "" {
		group = "Saved"
	}
	loc, err := resolveGroupPath(cfg, group, true)
	if err != nil {
		return config.Server{}, false, err
	}
	server.ID = cfg.NewServerID(server.DisplayName)
	if err := cfg.AddServer(loc.Path, server); err != nil {
		return config.Server{}, false, fmt.Errorf("add server: %w", err)
	}
	if _, err := cfg.Normalize(); err != nil {
		return config.Server{}, false, fmt.Errorf("normalize config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return config.Server{}, false, fmt.Errorf("validate config: %w", err)
	}
	if err := cfg.Save(cfgPath); err != nil {
		return config.Server{}, false, err
	}
	fmt.Fprintf(os.Stdout, "Added server %q (%s) to %s.\n", server.DisplayName, server.ID, groupPathLabel(loc.Breadcrumb))
	return server, false, nil
}

func resolveIdentity(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve working directory: %w", err)
	}
	return ssh.ExpandPath(raw, cwd)
}

func adhocServerID(username, host string) string {
	parts := []string{"cli"}
	if slug := config.Slug(username); slug != "" {
		parts = append(parts, slug)
	}
	if slug := config.Slug(host); slug != "" {
		parts = append(parts, slug)
	} else {
		parts = append(parts, "host")
	}
	return strings.Join(parts, "-")
}

func findReusableServer(cfg *config.Config, host string, port int, username string) (config.ServerRef, bool) {
	var fallback *config.ServerRef
	for _, ref := range cfg.AllServers() {
		server := ref.Server
		if !strings.EqualFold(strings.TrimSpace(server.Host), host) {
			continue
		}
		if server.EffectivePort() != port {
			continue
		}
		savedUser := strings.TrimSpace(server.Username)
		if username != "" {
			if savedUser == username {
				return ref, true
			}
			continue
		}
		if savedUser == "" {
			return ref, true
		}
		if fallback == nil {
			copied := ref
			fallback = &copied
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return config.ServerRef{}, false
}

func findExactServer(cfg *config.Config, host string, port int, username string) (config.ServerRef, bool) {
	for _, ref := range cfg.AllServers() {
		server := ref.Server
		if !strings.EqualFold(strings.TrimSpace(server.Host), host) {
			continue
		}
		if server.EffectivePort() != port {
			continue
		}
		if strings.TrimSpace(server.Username) == username {
			return ref, true
		}
	}
	return config.ServerRef{}, false
}

func withAvailablePassword(server config.Server, store credentials.Store) config.Server {
	if strings.TrimSpace(server.PasswordRef) == "" {
		return server
	}
	if store == nil {
		server.PasswordRef = ""
		return server
	}
	if _, err := store.Get(server.PasswordRef); err != nil {
		server.PasswordRef = ""
	}
	return server
}

func selectConnectionMode(mode string, forceTmux, foreground, tmuxAvailable bool) (string, bool) {
	if foreground {
		return config.SessionModeSingle, false
	}
	if forceTmux {
		if tmuxAvailable {
			return config.SessionModeTmux, false
		}
		return config.SessionModeSingle, true
	}
	switch mode {
	case config.SessionModeSingle:
		return config.SessionModeSingle, false
	case config.SessionModeTmux:
		return config.SessionModeTmux, false
	default:
		if tmuxAvailable {
			return config.SessionModeTmux, false
		}
		return config.SessionModeSingle, false
	}
}

func runSSH(cfg *config.Config, cfgPath string, server config.Server, cmd *exec.Cmd, label string, forceTmux, foreground bool, store credentials.Store) int {
	var mgr *session.Manager
	tmuxAvailable := false
	if !foreground && (forceTmux || cfg.Settings.SessionMode != config.SessionModeSingle) {
		mgr = session.Discover(cfg.Settings.TmuxBinary, cfgPath, cfg.Settings.SessionSocket)
		tmuxAvailable = mgr.Available()
	}

	mode, warn := selectConnectionMode(cfg.Settings.SessionMode, forceTmux, foreground, tmuxAvailable)
	if warn {
		fmt.Fprintln(os.Stderr, "ssherif: tmux is not available; using foreground ssh.")
	}
	if mode == config.SessionModeSingle {
		return runProcess(cmd)
	}
	if mgr == nil {
		fmt.Fprintln(os.Stderr, "ssherif: tmux unavailable")
		return 1
	}
	if !tmuxAvailable {
		fmt.Fprintf(os.Stderr, "ssherif: tmux unavailable: %v\n", mgr.Err)
		return 1
	}

	existing := mgr.ForServer(server.ID)
	var name string
	if len(existing) > 0 {
		name = existing[0].Name
	} else {
		info, err := mgr.Create(server.ID, label, server.Target(), cmd)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ssherif:", err)
			return 1
		}
		name = info.Name
	}
	attach, err := mgr.AttachCmd(name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	code := runProcess(attach)
	return finishCLIAttach(mgr, name, label, cfg, cfgPath, store, code)
}

func runProcess(cmd *exec.Cmd) int {
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if code := exitErr.ExitCode(); code >= 0 {
			return code
		}
		return 1
	}
	fmt.Fprintln(os.Stderr, "ssherif:", err)
	return 1
}
