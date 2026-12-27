// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

// Tests of what a review of the reader found, by number.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
)

// lowTags lowers MaxTagBytes for one test.
func lowTags(t *testing.T, n int) {
	old := tagBytes
	tagBytes = n
	t.Cleanup(func() { tagBytes = old })
}

// Finding 12: a negative size is an error, not a panic.
func TestNegativeSize(t *testing.T) {
	_, err := Extract(context.Background(), strings.NewReader("<a/>"), -1, nil)
	if !errors.Is(err, gofastcore.ErrMalformed) {
		t.Errorf("err %v", err)
	}
}

// Finding 7: a first tag over the bound is a limit, not malformed input.
// Since go-fast-core v0.6.3 the tag is cut at the bound and the document
// is read on: its text is kept and the cut is limit.exceeded. With
// v0.6.2 the scan ended there, and Extract returned ErrLimitExceeded.
func TestFirstTagTooLarge(t *testing.T) {
	lowTags(t, 4096)
	src := `<root a="` + strings.Repeat("v", 5000) + `">text</root>`
	doc, err := ExtractBytes(context.Background(), []byte(src), nil)
	if err != nil {
		t.Fatalf("err %v", err)
	}
	bl := doc.Parts[0].Blocks
	if len(bl) != 2 || bl[0].Attrs[AttrAttribute] != "a" || !strings.HasPrefix(src[9:], bl[0].Text) || len(bl[0].Text) >= 5000 || bl[1].Text != "text" {
		t.Errorf("blocks %s", lines(doc))
	}
	if msg := warned(doc, gofastcore.WarnLimitExceeded); msg != "bounds of the XML scanner reached: 1 tag longer than the token limit cut" {
		t.Errorf("message %q", msg)
	}
}

// Finding 15: a character reference longer than the bound says so. Since
// go-fast-core v0.6.3 it is kept as written, as text, and the paragraphs
// after it are read; with v0.6.2 reading stopped at it.
func TestLongCharacterReference(t *testing.T) {
	lowTags(t, 4096)
	ref := `&#` + strings.Repeat("0", 10000) + `65;`
	src := `<r><p>a</p><p>` + ref + `</p><p>after</p></r>`
	doc := extract(t, src, nil)
	if got, want := lines(doc), "paragraph \"a\" (r/p)\nparagraph \""+ref+"\" (r/p)\nparagraph \"after\" (r/p)\n"; got != want {
		t.Errorf("blocks %s", clip(got))
	}
	if msg := warned(doc, gofastcore.WarnLimitExceeded); msg != "bounds of the XML scanner reached: 1 reference longer than the token limit kept as written" {
		t.Errorf("message %q", msg)
	}
}

// A document type declaration larger than MaxTagBytes is cut there
// (go-fast-core v0.6.2's xmlscan.Stats.DoctypesCut) and the document is
// read on after it: what it declares past the bound is not read, and the
// cut is said with limit.exceeded. With v0.6.1 the rest of a declaration
// cut inside a comment or a literal of its internal subset was read as
// text (a paragraph of it, and input.repaired), and one with nothing open
// at the bound was ErrLimitExceeded, no element read.
func TestDoctypeCutAtTheTagLimit(t *testing.T) {
	lowTags(t, 4096)
	pad := strings.Repeat("x", 5000)
	for _, subset := range []string{
		`<!ENTITY a "AAA"><!-- ` + pad + ` --><!ENTITY b "BBB">`,
		`<!ENTITY a "AAA">` + strings.Repeat(`<!ENTITY pad "`+pad[:50]+`">`, 100) + `<!ENTITY b "BBB">`,
		`<!ENTITY a "AAA">` + strings.Repeat(" ", 5000) + `<!ENTITY b "BBB">`,
	} {
		src := `<!DOCTYPE r [` + subset + `]><r><p>&a;</p><p>&b;</p><p>after</p></r>`
		doc := extract(t, src, nil)
		if got, want := lines(doc), "paragraph \"AAA\" (r/p)\nparagraph \"&b;\" (r/p)\nparagraph \"after\" (r/p)\n"; got != want {
			t.Errorf("%q:\n%s", clip(subset), got)
		}
		if msg := warned(doc, gofastcore.WarnLimitExceeded); !strings.Contains(msg, "1 document type declaration cut to the token limit") {
			t.Errorf("%q: limit.exceeded %q", clip(subset), msg)
		}
		if msg := warned(doc, gofastcore.WarnInputRepaired); msg != "" {
			t.Errorf("%q: input.repaired %q", clip(subset), msg)
		}
		if got := doc.Metadata.Extra["doctype"]; got != "r" {
			t.Errorf("%q: doctype %q", clip(subset), got)
		}
	}
}

// cancelAt cancels a context once a read passes an offset, and records
// how far reads went.
type cancelAt struct {
	r      *strings.Reader
	at     int64
	cancel func()
	most   int64
}

func (c *cancelAt) ReadAt(p []byte, off int64) (int, error) {
	if off > c.at {
		c.cancel()
	}
	c.most = max(c.most, off+int64(len(p)))
	return c.r.ReadAt(p, off)
}

// Finding 5: cancellation is honoured while input is passed over.
func TestCancelWhileSkipping(t *testing.T) {
	src := "<r>" + strings.Repeat("</x>", 4<<20) + "</r>"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := &cancelAt{r: strings.NewReader(src), at: 1 << 20, cancel: cancel}
	_, err := Extract(ctx, r, int64(len(src)), nil)
	if !errors.Is(err, context.Canceled) || r.most > 4<<20 {
		t.Errorf("err %v, read to %d of %d", err, r.most, len(src))
	}
}

// Finding 6: a missing closing quote is repaired, and the rest of the
// file is read.
func TestUnclosedQuote(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"<!DOCTYPE note SYSTEM \"note.dtd>\n<note>hi</note>", "paragraph \"hi\" (note)\n"},
		{`<r><p a="x>one</p><p>two</p></r>`, "@a \"x\" (r/p)\nparagraph \"one\" (r/p)\nparagraph \"two\" (r/p)\n"},
		{`<r><p a='x b="y">one</p><p>two</p></r>`, "@a \"x b=\\\"y\\\"\" (r/p)\nparagraph \"one\" (r/p)\nparagraph \"two\" (r/p)\n"},
		{`<r><p a="x<b>one</b></p><p>two</p></r>`, "@a \"x\" (r/p)\nparagraph \"one\" (r/p/b)\nparagraph \"two\" (r/p)\n"},
		{`<r><p a="x>one`, "@a \"x\" (r/p)\nparagraph \"one\" (r/p)\n"},
		{`<r><p a="ok>still">one</p></r>`, "@a \"ok>still\" (r/p)\nparagraph \"one\" (r/p)\n"},
	} {
		doc := extract(t, c.src, nil)
		if got := lines(doc); got != c.want {
			t.Errorf("%q:\n%s", c.src, got)
		}
		if c.src != `<r><p a="ok>still">one</p></r>` && warned(doc, gofastcore.WarnInputRepaired) == "" {
			t.Errorf("%q: no repair", c.src)
		}
	}
	// Past the bound on tags, a missing quote does not stop reading.
	lowTags(t, 4096)
	src := `<r><p a="x>one</p>` + strings.Repeat("<p>two</p>", 1000) + `</r>`
	doc := extract(t, src, nil)
	if n := len(doc.Parts[0].Blocks); n != 1002 || warned(doc, gofastcore.WarnLimitExceeded) != "" {
		t.Errorf("%d blocks, %+v", n, doc.Parts[0].Warnings)
	}
}

// A quoted literal of a document type declaration that holds a "<" is
// read to its closing quote, as the grammar of XML reads it (go-fast-core
// v0.6.4): the "<" is no sign of a quote left open where what follows the
// closing quote is what may follow a literal. Up to go-fast-core v0.6.3
// the declaration ended at the "<" (or at a ">" after it), was counted as
// a place read leniently, and the rest of it was read as text. A public
// identifier may not hold "<" or ">", and says so.
func TestDoctypeLiteralWithLessThan(t *testing.T) {
	const external = "1 reference to a file or address outside the document (an external DTD subset); nothing was fetched"
	for _, c := range []struct{ src, want, system, repaired string }{
		{`<!DOCTYPE doc SYSTEM "a<b>.dtd"><doc><p>one</p><p>two</p></doc>`,
			"paragraph \"one\" (doc/p)\nparagraph \"two\" (doc/p)\n", "a<b>.dtd", ""},
		{`<!DOCTYPE doc PUBLIC '-//X//EN' 'a<b>c.dtd'><doc><p>one</p></doc>`,
			"paragraph \"one\" (doc/p)\n", "a<b>c.dtd", ""},
		{`<!DOCTYPE doc SYSTEM "x<y>z" [<!ENTITY e "E">]><doc><p>one &e;</p></doc>`,
			"paragraph \"one E\" (doc/p)\n", "x<y>z", ""},
		{`<!DOCTYPE doc PUBLIC "-//X//DTD <Y>//EN" "y.dtd"><doc><p>one</p></doc>`,
			"paragraph \"one\" (doc/p)\n", "y.dtd",
			"1 place breaks the rules of XML, read as written: 1 document type declaration not written as one must be"},
	} {
		doc := extract(t, c.src, nil)
		if got := lines(doc); got != c.want {
			t.Errorf("%q:\n%s", c.src, got)
		}
		if got := doc.Metadata.Extra[ExtraDoctypeSystem]; got != c.system {
			t.Errorf("%q: system identifier %q, want %q", c.src, got, c.system)
		}
		if got := warned(doc, gofastcore.WarnInputRepaired); got != c.repaired {
			t.Errorf("%q: input.repaired %q, want %q", c.src, got, c.repaired)
		}
		if got := warned(doc, gofastcore.WarnInputExternalReference); got != external {
			t.Errorf("%q: input.external_reference %q", c.src, got)
		}
	}
}

// Finding 13: a namespace declaration's references are counted once.
func TestUndeclaredCountedOnce(t *testing.T) {
	doc := extract(t, `<r xmlns:p="urn:&u;" a="&v;"><p>&w;</p></r>`, nil)
	if msg := warned(doc, WarnEntityUndeclared); !strings.HasPrefix(msg, "3 references") {
		t.Errorf("message %q", msg)
	}
}

// Finding 10: under xml:space="preserve", white space between children
// before the element's own text is kept as written.
func TestPreserveBeforeText(t *testing.T) {
	doc := extract(t, "<r><p xml:space=\"preserve\"><b>a</b>\n\n<b>b</b>\t tail</p></r>", nil)
	if got := doc.Parts[0].Blocks[0].Text; got != "a\n\nb\t tail" {
		t.Errorf("text %q", got)
	}
}

// Finding 11: metadata values are cut at a character boundary and
// counted; an xml:lang too long for the language is a note.
func TestMetadataCut(t *testing.T) {
	loc := strings.Repeat("é", MaxValueBytes/2+5)
	lang := strings.Repeat("x", 70)
	src := `<r xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="` + loc + `" xml:lang="` + lang + `"><p>t</p></r>`
	doc := extract(t, src, nil)
	v := doc.Metadata.Extra[ExtraSchemaLocation]
	if len(v) > MaxValueBytes || !utf8.ValidString(v) || !hasLimit(doc, "attribute value") {
		t.Errorf("schema location of %d bytes, valid %v, warnings %+v", len(v), utf8.ValidString(v), doc.Parts[0].Warnings)
	}
	if doc.Metadata.Language != "" || !strings.Contains(lines(doc), `@xml:lang "`+lang+`"`) {
		t.Errorf("language %q, blocks\n%s", doc.Metadata.Language, lines(doc))
	}
}
