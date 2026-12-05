package ui

import "ssherif/internal/config"

// groupChoice is one row in the group picker.
type groupChoice struct {
	Path    []string
	Name    string
	Depth   int
	Current bool
	Root    bool
}

// groupChoicesFor flattens the group tree depth-first, led by the top level so
// a server can be stored outside any group. current marks the server's original
// (or default) location so the picker can label it.
func (m Model) groupChoicesFor(current []string) []groupChoice {
	out := []groupChoice{{
		Name:    "top level",
		Current: samePath(nil, current),
		Root:    true,
	}}
	var walk func(groups []config.Group, parent []string, depth int)
	walk = func(groups []config.Group, parent []string, depth int) {
		for _, g := range groups {
			path := append(append([]string(nil), parent...), g.ID)
			out = append(out, groupChoice{
				Path:    path,
				Name:    g.Name,
				Depth:   depth,
				Current: samePath(path, current),
			})
			walk(g.Subgroups, path, depth+1)
		}
	}
	walk(m.cfg.Groups, nil, 0)
	return out
}

func samePath(a, b []string) bool {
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
