#!/usr/bin/env bash
# CI release step for the main branch (any CI): bump versions, amend the merge commit
# in place, push it back under a lease and publish a GitHub Release (tag: RELEASE_TAG).
# Needs: full-history checkout, push rights on main, `gh` with GH_TOKEN.
# Outputs build_sha / release_tag / superseded to stdout and to $DEVFLOW_OUTPUT
# (default $GITHUB_OUTPUT). Later jobs must build from build_sha and skip when superseded=true.
set -euo pipefail
# shellcheck disable=SC1091
. "$(git rev-parse --show-toplevel)/scripts/devflow/lib.sh"
cd "$DF_ROOT"

OUT_FILE=${DEVFLOW_OUTPUT:-${GITHUB_OUTPUT:-}}
out() {
  echo "$1"
  if [ -n "$OUT_FILE" ]; then echo "$1" >> "$OUT_FILE"; fi
}
finish() { # finish <build_sha> <release_tag> <superseded>
  out "build_sha=$1"
  out "release_tag=$2"
  out "superseded=$3"
  exit 0
}

df_git_auth fetch -q origin "+refs/heads/$MAIN_BRANCH:refs/remotes/origin/$MAIN_BRANCH"
CURRENT=$(git rev-parse HEAD)
REMOTE=$(git rev-parse "origin/$MAIN_BRANCH")

scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
NOTES=$scratch/notes

# For a published release GitHub may report the branch name as its target.
# In that case check the actual tag, peeling annotated tags when present.
check_target() {
  local tag=$1 sha=$2 target=$3 draft=$4 refs tagged
  if [ "$draft" = true ]; then
    if [ "$target" = "$sha" ]; then return 0; fi
    echo "ERROR: draft $tag targets a different commit." >&2
    return 1
  fi
  refs=$(df_git_auth ls-remote origin "refs/tags/$tag" "refs/tags/$tag^{}")
  tagged=$(printf '%s\n' "$refs" | awk 'NF == 2 { hash = $1 } END {print hash}')
  if [ "$tagged" != "$sha" ]; then
    echo "ERROR: release $tag belongs to a different commit." >&2
    return 1
  fi
}

reconcile() {
  local sha=$1 tag=$2 state draft target
  if ! state=$(gh release view "$tag" --json isDraft,targetCommitish --jq '[.isDraft, .targetCommitish] | @tsv' 2>/dev/null); then
    local flag=--latest
    if [ "$RELEASE_DRAFT" = true ]; then flag=--draft; fi
    if gh release create "$tag" --target "$sha" --title "$tag" --notes-file "$NOTES" "$flag"; then
      finish "$sha" "$tag" false
    fi
    # A concurrent retry may have created it first. Propagate other failures.
    state=$(gh release view "$tag" --json isDraft,targetCommitish --jq '[.isDraft, .targetCommitish] | @tsv')
  fi
  IFS=$'\t' read -r draft target <<< "$state"
  check_target "$tag" "$sha" "$target" "$draft"
  case "$draft" in
    true) finish "$sha" "$tag" false ;;
    false) finish "$sha" '' false ;;
    *) echo "ERROR: unrecognized state for release $tag" >&2; exit 1 ;;
  esac
}

is_release_commit() {
  local sha=$1 name dir file tpl
  [ -n "$sha" ] && git rev-parse -q --verify "$sha^" >/dev/null || return 1
  read -r name dir file tpl <<< "$(df_packages_at "$sha" | head -n 1)"
  [ -n "$file" ] || return 1
  ! git diff --quiet "$sha^" "$sha" -- CHANGELOG.md &&
    ! git diff --quiet "$sha^" "$sha" -- "$file"
}

resume_release() {
  local sha=$1 tag
  git checkout -q --detach "$sha"
  if [ -n "$RELEASE_TAG" ]; then
    tag=$(df_release_tag)
  else
    tag=$(git show -s --format='%(trailers:key=Devflow-Tag,valueonly)' "$sha")
    if ! [[ $tag =~ ^[0-9]{8}-[0-9]{4}$ ]]; then
      tag=$(TZ="$RELEASE_TZ" date -d "@$(git show -s --format=%ct "$sha")" +%Y%m%d-%H%M)
    fi
  fi
  # Recover the entry committed by bump-version even if draft creation failed.
  awk '/^### / {entry=1} entry && /^---$/ {exit} entry {print}' CHANGELOG.md > "$NOTES"
  printf '\nCommit: `%s`\n' "$sha" >> "$NOTES"
  reconcile "$sha" "$tag"
}

if [ "$REMOTE" != "$CURRENT" ]; then
  # Retrying the original CI event after a successful amend/push must resume
  # its recorded release, even though the source SHA is no longer on master.
  source_sha=$(git show -s --format='%(trailers:key=Devflow-Source,valueonly)' "$REMOTE")
  if [ "$source_sha" = "$CURRENT" ] && is_release_commit "$REMOTE"; then resume_release "$REMOTE"; fi
  echo "Notice: origin/$MAIN_BRANCH advanced; deferring to the latest queued run."
  finish "$CURRENT" '' true
fi

BASE=$(df_release_base)
if [ "$BASE" = "$CURRENT" ]; then
  if is_release_commit "$BASE"; then resume_release "$BASE"; fi
  finish "$CURRENT" '' false
fi

git checkout -q -B "$MAIN_BRANCH" "$CURRENT"
bash "$DF_DIR/bump-version.sh" --amend-head --release-notes-out "$NOTES"
NEW=$(git rev-parse HEAD)
if [ "$NEW" = "$CURRENT" ] && [ -n "$RELEASE_TAG" ]; then
  # An ignored-only advance can still follow an interrupted draft.
  if is_release_commit "$BASE"; then resume_release "$BASE"; fi
  finish "$CURRENT" '' false
fi

TAG=$(df_release_tag)
if [ "$NEW" != "$CURRENT" ]; then
  git log -1 --format=%B > "$scratch/message"
  if [ -z "${GITHUB_ACTIONS:-}" ] && ! grep -qiE '\[(skip ci|ci skip)\]' "$scratch/message"; then
    printf '\n[skip ci]\n' >> "$scratch/message"
  fi
  git interpret-trailers --in-place --if-exists replace --trailer "Devflow-Source: $CURRENT" \
    --trailer "Devflow-Tag: $TAG" "$scratch/message"
  ALLOW_MAIN_COMMIT=1 GIT_COMMITTER_NAME="$(git log -1 --format=%an)" GIT_COMMITTER_EMAIL="$(git log -1 --format=%ae)" \
    git commit --amend --no-verify -q -F "$scratch/message"
  NEW=$(git rev-parse HEAD)
  if ! df_git_auth push --force-with-lease="refs/heads/$MAIN_BRANCH:$CURRENT" origin "HEAD:refs/heads/$MAIN_BRANCH"; then
    remote_ref=$(df_git_auth ls-remote --exit-code origin "refs/heads/$MAIN_BRANCH")
    if [ "${remote_ref%%[[:space:]]*}" = "$CURRENT" ]; then
      echo "ERROR: release push failed while $MAIN_BRANCH remained at $CURRENT." >&2
      exit 1
    fi
    finish "$CURRENT" '' true
  fi
fi

printf '\n---\n\nCommit: `%s`\n' "$NEW" >> "$NOTES"
reconcile "$NEW" "$TAG"
