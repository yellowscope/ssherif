package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ssherif/internal/config"
	"ssherif/internal/credentials"
)

func runConfig(args []string, store credentials.Store) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printConfigUsage()
		return 0
	}
	switch args[0] {
	case "export":
		return configExport(args[1:])
	case "import":
		return configImport(args[1:], store)
	case "backup":
		return configBackup(args[1:])
	case "backups":
		return configBackups(args[1:])
	case "revert":
		return configRevert(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "ssherif: unknown config command %q\n", args[0])
		printConfigUsage()
		return 2
	}
}

func configExport(args []string) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{"--config": "config"},
		map[string]string{"-h": "help", "--help": "help"},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] || len(positionals) > 1 {
		if flags["help"] {
			printConfigUsage()
			return 0
		}
		fmt.Fprintln(os.Stderr, "usage: ssherif config export [--config <path>] [file|-]")
		return 2
	}
	_, cfg, err := loadCLIConfig(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	data, err := config.Encode(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}

	target := ""
	if len(positionals) == 1 {
		target = positionals[0]
	}
	refs := configPasswordRefs(cfg)
	if len(refs) > 0 {
		fmt.Fprintf(os.Stderr, "ssherif: exported %d password reference(s); secrets stay in the OS keychain and are not included.\n", len(refs))
	}
	if target == "" || target == "-" {
		if _, err := os.Stdout.Write(data); err != nil {
			fmt.Fprintln(os.Stderr, "ssherif:", err)
			return 1
		}
		return 0
	}
	if err := config.WriteAtomic(target, data); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	fmt.Fprintf(os.Stdout, "Exported config to %s.\n", target)
	return 0
}

func configImport(args []string, store credentials.Store) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{"--config": "config"},
		map[string]string{
			"-h":         "help",
			"--help":     "help",
			"--replace":  "replace",
			"--settings": "settings",
		},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printConfigUsage()
		return 0
	}
	if len(positionals) > 1 {
		fmt.Fprintln(os.Stderr, "usage: ssherif config import [--config <path>] [--replace] [--settings] [file|-]")
		return 2
	}
	source := ""
	if len(positionals) == 1 {
		source = positionals[0]
	}
	data, err := readConfigInput(source)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	src, err := config.Parse(data)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif: invalid import:", err)
		return 1
	}

	cfgPath, err := config.ResolvePath(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	exists := false
	if _, err := os.Stat(cfgPath); err == nil {
		exists = true
	} else if !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}

	var dst *config.Config
	if exists {
		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ssherif:", err)
			return 1
		}
		dst, err = config.Parse(raw)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ssherif: current config is invalid:", err)
			return 1
		}
	} else {
		dst = config.New()
	}

	rep := config.MergeReport{}
	if flags["replace"] {
		dst = src
	} else {
		rep = config.MergeConfig(dst, src, flags["settings"])
		if _, err := dst.Normalize(); err != nil {
			fmt.Fprintln(os.Stderr, "ssherif: normalize config:", err)
			return 1
		}
		if err := dst.Validate(); err != nil {
			fmt.Fprintln(os.Stderr, "ssherif: validate config:", err)
			return 1
		}
	}

	backupPath := ""
	if exists {
		backupPath, err = config.CreateBackup(cfgPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ssherif:", err)
			return 1
		}
	}
	if err := dst.Save(cfgPath); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	if err := config.PruneBackups(cfgPath); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif: warning:", err)
	}

	if flags["replace"] {
		if backupPath != "" {
			fmt.Fprintf(os.Stdout, "Replaced config at %s (backup: %s).\n", cfgPath, backupPath)
		} else {
			fmt.Fprintf(os.Stdout, "Created config at %s from import.\n", cfgPath)
		}
	} else {
		fmt.Fprintf(os.Stdout, "Imported config: %d server(s) added, %d duplicate(s) skipped, %d group(s) created, %d merged, %d credential(s) added, %d reused",
			rep.ServersAdded, rep.ServersSkipped, rep.GroupsAdded, rep.GroupsMerged, rep.CredentialsAdded, rep.CredentialsReused)
		if rep.SettingsApplied {
			fmt.Fprint(os.Stdout, ", settings replaced")
		}
		if backupPath != "" {
			fmt.Fprintf(os.Stdout, " (backup: %s)", backupPath)
		}
		fmt.Fprintln(os.Stdout)
	}

	reportMissingSecrets(configPasswordRefs(dst), store)
	return 0
}

func configBackup(args []string) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{"--config": "config"},
		map[string]string{"-h": "help", "--help": "help"},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printConfigUsage()
		return 0
	}
	if len(positionals) > 0 {
		fmt.Fprintln(os.Stderr, "usage: ssherif config backup [--config <path>]")
		return 2
	}
	cfgPath, err := config.ResolvePath(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	backupPath, err := config.CreateBackup(cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	if err := config.PruneBackups(cfgPath); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif: warning:", err)
	}
	fmt.Fprintf(os.Stdout, "Backed up config to %s.\n", backupPath)
	return 0
}

func configBackups(args []string) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{"--config": "config"},
		map[string]string{"-h": "help", "--help": "help"},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printConfigUsage()
		return 0
	}
	if len(positionals) > 0 {
		fmt.Fprintln(os.Stderr, "usage: ssherif config backups [--config <path>]")
		return 2
	}
	cfgPath, err := config.ResolvePath(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	backups, err := config.ListBackups(cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	if len(backups) == 0 {
		fmt.Fprintln(os.Stdout, "No backups.")
		return 0
	}
	for _, path := range backups {
		fmt.Fprintln(os.Stdout, filepath.Base(path))
	}
	return 0
}

func configRevert(args []string) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{"--config": "config"},
		map[string]string{"-h": "help", "--help": "help"},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printConfigUsage()
		return 0
	}
	if len(positionals) > 1 {
		fmt.Fprintln(os.Stderr, "usage: ssherif config revert [--config <path>] [backup]")
		return 2
	}
	cfgPath, err := config.ResolvePath(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	backups, err := config.ListBackups(cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	if len(backups) == 0 {
		fmt.Fprintln(os.Stderr, "ssherif: no backups found; create one with 'ssherif config backup'")
		return 1
	}
	target := backups[0]
	if len(positionals) == 1 {
		name := strings.TrimSpace(positionals[0])
		if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
			fmt.Fprintln(os.Stderr, "ssherif: backup must be a filename from 'ssherif config backups'")
			return 2
		}
		found := ""
		for _, path := range backups {
			if filepath.Base(path) == name {
				found = path
				break
			}
		}
		if found == "" {
			fmt.Fprintf(os.Stderr, "ssherif: backup %q not found; run 'ssherif config backups' to list backups\n", name)
			return 1
		}
		target = found
	}
	data, err := os.ReadFile(target)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	cfg, err := config.Parse(data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ssherif: invalid backup %s: %v\n", filepath.Base(target), err)
		return 1
	}
	if err := cfg.Save(cfgPath); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	fmt.Fprintf(os.Stdout, "Restored config from %s.\n", filepath.Base(target))
	return 0
}

func readConfigInput(source string) ([]byte, error) {
	if source == "" || source == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("read import: %w", err)
		}
		return data, nil
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return nil, fmt.Errorf("read import: %w", err)
	}
	return data, nil
}

func configPasswordRefs(cfg *config.Config) []string {
	seen := map[string]bool{}
	add := func(ref string) {
		ref = strings.TrimSpace(ref)
		if ref != "" {
			seen[ref] = true
		}
	}
	for _, cred := range cfg.Credentials {
		add(cred.PasswordRef)
	}
	for _, ref := range cfg.AllServers() {
		add(ref.Server.PasswordRef)
	}
	refs := make([]string, 0, len(seen))
	for ref := range seen {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	return refs
}

func reportMissingSecrets(refs []string, store credentials.Store) {
	if store == nil || len(refs) == 0 {
		return
	}
	unverified := false
	for _, ref := range refs {
		_, err := store.Get(ref)
		if err == nil {
			continue
		}
		if errors.Is(err, credentials.ErrNotFound) {
			fmt.Fprintf(os.Stderr, "ssherif: secret %q is not in this keychain; set it with: ssherif secret set %s\n", ref, ref)
			continue
		}
		unverified = true
	}
	if unverified {
		fmt.Fprintln(os.Stderr, "ssherif: could not check every keychain secret; passwords are not included in config imports.")
	}
}

func printConfigUsage() {
	fmt.Fprint(os.Stdout, `Usage:
  ssherif config export [--config <path>] [file|-]
  ssherif config import [--config <path>] [--replace] [--settings] [file|-]
  ssherif config backup [--config <path>]
  ssherif config backups [--config <path>]
  ssherif config revert [--config <path>] [backup]
  ssherif config help

Commands:
  export    write settings, credentials, servers, and groups as JSON
            (stdout when no file or "-" is given)
  import    merge a config export into the current config (or overwrite it
            with --replace); the existing config is backed up first
  backup    create a dated backup of the current config
  backups   list available backups, newest first
  revert    restore the newest backup or a named backup from 'backups'

Import options:
  --replace   overwrite the current config with the imported file
  --settings  replace local settings when merging
  --config    path to the active config file

Secrets (passwords) are stored in the OS keychain and are never included in
exports or backups. Backups live in a 'backups' folder next to the config file
and the newest 10 are kept.
`)
}
