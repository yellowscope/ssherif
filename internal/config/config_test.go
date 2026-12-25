package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCreatesDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	cfg, created, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !created {
		t.Fatal("expected created=true")
	}
	if cfg.Version != Version {
		t.Fatalf("version = %d, want %d", cfg.Version, Version)
	}
	if cfg.Settings.ProbeMode != DefaultProbeMode {
		t.Fatalf("probeMode = %q", cfg.Settings.ProbeMode)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file not created: %v", err)
	}
}

func TestNormalizeGeneratesIDsAndDefaults(t *testing.T) {
	cfg := &Config{
		Groups: []Group{
			{
				Name: "Prod Servers",
				Servers: []Server{
					{Host: "web-1"},
				},
				Subgroups: []Group{
					{Name: "Prod Servers"},
				},
			},
		},
	}
	changed, err := cfg.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if !changed {
		t.Fatal("expected changed=true")
	}
	g := cfg.Groups[0]
	if g.ID != "prod-servers" {
		t.Fatalf("group id = %q", g.ID)
	}
	if g.Subgroups[0].ID != "prod-servers-2" {
		t.Fatalf("subgroup id = %q", g.Subgroups[0].ID)
	}
	if g.Servers[0].ID != "web-1" {
		t.Fatalf("server id = %q", g.Servers[0].ID)
	}
	if g.Servers[0].Port != DefaultSSHPort {
		t.Fatalf("port = %d", g.Servers[0].Port)
	}
	if g.Servers[0].DisplayName != "web-1" {
		t.Fatalf("displayName = %q", g.Servers[0].DisplayName)
	}
}

func TestGroupTagsInheritToDescendants(t *testing.T) {
	cfg := New()
	cfg.Groups = []Group{
		{
			ID:   "cloud",
			Name: "Digital Ocean",
			Tags: []string{"do", " cloud ", "DO"},
			Subgroups: []Group{
				{
					ID:   "db",
					Name: "Databases",
					Tags: []string{"data"},
					Servers: []Server{
						{ID: "db1", DisplayName: "db", Host: "db.example.com", Port: 22, Tags: []string{"prod"}},
					},
				},
			},
		},
		{ID: "empty", Name: "Empty", Tags: []string{"aws"}},
	}
	changed, err := cfg.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if !changed {
		t.Fatal("expected tags to be normalized")
	}
	root := cfg.Groups[0]
	if len(root.Tags) != 2 || root.Tags[0] != "do" || root.Tags[1] != "cloud" {
		t.Fatalf("root tags = %#v", root.Tags)
	}

	refs := cfg.AllServers()
	if len(refs) != 1 {
		t.Fatalf("AllServers = %#v", refs)
	}
	got := refs[0].GroupTags
	if len(got) != 3 || got[0] != "do" || got[1] != "cloud" || got[2] != "data" {
		t.Fatalf("inherited tags = %#v", got)
	}

	all := cfg.AllTags()
	want := []string{"aws", "cloud", "data", "do", "prod"}
	if len(all) != len(want) {
		t.Fatalf("AllTags = %#v", all)
	}
	for i := range want {
		if all[i] != want[i] {
			t.Fatalf("AllTags = %#v, want %#v", all, want)
		}
	}

	if tags := cfg.GroupTagsAt([]string{"cloud", "db"}); len(tags) != 3 {
		t.Fatalf("GroupTagsAt = %#v", tags)
	}

	if !cfg.UpdateGroup([]string{"cloud"}, Group{Name: "DO", Tags: []string{"ocean"}}) {
		t.Fatal("UpdateGroup failed")
	}
	updated := cfg.GroupAt([]string{"cloud"})
	if updated.Name != "DO" || len(updated.Tags) != 1 || updated.Tags[0] != "ocean" {
		t.Fatalf("updated group = %#v", updated)
	}
	if len(updated.Subgroups) != 1 || len(updated.Subgroups[0].Servers) != 1 {
		t.Fatalf("UpdateGroup clobbered children: %#v", updated)
	}
}

func TestNormalizeRejectsDuplicateIDs(t *testing.T) {
	cfg := &Config{
		Groups: []Group{
			{ID: "same", Name: "A"},
			{ID: "same", Name: "B"},
		},
	}
	if _, err := cfg.Normalize(); err == nil {
		t.Fatal("expected duplicate id error")
	}
}

func TestTreeAndCRUD(t *testing.T) {
	cfg := New()
	root := Group{ID: "prod", Name: "Production"}
	cfg.Groups = append(cfg.Groups, root)
	if err := cfg.AddGroup([]string{"prod"}, Group{ID: "db", Name: "Databases"}); err != nil {
		t.Fatalf("AddGroup: %v", err)
	}
	if err := cfg.AddServer([]string{"prod", "db"}, Server{
		ID: "db1", DisplayName: "db-primary", Host: "db.example.com", Port: 22, Username: "dba", Tags: []string{"db", "prod"},
	}); err != nil {
		t.Fatalf("AddServer: %v", err)
	}

	group := cfg.GroupAt([]string{"prod", "db"})
	if group == nil || group.Name != "Databases" {
		t.Fatalf("GroupAt returned %#v", group)
	}
	if names := cfg.GroupPathNames([]string{"prod", "db"}); len(names) != 2 || names[1] != "Databases" {
		t.Fatalf("GroupPathNames = %#v", names)
	}

	refs := cfg.AllServers()
	if len(refs) != 1 {
		t.Fatalf("AllServers len = %d", len(refs))
	}
	if refs[0].BreadcrumbString() != "Production / Databases" {
		t.Fatalf("breadcrumb = %q", refs[0].BreadcrumbString())
	}
	if tags := cfg.AllTags(); len(tags) != 2 {
		t.Fatalf("AllTags = %#v", tags)
	}

	updated := refs[0].Server
	updated.DisplayName = "db-renamed"
	if !cfg.UpdateServer(refs[0].Path, updated) {
		t.Fatal("UpdateServer failed")
	}
	if ref, ok := cfg.FindServerByID("db1"); !ok || ref.Server.DisplayName != "db-renamed" {
		t.Fatalf("FindServerByID = %#v, %v", ref, ok)
	}
	if !cfg.RemoveServer(refs[0].Path, "db1") {
		t.Fatal("RemoveServer failed")
	}
	if !cfg.RemoveGroup([]string{"prod"}, "db") {
		t.Fatal("RemoveGroup failed")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := New()
	cfg.Groups = []Group{{ID: "g", Name: "Group", Servers: []Server{{ID: "s", DisplayName: "S", Host: "h", Port: 22, Username: "u"}}}}
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, created, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if created {
		t.Fatal("expected created=false")
	}
	if len(loaded.Groups) != 1 || loaded.Groups[0].Servers[0].ID != "s" {
		t.Fatalf("round trip mismatch: %#v", loaded)
	}
}

func TestLoadEmptyFileInitializesConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(" \n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, created, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !created {
		t.Fatal("expected created=true for empty file")
	}
	if cfg.Version != Version {
		t.Fatalf("version = %d", cfg.Version)
	}
}

func TestSessionSettingsDefaultsAndValidation(t *testing.T) {
	cfg := New()
	if cfg.Settings.SessionMode != DefaultSessionMode {
		t.Fatalf("sessionMode = %q", cfg.Settings.SessionMode)
	}
	if cfg.Settings.SessionSocket != DefaultSessionSocket {
		t.Fatalf("sessionSocket = %q", cfg.Settings.SessionSocket)
	}

	cfg = &Config{}
	if _, err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if cfg.Settings.SessionMode != SessionModeAuto || cfg.Settings.SessionSocket != DefaultSessionSocket {
		t.Fatalf("defaults not applied: %#v", cfg.Settings)
	}

	for _, mode := range []string{SessionModeAuto, SessionModeTmux, SessionModeSingle} {
		cfg := New()
		cfg.Settings.SessionMode = mode
		if err := cfg.Validate(); err != nil {
			t.Errorf("mode %q: %v", mode, err)
		}
	}

	cfg = New()
	cfg.Settings.SessionMode = "bogus"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid sessionMode error")
	}

	cfg = New()
	cfg.Settings.SessionSocket = "  "
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected empty sessionSocket error")
	}
}

func TestMoveServer(t *testing.T) {
	cfg := New()
	cfg.Groups = []Group{
		{ID: "prod", Name: "Production", Servers: []Server{
			{ID: "web", DisplayName: "web", Host: "web.example.com", Port: 22},
		}},
		{ID: "staging", Name: "Staging"},
	}

	updated := Server{ID: "web", DisplayName: "web-renamed", Host: "web.example.com", Port: 2222}
	if !cfg.MoveServer([]string{"prod"}, []string{"staging"}, updated) {
		t.Fatal("MoveServer failed")
	}
	if got := cfg.GroupAt([]string{"prod"}); len(got.Servers) != 0 {
		t.Fatalf("source still has servers: %#v", got.Servers)
	}
	got := cfg.GroupAt([]string{"staging"})
	if len(got.Servers) != 1 || got.Servers[0].DisplayName != "web-renamed" || got.Servers[0].Port != 2222 {
		t.Fatalf("destination servers = %#v", got.Servers)
	}

	// Moving within the same group updates in place.
	same := got.Servers[0]
	same.DisplayName = "web-in-place"
	if !cfg.MoveServer([]string{"staging"}, []string{"staging"}, same) {
		t.Fatal("same-path MoveServer failed")
	}
	if servers := cfg.GroupAt([]string{"staging"}).Servers; len(servers) != 1 || servers[0].DisplayName != "web-in-place" {
		t.Fatalf("same-path result = %#v", servers)
	}

	if cfg.MoveServer([]string{"missing"}, []string{"staging"}, same) {
		t.Fatal("MoveServer should fail for a missing source group")
	}
	if cfg.MoveServer([]string{"staging"}, []string{"missing"}, same) {
		t.Fatal("MoveServer should fail for a missing destination group")
	}
	if cfg.MoveServer([]string{"staging"}, []string{"prod"}, Server{ID: "nope"}) {
		t.Fatal("MoveServer should fail for a missing server")
	}
}

func TestCredentialNormalizeAndResolve(t *testing.T) {
	cfg := New()
	cfg.Credentials = []Credential{
		{Name: "Prod Admin", Username: " deploy "},
		{ID: "shared", Name: "Shared", Username: "admin"},
	}
	cfg.Groups = []Group{{
		ID: "prod", Name: "Production", Servers: []Server{
			{ID: "web", DisplayName: "web", Host: "web.example.com", Port: 22, Username: "ignored", CredentialID: "prod-admin"},
			{ID: "db", DisplayName: "db", Host: "db.example.com", Port: 22, CredentialID: "shared"},
		},
	}}
	changed, err := cfg.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if !changed {
		t.Fatal("expected credential normalization changes")
	}
	cred := cfg.Credentials[0]
	if cred.ID != "prod-admin" {
		t.Fatalf("credential id = %q", cred.ID)
	}
	if cred.Username != "deploy" {
		t.Fatalf("credential username = %q", cred.Username)
	}
	if cred.PasswordRef != "credential/prod-admin" {
		t.Fatalf("credential ref = %q", cred.PasswordRef)
	}
	if cfg.Credentials[1].PasswordRef != "credential/shared" {
		t.Fatalf("shared ref = %q", cfg.Credentials[1].PasswordRef)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	ref, ok := cfg.FindServerByID("web")
	if !ok {
		t.Fatal("web server missing")
	}
	resolved, err := cfg.ResolveAuth(ref.Server)
	if err != nil {
		t.Fatalf("ResolveAuth: %v", err)
	}
	if resolved.Username != "deploy" {
		t.Fatalf("resolved username = %q, want credential username", resolved.Username)
	}
	if resolved.PasswordRef != "credential/prod-admin" {
		t.Fatalf("resolved ref = %q", resolved.PasswordRef)
	}
	if n := cfg.CountServersUsingCredential("shared"); n != 1 {
		t.Fatalf("usage count = %d", n)
	}
}

func TestCredentialValidation(t *testing.T) {
	cfg := New()
	cfg.Credentials = []Credential{{ID: "c", Name: "C"}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected username validation error")
	}

	cfg = New()
	cfg.Groups = []Group{{ID: "g", Name: "G", Servers: []Server{{
		ID: "s", DisplayName: "S", Host: "h", Port: 22, CredentialID: "missing",
	}}}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected unknown credential error")
	}
}

func TestCredentialCRUD(t *testing.T) {
	cfg := New()
	cred := cfg.AddCredential(Credential{Name: "Admin", Username: "deploy"})
	if cred.ID != "admin" || cred.PasswordRef != "credential/admin" {
		t.Fatalf("added credential = %#v", cred)
	}
	cred.Username = "root"
	if !cfg.UpdateCredential(cred) {
		t.Fatal("UpdateCredential failed")
	}
	if got, _ := cfg.CredentialByID("admin"); got.Username != "root" {
		t.Fatalf("updated credential = %#v", got)
	}
	if cfg.CredentialName("admin") != "Admin" {
		t.Fatalf("CredentialName = %q", cfg.CredentialName("admin"))
	}
	if !cfg.RemoveCredential("admin") {
		t.Fatal("RemoveCredential failed")
	}
	if len(cfg.Credentials) != 0 {
		t.Fatalf("credentials = %#v", cfg.Credentials)
	}
}

func TestExampleConfigLoads(t *testing.T) {
	path := filepath.Join("..", "..", "examples", "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("parse example: %v", err)
	}
	if _, err := cfg.Normalize(); err != nil {
		t.Fatalf("normalize example: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("validate example: %v", err)
	}
}

func TestRootServersNormalizeAndValidate(t *testing.T) {
	cfg := New()
	cfg.Groups = []Group{{ID: "prod", Name: "Production"}}
	cfg.Servers = []Server{{Host: "root.example.com"}}

	changed, err := cfg.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if !changed {
		t.Fatal("expected root server defaults to change the config")
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	s := cfg.Servers[0]
	if s.ID != "root-example-com" || s.Port != DefaultSSHPort || s.DisplayName != "root.example.com" {
		t.Fatalf("normalized root server = %#v", s)
	}

	refs := cfg.AllServers()
	if len(refs) != 1 || len(refs[0].Path) != 0 {
		t.Fatalf("AllServers root entry = %#v", refs)
	}
}

func TestRootServerOperations(t *testing.T) {
	cfg := New()
	cfg.Groups = []Group{{ID: "prod", Name: "Production"}}
	server := Server{ID: "root-box", DisplayName: "Root Box", Host: "root.example.com", Port: 22}

	if err := cfg.AddServer(nil, server); err != nil {
		t.Fatalf("AddServer at root: %v", err)
	}
	ref, ok := cfg.FindServerByID("root-box")
	if !ok || len(ref.Path) != 0 {
		t.Fatalf("root server ref = %#v, %v", ref, ok)
	}

	server.DisplayName = "Root Box 2"
	if !cfg.UpdateServer(nil, server) {
		t.Fatal("UpdateServer at root failed")
	}
	if got := cfg.Servers[0].DisplayName; got != "Root Box 2" {
		t.Fatalf("root server name = %q", got)
	}

	if !cfg.MoveServer(nil, []string{"prod"}, server) {
		t.Fatal("MoveServer root -> group failed")
	}
	if len(cfg.Servers) != 0 {
		t.Fatalf("root servers after move = %#v", cfg.Servers)
	}
	if group := cfg.GroupAt([]string{"prod"}); group == nil || len(group.Servers) != 1 {
		t.Fatalf("destination group = %#v", group)
	}

	if !cfg.MoveServer([]string{"prod"}, nil, server) {
		t.Fatal("MoveServer group -> root failed")
	}
	if len(cfg.Servers) != 1 {
		t.Fatalf("root servers after move back = %#v", cfg.Servers)
	}

	if !cfg.RemoveServer(nil, "root-box") {
		t.Fatal("RemoveServer at root failed")
	}
	if len(cfg.Servers) != 0 {
		t.Fatalf("root servers after remove = %#v", cfg.Servers)
	}
}

func TestKeyStyleSettingsDefaultsAndValidation(t *testing.T) {
	cfg := New()
	if DefaultKeyStyle != KeyStyleCtrl {
		t.Fatalf("DefaultKeyStyle = %q, want %q", DefaultKeyStyle, KeyStyleCtrl)
	}
	if cfg.Settings.KeyStyle != DefaultKeyStyle {
		t.Fatalf("keyStyle = %q, want default %q", cfg.Settings.KeyStyle, DefaultKeyStyle)
	}

	cfg = &Config{}
	if _, err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if cfg.Settings.KeyStyle != KeyStyleCtrl {
		t.Fatalf("normalized keyStyle = %q, want %q", cfg.Settings.KeyStyle, KeyStyleCtrl)
	}

	for _, style := range []string{KeyStyleCtrl, KeyStyleSingle} {
		cfg := New()
		cfg.Settings.KeyStyle = style
		if err := cfg.Validate(); err != nil {
			t.Errorf("keyStyle %q: %v", style, err)
		}
	}

	cfg = New()
	cfg.Settings.KeyStyle = "bogus"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid keyStyle error")
	}
}

func TestLoadLegacyConfigDefaultsKeyStyle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"settings":{},"groups":[]}`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Settings.KeyStyle != KeyStyleCtrl {
		t.Fatalf("loaded keyStyle = %q, want %q", cfg.Settings.KeyStyle, KeyStyleCtrl)
	}
	if cfg.Settings.TypeToSearch != TypeToSearchAuto {
		t.Fatalf("loaded typeToSearch = %q, want %q", cfg.Settings.TypeToSearch, TypeToSearchAuto)
	}
}

func TestTypeToSearchSettingsDefaultsAndValidation(t *testing.T) {
	cfg := New()
	if cfg.Settings.TypeToSearch != TypeToSearchAuto {
		t.Fatalf("typeToSearch = %q, want default %q", cfg.Settings.TypeToSearch, DefaultTypeToSearch)
	}

	cfg = &Config{}
	if _, err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if cfg.Settings.TypeToSearch != TypeToSearchAuto {
		t.Fatalf("normalized typeToSearch = %q, want %q", cfg.Settings.TypeToSearch, TypeToSearchAuto)
	}

	for _, mode := range []string{TypeToSearchAuto, TypeToSearchOn, TypeToSearchOff} {
		cfg := New()
		cfg.Settings.TypeToSearch = mode
		if err := cfg.Validate(); err != nil {
			t.Errorf("typeToSearch %q: %v", mode, err)
		}
	}

	cfg = New()
	cfg.Settings.TypeToSearch = "bogus"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid typeToSearch error")
	}
}

func TestTypeToSearchEnabledResolution(t *testing.T) {
	cases := []struct {
		keyStyle string
		setting  string
		want     bool
	}{
		{KeyStyleCtrl, TypeToSearchAuto, true},
		{KeyStyleCtrl, TypeToSearchOn, true},
		{KeyStyleCtrl, TypeToSearchOff, false},
		{KeyStyleSingle, TypeToSearchAuto, false},
		{KeyStyleSingle, TypeToSearchOn, false},
		{KeyStyleSingle, TypeToSearchOff, false},
	}
	for _, tc := range cases {
		settings := Settings{KeyStyle: tc.keyStyle, TypeToSearch: tc.setting}
		if got := settings.TypeToSearchEnabled(); got != tc.want {
			t.Errorf("%s/%s: enabled = %v, want %v", tc.keyStyle, tc.setting, got, tc.want)
		}
	}
}
