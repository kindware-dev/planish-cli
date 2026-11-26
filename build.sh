#!/bin/sh
# Builds the release archives and checksums.txt: sh build.sh VERSION OUTDIR (run from the repository root).
set -eu
version=${1:?version}
out=${2:?output directory}
mkdir -p "$out"
out=$(cd "$out" && pwd)
root=$(pwd)
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${target%/*} arch=${target#*/}
  stage=$(mktemp -d)
  binary=planish
  [ "$os" = windows ] && binary=planish.exe
  (cd cli && CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$stage/$binary" ./cmd/planish)
  cp "$root/LICENSE" "$root/README.md" "$stage/"
  if [ "$os" = windows ]; then
    (cd "$stage" && zip -q "$out/planish_${os}_${arch}.zip" "$binary" LICENSE README.md)
  else
    tar -czf "$out/planish_${os}_${arch}.tar.gz" -C "$stage" "$binary" LICENSE README.md
  fi
  rm -rf "$stage"
done
(cd "$out" && { command -v sha256sum >/dev/null 2>&1 && sha256sum planish_* || shasum -a 256 planish_*; } > checksums.txt)
cat "$out/checksums.txt"
