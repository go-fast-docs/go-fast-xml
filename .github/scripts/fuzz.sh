#!/usr/bin/env bash
# Copyright 2025-2026 Andrew O'Shei
# SPDX-License-Identifier: Apache-2.0
#
# Fuzzes one target for a while, starting from what earlier runs found:
#   fuzz.sh <package> <target> <time> <corpus directory> [build tags]
# The inputs that reach new code are added to the corpus directory, which
# the Weekly workflow keeps as an artifact. A failing input is
# written under the package's testdata/fuzz, and the run fails.
#
# Go's fuzzing engine sometimes ends a run with "context deadline
# exceeded" and no failing input, when its time runs out while a worker
# on a busy runner has not answered. Such a run is a warning, not a
# failure. A run that executed nothing fails.
set -uo pipefail
pkg=$1 target=$2 time=$3 corpus=$4 tags=${5:-}
case $time in
'' | *[!0-9a-z.]*)
	echo "::error::fuzz time '$time': a -fuzztime such as 10m" >&2
	exit 2
	;;
esac
args=(-run '^$' -fuzz "^${target}\$" -fuzztime "$time" -fuzzminimizetime 0s)
if [ -n "$tags" ]; then
	args+=(-tags "$tags")
fi
log=${RUNNER_TEMP:-/tmp}/fuzz-$target.log
mkdir -p "$corpus"
before=$(find "$corpus" -type f | wc -l)
go test "${args[@]}" "$pkg" -test.fuzzcachedir="$corpus" 2>&1 | tee "$log"
status=${PIPESTATUS[0]}
after=$(find "$corpus" -type f | wc -l)
last=$(grep -E '^fuzz: elapsed' "$log" | tail -n 1 || true)
execs=$(echo "$last" | sed -nE 's/.*execs: ([0-9]+).*/\1/p')
echo "$pkg $target: ${last:-no progress line}; corpus $before -> $after inputs" >> "${GITHUB_STEP_SUMMARY:-/dev/null}"
if [ "$status" -ne 0 ]; then
	if ! grep -q 'Failing input written' "$log" && grep -q 'context deadline exceeded' "$log"; then
		echo "::warning::$target: the fuzzing engine's time ran out with no failing input"
		exit 0
	fi
	exit "$status"
fi
if [ "${execs:-0}" -eq 0 ]; then
	echo "::error::$target: no input was executed"
	exit 1
fi
