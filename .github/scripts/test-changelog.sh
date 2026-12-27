#!/usr/bin/env bash
# Copyright 2025-2026 Andrew O'Shei
# SPDX-License-Identifier: Apache-2.0
#
# Tests release-changelog.sh and check-changelog.sh on small repositories
# made for the purpose. Run from anywhere; CI runs it.
set -euo pipefail
export LC_ALL=C
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "${work:?}"' EXIT
fails=0

fail() { echo "FAIL: $1" >&2; fails=$((fails + 1)); }
same() { # name, file, expected text
	if [ "$(cat "$2")" != "$3" ]; then
		fail "$1"
		diff <(printf '%s\n' "$3") "$2" >&2 || true
	fi
}
repo() { # makes an empty repository in $work/$1 and enters it
	mkdir -p "$work/$1/changelog.d"
	cd "$work/$1"
	git init -q -b main .
	git config user.email test@example.invalid
	git config user.name test
	echo "# How entries are added" > changelog.d/README.md
}
commit() { git add -A && git commit -q -m "$1"; }

# --- a release with files and entries still under "## Unreleased" ---
repo transition
printf '# Changelog\n\n## Unreleased\n\n- **Old entry.** Text.\n  - Its test.\n\n## v1.0.0 (2026-01-01)\n\n- **First.**\n' > CHANGELOG.md
printf '\n- **B entry.** Text.\n\n' > changelog.d/b.md
printf -- '- **A entry.** Text.\n  - Its test.\n' > changelog.d/a.md
commit base
"$here/release-changelog.sh" 'v1.1.0 (2026-02-02)' > /dev/null
same "transition: CHANGELOG.md" CHANGELOG.md '# Changelog

## v1.1.0 (2026-02-02)

- **A entry.** Text.
  - Its test.
- **B entry.** Text.
- **Old entry.** Text.
  - Its test.

## v1.0.0 (2026-01-01)

- **First.**'
[ "$(ls changelog.d)" = README.md ] || fail "transition: changelog.d is not left with its README.md alone"
commit release
"$here/check-changelog.sh" HEAD~1 > /dev/null || fail "a release is refused"

# --- a release with files and no "## Unreleased" heading ---
printf -- '- **C entry.**\n' > changelog.d/c.md
commit entry
"$here/check-changelog.sh" HEAD~1 > /dev/null || fail "a file of changelog.d is refused"
"$here/release-changelog.sh" 'v1.2.0 (2026-03-03)' > /dev/null
same "no Unreleased: CHANGELOG.md" <(head -n 9 CHANGELOG.md) '# Changelog

## v1.2.0 (2026-03-03)

- **C entry.**

## v1.1.0 (2026-02-02)

- **A entry.** Text.'
commit release2

# --- what is refused ---
for h in '[1.3.0] - 2026-04-04' 'v1.3.0' '1.3.0 (2026-04-04)' 'v1.3.0 (schema 0.4)' 'v1.3.0 (2026-04-04) and more' '## v1.3.0 (2026-04-04)'; do
	printf -- '- **E entry.**\n' > changelog.d/e.md
	if "$here/release-changelog.sh" "$h" > /dev/null 2>&1; then fail "a release headed '$h' is made"; fi
	git checkout -q -- . && git clean -q -fd
done
printf -- '- **E entry.**\n' > changelog.d/e.md
"$here/release-changelog.sh" 'v1.3.0-rc.1 (2026-04-04)' > /dev/null || fail "a release candidate is refused"
git checkout -q -- . && git clean -q -fd
if "$here/release-changelog.sh" 'v1.3.0 (2026-04-04)' > /dev/null 2>&1; then fail "a release of nothing is made"; fi
if "$here/release-changelog.sh" 'v1.2.0 (2026-03-03)' > /dev/null 2>&1; then fail "a release named twice is made"; fi
git checkout -q -- . && git clean -q -fd

sed -i 's/^## v1.2.0 (2026-03-03)$/&\n\n- **Added by hand.**/' CHANGELOG.md
commit "an entry under a release"
"$here/check-changelog.sh" HEAD~1 > /dev/null || fail "a correction under a release is refused"

sed -i 's/^# Changelog$/&\n\n## Unreleased\n\n- **Added at the top.**/' CHANGELOG.md
commit "an entry at the top"
if "$here/check-changelog.sh" HEAD~1 > /dev/null 2>&1; then fail "an entry added at the top of CHANGELOG.md is let through"; fi
git reset -q --hard HEAD~1

printf -- '- **D entry.**\n' > changelog.d/d.md
sed -i 's/^# Changelog$/&\n\n## v1.3.0 (2026-04-04)\n\n- **By hand.**/' CHANGELOG.md
commit "a release that leaves a file"
if "$here/check-changelog.sh" HEAD~1 > /dev/null 2>&1; then fail "a release that leaves a file in changelog.d is let through"; fi
git reset -q --hard HEAD~1

sed -i 's/^# Changelog$/&\n\n## [1.3.0] - 2026-04-04\n\n- **By hand.**/' CHANGELOG.md
commit "a release headed in another form"
if "$here/check-changelog.sh" HEAD~1 > /dev/null 2>&1; then fail "a release headed in another form is let through"; fi

# --- "## [Unreleased]", with text before it, and an earlier release
# whose heading is of another form ---
repo brackets
printf '# Changelog\n\nHow this file is kept.\n\n## [Unreleased]\n\n- **Old entry.**\n\n## [1.0.0] - 2026-01-01\n\n- **First.**\n' > CHANGELOG.md
printf -- '- **New entry.**\n' > changelog.d/new.md
commit base
"$here/release-changelog.sh" 'v1.1.0 (2026-02-02)' > /dev/null
same "brackets: CHANGELOG.md" CHANGELOG.md '# Changelog

How this file is kept.

## v1.1.0 (2026-02-02)

- **New entry.**
- **Old entry.**

## [1.0.0] - 2026-01-01

- **First.**'
commit release
"$here/check-changelog.sh" HEAD~1 > /dev/null || fail "brackets: a release is refused"
sed -i 's/^How this file is kept\.$/&\n\n## [Unreleased]\n\n- **Added at the top.**/' CHANGELOG.md
commit "an entry at the top"
if "$here/check-changelog.sh" HEAD~1 > /dev/null 2>&1; then fail "brackets: an entry added at the top is let through"; fi

# --- a long file: nothing stops reading it early ---
repo long
{
	printf '# Changelog\n\n## Unreleased\n\n- **Old entry.**\n\n## v1.0.0 (2026-01-01)\n\n'
	for i in $(seq 1 20000); do echo "- **Entry $i of a long history, long enough that the file is some megabytes in all.**"; done
} > CHANGELOG.md
printf -- '- **New entry.**\n' > changelog.d/new.md
commit base
lines=$(wc -l < CHANGELOG.md)
"$here/release-changelog.sh" 'v1.1.0 (2026-02-02)' > /dev/null || fail "long file: the release fails"
same "long file: the top of CHANGELOG.md" <(head -n 8 CHANGELOG.md) '# Changelog

## v1.1.0 (2026-02-02)

- **New entry.**
- **Old entry.**

## v1.0.0 (2026-01-01)'
[ "$(wc -l < CHANGELOG.md)" = "$((lines + 1))" ] || fail "long file: $(wc -l < CHANGELOG.md) lines, want $((lines + 1))"
commit release
"$here/check-changelog.sh" HEAD~1 > /dev/null || fail "long file: a release is refused"
printf -- '- **Next entry.**\n' > changelog.d/next.md
commit entry
"$here/check-changelog.sh" HEAD~1 > /dev/null 2>"$work/err" || fail "long file: a file of changelog.d is refused"
[ -s "$work/err" ] && fail "long file: the check wrote errors: $(head -n 2 "$work/err")"

# --- the first release of a file with no release yet ---
repo first
printf '# Changelog\n' > CHANGELOG.md
printf -- '- **Only entry.**\n' > changelog.d/only.md
commit base
"$here/release-changelog.sh" 'v0.1.0 (2026-01-01)' > /dev/null
same "first release: CHANGELOG.md" CHANGELOG.md '# Changelog

## v0.1.0 (2026-01-01)

- **Only entry.**'

if [ "$fails" -ne 0 ]; then
	echo "$fails failed" >&2
	exit 1
fi
echo "changelog scripts: ok"
