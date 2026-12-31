package config

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// Normalize fills in defaults, generates missing IDs, and canonicalizes tags.
// It reports whether anything changed.
func (c *Config) Normalize() (bool, error) {
	changed := false
	if c.Version == 0 {
		c.Version = Version
		changed = true
	}
	if c.Groups == nil {
		c.Groups = []Group{}
		changed = true
	}
	if c.Settings.ProbeMode == "" {
		c.Settings.ProbeMode = DefaultProbeMode
		changed = true
	}
	if c.Settings.ProbeTimeoutMS == 0 {
		c.Settings.ProbeTimeoutMS = DefaultProbeTimeoutMS
		changed = true
	}
	if c.Settings.ProbeConcurrency == 0 {
		c.Settings.ProbeConcurrency = DefaultProbeConcurrency
		changed = true
	}
	if c.Settings.SessionMode == "" {
		c.Settings.SessionMode = DefaultSessionMode
		changed = true
	}
	if c.Settings.SessionSocket == "" {
		c.Settings.SessionSocket = DefaultSessionSocket
		changed = true
	}
	if c.Settings.KeyStyle == "" {
		c.Settings.KeyStyle = DefaultKeyStyle
		changed = true
	}
	if c.Settings.TypeToSearch == "" {
		c.Settings.TypeToSearch = DefaultTypeToSearch
		changed = true
	}
	if trimmed := strings.TrimSpace(c.Settings.SSHBinary); trimmed != c.Settings.SSHBinary {
		c.Settings.SSHBinary = trimmed
		changed = true
	}
	if trimmed := strings.TrimSpace(c.Settings.TmuxBinary); trimmed != c.Settings.TmuxBinary {
		c.Settings.TmuxBinary = trimmed
		changed = true
	}
	if trimmed := strings.TrimSpace(c.Settings.AIBaseURL); trimmed != c.Settings.AIBaseURL {
		c.Settings.AIBaseURL = trimmed
		changed = true
	}
	if trimmed := strings.TrimRight(strings.TrimSpace(c.Settings.AIBaseURL), "/"); trimmed != c.Settings.AIBaseURL {
		c.Settings.AIBaseURL = trimmed
		changed = true
	}
	if trimmed := strings.TrimSpace(c.Settings.AIModel); trimmed != c.Settings.AIModel {
		c.Settings.AIModel = trimmed
		changed = true
	}
	aiKeyRef := strings.TrimSpace(c.Settings.AIKeyRef)
	if aiKeyRef == "" {
		aiKeyRef = DefaultAIKeyRef
	}
	if aiKeyRef != c.Settings.AIKeyRef {
		c.Settings.AIKeyRef = aiKeyRef
		changed = true
	}

	usedCreds := map[string]bool{}
	for i := range c.Credentials {
		cred := &c.Credentials[i]
		name := strings.TrimSpace(cred.Name)
		username := strings.TrimSpace(cred.Username)
		ref := strings.TrimSpace(cred.PasswordRef)
		if cred.Name != name {
			cred.Name = name
			changed = true
		}
		if cred.Username != username {
			cred.Username = username
			changed = true
		}
		if cred.PasswordRef != ref {
			cred.PasswordRef = ref
			changed = true
		}
		if cred.Name == "" {
			cred.Name = cred.Username
			if cred.Name == "" {
				cred.Name = "Credential"
			}
			changed = true
		}
		if strings.TrimSpace(cred.ID) == "" {
			cred.ID = uniqueID(usedCreds, Slug(cred.Name), "credential")
			changed = true
		} else {
			if usedCreds[cred.ID] {
				return false, fmt.Errorf("duplicate credential id %q", cred.ID)
			}
			usedCreds[cred.ID] = true
		}
		if cred.PasswordRef == "" {
			cred.PasswordRef = "credential/" + cred.ID
			changed = true
		}
	}

	used := map[string]bool{}
	if ch, err := normalizeServers(c.Servers, used); err != nil {
		return false, err
	} else if ch {
		changed = true
	}
	var walk func([]Group) error
	walk = func(groups []Group) error {
		for i := range groups {
			g := &groups[i]
			if strings.TrimSpace(g.Name) == "" {
				g.Name = "Group"
				changed = true
			}
			if strings.TrimSpace(g.ID) == "" {
				g.ID = uniqueID(used, Slug(g.Name), "group")
				changed = true
			} else {
				if used[g.ID] {
					return fmt.Errorf("duplicate id %q", g.ID)
				}
				used[g.ID] = true
			}
			tags := normalizeTags(g.Tags)
			if !equalStrings(tags, g.Tags) {
				g.Tags = tags
				changed = true
			}

			if ch, err := normalizeServers(g.Servers, used); err != nil {
				return err
			} else if ch {
				changed = true
			}

			if err := walk(g.Subgroups); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(c.Groups); err != nil {
		return false, err
	}
	return changed, nil
}

// normalizeServers fills in server defaults and reserves IDs in used. It
// mutates the slice in place so callers can pass root or group servers.
func normalizeServers(servers []Server, used map[string]bool) (bool, error) {
	changed := false
	for j := range servers {
		s := &servers[j]
		if s.Port == 0 {
			s.Port = DefaultSSHPort
			changed = true
		}
		if strings.TrimSpace(s.DisplayName) == "" && strings.TrimSpace(s.Host) != "" {
			s.DisplayName = s.Host
			changed = true
		}
		tags := normalizeTags(s.Tags)
		if !equalStrings(tags, s.Tags) {
			s.Tags = tags
			changed = true
		}
		if strings.TrimSpace(s.ID) == "" {
			base := Slug(s.DisplayName)
			if base == "" {
				base = Slug(s.Host)
			}
			s.ID = uniqueID(used, base, "server")
			changed = true
		} else {
			if used[s.ID] {
				return false, fmt.Errorf("duplicate id %q", s.ID)
			}
			used[s.ID] = true
		}
	}
	return changed, nil
}

func (c *Config) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("unsupported config version %d (expected %d)", c.Version, Version)
	}
	if c.Settings.ProbeMode != DefaultProbeMode {
		return fmt.Errorf("unsupported probeMode %q (only %q is supported)", c.Settings.ProbeMode, DefaultProbeMode)
	}
	if c.Settings.ProbeTimeoutMS <= 0 {
		return fmt.Errorf("probeTimeoutMs must be greater than zero")
	}
	if c.Settings.ProbeConcurrency <= 0 {
		return fmt.Errorf("probeConcurrency must be greater than zero")
	}
	switch c.Settings.SessionMode {
	case SessionModeAuto, SessionModeTmux, SessionModeSingle:
	default:
		return fmt.Errorf("unsupported sessionMode %q (use %q, %q, or %q)",
			c.Settings.SessionMode, SessionModeAuto, SessionModeTmux, SessionModeSingle)
	}
	if strings.TrimSpace(c.Settings.SessionSocket) == "" {
		return fmt.Errorf("sessionSocket must not be empty")
	}
	switch c.Settings.KeyStyle {
	case KeyStyleCtrl, KeyStyleSingle:
	default:
		return fmt.Errorf("unsupported keyStyle %q (use %q or %q)",
			c.Settings.KeyStyle, KeyStyleCtrl, KeyStyleSingle)
	}
	switch c.Settings.TypeToSearch {
	case TypeToSearchAuto, TypeToSearchOn, TypeToSearchOff:
	default:
		return fmt.Errorf("unsupported typeToSearch %q (use %q, %q, or %q)",
			c.Settings.TypeToSearch, TypeToSearchAuto, TypeToSearchOn, TypeToSearchOff)
	}
	for _, setting := range []struct {
		name  string
		value string
	}{
		{"sshBinary", c.Settings.SSHBinary},
		{"tmuxBinary", c.Settings.TmuxBinary},
	} {
		if invalidExecutable(setting.value) {
			return fmt.Errorf("%s must be a single executable name or path", setting.name)
		}
	}
	if err := validateAISettings(c.Settings); err != nil {
		return err
	}

	creds := map[string]bool{}
	for _, cred := range c.Credentials {
		if strings.TrimSpace(cred.ID) == "" {
			return fmt.Errorf("credential %q: id is required", cred.Name)
		}
		if creds[cred.ID] {
			return fmt.Errorf("duplicate credential id %q", cred.ID)
		}
		creds[cred.ID] = true
		if strings.TrimSpace(cred.Name) == "" {
			return fmt.Errorf("credential %q: name is required", cred.ID)
		}
		if strings.TrimSpace(cred.Username) == "" {
			return fmt.Errorf("credential %q: username is required", cred.Name)
		}
	}

	used := map[string]bool{}
	if err := validateServers(c.Servers, creds, used, "top level"); err != nil {
		return err
	}
	var walk func([]Group, string) error
	walk = func(groups []Group, prefix string) error {
		for _, g := range groups {
			where := prefix + g.Name
			if strings.TrimSpace(g.Name) == "" {
				return fmt.Errorf("%s: group name is required", strings.TrimPrefix(where, " / "))
			}
			if strings.TrimSpace(g.ID) == "" {
				return fmt.Errorf("%s: group id is required", where)
			}
			if used[g.ID] {
				return fmt.Errorf("%s: duplicate id %q", where, g.ID)
			}
			used[g.ID] = true

			if err := validateServers(g.Servers, creds, used, where); err != nil {
				return err
			}

			if err := walk(g.Subgroups, where+" / "); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(c.Groups, "")
}

// validateServers checks every server at one location (the top level or a
// group) and reserves its ID in used.
func validateServers(servers []Server, creds, used map[string]bool, where string) error {
	for _, s := range servers {
		if strings.TrimSpace(s.ID) == "" {
			return fmt.Errorf("%s: server id is required", where)
		}
		if used[s.ID] {
			return fmt.Errorf("%s / %s: duplicate id %q", where, s.DisplayName, s.ID)
		}
		used[s.ID] = true
		if strings.TrimSpace(s.DisplayName) == "" {
			return fmt.Errorf("%s: server displayName is required", where)
		}
		if strings.TrimSpace(s.Host) == "" {
			return fmt.Errorf("%s / %s: host is required", where, s.DisplayName)
		}
		if s.Port < 1 || s.Port > 65535 {
			return fmt.Errorf("%s / %s: port must be between 1 and 65535", where, s.DisplayName)
		}
		if id := strings.TrimSpace(s.CredentialID); id != "" && !creds[id] {
			return fmt.Errorf("%s / %s: unknown credential %q", where, s.DisplayName, id)
		}
	}
	return nil
}

func validateAISettings(s Settings) error {
	if strings.TrimSpace(s.AIKeyRef) == "" {
		return fmt.Errorf("aiKeyRef must not be empty")
	}
	if invalidControl(s.AIKeyRef) {
		return fmt.Errorf("aiKeyRef must not contain control characters")
	}
	if invalidControl(s.AIModel) {
		return fmt.Errorf("aiModel must not contain control characters")
	}
	base := strings.TrimSpace(s.AIBaseURL)
	model := strings.TrimSpace(s.AIModel)
	if (base == "") != (model == "") {
		return fmt.Errorf("aiBaseUrl and aiModel must both be set to enable AI")
	}
	if base != "" {
		u, err := url.Parse(base)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("aiBaseUrl must be an http(s) URL")
		}
	}
	return nil
}

func invalidControl(value string) bool {
	for _, r := range value {
		if r == 0 || r == '\n' || r == '\r' || r == '\t' {
			return true
		}
	}
	return false
}

// invalidExecutable rejects control characters, which cannot appear in a
// single executable path. Spaces are allowed because install paths may
// contain them; arguments are intentionally unsupported.
func invalidExecutable(value string) bool {
	for _, r := range value {
		if r == 0 || r == '\n' || r == '\r' || r == '\t' {
			return true
		}
	}
	return false
}

func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tag)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func Slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	pendingDash := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			pendingDash = false
			continue
		}
		if b.Len() > 0 && !pendingDash {
			b.WriteByte('-')
			pendingDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func uniqueID(used map[string]bool, base, fallback string) string {
	if base == "" {
		base = fallback
	}
	id := base
	for n := 2; used[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	used[id] = true
	return id
}
