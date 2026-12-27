#!/usr/bin/env bash
# Copyright 2025-2026 Andrew O'Shei
# SPDX-License-Identifier: Apache-2.0
#
# Prints the fuzz targets of .github/fuzz-targets.txt as the JSON list
# that a workflow's matrix takes:
#   [{"pkg":"./internal/syntax","target":"FuzzParser","tags":""},...]
# With "check", warns instead of each fuzz target in the code that the
# list leaves out.
set -euo pipefail
cd "$(dirname "$0")/../.."
list=$(grep -Ev '^(#|[[:space:]]*$)' .github/fuzz-targets.txt || true)
if [ "${1:-}" = check ]; then
	git grep -h -n -E '^func Fuzz[A-Za-z0-9_]*\(' -- '*_test.go' >/dev/null || exit 0
	git grep -n -E '^func Fuzz[A-Za-z0-9_]*\(' -- '*_test.go' | while IFS=: read -r file _ rest; do
		target=$(echo "$rest" | sed -E 's/^func (Fuzz[A-Za-z0-9_]*)\(.*/\1/')
		dir=$(dirname "$file")
		pkg=.
		if [ "$dir" != . ]; then pkg=./$dir; fi
		if ! echo "$list" | awk -v p="$pkg" -v t="$target" '$1 == p && $2 == t { found = 1 } END { exit !found }'; then
			echo "::warning::$pkg $target is not in .github/fuzz-targets.txt"
		fi
	done
	exit 0
fi
echo "$list" | awk 'BEGIN { printf "[" } { printf "%s{\"pkg\":\"%s\",\"target\":\"%s\",\"tags\":\"%s\"}", (n++ ? "," : ""), $1, $2, $3 } END { printf "]\n" }'
