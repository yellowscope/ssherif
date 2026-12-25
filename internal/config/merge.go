package config

import "strings"

// MergeReport summarizes what MergeConfig changed in the destination config.
type MergeReport struct {
	SettingsApplied   bool
	ServersAdded      int
	ServersSkipped    int
	GroupsAdded       int
	GroupsMerged      int
	CredentialsAdded  int
	CredentialsReused int
}

// MergeConfig merges src into dst. Duplicate servers (same host, port, and
// username) are skipped, groups are merged by sibling name, and credentials
// are reused by ID or by matching name and username. Colliding IDs are
// regenerated and references are remapped. Settings are only replaced when
// includeSettings is true. Both inputs are expected to be normalized.
func MergeConfig(dst, src *Config, includeSettings bool) MergeReport {
	rep := MergeReport{}
	if includeSettings {
		dst.Settings = src.Settings
		rep.SettingsApplied = true
	}

	credMap := map[string]string{}
	for _, sc := range src.Credentials {
		if dc, ok := findMatchingCredential(dst, sc); ok {
			credMap[sc.ID] = dc.ID
			rep.CredentialsReused++
			continue
		}
		nc := sc
		if _, exists := dst.CredentialByID(sc.ID); exists {
			nc.ID = dst.NewCredentialID(sc.Name)
			nc.PasswordRef = "credential/" + nc.ID
		}
		dst.Credentials = append(dst.Credentials, nc)
		credMap[sc.ID] = nc.ID
		rep.CredentialsAdded++
	}

	seen := make([]Server, 0, len(dst.Servers)+len(src.Servers))
	for _, ref := range dst.AllServers() {
		seen = append(seen, ref.Server)
	}
	mergeServerList(dst, &dst.Servers, src.Servers, &seen, credMap, &rep)
	mergeGroups(dst, &dst.Groups, src.Groups, &seen, credMap, &rep)
	return rep
}

func findMatchingCredential(dst *Config, sc Credential) (Credential, bool) {
	for _, dc := range dst.Credentials {
		if dc.ID != sc.ID {
			continue
		}
		if sameCredentialIdentity(dc, sc) {
			return dc, true
		}
		break
	}
	for _, dc := range dst.Credentials {
		if sameCredentialIdentity(dc, sc) {
			return dc, true
		}
	}
	return Credential{}, false
}

func sameCredentialIdentity(a, b Credential) bool {
	return strings.EqualFold(strings.TrimSpace(a.Name), strings.TrimSpace(b.Name)) &&
		strings.EqualFold(strings.TrimSpace(a.Username), strings.TrimSpace(b.Username))
}

func mergeServerList(cfg *Config, target *[]Server, src []Server, seen *[]Server, credMap map[string]string, rep *MergeReport) {
	for _, s := range src {
		if mapped, ok := credMap[s.CredentialID]; ok {
			s.CredentialID = mapped
		}
		if hasServerTarget(*seen, s) {
			rep.ServersSkipped++
			continue
		}
		if cfg.usedIDs()[s.ID] {
			s.ID = cfg.NewServerID(s.DisplayName)
		}
		*target = append(*target, s)
		*seen = append(*seen, s)
		rep.ServersAdded++
	}
}

func hasServerTarget(seen []Server, candidate Server) bool {
	host := strings.TrimSpace(candidate.Host)
	username := strings.TrimSpace(candidate.Username)
	port := candidate.EffectivePort()
	for _, s := range seen {
		if !strings.EqualFold(strings.TrimSpace(s.Host), host) {
			continue
		}
		if s.EffectivePort() != port {
			continue
		}
		if strings.TrimSpace(s.Username) == username {
			return true
		}
	}
	return false
}

func mergeGroups(cfg *Config, target *[]Group, src []Group, seen *[]Server, credMap map[string]string, rep *MergeReport) {
	for _, sg := range src {
		idx := -1
		for i := range *target {
			if (*target)[i].ID == sg.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			for i := range *target {
				if strings.EqualFold(strings.TrimSpace((*target)[i].Name), strings.TrimSpace(sg.Name)) {
					idx = i
					break
				}
			}
		}
		if idx >= 0 {
			existing := &(*target)[idx]
			existing.Tags = normalizeTags(append(append([]string(nil), existing.Tags...), sg.Tags...))
			rep.GroupsMerged++
			mergeServerList(cfg, &existing.Servers, sg.Servers, seen, credMap, rep)
			mergeGroups(cfg, &existing.Subgroups, sg.Subgroups, seen, credMap, rep)
			continue
		}

		ng := Group{
			Name: sg.Name,
			Tags: normalizeTags(append([]string(nil), sg.Tags...)),
		}
		if cfg.usedIDs()[sg.ID] {
			ng.ID = cfg.NewGroupID(sg.Name)
		} else {
			ng.ID = sg.ID
		}
		*target = append(*target, ng)
		added := &(*target)[len(*target)-1]
		rep.GroupsAdded++
		mergeServerList(cfg, &added.Servers, sg.Servers, seen, credMap, rep)
		mergeGroups(cfg, &added.Subgroups, sg.Subgroups, seen, credMap, rep)
	}
}
