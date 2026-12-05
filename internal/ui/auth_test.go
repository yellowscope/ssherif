package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"ssherif/internal/config"
)

func hasField(f *Form, index int) bool {
	for _, idx := range f.visibleFieldIndices() {
		if idx == index {
			return true
		}
	}
	return false
}

func hasFocusableField(f *Form, index int) bool {
	for i := range f.Fields {
		if i == index && f.fieldFocusable(i) {
			return true
		}
	}
	return false
}

func TestAuthFieldVisibility(t *testing.T) {
	f := newServerForm(nil, nil, 80)
	if len(f.Fields) != 11 {
		t.Fatalf("field count = %d, want 11", len(f.Fields))
	}
	for _, field := range f.Fields {
		if field.Label == "Password ref" {
			t.Fatal("password ref field should not be shown")
		}
	}
	if f.Auth != authSSH {
		t.Fatalf("new server auth = %v, want SSH", f.Auth)
	}
	if hasField(f, serverFieldKeyPath) {
		t.Fatal("key path should be hidden for SSH config/agent")
	}
	if hasField(f, serverFieldCredential) {
		t.Fatal("credential should be hidden for SSH config/agent")
	}

	f.Auth = authKey
	if !hasField(f, serverFieldKeyPath) {
		t.Fatal("key path should be visible for key auth")
	}
	if hasField(f, serverFieldPassword) {
		t.Fatal("password should be hidden for key auth")
	}

	f.Auth = authPassword
	if hasField(f, serverFieldKeyPath) {
		t.Fatal("key path should be hidden for password auth")
	}
	if !hasField(f, serverFieldUsername) {
		t.Fatal("username should be visible for password auth")
	}
	if !hasField(f, serverFieldPassword) {
		t.Fatal("password should be visible for password auth")
	}

	f.Auth = authKeyPassword
	if !hasField(f, serverFieldKeyPath) {
		t.Fatal("key path should be visible for key+password auth")
	}
	if !hasField(f, serverFieldPassword) {
		t.Fatal("password should be visible for key+password auth")
	}

	f.Auth = authSaved
	if !hasField(f, serverFieldCredential) {
		t.Fatal("credential should be visible for saved credential auth")
	}
	if !hasField(f, serverFieldUsername) {
		t.Fatal("username should be visible below the credential")
	}
	if hasFocusableField(f, serverFieldUsername) {
		t.Fatal("username should be read-only for saved credential auth")
	}
	if hasField(f, serverFieldKeyPath) {
		t.Fatal("key path should be hidden for saved credential auth")
	}
	if hasField(f, serverFieldPassword) {
		t.Fatal("password should be hidden for saved credential auth")
	}

	f.Auth = authKeySaved
	if !hasField(f, serverFieldKeyPath) || !hasField(f, serverFieldCredential) {
		t.Fatal("key path and credential should be visible for key+saved credential auth")
	}
	if hasFocusableField(f, serverFieldUsername) {
		t.Fatal("username should be read-only for key+saved credential auth")
	}
}

func TestCycleAuthWraps(t *testing.T) {
	f := newServerForm(nil, nil, 80)
	f.cycleAuth(1)
	if f.Auth != authKey {
		t.Fatalf("auth = %v, want key", f.Auth)
	}
	if got := f.Fields[serverFieldAuth].Value; got != int(authKey) {
		t.Fatalf("select value = %d, want %d", got, int(authKey))
	}
	f.cycleAuth(-1)
	if f.Auth != authSSH {
		t.Fatalf("auth = %v, want SSH", f.Auth)
	}
	f.cycleAuth(-1)
	if f.Auth != authKeySaved {
		t.Fatalf("auth = %v, want key+saved credential after wrap", f.Auth)
	}
}

func TestAuthSaveMapping(t *testing.T) {
	cases := []struct {
		name      string
		auth      authMode
		keyPath   string
		ref       string
		cred      string
		wantKey   string
		wantRef   string
		wantCred  string
		wantError bool
	}{
		{name: "ssh clears all", auth: authSSH, keyPath: "~/.ssh/id", ref: "server/x", cred: "prod"},
		{name: "key clears ref", auth: authKey, keyPath: "~/.ssh/id", ref: "server/x", cred: "prod", wantKey: "~/.ssh/id"},
		{name: "password clears key", auth: authPassword, keyPath: "~/.ssh/id", ref: "server/x", cred: "prod", wantRef: "server/x"},
		{
			name: "key+password keeps both", auth: authKeyPassword,
			keyPath: "~/.ssh/id", ref: "server/x", cred: "prod", wantKey: "~/.ssh/id", wantRef: "server/x",
		},
		{name: "saved credential clears key and ref", auth: authSaved, keyPath: "~/.ssh/id", ref: "server/x", cred: "prod", wantCred: "prod"},
		{
			name: "key+saved credential keeps key", auth: authKeySaved,
			keyPath: "~/.ssh/id", ref: "server/x", cred: "prod", wantKey: "~/.ssh/id", wantCred: "prod",
		},
		{name: "key requires path", auth: authKey, wantError: true},
		{name: "saved requires credential", auth: authSaved, wantError: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newServerForm(nil, nil, 80)
			f.Fields[serverFieldDisplayName].Input.SetValue("web-01")
			f.Fields[serverFieldHost].Input.SetValue("10.0.1.10")
			f.Fields[serverFieldUsername].Input.SetValue("deploy")
			f.Auth = tc.auth
			f.Fields[serverFieldKeyPath].Input.SetValue(tc.keyPath)
			f.PasswordRef = tc.ref
			f.CredentialID = tc.cred

			server, err := f.serverValue()
			if tc.wantError {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("serverValue: %v", err)
			}
			if server.KeyPath != tc.wantKey {
				t.Fatalf("keyPath = %q, want %q", server.KeyPath, tc.wantKey)
			}
			if server.PasswordRef != tc.wantRef {
				t.Fatalf("passwordRef = %q, want %q", server.PasswordRef, tc.wantRef)
			}
			if server.CredentialID != tc.wantCred {
				t.Fatalf("credentialId = %q, want %q", server.CredentialID, tc.wantCred)
			}
			if tc.auth.hasCredential() && server.Username != "" {
				t.Fatalf("username = %q, want empty for credential auth", server.Username)
			}
		})
	}
}

func TestAuthDerivedWhenEditing(t *testing.T) {
	existing := config.Server{
		ID: "db", DisplayName: "DB", Host: "db.example.com", Port: 22,
		KeyPath: "~/.ssh/id", PasswordRef: "server/shared",
	}
	f := newServerForm([]string{"prod"}, &existing, 80)
	if f.Auth != authKeyPassword {
		t.Fatalf("auth = %v, want key+password", f.Auth)
	}
	if f.PasswordRef != "server/shared" {
		t.Fatalf("password ref = %q, want preserved", f.PasswordRef)
	}
	if got := f.Fields[serverFieldKeyPath].Input.Value(); got != "~/.ssh/id" {
		t.Fatalf("key path = %q", got)
	}
}

func TestAuthDerivedWithCredential(t *testing.T) {
	existing := config.Server{
		ID: "db", DisplayName: "DB", Host: "db.example.com", Port: 22,
		KeyPath: "~/.ssh/id", CredentialID: "prod",
	}
	f := newServerForm(nil, &existing, 80)
	if f.Auth != authKeySaved {
		t.Fatalf("auth = %v, want key+saved credential", f.Auth)
	}
	if f.CredentialID != "prod" {
		t.Fatalf("credential id = %q", f.CredentialID)
	}

	existing.KeyPath = ""
	f = newServerForm(nil, &existing, 80)
	if f.Auth != authSaved {
		t.Fatalf("auth = %v, want saved credential", f.Auth)
	}
}

func TestNewPasswordServerGetsRef(t *testing.T) {
	m := testModel(t)
	m.store = &fakeStore{}
	m.path = []string{"prod"}
	m.rebuildRows()

	m.form = newServerForm(m.path, nil, 80)
	m.form.Fields[serverFieldDisplayName].Input.SetValue("DB Two")
	m.form.Fields[serverFieldHost].Input.SetValue("db2.example.com")
	m.form.Auth = authPassword
	m.form.Fields[serverFieldPassword].Input.SetValue("secret")

	updated, _ := m.saveServerForm()
	m = updated.(Model)

	ref, ok := m.cfg.FindServerByID("db-two")
	if !ok {
		t.Fatal("new server not found")
	}
	if ref.Server.PasswordRef != "server/db-two" {
		t.Fatalf("password ref = %q, want server/db-two", ref.Server.PasswordRef)
	}
}

func TestFormNavigationSkipsHiddenFields(t *testing.T) {
	f := newServerForm(nil, nil, 80)
	f.Auth = authSSH
	f.Focus = serverFieldUsername

	f.next()
	if f.Focus != serverFieldDescription {
		t.Fatalf("focus = %d, want description (key path hidden)", f.Focus)
	}
	f.next()
	if f.Focus != serverFieldTags {
		t.Fatalf("focus = %d, want tags", f.Focus)
	}
	f.prev()
	if f.Focus != serverFieldDescription {
		t.Fatalf("focus = %d, want description", f.Focus)
	}

	f.Auth = authKey
	f.Focus = serverFieldAuth
	f.next()
	if f.Focus != serverFieldUsername {
		t.Fatalf("focus = %d, want username", f.Focus)
	}
	f.next()
	if f.Focus != serverFieldKeyPath {
		t.Fatalf("focus = %d, want key path", f.Focus)
	}

	f.Auth = authSaved
	f.Focus = serverFieldAuth
	f.next()
	if f.Focus != serverFieldCredential {
		t.Fatalf("focus = %d, want credential", f.Focus)
	}
	f.next()
	if f.Focus != serverFieldDescription {
		t.Fatalf("focus = %d, want description (username read-only)", f.Focus)
	}
}

func TestAuthCyclingViaUpdate(t *testing.T) {
	m := testModel(t)
	m.path = []string{"prod"}
	m.rebuildRows()
	m.form = newServerForm(m.path, nil, 80)
	m.mode = ModeServerForm
	m.form.focusCmd(serverFieldAuth)

	step := func(msg tea.KeyPressMsg) {
		updated, _ := m.Update(msg)
		m = updated.(Model)
	}

	step(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.form.Auth != authKey {
		t.Fatalf("right: auth = %v, want key", m.form.Auth)
	}
	step(tea.KeyPressMsg{Code: tea.KeySpace})
	if m.form.Auth != authPassword {
		t.Fatalf("space: auth = %v, want password", m.form.Auth)
	}
	step(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.form.Auth != authKey {
		t.Fatalf("left: auth = %v, want key", m.form.Auth)
	}
}
