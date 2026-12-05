package ui

import (
	"strings"
	"testing"

	"ssherif/internal/config"
	"ssherif/internal/credentials"
)

type fakeStore struct {
	secrets map[string]string
}

func (f *fakeStore) Get(ref string) (string, error) {
	if secret, ok := f.secrets[ref]; ok {
		return secret, nil
	}
	return "", credentials.ErrNotFound
}

func (f *fakeStore) Set(ref, secret string) error {
	if f.secrets == nil {
		f.secrets = map[string]string{}
	}
	f.secrets[ref] = secret
	return nil
}

func (f *fakeStore) Delete(ref string) error {
	delete(f.secrets, ref)
	return nil
}

func TestSaveCredentialFormCreatesAndPromptsPassword(t *testing.T) {
	m := testModel(t)
	store := &fakeStore{}
	m.store = store

	updated, _ := m.openNewCredentialForm(ModeCredentials)
	m = updated.(Model)
	m.credentialForm.Fields[credentialFieldName].Input.SetValue("Prod Admin")
	m.credentialForm.Fields[credentialFieldUsername].Input.SetValue("deploy")

	updated, _ = m.saveCredentialForm()
	m = updated.(Model)

	cred, ok := m.cfg.CredentialByID("prod-admin")
	if !ok {
		t.Fatalf("credential not saved: %#v", m.cfg.Credentials)
	}
	if cred.Username != "deploy" || cred.PasswordRef != "credential/prod-admin" {
		t.Fatalf("credential = %#v", cred)
	}
	if m.secret == nil || m.secret.Target != secretTargetCredential || m.secret.TargetID != cred.ID {
		t.Fatalf("secret prompt = %#v", m.secret)
	}
	if m.mode != ModeSecret {
		t.Fatalf("mode = %v, want secret", m.mode)
	}

	m.secret.First.SetValue("hunter2")
	m.secret.Second.SetValue("hunter2")
	updated, _ = m.saveSecret()
	m = updated.(Model)

	if store.secrets[cred.PasswordRef] != "hunter2" {
		t.Fatalf("stored secrets = %#v", store.secrets)
	}
	if m.mode != ModeCredentials {
		t.Fatalf("mode = %v, want credentials screen", m.mode)
	}
}

func TestChooseCredentialInServerForm(t *testing.T) {
	m := testModel(t)
	cred := m.cfg.AddCredential(config.Credential{Name: "Prod", Username: "deploy"})

	m.path = []string{"prod"}
	m.form = newServerForm(m.path, nil, 80)
	m.form.Fields[serverFieldDisplayName].Input.SetValue("Web Two")
	m.form.Fields[serverFieldHost].Input.SetValue("web2.example.com")
	m.form.Auth = authSaved

	updated, _ := m.openCredentialPicker()
	m = updated.(Model)
	m.credentialCursor = 0
	updated, _ = m.chooseCredential()
	m = updated.(Model)

	if m.form.CredentialID != cred.ID || m.form.Credential != cred.Name {
		t.Fatalf("form credential = %q/%q", m.form.CredentialID, m.form.Credential)
	}
	server, err := m.form.serverValue()
	if err != nil {
		t.Fatalf("serverValue: %v", err)
	}
	if server.CredentialID != cred.ID {
		t.Fatalf("server credential = %q", server.CredentialID)
	}
	if server.Username != "" {
		t.Fatalf("username = %q, want empty", server.Username)
	}
}

func TestCredentialDeleteBlockedWhenUsed(t *testing.T) {
	m := testModel(t)
	cred := m.cfg.AddCredential(config.Credential{Name: "Prod", Username: "deploy"})
	ref, ok := m.cfg.FindServerByID("web")
	if !ok {
		t.Fatal("web server missing")
	}
	server := ref.Server
	server.CredentialID = cred.ID
	if !m.cfg.UpdateServer(ref.Path, server) {
		t.Fatal("UpdateServer failed")
	}

	updated, _ := m.openCredentials()
	m = updated.(Model)
	updated, _ = m.deleteSelectedCredential()
	m = updated.(Model)
	if m.errMsg == "" {
		t.Fatal("expected an error when deleting a used credential")
	}
	if _, ok := m.cfg.CredentialByID(cred.ID); !ok {
		t.Fatal("credential was deleted while in use")
	}
}

func TestSaveServerWithCredentialPromptsForPassword(t *testing.T) {
	m := testModel(t)
	store := &fakeStore{}
	m.store = store
	cred := m.cfg.AddCredential(config.Credential{Name: "Prod", Username: "deploy"})

	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, 80)
	m.form.Fields[serverFieldDisplayName].Input.SetValue("DB Two")
	m.form.Fields[serverFieldHost].Input.SetValue("db2.example.com")
	m.form.Auth = authSaved
	m.form.setCredential(cred.ID, cred.Name, cred.Username)

	updated, _ := m.saveServerForm()
	m = updated.(Model)

	if m.mode != ModeSecret {
		t.Fatalf("mode = %v, want secret prompt", m.mode)
	}
	if m.secret == nil || m.secret.Target != secretTargetCredential || m.secret.TargetID != cred.ID {
		t.Fatalf("secret prompt = %#v", m.secret)
	}
	saved, ok := m.cfg.FindServerByID("db-two")
	if !ok {
		t.Fatal("server not saved")
	}
	if saved.Server.CredentialID != cred.ID {
		t.Fatalf("server credential = %q", saved.Server.CredentialID)
	}
}

func TestCredentialUsernameIsShownReadOnly(t *testing.T) {
	m := testModel(t)
	cred := m.cfg.AddCredential(config.Credential{Name: "Prod", Username: "deploy"})
	m.width, m.height = 80, 24
	m.form = newServerForm([]string{"prod"}, nil, 80)
	m.form.Auth = authSaved
	m.form.setCredential(cred.ID, cred.Name, cred.Username)
	m.mode = ModeServerForm

	if !hasField(m.form, serverFieldUsername) {
		t.Fatal("username should be visible with a saved credential")
	}
	if hasFocusableField(m.form, serverFieldUsername) {
		t.Fatal("username should not be focusable with a saved credential")
	}
	view := m.render()
	for _, want := range []string{"deploy", "from credential"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q", want)
		}
	}
}

func TestSaveServerPasswordInline(t *testing.T) {
	m := testModel(t)
	store := &fakeStore{}
	m.store = store
	m.path = []string{"prod"}
	m.rebuildRows()

	m.form = newServerForm(m.path, nil, 80)
	m.form.Fields[serverFieldDisplayName].Input.SetValue("Inline Pass")
	m.form.Fields[serverFieldHost].Input.SetValue("pass.example.com")
	m.form.Auth = authPassword
	m.form.Fields[serverFieldPassword].Input.SetValue("s3cret")

	updated, _ := m.saveServerForm()
	m = updated.(Model)

	ref, ok := m.cfg.FindServerByID("inline-pass")
	if !ok {
		t.Fatal("server not saved")
	}
	if ref.Server.PasswordRef != "server/inline-pass" {
		t.Fatalf("password ref = %q", ref.Server.PasswordRef)
	}
	if store.secrets[ref.Server.PasswordRef] != "s3cret" {
		t.Fatalf("stored secret = %#v", store.secrets)
	}
	if m.mode != ModeBrowse || m.secret != nil {
		t.Fatalf("mode = %v, secret = %#v; want inline save without a prompt", m.mode, m.secret)
	}
}

func TestEditPasswordFieldShowsStoredIndicator(t *testing.T) {
	m := testModel(t)
	store := &fakeStore{secrets: map[string]string{"server/web": "old"}}
	m.store = store

	ref, ok := m.cfg.FindServerByID("web")
	if !ok {
		t.Fatal("web server missing")
	}
	server := ref.Server
	server.PasswordRef = "server/web"
	if !m.cfg.UpdateServer(ref.Path, server) {
		t.Fatal("UpdateServer failed")
	}

	m.path = []string{"prod"}
	m.rebuildRows()
	m.cursor = 1
	updated, _ := m.openEditSelection()
	m = updated.(Model)

	if m.form == nil || !m.form.PasswordSet {
		t.Fatalf("password set flag not detected: %#v", m.form)
	}
	if !strings.Contains(m.form.Fields[serverFieldPassword].Input.Placeholder, "*****") {
		t.Fatalf("placeholder = %q", m.form.Fields[serverFieldPassword].Input.Placeholder)
	}
	if m.form.Fields[serverFieldPassword].Input.Value() != "" {
		t.Fatal("password field should be empty")
	}
}

func TestPasswordServerBlankPromptsAtLogin(t *testing.T) {
	m := testModel(t)
	store := &fakeStore{}
	m.store = store
	m.path = []string{"prod"}
	m.rebuildRows()

	m.form = newServerForm(m.path, nil, 80)
	m.form.Fields[serverFieldDisplayName].Input.SetValue("Needs Pass")
	m.form.Fields[serverFieldHost].Input.SetValue("needs.example.com")
	m.form.Fields[serverFieldUsername].Input.SetValue("deploy")
	m.form.Auth = authPassword

	updated, _ := m.saveServerForm()
	m = updated.(Model)
	if m.form != nil {
		t.Fatalf("blank password should save the server: %#v", m.form)
	}
	ref, ok := m.cfg.FindServerByID("needs-pass")
	if !ok {
		t.Fatal("server not saved")
	}
	if ref.Server.Username != "deploy" {
		t.Fatalf("username = %q, want deploy", ref.Server.Username)
	}
	if ref.Server.PasswordRef == "" {
		t.Fatal("expected a password reference so the auth mode is preserved")
	}
	if _, ok := store.secrets[ref.Server.PasswordRef]; ok {
		t.Fatal("blank password should not be stored")
	}

	conn := m.withAvailablePassword(ref.Server)
	if conn.PasswordRef != "" {
		t.Fatalf("missing secret should be dropped for the connection, got %q", conn.PasswordRef)
	}
}

func TestWithAvailablePasswordKeepsStoredSecret(t *testing.T) {
	m := testModel(t)
	m.store = &fakeStore{secrets: map[string]string{"server/web": "old"}}

	server := config.Server{PasswordRef: "server/web"}
	if got := m.withAvailablePassword(server); got.PasswordRef != "server/web" {
		t.Fatalf("stored secret was dropped: %q", got.PasswordRef)
	}

	m.store = nil
	if got := m.withAvailablePassword(server); got.PasswordRef != "" {
		t.Fatalf("without a store the reference should be dropped: %q", got.PasswordRef)
	}
}
