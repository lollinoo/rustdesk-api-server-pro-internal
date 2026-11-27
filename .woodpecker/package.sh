#!/usr/bin/env bash
set -euo pipefail

# Each ZIP contains the same build/ layout as the manual GitHub distribution.
mkdir -p build/archives
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir "$stage/build"
cp -R soybean-admin/dist backend/server.yaml LICENSE "$stage/build/"
cp soybean-admin/LICENSE "$stage/build/LICENSE-soybean-admin"
archives=$PWD/build/archives

# Architecture-specific Go objects cannot be reused by the next target.
# Only clear this job's disposable cache; downloaded modules are shared
# across all six builds and the earlier verification step.
export GOCACHE="$stage/go-build"
for os in linux windows darwin; do
  executable=rustdesk-api-server-pro
  if [[ $os == windows ]]; then executable+=.exe; fi
  for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -C backend -o "$stage/build/$executable" .
    rm -rf "$GOCACHE"
    (cd "$stage" && zip -qr - build) > "$archives/$os-$arch.zip"
  done
  rm "$stage/build/$executable"
done
