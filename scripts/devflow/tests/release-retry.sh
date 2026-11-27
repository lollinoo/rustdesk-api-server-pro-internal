#!/usr/bin/env bash
# Run the production release logic with a local remote and an in-process release ledger.
set -euo pipefail
root=$(git rev-parse --show-toplevel)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
git init --bare -q "$scratch/origin.git"
git init -q -b master "$scratch/repo"
cd "$scratch/repo"
git config user.name 'Test'
git config user.email test@example.invalid
git config core.hooksPath /dev/null
git remote add origin "$scratch/origin.git"
mkdir -p scripts/devflow .devflow "$scratch/bin" "$scratch/releases"
cp "$root"/scripts/devflow/{bump-version,lib,release-main}.sh scripts/devflow/
cp "$root/.devflow/config" .devflow/config
echo 'server . VERSION ^{v}' > .devflow/packages
echo 1.5.3 > RUSTDESK_VERSION
echo 1.5.3-v1 > VERSION
echo '# Changelog' > CHANGELOG.md
git add .
git commit -qm 'chore: establish release baseline'
git push -qu origin master
export PATH="$scratch/bin:$PATH" RELEASE_FIXTURE="$scratch/releases"
unset GH_TOKEN GITHUB_TOKEN GITHUB_ACTIONS GITHUB_OUTPUT
cat > "$scratch/bin/gh" <<'MOCK'
#!/usr/bin/env bash
set -eu
test "$1" = release
case "$2" in
  view) test -f "$RELEASE_FIXTURE/$3" && cat "$RELEASE_FIXTURE/$3";;
  create)
    tag=$3; shift 3
    while [ $# -gt 0 ]; do
      case $1 in --target) sha=$2; shift ;; esac
      shift
    done
    if [ -f "$RELEASE_FIXTURE/interrupt" ]; then exit 1; fi
    test ! -f "$RELEASE_FIXTURE/$tag"
    printf 'true\t%s\n' "$sha" > "$RELEASE_FIXTURE/$tag"
    echo "$tag" >> "$RELEASE_FIXTURE/created";;
  *) exit 2 ;;
esac
MOCK
chmod +x "$scratch/bin/gh"
release() {
  : > "$scratch/result"
  DEVFLOW_OUTPUT="$scratch/result" bash scripts/devflow/release-main.sh
}
touch backend-change
git add backend-change
git commit -qm 'fix(server): change behavior'
first=$(git rev-parse HEAD)
git push -q
echo docs > README.md
git add README.md
git commit -qm 'docs: explain the change'
latest=$(git rev-parse HEAD)
git push -q
git checkout -q --detach "$first"
release
grep -Fxq superseded=true "$scratch/result"
git checkout -q --detach "$latest"
touch "$RELEASE_FIXTURE/interrupt"
if release; then echo 'expected interruption after branch update' >&2; exit 1; fi
amended=$(git --git-dir="$scratch/origin.git" rev-parse master)
test "$amended" != "$latest"
test "$(git show "$amended:VERSION")" = 1.5.3-v2
rm "$RELEASE_FIXTURE/interrupt"

# CI may retry the original event even though its SHA has been amended.
git checkout -q --detach "$latest"
release
grep -Fxq "build_sha=$amended" "$scratch/result"
grep -Fxq release_tag=v1.5.3-v2 "$scratch/result"
test "$(git rev-parse HEAD)" = "$amended"
release
grep -Fxq release_tag=v1.5.3-v2 "$scratch/result"
test "$(wc -l < "$RELEASE_FIXTURE/created")" -eq 1
# A same-named draft belonging to a different target must be preserved.
printf 'true\t%s\n' "$first" > "$RELEASE_FIXTURE/v1.5.3-v2"
if release; then echo 'accepted a draft with a different target' >&2; exit 1; fi
git tag -a v1.5.3-v2 "$amended" -m release
git push -q origin refs/tags/v1.5.3-v2
printf 'false\t%s\n' master > "$RELEASE_FIXTURE/v1.5.3-v2"
release
grep -Fxq 'release_tag=' "$scratch/result"
test "$(wc -l < "$RELEASE_FIXTURE/created")" -eq 1

git switch -q -C master "$amended"
echo extra >> README.md
git commit -qam 'docs: correct the guide'
git push -q origin master
release
test "$(cat VERSION)" = 1.5.3-v2
grep -Fxq 'release_tag=' "$scratch/result"
