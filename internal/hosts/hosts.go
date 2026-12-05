// Package hosts discovers SSH hosts from local OpenSSH files. It powers the
// TUI's "import hosts" picker, mirroring the sources used by shell completion:
// ~/.ssh/known_hosts and ~/.ssh/config.
package hosts

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Source labels identify where a discovered host came from.
const (
	SourceKnownHosts = "known_hosts"
	SourceSSHConfig  = "ssh config"
)

// Entry is a single importable host.
type Entry struct {
	// DisplayName is suggested as the server's display name.
	DisplayName string
	// Host is stored as the server host. For ssh config aliases this is the
	// alias itself so ssh config features (ProxyJump, IdentityFile, ...) keep
	// working.
	Host string
	// ResolvedHost is the ssh config HostName when present; used for dedupe.
	ResolvedHost string
	Port         int
	Username     string
	Source       string
}

// Discover scans the current user's ~/.ssh directory.
func Discover() []Entry {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return DiscoverIn(filepath.Join(home, ".ssh"))
}

// DiscoverIn scans sshDir for importable hosts. Config aliases take priority
// over known_hosts entries that resolve to the same host and port.
func DiscoverIn(sshDir string) []Entry {
	configEntries := readEntries(filepath.Join(sshDir, "config"), parseSSHConfig)
	knownEntries := readEntries(filepath.Join(sshDir, "known_hosts"), parseKnownHosts)

	covered := map[string]bool{}
	for _, entry := range configEntries {
		covered[hostKey(entry.Host, entry.Port)] = true
		covered[hostKey(entry.ResolvedHost, entry.Port)] = true
	}

	seen := map[string]bool{}
	merged := make([]Entry, 0, len(configEntries)+len(knownEntries))
	for _, entry := range configEntries {
		key := hostKey(entry.Host, entry.Port)
		if seen[key] {
			continue
		}
		seen[key] = true
		merged = append(merged, entry)
	}
	for _, entry := range knownEntries {
		key := hostKey(entry.Host, entry.Port)
		if seen[key] || covered[key] {
			continue
		}
		seen[key] = true
		merged = append(merged, entry)
	}

	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Source != merged[j].Source {
			return merged[i].Source == SourceSSHConfig
		}
		return strings.ToLower(merged[i].DisplayName) < strings.ToLower(merged[j].DisplayName)
	})
	return merged
}

type parser func(io.Reader) []Entry

func readEntries(path string, parse parser) []Entry {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	return parse(file)
}

// parseKnownHosts reads plaintext known_hosts entries. Hashed entries
// (|1|...) cannot be reversed and are skipped.
func parseKnownHosts(r io.Reader) []Entry {
	var entries []Entry
	seen := map[string]bool{}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "@") {
			// @cert-authority and @revoked lines do not describe a host
			// the user connected to.
			continue
		}
		if len(fields) < 2 {
			continue
		}
		hostField := fields[0]
		if strings.HasPrefix(hostField, "|") {
			continue
		}
		for _, pattern := range strings.Split(hostField, ",") {
			pattern = strings.TrimSpace(pattern)
			if pattern == "" || strings.ContainsAny(pattern, "*?!") {
				continue
			}
			host, port := splitKnownHost(pattern)
			if host == "" {
				continue
			}
			key := hostKey(host, port)
			if seen[key] {
				continue
			}
			seen[key] = true
			entries = append(entries, Entry{
				DisplayName:  displayName(host, port),
				Host:         host,
				ResolvedHost: host,
				Port:         port,
				Source:       SourceKnownHosts,
			})
		}
	}
	return entries
}

// splitKnownHost parses the host portion of a known_hosts entry, including the
// bracketed [host]:port form used for non-standard ports.
func splitKnownHost(pattern string) (string, int) {
	if strings.HasPrefix(pattern, "[") {
		end := strings.Index(pattern, "]")
		if end < 0 {
			return "", 0
		}
		host := pattern[1:end]
		rest := pattern[end+1:]
		if strings.HasPrefix(rest, ":") {
			port, err := strconv.Atoi(rest[1:])
			if err == nil && port > 0 && port <= 65535 {
				return host, port
			}
		}
		return host, 22
	}
	return pattern, 22
}

type configBlock struct {
	aliases     []string
	hostName    string
	user        string
	port        int
	hasHostName bool
}

// parseSSHConfig reads concrete Host blocks from an ssh_config file. Wildcard
// and negated patterns are skipped, as are Match blocks.
func parseSSHConfig(r io.Reader) []Entry {
	var entries []Entry
	seen := map[string]bool{}
	var block *configBlock

	flush := func() {
		current := block
		block = nil
		if current == nil {
			return
		}
		alias := firstConcreteAlias(current.aliases)
		if alias == "" {
			return
		}
		port := current.port
		if port == 0 {
			port = 22
		}
		resolved := current.hostName
		if !current.hasHostName || resolved == "" {
			resolved = alias
		}
		key := hostKey(alias, port)
		if seen[key] {
			return
		}
		seen[key] = true
		entries = append(entries, Entry{
			DisplayName:  alias,
			Host:         alias,
			ResolvedHost: resolved,
			Port:         port,
			Username:     current.user,
			Source:       SourceSSHConfig,
		})
	}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := stripConfigComment(scanner.Text())
		if line == "" {
			continue
		}
		keyword, value, ok := splitConfigLine(line)
		if !ok {
			continue
		}
		switch keyword {
		case "host":
			flush()
			block = &configBlock{aliases: strings.Fields(value)}
			continue
		case "match":
			flush()
			block = nil
			continue
		}
		if block == nil {
			continue
		}
		switch keyword {
		case "hostname":
			if !block.hasHostName {
				block.hostName = value
				block.hasHostName = true
			}
		case "user":
			if block.user == "" {
				block.user = value
			}
		case "port":
			if block.port == 0 {
				if port, err := strconv.Atoi(value); err == nil && port > 0 && port <= 65535 {
					block.port = port
				}
			}
		}
	}
	flush()
	return entries
}

func splitConfigLine(line string) (keyword, value string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", "", false
	}
	idx := strings.IndexAny(line, " \t=")
	if idx < 0 {
		return strings.ToLower(line), "", true
	}
	keyword = strings.ToLower(strings.TrimSpace(line[:idx]))
	value = strings.TrimSpace(line[idx:])
	value = strings.TrimLeft(value, "= \t")
	return keyword, value, keyword != ""
}

func stripConfigComment(line string) string {
	if idx := strings.Index(line, "#"); idx >= 0 {
		line = line[:idx]
	}
	return strings.TrimSpace(line)
}

func firstConcreteAlias(aliases []string) string {
	for _, alias := range aliases {
		alias = strings.TrimSpace(alias)
		if alias == "" || strings.HasPrefix(alias, "!") || strings.ContainsAny(alias, "*?") {
			continue
		}
		return alias
	}
	return ""
}

func displayName(host string, port int) string {
	if port != 0 && port != 22 {
		return host + ":" + strconv.Itoa(port)
	}
	return host
}

func hostKey(host string, port int) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return ""
	}
	if port == 0 {
		port = 22
	}
	return host + ":" + strconv.Itoa(port)
}
