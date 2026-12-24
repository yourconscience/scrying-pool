#!/usr/bin/env bash
# Builds what a release offers into dist/: for each system an archive with the
# program and the browser extension. The names follow `uname -s` and `uname -m`, for
# the README's one command.
set -euo pipefail
cd "$(dirname "$0")/.."
rm -rf dist && mkdir dist

pack() { # GOOS GOARCH ARCHIVE
  local tmp
  tmp=$(mktemp -d)
  mkdir "$tmp/scrying-pool"
  CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags="-s -w" -o "$tmp/scrying-pool/" ./scry
  cp -R extension LICENSE "$tmp/scrying-pool/"
  case $3 in
    *.zip)
      (cd "$tmp"; zip -qr out.zip scrying-pool)
      mv "$tmp/out.zip" "dist/$3"
      ;;
    *) tar -czf "dist/$3" -C "$tmp" scrying-pool ;;
  esac
  rm -r "$tmp"
}

pack darwin arm64 scrying-pool-Darwin-arm64.tar.gz
pack darwin amd64 scrying-pool-Darwin-x86_64.tar.gz
pack linux amd64 scrying-pool-Linux-x86_64.tar.gz
pack linux arm64 scrying-pool-Linux-aarch64.tar.gz
pack windows amd64 scrying-pool-Windows.zip
ls -l dist
