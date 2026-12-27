// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"context"
	"strings"
	"testing"
)

// rule8Rules has a note of each kind the engine reads: a footnote out
// of line, an out-of-line block with no text of its own, comments, an
// attribute note, an image and a table.
const rule8Rules = `"rules": [
	{"match": "doc", "as": "transparent"},
	{"match": "p", "as": "block", "kind": "paragraph"},
	{"match": "h", "as": "heading", "level": 1},
	{"match": "fn", "as": "block", "kind": "footnote", "out_of_line": true, "marker": {"attr": "n"}},
	{"match": "mn", "as": "block", "kind": "paragraph", "out_of_line": true},
	{"match": "remark", "as": "note", "type": "comment"},
	{"match": "ann", "as": "note", "type": "comment"},
	{"match": "x", "as": "note", "type": "attribute", "value": {"attr": "href"}},
	{"match": "img", "as": "image", "id": {"attr": "src"}},
	{"match": "sfn", "as": "block", "kind": "footnote", "split": true, "marker": {"attr": "n"}},
	{"match": "ul", "as": "list"}, {"match": "li", "as": "item"},
	{"match": "t", "as": "table"}, {"match": "tr", "as": "row"}, {"match": "td", "as": "cell"}]}`

func rule8Extract(t *testing.T, src string) []string {
	t.Helper()
	prof := head("rule8", `{"root": "doc"}`) + rule8Rules
	doc, err := (&Extractor{Profiles: []*Profile{mustLoad(t, prof)}}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	var cells []string
	for _, b := range blocks(doc) {
		if b.Table != nil {
			for _, row := range b.Table.Rows {
				cells = append(cells, row...)
			}
		}
	}
	return append([]string{brief(blocks(doc))}, cells...)
}

// TestRule8Cell: what stands in a table cell but is not its text (a
// footnote, an image, an attribute note, a comment) is a block of its own
// after the table, in the order of the file; the cell's text is its own
// (go-fast-core's extractor rule 8).
func TestRule8Cell(t *testing.T) {
	got := rule8Extract(t, `<doc><t><tr><td>Cell<fn n="1">Cell note.</fn><img src="a.png"/><x href="f.png"/><!-- c --></td><td>Two</td></tr></t><p>Next.</p></doc>`)
	want := []string{"table:\nfootnote(1):Cell note.\nimage:\nnote:f.png\nnote:c\nparagraph:Next.\n", "Cell", "Two"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// TestRule8Paragraph: a note in a paragraph or a heading, out of line or
// a note rule's element, follows that block, in the order of the file;
// the block keeps the text around it.
func TestRule8Paragraph(t *testing.T) {
	got := rule8Extract(t, `<doc><h>Title<remark>Draft.</remark></h><p>Text<remark>Check.</remark> more<fn n="2">Foot.</fn> end.</p><p>Next.</p></doc>`)
	want := "heading1:Title\nnote:Draft.\nparagraph:Text more end.\nnote:Check.\nfootnote(2):Foot.\nparagraph:Next.\n"
	if got[0] != want {
		t.Errorf("got\n%s\nwant\n%s", got[0], want)
	}
}

// TestRule8Note: in a note, an image and a note follow it, and the note's
// text stays one block.
func TestRule8Note(t *testing.T) {
	got := rule8Extract(t, `<doc><ann><p>Ann text.</p><img src="b.png"/><p>More.</p><fn n="3">Inner.</fn></ann><p>Next.</p></doc>`)
	want := "note:Ann text.\nMore.\nimage:\nfootnote(3):Inner.\nparagraph:Next.\n"
	if got[0] != want {
		t.Errorf("got\n%s\nwant\n%s", got[0], want)
	}
}

// TestRule8NoText: a note in an element that makes no block (an
// out-of-line element with no text of its own, as Canada's MarginalNote
// holding a HistoricalNote) follows what that element would have.
func TestRule8NoText(t *testing.T) {
	got := rule8Extract(t, `<doc><p><mn><fn n="4">Hist.</fn></mn>Title text</p><p>Next.</p></doc>`)
	want := "paragraph:Title text\nfootnote(4):Hist.\nparagraph:Next.\n"
	if got[0] != want {
		t.Errorf("got\n%s\nwant\n%s", got[0], want)
	}
}

// TestRule9Split: a footnote written in a block's text with "split"
// (TEI note, DITA fn, DocBook footnote, JATS fn) follows the paragraph,
// heading or list item it stands in, and does not cut it (go-fast-core's
// rule 9); notes in one block follow it in reading order.
func TestRule9Split(t *testing.T) {
	got := rule8Extract(t, `<doc><h>Head<sfn n="1">On head.</sfn>ing</h>`+
		`<p>One<sfn n="2">First.</sfn> two<sfn n="3">Second.</sfn> three.</p>`+
		`<ul><li>Item<sfn n="4">On item.</sfn> text</li></ul><p>Next.</p></doc>`)
	want := "heading1:Heading\nfootnote(1):On head.\nparagraph:One two three.\nfootnote(2):First.\nfootnote(3):Second.\n" +
		"list_item1:Item text\nfootnote(4):On item.\nparagraph:Next.\n"
	if got[0] != want {
		t.Errorf("got\n%s\nwant\n%s", got[0], want)
	}
}

// TestRule8TableInNote: a table in a note is part of the note's text, as
// lines (blocktext's Lines.AddTable: rows on lines, cells by tabs, a line
// break in a cell a space); the note is not cut, and a footnote in one
// of its cells follows the note.
func TestRule8TableInNote(t *testing.T) {
	got := rule8Extract(t, `<doc><ann><p>Before.</p><t><tr><td>a</td><td>b<p>c</p></td></tr>`+
		`<tr><td>d<fn n="9">Cell note.</fn></td><td>e</td></tr></t>After text.</ann><p>Next.</p></doc>`)
	want := "note:Before.\na\tb c\nd\te\nAfter text.\nfootnote(9):Cell note.\nparagraph:Next.\n"
	if got[0] != want {
		t.Errorf("got\n%q\nwant\n%q", got[0], want)
	}
}
