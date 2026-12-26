# Security

This library is written to read files from people who are not trusted: an
upload, an attachment, a crawl. This page says what it promises about such
files, what it leaves to the caller, and how to report a problem.

## Reporting a vulnerability

Use GitHub's private reporting for this repository (the **Security** tab,
**Report a vulnerability**). Please do not open a public issue for something
that lets a file crash the library, exhaust memory, or read outside the
input. A file that reproduces the problem is the most useful thing to send.

Any of the following is a bug to report, whatever the file:

- a panic, a stack overflow, or a call that does not return;
- memory or time beyond what the limits allow;
- a result that is neither a valid document nor one of the shared errors.

## What a file cannot do

| | |
|---|---|
| **Reach anything** | No file other than the input is opened and no network connection is made. External entities, document type definitions, style sheets and `xi:include` are reported (`input.external_reference`), never fetched |
| **Grow by its entities** | Internal entities are expanded to a bounded depth and within a budget that grows with the size of the input; past it a reference is kept as written |
| **Crash the caller** | An offset, a length or a count taken from a file is checked before it is used, and what a file can nest or repeat has a bound |
| **Write what it likes into the output** | Text is valid UTF-8 with control characters removed. Names taken from the file are cleaned and held to a length |
| **Lose text unnoticed** | What a limit or a bound cuts is said with `limit.exceeded`, and what damage left unread with a warning of its own |

## What the caller decides

- **Limits.** The README's [Limits](README.md#limits) lists every limit, its
  default and what happens at it. The defaults are set so that no real file
  is refused. The limit on text grows with the size of the file, so a
  service that reads files from strangers sets `Limits.MaxTextBytes`
  itself: a document may take 16 times that limit in memory (go-fast-core's
  README, "How much text a file may become").
- **Time.** The library sets no limit of its own. Give `Extract` a context
  with a deadline.
- **Embedded files.** They are read only by the extractor the caller gives
  as `Options.Child`, within the same limits; without one they are listed.
- **Profiles.** A profile is a set of rules, not code; it is checked when it
  is loaded. Whoever writes a profile decides what of a file is given, and
  a `skip` rule leaves elements out (`xml.skipped_elements`).
- **What is shown.** XML declares nothing about display. A program that
  feeds a model with documents from strangers has to treat extracted text
  as untrusted input.

## How this is tested

- Seven fuzz targets (`.github/fuzz-targets.txt`) run on GitHub every week in
  which the code changed, and longer outside GitHub before a release; CI fuzzes
  on every pull request that changes code.
- Worst-case tests hold small files that stand for much more than they are
  to a bound on memory and time (go-fast-core's `limittest`).
