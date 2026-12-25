package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ssherif/internal/config"
	"ssherif/internal/credentials"
)

type cliFakeStore struct {
	secrets map[string]string
}

func (f *cliFakeStore) Get(ref string) (string, error) {
	if secret, ok := f.secrets[ref]; ok {
		return secret, nil
	}
	return "", credentials.ErrNotFound
}

func (f *cliFakeStore) Set(ref, secret string) error {
	if f.secrets == nil {
		f.secrets = map[string]string{}
	}
	f.secrets[ref] = secret
	return nil
}

func (f *cliFakeStore) Delete(ref string) error {
	delete(f.secrets, ref)
	return nil
}

func captureCLIOutput(t *testing.T, fn func() int) (int, string, string) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout, os.Stderr = outW, errW
	code := fn()
	outW.Close()
	errW.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	outBuf := make([]byte, 0, 4096)
	errBuf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, readErr := outR.Read(tmp)
		outBuf = append(outBuf, tmp[:n]...)
		if readErr != nil {
			break
		}
	}
	for {
		n, readErr := errR.Read(tmp)
		errBuf = append(errBuf, tmp[:n]...)
		if readErr != nil {
			break
		}
	}
	outR.Close()
	errR.Close()
	return code, string(outBuf), string(errBuf)
}

func captureCLIStdin(t *testing.T, input string, fn func() int) int {
	t.Helper()
	old := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	if _, err := w.WriteString(input); err != nil {
		t.Fatalf("write stdin: %v", err)
	}
	w.Close()
	os.Stdin = r
	code := fn()
	os.Stdin = old
	r.Close()
	return code
}

func sampleConfig() *config.Config {
	cfg := config.New()
	cfg.Settings.SSHBinary = "/usr/local/bin/ssh"
	cfg.Settings.TmuxBinary = "/usr/local/bin/tmux"
	cfg.Credentials = []config.Credential{
		{ID: "ops", Name: "Ops", Username: "deploy", PasswordRef: "credential/ops"},
	}
	cfg.Groups = []config.Group{
		{
			ID:   "production",
			Name: "Production",
			Tags: []string{"prod"},
			Servers: []config.Server{
				{
					ID:           "web-1",
					DisplayName:  "Web 1",
					Host:         "web1.example.com",
					Port:         22,
					Username:     "deploy",
					PasswordRef:  "server/web-1",
					CredentialID: "ops",
				},
			},
		},
	}
	return cfg
}

func TestConfigExportAndImportReplaceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "source.json")
	if err := sampleConfig().Save(sourcePath); err != nil {
		t.Fatalf("Save: %v", err)
	}
	exportPath := filepath.Join(dir, "export.json")

	code, stdout, stderr := captureCLIOutput(t, func() int {
		return configExport([]string{"--config", sourcePath, exportPath})
	})
	if code != 0 {
		t.Fatalf("export code = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, "Exported config to "+exportPath) {
		t.Fatalf("export stdout = %q", stdout)
	}
	if !strings.Contains(stderr, "secrets stay in the OS keychain") {
		t.Fatalf("export stderr = %q", stderr)
	}

	targetPath := filepath.Join(dir, "target.json")
	store := &cliFakeStore{secrets: map[string]string{"credential/ops": "pw", "server/web-1": "pw"}}
	code, stdout, stderr = captureCLIOutput(t, func() int {
		return configImport([]string{"--config", targetPath, "--replace", exportPath}, store)
	})
	if code != 0 {
		t.Fatalf("import code = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, "Created config") {
		t.Fatalf("import stdout = %q", stdout)
	}
	loaded := reloadTestConfig(t, targetPath)
	if loaded.Settings.SSHBinary != "/usr/local/bin/ssh" {
		t.Fatalf("sshBinary = %q", loaded.Settings.SSHBinary)
	}
	if len(loaded.AllServers()) != 1 || loaded.AllServers()[0].Server.ID != "web-1" {
		t.Fatalf("servers = %+v", loaded.AllServers())
	}
	if backups, err := config.ListBackups(targetPath); err != nil || len(backups) != 0 {
		t.Fatalf("backups = %v err = %v; expected none for new config", backups, err)
	}
	if strings.Contains(stderr, "not in this keychain") {
		t.Fatalf("unexpected missing secret warning: %q", stderr)
	}
}

func TestConfigExportStdoutAndImportStdin(t *testing.T) {
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "source.json")
	if err := sampleConfig().Save(sourcePath); err != nil {
		t.Fatalf("Save: %v", err)
	}
	code, stdout, stderr := captureCLIOutput(t, func() int {
		return configExport([]string{"--config", sourcePath})
	})
	if code != 0 {
		t.Fatalf("export code = %d, stderr = %s", code, stderr)
	}
	exported, err := config.Parse([]byte(stdout))
	if err != nil {
		t.Fatalf("stdout is not pure config JSON: %v\n%s", err, stdout)
	}
	if len(exported.AllServers()) != 1 {
		t.Fatalf("exported servers = %+v", exported.AllServers())
	}

	targetPath := filepath.Join(dir, "target.json")
	store := &cliFakeStore{secrets: map[string]string{"credential/ops": "pw", "server/web-1": "pw"}}
	code = captureCLIStdin(t, stdout, func() int {
		var importCode int
		importCode, _, _ = captureCLIOutput(t, func() int {
			return configImport([]string{"--config", targetPath, "--replace", "-"}, store)
		})
		return importCode
	})
	if code != 0 {
		t.Fatalf("stdin import code = %d", code)
	}
	loaded := reloadTestConfig(t, targetPath)
	if loaded.AllServers()[0].Server.ID != "web-1" {
		t.Fatalf("imported servers = %+v", loaded.AllServers())
	}
}

func TestConfigImportMergeBacksUpAndRevertRestores(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "config.json")
	initial := config.New()
	initial.Settings.SSHBinary = "/bin/old-ssh"
	initial.Servers = []config.Server{
		{ID: "old", DisplayName: "Old", Host: "old.example.com", Port: 22, Username: "deploy"},
	}
	initial.Groups = []config.Group{{
		ID:      "prod",
		Name:    "Production",
		Tags:    []string{"prod"},
		Servers: []config.Server{{ID: "db", DisplayName: "DB", Host: "db.example.com", Port: 22, Username: "deploy"}},
	}}
	if err := initial.Save(targetPath); err != nil {
		t.Fatalf("Save initial: %v", err)
	}
	originalBytes, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("read initial: %v", err)
	}

	imported := config.New()
	imported.Settings.SSHBinary = "/bin/new-ssh"
	imported.Servers = []config.Server{
		{ID: "dupe", DisplayName: "Duplicate", Host: "OLD.example.com", Port: 22, Username: "deploy"},
		{ID: "new", DisplayName: "New", Host: "new.example.com", Port: 22, Username: "admin"},
	}
	imported.Groups = []config.Group{
		{
			ID:   "import-prod",
			Name: "production",
			Tags: []string{"prod", "shared"},
			Servers: []config.Server{
				{ID: "web", DisplayName: "Web", Host: "web.example.com", Port: 22, Username: "deploy"},
			},
		},
		{ID: "lab", Name: "Lab"},
	}
	importPath := filepath.Join(dir, "import.json")
	if err := imported.Save(importPath); err != nil {
		t.Fatalf("Save import: %v", err)
	}

	store := &cliFakeStore{}
	code, stdout, stderr := captureCLIOutput(t, func() int {
		return configImport([]string{"--config", targetPath, importPath}, store)
	})
	if code != 0 {
		t.Fatalf("import code = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, "2 server(s) added, 1 duplicate(s) skipped") {
		t.Fatalf("import stdout = %q", stdout)
	}

	backups, err := config.ListBackups(targetPath)
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %v err = %v", backups, err)
	}
	backupBytes, err := os.ReadFile(backups[0])
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(backupBytes) != string(originalBytes) {
		t.Fatalf("backup is not the raw previous config")
	}

	merged := reloadTestConfig(t, targetPath)
	if merged.Settings.SSHBinary != "/bin/old-ssh" {
		t.Fatalf("settings changed without --settings: %q", merged.Settings.SSHBinary)
	}
	if len(merged.AllServers()) != 4 {
		t.Fatalf("merged servers = %+v", merged.AllServers())
	}

	code, stdout, stderr = captureCLIOutput(t, func() int {
		return configRevert([]string{"--config", targetPath})
	})
	if code != 0 {
		t.Fatalf("revert code = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, "Restored config from") {
		t.Fatalf("revert stdout = %q", stdout)
	}
	restored := reloadTestConfig(t, targetPath)
	if len(restored.AllServers()) != 2 || restored.Settings.SSHBinary != "/bin/old-ssh" {
		t.Fatalf("restored config = %+v settings=%q", restored.AllServers(), restored.Settings.SSHBinary)
	}
	if backupsAfter, err := config.ListBackups(targetPath); err != nil || len(backupsAfter) != 1 {
		t.Fatalf("revert should not create backups: %v err=%v", backupsAfter, err)
	}

	code, _, _ = captureCLIOutput(t, func() int {
		return configImport([]string{"--config", targetPath, "--settings", importPath}, store)
	})
	if code != 0 {
		t.Fatalf("import --settings code = %d", code)
	}
	if got := reloadTestConfig(t, targetPath).Settings.SSHBinary; got != "/bin/new-ssh" {
		t.Fatalf("sshBinary after --settings = %q", got)
	}
}

func TestConfigImportInvalidLeavesConfigUntouched(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, "config.json")
	if err := sampleConfig().Save(targetPath); err != nil {
		t.Fatalf("Save: %v", err)
	}
	before, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	badPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badPath, []byte(`{"version": 999}`), 0o600); err != nil {
		t.Fatalf("write bad: %v", err)
	}
	code, _, stderr := captureCLIOutput(t, func() int {
		return configImport([]string{"--config", targetPath, badPath}, &cliFakeStore{})
	})
	if code == 0 {
		t.Fatal("expected invalid import to fail")
	}
	if !strings.Contains(stderr, "invalid import") {
		t.Fatalf("stderr = %q", stderr)
	}
	after, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if string(after) != string(before) {
		t.Fatal("invalid import modified the config")
	}
	if backups, err := config.ListBackups(targetPath); err != nil || len(backups) != 0 {
		t.Fatalf("invalid import created backups: %v err=%v", backups, err)
	}
}

func TestConfigBackupListAndRevertSpecific(t *testing.T) {
	dir := t.TempDir()
	missingPath := filepath.Join(dir, "missing.json")
	code, _, _ := captureCLIOutput(t, func() int {
		return configBackup([]string{"--config", missingPath})
	})
	if code == 0 {
		t.Fatal("expected backup without config to fail")
	}

	path := filepath.Join(dir, "config.json")
	cfg1 := config.New()
	cfg1.Servers = []config.Server{{ID: "one", DisplayName: "One", Host: "one.example.com", Port: 22}}
	if err := cfg1.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	code, stdout, stderr := captureCLIOutput(t, func() int {
		return configBackup([]string{"--config", path})
	})
	if code != 0 || !strings.Contains(stdout, "Backed up config to") {
		t.Fatalf("backup1 code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	backups1, err := config.ListBackups(path)
	if err != nil || len(backups1) != 1 {
		t.Fatalf("backups1 = %v err=%v", backups1, err)
	}
	firstBackup := filepath.Base(backups1[0])

	cfg2 := config.New()
	cfg2.Servers = []config.Server{{ID: "two", DisplayName: "Two", Host: "two.example.com", Port: 22}}
	if err := cfg2.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	code, _, _ = captureCLIOutput(t, func() int {
		return configBackup([]string{"--config", path})
	})
	if code != 0 {
		t.Fatalf("backup2 code = %d", code)
	}
	backups2, err := config.ListBackups(path)
	if err != nil || len(backups2) != 2 {
		t.Fatalf("backups2 = %v err=%v", backups2, err)
	}
	secondBackup := filepath.Base(backups2[0])

	code, stdout, stderr = captureCLIOutput(t, func() int {
		return configBackups([]string{"--config", path})
	})
	if code != 0 {
		t.Fatalf("backups code = %d stderr = %s", code, stderr)
	}
	lines := strings.Fields(strings.TrimSpace(stdout))
	if len(lines) != 2 || lines[0] != secondBackup || lines[1] != firstBackup {
		t.Fatalf("backups output = %q (want %s then %s)", stdout, secondBackup, firstBackup)
	}

	code, _, stderr = captureCLIOutput(t, func() int {
		return configRevert([]string{"--config", path, firstBackup})
	})
	if code != 0 {
		t.Fatalf("revert specific code = %d stderr = %s", code, stderr)
	}
	if got := reloadTestConfig(t, path).AllServers()[0].Server.ID; got != "one" {
		t.Fatalf("reverted server = %q, want one", got)
	}

	code, _, stderr = captureCLIOutput(t, func() int {
		return configRevert([]string{"--config", path})
	})
	if code != 0 {
		t.Fatalf("revert latest code = %d stderr = %s", code, stderr)
	}
	if got := reloadTestConfig(t, path).AllServers()[0].Server.ID; got != "two" {
		t.Fatalf("reverted latest server = %q, want two", got)
	}

	code, _, _ = captureCLIOutput(t, func() int {
		return configRevert([]string{"--config", path, "../config.json"})
	})
	if code != 2 {
		t.Fatalf("path traversal revert code = %d, want 2", code)
	}
}

func TestConfigImportReportsMissingSecrets(t *testing.T) {
	dir := t.TempDir()
	imported := config.New()
	imported.Servers = []config.Server{{
		ID:          "web",
		DisplayName: "Web",
		Host:        "web.example.com",
		Port:        22,
		PasswordRef: "server/web",
	}}
	importPath := filepath.Join(dir, "import.json")
	if err := imported.Save(importPath); err != nil {
		t.Fatalf("Save: %v", err)
	}
	targetPath := filepath.Join(dir, "config.json")
	store := &cliFakeStore{secrets: map[string]string{}}
	code, _, stderr := captureCLIOutput(t, func() int {
		return configImport([]string{"--config", targetPath, importPath}, store)
	})
	if code != 0 {
		t.Fatalf("import code = %d stderr = %s", code, stderr)
	}
	if !strings.Contains(stderr, `ssherif secret set server/web`) {
		t.Fatalf("missing secret warning absent: %q", stderr)
	}
}

func TestConfigHelpAndUnknownCommand(t *testing.T) {
	code, stdout, _ := captureCLIOutput(t, func() int {
		return runConfig([]string{"help"}, &cliFakeStore{})
	})
	if code != 0 {
		t.Fatalf("help code = %d", code)
	}
	for _, want := range []string{"config export", "config import", "config backup", "config backups", "config revert"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("help missing %q:\n%s", want, stdout)
		}
	}
	code, _, _ = captureCLIOutput(t, func() int {
		return runConfig([]string{"nope"}, &cliFakeStore{})
	})
	if code != 2 {
		t.Fatalf("unknown command code = %d, want 2", code)
	}
}
