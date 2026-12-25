package config

import "testing"

func TestMergeConfigMergesWithoutSettingsByDefault(t *testing.T) {
	dst := New()
	dst.Settings.SSHBinary = "/opt/ssh"
	dst.Credentials = []Credential{
		{ID: "shared", Name: "Shared", Username: "deploy", PasswordRef: "credential/shared"},
		{ID: "clash", Name: "Local Clash", Username: "root", PasswordRef: "credential/clash"},
	}
	dst.Servers = []Server{
		{ID: "existing", DisplayName: "Existing", Host: "web.example.com", Port: 22, Username: "deploy"},
	}
	dst.Groups = []Group{
		{
			ID:   "prod",
			Name: "Production",
			Tags: []string{"prod"},
			Servers: []Server{
				{ID: "db", DisplayName: "DB", Host: "db.example.com", Port: 22, Username: "deploy"},
			},
		},
	}

	src := New()
	src.Settings.SSHBinary = "/usr/bin/ssh"
	src.Credentials = []Credential{
		{ID: "shared", Name: "Shared", Username: "deploy", PasswordRef: "credential/shared"},
		{ID: "clash", Name: "Imported Clash", Username: "admin", PasswordRef: "credential/clash"},
	}
	src.Servers = []Server{
		{ID: "dupe", DisplayName: "Duplicate", Host: "WEB.example.com", Port: 22, Username: "deploy"},
		{ID: "existing", DisplayName: "New Root", Host: "new.example.com", Port: 22, Username: "admin", CredentialID: "clash"},
	}
	src.Groups = []Group{
		{
			ID:   "imported-prod",
			Name: "production",
			Tags: []string{"prod", "web"},
			Servers: []Server{
				{ID: "web", DisplayName: "Web", Host: "web2.example.com", Port: 2222, Username: "deploy", CredentialID: "shared"},
			},
			Subgroups: []Group{
				{ID: "edge", Name: "Edge"},
			},
		},
		{
			ID:   "lab",
			Name: "Lab",
		},
	}

	rep := MergeConfig(dst, src, false)

	if rep.SettingsApplied {
		t.Fatal("settings should not be applied without --settings")
	}
	if dst.Settings.SSHBinary != "/opt/ssh" {
		t.Fatalf("sshBinary = %q, want local value", dst.Settings.SSHBinary)
	}
	if rep.ServersAdded != 2 || rep.ServersSkipped != 1 {
		t.Fatalf("server report = %+v", rep)
	}
	if rep.GroupsAdded != 2 || rep.GroupsMerged != 1 {
		t.Fatalf("group report = %+v", rep)
	}
	if rep.CredentialsAdded != 1 || rep.CredentialsReused != 1 {
		t.Fatalf("credential report = %+v", rep)
	}

	if len(dst.Groups) != 2 {
		t.Fatalf("top-level groups = %+v", dst.Groups)
	}
	prod := dst.Groups[0]
	if prod.ID != "prod" || len(prod.Tags) != 2 || len(prod.Servers) != 2 || len(prod.Subgroups) != 1 {
		t.Fatalf("merged prod group = %+v", prod)
	}
	if prod.Subgroups[0].Name != "Edge" {
		t.Fatalf("subgroup = %+v", prod.Subgroups[0])
	}

	refs := dst.AllServers()
	if len(refs) != 4 {
		t.Fatalf("servers = %+v", refs)
	}
	var added Server
	for _, ref := range refs {
		if ref.Server.DisplayName == "New Root" {
			added = ref.Server
		}
	}
	if added.ID == "existing" || added.ID == "" {
		t.Fatalf("colliding server id was not regenerated: %+v", added)
	}
	if added.CredentialID == "clash" || added.CredentialID == "" {
		t.Fatalf("credential reference was not remapped: %+v", added)
	}
	cred, ok := dst.CredentialByID(added.CredentialID)
	if !ok || cred.Name != "Imported Clash" || cred.PasswordRef != "credential/"+cred.ID {
		t.Fatalf("merged credential = %+v ok=%v", cred, ok)
	}
	if _, ok := dst.CredentialByID("clash"); !ok {
		t.Fatal("existing clashing credential should remain")
	}

	rep = MergeConfig(dst, src, true)
	if !rep.SettingsApplied || dst.Settings.SSHBinary != "/usr/bin/ssh" {
		t.Fatalf("settings not replaced with --settings: %+v %q", rep, dst.Settings.SSHBinary)
	}
	if rep.ServersAdded != 0 || rep.ServersSkipped != 3 {
		t.Fatalf("second merge should skip duplicates: %+v", rep)
	}
}
