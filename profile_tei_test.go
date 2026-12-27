// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

func TestTeiCensus(t *testing.T) { jatsCensus(t, "xml-tei") }

func TestTeiFixture(t *testing.T) {
	doc, data := jatsExtractFixture(t, "tei/play.xml", "tei")
	want := `# body teiHeader
paragraph:Born digital.
# body body
heading1:Act 1 ^a1
heading2:Scene 2 ^a1s2
paragraph:Enter Hamlet. ^a1s2
paragraph(HAMLET):To be, or not to be #l1
paragraph:That is the question. #l2
note:12 ^a1s2
paragraph:One line ^a1s2
paragraph:Two line ^a1s2
paragraph:The 13 teh the end. #p1
footnote(a):A note. ^p1
note:pb ^p1
note:sic ^p1
note:corr ^p1
list_item1(1.):First ^a1s2
list_item1(2.):Second ^a1s2
table: ^a1s2
`
	if got := jatsBriefAll(doc); got != want {
		t.Errorf("blocks:\n%s\nwant:\n%s", got, want)
	}
	m := doc.Metadata
	if m.Title != "A Play" || strings.Join(m.Authors, "|") != "Anon" || m.Extra["tei.publisher"] != "Test Press" ||
		m.Extra["tei.idno"] != "10.1/t" || m.Extra["tei.idno_type"] != "DOI" || m.Extra["tei.language_ident"] != "en" || m.Extra["tei.lang"] != "en" {
		t.Errorf("metadata %+v", m)
	}
	bs := blocks(doc)
	if a := bs[4].Attrs; a["tei.n"] != "1" || a["tei.who"] != "#ham" || a["tei.div1_n"] != "1" || a["tei.div2_n"] != "2" || a["tei.div2_type"] != "scene" {
		t.Errorf("line attrs %v", a)
	}
	if pb := bs[6]; pb.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteAttribute || pb.Attrs[AttrAttribute] != "n" || pb.Attrs["tei.milestone"] != "pb" {
		t.Errorf("pb %+v", pb)
	}
	if tb := bs[16].Table; tb == nil || mustJSON(tb.Rows) != `[["H"],["v"]]` || tb.HeaderRows != 1 {
		t.Errorf("table %+v", bs[16])
	}
	// The labels of literal-only rules (a page break in a paragraph, which
	// reading is the error and which the correction) are element_data
	// after the paragraph, the label in name, its element at Loc.
	for i, want := range [][2]string{{"pb", "tei.milestone"}, {"sic", "tei.choice"}, {"corr", "tei.choice"}} {
		n := bs[11+i]
		if n.Text != want[0] || n.Attrs[gofastcore.AttrName] != want[1] || n.Attrs[gofastcore.AttrStored] != gofastcore.StoredElementData {
			t.Errorf("label %d %+v", i, n)
		}
	}
	if p := doc.Parts[len(doc.Parts)-1]; p.Kind == gofastcore.PartStored {
		t.Errorf("stored %s", dump(doc))
	}
	if bad := teiCase.cite(data, doc); bad != "" {
		t.Error(bad)
	}
	for _, w := range doc.AllWarnings() {
		if w.Code == WarnUnmappedElements {
			t.Errorf("unmapped: %s", w.Message)
		}
	}
}

var teiCase = &jatsOracleCase{profile: "tei", format: "xml-tei", skip: map[string]string{
	// Metadata of the teiHeader (Metadata fields and Extra tei.*).
	"titleStmt": "metadata", "fileDesc/editionStmt": "metadata", "fileDesc/extent": "metadata",
	"fileDesc/publicationStmt": "metadata", "notesStmt": "metadata",
	"sourceDesc/bibl": "metadata", "sourceDesc/biblFull": "metadata", "sourceDesc/biblStruct": "metadata",
	"langUsage": "metadata", "textClass": "metadata", "profileDesc/textDesc": "metadata",
	"revisionDesc": "metadata",
	// Stored data: declarations of encoding.
	"encodingDesc/refsDecl": "stored",
}, attrText: map[string]string{
	// Page and line numbers inside a block, written in place ("value").
	// The rules for ab/pb, note/pb, item/pb and quote/pb are not met in
	// the dev set.
	"p/pb": "n", "l/pb": "n", "head/pb": "n", "stage/pb": "n", "p/milestone": "n", "stage/milestone": "n",
}, follows: map[string]string{
	// A footnote follows the block it stands in (core's rule 9); a note
	// read inline (person/note) is taken out of both sides the same way.
	"note": "footnote",
}}

func TestTeiCorpus(t *testing.T) { teiCase.run(t) }

func TestTeiOracles(t *testing.T) { teiCase.oracles(t) }

// TestTeiAppInfo: the program that made the file is metadata only (core
// v0.2.0 removed the stored kind generator): each appInfo/application is
// Metadata.Application, its ident and version in Extra, nothing of it in
// the body or the stored part but what its own rules give.
func TestTeiAppInfo(t *testing.T) {
	src := `<TEI xmlns="http://www.tei-c.org/ns/1.0"><teiHeader><fileDesc><titleStmt><title>T</title></titleStmt>` +
		`<publicationStmt><p>Pub</p></publicationStmt><sourceDesc><p>Src</p></sourceDesc></fileDesc>` +
		`<encodingDesc><appInfo><application ident="Tool" version="1.0" notAfter="2020"><label>Tool name</label><desc>What it did</desc></application>` +
		`<application ident="Other"><label>Other</label></application></appInfo></encodingDesc></teiHeader>` +
		`<text><body><p>Body</p></body></text></TEI>`
	doc, err := ExtractBytes(context.Background(), []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	m := doc.Metadata
	if m.Application != "Tool name What it did" || m.Extra["application"] != "Other" ||
		m.Extra["tei.application_ident"] != "Tool; Other" || m.Extra["tei.application_version"] != "1.0" || m.Extra["tei.application_not_after"] != "2020" {
		t.Errorf("metadata %q, extra %v", m.Application, m.Extra)
	}
	for _, b := range doc.AllBlocks() {
		if strings.Contains(b.Text, "Tool") || b.Attrs[gofastcore.AttrStored] == "generator" {
			t.Errorf("block %s %q %v", b.Kind, b.Text, b.Attrs)
		}
	}
	for _, w := range doc.AllWarnings() {
		if w.Code == WarnUnmappedAttributes {
			t.Errorf("unread attributes: %s", w.Message)
		}
	}
}
