// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestAttributeNotesCarryDisplay: an attribute note has no Display
// reason of its own and carries the reasons the file declares for the
// element its attribute is on, by a profile's "display" rule on that
// element or on one around it, as a block of the element's content
// does (go-fast-core's documentation, note types). The engine sets none of
// its own on the note. Every
// attribute note profile reading gives is read here: of an element with
// no rule, standing alone and inside a block, a list item, a cell, a
// note written inside a sentence, a block that splits the one it is in
// and a block inside an item or a cell; a "note" rule of type attribute
// that reads an attribute; the "title" of an inline rule; a section's
// value that found no block (in a profile with a "document" rule). All
// but two did before: the notes inside a block with a "display" that
// stands in a cell, whose text is the cell's (see
// TestDisplayOfAnElementTakenIntoText). The note of an image with
// ImagesNone is in
// TestImagesNoneNoteKeepsDisplay; generic reading, with no profile, has
// no "display" rule and sets no reason.
func TestAttributeNotesCarryDisplay(t *testing.T) {
	prof := head("notedisplay", `{"root": "doc"}`) + `"rules": [
		{"match": "p", "as": "block", "kind": "paragraph", "display": {"attr": "ink", "in": ["none"], "reason": "no_ink"}},
		{"match": "off", "as": "transparent", "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "a", "as": "inline", "link": {"attr": "href"}, "title": {"attr": "title"}},
		{"match": "sec", "as": "section", "attrs": {"x.kind": {"attr": "kind"}}, "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "l", "as": "list"},
		{"match": "li", "as": "item", "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "t", "as": "table"},
		{"match": "r", "as": "row", "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "c", "as": "cell", "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "d", "as": "document", "media_type": "text/html"},
		{"match": "fn", "as": "note", "type": "comment", "out_of_line": true, "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "box", "as": "block", "kind": "paragraph", "split": true, "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "n", "as": "note", "type": "attribute", "value": {"attr": "v"}, "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "q", "as": "block", "kind": "paragraph", "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "/doc", "as": "transparent"}]}`
	src := `<doc>` +
		`<u n="alone shown"/>` +
		`<off h="1"><u n="alone hidden"/><p>In <u n="inline hidden">hidden</u> text.</p></off>` +
		`<p>Shown <u n="inline shown">text</u>.</p>` +
		`<p ink="none">Not inked <u n="inline no ink">text</u> <a href="x" title="title no ink">link</a>.</p>` +
		`<off h="1"><p>A <a href="x" title="title hidden">link</a>.</p><p ink="none">B <u n="both">w</u>.</p></off>` +
		`<p>A <a href="y" title="title shown">link</a>.</p>` +
		`<l><li h="1">Item <u n="item hidden">x</u></li><li>Item <u n="item shown">y</u></li></l>` +
		`<t><r><c h="1">one <u n="cell hidden">x</u></c><c>two <u n="cell shown">y</u></c></r>` +
		`<r h="1"><c>three <u n="row hidden">x</u></c><c>four</c></r></t>` +
		`<p>Outer<fn h="1">note <u n="out of line hidden">x</u></fn></p><p>Other<fn>note <u n="out of line shown">y</u></fn></p>` +
		`<p>Outer <box h="1">box <u n="split hidden">x</u></box> more <u n="after split">z</u>.</p>` +
		`<l><li>Item <q h="1">inner <u n="block in item hidden">x</u></q></li></l>` +
		`<t><r><c><q h="1">inner <u n="block in cell hidden">x</u> <a href="x" title="title in cell hidden">link</a></q></c><c>four</c></r></t>` +
		`<n v="rule hidden" h="1"/><n v="rule shown"/><off h="1"><n v="rule in hidden"/></off>` +
		`<sec h="1" kind="waiting hidden"></sec>` +
		`<sec kind="waiting shown"></sec>` +
		`</doc>`
	const hid, ink = gofastcore.DisplayHidden, gofastcore.DisplayNoInk
	want := map[string]gofastcore.Display{
		"alone shown": 0, "alone hidden": hid, "inline hidden": hid, "inline shown": 0,
		"inline no ink": ink, "title no ink": ink, "title hidden": hid, "both": hid | ink, "title shown": 0,
		"item hidden": hid, "item shown": 0, "cell hidden": hid, "cell shown": 0, "row hidden": hid,
		"out of line hidden": hid, "out of line shown": 0, "split hidden": hid, "after split": 0,
		"block in item hidden": hid, "block in cell hidden": hid, "title in cell hidden": hid,
		"rule hidden": hid, "rule shown": 0, "rule in hidden": hid,
		"waiting hidden": hid, "waiting shown": 0,
	}
	for _, opts := range []*gofastcore.Options{nil, {Spans: true}, {Images: gofastcore.ImagesNone}} {
		doc := extractWith(t, prof, src, opts)
		seen := 0
		for _, b := range blocks(doc) {
			if b.Kind != gofastcore.KindNote || b.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteAttribute {
				continue
			}
			d, ok := want[b.Text]
			if !ok {
				t.Errorf("an attribute note not looked for: %+v", b)
				continue
			}
			seen++
			if b.Display != d {
				t.Errorf("the note %q has the Display reason %v, want %v", b.Text, b.Display, d)
			}
		}
		if seen != len(want) {
			t.Errorf("%d attribute notes, want %d\n%s", seen, len(want), dump(doc))
		}
	}
}

// TestDisplayOfAnElementTakenIntoText: an element with a "display" that
// is taken into the text of the block it stands in (a paragraph in a
// cell, a paragraph in a paragraph) makes no block of its own, and its
// text is in a block that says nothing of it; what stands inside it as
// blocks of their own carries what it declares: the attribute notes (an
// element with no rule, a link's title), and an image or a note written
// there. Before, none of them did: the rule's "display" was not read.
func TestDisplayOfAnElementTakenIntoText(t *testing.T) {
	prof := head("nesteddisplay", `{"root": "doc"}`) + `"rules": [
		{"match": "p", "as": "block", "kind": "paragraph"},
		{"match": "t", "as": "table"}, {"match": "r", "as": "row"}, {"match": "c", "as": "cell"},
		{"match": "a", "as": "inline", "link": {"attr": "href"}, "title": {"attr": "title"}},
		{"match": "img", "as": "image", "id": {"attr": "src"}, "alt": {"attr": "alt"}},
		{"match": "fn", "as": "note", "type": "comment", "out_of_line": true},
		{"match": "q", "as": "block", "kind": "paragraph", "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "/doc", "as": "transparent"}]}`
	src := `<doc><t><r><c><q h="1">inner <u n="attribute in cell">x</u> <a href="x" title="title in cell">link</a><img src="a" alt="image in cell"/><fn>note in cell</fn></q></c>` +
		`<c><q>shown <u n="shown in cell">x</u></q></c></r></t>` +
		`<p>Outer<q h="1">inner <u n="attribute in paragraph">x</u><fn>note in paragraph</fn></q></p></doc>`
	const hid = gofastcore.DisplayHidden
	want := map[string]gofastcore.Display{"attribute in cell": hid, "title in cell": hid, "image in cell": hid, "note in cell": hid,
		"shown in cell": 0, "attribute in paragraph": hid, "note in paragraph": hid}
	for _, images := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesNone} {
		seen := 0
		for _, b := range blocks(extractWith(t, prof, src, &gofastcore.Options{Images: images})) {
			d, ok := want[b.Text]
			switch {
			case ok:
				seen++
				if b.Display != d {
					t.Errorf("images %v: %s %q has the Display reason %v, want %v", images, b.Kind, b.Text, b.Display, d)
				}
			case b.Display != 0:
				t.Errorf("images %v: %s %q has the Display reason %v, want none", images, b.Kind, b.Text, b.Display)
			}
		}
		if seen != len(want) {
			t.Errorf("images %v: %d of the %d blocks looked for", images, seen, len(want))
		}
	}
}
