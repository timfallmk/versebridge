#!/bin/sh
# Builds release archives for every supported platform into dist/, plus
# one-click .mcpb bundles for the systems the Claude desktop app runs on.
set -eu
version="${1:?usage: scripts/build.sh VERSION [OS/ARCH...]}"
shift
cd "$(dirname "$0")/.."
[ $# -gt 0 ] || set -- windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64
mkdir -p dist
for target in "$@"; do
  os="${target%/*}" arch="${target#*/}" ext=""
  [ "$os" = windows ] && ext=.exe
  stage="$(mktemp -d)"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-s -w -X main.version=$version" \
    -o "$stage/versebridge$ext" ./cmd/versebridge
  cp README.md LICENSE LICENSING.md "$stage/"
  cp third_party/starcitizen-sdk/LICENSE "$stage/STAR-CITIZEN-SDK-LICENSE.txt"
  cp third_party/starcitizen-sdk/NOTICE "$stage/STAR-CITIZEN-SDK-NOTICE.txt"
  (cd "$stage" && zip -q -r - .) > "dist/versebridge-$version-$os-$arch.zip"
  case "$os" in windows) platform=win32 ;; darwin) platform=darwin ;; *) platform="" ;; esac
  if [ -n "$platform" ]; then
    sed -e "s/@VERSION@/${version#v}/" -e "s/@PROGRAM@/versebridge$ext/" -e "s/@PLATFORM@/$platform/" \
      packaging/mcpb/manifest.json > "$stage/manifest.json"
    (cd "$stage" && zip -q -r - .) > "dist/versebridge-$version-$os-$arch.mcpb"
  fi
  rm -r "$stage"
done
(cd dist && sha256sum -- versebridge-* > SHA256SUMS)
