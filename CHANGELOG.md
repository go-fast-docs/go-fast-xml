# Changelog

## v0.23.0 (2026-12-27)

- **The licence is the Apache License 2.0**, where it was MIT. Commercial use, changes and forks are free as before, and nothing you build with it has to be opened. New are a grant of patent rights, credits in `NOTICE` that stay with every copy, a note in files that somebody changed, and the plain statement that the licence gives no right to the go-fast name and logo ([TRADEMARKS.md](https://github.com/go-fast-docs/go-fast/blob/main/TRADEMARKS.md)). Releases up to v0.22.2 stay under MIT.
- **New option `-exclude-notes[=kinds]`** in the command: Markdown, HTML and text without comments and other notes. It comes with go-fast-core v0.19.0 (was v0.16.0).
- **On go-fast-html v0.21.0** (was v0.20.3).

## v0.22.2 (2026-12-27)

- **The command is built with go-fast-html v0.20.3.** Its go.mod still named older releases, so a command installed from this repository read embedded documents as those did.
- **`TestReview5LookupKeyQuadratic` no longer fails on a busy machine.** It compared two times; it now reads an input that took 29 seconds before the fix it guards, and must take less than 10.
- **The comparison with other tools is the one of the series.** The older one of this repository (`bench/`) is removed; the README links to the figures measured with gofast v0.16.0.
- **The profile `service-public` has a page of its own** (`profiles/service-public.md`), as the others have; its table was in the README.
- **`SECURITY.md`** says what the library promises about files from strangers, what it leaves to the caller, and how to report a problem.
- **The package documentation has an example that runs** (`ExampleExtract`).
- **Comments and names say what is so now.** Comments that named phases of the work, tests that no longer exist or people are corrected, and parameters, results and functions nothing used are gone.
- **The code is written as Go 1.26 has it.** `go fix` was run over it (`min` and `max`, ranges over numbers and the like). Nothing it gives changes.
- **The workflow that fuzzes is named Weekly.** It was still named Nightly, and has run once a week since 2026-12-24.
- **The counting of what cleaning changed comes from go-fast-core** (`loss`), and the command's `-timeout` too. What the library gives is the same.
- **On go-fast-core v0.16.0** (was v0.15.2), which counts a reference to white space outside the root element of an XML file (`&#32;`) as text outside it.
- **The README is short, and what it said in detail is in `docs`**, in a file for each subject: the command, the library, how each kind of file maps, the warnings, the limits, speed. The detailed text is what it was, but for its references to other sections, which are links now.

## v0.22.1 (2026-12-25)

- **The first XML file of a process is read about 28 ms sooner.** All 26 built-in profiles were compiled at the first file; now only those for the root element the file has, once each: none for XML no profile is for, one of 0.7 ms for a feed, and at most 5 ms (`akn`).
  - New `TestBuiltinRoots`: the table they are found by is what the profiles say.
- **Small files read faster**: the table of names, the elements and the stack of a profile are kept for the next document, within bounds. A fresh process reads 998 files of less than 4 KB in 47 ms instead of 68, both changes together.
  - New `TestRoomOfTheLastDocument`.
- Built on go-fast-core v0.15.2, which builds the text of blocks faster. The output is the same.

## v0.22.0 (2026-12-24)

- **An author whose name a JATS article gives in several forms is one author.** The forms of `name-alternatives` were joined to one name (`Атласов Денис Игоревич Atlasov Denis Viktorovich`), and an author with a `name` beside them was listed twice. The first form is the author; the others are in `Extra["jats.author_alternatives"]`, as `first form / other form`.
  - A profile's `metadata` rule for an `author` can say so with `one_of` (PROFILE_FORMAT.md).
  - New `TestJATSAuthorAlternatives`; it failed before the change.
- **Less memory is used and dropped for each file, which takes less time.** A document's blocks are built in an array kept from the document before, and copied once to one of their length, not to larger arrays as they come; the queue of undecided blocks and the start of the input, read to find its encoding, have kept arrays too. Of 1,000 XML files of the benchmark the command takes 18 % less processor time and 6 % less time; what is written is the same.
  - The arrays kept are at most 8 MiB of blocks, about as many flags as such an array has blocks, and 1 MiB of input for each file read at the same time; Go frees them when they are not used.
  - New `TestKeptRoom`.
  - A part's blocks have room for no more than they are; `TestProfileBlockRoom`, which had the room of the first guess, now asks for that. Only a part of more than 8 MiB of blocks keeps the room it grew to.
- Built on go-fast-core v0.15.1.

## v0.21.0 (2026-12-23)

- **Feeds: dates, links and identifiers are in the text too.** The date,
  link and guid of an RSS item or Atom entry were in the attributes of its
  heading, and what the feed says of itself (link, language, dates,
  author, rights) in the metadata, so that Markdown and plain text gave
  neither. Each is now also a row of a table of names and values, under
  the file's own names (`pubDate`, `link`, `owner/email`) and cited at its
  element: one table for the feed before its first item, one at the end of
  each item. The attributes and the metadata are as they were. An item
  with only a link or a guid gives them as such a table, where it gave
  paragraphs.
  - Profiles: the key `listed` (PROFILE_FORMAT.md).
  - `TestFeedOracles` checks every row against the file; the feed tests
    have the new tables.

## v0.20.0 (2026-12-22)

- **The command writes HTML**: `-format html`, a page for one document and one page of all for several. It has what the Markdown has,
  and merged cells, underlining, the numbers of a list and the places that links lead to (go-fast-core's README, HTML).
  `-fragment` writes an `<article>` in place of a page.
- go-fast-core is v0.14.0.

## v0.19.0 (2026-12-20)

- **Pins go-fast-core v0.12.1 (from v0.10.0)**: `gofastxml` takes its shared flags for formatting (README; go-fast-core's README, Inline Markdown and Commands).
  - **Markdown has the formatting and the links of the document: `-spans` is on for it, and `-emphasis` with it.** `-emphasis=false` leaves out bold, italic and the like and keeps the links; `-spans=false` leaves out the links of text too, and gives the text as it was but for pictures and the end of a heading like `Code #`, now `Code \#`. No option brings back two things: the line of a picture with no address of the web was `![](its ID)`, a link that led nowhere, and is `<!-- image -->` with the alternative text on the next line, as a link where the picture stands in one; and a link to a script (`javascript:`, `vbscript:`, `data:`), which `-spans` wrote, is its text alone. The Markdown a Go program gets has the formatting when it sets `Options.Spans`, and the escapes in any case; `RenderOptions.NoEmphasis` leaves both out.
  - The Markdown of the 9,335 development files grows by 4.1%. JSON (but for `schema_version`, 0.5) and text are the same byte for byte.
  - The command has no `-images`, as before: an XML document names its pictures and holds none.
  - New `TestFormatting` in the command.
- **Pins go-fast-html v0.18.0 (from v0.17.0)**, which the command uses to read HTML children: such a child is read as that release reads it (its changelog). The library does not use it.

## v0.18.0 (2026-12-16)

- **Pins go-fast-core v0.8.0 (from v0.7.1): Markdown and text change as core's renderers do, and the JSON does not.** What `Markdown()` and `Text()` write is core's, and v0.8.0 changes it (its CHANGELOG): a list item nested in another is written under its parent's text, at the column where that text begins, where it was 4 spaces in for each level (CORE-R8); a footnote is a paragraph that begins with its escaped marker, `\[^1]: text` (CORE-R3); a `<` that may start an HTML block and a `[` that may start a link definition are escaped at the start of a line (CORE-R2); with `-loc-markers`, a value holding `--` is quoted (CORE-R14). No test or golden file of this library expected the old Markdown: none changed.
  - Over the 12,419 XML files of the corpus (9,335 development, 3,084 held out, none missing) and the 39 files under `testdata/profiles`, the command built at the main branch against this branch, in JSON, in Markdown and in Markdown with `-loc-markers`: the JSON, the exit statuses and the messages are the same for every file (the held-out files by hash). The Markdown changes in 3,556 development files (3,557 with `-loc-markers`) and 1,182 held-out files (1,182), go-fast-core having measured 3,557 and 1,181: Service-Public 3,146 and 1,045, BOAMP 117 and 43, Canada's laws 104 and 38, XLIFF 87 and 26, JATS 33 and 4, feeds 18 (19 with `-loc-markers`) and 6, Akoma Ntoso 13 and 4, CLML 12 and 1, DITA 8 and 4, CDA 5 and 0, DILA 4 and 3, DocBook 3 and 2, TEI 3 and 2, S1000D 2 and 3, NITF 1 and 0, NewsML-G2 0 and 1.
  - Every changed line of the development files is one of these (a file may have several): a list item at another column, 141,755 lines in 3,316 files, and the lines of an item that continue it, 2 lines in 1 file; a footnote's marker escaped, 1,370 lines in 139 files; a `<` escaped at the start of a line, 35,790 lines in 98 files (XLIFF and feeds whose text is markup), and at the start of an item, 4 lines in 2 files; a `[` escaped at the start of a line, 7 lines in 5 files, and of an item, 20 lines in 4 files; with `-loc-markers`, an anchor holding `--` quoted, 6 lines in 3 files. No line changed in another way, and no file has a line more or fewer. Of the 39 files under `testdata/profiles`, 7 change: 4 by a footnote, 2 by a list item, 1 by a `<`.
- **A namespace declaration that stands after the 1,024 attributes kept of one tag is still bound** (`MaxAttributes`; core's CORE-R5). Its prefix was left unbound: `input.repaired` said "1 prefix not declared or namespace declaration not allowed", and the elements and attributes of that prefix were in no namespace, so a profile's rules did not match them. The attributes past the bound are cut and counted in `limit.exceeded` as before, the declaration among them, as it is not given as an attribute. No file of the corpus has such a tag. Core's other changes to the XML scanner do not show here: the library does not call `Skip` or `AppendText` (CORE-R11, CORE-R12), and an error of the reader ends the reading with that error and no document, so a reference it cuts short is counted nowhere (CORE-R23).
  - New `TestDeclarationPastMaxAttributesIsBound`; it failed before the pin.
- Reading takes 0.35% more instructions at the pin over the 9,335 development files (46.39 to 46.55 thousand million, each file's least of 5 readings on one thread, two runs each, 0.04% apart) and 0.15% more over the 4,194 Service-Public files `BenchmarkBatch` reads. With the smaller frame of the entry below it is 0.22% more than before the pin over the development files (46.49 thousand million) and the same over the Service-Public files (12.80 thousand million, as before the pin); a batch of `BenchmarkBatch` `file` allocates 1,112.9 MB where it allocated 1,113.7 MB, in as many allocations (5,833,800).
- **With `Options.Images` set to `ImagesNone`, an image's alternative text is kept as a note where the image stood** (go-fast-core v0.8.0's rule for every library; README, "Without images"; PROFILE_FORMAT.md, `image`). A profile makes no image block then, as before. The alternative text, which is the image block's text otherwise, was lost where the profile reads it from an attribute (NITF and NewsML-G2 `alternate-text` and `alt`, Akoma Ntoso and patents `alt`, CLML `Description`), and where it reads it from a child element (JATS `alt-text`, DITA `alt`, CDA `caption`, the `title` of an RSS `image`, Service-Public `TexteDeRemplacement`) the child was read as text of its own, a paragraph after the blocks of the image's other children. It is now a `note` with `Attrs["type"]` `attribute` and, in `Attrs["attribute"]`, the name the format has for the text, which is the attribute or the child element the rule's `alt` reads. The note has the image block's `Loc`, its anchor and its `Display` reason (a profile's `display` rule on the image or on an element around it; no built-in profile has one), and stands where the image block stands: where the image is met, after the table for an image in a cell, after the note for one in a note. It is there once, with nothing of what the rule's `attrs` say of the image, nor its address or link. The image's rule reads what it reads with images, every value it takes from an attribute or a child element (`id`, `alt`, `anchor`, `attrs`, `mark`, `extra`), so a child read for the image is not read again as text: the `url` of an RSS `image`, the image block's `Image.ID` with images, was a paragraph holding the address with `ImagesNone`, and is no longer. A reading with `ImagesNone` now gives the blocks a reading with images gives, in the same order, each image block replaced by its note or, with no alternative text, left out, and no other difference; the text budget is charged as with images, so a reading it cuts short stops at the same block. An image with no alternative text, or one that is empty or white space alone, gives no note. With images nothing changes: over the corpus the JSON is the same (above). DocBook's `alt` and `textobject`, TEI's `figDesc`, JATS's `long-desc` and the `AlternateText` of Canada's laws are paragraphs of their own with images and without, so nothing changes for them; generic reading makes no image block.
  - Over the corpus, read with images and with `ImagesNone`: the 9,334 development files that are read have 3,051 image blocks, 669 with alternative text, and with `ImagesNone` 669 notes, each with the text, the location and the anchor of its image block (patents 618, Service-Public 28, feeds 22, NITF 1); the 3,084 held-out files have 2,156 image blocks, 94 with alternative text, and 94 notes. None carries a `Display` reason, as no block of these files does. Every other block is the same, field for field and in the same order, in every file of both sets (22 development and 8 held-out feeds had the `url` paragraph before); the warnings are the same.
  - New `TestImagesNoneKeepsAlternativeText`, `TestImagesNoneBuiltInProfiles` (11 cases, one for each name above), `TestImagesNoneReadsWhatTheImageRuleReads` (an RSS `image`, and a profile whose image rule reads its address and a value of `Attrs` from children) and `TestImagesNoneNoteKeepsDisplay`; they failed before. `TestImagesNoneWhereTheTextIsABlock` (DocBook, TEI) passed before and passes now. `FuzzProfile` reads each input with `ImagesNone` too and checks that equality of the blocks. The engine's frame of an open element is 808 bytes, where it was 832 (four flags that took a word each are declared together).
- **Pins go-fast-core v0.8.1 (from v0.8.0): nothing the library writes changes.** v0.8.1 changes core's documentation, adds a package this library does not use (`langid`) and makes the XML scanner, `xmlscan`, do less work for the same tokens (its CHANGELOG). No code and no test of this library changes.
  - Over the 12,419 XML files of the corpus (9,335 development, 3,084 held out, none missing) and the 50 files under `testdata/profiles`, the command built at the main branch against this branch, in JSON and in Markdown: the output, the exit status and the messages are the same for every file, by SHA-256 (1,545 MB of JSON and 321 MB of Markdown; one development file and two of `testdata/profiles` are refused, by both). `TestOutputDigests`, its digests written at the main branch: 18,670 compared (the 9,335 development files, with their profile and with generic reading), none differs.
  - Reading takes 0.31% fewer instructions over the 9,335 development files (46.49 to 46.35 thousand million, each file's least of 5 readings on one thread, one run on each side). Over the 4,194 Service-Public files `BenchmarkBatch` reads it is 12.82 and 12.81 thousand million, a difference (0.06%) smaller than that of two runs of one build (0.09%). A batch of `BenchmarkBatch` `file` allocates what it did (1,104.4 MB in 5,750,500 allocations).
- **A part of pictures alone has `part.image_only`.** The library gave the warning for no part: a part whose blocks were all image blocks had no warning, and with `ImagesNone` a document whose images, all it had, have no alternative text was `part.no_text`. An image's alternative text is the image's, not text of the part (go-fast-core's README, Warnings): a part where the profile's image rules made at least one image block and nothing made a block of another kind (no paragraph, heading, caption, table or note, not a comment either) now has `part.image_only` (warning), whether the images have alternative text or not and whatever `Options.Images` is: with `ImagesNone` too, where the text stands as notes and an image with none leaves no block. A part that has `part.failed` has neither, as in go-fast-ooxml. `part.no_text` is as before for a document with no block and no image; generic reading makes no image block and never gives `part.image_only`.
  - No file of the corpus has such a part (9,335 development files and 3,084 held-out, with images and with `ImagesNone`): the output of the command is the same for every one of them, in JSON and in Markdown.
  - New `TestPartImageOnly` and `TestPartImageOnlyBuiltIn`; they failed before. `FuzzProfile` checks that each part has the same warnings with images and with `ImagesNone`.
- **An attribute note carries the `Display` reasons declared for the element its attribute is on** (go-fast-core's README, note types), by a profile's `display` rule on that element or on one around it, and has none of its own. The attribute notes of profile reading already did (the note of an attribute of an element with no rule, a `note` rule of type `attribute`, an `inline` rule's `title`, a section's value that found no block), but in one case: an element with a `display` that is taken into the text of the block it stands in (a paragraph in a table cell, a paragraph inside a paragraph) had its `display` not read, so the attribute notes inside it, and an image or a note standing there as a block of its own, were given with no reason. They now carry it. The text of such an element is still in the cell or the block around it, which does not carry the reason: a reason is said of a whole block. Generic reading has no `display` rule, and the built-in profiles none, so no block of the corpus has a reason (544,160 attribute notes in the 12,418 files read) and nothing changes for it.
  - New `TestAttributeNotesCarryDisplay` (two of its notes failed before) and `TestDisplayOfAnElementTakenIntoText` (failed before).
- **A failed read reports its cause and `ErrMalformed`.** When the input cannot be read (a disk or a connection that fails), `errors.Is` and `errors.As` find the reader's own error in the error `Extract` returns, beside `gofastcore.ErrMalformed`; it was in the message only. The message is the same. When the read fails because the context is done, the error is the context's alone, where it was `ErrMalformed`. It is so in every library of the series.
  - A read that fails after an element is `part.failed`, as before, with what was read before it.
  - `TestReadError` checks both errors, a file and the context; it failed before the change.
- **Pins go-fast-core v0.10.0 (from v0.9.2)**, which brings the default limit on text that grows with the size of the file, `Document.WriteJSON`, and the command's options in the line on standard error. What each changes here is said in an entry of its own.
- **Pins go-fast-core v0.9.2 (from v0.8.1).** v0.9.0 reads a code point from U+0080 to U+009F as the windows-1252 character of its value (`text.c1_read_as_windows_1252`) and bounds a name on the bytes written. v0.9.1 gives a row of a table and a cell's detail a cost of their own against `Limits.MaxTextBytes` (`RowCost`, `DetailCost`) and no longer takes U+0085 for white space (`clean.TrimSpace`, `Fields`, `IsSpace`). v0.9.2 holds the collector at its default settings while a limit test measures. The entries below take these up. The others do not reach this library: the items of an ordered list are numbered in plain decimals, and no name of a numbering format is read (`text.numbering_format_unknown`); no container is read, so no name of a member is a path (`PathEscape`); no message with attachments outside its parts is read.
  - Compared with the command against the main branch over the XML files of the corpus (9,335 development, 3,084 held-out, 0 missing), in JSON, JSON with `-spans`, Markdown and text, by hash, exit status and message. At the default limits 112 development and 34 held-out files change, all by the next entry; no exit status changes, and no character of the text is lost. In three of the development files nothing changes but the words and the number of the warning of control characters removed, two of which counted one character four times.
- **A code point from U+0080 to U+009F is read as the windows-1252 character it stands for, and is no longer removed** (go-fast-core's rule for the series; README, Encodings). The library removed every such code point and counted it in `text.control_characters_removed`, but for U+0085, which was white space. The 27 that windows-1252 defines are now read as that character (U+0080 the euro sign, U+0092 the right single quotation mark), the five it leaves undefined (U+0081, U+008D, U+008F, U+0090, U+009D) are written as U+FFFD so that the place shows, and none is removed. It is so for one written as itself and for a reference to one (`&#128;`). The C0 controls and U+007F are removed and counted as before. A document in windows-1252, declared or recognised, has the characters, and only the five undefined bytes are counted.
  - **New warning `text.c1_read_as_windows_1252`** (severity `warning`), worded by go-fast-core's `C1ReadAsWindows1252Message`; `text.control_characters_removed` is worded by `ControlCharactersRemovedMessage` and no longer counts these code points.
  - **U+0085 is the ellipsis in XML 1.0 and in XML 1.1 alike**, written as itself or as a reference, and not white space or a line end. XML 1.1 reads one written as itself as a line end; this library departs from it there, by go-fast-core's rule (its README, "U+0085 is the ellipsis, not a line end or white space"). Where the library trims or splits text before it is cleaned (the values of attributes and metadata, the tokens a profile's selector tests) it uses `clean.TrimSpace`, `Fields` and `IsSpace`, which are Go's but for U+0085. The white space of the markup is XML's own, as it was.
  - **The counts are of the text given, once, where it is given.** Each warning is on the part whose text it counts, and on the document for its metadata; the count was one for the whole document, on the last part, and took in values that were read and not given, or given twice. What a limit leaves out, a row that is dropped and the cut part of a value are not counted. Names (of elements, attributes and keys, `Loc.Element`) are read the same way and not counted.
  - **A `codepoint` value from 80 to 9F (hexadecimal) gives the windows-1252 character**, as anywhere in the text; it gave nothing and was counted in `xml.unmapped_attributes` (Formex `QUOT.START@CODE`, XLIFF 2 `cp@hex`; PROFILE_FORMAT.md).
  - **`MaxValueBytes` and `MaxCellBytes` bound the text as it is given, after cleaning**, as the text budget does. Cleaning can write more bytes than it reads (such a code point is two bytes, its character mostly three), so a value could be given longer than its bound. It is cut where a character starts, and said to be cut.
  - In an anchor or a value of the metadata, a tab or a line end written as a reference (`&#9;`, `&#10;`) is a space; it was taken out, and joined the words beside it.
  - Of the 112 development files 109 have the new warning: 1,430 code points read as characters and 19 replaced by U+FFFD. 93 are French court decisions and laws (DILA), 11 French procurement notices (BOAMP), 2 eForms and 2 TED notices and one British law: "soit 18 000 € outre 10 000 € par application" had no euro signs, "la mise en œuvre" was "la mise en uvre", and "Le salarié (…)" was "( )".
  - New `TestC1ReadAsWindows1252`, `TestC1EveryPlace` (40 places), `TestC1EmbeddedDocument`, `TestC1WithinBounds`, `TestC1LeftOutByALimitNotCounted`, `TestC1NotInADeclaredEncoding` and `TestU0085IsNotWhiteSpace`; they failed before the change.
- **A table takes its cost of `Limits.MaxTextBytes` by go-fast-core's rule: `RowCost` (48) for each row and, with `Options.Spans`, `DetailCost` (24) for each entry of `Table.Cells`, beyond `BlockCost`, `CellCost` and the text** (README, Limits). A row took nothing for itself, and a cell that links its address alone, at the table's end. It is so for every table a profile makes: rows and cells, CALS, rows of attributes, cells by column and by key, names and values, and the table of a row's other values. The cost is taken as the rows are read, and given back for a row that is dropped.
  - Two million rows with no cell took nothing from the limit and held 1,070 MiB, under a limit of 4 MiB and of 16 MiB alike; they hold 79 and 181 MiB. The most that any of these tables of small rows holds is 89 MiB under 4 MiB (was 1,070, of the 96 `limittest` allows) and 232 MiB under 16 MiB (was 1,070, of 288); of tables of links, 59 and 171 MiB (was 206 and 339).
  - **At a limit of 20,000 bytes** (`-max-text-bytes 20000`) 1,813 development and 604 held-out files change, in JSON or JSON with `-spans`; no exit status does. Those the entry on U+0080 to U+009F does not change are cut at another place, mostly earlier, by the cost of the rows: each gives first blocks and rows of the whole document, and `limit.exceeded` says where it is cut.
  - New `TestTextLimitRows` (go-fast-core's `limittest.CheckRows`, for seven ways a table is made), `TestTextLimitDetails` (`limittest.CheckDetails`) and `TestTableCostExact` (a document is whole under a limit of what its blocks cost, and cut under one byte less); they failed before the change, and give the same result at `GOGC` 5, 100 and off.
- **Input that cannot be read is `ErrMalformed`, with the reader's error in the message.** Where reading failed before an element was read, `Extract` returned the reader's error alone, which is none of go-fast-core's errors; it is now worded as in go-fast-html, go-fast-email and go-fast-rtf ("gofastxml: reading the input: unexpected EOF: gofastcore: malformed input"). A failure after an element is `part.failed`, as before. New `TestReadError`; it failed before the change.
- **The help of the flags the go-fast commands share is the same sentence in each.** `-spans`: "report bold, italic and the like, and links, as spans". `-max-input-bytes`: "size of a file read (0: the default, 4 GiB; -1: no limit)". `-max-decoded-bytes` says that the documents embedded in a file are taken from the same limit: "bytes entity expansion produces and embedded documents hold, in a file and the files embedded in it". `-max-text-bytes`: "bytes of text a document and the files embedded in it may hold". New `TestSharedFlagHelp`.
- **Cost of the above**, in instructions (counted by the processor, one thread, the median of five runs by turns), against the main branch: `BenchmarkExtract` -0.9%, `BenchmarkExtractNoAttributes` +0.7%, `BenchmarkServicePublic` +1.1%, `BenchmarkBatch` +1.9% with the profile and +0.6% in generic reading; the command over every sixth of the development files (1,555) +0.9%. Two runs of one build differ by as much as 1.6%. The bytes and the number of allocations are the same.
- **Pins go-fast-html v0.17.0 (from v0.16.0)**, which reads the HTML embedded in a document. What changes for it is in that library's changelog.
  - Over 18,670 files, against the main branch: JSON with spans differs in 26, all of it in embedded HTML documents: fewer spans that repeat a style already given, lists no longer a level too deep after an end tag that left an item open, and `part.image_only`. The XML documents themselves are the same.
- **A table that the text budget ends in is given with the rows read, and `limit.exceeded` says after which row it is cut off.** When `Limits.MaxTextBytes` ran out inside a table of a profile (TMX, XLIFF 1.2 and 2, PubMed, the invoices, CALS and HTML tables), the whole table was left out: a translation memory larger than the budget gave no block at all and `part.no_text`, though the rows read until then were within the budget. A table now takes the cost of its rows from the budget as they are read. When the budget has not got what the next cell or row asks for, reading stops there, the row being read is left out (a row is kept whole or not at all, and with it the rows a `rest_table` took from it), and the table is given with the rows read before it, their `RowLocs`, and the merges and links that lie within them. So it is for a table whose rows were read while blocks placed before it took the budget (an invoice's lines): rows are left out from the end until the block fits. `limit.exceeded` names the row, counted in the block's rows, in go-fast-core's wording (`TextLimitMessage`): "the limit on text (Limits.MaxTextBytes) was reached; the table is cut off after its row 7408; reading stopped with about N bytes of input left unread"; with several such tables, "2 tables are cut off: after their rows 3, 5, in the order of their blocks". Of a table that was still open when reading stopped for another block's text, in no row of its own, every row read is there and it is not known whether the file has more: the message then says only "reading stopped inside a table, which has its rows up to row 31; rows after it, if the file has any, are not read; about N bytes of input left unread". The table of names and values beside an invoice's lines is cut on its own, from its end: it can keep rows of a line the table of lines lost, and both are named. A part that keeps rows has no `part.no_text`. A reading the budget does not cut short takes from it what it took before: over the corpus at the default limit no file changes. The README's Limits say what happens to a table.
  - New `TestTableCutAtTextLimit` (TMX, XLIFF 1.2, XLIFF 2, a CALS table, an HTML table, each of 20,000 rows under budgets of 2,000 to 1,000,000 bytes: the rows kept are the file's first rows, whole and in order, as many as the message says: a table of 7,408 rows for the TMX under 1,000,000 bytes, where there was no table), `TestStopMessage` (each form of the message), `TestTableCutBuiltInSamples` (every sample of the built-in profiles, an invoice of 60 lines, tables with spans, links, notes and tables in their cells and a table followed by a long note, under every budget that cuts them short: 660 tables cut short, each the first rows of the table read with no limit, the document valid and within the budget) and `TestTableCutMemory` (go-fast-core's `limittest`: a table that stands for 2 GiB of rows held, as measured, at most 30 MiB under a budget of 4 MiB and 106 MiB under 16 MiB for TMX, 21 and 70 MiB for XLIFF, 39 and 145 MiB for a CALS table, where the rule allows 96 and 288 MiB). They failed before.
- **Behaviour change: an inline rule's `"space": true` sets its element off from an element next to it, no longer from text; `"space": "always"` is the former meaning.** `"space": true` held a space before and after the element whatever stood there, so the fields of a citation were set off from the punctuation the file writes between them: "Roe P ( 2011 ) . On tests ." It now holds a space before the element when it starts right after another element's end tag, and after it when another element starts right after its end tag, with no character data between the two: `<surname>Roe</surname><given-names>P</given-names>` is still `Roe P`, and text that touches the element stays as written, "Roe P (2011). On tests." The second value `"space": "always"` holds the space on both sides whatever is there, as `true` did until now. A profile of yours that says `"space": true` gets the new meaning; say `"always"` where an element must be set off from text too. PROFILE_FORMAT.md and the profiles' pages say which is which.
  - The built-in profiles give `"always"` to the elements that stand for a gap or carry a value of their own, so that no text is run together that was separate: NITF's and NewsML-G2's `byttl` ("By BERNARD CONDON AP Business Writer"), the `Leader` and `LeaderRightJustified` of Canada's laws (a form's blank, the gap before a check box: "this day of , 19 ."), every inline with a `value` (TEI's `pb` and `milestone`, TED's `COUNTRY`), and JATS's `collab/contrib-group` (the members a collaboration lists after its name).
  - `"space": true` is new on DocBook's `guibutton`, `guiicon`, `guilabel`, `guimenu`, `guimenuitem`, `guisubmenu`, `keycap`, `keysym` and `mousebutton`, DITA's `uicontrol`, and TEI's `add` and `del`: the keys of a `keycombo` and the steps of a `menuchoice` were run together ("CtrlC", "FichierOuvrir") and are now "Ctrl C", "Fichier Ouvrir".
  - Over the 9,335 development XML files, in Markdown: 35 files change by this, in white space alone (the text with all white space removed is the same in each). 6,417 spaces are no longer added, 6,364 of them in 25 JATS files, 44 in 6 TEI files and 9 in 4 DocBook files; 18 spaces are new, between menu and key items of 2 of the DocBook files; no two words are joined that were separate, and the files of Canada's laws and NITF do not change. In JSON a seventh TEI file changes too, in a metadata value (53 spaces in the 7). Of the 3,084 held-out files 9 change in Markdown and 11 in JSON, in white space alone, with no two words joined (counted only).
  - New `TestProfileInlineSpaceModes` and `TestBuiltinSpaceRules`; `TestProfileInlineSpace` and `TestJatsFixture` hold the new text ("On x.", "University of Tests, UK"). They failed before.
- **A date with a time zone and no time fills `Metadata.Created` and `Metadata.Modified`; a date that cannot be read is flagged.** A `metadata` rule of field `created` or `modified` did not read an `xsd:date` written with a zone (`2025-01-14+01:00`, `2025-01-14Z`), which is how eForms writes `cbc:IssueDate`: `Metadata.Created` stayed empty and the date was kept in `Metadata.Extra["created"]` with nothing said. Such a date is now read as the start of its day in the zone it names (`2025-01-14T00:00:00+01:00`). A date that still cannot be read (an RFC 822 date with the name of a zone, a date in words) is kept as written in `Metadata.Extra` as before, and the document now has `input.repaired` (info) for it, in the words go-fast-ooxml, go-fast-odf and go-fast-pdf use: "the date of the element issued is not a date that can be read; it is kept as written in Metadata.Extra["created"]", once for each element name and field (at most 64).
  - Over the corpus: `Metadata.Created` is now filled in the 521 development files that kept the date in `Extra` (all eForms notices) and in 169 held-out files; no file of either set has a date that cannot be read, so none gets the new warning.
  - A date read inside a table of names and values (NITF's `date.issue`) that cannot be read is not flagged: it is not moved to `Metadata.Extra`, and stays in its row of the table as written (`TestPairDateKeptInItsRow`; this is as it was).
  - New `TestDateWithZone` and `TestDateKeptAsWrittenIsFlagged`; they failed before.
- **A document whose XML declaration names an encoding that is not known is read, not refused.** A declaration naming a label that is no encoding (`UTF-8-W/O-BOM`, `UTF8-BOM`) made `Extract` return `ErrUnsupported`, though the bytes were valid UTF-8. Such a label now decides nothing: the document is read as one that declares no encoding is, as UTF-8 when its first MiB is valid UTF-8, else in the encoding recognised from its bytes (`text.encoding_detected` then says so), and is refused only when none is recognised. `xml.charset_unsupported` (warning) names the label and what the document was read as, in go-fast-html's words: "the document declares the encoding "UTF-8-W/O-BOM", which is not decoded; it was read as UTF-8". The same holds for a label of an encoding that exists and is not decoded (`ISO-2022-KR`, `UTF-7`) when the bytes are valid UTF-8. A file with a byte order mark, or whose first bytes show UTF-16, is read as those say, as before, and an unknown label in its declaration is now reported with the same warning (it was not said). UTF-32 and EBCDIC are refused as before.
  - Over the corpus: 1 development file (an invoice) that was refused is now read, with the warning; no held-out file changes. No file of either set has a byte order mark and an unknown label.
  - New `TestUnknownLabel`, `TestUnknownDeclaredEncoding` and `TestUnknownDeclaredEncodingAfterBOM`; they failed before. `TestUnsupported` and the unsupported case of `TestEncodings` now use bytes that are not UTF-8 where they expect the refusal.
- **The content of an embedded HTML or XHTML document is bounded as an attachment is, at 64 MiB, not at 1 MiB.** The content a `document` rule hands to the child extractor was cut at `MaxCellBytes` (1 MiB), the bound of a table cell: the HTML page of a procurement notice of 1.8 MB lost its second half. It is now bounded by `MaxAttachmentBytes` (64 MiB), as an attachment's base64 is, and still taken from `Limits.MaxDecodedBytes` before the child reads. A content longer than that is cut there, with `limit.exceeded` ("1 content of embedded documents longer than 67108864 bytes cut"). The paragraph the body keeps when the content is not handed over is bounded by `MaxCellBytes` as before, and its cut now has a message of its own ("1 text of embedded documents kept in the body longer than 1048576 bytes cut"). One content is held at a time, so the memory a reading may hold besides the document goes from 1 MiB to 64 MiB for this.
  - Over the corpus: 1 development file (a BOAMP notice) changes: its embedded page is whole, 8,541 blocks where it had 4,562, and has no `limit.exceeded`. No held-out file changes.
  - `TestDocumentSizeBound` holds the two bounds; new `TestDocCapBound`. They failed before.
- **A footnote written in the document's title is a block of its own, not text of the title.** A footnote or note inside a title that a `metadata` rule of field `title` reads (DocBook's `info/title`, TEI's `titleStmt/title`, JATS's `article-title`) was fused into `Metadata.Title` and the level-1 heading: "Rapport annuelVersion provisoire. 2025". It is now read as a section title's footnote already was: a block that follows the title's heading (where `also_heading` makes one, else where it stands), and the title is the title's own text, "Rapport annuel 2025".
  - No file of the corpus changes (9,335 development, 3,084 held-out).
  - New `TestNoteInDocumentTitle`; it failed before.
- **A list item that gives its own label has no generated number beside it when its list stands in a paragraph or a table cell.** A list inside a paragraph or a cell is read as lines of that block. An item of an ordered list that had its own `label` got the list's number too, and a line break after the label: "1. a)" and then "first" on the next line, "1. 1. cell first" in a cell. The number is now held until the line's first text and gives way to the item's label, as it does for a list of blocks: "a) first", "1. cell first". An item with no label keeps its number ("2. second"). The JATS rule that read `p/list/list-item/label` as inline text is removed: the label is the item's marker wherever the list stands.
  - Over the corpus: 1 development file (JATS) changes, in 7 items of a list in a paragraph whose labels are dashes: "— Susceptible individuals" on one line, where the dash stood on a line of its own. No held-out file changes by this.
  - New `TestItemLabelInParagraphAndCell`; it failed before.
- The figures measured over the corpus in the profiles' pages are corrected where these changes alter them: `profiles/cii.md` (the development file with the unknown encoding label is read: 124 files with `cii`, no error, 2,712 tables, 8,391 names checked by the oracle), `profiles/tmx.md` (held-out, under the test's text budget of 32 MiB: 18 tables where there were 17 and one `part.no_text`), `profiles/boamp.md` (the longest page handed over is 1,883,367 bytes). The other figures there are as they were.
- **The default of `Limits.MaxTextBytes` grows with the size of the file: 256 MiB and 8 times its bytes** (go-fast-core's `Limits.TextLimit`). It was 256 MiB for a file of any size, which cuts large files that are simply full of text. Of an XML file of 154 MiB (3,377,071 blocks) 39% of the text was given; it is read whole now, in 4.0 s with 4 processors, and the command peaks at 2.9 GiB where it took 2.7 (its JSON written as it goes, below). A value that is set is used exactly as given, and -1 is no limit, as before. An embedded document has the default of its own size, and no more than the document it is embedded in has left. What a hostile file may take grows with its size too: a document may take 16 times the limit in memory (go-fast-core's README, "How much text a file may become"), so a service that reads files from strangers sets `MaxTextBytes` itself.
  - New `TestTextLimitGrowsWithTheFile`.
- **`-timeout`: the longest one file may take, 30 s by default.** A file that takes longer, with the files embedded in it, fails with one line that names it and the limit; nothing of it is written, the next file is read, and the exit status is 1. The time counts from when the reading of the file starts, not while it waits for its turn. A file could hold up a batch for as long as it liked. `-timeout 0` is no limit, as before. The default comes from measurement: on a Raspberry Pi 4 with 2 GB the slowest legitimate file that fitted in its memory took 23.8 s beside other work; a PDF report of 423 MB, read there with `GOMEMLIMIT=1000MiB`, took 36.7 s and needs a longer `-timeout` on such a board. Every go-fast command has the flag, with the same sentence in its help.
  - New `TestTimeout` and `TestStartFile`; they failed before the change.
  - The library sets no limit of time of its own, as before: the README says how a program sets one, and that a service reading untrusted files must.
- **The command writes the JSON of a document as it goes, not made whole first** (go-fast-core's `Document.WriteJSON`). The JSON was made in a buffer beside the document, which for a large one took more memory than the document: the XML file above, read whole, peaks at 2.9 GiB where it took 8.1. The bytes are the same.
  - New `TestJSONWrittenInPieces`; it failed before the change.
- **Pins go-fast-core v0.7.1 (from v0.7.0); the output is unchanged.** v0.7.1 adds the XML scanner's option `xmlscan.Options.DeepNames`, which this library does not set: elements nested deeper than 512 are read as before, as part of the element around them, their text kept. Without the option the scanner reads as before, with what go-fast-core measured as 0.10 to 0.15% more instructions over go-fast-ooxml's files (its CHANGELOG).
  - Over every file of the shared corpus, those this library does not read too (10,313 dev files, 3,414 held-out), the command's JSON against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash).
- **Pins go-fast-core v0.7.0 (from v0.6.6): reading allocates a little less, and the output is unchanged.** v0.7.0 makes `Location.Chars` and `CharsLength` `uint32`, not `int64`, so that a `Block` is 248 bytes again, not 256: an object of more than 512 bytes that holds pointers carries an 8-byte header inside its size class, so from 256 bytes every array of a `[]Block` grown by append from 3 blocks up took the next size class (go-fast-core: 10 to 20 percent more bytes for such arrays). This library does not name the two fields; the JSON and schema 0.4 are unchanged. Measured with one worker, the collector held off, each file's least of 15 readings (5 rounds of 3; a round of 3 alone varied by up to a few percent from one run to the next), in MB of 10^6 bytes: over the shared corpus's 9,335 development XML files, 3,984.11 MB allocated where it was 4,040.83 (1.4% less, the same in each round; 7,790 files less, 19 more), and 0.003% fewer allocations. Over the shared corpus's XML files (9,335 development, 3,083 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **Pins go-fast-core v0.6.6 (from v0.6.4); the output is unchanged.** v0.6.6 declares the fields of `Block`, `Span` and `Part` in the order that leaves the least padding: a `Block` takes 256 bytes (248 with v0.6.4; v0.6.5's `Location.PageLabel`, a string this library does not fill, made it 264), a `Span` 56 where it took 64, and a `Part` 112 where it took 120; go-fast-core measured, against v0.6.5, 1.2 percent fewer bytes allocated over a twentieth of the shared corpus's XML files (467). core's `AppendJSON` and `JSONWriter`, which the command writes with, write the keys in the order of the schema as before; `encoding/json` on a document now gives the same keys and values in another order. `TestOutputDigests` now digests the JSON that `AppendJSON` writes, with HTML characters escaped and a newline at the end, the bytes `json.Encoder` gave before: digest files written before stay valid. v0.6.6 also adds the stored kind `master`, which this library does not give. Over the shared corpus's XML files (9,335 development, 3,084 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **A reference to an entity declared only in a declaration not read is no longer said to be to an entity the file does not declare.** A document type declaration with an internal subset out of place (inside or after the root element, or after another) is passed over, not read, as before, and a reference to an entity it declares is kept as written and counted in `xml.entity_undeclared` (or, in a file with an external DTD subset, read as the HTML 4 character of that name and counted in `xml.entities_assumed`), as before. Their messages said "references to entities the file does not declare", which was false: the file declares them, in the declaration not read. When the file has declarations not read, the messages now say that the declarations read do not declare the entities and that those not read may, naming them: "1 reference to entities the declarations read do not declare kept in the text as written; declarations not read may declare them (1 document type declaration with an internal subset passed over)". The same holds for the declaration read in the prolog, where the same false wording arose: references to parameter entities in its internal subset are not expanded ("2 parameter entity references in the internal subset not expanded"), and its text past the token limit is not read ("the document type declaration's text past the token limit"). When every declaration was read, the messages are unchanged. No text changes: nothing is expanded or fetched that was not before.
- **`input.repaired` says a document type declaration with an internal subset out of place was passed over**, in go-fast-core's words (`xmlscan.InternalSubsetMessage`): "1 document type declaration with an internal subset passed over: nothing it declares is read, so a reference to an entity it declares is kept as written and counted as one to an entity not declared". Such a declaration was counted among the places read leniently; it is now said once, in that clause, and no longer counted there too. One out of place without an internal subset is still a place read leniently. `TestUnreadSubsetWording`, `TestUnreadSubsetWordingAssumed`, `TestUnreadSubsetWordingCut`.
- Over the 12,419 XML files of the corpus (9,335 development, 3,084 held out), JSON output and exit status are byte for byte the same as before: no file has a document type declaration with an internal subset out of place, and none with a reference to an entity not declared has parameter entity references in its internal subset or a declaration cut at the token limit.

## v0.17.0 (2026-12-10)

- go-fast-core goes from v0.5.0, v0.16.0's, to v0.6.4, in the steps below (v0.6.1 with the entry on what breaks a rule of XML); the command's go-fast-html from v0.15.0 to v0.16.0.
- Pins go-fast-core v0.6.4 (from v0.6.3). What it changes here:
  - **A quoted literal of a document type declaration that holds a `<` is read to its closing quote**, as the grammar of XML reads it: `<!DOCTYPE doc SYSTEM "a<b>.dtd">`, or a public identifier followed by a system identifier with a `<`. With v0.6.3 the scanner took the `<` for the sign of a quote left open and ended the declaration there (or at a `>` after it): the system identifier was lost from the metadata (`doctype_system`), the declaration's internal subset was not read (an entity it declares kept as written, `xml.entity_undeclared`), the rest of the declaration was read as text into the first paragraph, and `input.repaired` counted places read leniently. A quote truly left open (`<!DOCTYPE note SYSTEM "note.dtd>`) is still repaired as before (`TestUnclosedQuote`). A public identifier holding `<` or `>`, which XML does not allow, is now said in `input.repaired` as "1 document type declaration not written as one must be". `TestDoctypeLiteralWithLessThan`.
  - core's other change in v0.6.4, a document type declaration out of place passed over without `Markup` where the scan stopped before, does not touch this library, which reads with `Markup` throughout: a declaration inside or after the root element, or a second one, is passed over and counted as a place read leniently, as before (`TestMalformedXMLIsSaid`).
  - Over the 12,419 XML files of the corpus (9,335 development, 3,084 held out), JSON output and exit status are byte for byte the same as with v0.6.3: no file has such a literal.
- The command pins go-fast-html v0.16.0 (from v0.15.0), with which it reads the HTML a feed or other document embeds; the library does not use it. v0.16.0 removes the deprecated constants `WarnNestingFlattened` and `WarnMetadataTruncated`, which the command never named. What changes in the command's output is go-fast-html's: over the corpus (JSON), 4 development files change, all feeds (`feeds-danluu.xml`, `feeds-daringfireball.xml`, `feeds-mit-news.xml`, `feeds-webkit.xml`), each in one embedded HTML document whose one script is only loaded from an address: it is no longer counted in `input.active_content` ("1 script (read as text into the stored part)"), since none of its code is read, and is still counted in `input.external_reference`; nothing else changes. 2 of the 3,084 held-out files change (counted only, not looked at).
- Pins go-fast-core v0.6.3 (from v0.6.2). What it changes here:
  - **A tag, processing instruction or character reference larger than `MaxTagBytes` (16 MiB) is cut there, and the document is read on after it** (core's `xmlscan.Stats.TagsCut`, `PIsCut` and `RefsCut`), said in the scanner's `limit.exceeded` ("1 tag longer than the token limit cut", "1 processing instruction cut to the token limit", "1 reference longer than the token limit kept as written"). A start tag keeps its name and its attributes as far as the bound holds them, a value that does not fit cut (and held to `MaxValueBytes`), and the rest of the tag is not read; an end tag with a longer name still closes its element; a character reference written with more digits than the bound is kept as written, as text. With v0.6.2 reading stopped at such a construct (`limit.exceeded`, "a tag or processing instruction is larger than 16777216 bytes; reading stopped there with about ... bytes of input left unread") and all that followed it was lost: an SVG image whose `href` holds a `data:` address of 20 MiB lost the text after it. Before any element it was `ErrLimitExceeded`, and no document; `Extract` now returns `ErrLimitExceeded` only for input larger than `Limits.MaxInputBytes`. The code that worded the stop (`tooLarge`, and its two branches on `xmlscan.ErrTokenTooLarge`) is removed: the scanner no longer returns that error. The README's table of bounds and the comment of `MaxTagBytes` say so. `TestTagTooLarge`, `TestFirstTagTooLarge` and `TestLongCharacterReference` expected the stop and now hold the new reading: the text after the construct, and the scanner's message. `TestSVGLongDataHref`: an SVG whose `xlink:href` is a `data:` address of 20 MiB, made as it is read, keeps the text after it and says the cut, its heap at most `limittest.Ceiling(MaxTagBytes)` (about 31 to 39 MiB measured).
  - Over the 12,419 XML files of the corpus (9,335 development, 3,084 held out), JSON output and exit status are byte for byte the same as with v0.6.2: no file has a construct larger than `MaxTagBytes`.
- Pins go-fast-core v0.6.2 (from v0.6.1, whose `xmlscan.Stats.Malformed` the entries below use). What it changes here:
  - **A document type declaration larger than `MaxTagBytes` (16 MiB) is cut there, and the document is read on after it** (core's `xmlscan.Stats.DoctypesCut`), said in the scanner's `limit.exceeded` ("1 document type declaration cut to the token limit"). What it declares past the bound is not read: an entity declared there is kept as written where it is referred to (`xml.entity_undeclared`). With v0.6.1 the rest of a declaration cut inside a comment or a literal of its internal subset was read as text, a paragraph of it, with `input.repaired` counting what that text held, and one with nothing open at the bound was `ErrLimitExceeded`, no element read. The README's table of bounds and the limit's message ("a tag or processing instruction is larger than ...", which named the declaration too) say so. `TestDoctypeCutAtTheTagLimit`.
  - **An end tag's name is counted as its start tag's is**: an element whose name breaks a rule of names (`<a$b>y</a$b>`, `<x:a:b>`) is 2 places in `input.repaired`, one for each tag, where it was 1.
  - **What the end of the input cuts short is not counted as breaking a rule of XML**: a file ending in a comment cut after a `-` (`<!-- a -`) no longer counts "1 comment holding "--"" beside the places read leniently. `TestMalformedXMLIsSaid` (both).
  - UTF-8 input under 64 KiB is read from memory (`xmlscan.NewBytes`), which now applies `MaxTokenBytes`; such input is smaller than `MaxTagBytes`, in view whole as before, so nothing changes there.
  - Over the 12,419 XML files of the corpus (9,335 development, 8,605 of them under 64 KiB; 3,084 held out, 2,827 under 64 KiB), JSON output is byte for byte the same as with v0.6.1. So no file has a document type declaration larger than `MaxTagBytes`, an end tag whose name breaks a rule of names, or a comment the end of the input cuts short.
- **What breaks a rule of XML that was not reported is reported** (with go-fast-core v0.6.1's `xmlscan.Stats.Malformed`). The document's `input.repaired` (severity `warning`) said how many places were read leniently; it now also says, in core's words, what the scanner reads past with no repair, kept as written: U+FFFE and U+FFFF, an attribute with no white space before it, a name holding a character names may not hold, a comment holding `--`, an end tag holding more than its name, an XML declaration not at the start, a document type declaration not written `<!DOCTYPE` (`1 place where the markup is not well formed read leniently (...); 2 places break the rules of XML, read as written: 1 attribute with no white space before it, 1 comment holding "--"`). What the places read leniently count already (a stray `&`, a character reference cut short, text or an element after the root element, a late document type declaration) and a reference to an entity not declared (`xml.entity_undeclared`) are not counted twice. With it, what core counts besides: an attribute given twice in one tag (by name, or by local name and namespace), `]]>` in text, a control character other than tab, line feed and carriage return, a name with a colon out of place, a namespace declared or used against the rules of Namespaces in XML, an XML declaration or a document type declaration not written as one must be. An XML declaration naming an encoding the input is not in (another than UTF-8 after the byte order mark of UTF-8, another than UTF-16 in UTF-16, UTF-16 in input that reads as ASCII), which core's scanner does not see because the input is decoded before it, is counted from what the encoding was read as (`xmlenc.Result.Contradicted`); an encoding given with `Extractor.Charset` is not looked at. `TestMalformedXMLIsSaid`, `TestContradicted`.
- The README's status line names the release and the go-fast-core it pins; at v0.16.0 it still named v0.14.0 on v0.4.5.

## v0.16.0 (2026-12-08)

- **The module moved to `github.com/go-fast-docs/go-fast-xml`**, with the repository, which is now in the go-fast-docs organisation. Import it by its new path. Earlier versions stay available under the old path, `github.com/AOShei/go-fast-xml`, from the Go module proxy.
- Pins go-fast-core v0.5.0, the same move for core: its types now come from `github.com/go-fast-docs/go-fast-core`, which is why the minor version goes up. The documents the library returns are unchanged.
- The command gofastxml reads what it hands to go-fast-html with v0.15.0 of it (from v0.11.1), at its new path; what changed between them is in go-fast-html's changelog.

## v0.15.0 (2026-12-07)

- **The element path is in `Loc.Element`, not in `Attrs["element"]`** (go-fast-core v0.4.10's new field; JSON `loc.element` for `attrs.element`). It is part of where a block came from: with `Offset` and `Length`, it says what the bytes are. Every block of the generic reader had a map of its own for it, and the map cost more than the block: a 16 MiB file of 33-byte paragraphs (419,431 blocks) peaks at 232 MiB, from 356 MiB, and allocates 345 MiB, from 465 MiB. A block made generically now has no `Attrs` at all; an attribute note keeps `Attrs["attribute"]` and has its element's path in `Loc.Element`. `AttrElement` is removed: a program that read `Attrs[AttrElement]` reads `Loc.Element`, and the compiler finds every such place. Nothing else in the output changes: over the XML of the shared corpus (9,335 dev and 3,084 held-out files, held-out run and counted only), against v0.14.1 with `attrs.element` moved to `loc.element`, JSON, JSON with spans and Markdown are the same for every file, with the same exit status and messages.
- Pins go-fast-core v0.4.10.

## v0.14.1 (2026-12-07)

- **The decode budget pays for the blocks an entity's replacement makes, not only for its bytes.** A replacement is read as markup, so an entity of short elements referred to over and over (ten references to ten references to 2 MiB of `<p>lorem ipsum dolor sit amet</p>`) made a block of every 33 bytes it expanded to: the decode limit held the bytes expanded, but each block cost about a kilobyte, charged only to the text budget (256 MiB by default), so a file of 2 MiB read under `MaxDecodedBytes` of 16 MiB held 472 MiB. Every block made while a replacement is read now takes `BlockCost` from the decode budget besides the replacement's bytes, and before each expansion the reader checks that the budget, after what was expanded, made and handed to embedded documents, has room for its bytes; past that the reference, and every expanding one after it, is kept as written with the same `limit.exceeded` as the scanner's bound ("entity references kept as written"). Expansions also stop once embedded documents handed on have spent the budget (they went on before, to the budget the reading began with). Peak heap under `MaxDecodedBytes` of 4 and 16 MiB: entities of paragraphs 79.0 and 471.6 MiB before, 66.1 and 115.4 MiB now; the same nested 600 deep (past `MaxDepth`) 147.0 and 628.7 MiB before, 63.2 and 106.2 MiB now. `TestAmplification`; `TestEntityBlocksTakeDecodeBudget`.
- **A block costs the generic reader less while it waits.** A paragraph waiting for an undecided ancestor is given its `Attrs` (its element path) when it is written out, so one the ancestor takes into its own block costs no map (336 bytes a block); an element that takes in its children's blocks lets go of the room they had, where the part kept room for every block taken in (555,066 blocks' room, 123 MiB, for a document of one block); and a part that fills again before reading has moved in the input (its blocks come from one entity reference's replacement) grows by a quarter, not by what the reference's position would say. Output the same: the JSON of all 9,335 dev files of the corpus, read with profiles and generically (18,670 digests, `TestOutputDigests`), is identical. Instructions within noise for the 24 kinds read with profiles (−0.03% to +0.28%); generic reading +0.2% on the synthetic 10 MiB document, +0.1% (median of six runs, run-to-run spread 1%) over all dev files. `TestReleaseAfterTakingIn`, `TestGrowToInPlace`.
- Pins go-fast-core v0.4.9, for `limittest` (tests only). `TestBillionLaughs` no longer reads `runtime.MemStats` it never compared; its memory is a `TestAmplification` case.

## v0.14.0 (2026-12-05)

- **The attributes of an NITF `media-reference` carry the profile's prefix** (`nitf.`, also for NITF inside a NewsML-G2 item, whose NITF rules are `nitf`'s): the image block's `Attrs` keys `mime-type`, `height`, `width`, `units`, `name`, `data-location`, `coding`, `time`, `time-unit-of-measure`, `outcue`, `source-credit`, `copyright` are now `nitf.mime_type`, `nitf.height`, `nitf.width`, `nitf.units`, `nitf.name`, `nitf.data_location`, `nitf.coding`, `nitf.time`, `nitf.time_unit_of_measure`, `nitf.outcue`, `nitf.source_credit`, `nitf.copyright`, so that no key of a profile can collide with core's (`name`) or another profile's. **Changes output** (JSON) of NITF images with those attributes: on the dev set, 2 image blocks of 2 `xml-nitf` files; none in `xml-newsml`. `TestNitfMediaReferenceKeys`; `TestProfileKeysPrefixed` checks every built-in profile's keys.
- The command's help for `-charset` says that a label naming no encoding decoded here is ignored, with `xml.charset_unsupported`, as the command does (it said "an error"). `TestCharsetFlagHelp`.
- Documentation brought in line with the code: the severities of `xml.unmapped_attributes` and `xml.skipped_elements` (warning), `Attrs["children"]` numbered from 1, `-loc-markers` in the command's synopsis, and the notes of `dita`, `tei`, `clml`, `s1000d`, `ubl` and `xliff` (re-measured counts).
- Benchmark: go-fast-xml measured again (v0.13.1 on go-fast-core v0.4.6, 2026-12-05): its text now has a paragraph's `Marker` (core v0.4.3), so Service Public's box labels count; everything it gives as text keeps 99.4% of the elements' words (was 99.2%). `bench/README.md` and `bench/comparison.md` no longer say the renderers leave the marker out.

## v0.13.1 (2026-12-04)

- Pins go-fast-core v0.4.5: non-ASCII text is cleaned in whole stretches (French text about a fifth faster to clean, CJK text twice as fast); output unchanged (Markdown and text the same as v0.13.0 over 250 dev files).

## v0.13.0 (2026-12-04)

- **A formula's number is in the Markdown and text** (go-fast-core v0.4.4): the number a scholarly article gives an equation (JATS `<label>`, kept as the formula's marker) follows the formula in text and the display in Markdown. **Changes Markdown and text output** of numbered formulas; JSON unchanged. Over the shared corpus (dev and held-out, held-out run and counted only): JSON the same for all 12,419 files; Markdown changes in 5 dev files, their 91 numbered equations. Pins go-fast-core v0.4.4.

## v0.12.0 (2026-12-04)

- **The labels a profile keeps as a block's marker are in the Markdown and text** (go-fast-core v0.4.3, which renders a paragraph's marker as `Block.Marker` documents): subsection numbers of legislation (`(1)`, `(a)`), patent paragraph numbers (`[0001]`), abstract section labels (`RESULTS`), speakers in plays (`HAMLET`), figure labels (`Figure 1.`), Service Public's boxes (`À savoir`, `Attention`). They were in the JSON, and missing from the rendered text. **Changes Markdown and text output**; JSON unchanged. Over the shared corpus (dev and held-out, held-out run and counted only): JSON the same for all 12,419 files; Markdown changes in 3,273, in these labels only. Pins go-fast-core v0.4.3.

## v0.11.0 (2026-12-04)

- **`Attrs["children"]` numbers the documents from 1**, as go-fast-core's `AttrChild` numbers a child, where it gave their indexes from 0: `"1,2"` is the first two of `Document.Children`. **Changes output**: every value is one more than before. Over the shared corpus's XML files (dev and held-out, held-out run and counted only): 133 dev and 57 held-out files change, in these values only.

## v0.10.1 (2026-12-04)

- **Places in the Markdown and text output** (`-loc-markers`, go-fast-core v0.4.2; the source-traceability audit's fix 4): a line before each block that has a place, its part and its location as the JSON gives it (`<!-- loc body 1 offset=1234 length=310 -->` in Markdown, `[loc ...]` in text), so that a chunk of the rendered text keeps its citation. Off by default. Pins go-fast-core v0.4.2; output otherwise unchanged.

## v0.10.0 (2026-12-03)

- **Every embedded document says where it stands in `Source.Origin`** (go-fast-core v0.4; the source-traceability audit's fix 9): the part it stands in, its element's bytes in the file (`Loc.Offset`/`Length`) and the anchor it is under (`Loc.Anchor`, a feed item's guid). The `xml.parent_*` keys of its `Metadata.Extra` stay, with the element's path. Pins go-fast-core v0.4.1.
- **The command writes embedded documents as documents of their own with `-children=separate`**, each after its file with its `source.origin`; in text and Markdown its first line names it and its parent. `TestChildrenSeparate`; `TestDocument*` check the origin matches the parent keys.
- Over the shared corpus's XML files (dev and held-out, held-out run and counted only): output the same but for the origins; every embedded document (8,583) has one.

## v0.9.1 (2026-12-03)

- **A base64 attachment is handed to the child extractor as bytes it may keep** (go-fast-core v0.3.1's `OwnedBytes`): it is decoded into a buffer of its own, so go-fast-pdf reads an invoice's PDF (UBL, Cross Industry Invoice, XLIFF) in place, without a second copy. The HTML and XHTML a profile hands over are not: go-fast-html copies its input in any case. Output unchanged. `TestOwnedAttachment` checks it.
- **A document a profile reads is given less room for blocks to begin with.** The first room was one block per 128 bytes of input (at most 4,096), sized for generic reading; profiles make far fewer blocks of the same input (one per 265 bytes for the corpus's middle file), and 43% of the room given was never used. When a profile is chosen the room is now one block per 256 bytes; a part that fills it grows as before. Over the corpus's XML read with profiles, the documents keep 6.9% less memory (1,478 to 1,376 MiB, all 9,335 dev files held at once; 5.4% over the 3,084 held-out files, run and counted only); bytes allocated 0.2% fewer, time and instructions within noise. Output identical on all 12,419 files, as JSON and as Markdown.

- **The command pins go-fast-html v0.11.1**, which hands its embedded files over the same way.

## v0.9.0 (2026-12-03)

- **A code block's language is `Block.Language` (go-fast-core v0.3.0, schema 0.4; go-fast-html v0.11.0 for the command)**, `"language"` on the block in JSON, where it was `Attrs["language"]`. A profile names it as before, with a code rule's `"language"` or with `"attrs": {"language": ...}` on the code rule itself (DocBook, DITA, JATS read it from the file); a profile that gives the key `language` to any other rule, or in `"mark"`, is refused, as the attribute is no longer core's form (PROFILE_FORMAT.md). The text budget counts the language (no longer the 8 bytes of the key `language`).

## v0.8.0 (2026-12-02)

- **Requires Go 1.26** (was 1.25), the oldest Go release still supported, as every module of the series now does (go-fast-core's README, Series conventions: the minimum follows Go's supported releases). CI tests Go 1.26 and the latest stable release.
- **A part's blocks grow in fewer, larger steps.** A part that fills
  the room it was given (one block per 128 bytes of input, at most
  4,096) grew as Go's `append` grows a large array, by about a quarter
  each time, so that the arrays a part of many blocks was given added up
  to about five times the last one. It now grows to what the input read
  so far says it will hold (its blocks for the bytes read, over the
  whole input), an eighth more, at least a quarter more than it holds
  and at most twice. The output is the same, byte for byte, over the
  XML sets of the shared corpus, the fixtures and the 10 MiB benchmark
  document (12,460 files, the held-out ones run and counted only), with
  profiles and generically, as JSON with spans and without, Markdown and
  text, and under two text budgets. Measured with the in-process
  instruction counter, one worker, against the code before (best of 3
  rounds, 5 for the benchmark document), bytes allocated: the dev files
  with profiles 6.4 % fewer (all 12,419 corpus files 7.9 %), read
  generically 19.5 % (22.7 %), the 10 MiB benchmark document 31.8 % with
  its profile and generically; instructions within 0.1 % with profiles,
  1.6 % (0.8 %) fewer generically, 3.1 % and 5.2 % fewer on the
  benchmark document. The room left unused in the documents' parts
  (what a document keeps besides its blocks): 4.2 % less generically
  over the corpus, 1.5 % more with profiles (697 to 708 MB over the
  12,419 files), since a large part may now be given up to twice its
  blocks where Go's growth gave it about a quarter more; the most for
  one file is 86,668 blocks of room (15 MB) more, for a file of 165,205
  blocks. Documents that fit in the first room given are unchanged.
- **Pins go-fast-core v0.2.4; the command writes JSON with
  `Document.AppendJSON`** (core's README, JSON) in place of a
  `json.Encoder`, with the same options (no HTML escaping; indented by
  two spaces for one input, one line per document for several) and the
  same newline after each document. The JSON is appended to one buffer,
  reused from one document to the next and let go after a document that
  leaves it larger than 64 MiB: between documents the command keeps at
  most that much, as much as the largest JSON written so far below that
  (the largest JSON of the files below is 93.5 MiB, indented). The
  output is the same byte for byte: over the XML sets of the shared
  corpus and the fixtures (12,458 files, held-out files run and counted
  only), as JSON with one input and with several, each with spans and
  without, and as Markdown with one input and with several, standard
  output, standard error and the exit status are those of the command
  before. Measured with the processor's instruction counter over the
  whole process (every thread), the command over the 12,458 files as
  JSON with `GOMAXPROCS=1`, the code before, the code before with only
  core v0.2.4, and this change in turns, best of 5: 182.63 to 121.20
  billion instructions (-33.6%); core v0.2.4 alone +0.5%, within the
  2.5% by which the runs of one build differ. Peak resident memory,
  least of 5 runs: 466.2 to 363.7 MiB, where the runs of one build
  differ by up to 84 MiB.

## v0.7.0 (2026-12-02)

- **Pins go-fast-core v0.2.3.** The command uses core's
  `Document.Remarks` (the line on standard error naming a document's
  warnings of severity error) and `PointToGofast` (the message of an
  embedded file it does not read names `gofast`) in place of its own
  copies; what it writes is the same.
- **The command's message for an embedded file it does not read names
  `gofast`**: such a file is listed with `child.unsupported`, and the
  message now ends "the command gofast of github.com/AOShei/go-fast reads
  embedded files of every go-fast format", as in every go-fast command.
- **The command pins go-fast-html v0.9.0** (was v0.4.4). What changes in
  the HTML children it reads (escaped HTML in feeds, Atom and NewsML
  XHTML content) is in go-fast-html's changelog.
- **The command reads XHTML children as XHTML** (X1; go-fast-html's
  format `xhtml`, new in v0.9.0): a self-closing tag such as `<script/>`
  or `<title/>` closes its element, where read as HTML it swallowed the
  rest of the content.
- **The command says where files of other formats are read.** A child of
  any other type is still listed only (`child.unsupported`); the
  command's documentation and the README now name the umbrella command
  `gofast` of go-fast, which reads documents with files of other formats
  in them. Library commands hand embedded files only to the extractors
  they already import, one way (go-fast-core's README, Dependencies).
- **Pins go-fast-core v0.2.2** (was v0.2.1). Its `xmlscan`, with which
  every document is read, now matches an end tag to its start tag byte
  for byte and takes a prefix that is not declared (an element's, or an
  attribute's that is read) as an error, as Namespaces in XML requires.
  Over the XML sets of the shared corpus and the fixtures (12,458 files,
  the held-out ones run and counted only), as JSON with spans, the
  output is byte for byte the same.
- **Pins go-fast-core v0.2.1** (was v0.2.0), for its stored kind
  `element_data` (below). Its other changes (`numbering`,
  `oleobject`, `cfb`) concern formats this library does not read.
- **A feed's `generator` is `Metadata.Application`** (Andrew,
  2026-12-01), as TEI's `appInfo/application` is: the program that made
  the file is metadata (core v0.2.0). It was `Extra["feed.generator"]`;
  Atom's `uri` and `version` stay `Extra` `feed.generator_uri` and
  `feed.generator_version`.
- **A link's title is an attribute note; what an inline element carries
  for programs is `element_data`** (Andrew, 2026-12-01; core v0.2.1's
  stored kind), no longer a record in the stored part under
  `custom_property`, which core keeps for properties an author or a
  program defines.
  - Text a reader is shown, a link's title or tooltip (Service-Public's
    `commentaireLien`, CDA's `linkHtml@title`, now given by the rules'
    `title`), is a `note` of type `attribute` after the block the link
    stands in, `Attrs["attribute"]` naming the attribute, with the
    link's address as a link span over its text (with `Options.Spans`):
    the shape go-fast-html and go-fast-odf give an image map's areas.
    Markdown and text show it.
  - Values for programs (the attributes a rule keeps: a link's type,
    audience or language, an identifier, a code, a normalised date), the
    literal labels of a rule (TEI's `sic` and `corr`, `p/pb`, DocBook's
    `db.element=xref`), and the address of a link with no text of its
    own (DocBook's `xref`, JATS's `inline-graphic`: a reader sees the
    text a processor writes, or the picture, not the address) are each a
    `note` with `Attrs["stored"]` `element_data` and `Attrs["name"]` the
    attribute or label. They stay at their place, after the block their
    element stands in, as markup comments stay where they stand: the
    element is in that block, at the note's `Loc`, and the renderers
    leave stored data out wherever it is.
  - Over the corpus with spans, JSON against main before #52 (cdbc420,
    v0.2.0 pinned): 3,114 of 9,300 dev,
    1,037 of 3,077 held-out and 5 of 34 test files change. A script
    checked each `custom_property` record main gave (67,832 dev, 51,702
    held-out, 12 test): every value is in the new notes (the address of
    a link with text is its block's link span, as before). The bodies
    gain 29,655 title notes in dev and 9,207 held-out (mostly
    Service-Public's `commentaireLien`), and 102,452 `element_data`
    notes in dev and 125,602 held-out. Markdown changes in 2,212 dev
    files and 735 held-out, by the title notes only: 67,887 and 20,981
    more lines; `element_data` is left out of it. 27 dev feeds and 11
    held-out ones give `Metadata.Application`.
- **Faster reading of names and rules** (P-10). The scanner's names are
  interned through a small cache of the names met last, one slot for
  each length and first byte, before the map; and a profile's rule for
  an element whose name alone decides it (a rule of one step with no
  test, not anchored, first in the lookup's order) is found by the name,
  without building the key of the element's path. The output is the same,
  byte for byte, for every corpus file. Instructions, in-process counter,
  best of 10 rounds against the code before: a dev sample across the
  profiles (12 files of each set) 7.1 % fewer, the same files read
  generically 5.1 %, 200 Service-Public files 4.9 %, 40 JATS files
  10.5 %, the 10 MiB generic benchmark 3.9 %; bytes allocated up to
  3.4 % fewer.

- **`text.unmapped_glyphs` is one warning for the part** (core v0.2.0: a
  shared code once per part, naming every kind): byte sequences not
  valid in the encoding and character references to no character are
  named in one message, where each had a warning.
- **Severities as core v0.2.0 states them:** `part.no_text` is info
  (nothing is missing from the output; it was warning, as in go-fast-html
  and go-fast-odf, which change too); `xml.unmapped_attributes` and
  `xml.skipped_elements` are warning, where they were info: the values
  of unread attributes, and skipped elements, are left out of the
  output, and content left out is never info.
- **The cuts of the XML scanner's bounds are one `limit.exceeded`
  worded by core's `xmlscan.Stats.CutMessage`** ("bounds of the XML
  scanner reached: 99488 elements nested too deep read as part of their
  ancestor"), as in every go-fast library that reads XML; this library
  gave each its own message. Element names the scanner keeps in part for
  their end tags (`NamesCut`) were not reported, and now are. A value
  cut at this library's own `MaxValueBytes` keeps its own message.
- **An unknown `Extractor.Charset` label is ignored with a warning**, as
  go-fast-html ignores its own: `xml.charset_unsupported` (warning) names
  it, and the input is read as its byte order mark, declaration or bytes
  say. It was `ErrUnsupported` before anything was read, and the
  command's `-charset` refused it at the start; the command now reads on,
  as `gofasthtml` does.
- **`input.external_reference` is one warning for the document** (core
  v0.2.0's rule, as go-fast-html gives it), counting every reference and
  naming each kind: "3 references to files or addresses outside the
  document (an xml-stylesheet instruction, external entity references);
  nothing was fetched". It was one warning per kind. The numbers do not
  change.
- **The text and decode budgets are worded by core's `TextLimitMessage`
  and `DecodeLimitMessage`**, as in every go-fast library: "the limit on
  text (Limits.MaxTextBytes) was reached; reading stopped with about N
  bytes of input left unread", where this library wrote "the text budget
  (Limits.MaxTextBytes) was spent; ..."; the same for the decode budget
  and the embedded documents it leaves in the body.
- Over the corpus with spans, JSON against main (9,300 dev, 3,077
  held-out, 34 test files): every file says schema 0.3. The content is
  the same in every file but one held-out TEI file, whose `appInfo` gives
  `Metadata.Application` and three `Extra` keys where it gave a stored
  `generator` block and three attribute notes. Warnings: 2,677 files'
  `xml.unmapped_attributes` is warning (was info), 15 files'
  `part.no_text` info (was warning), and 3 files' external references
  are one warning where they were two. No corpus file reaches a scanner
  bound, a budget, an unknown charset or both kinds of unmapped glyphs.
- **Pins go-fast-core v0.2.0** (schema 0.3). What it changes here:
  - The stored kind `generator` is gone: the program that made a file is
    metadata only. The TEI profile stored `encodingDesc/appInfo` as
    `generator`; each `appInfo/application` now fills
    `Metadata.Application` (the first; the others in
    `Extra["application"]`), through a new metadata field `application`
    a profile may name, and its `ident`, `version` and date attributes
    (TEI's att.datable), which were attribute notes in the body, `Extra`
    `tei.application_ident`, `tei.application_version` and
    `tei.application_when`, `_not_before`, `_not_after`, `_from`, `_to`.
  - `ExtractChild`'s depth limit raises `limit.exceeded` on the child's
    stub, not `child.not_extracted`: a stub with no parts and that
    warning is now taken for a child not extracted, and its content
    stays in the body as before.
  - `blocktext.Cut` and `CutPoint` are removed; this library no longer
    called them.
- **`MaxBlockBytes` is removed**: no block is cut by size (below), and
  the bound it named on cells, values and labels is `MaxCellBytes`. It
  was kept deprecated at first; v0.7.0 is a minor release that may
  break, and Andrew approved removing deprecated exports. Code that named
  it names `MaxCellBytes`.
- **Generic reading holds each waiting block once.** The blocks waiting
  for an element not yet known to be a block (every block of a document
  whose root never has text of its own) were queued, then copied into
  the part or into the element's block. They now wait in the part
  itself, their flags beside them and the white space after each with
  it, and an element that turns out to be a block takes them back. The
  output is the same, byte for byte, for every corpus file. Measured with
  the in-process instruction counter, against the code before (best of 8
  rounds): the 10 MiB generic benchmark 5.2 % fewer instructions and
  40 % fewer bytes allocated (without attribute notes 3.5 % and 52 %);
  200,000 paragraphs one per line 13.4 % and 52 %; the cases of blocks
  waiting for an element 3.6 % fewer instructions and 15 % fewer bytes,
  of notes waiting for a block within 0.5 % and 5 to 7 % fewer bytes.
  Bytes are now 3 to 6 % above v0.6.3's in generic reading, where they
  were 77 to 123 % above.
- **White space waiting in generic reading takes only its text from the
  budget.** The white space between the children of an element not yet
  known to be a block was charged `BlockCost` (128 bytes) as if it were a
  block, though it never is one: under the text budget, a document whose
  root holds its elements on lines of their own stopped at about half
  the budget (2,000,000 paragraphs, one per line: 994,190 blocks, where
  v0.6.3 gave 1,851,279; now 1,851,279 again). The same document with
  and without white space between its elements now gives the same blocks
  (`TestBudgetWhiteSpace`).
- **`Image.Href`** (core v0.1.33): an image block that stands inside an
  element with a `link` rule (NITF and Akoma Ntoso `a` around an `img`, a
  profile's own) links where that element does, whatever `Options.Spans`
  says, as in every go-fast library (Andrew's decision D5). The address
  is charged to the text budget as a span's is.
- **`input.unread_content` is worded by core's `UnreadContentMessage`**,
  as in every go-fast library: "2 processing instructions (not read as
  text)", where this library wrote "2 processing instructions, not read
  as text"; with a profile, "3 MathML formulas (their text kept as plain
  text)", where it wrote "MathML (3 formulas) is not converted; its text
  is kept as plain text". The numbers do not change.
- Over the corpus with spans, JSON against main: 134 of 9,300 dev, 38 of
  3,077 held-out and 2 of 34 test files change, each only in the wording
  of `input.unread_content` with the same numbers (164 warnings for
  processing instructions, 13 for MathML formulas); no content changes:
  no corpus file has an image inside a link element, and none holds the
  GB18030 pairs or the code pages 437 and 850 core v0.1.34 adds.
- **No block is cut by size** (go-fast is not a text splitter or chunker:
  go-fast-core's README, Series conventions, core PR #64). A paragraph,
  heading, item or comment longer than 1 MiB (`MaxBlockBytes`) was given
  in pieces marked `Continued`, in generic reading and with a profile; it
  is now one block, with its element's or comment's `Loc` and every span
  whole. A block is bounded by the text budget (`Limits.MaxTextBytes`)
  alone: text that would pass what the budget has left is cut there,
  reading stops, and `limit.exceeded` says the budget was spent.
  go-fast-xml no longer calls core's `blocktext.Cut` or `CutPoint`.
- **Past 8,192 notes waiting for a block, later notes are left out**
  (`limit.exceeded`: "N notes (attributes, comments) left out"), where
  the block's text was given as a piece with the notes after it. In
  generic reading, the blocks waiting for an element not yet known to be
  a block are held within the text budget, where past 4 MiB or 8,192
  blocks the element was taken for a container and its text after that
  point made a block of its own: an element is now one block however
  much its children hold.
- **`MaxCellBytes`** (1 MiB) names the bound that cuts a text that is no
  block of its own (a table cell, a value, a label, an embedded
  document's content and fallback text), as `MaxBlockBytes` did; such a
  text crossing it now keeps what fits, where the token that crossed it
  was dropped. `MaxBlockBytes` is removed (above).
- Over the corpus with spans, JSON against the code before this change:
  every file is the same (9,300 dev, 3,077 held-out, 34 test files): none
  has a block over 1 MiB or more than 8,192 notes waiting for one.
  Memory, peak resident size of the command writing JSON, before and
  after: a 64 MiB paragraph 473 and 475 MiB (now one block where it was
  65 pieces); the same in DocBook 443 and 454 MiB; a 64 MiB comment 479
  and 476 MiB; 200,000 attribute notes in one paragraph 485 and 49 MiB
  (8,192 notes kept, where all were written between pieces); 2,000,000
  paragraphs waiting for an element that then has text, read until the
  default text budget is spent, 3,180 and 3,643 MiB (the waiting blocks
  are held until the budget stops reading, where they were written out
  every 4 MiB; the output is the same 1,826,091 blocks). `TestLargeStream`
  (200 MiB of small elements): peak heap 10 MiB before, 8 MiB after.

- **Pins go-fast-core v0.1.34** (was v0.1.31). Of v0.1.32 to v0.1.34,
  `ExternalReferenceMessage`, `UnreadContentMessage` and `Image.Href`
  bear on this library (below). `fieldcode` reads Word fields; rules 8
  and 9 were met in v0.6.3; rule 10 (a picture before its text in one
  frame or shape) is not taken up here; a table's
  header rows could already be all its rows (`HeaderRows` is at most the
  number of rows). v0.1.34's `charset` decodes GB18030 as the Encoding
  Standard does at 20 two-byte pairs, and the DOS code pages 437 and 850
  by their labels (`ibm437`, `cp850`, ...).
- **`input.external_reference` is worded by core's
  `ExternalReferenceMessage`**, as in every go-fast library, still one
  warning for each kind with its count: "1 reference to a file or
  address outside the document (an external DTD subset); nothing was
  fetched", where this library wrote "external DTD subset (1); nothing
  was loaded or fetched"; "2 references ... (external entity
  references)". `DraftProfile`'s warning likewise: "3 references to files
  or addresses outside the document (schema locations not read, each a
  URL, an absolute location, no location or no such file; the draft's
  notes list them); nothing was fetched". The numbers and the warnings
  given do not change.
- Over the corpus with spans, JSON against main: 324 of 9,300 dev files,
  111 of 3,077 held-out files and 6 of 34 test files change, each only
  in the wording of `input.external_reference` with the same numbers
  (the warnings changed: 398 for an external DTD subset, 38 for
  `xml-stylesheet` instructions, 6 for XInclude elements, 2 for external
  entity references; the HTML documents two feeds embed keep theirs,
  which go-fast-html words); every other file is the same.

## v0.6.3 (2026-11-30)

- **A footnote written in a paragraph follows it and does not cut it**
  (go-fast-core's rule 9). A rule with `split` whose block is a footnote
  or note (TEI `note`, DocBook `footnote`, JATS, DITA, NITF and NewsML-G2
  `fn`, CDA `footnote`) ended the paragraph there, and the text after it
  was a new paragraph; it is now a block of its own after the paragraph,
  heading or list item it stands in, as an out-of-line footnote is, notes
  in one block in reading order. 6 dev files change (4 TEI, 2 DocBook):
  every footnote block is the same, the other text is the same and in the
  same order, and 228 paragraph pieces are whole again (523,409 paragraphs
  become 523,181; 222 in one Perseus text, where Cicero's sentences were
  cut by the editors' notes); 2 files change in order only. Held-out:
  240,654 paragraphs become 240,618; every other count is the same.
- **A table in a note is part of the note's text** (rule 8), written as
  lines by go-fast-core's `blocktext.Lines.AddTable`: rows on lines, cells
  separated by tabs, a line break in a cell a space. The note was cut
  around the table. A note in one of its cells follows the note. No dev
  or held-out file has one; `TestRule8TableInNote` holds it.
- Instructions per byte as on v0.6.2 (with profiles and spans off,
  132.35–132.39 and 132.35–132.42), and 351 fewer allocations with
  profiles (21,586,514 become 21,586,163). Core is still v0.1.31.

## v0.6.2 (2026-11-30)

- **What stands in a block but is not its text follows it** (go-fast-core's
  extractor rule 8, and the series' order of a note after the paragraph it
  stands in):
  - **an out-of-line footnote follows the paragraph or heading it stands
    in** (Akoma Ntoso `authorialNote`, Canada's notes, Formex `NOTE`,
    CLML); it came before. One in a label follows the block the label
    marks, and one in an element with no text of its own (Canada's
    `MarginalNote` in a `Heading`) follows what that element would have;
  - **a table cell's text is its own paragraphs**: a footnote, a note, an
    image, a comment or an attribute note in a cell follows the table. A
    footnote's text was joined into the cell; images and comments came
    before the table;
  - **a `note` rule's element in a paragraph or heading** (DITA
    `draft-comment`, DocBook `remark`) is a note after that block, not a
    line of it; **an image in a note** follows the note, which stays one
    block (it was cut around the image).

  162 dev files change, all with profiles (the same with spans off and
  on); generic reading is unchanged, and `Validate` passes on every
  output. In 153 only the order changes: out-of-line notes after their
  block in 90 Canada, 26 Formex and 11 Akoma Ntoso files, images after
  their table in 2 patent and 1 JATS file, comments after their table in
  23 XLIFF files. In the other 9:
  - 65 Akoma Ntoso footnotes leave their cells (2 files) and 1 DocBook
    footnote its cell;
  - 2 DocBook `remark`s and 1 DITA `draft-comment` leave their paragraph,
    and a DocBook `annotation` cut around its image is one note;
  - in one Formex file, empty `NOTE` references in cells no longer write
    a line break into the cell (`explosives\nshall` is `explosives shall`),
    and the images in its cells follow their tables;
  - in 2 XLIFF files, the `href` of an `external-file` in a `bin-unit`'s
    cell, which was lost, is an attribute note after the table.

  Dev counts: footnotes 4,990 become 5,056, attribute notes 250,321
  become 250,323, comment notes 7 become 9; held-out: footnotes +3,
  attribute notes +1; every other count and every warning is the same.
  The blocks are put in order once the reading is over. With profiles,
  132.13–132.21 instructions per byte become 132.34–132.40 with spans off
  (132.82–133.32 and 133.08–133.13 with spans on, within the spread of
  the runs), and allocations 21,579,375 become 21,586,513.
- **go-fast-core v0.1.31** (was v0.1.30): the text given to `blocktext`'s
  `Append` no longer escapes to the heap, as it did from v0.1.29. Six of
  this library's calls convert a string to bytes for `Append` (a list
  item's marker, the tab between cells, an item's `value`, a label that
  becomes a block's text, and block text the generic reader takes back
  into a paragraph); short ones stay on the stack again. The
  output is the same for every dev file (profiles and generic, spans off
  and on), and every held-out count is the same. Allocations over the
  9,335 dev files: with profiles and spans off, 21,599,831 on v0.6.1
  become 21,579,367 (v0.6.0: 21,585,056); with spans on, 21,846,473
  become 21,825,984 (v0.6.0: 21,831,683); read generically, 25,915,609
  become 25,875,885 (v0.6.0: 26,005,234). Instructions per byte with
  profiles, 132.22–132.39 become 132.09–132.18 with spans off and
  132.99–133.13 become 132.87–133.10 with spans on.

## v0.6.1 (2026-11-30)

- **go-fast-core v0.1.30** (was v0.1.27): `blocktext`'s `Append` cleans
  a run of words at once, which is faster beyond ASCII, and in `Keep`
  mode (`xml:space="preserve"`, comments) writes plain text without
  copying it first. The output is the same for every dev file (profiles
  and generic, spans off and on), and every held-out count is the same.
  Over the 9,335 dev files with profiles, 133.20–133.31 instructions per
  byte become 132.19–132.27 with spans off, and 133.99–134.14 become
  132.96–133.13 with spans on; read generically, 117.60–118.30 become
  116.24–116.85, though generic runs have varied more than that between
  rounds. By collection, from −4.0 % (`xml-dila`), −2.2 % (`xml-ted`) and
  −1.8 % (`xml-servicepublic`) to +0.9 % (`xml-clml`); the smallest
  collections vary more than that between runs. Core v0.1.28 is skipped: its
  `Append` took time in the square of a paragraph's length when the
  paragraph held a character cleaning removes, such as `&#128;` (a
  112 KB paragraph took 0.84 s); v0.1.29 reads such a run a word at a
  time, and its time is linear.

## v0.6.0 (2026-11-29)

- **The text of a block is built by go-fast-core's `blocktext`** (core
  v0.1.27), as in go-fast-html, go-fast-odf and go-fast-rtf: the generic
  reader, the profile engine and comments. This library's own builder,
  its splitting of long blocks (`SplitAt`, `SplitWord`) and its span
  arithmetic (`cutSpans`, the start of an open inline element moved back
  at a line break) are gone: the builder keeps the spans open, cuts a long
  block with `Cut` and `CutPoint`, and says where a word will start with
  `Pos`. A reader no longer holds a position that can go wrong, as the
  one fixed in v0.5.4 did.
- **What changes in the output follows the builder's rules.** On the 9,335
  dev files, with profiles and spans on, 1,108 files change; with spans
  off, 15 files with profiles and 3 read generically; no warning changes.
  Every change is one of these (a file may have several; the count is of
  files with at least one block of that kind):
  - a span starts at its first letter, not at a collapsed space before it
    (`a<b> x</b>`), and ends before white space: the same letters in spans
    with other ends (938 files, 932 of them Service-Public);
  - spans that say the same, touching or a space apart, are one span: the
    same letters in fewer spans (368 files, 334 of them Service-Public);
  - **fixed:** a span neither starts nor ends with white space of any kind,
    a no-break space (U+00A0, U+202F) included. The old builder held a
    no-break space back as white space at a span's end, but a span could
    start with one, or with a space (28 files, 27 of them Service-Public);
  - spans that say the same with only a no-break space between them are
    one span (12 files, all Service-Public);
  - the line and paragraph separators (U+2028, U+2029), form feed and line
    tabulation are line ends: a space when white space is collapsed, a line
    feed under `xml:space="preserve"` (3 files). Form feed and line
    tabulation were removed as control characters;
  - a no-break space before a line break is kept, as it is elsewhere (11
    files);
  - **fixed:** an item's `value` (DITA `topicref@href`, `topichead@navtitle`)
    is its text when its children are only other items with white space
    between them, as the profile format says. The white space was taken for
    text of the item's own (2 dev files: 17 list items more; 82 more in the
    held-out set).
- **An open element keeps no more than 1,024 bytes of its name**
  (`xmlscan.MaxNameKept`), as an attribute keeps. From core v0.1.19 the
  scanner gives a Start token the whole name, up to a tag's 16 MiB, and 512
  open elements could have held 8 GiB of names. Names are written at most
  256 bytes long, so no output changes.
- **Fixed: the element name in a link's record** (the stored part's
  `name` attr of an inline rule with `title` or `attrs`) is cut to 256
  bytes and cleaned of control characters, as the element paths are. It
  was written as the scanner gave it, and a name holding a control
  character made the document fail `Validate`. Found by `FuzzProfile`;
  v0.5.4 and earlier have it. No dev file changes.
- Core pin v0.1.27 (was v0.1.18). With it the library executes about
  0.7 % more instructions over the dev corpus with profiles (132.2–132.4
  to 133.2–133.3 per byte with spans off), and about 1 % more with spans
  on (132.7–132.9 to 133.9–134.3). Read generically, 116.8–117.2 to
  116.9–118.6 per byte, within the spread of the runs. Core v0.1.27 is
  v0.1.26 made faster, with the same output.

## v0.5.4 (2026-11-28)

- **Names are checked by go-fast-core's scanner too** (core v0.1.18):
  element names, attribute names and processing instruction targets come
  as valid UTF-8, a byte that is no character being U+FFFD, counted with
  the other such bytes in `text.unmapped_glyphs`. This library's own
  mending and counting of names is removed.
- **A name with such bytes is counted once for each element, attribute
  or processing instruction that has it.** Before, it was counted each
  time this library wrote the name (in a path, a note, a warning).
- Values and names are cut to their bounds with core's
  `charset.CutUTF8`. On valid UTF-8 the cut is where it was.
- **Fixed: the start of an inline element after a line break.** Where a
  profile's line break stands inside an inline element (a link, bold
  text) and follows white space kept as written (`xml:space="preserve"`,
  a code block), the element's span started past its first character,
  and the text of a link's record in the stored part was cut the same
  way. The start could fall inside a character: the record's text then
  began with U+FFFD, and without this fix would not be valid UTF-8 now
  that the text builder no longer mends. Found by `FuzzProfile` in CI.
- The output of every corpus file is unchanged: none has such bytes.
- Core pin v0.1.18 (was v0.1.17). With it the library executes about
  0.4 % more instructions over the dev corpus with profiles (131.5 to
  132.1 per byte).

## v0.5.3 (2026-11-28)

- **Bytes that are not valid UTF-8 are checked once, by go-fast-core's
  scanner** (core v0.1.17), which hands on text and attribute values as
  valid UTF-8 and counts each such byte. This library no longer mends
  metadata, structure and name values a second time; it still mends and
  counts bytes in element and attribute names, which the scanner does
  not check.
- **The `text.unmapped_glyphs` warning for such bytes has the wording
  the go-fast libraries share** and names the encoding: "N byte
  sequences are not valid UTF-8 and are read as U+FFFD"; for a file in
  another encoding, its label ("... not valid shift_jis ..."). It said
  "N byte sequences not valid in the encoding written as U+FFFD".
- **The count of a UTF-8 file takes in everything the scanner reads**:
  comments, processing instructions, the document type declaration and
  attribute values, also where a value does not reach the output. A
  U+FFFD written in a name or identifier is no longer counted as an
  invalid byte.
- The output of every corpus file is unchanged: none has such bytes.
- Core pin v0.1.17 (was v0.1.15). With it the library executes about
  2 % more instructions over the dev corpus (129 to 132 per byte with
  profiles, 114 to 116 generic): the cost of the scanner's check.

## v0.5.2 (2026-11-27)

- **The `text.unmapped_glyphs` warning for character references that
  name no character says "read as"**, the wording the go-fast libraries
  now share: "N character references name no character (&#0;, a
  surrogate or a number past U+10FFFF) and are read as U+FFFD". It said
  "appear as". The count takes in every reference read, also where the
  value does not reach the output.
- **Such a reference in the value of an entity declaration is counted
  when the declaration is read**, whether or not the document uses the
  entity, and in a parameter entity too. v0.5.1 counted it only if the
  document used the entity.
- The output of every corpus file is unchanged.
- Core pin v0.1.15 (was v0.1.14). Nothing in it changes this library.

## v0.5.1 (2026-11-27)

- **A character reference that names no character XML allows** (`&#0;`,
  a surrogate, a number past U+10FFFF) is reported in a
  `text.unmapped_glyphs` warning of its own, beside the one for bytes not
  valid in the encoding, with the wording the go-fast libraries share:
  "N character references name no character (&#0;, a surrogate or a
  number past U+10FFFF) and appear as U+FFFD". Each is U+FFFD in the
  text, as before. v0.5.0 counted them in `input.repaired`; before it a
  reference to a surrogate or past U+10FFFF had no warning.
- **`input.repaired` no longer counts these references or names
  `&#0;`.** Its message is as it was in v0.4.1.
- **The same in the declared value of an entity**: such a reference there
  is U+FFFD (`&#0;` was dropped as a control character) and counted once
  if the document uses the entity.
- The output of every corpus file is as in v0.4.1; against v0.5.0 only
  the `input.repaired` message of 3 files differs.
- Core pin v0.1.14 (was v0.1.13).

## v0.5.0 (2026-11-27)

- **The XML scanner, the character decoders and the HTML character names
  are go-fast-core's** (`xmlscan`, `charset`, `entity`, core v0.1.13),
  shared by the go-fast libraries. This library's copies
  (`internal/xmlscan`, `internal/charset`, `internal/entity`) are
  removed. The output of every corpus file is unchanged.
- **ISO-2022-JP is read.** It was refused as an unsupported encoding.
  Locations are bytes of the file, as for every encoding.
- **More encoding labels are accepted**: `cp874`, `x-cp874`, `cp932`,
  `cp936`, `windows-936`, `cp949`, `cp950`, `windows-950`, `cp10000`,
  `latin9`, `latin-9`, `iso-2022-jp`, `csiso2022jp`. A file declaring one
  was refused.
- **GBK byte 0x80 is the euro sign** (was U+FFFD).
- **A character reference to U+0000 (`&#0;`) is U+FFFD**, counted in
  `input.repaired`. It was dropped as a control character and counted in
  `text.control_characters_removed`. The message of `input.repaired`
  names it.
- Core pin v0.1.13 (was v0.1.6).

## v0.4.1 (2026-11-26)

- **A date and time written with a space in place of the `T`** fills
  `Metadata.Created` and `Modified` wherever a profile reads a date:
  `2022-07-11 18:33`, `2016-04-13 04:52:21+00:00`, with or without
  seconds and offset. Some news agencies write NITF's `date.issue@norm`
  this way. On the corpus this changes 2 NITF files and no other; all 17
  NITF dev files now have `Created`.

## v0.4.0 (2026-11-26)

- **A directory given to `gofastxml` stands for `.xlf`, `.xliff` and `.tmx`
  files too**, the names of XLIFF and TMX translation files. A file named
  on the command line is read whatever its name, as before.
- **Built-in profile `eforms`** for EU eForms procurement notices (UBL
  `ContractNotice`, `ContractAwardNotice`, `PriorInformationNotice` with
  the eForms extensions): the title and each lot as headings, descriptions
  as paragraphs, every other value in tables of names and values. See
  `profiles/eforms.md`.
- **Built-in profile `ted`** for TED notices before eForms (`TED_EXPORT`,
  schema R2.0.8 and R2.0.9): coded data, translated titles and form parts
  as tables; in the 2014 forms the title, lots and awards as headings and
  sections; text notices (`OTH_NOT`) as headings, paragraphs and lists.
  See `profiles/ted.md`.
- **Built-in profile `boamp`** for BOAMP, the French procurement bulletin
  (DILA open data: root `ann` of schema 3.2.5, and `ANNONCE` of the
  2015 to 2021 archives). The embedded eForms notice is read as `eforms`
  reads one; `HTML` and `HTMLSYNTHESE` are handed to the child extractor.
  See `profiles/boamp.md`.
- **Built-in profiles `nitf` and `newsml-g2`** for news agency formats:
  NITF 3.x (root `nitf`, in no namespace or the NITF 2006-10-18
  namespace) and IPTC NewsML-G2 (`newsItem`, `packageItem`,
  `newsMessage`, `knowledgeItem`, `conceptItem`, `planningItem`,
  `catalogItem`, `catalog`). An item's XHTML body is handed to the child
  extractor; NITF inside a NewsML-G2 item is read by the NITF rules. See
  `profiles/nitf.md` and `profiles/newsml-g2.md`.
- **`nitf`, `newsml-g2`: `Metadata.Created` from NITF's
  `date.issue@norm`** when it is an ISO 8601 date and time, basic
  (`20020225T143000-0500`) or extended. The value stays a row of the head
  table as written. The engine now reads the ISO 8601 basic date and
  time wherever a profile fills `created` or `modified`; on the corpus
  this changes 15 NITF files and no other.
- **A directory given to `gofastxml` also stands for `.sdlxliff`,
  `.mxliff` and `.mqxliff` files** (XLIFF 1.2 as Trados, Phrase and memoQ
  write it), read by the `xliff` profile.
- Profile format: a `metadata` rule of field `created` or `modified` is
  applied inside a `pairs` table, where the element stays a row.
- Profile format: `"pairs": "parent"` names a table's values from the
  element its own element stands in (`ProcurementProject/ID`);
  `"pairs_empty": true` writes an element with no content and no
  attributes as a row with an empty value (`PROCEDURE/PT_OPEN`). No
  earlier profile uses either; the output of every earlier corpus file
  is unchanged.

## v0.3.0 (2026-11-26)

- **New built-in profile `dila-juri`** for DILA's case law: roots
  `TEXTE_JURI_JUDI` (CASS, INCA, CAPP), `TEXTE_JURI_ADMIN` (JADE) and
  `TEXTE_JURI_CONSTIT` (CONSTIT). See `profiles/dila-juri.md`.
- **`legifrance` reads KALI and CNIL**: new roots `TEXTEKALI`, `IDCC` and
  `TEXTE_CNIL`, and rules for the KALI-only elements (`CALIPSO`,
  `HISTORIQUE`, extension dates, signatories' parts, `CONDITION_DIFFERE`,
  `CONTEXTE/CONTENEUR`, ...). The output of every LEGI/JORF file is
  unchanged.
- Engine: several value sources of one rule naming the same `child` all
  get its text; an anchor read from a grandchild reaches the blocks after
  the elements between. The output of every earlier corpus file is
  unchanged.
- **Built-in profile `canada-laws`** for Justice Canada's federal acts,
  regulations and annual statutes (`github.com/justicecanada/laws-lois-xml`,
  English and French): roots `Statute`, `Regulation` and `Bill` with the
  `lims` namespace declared or a Justice Canada DOCTYPE. See
  `profiles/canada-laws.md`.
- **A label written as a paragraph of its own takes its own container's
  attributes.** A waiting label that cannot be the marker of the next
  block (a section's number before a numbered subsection) is a paragraph;
  it took the `attrs`, `mark` values and `anchor_parent` of the element
  opened after it (the subsection), and now takes those of the element
  that holds it. Text is unchanged. On the dev corpus this corrects
  attributes in 32 `clml`, 14 `akn` and 1 `jats` files: a section number's
  `anchor_parent`, URIs and dates are now the section's, not those of its
  first subsection.
- **New built-in profiles `cii` and `ubl`** for electronic invoices
  (EN 16931). `cii`: root `CrossIndustryInvoice` in
  `urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100` (Factur-X,
  ZUGFeRD 2, XRechnung). `ubl`: roots `Invoice` and `CreditNote` of UBL 2
  (Peppol BIS Billing 3.0). Header values in `Extra` `inv.*`, every value
  written with the name the file gives it: parties and groups as tables
  of names and values (`SellerTradeParty/Name`; `inv.party`, `inv.group`),
  one lines table with `RowLocs` followed by a table of line id, name and
  value for what a line holds beyond its columns, tables for the VAT breakdown, allowances and
  charges, and totals. ZUGFeRD 1.0 (`CrossIndustryDocument`) is read
  generically. See `profiles/cii.md` and `profiles/ubl.md`.
- **Base64 attachments are handed to the child extractor.** A `document`
  rule with `"encoding": "base64"` decodes the element's text and hands
  the bytes to `Options.ExtractChild` under the file's `filename` and
  `mimeCode`; the base64 is not written in the body. Used by `cii` and
  `ubl`. New constant `MaxAttachmentBytes` (64 MiB of base64).
- Profile keys: `column`, `rest`, `one_row` and `with` (tables built from
  nested elements); on `document` rules `encoding` and `name`. A metadata
  date of eight digits (`YYYYMMDD`) fills `Created`/`Modified`. A table
  holding only the profile's header row makes no block.
- Profile keys `pairs` (a table of names and values: each value of an
  element written with the file's own element path, attributes as `/@`
  rows, `RowLocs` on the value's element) and `rest_table` (what a row
  holds beyond its column cells, as a table of id, name and value).
- **New built-in profiles `tmx`, `xliff` and `xliff2`** for translation
  files. `tmx`: root `tmx` with a `version` attribute; one table per
  body, a row per `tu`, a column per language as written. `xliff`: XLIFF
  1.0 to 1.2; `xliff2`: XLIFF 2.0 to 2.2; a section with a heading and a
  table per `file`, a row per `trans-unit` or per `segment` and
  `ignorable`, with `RowLocs` and the unit's id as anchor. See
  `profiles/tmx.md`, `profiles/xliff.md` and `profiles/xliff2.md`.
- **Fixed: table row locations in files not in UTF-8.** `Table.RowLocs`
  held offsets in the decoded text, not bytes of the file, when the file
  was in UTF-16, windows-1252 or another encoding; blocks' own locations
  were right. In every profile. On the dev corpus only TMX files are
  affected.
- Profile keys: `column_key` (a cell's column chosen by an attribute's
  value, the value being the header cell); `heading` on a `section` (a
  heading from an attribute of the section's element); `table_header` on
  a `section` (the section is also a table); a `cells` entry may read a
  child's or an ancestor's attribute; a row with `cells` and `rest` stays
  open for its content; a row of attributes with none present makes no
  row.
- **New built-in profile `pubmed`** for PubMed / MEDLINE citation sets:
  root `PubmedArticleSet`. A section per record with its PMID as heading
  and anchor, the title, the abstract's labelled parts, an authors table,
  keywords and references as lists, and every identifier, date and code
  in tables of names and values. See `profiles/pubmed.md`.
- Profile keys: `"heading": "anchor"` on a `section` (the child its
  anchor is read from is its heading too); the value source `anchor_of`;
  a row's own attributes are rows of its `rest_table`.

## v0.2.1 (2026-11-25)

- **A directory given to `gofastxml` stands for `.rss` and `.atom` files
  too** (in any case), as the `gofast` command's does since go-fast v0.1.2.
  The walk takes `.xml`, `.dita`, `.ditamap`, `.docbook`, `.tei`, `.rss`
  and `.atom`. A file named on the command line is read whatever its name,
  as before.

## v0.2.0 (2026-11-24)

- **`xml.unmapped_attributes` no longer counts attributes that are in the
  output.** An element a profile has no rule for is read generically, so
  its attributes are notes; they were also counted in this warning, whose
  meaning is "values not in the output". Now it counts only attributes of
  mapped elements that no rule reads. The element is still named in
  `xml.unmapped_elements`. No block or text changes; only this warning's
  message and whether it is raised.
- **`gofastxml` on a directory** also reads files named `.dita`,
  `.ditamap`, `.docbook` and `.tei` (in any case), as the `gofast` command
  does. It read `.xml` only.
- **Web feeds: a thirteenth built-in profile, `feed`**, for RSS 0.91 to
  2.0, RSS 1.0 and Atom 1.0 with their common extensions (Dublin Core,
  `content:`, iTunes, Podcasting 2.0, Media RSS, GeoRSS, Slash,
  syndication). Feeds were read generically. See `profiles/feed.md`.
- **An anchor that comes late reaches the blocks before it.** When a
  profile reads an element's anchor from a child (an RSS item's `guid`)
  and blocks of the element were made before it, those blocks get
  `Attrs["anchor_parent"]` too. In every profile, a user's own included.
  The output of the built-in profiles other than `feed` is unchanged on
  the corpus: none reads an anchor from a child.
- **Embedded documents: comments and empty sections.** A comment inside a
  `document` element is the child's, a note of the parent only when the
  text stays in the body. A section that makes no block writes what it
  read for its first block and anchor as blocks of its own (profiles with
  a `document` rule). The fallback text of HTML with element children
  closes its start tags. RSS `textInput` is mapped.
- **Embedded documents.** A new rule kind, `"as": "document"`, with
  `media_type` and `when`, hands an element's content to
  `Options.ExtractChild` and appends the result to `Document.Children`
  (escaped HTML in a feed was literal markup in a paragraph). The section's
  heading carries `Attrs["children"]`; each child carries
  `xml.parent_offset`, `xml.parent_length`, `xml.parent_anchor` and
  `xml.parent_element`. Without a child extractor the text stays in the
  body with `Attrs["media_type"]`. At most `MaxChildren` (10,000) per
  document. A `match` entry may test `declares`.
- **Dates in RFC 822 form** with a numeric offset or `GMT`, `UT`, `Z` fill
  `Metadata.Created` and `Modified` from a profile's `created` and
  `modified` fields; they stayed as written in `Extra`.
- **`gofastxml` reads HTML and XHTML children with go-fast-html.** The
  module now requires go-fast-core v0.1.6 and go-fast-html v0.4.4 (the
  command's dependency; the library package imports only go-fast-core).

## v0.1.0 (2026-11-24)

First release. Requires go-fast-core v0.1.4. Standard library only.

### Reading

- Streaming XML reader: the document is read as a stream of tokens,
  never as a tree; memory is bounded by fixed bounds, not by the file.
  Namespaces, offsets, comments, processing instructions and the
  document type declaration; lenient reading of damaged markup, counted
  in `input.repaired`.
- Encodings: byte order mark, the XML declaration, UTF-8, UTF-16,
  windows-1252 and the encodings of go-fast-html's `internal/charset`;
  detection when no encoding is declared and the text is not UTF-8
  (`text.encoding_detected`); `Extractor.Charset` and `-charset` give
  the encoding from outside the file. Offsets are bytes of the file in
  every encoding.
- Entities: the internal subset's general entities, expanded within
  bounds on nesting and on the bytes produced; undeclared entities in a
  file with an external DTD subset read as HTML 4's character entities
  (`xml.entities_assumed`), otherwise kept as written
  (`xml.entity_undeclared`). Nothing external is loaded or fetched:
  external DTDs and entities, stylesheets and XInclude are reported with
  `input.external_reference`.
- Generic reading for documents with no profile: text elements as
  inferred paragraphs with their element path, attributes as notes
  (`Extractor.Attributes`, `-attributes=false`), comments as
  `markup_comment` notes, metadata from the root element and the
  document type declaration.

### Profiles

- Profile format 1 (`PROFILE_FORMAT.md`): JSON files that map a
  schema's elements onto headings, paragraphs, lists, tables (rows and
  CALS models), links, notes, images, parts, metadata and the stored
  part, with value sources from attributes, ancestors and children,
  marks for conditional content, `split` and `out_of_line` for blocks
  met inside a paragraph, line breaks, and an inline's `value` written
  in place (including a hex code point). Loading is strict and errors
  name the rule. `LoadProfile`, `BuiltinProfiles`, `BuiltinProfile`,
  `Extractor.Profiles`, `Extractor.Profile`, `-profile`, `-profiles`.
- Twelve built-in profiles: Akoma Ntoso, HL7 CDA, CLML, DITA, DocBook,
  Formex, JATS, Légifrance, patents (USPTO and EPO), S1000D,
  Service-Public.fr and TEI, each with a note in `profiles/`.
- Citing: `Loc.Offset`/`Length` on every block, `Loc.Anchor`,
  `Attrs["anchor_parent"]`, `Attrs["attribute"]` for text from an
  attribute, and `Table.RowLocs` for every row of every table.
- Warnings `xml.unmapped_elements`, `xml.unmapped_attributes`,
  `xml.skipped_elements` (info); core's
  `structure.heading_level_clamped` and `input.unread_content` (MathML).
- `gofastxml -draft-profile schema.xsd` and `DraftProfile`: a draft
  profile from an XML Schema, read with the module's own reader
  (includes and imports on disk only), every rule marked for review.

### Limits and tests

- Core's limits, and fixed bounds on depth, attributes, tag size,
  names, paths, values, block size, entity expansion, waiting blocks,
  table columns, row spans, spans and parts; every cut is
  `limit.exceeded`.
- Command `gofastxml` with core's render flags.
- Tests: an oracle against `encoding/xml` on generated documents; for
  each built-in profile a corpus test and two oracles over its dev
  files (text in file order, text at its offsets); a corpus-wide check
  of row locations; worst cases; output digests; benchmarks; fuzz
  targets for the reader, the scanner, the DTD, the charsets, the
  profile loader and selectors, the rule engine, the XSD reader and the
  drafter.
