package main

import (
	"reflect"
	"testing"

	"ssherif/internal/config"
)

func TestGroupsAddCreatesAndMergesTags(t *testing.T) {
	path, _ := newTestConfig(t)
	code := groupsAdd([]string{"--config", path, "--tags", "prod,eu", "Production/Web/EU"})
	if code != 0 {
		t.Fatalf("groupsAdd code = %d", code)
	}

	loaded := reloadTestConfig(t, path)
	group := findGroupByNames(t, loaded.Groups, []string{"Production", "Web", "EU"})
	if !reflect.DeepEqual(group.Tags, []string{"prod", "eu"}) {
		t.Fatalf("tags = %#v", group.Tags)
	}
	if len(loaded.Groups) != 1 || len(loaded.Groups[0].Subgroups) != 1 {
		t.Fatalf("groups = %#v", loaded.Groups)
	}

	code = groupsAdd([]string{"--config", path, "--tags", "extra,prod", "production/web/eu"})
	if code != 0 {
		t.Fatalf("second groupsAdd code = %d", code)
	}
	loaded = reloadTestConfig(t, path)
	group = findGroupByNames(t, loaded.Groups, []string{"Production", "Web", "EU"})
	if !reflect.DeepEqual(group.Tags, []string{"prod", "eu", "extra"}) {
		t.Fatalf("merged tags = %#v", group.Tags)
	}
	if len(loaded.Groups) != 1 || len(loaded.Groups[0].Subgroups) != 1 {
		t.Fatalf("duplicate groups created: %#v", loaded.Groups)
	}
}

func TestGroupsAddRejectsEmptyPath(t *testing.T) {
	path, _ := newTestConfig(t)
	if code := groupsAdd([]string{"--config", path, " "}); code != 2 {
		t.Fatalf("code = %d", code)
	}
}

func findGroupByNames(t *testing.T, groups []config.Group, names []string) *config.Group {
	t.Helper()
	current := groups
	var found *config.Group
	for _, name := range names {
		found = nil
		for i := range current {
			if current[i].Name == name {
				found = &current[i]
				break
			}
		}
		if found == nil {
			t.Fatalf("group %q not found in %#v", name, names)
		}
		current = found.Subgroups
	}
	return found
}
