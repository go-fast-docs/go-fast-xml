// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Command gofastxml extracts XML documents into the shared document model
// of the go-fast libraries and prints them as JSON, Markdown or plain
// text.
//
//	gofastxml [flags] file-or-directory...
//
// A directory stands for the XML files in it and below it (.xml, .dita,
// .ditamap, .docbook, .tei, .rss, .atom, .xlf, .xliff, .sdlxliff,
// .mxliff, .mqxliff, .tmx). With one input the JSON is indented; with
// several, each document is one line. Only the
// documents go to standard output: everything said about them goes to
// standard error, and the exit status is 1 if any input could not be
// read.
//
// Its shape follows go-fast-odf's command gofastodf (same author and
// licence).
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html"
	"github.com/go-fast-docs/go-fast-xml"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command: it reads args and writes documents to stdout and
// messages to stderr, and returns the exit status.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gofastxml", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var (
		format     = flags.String("format", "json", "what to print: json, markdown, html or text")
		output     = flags.String("o", "", "write to this file instead of standard output")
		attributes = flags.Bool("attributes", true, "make a note of each attribute value at its element's place; -attributes=false leaves them out (for data-style XML)")
		maxInput   = flags.Int64("max-input-bytes", 0, "size of a file read (0: the default, 4 GiB; -1: no limit)")
		maxBytes   = flags.Int64("max-decoded-bytes", 0, "bytes entity expansion produces and embedded documents hold, in a file and the files embedded in it (0: the default, 1 GiB; -1: no limit); entity expansion never more than 1 MiB plus 8 times the file")
		maxText    = flags.Int64("max-text-bytes", 0, "bytes of text a document and the files embedded in it may hold (0: the default, 256 MiB and 8 times the size of the file; -1: no limit)")
		timeout    = gofastcore.AddTimeoutFlag(flags, "")
		quiet      = flags.Bool("quiet", false, "say nothing about files that were read; failures are still reported")
		version    = flags.Bool("version", false, "print the version and exit")
		profName   = flags.String("profile", "", "read with this profile: the name of a built-in one, a profile file (JSON, see PROFILE_FORMAT.md), or none for generic reading; by default the profile whose root element the file has, else generic reading")
		profiles   = flags.Bool("profiles", false, "list the built-in profiles and exit")
		cs         = flags.String("charset", "", "the encoding of every input, as a MIME charset label gives it (windows-1251, shift_jis), used whatever the XML declaration names; a byte order mark overrides it. A label naming no encoding decoded here is ignored, with the warning xml.charset_unsupported")
		draftFrom  = flags.String("draft-profile", "", "read this XML Schema (XSD) and write a draft profile for a person to finish (to -o or standard output), then exit; includes and imports are read from disk only, nothing is fetched")
	)
	// The flags shared by every go-fast command (go-fast-core's documentation,
	// "Commands"). Those for pictures are left out: an XML document names
	// its pictures and holds none.
	gofastcore.AddSpansFlag(flags, "")
	renderFlags := gofastcore.AddRenderFlags(flags)
	flags.Lookup("stored").Usage += " (this library writes markup_comment, the file's <!-- --> comments)"
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: gofastxml [flags] file-or-directory...")
		fmt.Fprintln(stderr, "Extracts XML documents. A directory stands for the files in it and below it named .xml, .dita, .ditamap, .docbook, .tei, .rss, .atom, .xlf, .xliff, .sdlxliff, .mxliff, .mqxliff or .tmx.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *version {
		fmt.Fprintln(stdout, "gofastxml", moduleVersion())
		return 0
	}
	fail := func(format string, args ...any) int {
		fmt.Fprintf(stderr, "gofastxml: "+format+"\n", args...)
		return 2
	}
	if *profiles {
		for _, p := range gofastxml.BuiltinProfiles() {
			fmt.Fprintf(stdout, "%s\t%s\n", p.Name(), p.Title())
		}
		return 0
	}
	if *draftFrom != "" {
		return draftProfile(ctx, *draftFrom, *output, *quiet, stdout, stderr)
	}
	// An unknown -charset label is ignored with xml.charset_unsupported
	// on each document, as gofasthtml's is.
	extractor := &gofastxml.Extractor{Charset: *cs}
	switch name := *profName; {
	case name == "", name == gofastxml.ProfileNone, gofastxml.BuiltinProfile(name) != nil:
		extractor.Profile = name
	default:
		f, err := os.Open(name)
		if err != nil {
			return fail("-profile %q is neither a built-in profile (see -profiles) nor a file: %v", name, err)
		}
		p, err := gofastxml.LoadProfile(f)
		f.Close()
		if err != nil {
			return fail("%s: %v", name, err)
		}
		extractor.Profiles, extractor.Profile = []*gofastxml.Profile{p}, p.Name()
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}
	if *format != "json" && *format != "markdown" && *format != "html" && *format != "text" {
		return fail("unknown format %q: json, markdown, html or text", *format)
	}
	if *timeout < 0 {
		return fail("-timeout wants 0 (no limit) or more, not %v", *timeout)
	}
	var opts gofastcore.Options
	opts.Limits.MaxInputBytes, opts.Limits.MaxDecodedBytes, opts.Limits.MaxTextBytes = *maxInput, *maxBytes, *maxText
	opts.Spans = renderFlags.Spans(*format)
	opts.Child = gofastcore.PointToGofast(dispatcher)
	if !*attributes {
		extractor.Attributes = gofastxml.AttributesNone
	}

	var inputs []string
	status := 0
	for _, arg := range flags.Args() {
		info, err := os.Stat(arg)
		if err != nil {
			fmt.Fprintf(stderr, "gofastxml: %v\n", err)
			status = 1
			continue
		}
		if !info.IsDir() {
			inputs = append(inputs, arg)
			continue
		}
		var found []string
		err = filepath.WalkDir(arg, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				fmt.Fprintf(stderr, "gofastxml: %v\n", err)
				status = 1
				return nil
			}
			if !d.IsDir() && xmlName(path) {
				found = append(found, path)
			}
			return nil
		})
		if err != nil {
			fmt.Fprintf(stderr, "gofastxml: %v\n", err)
			status = 1
		}
		sort.Strings(found)
		inputs = append(inputs, found...)
	}

	out := stdout
	if *output != "" {
		file, err := os.Create(*output)
		if err != nil {
			fmt.Fprintf(stderr, "gofastxml: %v\n", err)
			return 1
		}
		defer file.Close()
		out = file
	}
	w := bufio.NewWriter(out)
	defer w.Flush()
	render := &gofastcore.RenderOptions{}
	renderFlags.Apply(render)

	// JSON: indented for one input, one line per document for several.
	var jsonOpts *gofastcore.JSONOptions
	if len(inputs) == 1 {
		jsonOpts = &gofastcore.JSONOptions{Indent: "  "}
	}
	// HTML: a page for one document, one page of all for several.
	page := gofastcore.NewHTMLStream(w, render, len(inputs) == 1 && !renderFlags.Separate())

	written := 0
	for _, path := range inputs {
		if ctx.Err() != nil {
			fmt.Fprintln(stderr, "gofastxml: interrupted")
			return 1
		}
		o := opts
		o.Name = filepath.Base(path)
		fctx, timed := gofastcore.StartFile(ctx, *timeout, 0)
		doc, err := extractor.ExtractFile(fctx, path, &o)
		err = timed(err)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", path, err)
			status = 1
			continue
		}
		if !*quiet {
			if note := doc.Remarks("-max-decoded-bytes", "-max-text-bytes"); note != "" {
				fmt.Fprintf(stderr, "%s: %s\n", path, note)
			}
		}
		// With -children=separate, each embedded document is a document of
		// its own after its parent, traced to where it stands.
		docs := []*gofastcore.Document{doc}
		if renderFlags.Separate() {
			docs = doc.Separate()
		}
		for i, d := range docs {
			if err != nil {
				break
			}
			switch *format {
			case "json":
				o := jsonOpts
				if len(docs) > 1 {
					o = nil // one line per document
				}
				if err = d.WriteJSON(w, o); err == nil {
					err = w.WriteByte('\n')
				}
			case "html":
				name := ""
				if i == 0 {
					name = path // an embedded document begins with the line that names it
				}
				err = page.Write(d, name)
			case "markdown":
				if i > 0 {
					fmt.Fprintln(w)
				}
				if len(inputs) > 1 && i == 0 {
					if written > 0 {
						fmt.Fprintln(w)
					}
					fmt.Fprintf(w, "<!-- %s -->\n\n", strings.ReplaceAll(path, "--", "- -"))
				}
				if err = d.WriteMarkdown(w, render); err == nil {
					_, err = fmt.Fprintln(w)
				}
			default:
				if i > 0 {
					fmt.Fprintln(w)
				}
				if len(inputs) > 1 && i == 0 {
					if written > 0 {
						fmt.Fprintln(w)
					}
					fmt.Fprintf(w, "==> %s <==\n", path)
				}
				if err = d.WriteText(w, render); err == nil {
					_, err = fmt.Fprintln(w)
				}
			}
		}
		if err == nil {
			err = w.Flush()
		}
		if err != nil {
			fmt.Fprintf(stderr, "gofastxml: writing %s: %v\n", path, err)
			return 1
		}
		written++
	}
	if *format == "html" {
		err := page.Close()
		if err == nil {
			err = w.Flush()
		}
		if err != nil {
			fmt.Fprintf(stderr, "gofastxml: %v\n", err)
			return 1
		}
	}
	return status
}

// draftProfile is -draft-profile: the draft goes to -o or stdout, what
// was not read to stderr.
func draftProfile(ctx context.Context, schema, output string, quiet bool, stdout, stderr io.Writer) int {
	d, err := gofastxml.DraftProfile(ctx, schema)
	if err != nil {
		fmt.Fprintf(stderr, "gofastxml: %v\n", err)
		return 1
	}
	for _, w := range d.Warnings {
		fmt.Fprintf(stderr, "gofastxml: %s: %s: %s\n", schema, w.Code, w.Message)
	}
	if output != "" {
		if err := os.WriteFile(output, d.JSON, 0o644); err != nil {
			fmt.Fprintf(stderr, "gofastxml: %v\n", err)
			return 1
		}
	} else if _, err := stdout.Write(d.JSON); err != nil {
		fmt.Fprintf(stderr, "gofastxml: %v\n", err)
		return 1
	}
	if !quiet {
		fmt.Fprintf(stderr, "gofastxml: %s: draft profile from %d schema %s; every rule is marked \"review\": true and must be checked and unmarked before the profile loads\n",
			schema, len(d.Files), map[bool]string{true: "document", false: "documents"}[len(d.Files) == 1])
	}
	return 0
}

// moduleVersion is the version this command was built from.
func moduleVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

// xmlName reports whether a file found in a directory is read: its name
// ends in .xml or in an extension only XML documents have (DITA topics
// and maps, DocBook, TEI, RSS and Atom feeds, XLIFF and TMX translation
// files), in any case.
func xmlName(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xml", ".dita", ".ditamap", ".docbook", ".tei", ".rss", ".atom", ".xlf", ".xliff", ".sdlxliff", ".mxliff", ".mqxliff", ".tmx":
		return true
	}
	return false
}

// dispatcher is the command's Options.Child: the embedded documents a
// profile hands over (escaped HTML in a feed, Atom XHTML content) are read
// by go-fast-html, XHTML as XHTML (a self-closing tag closes its element);
// any other type is refused with ErrUnsupported, and the child is then
// listed only: the command gofast of github.com/go-fast-docs/go-fast reads
// documents with files of other formats in them. Core's depth limit
// applies through ExtractChild.
func dispatcher(ctx context.Context, name, mimeType string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
	t, params, _ := strings.Cut(mimeType, ";")
	t = strings.TrimSpace(strings.ToLower(t))
	switch t {
	case "text/html", "application/xhtml+xml":
		charset := ""
		if _, v, ok := strings.Cut(strings.ToLower(params), "charset="); ok {
			charset = strings.Trim(strings.TrimSpace(v), `"`)
		}
		format := "html"
		if t == "application/xhtml+xml" {
			format = "xhtml"
		}
		return (&gofasthtml.Extractor{Format: format, Charset: charset}).Extract(ctx, r, size, o)
	}
	return nil, fmt.Errorf("gofastxml: no extractor for %q: %w", mimeType, gofastcore.ErrUnsupported)
}
