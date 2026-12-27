// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

func TestCommand(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.xml")
	os.WriteFile(a, []byte(`<doc id="d"><title>Title</title><!-- a note --><p>Body text.</p></doc>`), 0o644)
	os.WriteFile(filepath.Join(dir, "b.xml"), []byte(`<doc><p>Second.</p></doc>`), 0o644)
	os.WriteFile(filepath.Join(dir, "bad.xml"), []byte("not a document"), 0o644)
	os.WriteFile(filepath.Join(dir, "skip.txt"), []byte("<doc>ignored</doc>"), 0o644)

	var out, errs bytes.Buffer
	if code := run(context.Background(), []string{a}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	var doc gofastcore.Document
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil || doc.Source.Name != "a.xml" || doc.Parts[0].Blocks[0].Text != "d" || doc.Parts[0].Blocks[1].Text != "Title" {
		t.Errorf("doc %+v %v", doc.Source, err)
	}

	out.Reset()
	errs.Reset()
	if code := run(context.Background(), []string{"-attributes=false", "-format", "text", a}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if got := out.String(); strings.TrimSpace(got) != "Title\n\nBody text." {
		t.Errorf("text %q", got)
	}

	out.Reset()
	if code := run(context.Background(), []string{"-attributes=false", "-format", "text", "-stored=markup_comment", a}, &out, &errs); code != 0 || !strings.Contains(out.String(), "a note") {
		t.Errorf("exit %d, stored %q", code, out.String())
	}

	out.Reset()
	errs.Reset()
	code := run(context.Background(), []string{"-format", "markdown", dir}, &out, &errs)
	if code != 1 || !strings.Contains(errs.String(), "bad.xml") {
		t.Errorf("exit %d, stderr %q", code, errs.String())
	}
	if md := out.String(); !strings.Contains(md, "Title") || !strings.Contains(md, "Second.") || strings.Contains(md, "ignored") {
		t.Errorf("markdown %q", md)
	}

	outFile := filepath.Join(dir, "out.json")
	if code := run(context.Background(), []string{"-o", outFile, a}, &out, &errs); code != 0 {
		t.Errorf("-o: exit %d", code)
	}
	if b, err := os.ReadFile(outFile); err != nil || !bytes.Contains(b, []byte(`"format": "xml"`)) {
		t.Errorf("-o wrote %q, %v", b, err)
	}

	out.Reset()
	if code := run(context.Background(), []string{"-profiles"}, &out, &errs); code != 0 || !strings.Contains("\n"+out.String(), "\nservice-public\t") {
		t.Errorf("-profiles: exit %d, %q", code, out.String())
	}
	prof := filepath.Join(dir, "p.json")
	os.WriteFile(prof, []byte(`{"profile": "mine", "format": 1, "match": [{"root": "x"}], "rules": [{"match": "title", "as": "heading", "level": 1}, {"match": "/doc", "as": "transparent"}]}`), 0o644)
	for _, args := range [][]string{{"-profile", prof, "-format", "markdown", a}, {"-profile", "none", "-format", "markdown", a}} {
		out.Reset()
		code := run(context.Background(), args, &out, &errs)
		heading := strings.Contains(out.String(), "# Title")
		if code != 0 || heading != (args[1] == prof) {
			t.Errorf("%v: exit %d, %q", args, code, out.String())
		}
	}
	os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{"profile": "bad", "format": 1, "match": [{"root": "x"}], "rules": [{"match": "a", "as": "nonsense"}]}`), 0o644)
	for _, bad := range [][]string{{}, {"-format", "pdf", a}, {"-exclude-display=nonsense", a}, {"-stored=nonsense", a},
		{"-profile", "no-such-profile", a}, {"-profile", filepath.Join(dir, "bad.json"), a}} {
		if code := run(context.Background(), bad, &out, &errs); code != 2 {
			t.Errorf("%v: exit %d", bad, code)
		}
	}
}

// A directory stands for the files with the names XML documents have, in
// any case, and no others.
func TestDirectoryNames(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.xml", "b.DITA", "c.ditamap", "d.docbook", "e.Tei", "f.txt", "i.rss", "j.ATOM", "k.rss2", "l.xlf", "m.XLIFF", "n.tmx", "o.sdlxliff", "p.mxliff", "q.MQXLIFF", "r.nitf", "g.html", "h.xml.bak", "xml"} {
		os.WriteFile(filepath.Join(dir, name), []byte("<doc><p>"+name+"</p></doc>"), 0o644)
	}
	var out, errs bytes.Buffer
	if code := run(context.Background(), []string{"-format", "text", dir}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	var texts []string
	for line := range strings.SplitSeq(out.String(), "\n") {
		if line != "" && !strings.HasPrefix(line, "==>") {
			texts = append(texts, line)
		}
	}
	got := strings.Join(texts, " ")
	if got != "a.xml b.DITA c.ditamap d.docbook e.Tei i.rss j.ATOM l.xlf m.XLIFF n.tmx o.sdlxliff p.mxliff q.MQXLIFF" {
		t.Errorf("read %q", got)
	}
}

// -children=separate: an item's HTML description is a document of its
// own after the feed, traced to its element.
func TestChildrenSeparate(t *testing.T) {
	src := `<rss version="2.0"><channel><title>T</title><item><title>One</title><guid>g1</guid>` +
		`<description>&lt;p&gt;Hello &lt;b&gt;there&lt;/b&gt;&lt;/p&gt;</description></item></channel></rss>`
	a := filepath.Join(t.TempDir(), "feed.xml")
	os.WriteFile(a, []byte(src), 0o644)
	var out, errs bytes.Buffer
	if code := run(context.Background(), []string{"-children=separate", "-format", "text", a}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if got := out.String(); !strings.Contains(got, "[child 1: item/description#g1 in feed.xml]") || !strings.Contains(got, "Hello there") {
		t.Errorf("text %q", got)
	}
	out.Reset()
	if code := run(context.Background(), []string{"-children=separate", a}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var child gofastcore.Document
	if len(lines) != 2 || json.Unmarshal([]byte(lines[1]), &child) != nil {
		t.Fatalf("JSON %q", out.String())
	}
	o := child.Source.Origin
	if o == nil || o.Path != "1" || o.Parent != "feed.xml" || o.Part != 1 || o.Loc.Anchor != "g1" ||
		!strings.HasPrefix(src[o.Loc.Offset:o.Loc.Offset+o.Loc.Length], "<description>") ||
		!strings.HasSuffix(src[o.Loc.Offset:o.Loc.Offset+o.Loc.Length], "</description>") {
		t.Errorf("origin %+v", o)
	}
	if err := child.Validate(); err != nil {
		t.Error(err)
	}
}

// The help of a flag the go-fast commands share is the same sentence in
// each of them, but for what is the format's own. These are the
// sentences of the flags this command shares; a change here is a change
// to make in the other commands.
func TestSharedFlagHelp(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run(context.Background(), []string{"-h"}, &out, &errs); code != 0 {
		t.Fatalf("status %d: %s", code, errs.String())
	}
	help := strings.Join(strings.Fields(errs.String()), " ")
	for _, want := range []string{
		"-format string what to print: json, markdown, html or text (default \"json\")",
		"-o string write to this file instead of standard output",
		"-spans report bold, italic and the like, and links, as spans (in Markdown and HTML, which write them, on unless -spans=false is given)",
		"-emphasis in Markdown and HTML, write what is bold, italic, struck out, code, superscript or subscript as such, and in Markdown escape the characters of the text that would be read as markup within a line; -emphasis=false leaves both out and keeps the links (default true)",
		"-max-input-bytes int size of a file read (0: the default, 4 GiB; -1: no limit)",
		"-max-decoded-bytes int bytes entity expansion produces and embedded documents hold, in a file and the files embedded in it (0: the default, 1 GiB; -1: no limit)",
		"-max-text-bytes int bytes of text a document and the files embedded in it may hold (0: the default, 256 MiB and 8 times the size of the file; -1: no limit)",
		"-timeout duration the longest one file may take, with the files embedded in it; one that takes longer fails, and the next is read (0: no limit) (default 30s)",
		"-quiet say nothing about files that were read; failures are still reported",
		"-version print the version and exit",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("the help has no %q", want)
		}
	}
}
