#!/usr/bin/env bash
# Copyright 2025-2026 Andrew O'Shei
# SPDX-License-Identifier: Apache-2.0
#
# Says whether today's scheduled run is due: exits 0 if it is, 1 if not,
# and says why. The workflow starts every Monday; a run is due
#   - when the code changed since the last scheduled run that fuzzed it
#     and passed (Go files, go.mod, go.sum, fuzz seeds, the list of
#     targets), or when there is no such run;
#   - on the first Monday of the month otherwise.
# A run that was not due fuzzed nothing, and does not count although it
# passed. A run that failed does not count either: the code is fuzzed
# again the week after, until a run passes.
#
# Needs GH_TOKEN, with actions: read, and the whole history. For a test,
# FUZZ_DUE_DAY (01 to 31) is taken for today's day of the month.
set -euo pipefail
cd "$(dirname "$0")/../.."
paths=('*.go' go.mod go.sum ':(glob)**/testdata/fuzz/**' .github/fuzz-targets.txt)
say() {
	echo "$1"
	echo "$1" >> "${GITHUB_STEP_SUMMARY:-/dev/null}"
}
day=${FUZZ_DUE_DAY:-$(date -u +%d)}
last=
while read -r id sha; do
	n=$(gh api "repos/{owner}/{repo}/actions/runs/$id/jobs?per_page=100" \
		--jq '[.jobs[] | select((.name | startswith("fuzz (")) and .conclusion == "success")] | length')
	if [ "$n" -gt 0 ]; then
		last=$sha
		break
	fi
done < <(gh run list --workflow weekly.yml --branch main --event schedule --status success \
	--limit 10 --json databaseId,headSha --jq '.[] | "\(.databaseId) \(.headSha)"')
if [ -z "$last" ] || ! git cat-file -e "$last^{commit}" 2>/dev/null; then
	say "Due: none of the last scheduled runs fuzzed the code and passed."
	exit 0
fi
if ! git diff --quiet "$last" HEAD -- "${paths[@]}"; then
	say "Due: the code changed since ${last:0:7}, the last that was fuzzed and passed."
	exit 0
fi
if [ "$((10#$day))" -le 7 ]; then
	say "Due: the monthly run (the code has not changed since ${last:0:7})."
	exit 0
fi
say "Not due: the code has not changed since ${last:0:7}, which was fuzzed and passed; the next run without a change is on the first Monday of the month."
exit 1
