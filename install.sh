#!/bin/sh
set -eu

version="${SILLO_VERSION:-v0.1.2}"
repo="wlimbok/sillo_cli"

os=$(uname -s)
case "$os" in
  Darwin) os=darwin; kind=tar ;;
  Linux) os=linux; kind=tar ;;
  MINGW*|MSYS*|CYGWIN*) os=windows; kind=zip ;;
  *)
    echo "unsupported system: $os" >&2
    echo "On Windows, run: irm https://raw.githubusercontent.com/wlimbok/sillo_cli/main/install.ps1 | iex" >&2
    echo "It downloads the amd64 or arm64 zip from https://www.sillo.work/download/ and uses GitHub if that file is not a release archive." >&2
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

if [ "$kind" = "zip" ]; then
  ext=zip
  binname=sillo.exe
else
  ext=tar.gz
  binname=sillo
fi
name="sillo_${version}_${os}_${arch}.${ext}"
own="https://www.sillo.work/download/${name}"
github="https://github.com/${repo}/releases/download/${version}/${name}"
own_sums="https://www.sillo.work/download/SHA256SUMS"
github_sums="https://github.com/${repo}/releases/download/${version}/SHA256SUMS"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

file_sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print tolower($1)}'
    return
  fi
  shasum -a 256 "$1" | awk '{print tolower($1)}'
}

looks_like_html() {
  awk '
    {
      gsub(/\r/, "")
      if ($0 ~ /^[ \t]*$/) next
      if ($0 ~ /^[ \t]*</) found = 1
      exit
    }
    END { exit found ? 0 : 1 }
  ' "$1"
}

archive_ok() {
  if [ "$kind" = "zip" ]; then
    unzip -t "$tmp/pkg" sillo.exe >"$tmp/list" 2>/dev/null || return 1
    return 0
  fi
  tar -tzf "$tmp/pkg" >"$tmp/list" 2>/dev/null || return 1
  grep -qx -e sillo -e ./sillo "$tmp/list"
}

checksum_ok() {
  sums_url=$1
  if ! curl -fsSL "$sums_url" -o "$tmp/sums" 2>/dev/null; then
    return 0
  fi
  if looks_like_html "$tmp/sums"; then
    return 0
  fi
  want=$(awk -v name="$name" '
    NF == 2 && $1 ~ /^[0-9A-Fa-f]{64}$/ {
      listed = 1
      file = $2
      sub(/^\*/, "", file)
      if (file == name) want = tolower($1)
    }
    END {
      if (!listed) { print "skip"; exit }
      if (want == "") { print "missing"; exit }
      print want
    }
  ' "$tmp/sums")
  if [ "$want" = "skip" ]; then
    return 0
  fi
  if [ "$want" = "missing" ]; then
    return 1
  fi
  got=$(file_sha256 "$tmp/pkg")
  [ "$got" = "$want" ]
}

take() {
  url=$1
  sums_url=$2
  rm -rf "$tmp/payload"
  mkdir -p "$tmp/payload"
  rm -f "$tmp/pkg" "$tmp/list" "$tmp/sums"
  curl -fsSL "$url" -o "$tmp/pkg" 2>/dev/null || return 1
  archive_ok || return 1
  checksum_ok "$sums_url" || return 1
  if [ "$kind" = "zip" ]; then
    mode=$(unzip -Z "$tmp/pkg" sillo.exe 2>/dev/null | awk 'NR==1 { print $1; exit }')
    case "$mode" in
      l*|d*) return 1 ;;
    esac
    unzip -p "$tmp/pkg" sillo.exe >"$tmp/payload/sillo.exe" || return 1
  else
    member=$(grep -x -e sillo -e ./sillo "$tmp/list" | awk 'NR == 1 { print; exit }')
    [ -n "$member" ] || return 1
    tar -xzf "$tmp/pkg" -C "$tmp/payload" "$member" || return 1
  fi
  if [ -L "$tmp/payload/$binname" ] || [ ! -f "$tmp/payload/$binname" ] || [ ! -s "$tmp/payload/$binname" ]; then
    return 1
  fi
}

if ! take "$own" "$own_sums"; then
  take "$github" "$github_sums" || {
    echo "download failed" >&2
    exit 1
  }
fi

if [ "$os" = "windows" ]; then
  dest="${HOME}/.local/bin"
  mkdir -p "$dest"
elif [ -w /usr/local/bin ]; then
  dest=/usr/local/bin
else
  dest="${HOME}/.local/bin"
  mkdir -p "$dest"
fi

place_bin() {
  src=$1
  destfile=$2
  if [ "$os" != "windows" ]; then
    install -m 755 "$src" "$destfile"
    return
  fi
  next="${destfile}.new"
  old="${destfile}.old"
  cp "$src" "$next"
  if mv -f "$next" "$destfile" 2>/dev/null; then
    return 0
  fi
  rm -f "$old" || true
  if [ -e "$destfile" ]; then
    mv -f "$destfile" "$old" || {
      rm -f "$next"
      return 1
    }
  fi
  if ! mv -f "$next" "$destfile"; then
    if [ -e "$old" ]; then
      mv -f "$old" "$destfile" || true
    fi
    return 1
  fi
  rm -f "$old" || true
}

place_bin "$tmp/payload/$binname" "$dest/$binname" || {
  echo "install failed" >&2
  exit 1
}
mkdir -p "${HOME}/.sillo"
echo "installed ${dest}/${binname}"
case ":$PATH:" in
  *":${dest}:"*) ;;
  *) echo "add ${dest} to PATH" >&2 ;;
esac
