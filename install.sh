#!/bin/sh
set -eu

version="${SILLO_VERSION:-v0.1.1}"
repo="wlimbok/sillo_cli"

os=$(uname -s)
case "$os" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *)
    echo "unsupported system: $os" >&2
    echo "On Windows, download sillo_${version}_windows_amd64.zip from https://github.com/${repo}/releases/tag/${version}" >&2
    exit 1
    ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *)
    echo "unsupported architecture: $arch" >&2
    exit 1
    ;;
esac

name="sillo_${version}_${os}_${arch}"
url="https://github.com/${repo}/releases/download/${version}/${name}.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

curl -fsSL "$url" -o "$tmp/sillo.tar.gz"
tar -xzf "$tmp/sillo.tar.gz" -C "$tmp"

if [ -w /usr/local/bin ]; then
  dest=/usr/local/bin
else
  dest="${HOME}/.local/bin"
  mkdir -p "$dest"
fi

install -m 755 "$tmp/sillo" "$dest/sillo"
mkdir -p "${HOME}/.sillo"
echo "installed ${dest}/sillo"
case ":$PATH:" in
  *":${dest}:"*) ;;
  *) echo "add ${dest} to PATH" >&2 ;;
esac
