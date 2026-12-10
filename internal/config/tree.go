package config

import (
	"errors"
	"sort"
	"strings"
)

var (
	ErrNotFound           = errors.New("not found")
	ErrCredentialNotFound = errors.New("saved credential not found")
)

type ServerRef struct {
	Server     Server
	Path       []string
	Breadcrumb []string
	GroupTags  []string
}

func (r ServerRef) BreadcrumbString() string {
	return strings.Join(r.Breadcrumb, " / ")
}

func (c *Config) GroupAt(path []string) *Group {
	if len(path) == 0 {
		return nil
	}
	groups := c.Groups
	var found *Group
	for _, id := range path {
		found = nil
		for i := range groups {
			if groups[i].ID == id {
				found = &groups[i]
				break
			}
		}
		if found == nil {
			return nil
		}
		groups = found.Subgroups
	}
	return found
}

func (c *Config) GroupPathNames(path []string) []string {
	names := make([]string, 0, len(path))
	groups := c.Groups
	for _, id := range path {
		var next *Group
		for i := range groups {
			if groups[i].ID == id {
				next = &groups[i]
				break
			}
		}
		if next == nil {
			break
		}
		names = append(names, next.Name)
		groups = next.Subgroups
	}
	return names
}

func (c *Config) AllServers() []ServerRef {
	refs := make([]ServerRef, 0, len(c.Servers))
	for _, s := range c.Servers {
		refs = append(refs, ServerRef{Server: s})
	}
	var walk func(groups []Group, path []string, names []string, tags []string)
	walk = func(groups []Group, path []string, names []string, tags []string) {
		for _, g := range groups {
			gPath := appendPath(path, g.ID)
			gNames := appendName(names, g.Name)
			gTags := appendTags(tags, g.Tags)
			for _, s := range g.Servers {
				refs = append(refs, ServerRef{
					Server:     s,
					Path:       append([]string(nil), gPath...),
					Breadcrumb: append([]string(nil), gNames...),
					GroupTags:  append([]string(nil), gTags...),
				})
			}
			walk(g.Subgroups, gPath, gNames, gTags)
		}
	}
	walk(c.Groups, nil, nil, nil)
	return refs
}

// AllServersSorted returns every server ordered for display: group path first,
// then display name, then ID. Comparisons are case-insensitive. The config
// itself is not reordered.
func (c *Config) AllServersSorted() []ServerRef {
	refs := c.AllServers()
	sort.SliceStable(refs, func(i, j int) bool {
		a, b := refs[i], refs[j]
		aPath := strings.ToLower(strings.Join(a.Breadcrumb, "/"))
		bPath := strings.ToLower(strings.Join(b.Breadcrumb, "/"))
		if aPath != bPath {
			return aPath < bPath
		}
		aName := strings.ToLower(serverSortName(a.Server))
		bName := strings.ToLower(serverSortName(b.Server))
		if aName != bName {
			return aName < bName
		}
		if a.Server.DisplayName != b.Server.DisplayName {
			return a.Server.DisplayName < b.Server.DisplayName
		}
		return a.Server.ID < b.Server.ID
	})
	return refs
}

func serverSortName(server Server) string {
	name := strings.TrimSpace(server.DisplayName)
	if name != "" {
		return name
	}
	return strings.TrimSpace(server.Host)
}

func (c *Config) FindServerByID(id string) (ServerRef, bool) {
	for _, ref := range c.AllServers() {
		if ref.Server.ID == id {
			return ref, true
		}
	}
	return ServerRef{}, false
}

func (c *Config) AllTags() []string {
	seen := map[string]string{}
	add := func(tags []string) {
		for _, tag := range tags {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				continue
			}
			key := strings.ToLower(tag)
			if _, ok := seen[key]; !ok {
				seen[key] = tag
			}
		}
	}
	var walk func([]Group)
	walk = func(groups []Group) {
		for _, g := range groups {
			add(g.Tags)
			for _, s := range g.Servers {
				add(s.Tags)
			}
			walk(g.Subgroups)
		}
	}
	for _, s := range c.Servers {
		add(s.Tags)
	}
	walk(c.Groups)
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, seen[key])
	}
	return out
}

// GroupTagsAt returns the tags of every group along path, including the
// groups themselves, in root-to-leaf order.
func (c *Config) GroupTagsAt(path []string) []string {
	var tags []string
	groups := c.Groups
	for _, id := range path {
		var next *Group
		for i := range groups {
			if groups[i].ID == id {
				next = &groups[i]
				break
			}
		}
		if next == nil {
			break
		}
		tags = append(tags, next.Tags...)
		groups = next.Subgroups
	}
	if len(tags) == 0 {
		return nil
	}
	return tags
}

func (c *Config) AddGroup(parentPath []string, g Group) error {
	if len(parentPath) == 0 {
		c.Groups = append(c.Groups, g)
		return nil
	}
	parent := c.GroupAt(parentPath)
	if parent == nil {
		return ErrNotFound
	}
	parent.Subgroups = append(parent.Subgroups, g)
	return nil
}

func (c *Config) RemoveGroup(parentPath []string, id string) bool {
	if len(parentPath) == 0 {
		for i := range c.Groups {
			if c.Groups[i].ID == id {
				c.Groups = append(c.Groups[:i], c.Groups[i+1:]...)
				return true
			}
		}
		return false
	}
	parent := c.GroupAt(parentPath)
	if parent == nil {
		return false
	}
	for i := range parent.Subgroups {
		if parent.Subgroups[i].ID == id {
			parent.Subgroups = append(parent.Subgroups[:i], parent.Subgroups[i+1:]...)
			return true
		}
	}
	return false
}

func (c *Config) AddServer(path []string, s Server) error {
	if len(path) == 0 {
		c.Servers = append(c.Servers, s)
		return nil
	}
	group := c.GroupAt(path)
	if group == nil {
		return ErrNotFound
	}
	group.Servers = append(group.Servers, s)
	return nil
}

func (c *Config) UpdateServer(path []string, s Server) bool {
	servers := &c.Servers
	if len(path) > 0 {
		group := c.GroupAt(path)
		if group == nil {
			return false
		}
		servers = &group.Servers
	}
	for i := range *servers {
		if (*servers)[i].ID == s.ID {
			(*servers)[i] = s
			return true
		}
	}
	return false
}

// MoveServer writes s to toPath, removing the existing server with the same ID
// from fromPath when the paths differ. An empty path means the top level. Moving
// within the same location updates the server in place. It reports false if the
// source server or destination is missing.
func (c *Config) MoveServer(fromPath, toPath []string, s Server) bool {
	if len(fromPath) > 0 && c.GroupAt(fromPath) == nil {
		return false
	}
	if len(toPath) > 0 && c.GroupAt(toPath) == nil {
		return false
	}
	if equalPath(fromPath, toPath) {
		return c.UpdateServer(fromPath, s)
	}
	if !c.RemoveServer(fromPath, s.ID) {
		return false
	}
	if err := c.AddServer(toPath, s); err != nil {
		_ = c.AddServer(fromPath, s)
		return false
	}
	return true
}

func equalPath(a, b []string) bool {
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

func (c *Config) RemoveServer(path []string, id string) bool {
	servers := &c.Servers
	if len(path) > 0 {
		group := c.GroupAt(path)
		if group == nil {
			return false
		}
		servers = &group.Servers
	}
	for i := range *servers {
		if (*servers)[i].ID == id {
			*servers = append((*servers)[:i], (*servers)[i+1:]...)
			return true
		}
	}
	return false
}

func (c *Config) RenameGroup(path []string, name string) bool {
	group := c.GroupAt(path)
	if group == nil {
		return false
	}
	group.Name = name
	return true
}

// UpdateGroup replaces a group's editable fields (name and tags), leaving its
// ID, servers, and subgroups untouched.
func (c *Config) UpdateGroup(path []string, g Group) bool {
	group := c.GroupAt(path)
	if group == nil {
		return false
	}
	group.Name = g.Name
	group.Tags = g.Tags
	return true
}

func (c *Config) CredentialByID(id string) (Credential, bool) {
	for _, cred := range c.Credentials {
		if cred.ID == id {
			return cred, true
		}
	}
	return Credential{}, false
}

func (c *Config) CredentialName(id string) string {
	if cred, ok := c.CredentialByID(id); ok {
		return cred.Name
	}
	return ""
}

func (c *Config) NewCredentialID(name string) string {
	return uniqueID(c.usedCredentialIDs(), Slug(name), "credential")
}

// AddCredential appends cred, filling in an ID and password reference when they
// are missing, and returns the stored value.
func (c *Config) AddCredential(cred Credential) Credential {
	if strings.TrimSpace(cred.ID) == "" {
		cred.ID = c.NewCredentialID(cred.Name)
	}
	if strings.TrimSpace(cred.PasswordRef) == "" {
		cred.PasswordRef = "credential/" + cred.ID
	}
	c.Credentials = append(c.Credentials, cred)
	return cred
}

func (c *Config) UpdateCredential(cred Credential) bool {
	for i := range c.Credentials {
		if c.Credentials[i].ID == cred.ID {
			c.Credentials[i] = cred
			return true
		}
	}
	return false
}

func (c *Config) RemoveCredential(id string) bool {
	for i := range c.Credentials {
		if c.Credentials[i].ID == id {
			c.Credentials = append(c.Credentials[:i], c.Credentials[i+1:]...)
			return true
		}
	}
	return false
}

// CountServersUsingCredential reports how many servers reference the credential.
func (c *Config) CountServersUsingCredential(id string) int {
	n := 0
	for _, ref := range c.AllServers() {
		if ref.Server.CredentialID == id {
			n++
		}
	}
	return n
}

// ResolveAuth fills in the username and password reference from a server's
// saved credential. The credential always wins over the server's username.
func (c *Config) ResolveAuth(s Server) (Server, error) {
	if strings.TrimSpace(s.CredentialID) == "" {
		return s, nil
	}
	cred, ok := c.CredentialByID(s.CredentialID)
	if !ok {
		return s, ErrCredentialNotFound
	}
	s.Username = cred.Username
	s.PasswordRef = cred.PasswordRef
	return s, nil
}

func (c *Config) NewGroupID(name string) string {
	return uniqueID(c.usedIDs(), Slug(name), "group")
}

func (c *Config) NewServerID(name string) string {
	return uniqueID(c.usedIDs(), Slug(name), "server")
}

func (c *Config) usedIDs() map[string]bool {
	used := map[string]bool{}
	for _, s := range c.Servers {
		used[s.ID] = true
	}
	var walk func([]Group)
	walk = func(groups []Group) {
		for _, g := range groups {
			used[g.ID] = true
			for _, s := range g.Servers {
				used[s.ID] = true
			}
			walk(g.Subgroups)
		}
	}
	walk(c.Groups)
	return used
}

func (c *Config) usedCredentialIDs() map[string]bool {
	used := map[string]bool{}
	for _, cred := range c.Credentials {
		used[cred.ID] = true
	}
	return used
}

func CountDescendants(g Group) (servers int, groups int) {
	servers = len(g.Servers)
	for _, sg := range g.Subgroups {
		s, gr := CountDescendants(sg)
		servers += s
		groups += gr + 1
	}
	return servers, groups
}

func appendPath(path []string, id string) []string {
	out := make([]string, len(path), len(path)+1)
	copy(out, path)
	return append(out, id)
}

func appendName(names []string, name string) []string {
	out := make([]string, len(names), len(names)+1)
	copy(out, names)
	return append(out, name)
}

func appendTags(tags []string, more []string) []string {
	out := make([]string, len(tags), len(tags)+len(more))
	copy(out, tags)
	return append(out, more...)
}
