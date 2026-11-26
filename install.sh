#!/bin/sh
# Installs the planish CLI from the GitHub releases of kindware-dev/planish-cli.
#
#   curl -fsSL https://raw.githubusercontent.com/kindware-dev/planish-cli/main/install.sh | sh
#   sh install.sh [VERSION] [DIRECTORY]      VERSION: latest (default) or vX.Y.Z
#
# The archive is checked against the release's checksums.txt before anything is installed.
set -eu

version=${1:-latest}
dir=${2:-${PLANISH_INSTALL_DIR:-$HOME/.local/bin}}
base=${PLANISH_DOWNLOAD_URL:-https://github.com/kindware-dev/planish-cli/releases}

fail() { echo "planish install: $*" >&2; exit 1; }

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  MINGW* | MSYS* | CYGWIN*) os=windows ;;
  *) fail "unsupported system $(uname -s)" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) fail "unsupported architecture $(uname -m)" ;;
esac
ext=tar.gz binary=planish
[ "$os" = windows ] && ext=zip binary=planish.exe
archive="planish_${os}_${arch}.${ext}"
if [ "$version" = latest ]; then url="$base/latest/download"; else url="$base/download/$version"; fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fetch() { curl -fsSL --retry 3 -o "$tmp/$1" "$url/$1" || fail "cannot download $url/$1"; }
fetch "$archive"
fetch checksums.txt

expected=$(awk -v f="$archive" '$2 == f || $2 == "*"f {print $1}' "$tmp/checksums.txt")
[ -n "$expected" ] || fail "$archive is not listed in checksums.txt"
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$archive" | awk '{print $1}')
else
  actual=$(shasum -a 256 "$tmp/$archive" | awk '{print $1}')
fi
[ "$actual" = "$expected" ] || fail "checksum mismatch for $archive: refusing to install"

if [ "$ext" = zip ]; then unzip -q "$tmp/$archive" -d "$tmp/x"; else mkdir "$tmp/x" && tar -xzf "$tmp/$archive" -C "$tmp/x"; fi
mkdir -p "$dir"
cp "$tmp/x/$binary" "$dir/$binary"
chmod +x "$dir/$binary"
echo "planish $("$dir/$binary" version) installed in $dir"
