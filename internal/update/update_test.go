package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssetName(t *testing.T) {
	cases := map[string]string{
		"linux-amd64":   "ssherif_linux_amd64.tar.gz",
		"darwin-amd64":  "ssherif_darwin_amd64.tar.gz",
		"darwin-arm64":  "ssherif_darwin_arm64.tar.gz",
		"windows-amd64": "ssherif_windows_amd64.zip",
	}
	for platform, want := range cases {
		parts := strings.Split(platform, "-")
		got, err := AssetName(parts[0], parts[1])
		if err != nil {
			t.Fatalf("AssetName(%q): %v", platform, err)
		}
		if got != want {
			t.Fatalf("AssetName(%q) = %q, want %q", platform, got, want)
		}
	}
	if _, err := AssetName("linux", "arm64"); err == nil {
		t.Fatal("expected unsupported platform error")
	}
}

func TestFindChecksumAndVerify(t *testing.T) {
	data := []byte("payload")
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	checksums := []byte(fmt.Sprintf("deadbeef  other.tar.gz\n%s  asset.tar.gz\n", hash))

	expected, err := FindChecksum(checksums, "asset.tar.gz")
	if err != nil {
		t.Fatalf("FindChecksum: %v", err)
	}
	if expected != hash {
		t.Fatalf("expected = %q", expected)
	}
	if err := VerifySHA256(data, expected); err != nil {
		t.Fatalf("VerifySHA256: %v", err)
	}
	if err := VerifySHA256([]byte("tampered"), expected); err == nil {
		t.Fatal("expected mismatch error")
	}
	if _, err := FindChecksum(checksums, "missing.tar.gz"); err == nil {
		t.Fatal("expected missing checksum error")
	}
}

func makeTarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}); err != nil {
		t.Fatalf("WriteHeader: %v", err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return buf.Bytes()
}

func makeZip(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatalf("zip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestExtractBinary(t *testing.T) {
	payload := []byte("binary-content")
	tarData := makeTarGz(t, "ssherif", payload)
	got, err := ExtractBinary("ssherif_linux_amd64.tar.gz", tarData, "ssherif")
	if err != nil {
		t.Fatalf("ExtractBinary tar: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("tar payload = %q", got)
	}

	zipData := makeZip(t, "ssherif.exe", payload)
	got, err = ExtractBinary("ssherif_windows_amd64.zip", zipData, "ssherif.exe")
	if err != nil {
		t.Fatalf("ExtractBinary zip: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("zip payload = %q", got)
	}

	if _, err := ExtractBinary("ssherif_linux_amd64.tar.gz", tarData, "missing"); err == nil {
		t.Fatal("expected missing binary error")
	}
}

func TestReplaceExecutable(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		dir := t.TempDir()
		target := filepath.Join(dir, "ssherif")
		if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
			t.Fatalf("write old: %v", err)
		}
		if err := replaceExecutable(target, []byte("new"), goos); err != nil {
			t.Fatalf("replaceExecutable(%s): %v", goos, err)
		}
		got, err := os.ReadFile(target)
		if err != nil {
			t.Fatalf("read target: %v", err)
		}
		if string(got) != "new" {
			t.Fatalf("%s target = %q", goos, got)
		}
		info, err := os.Stat(target)
		if err != nil {
			t.Fatalf("stat target: %v", err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("%s target is not executable: %v", goos, info.Mode())
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read dir: %v", err)
		}
		if len(entries) != 1 {
			t.Fatalf("%s left extra files: %v", goos, entries)
		}
	}
}

func TestRunDownloadsAndReplaces(t *testing.T) {
	payload := []byte("updated-binary")
	assetName, err := AssetName("linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	archive := makeTarGz(t, "ssherif", payload)
	sum := sha256.Sum256(archive)
	checksum := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			rel := release{TagName: "v2.0.0"}
			rel.Assets = []releaseAsset{
				{Name: assetName, BrowserDownloadURL: server.URL + "/download/" + assetName},
				{Name: "checksums.txt", BrowserDownloadURL: server.URL + "/download/checksums.txt"},
			}
			if err := json.NewEncoder(w).Encode(rel); err != nil {
				t.Errorf("encode release: %v", err)
			}
		case "/download/" + assetName:
			_, _ = w.Write(archive)
		case "/download/checksums.txt":
			_, _ = w.Write([]byte(checksum))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "ssherif")
	if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := Run(Options{
		CurrentVersion: "1.0.0",
		GOOS:           "linux",
		GOARCH:         "amd64",
		Executable:     target,
		ReleaseURL:     server.URL + "/release",
		Client:         server.Client(),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !result.Updated || result.Version != "v2.0.0" || result.Asset != assetName {
		t.Fatalf("result = %#v", result)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("target = %q", got)
	}
}

func TestRunAlreadyUpToDate(t *testing.T) {
	requested := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/release" {
			requested = true
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(release{TagName: "v1.2.3"})
	}))
	defer server.Close()

	result, err := Run(Options{
		CurrentVersion: "1.2.3",
		GOOS:           "linux",
		GOARCH:         "amd64",
		Executable:     filepath.Join(t.TempDir(), "ssherif"),
		ReleaseURL:     server.URL + "/release",
		Client:         server.Client(),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Updated {
		t.Fatalf("expected up to date, got %#v", result)
	}
	if requested {
		t.Fatal("downloaded files despite being up to date")
	}
}

func TestRunFallsBackToDownloadBase(t *testing.T) {
	payload := []byte("fallback-binary")
	assetName := "ssherif_windows_amd64.zip"
	archive := makeZip(t, "ssherif.exe", payload)
	sum := sha256.Sum256(archive)
	checksum := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			http.Error(w, "rate limited", http.StatusForbidden)
		case "/mirror/" + assetName:
			_, _ = w.Write(archive)
		case "/mirror/checksums.txt":
			_, _ = w.Write([]byte(checksum))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "ssherif.exe")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	result, err := Run(Options{
		CurrentVersion: "dev",
		GOOS:           "windows",
		GOARCH:         "amd64",
		Executable:     target,
		ReleaseURL:     server.URL + "/release",
		DownloadBase:   server.URL + "/mirror",
		Client:         server.Client(),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !result.Updated || result.Version != "" {
		t.Fatalf("result = %#v", result)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("target = %q", got)
	}
}

func TestRunChecksumMismatch(t *testing.T) {
	assetName := "ssherif_linux_amd64.tar.gz"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			_ = json.NewEncoder(w).Encode(release{
				TagName: "v9.9.9",
				Assets: []releaseAsset{
					{Name: assetName, BrowserDownloadURL: serverURL(r) + "/asset"},
					{Name: "checksums.txt", BrowserDownloadURL: serverURL(r) + "/sums"},
				},
			})
		case "/asset":
			_, _ = w.Write([]byte("tampered"))
		case "/sums":
			_, _ = w.Write([]byte(strings.Repeat("0", 64) + "  " + assetName + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	_, err := Run(Options{
		CurrentVersion: "dev",
		GOOS:           "linux",
		GOARCH:         "amd64",
		Executable:     filepath.Join(t.TempDir(), "ssherif"),
		ReleaseURL:     server.URL + "/release",
		Client:         server.Client(),
	})
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got %v", err)
	}
}

func serverURL(r *http.Request) string {
	return "http://" + r.Host
}
