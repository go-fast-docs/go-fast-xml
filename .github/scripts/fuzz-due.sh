#!/usr/bin/env bash
# Says whether today's scheduled run is due: exits 0 if it is, 1 if not,
# and says why. The workflow starts every night; a run is due
#   - on Mondays and Thursdays (UTC), when the code changed since the
#     last scheduled run that passed (Go files, go.mod, go.sum, fuzz
#     seeds, the list of targets), or changed in the last 28 days, or
#     when no earlier scheduled run passed;
#   - on the first of the month otherwise: when the code has been quiet
#     for 28 days and its last change has been fuzzed.
# So the code is fuzzed twice a week at most. Not once a week: what the
# fuzzing found is kept in the Actions cache, which drops an entry not
# used for 7 days, and a run every 3 or 4 days keeps it. (A monthly run
# finds the cache empty and starts from the seeds.)
# A run that failed does not count: the code is fuzzed again on the next
# day a run is due, not each night until it is fixed.
#
# Needs GH_TOKEN, with actions: read, and the whole history. For a test,
# FUZZ_DUE_WEEKDAY (1 to 7, Monday is 1) and FUZZ_DUE_DAY (01 to 31) are
# taken for today's.
set -euo pipefail
cd "$(dirname "$0")/../.."
paths=('*.go' go.mod go.sum ':(glob)**/testdata/fuzz/**' .github/fuzz-targets.txt)
say() {
	echo "$1"
	echo "$1" >> "${GITHUB_STEP_SUMMARY:-/dev/null}"
}
weekday=${FUZZ_DUE_WEEKDAY:-$(date -u +%u)}
day=${FUZZ_DUE_DAY:-$(date -u +%d)}
last=$(gh run list --workflow nightly.yml --branch main --event schedule --status success \
	--limit 1 --json headSha --jq '.[0].headSha // empty')
changed=$(git log -1 --format=%ct HEAD -- "${paths[@]}")
days=$(((${changed:-0} > 0 ? $(date +%s) - changed : 1 << 30) / 86400))
if [ -z "$last" ] || ! git cat-file -e "$last^{commit}" 2>/dev/null; then
	why="no earlier scheduled run passed"
elif ! git diff --quiet "$last" HEAD -- "${paths[@]}"; then
	why="the code changed since ${last:0:7}, the last scheduled run that passed"
elif [ "$days" -lt 28 ]; then
	why="the code last changed $days days ago"
else
	why=
fi
if [ -n "$why" ]; then
	if [ "$weekday" = 1 ] || [ "$weekday" = 4 ]; then
		say "Due: the twice-weekly run ($why)."
		exit 0
	fi
	say "Not due: $why, and the runs are on Mondays and Thursdays."
	exit 1
fi
if [ "$day" = 01 ]; then
	say "Due: the monthly run (the code last changed $days days ago)."
	exit 0
fi
say "Not due: the code has not changed since ${last:0:7} (last changed $days days ago), and the next run is on the first of the month."
exit 1
