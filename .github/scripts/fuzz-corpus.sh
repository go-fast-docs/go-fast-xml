#!/usr/bin/env bash
# Copyright 2025-2026 Andrew O'Shei
# SPDX-License-Identifier: Apache-2.0
#
# Fetches what earlier runs of a fuzz target found, the inputs that reach
# new code, from the newest artifact that a run on main kept of it:
#   fuzz-corpus.sh <package> <target> <corpus directory> [build tags]
# Artifacts and not the Actions cache: the cache drops what is not used
# for 7 days, and the code is fuzzed once a week at most.
#
# Writes to GITHUB_OUTPUT the artifact's name, whether one was found, and
# whether this run is to keep its own: not when GitHub did not answer,
# since the little found from the seeds alone would then stand in front of
# what earlier runs found. That is a warning, not a failure.
#
# Needs GH_TOKEN, with actions: read.
set -uo pipefail
pkg=$1 target=$2 corpus=$3 tags=${4:-}
name=$(printf 'fuzz-corpus-%s-%s%s' "$pkg" "$target" "${tags:+-$tags}" | tr -c 'A-Za-z0-9._-' '-')
out=${GITHUB_OUTPUT:-/dev/stdout}
finish() { # finish <found> <keep>
	printf 'name=%s\nfound=%s\nkeep=%s\n' "$name" "$1" "$2" >> "$out"
	exit 0
}
mkdir -p "$corpus"
# Only of runs on this repository's own main: a pull request from a fork
# can keep an artifact of any name.
if ! id=$(gh api "repos/{owner}/{repo}/actions/artifacts?name=$name&per_page=100" --jq '
	[.artifacts[] | select((.expired | not) and .workflow_run.head_branch == "main" and
		.workflow_run.head_repository_id == .workflow_run.repository_id)] |
	max_by(.created_at) | .id // empty'); then
	echo "::warning::$name: GitHub did not list the artifacts; fuzzing from the seeds, and nothing is kept"
	finish false false
fi
if [ -z "$id" ]; then
	echo "no artifact $name"
	finish false true
fi
zip=$(mktemp)
if ! gh api "repos/{owner}/{repo}/actions/artifacts/$id/zip" > "$zip" || ! unzip -q -o "$zip" -d "$corpus"; then
	echo "::warning::$name: the artifact could not be fetched; fuzzing without it, and nothing is kept"
	finish false false
fi
echo "$name: $(find "$corpus" -type f | wc -l) inputs"
finish true true
