// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestProfileInlineSpace checks the inline "space" key: the fields of a
// name or a citation written with no white space between them are set
// off from each other by one space, in a block, in a metadata value and
// in a value read from a child; white space the source has is not
// doubled; text next to a field stays as written ("2010 On x.", "(2011)");
// spans cover the element's text only.
func TestProfileInlineSpace(t *testing.T) {
	prof := head("space", `{"root": "doc"}`) + `"rules": [
		{"match": "/doc", "as": "transparent"},
		{"match": "contrib/name", "as": "metadata", "field": "author"},
		{"match": "contrib", "as": "block", "kind": "paragraph"},
		{"match": "surname", "as": "inline", "space": true},
		{"match": "given", "as": "inline", "space": true},
		{"match": "ref", "as": "block", "kind": "footnote", "attrs": {"x.first": {"child": "first"}}},
		{"match": "year", "as": "inline", "space": true, "style": "bold"},
		{"match": "title", "as": "inline", "space": true},
		{"match": "b", "as": "inline", "style": "bold"}]}`
	src := `<doc><contrib><name><surname>Krusche</surname><given>Adele</given></name>1</contrib>` +
		`<ref><first><surname>Lee</surname><given>K</given></first><surname>Smith</surname><given>J</given><year>2010</year><title>On <b>x</b></title>.</ref>` +
		`<ref><surname>Roe</surname> <given>P</given> (<year>2011</year>)</ref></doc>`
	doc := extractWith(t, prof, src, &gofastcore.Options{Spans: true})
	wantBrief(t, doc, "paragraph:1\nfootnote:Smith J 2010 On x.\nfootnote:Roe P (2011)\n")
	if got := strings.Join(doc.Metadata.Authors, "|"); got != "Krusche Adele" {
		t.Errorf("authors %q", got)
	}
	bs := blocks(doc)
	if bs[1].Attrs["x.first"] != "Lee K" {
		t.Errorf("child value %v", bs[1].Attrs)
	}
	if sp := bs[1].Spans; len(sp) != 2 || bs[1].Text[sp[0].Start:sp[0].End] != "2010" || bs[1].Text[sp[1].Start:sp[1].End] != "x" {
		t.Errorf("spans %+v", sp)
	}
	if _, err := LoadProfile(strings.NewReader(head("bad", `{"root": "doc"}`) + `"rules": [{"match": "a", "as": "inline", "space": "yes"}]}`)); err == nil {
		t.Error("space must be true, false or \"always\"")
	}
	if _, err := LoadProfile(strings.NewReader(head("bad", `{"root": "doc"}`) + `"rules": [{"match": "a", "as": "block", "kind": "paragraph", "space": true}]}`)); err == nil {
		t.Error("space is for inline rules only")
	}
}

// TestProfileInlineSpaceModes checks the two values of "space". true
// sets an element off from an element next to it only: text that touches
// it stays as written, so no space is added before the full stop or
// inside the brackets of a citation, and none between a word and the
// element that follows it. "always" holds a space on both sides whatever
// is there, for an element that stands for a gap (a form's blank) or
// writes a value of its own (TestInlineValue has that one).
func TestProfileInlineSpaceModes(t *testing.T) {
	prof := head("space", `{"root": "doc"}`) + `"rules": [
		{"match": "/doc", "as": "transparent"},
		{"match": "p", "as": "block", "kind": "paragraph"},
		{"match": "a", "as": "inline", "space": true},
		{"match": "b", "as": "inline", "space": true},
		{"match": "off", "as": "inline", "space": false},
		{"match": "g", "as": "inline"},
		{"match": "blank", "as": "inline", "space": "always"}]}`
	for _, c := range []struct{ src, want string }{
		// Next to an element: set off, whichever of the two has the rule.
		{`<p><a>one</a><b>two</b></p>`, "one two"},
		{`<p><a>one</a><g>two</g><a>three</a></p>`, "one two three"},
		{`<p><g><a>one</a></g><g><a>two</a></g></p>`, "one two"},
		{`<p><a>one</a><a/><a>two</a></p>`, "one two"},
		// Next to text: as written.
		{`<p>(<a>one</a>)</p>`, "(one)"},
		{`<p><a>one</a>, <b>two</b>.</p>`, "one, two."},
		{`<p>l'<a>un</a>e</p>`, "l'une"},
		{`<p>x<a>one</a><b>two</b>y</p>`, "xone twoy"},
		{`<p>x<g><a>one</a></g>y</p>`, "xoney"},
		// White space the file has is not doubled.
		{`<p><a>one</a> <b>two</b></p>`, "one two"},
		{"<p><a>one</a>\n  <b>two</b></p>", "one two"},
		// No rule, or "space": false: as written.
		{`<p><g>one</g><g>two</g><off>three</off></p>`, "onetwothree"},
		// "always": a space on both sides, text included; none at the
		// block's ends.
		{`<p>this<blank/>day of<blank/>, 19<blank/>.</p>`, "this day of , 19 ."},
		{`<p><blank/>x<blank/></p>`, "x"},
		{`<p>x<blank>y</blank>z <blank>w</blank> v</p>`, "x y z w v"},
	} {
		doc := extractWith(t, prof, `<doc>`+c.src+`</doc>`, nil)
		if bs := blocks(doc); len(bs) != 1 || bs[0].Text != c.want {
			got := "no block"
			if len(bs) > 0 {
				got = bs[0].Text
			}
			t.Errorf("%s\n got %q\nwant %q", c.src, got, c.want)
		}
	}
}

// TestBuiltinSpaceRules checks the built-in rules whose "space" value
// matters: a byline's title and a form's blank keep their space next to
// text, a collaboration's member list is set off from its name, and the
// items of a menu path or a key combination, and an addition next to a
// deletion, are no longer run together.
func TestBuiltinSpaceRules(t *testing.T) {
	text := func(name, src string) string {
		var sb strings.Builder
		for _, b := range blocks(rfBuiltin(t, src, name)) {
			sb.WriteString(b.Text + "|")
		}
		return sb.String()
	}
	for _, c := range []struct{ name, src, want string }{
		{"nitf", `<nitf><body><body.head><byline>By BERNARD CONDON<byttl>AP Business Writer</byttl></byline></body.head><body.content><p>Text.</p></body.content></body></nitf>`,
			"By BERNARD CONDON AP Business Writer|Text.|"},
		{"canada-laws", `<Regulation xmlns:lims="http://justice.gc.ca/lims"><Body><Section><Label>1</Label><Text>Dated this<Leader leader="solid" length="3pc"/>day the<LeaderRightJustified leader="solid"/>day of 19<Leader leader="solid"/>.</Text></Section></Body></Regulation>`,
			"Dated this day the day of 19 .|"},
		{"jats", `<article article-type="research-article" dtd-version="1.2"><front><article-meta><title-group><article-title>T</article-title></title-group></article-meta></front><body><p>A</p></body><back><ref-list><ref id="r1"><mixed-citation><collab>The Group<contrib-group><contrib><name><surname>Roe</surname><given-names>P</given-names></name></contrib></contrib-group></collab> (<year>2011</year>). <article-title>On x</article-title>.</mixed-citation></ref></ref-list></back></article>`,
			"T|A|The Group\nRoe P\n(2011). On x.|"},
		{"docbook", `<article xmlns="http://docbook.org/ns/docbook" version="5.0"><title>T</title><para>Press <keycombo><keycap>Ctrl</keycap><keycap>C</keycap></keycombo>, then <menuchoice><guimenu>Fichier</guimenu><guimenuitem>Ouvrir</guimenuitem></menuchoice>; the <guibutton>OK</guibutton>button.</para></article>`,
			"T|Press Ctrl C, then Fichier Ouvrir; the OKbutton.|"},
		{"dita", `<topic id="t"><title>T</title><body><p>Choose <menucascade><uicontrol>File</uicontrol><uicontrol>Open</uicontrol></menucascade>.</p></body></topic>`,
			"T|Choose File Open.|"},
		{"tei", `<TEI xmlns="http://www.tei-c.org/ns/1.0"><teiHeader><fileDesc><titleStmt><title>T</title></titleStmt><publicationStmt><p>x</p></publicationStmt><sourceDesc><p>x</p></sourceDesc></fileDesc></teiHeader><text><body><p>He <del>went</del><add>came</add> home, un<del>til</del>.</p></body></text></TEI>`,
			"|He went came home, until.|"},
	} {
		if got := text(c.name, c.src); !strings.Contains(got, c.want) {
			t.Errorf("%s\n got %q\nwant to contain %q", c.name, got, c.want)
		}
	}
}
