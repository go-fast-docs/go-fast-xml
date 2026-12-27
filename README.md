# go-fast-xml

Reads XML of any schema into structured documents. For 26 schemas it knows what the elements mean and gives headings, lists, tables and notes; any other is read by its structure. The library uses the standard library and go-fast-core only.

**Status: v0.23.0 (2026-12-27), on go-fast-core v0.19.0 (schema 0.5).** The module is before v1.0: a minor version may change the Go API. What changed in each release is in [CHANGELOG.md](CHANGELOG.md), and what is not yet released in [`changelog.d`](changelog.d).

## What it reads

Any XML file. These have a **profile**, which says what their elements mean:

- **Law and public notices:** Akoma Ntoso, Canadian federal laws, CLML (legislation.gov.uk), Formex (EUR-Lex), Légifrance, DILA case law, Service-Public.fr, BOAMP, EU eForms, TED
- **Science and health:** JATS, PubMed, HL7 CDA, patents (USPTO and EPO)
- **Publishing and technical manuals:** DITA, DocBook, TEI, S1000D
- **News:** RSS and Atom, NewsML-G2, NITF
- **Invoices:** Cross Industry Invoice (Factur-X, ZUGFeRD, XRechnung), UBL (Peppol)
- **Translation:** TMX, XLIFF 1.x and 2.x

You can write a profile for your own schema ([the format](PROFILE_FORMAT.md)), or start from a draft made from its XSD ([how](docs/drafting.md)).

To read files of every format, archives among them, use [gofast](https://github.com/go-fast-docs/go-fast), the command and package that bring the libraries of the series together.

## Use it from Go

```sh
go get github.com/go-fast-docs/go-fast-xml
```

```go
import "github.com/go-fast-docs/go-fast-xml" // package gofastxml

doc, err := gofastxml.ExtractFile(ctx, "article.xml", nil)
if err != nil {
	return err
}
fmt.Println(doc.Markdown())
```

The profile is chosen by the root element; `Extractor.Profile` sets one, and `Extractor.Profiles` adds your own.

It needs Go 1.26 or later. The document is the same for every library of the series; [go-fast-core](https://github.com/go-fast-docs/go-fast-core) says what it holds.

## Use the command

```sh
go install github.com/go-fast-docs/go-fast-xml/cmd/gofastxml@latest

gofastxml article.xml                         # JSON
gofastxml -format markdown law.xml
gofastxml -profile mine.json export.xml        # with a profile of your own
gofastxml feeds/ > feeds.jsonl                 # every XML file below a folder, one line each
```

| Option | |
|---|---|
| `-format` | `json` (the default), `markdown`, `html` or `text` |
| `-o FILE` | write to a file |
| `-profile` | the name of a profile, a profile file, or `none`; `-profiles` lists them |
| `-attributes=false` | without a profile, leave the values of attributes out |
| `-spans` | bold, italic and links as spans in JSON; Markdown and HTML have them anyway |
| `-exclude-notes` | leave out comments, deleted text and other notes |
| `-stored` | include what the file keeps but shows nowhere (the comments of the file) |
| `-children=separate` | write each embedded file as a document of its own |
| `-timeout 10s` | the longest one file may take (30 s by default) |

`gofastxml -h` lists every option, and [The command](docs/command.md) explains them.

## What to know first

- **Every block can be cited** by the bytes of its element in the file, and by the identifier the file gives it.
- **What a profile does not know is still read**, by its structure, and counted in `xml.unmapped_elements`.
- **A document inside the XML is a child**: the HTML of a feed, the attachment of an invoice. The command reads HTML; `gofast` reads the others too.
- **The file is read as a stream**, never held as a tree, so memory follows the text it gives.
- **Damage is a warning, not an error.** What can be read is returned, and `Warnings` say what could not.
- **Hidden content is given, and marked.** What the file declares not shown carries `Display`, and can be left out. Nothing is judged from how it looks.
- **Nothing is run and nothing is fetched**, and there is no OCR.

## Limits

What a file may cost is bounded, and a document that reaches a limit is cut there, with the warning `limit.exceeded`. By default a file may be 4 GiB large (`Limits.MaxInputBytes`) and hold 256 MiB of text and 8 times its own size (`Limits.MaxTextBytes`). Entities that expand without end are cut. [Limits](docs/limits.md) lists the others. The library sets no limit of time: give `Extract` a context with a deadline where strangers send the files. [SECURITY.md](SECURITY.md) says what is promised about such files.

## Speed

In [the comparison of the series](https://github.com/go-fast-docs/go-fast/blob/main/bench/speed-2026-12-26/REPORT.md) (2026-12-26), reading the text of 1,000 XML files took 0.48 s with one worker and 0.11 s with 24. lxml, which gives the elements' text alone, took 0.27 and 0.08 s, Kreuzberg 1.60 and 0.33 s. [Speed](docs/speed.md) has more, and how to trade memory for time.

## Documentation

- [Using the library](docs/library.md): functions, options, errors
- [The command](docs/command.md)
- [Profiles](docs/profiles.md): how one is chosen, and what each built-in one gives
- [The format of a profile](PROFILE_FORMAT.md), and [drafting one from an XSD](docs/drafting.md)
- [Embedded documents](docs/embedded.md)
- [XML without a profile](docs/generic.md)
- [Encodings, entities and damaged input](docs/encodings.md)
- [What the file declares](docs/display.md) about what is shown
- [Warnings](docs/warnings.md): every code and what it means
- [Limits](docs/limits.md), and what is not read
- [Development](docs/development.md): the tests, sources

The documentation of each function is on [pkg.go.dev](https://pkg.go.dev/github.com/go-fast-docs/go-fast-xml).

## Licence

Apache License 2.0, see [LICENSE](LICENSE), with the credits to keep in [NOTICE](NOTICE). Releases up to v0.22.2 were published under the MIT License and stay under it. The licence does not cover the go-fast name and logo: [TRADEMARKS.md](https://github.com/go-fast-docs/go-fast/blob/main/TRADEMARKS.md) says what they may be used for. NOTICE also says what the profiles were written from.
