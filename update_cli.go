package main

import (
	"fmt"
	"os"
	"strings"

	"ssherif/internal/update"
	"ssherif/internal/version"
)

func runUpdate(args []string) int {
	_, flags, _, positionals, err := parseOptions(args, nil, map[string]string{"-h": "help", "--help": "help"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printUpdateUsage()
		return 0
	}
	if len(positionals) > 0 {
		fmt.Fprintf(os.Stderr, "ssherif: unexpected argument %q\n", positionals[0])
		return 2
	}

	repo := strings.TrimSpace(os.Getenv("SSHERIF_REPO"))
	if repo == "" {
		repo = "yellowscope/ssherif"
	}
	result, err := update.Run(update.Options{
		CurrentVersion: version.Version,
		Repo:           repo,
		DownloadBase:   os.Getenv("SSHERIF_DOWNLOAD_BASE"),
		Token:          os.Getenv("GITHUB_TOKEN"),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	if !result.Updated {
		v := result.Version
		if v == "" {
			v = version.Version
		}
		fmt.Fprintf(os.Stdout, "Already up to date (%s).\n", v)
		return 0
	}
	if result.Version != "" {
		fmt.Fprintf(os.Stdout, "Updated ssherif to %s (%s).\n", result.Version, result.Asset)
	} else {
		fmt.Fprintf(os.Stdout, "Updated ssherif (%s).\n", result.Asset)
	}
	return 0
}

func printUpdateUsage() {
	fmt.Fprint(os.Stdout, `Usage:
  ssherif update

Downloads the latest release binary from GitHub and replaces the current
executable.

Environment:
  SSHERIF_REPO          GitHub repository (default: yellowscope/ssherif)
  SSHERIF_DOWNLOAD_BASE base URL for release assets (default: GitHub latest download)
  GITHUB_TOKEN          token for private repositories or API rate limits
`)
}
