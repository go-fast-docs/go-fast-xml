# The command

## Command

`go install github.com/go-fast-docs/go-fast-xml/cmd/gofastxml@latest`

```
gofastxml [flags] file-or-directory...
  -format json|markdown|html|text  -attributes=false  -o file  -quiet  -version
  -profile NAME|FILE|none  -profiles  -spans  -charset NAME
  -draft-profile schema.xsd
  -furniture  -stored[=kinds]  -part-markers  -loc-markers  -fragment  -children  -exclude-display[=reasons]  -exclude-notes[=kinds]  -emphasis=false
  -max-input-bytes N  -max-decoded-bytes N  -max-text-bytes N  -timeout D
```

A directory stands for the files in it and below it whose names end in `.xml`, `.dita`, `.ditamap`, `.docbook`, `.tei`, `.rss`, `.atom`, `.xlf`, `.xliff`, `.sdlxliff`, `.mxliff`, `.mqxliff` or `.tmx` (in any case). A file named on the command line is read whatever its name. With one input the JSON is indented; with several, each document is one line. Documents go to standard output; warnings of severity error go to standard error; the exit status is 1 if any input could not be read, 2 for a usage error.

The render flags are the series' shared ones (go-fast-core's documentation, "Commands"), defined by core's `AddRenderFlags`, and affect Markdown, HTML and text only; JSON always has everything. This library writes one stored kind, `markup_comment` (the file's comments), so `-stored=markup_comment` puts comments in the text. `-emphasis` (default true) writes, in Markdown, bold, italic, struck out, code, superscript and subscript text as such and escapes the characters of the text that would be read as markup within a line; `-emphasis=false` leaves both out and keeps the links.

`-profile` takes the name of a built-in profile, a profile file, or `none`; `-profiles` lists the built-in profiles (name and title); `-spans` sets `Options.Spans` (bold, italic and the like, and links, as spans) and is on for Markdown and HTML, which write them, unless `-spans=false` is given; `-charset` sets `Extractor.Charset` for every input; `-attributes=false` sets `AttributesNone`; `-max-input-bytes`, `-max-decoded-bytes` and `-max-text-bytes` set core's limits (0 the default, -1 no limit); `-quiet` says nothing about files that were read; `-version` prints the version. `-draft-profile schema.xsd` writes a draft profile (to `-o` or standard output) and reads no document.

The command has no `-images`: an XML document names its pictures and holds none. A picture named by an `http` or `https` address is a link in Markdown; any other is the comment `<!-- image -->`, with its alternative text on the next line, and its address is the `id` in JSON.

`-timeout` is the longest one file may take, with the files embedded in it (a duration such as `10s`; 30s by default, `0` for no limit): one that takes longer fails with a line that names it and the limit, nothing of it is written, and the next is read. The default comes from measurement: on a Raspberry Pi 4 with 2 GB the slowest legitimate file that fitted in its memory took 23.8 s beside other work; a PDF report of 423 MB, read there with `GOMEMLIMIT=1000MiB`, took 36.7 s and needs a longer `-timeout` on such a board.
