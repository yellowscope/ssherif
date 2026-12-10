package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	"ssherif/internal/config"
)

type groupListRow struct {
	path     string
	tags     string
	servers  int
	subgroup int
}

func collectGroupListRows(groups []config.Group) []groupListRow {
	var rows []groupListRow
	var walk func([]config.Group, []string)
	walk = func(groups []config.Group, names []string) {
		for _, group := range groups {
			groupNames := append(append([]string(nil), names...), group.Name)
			servers, subgroups := config.CountDescendants(group)
			rows = append(rows, groupListRow{
				path:     strings.Join(groupNames, "/"),
				tags:     strings.Join(group.Tags, ", "),
				servers:  servers,
				subgroup: subgroups,
			})
			walk(group.Subgroups, groupNames)
		}
	}
	walk(groups, nil)
	return rows
}

func sortGroupListRows(rows []groupListRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		a := strings.ToLower(rows[i].path)
		b := strings.ToLower(rows[j].path)
		if a != b {
			return a < b
		}
		return rows[i].path < rows[j].path
	})
}

func runGroups(args []string) int {
	if len(args) == 0 {
		return groupsList(nil)
	}
	switch args[0] {
	case "list":
		return groupsList(args[1:])
	case "add":
		return groupsAdd(args[1:])
	}
	if strings.HasPrefix(args[0], "-") {
		return groupsList(args)
	}
	fmt.Fprintf(os.Stderr, "ssherif: unknown groups command %q\n", args[0])
	return 2
}

func groupsList(args []string) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{"--config": "config"},
		map[string]string{"-h": "help", "--help": "help"},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printGroupsUsage()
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

	rows := collectGroupListRows(cfg.Groups)
	if len(rows) == 0 {
		fmt.Fprintln(os.Stdout, "No groups.")
		return 0
	}
	sortGroupListRows(rows)

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "PATH\tTAGS\tSERVERS\tSUBGROUPS")
	for _, row := range rows {
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\n", row.path, row.tags, row.servers, row.subgroup)
	}
	if err := w.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	return 0
}

func groupsAdd(args []string) int {
	values, flags, _, positionals, err := parseOptions(args,
		map[string]string{
			"--config": "config",
			"--tags":   "tags",
		},
		map[string]string{"-h": "help", "--help": "help"},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 2
	}
	if flags["help"] {
		printGroupsUsage()
		return 0
	}
	if len(positionals) != 1 {
		fmt.Fprintln(os.Stderr, "usage: ssherif groups add <A/B/C> [--tags a,b]")
		return 2
	}
	if strings.TrimSpace(positionals[0]) == "" {
		fmt.Fprintln(os.Stderr, "ssherif: group path must not be empty")
		return 2
	}

	cfgPath, cfg, err := loadCLIConfig(values["config"])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	loc, err := resolveGroupPath(cfg, positionals[0], true)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssherif:", err)
		return 1
	}
	if len(loc.Path) == 0 {
		fmt.Fprintln(os.Stderr, "ssherif: group path must not be empty")
		return 2
	}
	group := cfg.GroupAt(loc.Path)
	if group == nil {
		fmt.Fprintln(os.Stderr, "ssherif: group path could not be resolved")
		return 1
	}
	existed := !loc.Created
	tags := mergeTags(group.Tags, parseTags(values["tags"]))
	tagsChanged := !equalTagSlices(group.Tags, tags)
	group.Tags = tags

	if loc.Created || tagsChanged {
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
	}

	path := strings.Join(loc.Breadcrumb, "/")
	switch {
	case !existed:
		fmt.Fprintf(os.Stdout, "Created group %s.\n", path)
	case tagsChanged:
		fmt.Fprintf(os.Stdout, "Group %s already exists; merged tags.\n", path)
	default:
		fmt.Fprintf(os.Stdout, "Group %s already exists.\n", path)
	}
	return 0
}

func equalTagSlices(a, b []string) bool {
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

func printGroupsUsage() {
	fmt.Fprint(os.Stdout, `Usage:
  ssherif groups [list]
  ssherif groups add <A/B/C> [--tags a,b]

Slash paths create nested groups and missing ancestors.
  --config <path>   path to config file
`)
}
