package binpath

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeExecutable(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write executable: %v", err)
	}
}

func TestResolveUsesPATHForBareName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a shell script")
	}
	dir := t.TempDir()
	want := filepath.Join(dir, "ssh")
	writeExecutable(t, want)
	t.Setenv("PATH", dir)

	got, err := Resolve("ssh", dir, "ssh")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got != want {
		t.Fatalf("resolved %q, want %q", got, want)
	}
}

func TestResolveExpandsExplicitPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a shell script")
	}
	home := t.TempDir()
	base := t.TempDir()
	t.Setenv("HOME", home)

	homeExe := filepath.Join(home, "bin", "ssh")
	writeExecutable(t, homeExe)
	got, err := Resolve("~/bin/ssh", base, "ssh")
	if err != nil {
		t.Fatalf("Resolve ~: %v", err)
	}
	if got != homeExe {
		t.Fatalf("home path = %q, want %q", got, homeExe)
	}

	envExe := filepath.Join(base, "env-ssh")
	writeExecutable(t, envExe)
	t.Setenv("SSHERIF_TEST_SSH", envExe)
	got, err = Resolve("$SSHERIF_TEST_SSH", base, "ssh")
	if err != nil {
		t.Fatalf("Resolve env: %v", err)
	}
	if got != envExe {
		t.Fatalf("env path = %q, want %q", got, envExe)
	}

	relExe := filepath.Join(base, "tools", "ssh")
	writeExecutable(t, relExe)
	got, err = Resolve("./tools/ssh", base, "ssh")
	if err != nil {
		t.Fatalf("Resolve relative: %v", err)
	}
	if got != relExe {
		t.Fatalf("relative path = %q, want %q", got, relExe)
	}
}

func TestResolveReportsMissingExplicitPath(t *testing.T) {
	base := t.TempDir()
	if _, err := Resolve(filepath.Join(base, "missing-ssh"), base, "ssh"); err == nil {
		t.Fatal("expected an error for a missing executable")
	}
}
