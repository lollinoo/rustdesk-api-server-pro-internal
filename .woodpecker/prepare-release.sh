#!/usr/bin/env bash
set -euo pipefail

state=.git/devflow-release.env
: > "$state"
DEVFLOW_OUTPUT="$state" bash scripts/devflow/release-main.sh
. "$state"
. scripts/devflow/lib.sh

# devflow also reports a rejected push as superseded. Only skip a genuinely older run.
if [[ $superseded == true ]]; then
  remote=$(df_git_auth ls-remote --exit-code origin "refs/heads/$MAIN_BRANCH")
  if [[ ${remote%%[[:space:]]*} == "$build_sha" ]]; then
    echo "Release push was rejected while $MAIN_BRANCH still points to $build_sha." >&2
    exit 1
  fi
fi

# A manual run on the amended master commit can resume an interrupted draft.
if [[ $CI_PIPELINE_EVENT == manual && $superseded == false && -z $release_tag ]]; then
  tag=$(df_release_tag)
  draft_tag=$(gh api --paginate "repos/$CI_REPO/releases" \
    --jq ".[] | select(.draft and .target_commitish == \"$build_sha\") | .tag_name")
  if grep -Fxq "$tag" <<< "$draft_tag"; then
    printf 'release_tag=%s\n' "$tag" >> "$state"
  fi
fi
