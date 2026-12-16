package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const defaultRepo = "yellowscope/ssherif"

type Options struct {
	CurrentVersion string
	Repo           string
	DownloadBase   string
	ReleaseURL     string
	Token          string
	GOOS           string
	GOARCH         string
	Executable     string
	Client         *http.Client
}

type Result struct {
	Version string
	Asset   string
	Updated bool
}

type release struct {
	TagName string         `json:"tag_name"`
	Assets  []releaseAsset `json:"assets"`
}

type releaseAsset struct {
	Name               string `json:"name"`
	URL                string `json:"url"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

func Run(opts Options) (Result, error) {
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := opts.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	assetName, err := AssetName(goos, goarch)
	if err != nil {
		return Result{}, err
	}

	repo := opts.Repo
	if repo == "" {
		repo = defaultRepo
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}

	releaseURL := opts.ReleaseURL
	if releaseURL == "" {
		releaseURL = "https://api.github.com/repos/" + repo + "/releases/latest"
	}

	rel, relOK := release{}, false
	if fetched, fetchErr := fetchRelease(client, releaseURL, opts.Token); fetchErr == nil {
		rel = fetched
		relOK = true
	}

	var latestTag string
	if relOK {
		latestTag = strings.TrimSpace(rel.TagName)
		if sameVersion(latestTag, opts.CurrentVersion) {
			return Result{Version: latestTag, Asset: assetName, Updated: false}, nil
		}
	}

	assetURL, checksumURL, useAPI, err := assetURLs(rel, relOK, opts.DownloadBase, repo, assetName, opts.Token)
	if err != nil {
		return Result{}, err
	}
	accept := ""
	if useAPI {
		accept = "application/octet-stream"
	}

	checksumData, err := download(client, checksumURL, opts.Token, accept)
	if err != nil {
		return Result{}, err
	}
	assetData, err := download(client, assetURL, opts.Token, accept)
	if err != nil {
		return Result{}, err
	}

	expected, err := FindChecksum(checksumData, assetName)
	if err != nil {
		return Result{}, err
	}
	if err := VerifySHA256(assetData, expected); err != nil {
		return Result{}, err
	}

	binaryName := "ssherif"
	if goos == "windows" {
		binaryName = "ssherif.exe"
	}
	binary, err := ExtractBinary(assetName, assetData, binaryName)
	if err != nil {
		return Result{}, err
	}

	target := opts.Executable
	if target == "" {
		target, err = os.Executable()
		if err != nil {
			return Result{}, fmt.Errorf("locate current executable: %w", err)
		}
		if resolved, resolveErr := filepath.EvalSymlinks(target); resolveErr == nil {
			target = resolved
		}
	}
	if err := replaceExecutable(target, binary, goos); err != nil {
		return Result{}, fmt.Errorf("replace %s: %w", target, err)
	}
	return Result{Version: latestTag, Asset: assetName, Updated: true}, nil
}

func AssetName(goos, goarch string) (string, error) {
	switch goos + "-" + goarch {
	case "linux-amd64", "darwin-amd64", "darwin-arm64":
		return fmt.Sprintf("ssherif_%s_%s.tar.gz", goos, goarch), nil
	case "windows-amd64":
		return "ssherif_windows_amd64.zip", nil
	default:
		return "", fmt.Errorf("unsupported platform %s-%s", goos, goarch)
	}
}

func sameVersion(latest, current string) bool {
	normLatest := NormalizeVersion(latest)
	normCurrent := NormalizeVersion(current)
	if normLatest == "" || normCurrent == "" || normCurrent == "dev" {
		return false
	}
	return normLatest == normCurrent
}

func NormalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	return v
}

func FindChecksum(checksums []byte, asset string) (string, error) {
	for _, line := range strings.Split(string(checksums), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if name == asset {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("checksum for %s not found in checksums.txt", asset)
}

func VerifySHA256(data []byte, expected string) error {
	expected = strings.ToLower(strings.TrimSpace(expected))
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", expected, actual)
	}
	return nil
}

func ExtractBinary(assetName string, data []byte, binaryName string) ([]byte, error) {
	switch {
	case strings.HasSuffix(assetName, ".zip"):
		return extractZip(data, binaryName)
	case strings.HasSuffix(assetName, ".tar.gz"):
		return extractTarGz(data, binaryName)
	default:
		return nil, fmt.Errorf("unsupported archive format: %s", assetName)
	}
}

func extractTarGz(data []byte, binaryName string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read archive: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		if path.Base(hdr.Name) != binaryName {
			continue
		}
		return io.ReadAll(tr)
	}
	return nil, fmt.Errorf("%s not found in archive", binaryName)
}

func extractZip(data []byte, binaryName string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("read archive: %w", err)
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || path.Base(f.Name) != binaryName {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("read archive: %w", err)
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
	return nil, fmt.Errorf("%s not found in archive", binaryName)
}

func replaceExecutable(target string, data []byte, goos string) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ssherif-update-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		cleanup()
		return err
	}

	if goos == "windows" {
		oldName := target + ".old"
		_ = os.Remove(oldName)
		if err := os.Rename(target, oldName); err != nil && !os.IsNotExist(err) {
			cleanup()
			return err
		}
		if err := os.Rename(tmpName, target); err != nil {
			_ = os.Rename(oldName, target)
			cleanup()
			return err
		}
		_ = os.Remove(oldName)
		return nil
	}

	if err := os.Rename(tmpName, target); err != nil {
		cleanup()
		return err
	}
	return nil
}

func fetchRelease(client *http.Client, url, token string) (release, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ssherif-updater")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return release{}, fmt.Errorf("release lookup returned %s", resp.Status)
	}
	var rel release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return release{}, err
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return release{}, errors.New("release lookup returned no tag")
	}
	return rel, nil
}

func assetURLs(rel release, relOK bool, downloadBase, repo, assetName, token string) (assetURL, checksumURL string, useAPI bool, err error) {
	if relOK {
		var assetInfo, checksumInfo *releaseAsset
		for i := range rel.Assets {
			switch rel.Assets[i].Name {
			case assetName:
				assetInfo = &rel.Assets[i]
			case "checksums.txt":
				checksumInfo = &rel.Assets[i]
			}
		}
		if assetInfo == nil {
			return "", "", false, fmt.Errorf("asset %s not found in latest release", assetName)
		}
		if checksumInfo == nil {
			return "", "", false, errors.New("checksums.txt not found in latest release")
		}
		if token != "" {
			return assetInfo.URL, checksumInfo.URL, true, nil
		}
		if assetInfo.BrowserDownloadURL != "" && checksumInfo.BrowserDownloadURL != "" {
			return assetInfo.BrowserDownloadURL, checksumInfo.BrowserDownloadURL, false, nil
		}
	}
	base := strings.TrimRight(downloadBase, "/")
	if base == "" {
		base = "https://github.com/" + repo + "/releases/latest/download"
	}
	return base + "/" + assetName, base + "/checksums.txt", false, nil
}

func download(client *http.Client, url, token, accept string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ssherif-updater")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}
