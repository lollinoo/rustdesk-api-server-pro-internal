#!/usr/bin/env bash
set -euo pipefail
root=$(git rev-parse --show-toplevel)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
git init -q -b master "$scratch/repo"
cd "$scratch/repo"
git config user.name test
git config user.email test@example.invalid
git config core.hooksPath /dev/null
mkdir -p scripts/devflow .devflow .githooks
cp "$root"/scripts/devflow/{lib,check-pr}.sh scripts/devflow/
cp "$root"/.githooks/{pre-push,pre-commit} .githooks/
echo 'MAIN_BRANCH=master' > .devflow/config
echo 'PUSH_VERIFY_CMD="test -f passing"' >> .devflow/config
echo 'app . package.txt "version": "{v}"' > .devflow/packages
echo '"version": "1.0.0"' > package.txt
touch passing
git add .
git commit -qm 'chore: initial'
git switch -qc fix/validate
base=$(git rev-parse HEAD)
expect_failure() {
  if "$@"; then echo "expected failure: $*" >&2; exit 1; fi
}
for change in delete malformed field; do
  case "$change" in
    delete) rm package.txt ;;
    malformed) echo '"version": "broken"' > package.txt ;;
    field) echo '"name": "app"' > package.txt ;;
  esac
  git add -A
  expect_failure bash .githooks/pre-commit
  git commit -qm 'fix: fixture'
  expect_failure env BASE_REF="$base" bash scripts/devflow/check-pr.sh
  git reset --hard -q "$base"
done
rm package.txt
: > .devflow/packages
git add -A
bash .githooks/pre-commit
git commit -qm 'chore: remove retired package'
BASE_REF="$base" bash scripts/devflow/check-pr.sh

git switch -qc fix/broken "$base"
git rm -q passing
git commit -qm 'test: failing outgoing tree'
bad=$(git rev-parse HEAD)
git switch -q fix/validate
good=$(git rev-parse HEAD)
zeros=0000000000000000000000000000000000000000
hook() { printf '%s\n' "$@" | bash .githooks/pre-push origin unused; }
good_ref="refs/heads/fix/validate $good refs/heads/good $zeros"
bad_ref="refs/heads/fix/broken $bad refs/heads/bad $zeros"
hook "$good_ref"
expect_failure hook "$bad_ref"
expect_failure hook "$good_ref" "$bad_ref"
git switch -q fix/broken
touch passing
expect_failure hook "$bad_ref"
test -f passing
hook "$good_ref"
hook "(delete) $zeros refs/heads/obsolete $bad"
# Optional hooks may exit without reading stdin. Even a large multi-ref push
# must keep the local hook's exit code instead of a producer's broken pipe.
deletions=$(awk -v z="$zeros" -v old="$bad" 'BEGIN {for(i=0;i<1000;i++) print "(delete)", z, "refs/heads/obsolete-" i, old}')
hook "$deletions"
