#!/usr/bin/env bash
set -euo pipefail

state=.git/devflow-release.env
: > "$state"
DEVFLOW_OUTPUT="$state" bash scripts/devflow/release-main.sh
