package ui

import (
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"ssherif/internal/config"
	"ssherif/internal/probe"
	"ssherif/internal/session"
)

const probeFreshness = 60 * time.Second

func (m *Model) ensurePath() {
	for len(m.path) > 0 && m.cfg.GroupAt(m.path) == nil {
		m.path = m.path[:len(m.path)-1]
	}
}

func (m Model) currentGroup() *config.Group {
	return m.cfg.GroupAt(m.path)
}

func (m Model) breadcrumb() []string {
	return m.cfg.GroupPathNames(m.path)
}

func (m Model) isFiltering() bool {
	return m.query != "" || len(m.selected) > 0 || (m.mode == ModeSearch && m.query == "")
}

func (m *Model) refreshTags() {
	all := m.cfg.AllTags()
	valid := map[string]bool{}
	for _, tag := range all {
		valid[strings.ToLower(tag)] = true
	}
	for tag := range m.selected {
		if !valid[strings.ToLower(tag)] {
			delete(m.selected, tag)
		}
	}
	m.tags = all
	if m.tagCursor >= len(m.tags) {
		m.tagCursor = len(m.tags) - 1
	}
	if m.tagCursor < 0 {
		m.tagCursor = 0
	}
}

func (m *Model) rebuildRows() {
	m.ensurePath()
	m.refreshTags()

	selectedID := ""
	selectedLocal := false
	if row, ok := m.selectedRow(); ok {
		if row.Kind == RowServer {
			selectedID = row.ServerID
		} else if row.Kind == RowLocal {
			selectedLocal = true
		}
	}

	if m.isFiltering() {
		m.rows = m.filteredRows()
	} else {
		m.rows = m.hierarchicalRows()
	}
	m.clampCursor()

	if selectedLocal {
		for i, row := range m.rows {
			if row.Kind == RowLocal {
				m.cursor = i
				break
			}
		}
	} else if selectedID != "" {
		for i, row := range m.rows {
			if row.Kind == RowServer && row.ServerID == selectedID {
				m.cursor = i
				break
			}
		}
	}
}

func (m Model) hierarchicalRows() []Row {
	group := m.currentGroup()
	var rows []Row
	if group == nil {
		for _, g := range sortedGroups(m.cfg.Groups) {
			rows = append(rows, Row{
				Kind:      RowGroup,
				GroupID:   g.ID,
				GroupPath: []string{g.ID},
				Label:     g.Name,
			})
		}
		for _, s := range sortedServers(m.cfg.Servers) {
			rows = append(rows, Row{
				Kind:     RowServer,
				ServerID: s.ID,
				Label:    s.DisplayName,
			})
		}
		rows = append(rows, Row{
			Kind:     RowLocal,
			ServerID: session.LocalServerID,
			Label:    session.LocalDisplayName,
		})
		return rows
	}
	for _, g := range sortedGroups(group.Subgroups) {
		rows = append(rows, Row{
			Kind:      RowGroup,
			GroupID:   g.ID,
			GroupPath: append(append([]string(nil), m.path...), g.ID),
			Label:     g.Name,
		})
	}
	for _, s := range sortedServers(group.Servers) {
		rows = append(rows, Row{
			Kind:      RowServer,
			ServerID:  s.ID,
			GroupPath: append([]string(nil), m.path...),
			Label:     s.DisplayName,
		})
	}
	return rows
}

func sortedGroups(groups []config.Group) []config.Group {
	out := append([]config.Group(nil), groups...)
	sort.SliceStable(out, func(i, j int) bool {
		a := strings.ToLower(strings.TrimSpace(out[i].Name))
		b := strings.ToLower(strings.TrimSpace(out[j].Name))
		if a != b {
			return a < b
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func sortedServers(servers []config.Server) []config.Server {
	out := append([]config.Server(nil), servers...)
	sort.SliceStable(out, func(i, j int) bool {
		a := strings.ToLower(serverDisplayName(out[i]))
		b := strings.ToLower(serverDisplayName(out[j]))
		if a != b {
			return a < b
		}
		if out[i].DisplayName != out[j].DisplayName {
			return out[i].DisplayName < out[j].DisplayName
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func serverDisplayName(server config.Server) string {
	name := strings.TrimSpace(server.DisplayName)
	if name != "" {
		return name
	}
	return strings.TrimSpace(server.Host)
}

func (m Model) filteredRows() []Row {
	var rows []Row
	for _, ref := range m.cfg.AllServersSorted() {
		if !m.matchesQuery(ref) || !m.matchesTags(ref) {
			continue
		}
		rows = append(rows, Row{
			Kind:       RowServer,
			ServerID:   ref.Server.ID,
			GroupPath:  ref.Path,
			Label:      ref.Server.DisplayName,
			Breadcrumb: ref.BreadcrumbString(),
		})
	}
	if len(m.selected) == 0 && localMatchesQuery(m.query) {
		rows = append(rows, Row{
			Kind:       RowLocal,
			ServerID:   session.LocalServerID,
			Label:      session.LocalDisplayName,
			Breadcrumb: "local machine",
		})
	}
	return rows
}

func localMatchesQuery(raw string) bool {
	query := strings.ToLower(strings.TrimSpace(raw))
	if query == "" {
		return true
	}
	if strings.HasPrefix(query, "#") {
		return false
	}
	for _, field := range []string{"local shell", "local machine", "localhost", "local", "shell"} {
		if strings.Contains(field, query) {
			return true
		}
	}
	return false
}

func (m Model) matchesQuery(ref config.ServerRef) bool {
	query := strings.ToLower(strings.TrimSpace(m.query))
	if query == "" {
		return true
	}
	server := ref.Server

	// A leading # restricts the search to tags (server tags plus inherited
	// group tags). Multiple terms are ANDed, e.g. "#prod web".
	if strings.HasPrefix(query, "#") {
		terms := strings.Fields(strings.TrimSpace(strings.TrimLeft(query, "#")))
		if len(terms) == 0 {
			return true
		}
		tags := make([]string, 0, len(server.Tags)+len(ref.GroupTags))
		for _, tag := range server.Tags {
			tags = append(tags, strings.ToLower(strings.TrimSpace(tag)))
		}
		for _, tag := range ref.GroupTags {
			tags = append(tags, strings.ToLower(strings.TrimSpace(tag)))
		}
		for _, term := range terms {
			matched := false
			for _, tag := range tags {
				if tag != "" && strings.Contains(tag, term) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		}
		return true
	}

	fields := []string{
		server.DisplayName,
		server.Host,
		server.Username,
		server.Description,
		strings.Join(server.Tags, " "),
		ref.BreadcrumbString(),
		strings.Join(ref.GroupTags, " "),
	}
	if cred, ok := m.cfg.CredentialByID(server.CredentialID); ok {
		fields = append(fields, cred.Name, cred.Username)
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

func (m Model) matchesTags(ref config.ServerRef) bool {
	if len(m.selected) == 0 {
		return true
	}
	have := map[string]bool{}
	for _, tag := range ref.Server.Tags {
		have[strings.ToLower(tag)] = true
	}
	for _, tag := range ref.GroupTags {
		have[strings.ToLower(tag)] = true
	}
	for tag := range m.selected {
		if !have[strings.ToLower(tag)] {
			return false
		}
	}
	return true
}

func (m *Model) clampCursor() {
	if len(m.rows) == 0 {
		m.cursor = 0
		return
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
}

func (m Model) selectedRow() (Row, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return Row{}, false
	}
	return m.rows[m.cursor], true
}

func (m Model) selectedServer() (config.ServerRef, bool) {
	row, ok := m.selectedRow()
	if !ok || row.Kind != RowServer {
		return config.ServerRef{}, false
	}
	return m.cfg.FindServerByID(row.ServerID)
}

func (m Model) selectedGroup() (config.Group, bool) {
	row, ok := m.selectedRow()
	if !ok || row.Kind != RowGroup {
		return config.Group{}, false
	}
	group := m.cfg.GroupAt(row.GroupPath)
	if group == nil {
		return config.Group{}, false
	}
	return *group, true
}

func (m *Model) moveCursor(delta int) {
	if len(m.rows) == 0 {
		return
	}
	m.cursor += delta
	m.clampCursor()
}

func (m Model) visibleServers() []config.ServerRef {
	if m.isFiltering() {
		var out []config.ServerRef
		for _, ref := range m.cfg.AllServersSorted() {
			if m.matchesQuery(ref) && m.matchesTags(ref) {
				out = append(out, ref)
			}
		}
		return out
	}
	group := m.currentGroup()
	if group == nil {
		out := make([]config.ServerRef, 0, len(m.cfg.Servers))
		for _, s := range sortedServers(m.cfg.Servers) {
			out = append(out, config.ServerRef{Server: s})
		}
		return out
	}
	groupTags := m.cfg.GroupTagsAt(m.path)
	out := make([]config.ServerRef, 0, len(group.Servers))
	for _, s := range sortedServers(group.Servers) {
		out = append(out, config.ServerRef{
			Server:     s,
			Path:       append([]string(nil), m.path...),
			Breadcrumb: m.cfg.GroupPathNames(m.path),
			GroupTags:  groupTags,
		})
	}
	return out
}

func (m *Model) probeVisibleCmd(force bool) tea.Cmd {
	var cmds []tea.Cmd
	for _, ref := range m.visibleServers() {
		id := ref.Server.ID
		if m.probing[id] {
			continue
		}
		if !force {
			if result, ok := m.probes[id]; ok && time.Since(result.CheckedAt) < probeFreshness {
				continue
			}
		}
		m.probing[id] = true
		m.probes[id] = probe.Result{State: probe.Pending, CheckedAt: time.Now()}
		cmds = append(cmds, m.probeCmd(ref.Server))
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (m *Model) probeOneCmd(serverID string, force bool) tea.Cmd {
	ref, ok := m.cfg.FindServerByID(serverID)
	if !ok {
		return nil
	}
	if m.probing[serverID] {
		return nil
	}
	if !force {
		if result, ok := m.probes[serverID]; ok && time.Since(result.CheckedAt) < probeFreshness {
			return nil
		}
	}
	m.probing[serverID] = true
	m.probes[serverID] = probe.Result{State: probe.Pending, CheckedAt: time.Now()}
	return m.probeCmd(ref.Server)
}

func (m Model) probeCmd(server config.Server) tea.Cmd {
	host := server.Host
	port := server.EffectivePort()
	id := server.ID
	p := m.prober
	return func() tea.Msg {
		return probeResultMsg{ServerID: id, Result: p.Probe(host, port)}
	}
}

func (m Model) probeFor(serverID string) probe.Result {
	if result, ok := m.probes[serverID]; ok {
		return result
	}
	return probe.Result{State: probe.Unknown}
}
