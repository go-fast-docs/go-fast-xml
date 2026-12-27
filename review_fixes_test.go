// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

// The review of 2026-12-14: one test per finding. Each failed before the
// change it names.

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/go-fast-docs/go-fast-core"
)

const rfDateProf = `{"profile":"rfdate","format":1,"match":[{"root":"r"}],"rules":[
 {"match":"r","as":"transparent"},
 {"match":"p","as":"block","kind":"paragraph"},
 {"match":"issued","as":"metadata","field":"created"},
 {"match":"changed","as":"metadata","field":"modified"}
]}`

// A date with a zone and no time (xsd:date, as eForms writes
// cbc:IssueDate) fills the field: it is the start of its day in the zone
// it names. A date that cannot be read is kept as written in
// Metadata.Extra and flagged, in the words of go-fast-ooxml, go-fast-odf
// and go-fast-pdf.
func TestDateWithZone(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"2025-01-14+01:00", "2025-01-14T00:00:00+01:00"},
		{"2025-01-14Z", "2025-01-14T00:00:00Z"},
		{"2025-01-14-05:30", "2025-01-14T00:00:00-05:30"},
		{"2025-01-14", "2025-01-14T00:00:00Z"},
	} {
		doc := extractWith(t, rfDateProf, `<r><issued>`+c.in+`</issued><changed>`+c.in+`</changed><p>x</p></r>`, nil)
		if got := doc.Metadata.Created.Format(time.RFC3339); got != c.want {
			t.Errorf("%s: Created = %s, want %s", c.in, got, c.want)
		}
		if got := doc.Metadata.Modified.Format(time.RFC3339); got != c.want {
			t.Errorf("%s: Modified = %s, want %s", c.in, got, c.want)
		}
		if v, ok := doc.Metadata.Extra["created"]; ok {
			t.Errorf("%s: Extra[created] = %q, want none: the date was read", c.in, v)
		}
		if w := warned(doc, gofastcore.WarnInputRepaired); w != "" {
			t.Errorf("%s: input.repaired %q, want none", c.in, w)
		}
	}
}

func TestDateKeptAsWrittenIsFlagged(t *testing.T) {
	doc := extractWith(t, rfDateProf, `<r><issued>Tue, 14 Jan 2025 10:00:00 EST</issued><issued>14 janvier 2025</issued><changed>2025-01-15+01:00</changed><p>x</p></r>`, nil)
	if !doc.Metadata.Created.IsZero() {
		t.Errorf("Created = %v, want zero", doc.Metadata.Created)
	}
	if got, want := doc.Metadata.Extra["created"], "Tue, 14 Jan 2025 10:00:00 EST\n14 janvier 2025"; got != want {
		t.Errorf("Extra[created] = %q, want %q", got, want)
	}
	var got []gofastcore.Warning
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnInputRepaired {
			got = append(got, w)
		}
	}
	// One warning for the element and key, however many dates it holds.
	want := `the date of the element issued is not a date that can be read; it is kept as written in Metadata.Extra["created"]`
	if len(got) != 1 || got[0].Message != want || got[0].Severity != gofastcore.SeverityInfo {
		t.Errorf("input.repaired = %+v, want one info warning %q", got, want)
	}
	// A date that was read and found the field filled is in Extra, as
	// before, and is not flagged: it is a date that can be read.
	doc = extractWith(t, rfDateProf, `<r><issued>2025-01-14</issued><issued>2025-01-15</issued><p>x</p></r>`, nil)
	if got := doc.Metadata.Extra["created"]; got != "2025-01-15" {
		t.Errorf("Extra[created] = %q, want the second date", got)
	}
	if w := warned(doc, gofastcore.WarnInputRepaired); w != "" {
		t.Errorf("input.repaired %q, want none", w)
	}
}

// A document whose XML declaration names an encoding label that is not
// known was refused whole (ErrUnsupported). It is read as a document
// that declares no encoding is, and xml.charset_unsupported names the
// label.
func TestUnknownDeclaredEncoding(t *testing.T) {
	src := "<?xml version=\"1.0\" encoding=\"UTF-8-W/O-BOM\"?><doc><p>caf\u00e9 d\u00e9j\u00e0 \u20ac</p></doc>"
	doc, err := ExtractBytes(t.Context(), []byte(src), nil)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if got := doc.Parts[0].Blocks[0].Text; got != "caf\u00e9 d\u00e9j\u00e0 \u20ac" {
		t.Errorf("text %q", got)
	}
	if got := doc.Metadata.Extra[ExtraEncoding]; got != "utf-8" {
		t.Errorf("Extra[encoding] = %q", got)
	}
	var ws []gofastcore.Warning
	for _, w := range doc.Warnings {
		if w.Code == WarnCharsetUnsupported {
			ws = append(ws, w)
		}
	}
	want := `the document declares the encoding "utf-8-w/o-bom", which is not decoded; it was read as UTF-8`
	if len(ws) != 1 || ws[0].Message != want || ws[0].Severity != gofastcore.SeverityWarning {
		t.Errorf("xml.charset_unsupported = %+v, want %q", ws, want)
	}
	if w := warned(doc, gofastcore.WarnTextEncodingDetected); w != "" {
		t.Errorf("text.encoding_detected %q, want none: the bytes are UTF-8", w)
	}

	// Not UTF-8: read in the encoding recognised from the bytes, as with
	// no declaration, and both warnings say what was done.
	text := strings.Repeat("\xcf\xf0\xe8\xe2\xe5\xf2, \xec\xe8\xf0! \xdd\xf2\xee \xf2\xe5\xea\xf1\xf2 \xed\xe0 \xf0\xf3\xf1\xf1\xea\xee\xec \xff\xe7\xfb\xea\xe5. ", 20)
	none, err := ExtractBytes(t.Context(), []byte(`<?xml version="1.0"?><doc><p>`+text+`</p></doc>`), nil)
	if err != nil {
		t.Fatalf("no declaration: %v", err)
	}
	doc, err = ExtractBytes(t.Context(), []byte(`<?xml version="1.0" encoding="x-nonsense"?><doc><p>`+text+`</p></doc>`), nil)
	if err != nil {
		t.Fatalf("unknown label, not UTF-8: %v", err)
	}
	if got, want := doc.Parts[0].Blocks[0].Text, none.Parts[0].Blocks[0].Text; got != want || !strings.HasPrefix(got, "\u041f\u0440\u0438\u0432\u0435\u0442") {
		t.Errorf("unknown label, not UTF-8: text %.40q, with no declaration %.40q", got, want)
	}
	name := doc.Metadata.Extra[ExtraEncoding]
	if got, want := warned(doc, WarnCharsetUnsupported), `the document declares the encoding "x-nonsense", which is not decoded; it was read as `+name; got != want {
		t.Errorf("xml.charset_unsupported %q, want %q", got, want)
	}
	if got, want := warned(doc, gofastcore.WarnTextEncodingDetected), "the encoding declared is not decoded and the text is not UTF-8; it was read as "+name+", recognised from its bytes"; got != want {
		t.Errorf("text.encoding_detected %q, want %q", got, want)
	}

	// Not UTF-8 and nothing recognised: refused, as with no declaration.
	_, err = ExtractBytes(t.Context(), []byte("<?xml version=\"1.0\" encoding=\"x-nonsense\"?><a>\xE9</a>"), nil)
	if !errors.Is(err, gofastcore.ErrUnsupported) {
		t.Errorf("unknown label, encoding not recognised: %v", err)
	}
}

// rfBuiltin reads src with the built-in profile its root selects.
func rfBuiltin(t *testing.T, src, profile string) *gofastcore.Document {
	t.Helper()
	doc, err := ExtractBytes(t.Context(), []byte(src), nil)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if got := doc.Metadata.Extra[ExtraProfile]; got != profile {
		t.Fatalf("read with the profile %q, want %q", got, profile)
	}
	return doc
}

// A footnote or a note written in the document's title, which a
// "metadata" rule reads as a value, was fused into Metadata.Title and
// the level-1 heading ("Rapport annuelVersion provisoire."). It is a
// block of its own that follows the heading, as a section title's is.
func TestNoteInDocumentTitle(t *testing.T) {
	for _, c := range []struct{ name, profile, src, title, want string }{
		{"DocBook", "docbook",
			`<article xmlns="http://docbook.org/ns/docbook" version="5.0"><info><title>Rapport annuel<footnote><para>Version provisoire.</para></footnote> 2025</title></info>` +
				`<section><title>Résultats<footnote><para>Chiffres non audités.</para></footnote></title><para>Texte.</para></section></article>`,
			"Rapport annuel 2025",
			"heading1:Rapport annuel 2025 | footnote:Version provisoire. | heading2:Résultats | footnote:Chiffres non audités. | paragraph:Texte."},
		{"TEI", "tei",
			`<TEI xmlns="http://www.tei-c.org/ns/1.0"><teiHeader><fileDesc><titleStmt><title>Correspondance<note>Édition provisoire.</note></title></titleStmt>` +
				`<publicationStmt><p>x</p></publicationStmt><sourceDesc><p>y</p></sourceDesc></fileDesc></teiHeader><text><body><div><head>Chapitre</head><p>Texte.</p></div></body></text></TEI>`,
			"Correspondance",
			"footnote:Édition provisoire. | paragraph:y | heading1:Chapitre | paragraph:Texte."},
		{"JATS", "jats",
			`<article article-type="research-article" dtd-version="1.2"><front><article-meta><title-group><article-title>Annual report<fn><p>Provisional.</p></fn></article-title></title-group></article-meta></front>` +
				`<body><p>Text.</p></body></article>`,
			"Annual report",
			"heading1:Annual report | footnote:Provisional. | paragraph:Text."},
	} {
		doc := rfBuiltin(t, c.src, c.profile)
		if doc.Metadata.Title != c.title {
			t.Errorf("%s: Metadata.Title = %q, want %q", c.name, doc.Metadata.Title, c.title)
		}
		if s := strings.ReplaceAll(strings.TrimSpace(brief(blocks(doc))), "\n", " | "); s != c.want {
			t.Errorf("%s: blocks\n got %s\nwant %s", c.name, s, c.want)
		}
	}
}

// A list item that gives its own label had a generated number beside it
// when its list stood in a paragraph or a table cell ("1. a)" and a line
// break, "1. 1. cell first"). The label is the item's marker, as it is
// for a list of blocks.
func TestItemLabelInParagraphAndCell(t *testing.T) {
	doc := rfBuiltin(t, `<article article-type="research-article" dtd-version="1.2"><front><article-meta><title-group><article-title>T</article-title></title-group></article-meta></front><body>`+
		`<list list-type="order"><list-item><label>a)</label><p>top first</p></list-item><list-item><label>b)</label><p>top second</p></list-item></list>`+
		`<p>Labelled:<list list-type="order"><list-item><label>a)</label><p>first</p></list-item><list-item><label>b)</label><p>second</p></list-item></list>end.</p>`+
		`<p><list list-type="order"><list-item><label>i.</label><p>first in its paragraph</p></list-item><list-item><p>no label</p></list-item></list></p>`+
		`<p>No labels:<list list-type="order"><list-item><p>first</p></list-item><list-item/><list-item><p>third</p></list-item></list>end.</p>`+
		`<p>Bullets:<list list-type="bullet"><list-item><label>•</label><p>first</p></list-item><list-item><p>second</p></list-item></list>end.</p>`+
		`<table-wrap><table><tbody><tr><td><list list-type="order"><list-item><label>1.</label><p>cell first</p></list-item><list-item><p>cell second</p></list-item></list></td></tr></tbody></table></table-wrap>`+
		`</body></article>`, "jats")
	var got []string
	for _, b := range blocks(doc) {
		switch {
		case b.Table != nil:
			got = append(got, "table:"+b.Table.Rows[0][0])
		case b.Marker != "":
			got = append(got, "("+b.Marker+")"+b.Text)
		default:
			got = append(got, b.Text)
		}
	}
	want := []string{
		"T",
		"(a))top first",
		"(b))top second",
		"Labelled:\na) first\nb) second\nend.",
		"i. first in its paragraph\n2. no label",
		"No labels:\n1. first\n2.\n3. third\nend.",
		"Bullets:\n• first\nsecond\nend.",
		"table:1. cell first\n2. cell second",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("blocks\n got %q\nwant %q", got, want)
	}
}

// A label that names no encoding is reported whatever decided the
// encoding: a document with a byte order mark is read by it, as before,
// and xml.charset_unsupported names the label, which was not said.
func TestUnknownDeclaredEncodingAfterBOM(t *testing.T) {
	utf16 := func(s string, be bool) []byte {
		var b []byte
		for _, u := range utf16Units("\uFEFF" + s) {
			if be {
				b = append(b, byte(u>>8), byte(u))
			} else {
				b = append(b, byte(u), byte(u>>8))
			}
		}
		return b
	}
	body := "<doc><p>caf\u00e9 \u20ac</p></doc>"
	for _, c := range []struct {
		name string
		src  []byte
		enc  string
		want string // "" for no warning
	}{
		{"UTF-8 BOM, unknown label", []byte("\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"UTF8-BOM\"?>" + body), "utf-8",
			`the document declares the encoding "utf8-bom", which is not decoded; it was read as UTF-8`},
		{"UTF-16LE BOM, unknown label", utf16(`<?xml version="1.0" encoding="x-nonsense"?>`+body, false), "utf-16le",
			`the document declares the encoding "x-nonsense", which is not decoded; it was read as utf-16le`},
		{"UTF-16BE BOM, unknown label", utf16(`<?xml version="1.0" encoding="x-nonsense"?>`+body, true), "utf-16be",
			`the document declares the encoding "x-nonsense", which is not decoded; it was read as utf-16be`},
		{"UTF-16LE, no BOM, unknown label", utf16(`<?xml version="1.0" encoding="x-nonsense"?>`+body, false)[2:], "utf-16le",
			`the document declares the encoding "x-nonsense", which is not decoded; it was read as utf-16le`},
		// A label that is known is not reported here, whatever it names.
		{"UTF-8 BOM, UTF-8", []byte("\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"UTF-8\"?>" + body), "utf-8", ""},
		{"UTF-8 BOM, windows-1252", []byte("\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"windows-1252\"?>" + body), "utf-8", ""},
		{"UTF-16LE BOM, UTF-16", utf16(`<?xml version="1.0" encoding="UTF-16"?>`+body, false), "utf-16le", ""},
		{"UTF-8 BOM, no declaration", []byte("\xEF\xBB\xBF" + body), "utf-8", ""},
	} {
		doc, err := ExtractBytes(t.Context(), c.src, nil)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := doc.Parts[0].Blocks[0].Text; got != "caf\u00e9 \u20ac" {
			t.Errorf("%s: text %q", c.name, got)
		}
		if got := doc.Metadata.Extra[ExtraEncoding]; got != c.enc {
			t.Errorf("%s: Extra[encoding] = %q, want %q", c.name, got, c.enc)
		}
		if got := warned(doc, WarnCharsetUnsupported); got != c.want {
			t.Errorf("%s: xml.charset_unsupported %q, want %q", c.name, got, c.want)
		}
		if w := warned(doc, gofastcore.WarnTextEncodingDetected); w != "" {
			t.Errorf("%s: text.encoding_detected %q, want none", c.name, w)
		}
	}
}

func utf16Units(s string) []uint16 { return utf16.Encode([]rune(s)) }
