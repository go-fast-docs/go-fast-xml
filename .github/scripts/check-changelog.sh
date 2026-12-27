#!/usr/bin/env bash
# Copyright 2025-2026 Andrew O'Shei
# SPDX-License-Identifier: Apache-2.0
#
# check-changelog.sh BASE [HEAD]
#
# Fails when the commits from BASE to HEAD (default: HEAD) add to
# CHANGELOG.md without making a release: an entry belongs in a file of
# its own in changelog.d (see its README.md), so that two pull requests
# never edit the same lines.
#
# What stands in CHANGELOG.md before its newest release (its title and,
# until the next release, the entries under "## Unreleased") must be as
# it is in BASE, unless the newest release is another: then the change is
# a release, which joins the files of changelog.d (release-changelog.sh)
# and must leave none of them. Its heading is the version and the day,
# "## v1.2.3 (2026-12-31)", as in every library of the series.
set -euo pipefail
export LC_ALL=C

base=${1:?usage: check-changelog.sh BASE [HEAD]}
head=${2:-HEAD}

# The newest release a CHANGELOG.md names, and what stands before it.
# Both read their input to its end: one that stopped early would break
# the pipe of a long file.
release() { awk '/^## \[?v?[0-9]/ && !past{past=1; print}'; }
top() { awk '/^## \[?v?[0-9]/{past=1} !past{print}'; }

old=$(git show "$base:CHANGELOG.md" 2> /dev/null || true)
new=$(git show "$head:CHANGELOG.md")

if [ "$(printf '%s\n' "$old" | release)" != "$(printf '%s\n' "$new" | release)" ]; then
	named=$(printf '%s\n' "$new" | release)
	if ! [[ $named =~ ^##\ v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?\ \([0-9]{4}-[0-9]{2}-[0-9]{2}\)$ ]]; then
		echo "::error::The heading of a release is its version and its day, as '## v1.2.3 (2026-12-31)'; CHANGELOG.md has '$named'."
		exit 1
	fi
	left=$(git ls-tree -r --name-only "$head" -- changelog.d | grep '\.md$' | grep -v -x 'changelog.d/README.md' || true)
	if [ -n "$left" ]; then
		echo "::error::CHANGELOG.md names a new release, and changelog.d still has entries: join them with .github/scripts/release-changelog.sh"
		echo "$left"
		exit 1
	fi
	echo "changelog: a release; changelog.d holds no entry"
	exit 0
fi
if [ "$(printf '%s\n' "$old" | top)" != "$(printf '%s\n' "$new" | top)" ]; then
	echo "::error::CHANGELOG.md is changed above its newest release. Put the entry in a file of its own, changelog.d/<short-name>.md (see changelog.d/README.md)."
	exit 1
fi
echo "changelog: CHANGELOG.md is not added to"
