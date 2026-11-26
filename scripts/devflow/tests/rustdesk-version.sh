#!/usr/bin/env bash
# Exercise the actual release script against disposable main-branch history.
set -euo pipefail
root=$(git rev-parse --show-toplevel)
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
cd "$repo"
git init -q -b master
git config user.name 'Release test'
git config user.email release@example.invalid
git config core.hooksPath /dev/null
mkdir -p scripts/devflow .devflow soybean-admin
cp "$root"/scripts/devflow/{bump-version,lib}.sh scripts/devflow/
cp "$root/.devflow/config" .devflow/
cat > .devflow/packages <<'PACKAGES'
server . VERSION ^{v}
soybean-admin soybean-admin soybean-admin/package.json "version": "{v}"
PACKAGES
echo 0.1.0 > VERSION
echo '{"version": "1.3.4"}' > soybean-admin/package.json
echo '# Changelog' > CHANGELOG.md
git add .
git commit -qm 'chore: install release workflow'

release() {
  git add .
  git commit -qm "$1"
  bash scripts/devflow/bump-version.sh --amend-head --release-notes-out "$repo/.git/notes"
  diff -u <(echo "$2") VERSION
  grep -Fq "server v$2" CHANGELOG.md
  grep -Fq "v$2" .git/notes
  ( . scripts/devflow/lib.sh; test "$(df_release_tag)" = "v$2" )
}

echo 1.5.3 > RUSTDESK_VERSION
release 'ci: adopt client versioning' 1.5.3-v1
touch soybean-admin/change
release 'feat(ui): add a feature' 1.5.3-v2
grep -Fqx '{"version": "1.4.0"}' soybean-admin/package.json
touch server-change
release 'feat(server)!: change the API' 1.5.3-v3
echo 1.5.4 > RUSTDESK_VERSION
release 'chore: adopt the next client' 1.5.4-v1

echo 1.5.3 > RUSTDESK_VERSION
release 'revert: restore previous client support' 1.5.3-v4

touch .devflow/ignored
git add .
git commit -qm 'ci: update workflow'
bash scripts/devflow/bump-version.sh
git diff --exit-code
