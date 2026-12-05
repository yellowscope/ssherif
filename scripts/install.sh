#!/bin/sh
set -eu

repo="${SSHERIF_REPO:-yellowscope/ssherif}"
install_dir="${SSHERIF_INSTALL_DIR:-${HOME}/.local/bin}"
download_base="${SSHERIF_DOWNLOAD_BASE:-https://github.com/${repo}/releases/latest/download}"
download_base="${download_base%/}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux|darwin) ;;
  *)
    printf 'ssherif: unsupported operating system: %s\n' "$os" >&2
    exit 1
    ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *)
    printf 'ssherif: unsupported architecture: %s\n' "$arch" >&2
    exit 1
    ;;
esac

case "${os}-${arch}" in
  linux-amd64|darwin-amd64|darwin-arm64) ;;
  *)
    printf 'ssherif: no release available for %s-%s\n' "$os" "$arch" >&2
    exit 1
    ;;
esac

asset="ssherif_${os}_${arch}.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

download() {
  url="$1"
  dest="$2"
  curl -fsSL "$url" -o "$dest"
}

if [ -n "${SSHERIF_DOWNLOAD_BASE:-}" ]; then
  download "${download_base}/${asset}" "${tmp}/${asset}"
  download "${download_base}/checksums.txt" "${tmp}/checksums.txt"
elif [ -n "${GITHUB_TOKEN:-}" ]; then
  if ! command -v gh >/dev/null 2>&1; then
    printf 'ssherif: GITHUB_TOKEN is set but gh is not installed; install gh to download a private release\n' >&2
    exit 1
  fi
  GH_TOKEN="${GITHUB_TOKEN}" gh release download --repo "$repo" \
    --pattern "$asset" --pattern checksums.txt --dir "$tmp" --clobber
else
  download "${download_base}/${asset}" "${tmp}/${asset}"
  download "${download_base}/checksums.txt" "${tmp}/checksums.txt"
fi

if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "${tmp}/${asset}" | awk '{print $1}')
elif command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "${tmp}/${asset}" | awk '{print $1}')
else
  printf 'ssherif: warning: no SHA-256 tool found; skipping checksum verification\n' >&2
  actual=""
fi

if [ -n "$actual" ]; then
  expected=$(awk -v name="$asset" '$2 == name {print $1; exit}' "${tmp}/checksums.txt")
  if [ -z "$expected" ]; then
    printf 'ssherif: checksum for %s not found in checksums.txt\n' "$asset" >&2
    exit 1
  fi
  if [ "$actual" != "$expected" ]; then
    printf 'ssherif: checksum mismatch for %s\n' "$asset" >&2
    exit 1
  fi
fi

tar -xzf "${tmp}/${asset}" -C "$tmp" ssherif
mkdir -p "$install_dir"
install -m 0755 "${tmp}/ssherif" "${install_dir}/ssherif"

printf 'ssherif installed to %s\n' "${install_dir}/ssherif"
case ":${PATH}:" in
  *":${install_dir}:"*) ;;
  *)
    printf 'Add it to PATH, for example:\n  export PATH="%s:$PATH"\n' "$install_dir"
    ;;
esac
