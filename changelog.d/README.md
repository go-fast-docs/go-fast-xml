# Changes not yet released

Each pull request that changes what the library does adds one file here,
and leaves `CHANGELOG.md` alone. Two pull requests then never edit the
same lines, and merging one does not put the others in conflict.

## Adding an entry

Add a file `changelog.d/<short-name>.md`, named after the branch or the
change (`xps-cut-document-list.md`). It holds the entry exactly as it is
to read in `CHANGELOG.md`: one or more list items, in the style of the
entries there, with nothing before or after them.

```markdown
- **What changed, in one sentence.** What it was, what it is now, and why.
  - New `TestName`; it failed before the change.
```

A pull request that changes nothing a user of the library can see (CI,
tests only) needs no file.

## At a release

The release pull request joins the files into `CHANGELOG.md` under the
heading of the release and removes them:

```sh
.github/scripts/release-changelog.sh 'v1.2.3 (2026-12-31)'
```

The heading of a release is its version, as it is tagged, and the day
of the release: `## v1.2.3 (2026-12-31)`. Every library of the series
writes it so, from 2026-12-12 on; the script and CI refuse any other
form. The releases before that keep the headings they had.

The entries are joined in the order of the names of their files. Entries
still under a `## Unreleased` heading of `CHANGELOG.md` come after them,
under the same heading of the release. This directory then holds only
this file, so it does not grow from release to release.

`.github/scripts/check-changelog.sh` keeps a pull request that is not a
release from adding to `CHANGELOG.md`; CI runs it.
