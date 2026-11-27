#!/usr/bin/env bash
set -euo pipefail
# Keep the pinned executable in the ephemeral workspace so the next
# release container can use it, even though it has a fresh root filesystem.
prefix="$PWD/.git/ci-pnpm"
store=$(mktemp -d "$PWD/.git/pnpm-store.XXXXXX")
trap 'rm -rf "$store"' EXIT
npm install --prefix "$prefix" --global --no-audit --no-fund pnpm@9.15.9
"$prefix/bin/pnpm" --dir soybean-admin install --frozen-lockfile --registry "${npm_config_registry:-https://registry.npmjs.org}" --store-dir "$store" --package-import-method hardlink
