#!/usr/bin/env bash
# Publish the two Linux ZIPs as a multi-platform image.
set -euo pipefail
image=${1:?image repository required}
release_tag=${2:?release tag required}
build_sha=${3:?release commit required}
test "$(git rev-parse HEAD)" = "$build_sha"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/root/usr/share"
cp -RP /usr/share/zoneinfo "$stage/root/usr/share/"
manifests=()

for arch in amd64 arm64; do
  unzip -q "build/archives/linux-$arch.zip" -d "$stage"
  mv "$stage/build" "$stage/root/app"
  cp docker/start.sh "$stage/root/app/"
  tar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner -cf "$stage/layer.tar" -C "$stage/root" .
  ref=$(crane mutate alpine:3.22 --platform "linux/$arch" --append "$stage/layer.tar" \
    --workdir /app --cmd sh,/app/start.sh --exposed-ports 8080/tcp \
    --label "org.opencontainers.image.source=$CI_REPO_URL" \
    --label "org.opencontainers.image.revision=$build_sha" \
    --label "org.opencontainers.image.version=$release_tag" --repo "$image")
  manifests+=(-m "$ref")
  rm -rf "$stage/root/app"
done

crane index append "${manifests[@]}" -t "$image:$release_tag"
crane tag "$image:$release_tag" latest
