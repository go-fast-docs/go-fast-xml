#!/usr/bin/env bash
# Copyright 2025-2026 Andrew O'Shei
# SPDX-License-Identifier: Apache-2.0
#
# release-changelog.sh HEADING [DIR]
#
# Joins the entries of changelog.d (one file per pull request) into
# CHANGELOG.md under "## HEADING", and removes their files: the directory
# holds only its README.md afterwards. HEADING is the heading of the
# release without its "## ": the version as it is tagged and the day of
# the release, 'v1.2.3 (2026-12-31)', the one form every library of the
# series uses (changelog.d/README.md); any other is refused. DIR is the
# root of the repository (default: the current directory).
#
# The entries are joined in the order of the names of their files. Where
# CHANGELOG.md has a "## Unreleased" (or "## [Unreleased]") heading, that heading becomes the
# release's and the entries under it follow those of the files; else the
# release is put before the newest one.
set -euo pipefail
export LC_ALL=C

heading=${1:?usage: release-changelog.sh HEADING [DIR]}
cd "${2:-.}"
log=CHANGELOG.md
[ -f "$log" ] || { echo "release-changelog: no $log here" >&2; exit 1; }
if ! [[ $heading =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?\ \([0-9]{4}-[0-9]{2}-[0-9]{2}\)$ ]]; then
	echo "release-changelog: the heading of a release is its version and its day, as 'v1.2.3 (2026-12-31)'; got '$heading'" >&2
	exit 1
fi
if grep -q -x -F -- "## $heading" "$log"; then
	echo "release-changelog: $log already has '## $heading'" >&2
	exit 1
fi

files=()
for f in changelog.d/*.md; do
	[ -f "$f" ] || continue
	[ "$f" = changelog.d/README.md ] && continue
	files+=("$f")
done

unreleased=$(grep -n -m1 -E '^## \[?Unreleased\]?$' "$log" | cut -d: -f1 || true)
first=$(grep -n -m1 '^## ' "$log" | cut -d: -f1 || true)

# The entries under "## Unreleased", if any: the lines from it to the
# next heading, without the blank lines around them.
old=
if [ -n "$unreleased" ]; then
	old=$(tail -n +"$((unreleased + 1))" "$log" | awk '/^## /{past=1} !past{print}' | sed -e :a -e '/^\n*$/{$d;N;ba' -e '}')
	old=$(printf '%s\n' "$old" | sed '/./,$!d')
fi
if [ ${#files[@]} -eq 0 ] && [ -z "$old" ]; then
	echo "release-changelog: nothing to release: no file in changelog.d and no entry under '## Unreleased'" >&2
	exit 1
fi

tmp=$(mktemp "$log.XXXXXX")
trap 'rm -f "$tmp"' EXIT
{
	# What stands before the release: the title of the file.
	if [ -n "$unreleased" ]; then
		head -n "$((unreleased - 1))" "$log"
	elif [ -n "$first" ]; then
		head -n "$((first - 1))" "$log"
	else
		cat "$log"
		echo
	fi
	echo "## $heading"
	echo
	for f in "${files[@]}"; do
		# Each file as it is, without blank lines at its ends.
		sed -e '/./,$!d' "$f" | sed -e :a -e '/^\n*$/{$d;N;ba' -e '}'
	done
	if [ -n "$old" ]; then
		printf '%s\n' "$old"
	fi
	echo
	# The releases before it.
	if [ -n "$unreleased" ]; then
		tail -n +"$((unreleased + 1))" "$log" | awk 'found || /^## /{found=1; print}'
	elif [ -n "$first" ]; then
		tail -n +"$first" "$log"
	fi
} > "$tmp"
# No blank lines at the end of the file.
sed -e :a -e '/^\n*$/{$d;N;ba' -e '}' "$tmp" > "$log"

if [ ${#files[@]} -gt 0 ]; then
	if git rev-parse --is-inside-work-tree > /dev/null 2>&1; then
		git rm -q -f --ignore-unmatch -- "${files[@]}"
	fi
	rm -f -- "${files[@]}"
fi
echo "release-changelog: ${#files[@]} files of changelog.d joined under '## $heading'"
