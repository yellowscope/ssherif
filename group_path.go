package main

import (
	"fmt"
	"strings"

	"ssherif/internal/config"
)

type groupLocation struct {
	Path       []string
	Breadcrumb []string
	Created    bool
}

func parseGroupPath(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, "/")
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name == "" {
			return nil, fmt.Errorf("group path contains an empty segment")
		}
		names = append(names, name)
	}
	return names, nil
}

func groupPathLabel(names []string) string {
	if len(names) == 0 {
		return "the top level"
	}
	return strings.Join(names, " / ")
}

// resolveGroupPath resolves a slash-separated group path, matching names
// case-insensitively. When create is true, missing groups are appended to cfg.
func resolveGroupPath(cfg *config.Config, raw string, create bool) (groupLocation, error) {
	names, err := parseGroupPath(raw)
	if err != nil {
		return groupLocation{}, err
	}

	var loc groupLocation
	groups := &cfg.Groups
	for _, name := range names {
		idx := -1
		for i := range *groups {
			existing := strings.TrimSpace((*groups)[i].Name)
			if !strings.EqualFold(existing, name) {
				continue
			}
			if idx >= 0 {
				return groupLocation{}, fmt.Errorf("group name %q is ambiguous under %s", name, groupPathLabel(loc.Breadcrumb))
			}
			idx = i
		}
		if idx < 0 {
			if !create {
				return groupLocation{}, fmt.Errorf("group %q not found under %s", name, groupPathLabel(loc.Breadcrumb))
			}
			id := cfg.NewGroupID(name)
			*groups = append(*groups, config.Group{ID: id, Name: name})
			idx = len(*groups) - 1
			loc.Created = true
		}
		loc.Path = append(loc.Path, (*groups)[idx].ID)
		loc.Breadcrumb = append(loc.Breadcrumb, (*groups)[idx].Name)
		groups = &(*groups)[idx].Subgroups
	}
	return loc, nil
}
