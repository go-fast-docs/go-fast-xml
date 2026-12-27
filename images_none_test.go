// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// altNotes returns the notes that keep an image's alternative text: of
// type attribute, native (the attribute notes of generic reading are
// inferred), with no link.
func altNotes(bs []gofastcore.Block) []gofastcore.Block {
	var out []gofastcore.Block
	for _, b := range bs {
		if b.Kind == gofastcore.KindNote && b.Attrs[gofastcore.AttrNoteType] == gofastcore.NoteAttribute && b.Origin == gofastcore.OriginNative {
			out = append(out, b)
		}
	}
	return out
}

// imagesNoneDiffers compares a document read with images and the same
// input read with ImagesNone, part by part: the second must have the
// blocks of the first, in order, each image block replaced by the note
// of its alternative text (the same text, location, marker and Display
// reason; of its Attrs the two of an attribute note, and no key or
// value the image block has not) or, with no alternative text, left
// out, and no other difference; and each part has the same warnings, as
// what is said of a part (part.image_only for one of pictures alone)
// does not depend on the option, but for what cleaning did to the text
// of a document with an image: the image's own (its address) is not
// given, and so not counted; and a string given in two places is counted
// once, in the part where it is first (generic.Cleaned), so that one
// which is the image's address and also a note of a later part is counted
// in the image's part with images and in the later part without (found by
// FuzzProfile: the address of a link, with a control character, around
// an image and kept as a note two parts on). It returns the first
// difference, or "".
func imagesNoneDiffers(on, none *gofastcore.Document) string {
	if len(on.Parts) != len(none.Parts) {
		return fmt.Sprintf("%d parts with images, %d without", len(on.Parts), len(none.Parts))
	}
	image := func(b gofastcore.Block) bool { return b.Kind == gofastcore.KindImage }
	pictured := slices.ContainsFunc(on.Parts, func(p gofastcore.Part) bool { return slices.ContainsFunc(p.Blocks, image) })
	for pi := range on.Parts {
		var want []gofastcore.Block
		for _, b := range on.Parts[pi].Blocks {
			if b.Kind == gofastcore.KindImage && b.Text == "" {
				continue
			}
			want = append(want, b)
		}
		said := func(p *gofastcore.Part) []gofastcore.Warning {
			if !pictured {
				return p.Warnings
			}
			return slices.DeleteFunc(slices.Clone(p.Warnings), func(w gofastcore.Warning) bool {
				return w.Code == gofastcore.WarnTextControlCharactersRemoved || w.Code == gofastcore.WarnTextC1ReadAsWindows1252
			})
		}
		if a, b := said(&on.Parts[pi]), said(&none.Parts[pi]); len(a)+len(b) > 0 && !reflect.DeepEqual(a, b) {
			return fmt.Sprintf("part %d: warnings with images %+v, without %+v", pi+1, a, b)
		}
		got := none.Parts[pi].Blocks
		if len(got) != len(want) {
			return fmt.Sprintf("part %d: %d blocks without images, want %d", pi+1, len(got), len(want))
		}
		for i, w := range want {
			g := got[i]
			if w.Kind == gofastcore.KindImage {
				if g.Kind != gofastcore.KindNote || g.Image != nil || g.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteAttribute || g.Attrs[AttrAttribute] == "" {
					return fmt.Sprintf("part %d block %d: %+v, want the note of the image %+v", pi+1, i, g, w)
				}
				for k, v := range g.Attrs {
					if x, ok := w.Attrs[k]; k != gofastcore.AttrNoteType && k != AttrAttribute && (!ok || x != v) {
						return fmt.Sprintf("part %d block %d: the note has %s=%q, the image block %q", pi+1, i, k, v, x)
					}
				}
				g.Kind, g.Image, g.Attrs = w.Kind, w.Image, w.Attrs
			}
			if !reflect.DeepEqual(g, w) {
				return fmt.Sprintf("part %d block %d: without images %+v, with images %+v", pi+1, i, g, w)
			}
		}
	}
	return ""
}

// TestImagesNoneReadsWhatTheImageRuleReads: with ImagesNone the image's
// rule reads what it reads with images, so that a child element it
// reads for the image (its address, a value of its Attrs) is not read
// again as text, and the blocks are those of a reading with images, the
// image blocks replaced by their notes or left out. Before, the url of
// an RSS image, the image block's Image.ID with images, was a paragraph
// holding the address with ImagesNone, and so was any child an image
// rule's "id" reads.
func TestImagesNoneReadsWhatTheImageRuleReads(t *testing.T) {
	none := &gofastcore.Options{Images: gofastcore.ImagesNone}
	t.Run("feed", func(t *testing.T) {
		src := `<rss version="2.0"><channel><title>Feed</title><description>D.</description>` +
			`<image><url>https://example.com/logo.png</url><title>The logo of the feed</title><link>https://example.com/</link><width>88</width><description>About the logo</description></image>` +
			`<image><url>https://example.com/no-title.png</url><link>https://example.com/</link></image>` +
			`<item><title>One</title><description>Text of one.</description></item></channel></rss>`
		read := func(opts *gofastcore.Options) *gofastcore.Document {
			doc, err := ExtractBytes(context.Background(), []byte(src), opts)
			if err != nil {
				t.Fatal(err)
			}
			if err := doc.Validate(); err != nil {
				t.Fatal(err)
			}
			return doc
		}
		on, off := read(nil), read(none)
		if bad := imagesNoneDiffers(on, off); bad != "" {
			t.Errorf("%s\nwith images:\n%s\nwithout:\n%s", bad, brief(blocks(on)), brief(blocks(off)))
		}
		text := off.Text()
		for _, s := range []string{"logo.png", "no-title.png", "88", "About the logo"} {
			if strings.Contains(text, s) {
				t.Errorf("%q, a value of the image, is in the text with ImagesNone:\n%s", s, brief(blocks(off)))
			}
		}
		if n := strings.Count(text, "The logo of the feed"); n != 1 {
			t.Errorf("the alternative text is %d times in the text", n)
		}
	})
	t.Run("profile", func(t *testing.T) {
		prof := head("claims", `{"root": "doc"}`) + `"rules": [
			{"match": "p", "as": "block", "kind": "paragraph"},
			{"match": "sec", "as": "transparent", "attrs": {"x.sec": {"attr": "n"}}, "mark": {"x.in": {"attr": "n"}}},
			{"match": "lab", "as": "label"},
			{"match": "figure", "as": "image", "id": {"child": "file"}, "alt": {"child": "desc"}, "anchor": {"attr": "id"},
				"attrs": {"x.size": {"child": "size"}, "x.kind": {"attr": "kind"}}},
			{"match": "cap", "as": "block", "kind": "caption"},
			{"match": "/doc", "as": "transparent"}]}`
		src := `<doc><p>Text.</p>` +
			`<sec n="1"><figure id="f1" kind="photo"><cap>Cap 1</cap><size>10x20</size><file>a.png</file><desc>A harbour</desc></figure><p>After one.</p></sec>` +
			`<sec n="2"><figure id="f2" kind="map"><file>b.png</file><size>30x40</size></figure><p>After two.</p></sec>` +
			`<sec n="3"><lab>3.</lab><figure><desc>A bridge</desc><file>c.png</file></figure><p>End.</p></sec></doc>`
		on, off := extractWith(t, prof, src, nil), extractWith(t, prof, src, none)
		wantBrief(t, on, "paragraph:Text.\nimage:A harbour\ncaption:Cap 1\nparagraph:After one.\nimage:\nparagraph:After two.\nparagraph:3.\nimage:A bridge\nparagraph:End.\n")
		wantBrief(t, off, "paragraph:Text.\nnote:A harbour\ncaption:Cap 1\nparagraph:After one.\nparagraph:After two.\nparagraph:3.\nnote:A bridge\nparagraph:End.\n")
		if bad := imagesNoneDiffers(on, off); bad != "" {
			t.Errorf("%s\n%s", bad, dump(off))
		}
		n := blocks(off)[1]
		if n.Attrs["x.size"] != "" || n.Attrs["x.kind"] != "" || n.Attrs["x.sec"] != "1" || n.Attrs["x.in"] != "1" || n.Attrs[AttrAttribute] != "desc" || n.Loc.Anchor != "f1" {
			t.Errorf("note %+v", n)
		}
	})
}

// TestImagesNoneKeepsAlternativeText: with Options.Images = ImagesNone
// there is no image block, and an image's alternative text is a note of
// type attribute where the image stood, with the name the rule's "alt"
// reads in "attribute" (go-fast-core's documentation, The model and Options).
// Before, the text read from an attribute was lost, and the text read
// from a child was a paragraph of generic reading, after the blocks of
// the image's other children. With images on nothing changes.
func TestImagesNoneKeepsAlternativeText(t *testing.T) {
	prof := head("alt", `{"root": "doc"}`) + `"rules": [
		{"match": "p", "as": "block", "kind": "paragraph"},
		{"match": "Image", "as": "image", "id": {"attr": "ref"}, "alt": {"child": "TexteDeRemplacement"}, "anchor": {"attr": "id"}, "attrs": {"sp.format": {"attr": "format"}}},
		{"match": "img", "as": "image", "id": {"attr": "src"}, "alt": {"attr": "alt"}},
		{"match": "Legende", "as": "block", "kind": "caption"},
		{"match": "table", "as": "table", "model": "rows"}, {"match": "tr", "as": "row"}, {"match": "td", "as": "cell"},
		{"match": "ann", "as": "note", "type": "comment"},
		{"match": "/doc", "as": "transparent"}]}`
	src := `<doc><p>See.</p>` +
		// The text in a child, after another child that makes a block.
		`<Image ref="I1" format="png" id="i1"><Legende>Cap</Legende><TexteDeRemplacement>Alt text</TexteDeRemplacement><Legende>Cap2</Legende></Image>` +
		// The text in an attribute, the image inside a paragraph.
		`<p>a <img src="s" alt="A"/> b</p>` +
		// No alternative text, and an empty one: no note.
		`<Image ref="I2"><Legende>Cap3</Legende></Image><img src="t"/><img src="u" alt=""/><Image ref="I3"><TexteDeRemplacement> </TexteDeRemplacement></Image>` +
		// In a cell: after the table, as the image block is (rule 8).
		`<table><tr><td>c1 <Image ref="I4"><Legende>Cap4</Legende><TexteDeRemplacement>Alt4</TexteDeRemplacement></Image></td><td><img src="v" alt="A5"/></td></tr></table>` +
		// In a note: after the note, whose text stays one block.
		`<ann><p>Ann text.</p><Image ref="I5"><Legende>Cap6</Legende><TexteDeRemplacement>Alt6</TexteDeRemplacement></Image></ann>` +
		`<p>End.</p></doc>`

	const withImages = "paragraph:See.\nimage:Alt text\ncaption:Cap\ncaption:Cap2\nparagraph:a\nimage:A\nparagraph:b\n" +
		"image:\ncaption:Cap3\nimage:\nimage:\nimage:\ntable:\nimage:Alt4\nimage:A5\nnote:Ann text.\nimage:Alt6\ncaption:Cap6\nparagraph:End.\n"
	on := extractWith(t, prof, src, nil)
	wantBrief(t, on, withImages)
	if got := altNotes(blocks(on)); len(got) != 0 {
		t.Errorf("with images, %d notes of alternative text", len(got))
	}
	if b := blocks(on)[1]; b.Attrs["sp.format"] != "png" || b.Loc.Anchor != "i1" || b.Image.ID != "I1" {
		t.Errorf("image block %+v", b)
	}

	none := extractWith(t, prof, src, &gofastcore.Options{Images: gofastcore.ImagesNone})
	wantBrief(t, none, "paragraph:See.\nnote:Alt text\ncaption:Cap\ncaption:Cap2\nparagraph:a\nnote:A\nparagraph:b\n"+
		"caption:Cap3\ntable:\nnote:Alt4\nnote:A5\nnote:Ann text.\nnote:Alt6\ncaption:Cap6\nparagraph:End.\n")
	// Each note is where its image block is with images on: the same
	// location and anchor; it has the type and the attribute's name, and
	// nothing of what the image's own "attrs" say of the image.
	var images []gofastcore.Block
	for _, b := range blocks(on) {
		if b.Kind == gofastcore.KindImage && b.Text != "" {
			images = append(images, b)
		}
	}
	notes := altNotes(blocks(none))
	names := []string{"TexteDeRemplacement", "alt", "TexteDeRemplacement", "alt", "TexteDeRemplacement"}
	if len(notes) != len(images) || len(notes) != len(names) {
		t.Fatalf("%d notes for %d images with alternative text\n%s", len(notes), len(images), dump(none))
	}
	for i, n := range notes {
		im := images[i]
		if n.Text != im.Text || n.Loc != im.Loc || n.Attrs[AttrAttribute] != names[i] || len(n.Attrs) != 2 || n.Image != nil || n.Display != 0 {
			t.Errorf("note %d: %+v\nfor the image %+v", i, n, im)
		}
	}
	if notes[0].Loc.Anchor != "i1" || notes[0].Loc.Offset != int64(strings.Index(src, "<Image")) || notes[0].Loc.Length != int64(strings.Index(src, "</Image>")+len("</Image>")-strings.Index(src, "<Image")) {
		t.Errorf("first note's location %+v", notes[0].Loc)
	}
	for _, b := range blocks(none) {
		if b.Kind == gofastcore.KindImage {
			t.Errorf("an image block with ImagesNone: %+v", b)
		}
	}
	for _, text := range []string{"Alt text", "Alt4", "A5", "Alt6"} {
		if n := strings.Count(none.Text(), text); n != 1 {
			t.Errorf("%q is in the text %d times", text, n)
		}
	}
	// The notes are in Markdown, as every attribute note is.
	if md := none.Markdown(); !strings.Contains(md, "Alt text") || strings.Contains(md, "![") {
		t.Errorf("markdown %q", md)
	}
}

// TestImagesNoneNoteKeepsDisplay: the note carries the Display reason
// the image block carries with images on, the one the image's own rule
// reads ("display") and the one of an element around it; an image with
// no reason gives a note with none. An alternative text of white space
// alone gives no note.
func TestImagesNoneNoteKeepsDisplay(t *testing.T) {
	prof := head("altdisplay", `{"root": "doc"}`) + `"rules": [
		{"match": "p", "as": "block", "kind": "paragraph"},
		{"match": "img", "as": "image", "id": {"attr": "src"}, "alt": {"attr": "alt"}, "display": {"attr": "hidden", "in": ["yes"], "reason": "hidden"}},
		{"match": "fig", "as": "image", "id": {"attr": "src"}, "alt": {"child": "desc"}},
		{"match": "off", "as": "transparent", "display": {"attr": "h", "in": ["1"], "reason": "hidden"}},
		{"match": "/doc", "as": "transparent"}]}`
	src := `<doc><p>Text.</p><img src="a" alt="Own reason" hidden="yes"/><img src="b" alt="Shown"/><img src="s" alt="  "/>` +
		`<off h="1"><img src="c" alt="Around, attribute"/><fig src="d"><desc>Around, child</desc></fig></off><p>End.</p></doc>`
	on := extractWith(t, prof, src, nil)
	none := extractWith(t, prof, src, &gofastcore.Options{Images: gofastcore.ImagesNone})
	wantBrief(t, on, "paragraph:Text.\nimage:Own reason\nimage:Shown\nimage:\nimage:Around, attribute\nimage:Around, child\nparagraph:End.\n")
	wantBrief(t, none, "paragraph:Text.\nnote:Own reason\nnote:Shown\nnote:Around, attribute\nnote:Around, child\nparagraph:End.\n")
	var images []gofastcore.Block
	for _, b := range blocks(on) {
		if b.Kind == gofastcore.KindImage && b.Text != "" {
			images = append(images, b)
		}
	}
	notes := altNotes(blocks(none))
	want := []gofastcore.Display{gofastcore.DisplayHidden, 0, gofastcore.DisplayHidden, gofastcore.DisplayHidden}
	if len(notes) != len(want) || len(images) != len(want) {
		t.Fatalf("%d notes, %d images with alternative text, want %d\n%s", len(notes), len(images), len(want), dump(none))
	}
	for i, n := range notes {
		if n.Display != want[i] || images[i].Display != want[i] || n.Loc != images[i].Loc || n.Text != images[i].Text || len(n.Attrs) != 2 {
			t.Errorf("note %d: display %v, the image block's %v, want %v\n%+v", i, n.Display, images[i].Display, want[i], n)
		}
	}
}

// TestImagesNoneBuiltInProfiles: each built-in profile that reads an
// image's alternative text gives it, with ImagesNone, as an attribute
// note named as the format names it, where the image block is with
// images on, once.
func TestImagesNoneBuiltInProfiles(t *testing.T) {
	cases := []struct{ profile, name, alt, src string }{
		{"jats", "alt-text", "A chart of results", `<article article-type="research-article" xmlns:xlink="http://www.w3.org/1999/xlink"><body><p>Text.</p>` +
			`<fig id="f1"><label>Figure 1</label><caption><p>Cap.</p></caption><graphic xlink:href="f1.png"><alt-text>A chart of results</alt-text></graphic></fig></body></article>`},
		{"dita", "alt", "A wiring diagram", `<topic id="t" xmlns:ditaarch="http://dita.oasis-open.org/architecture/2005/" ditaarch:DITAArchVersion="1.3"><title>T</title>` +
			`<body><p>Text.</p><image href="a.png"><alt>A wiring diagram</alt></image></body></topic>`},
		{"nitf", "alternate-text", "A photo of the port", `<nitf><body><body.content><p>Text.</p>` +
			`<media media-type="image"><media-reference source="a.jpg" alternate-text="A photo of the port"/><media-caption>Cap.</media-caption></media></body.content></body></nitf>`},
		{"nitf", "alt", "An inline picture", `<nitf><body><body.content><p>Text.</p><p><img source="b.jpg" alt="An inline picture"/></p></body.content></body></nitf>`},
		{"newsml-g2", "alternate-text", "A photo of the port", `<newsItem xmlns="http://iptc.org/std/nar/2006-10-01/"><contentSet><inlineXML><nitf xmlns="http://iptc.org/std/NITF/2006-10-18/"><body><body.content><p>Text.</p>` +
			`<media media-type="image"><media-reference source="a.jpg" alternate-text="A photo of the port"/></media></body.content></body></nitf></inlineXML></contentSet></newsItem>`},
		{"akn", "alt", "The seal of the state", `<akomaNtoso xmlns="http://docs.oasis-open.org/legaldocml/ns/akn/3.0"><act><body><paragraph eId="para_1"><content>` +
			`<p>Text.</p><p><img src="seal.png" alt="The seal of the state"/></p></content></paragraph></body></act></akomaNtoso>`},
		{"clml", "Description", "A form to fill in", `<Legislation xmlns="http://www.legislation.gov.uk/namespaces/legislation"><Primary><Body><P1group><Title>T</Title><P1><Pnumber>1</Pnumber><P1para><Text>Text.</Text>` +
			`<Figure><Image ResourceRef="r00001" Description="A form to fill in"/></Figure></P1para></P1></P1group></Body></Primary></Legislation>`},
		{"cda", "caption", "Chest X-ray", `<ClinicalDocument xmlns="urn:hl7-org:v3"><component><structuredBody><component><section><title>T</title><text><paragraph>Text.</paragraph>` +
			`<renderMultiMedia referencedObject="MM1"><caption>Chest X-ray</caption></renderMultiMedia></text></section></component></structuredBody></component></ClinicalDocument>`},
		{"feed", "title", "The logo of the feed", `<rss version="2.0"><channel><title>Feed</title><description>D.</description>` +
			`<image><url>https://example.com/logo.png</url><title>The logo of the feed</title><link>https://example.com/</link></image></channel></rss>`},
		{"patent", "alt", "embedded image", `<us-patent-grant><description id="d"><p id="p1" num="0001">Text.</p></description>` +
			`<drawings id="DRAWINGS"><figure id="Fig-1" num="00001"><img id="EMI-D1" he="100mm" wi="80mm" file="US1-D1.TIF" alt="embedded image" img-content="drawing" img-format="tif"/></figure></drawings></us-patent-grant>`},
		{"service-public", "TexteDeRemplacement", "Une carte de France", `<Publication><Texte><Paragraphe>Texte.</Paragraphe>` +
			`<Image LienPublication="R1" format="png"><Legende>Une carte.</Legende><TexteDeRemplacement>Une carte de France</TexteDeRemplacement></Image></Texte></Publication>`},
	}
	for _, c := range cases {
		t.Run(c.profile+"/"+c.name, func(t *testing.T) {
			read := func(opts *gofastcore.Options) *gofastcore.Document {
				doc, err := ExtractBytes(context.Background(), []byte(c.src), opts)
				if err != nil {
					t.Fatal(err)
				}
				if err := doc.Validate(); err != nil {
					t.Fatalf("Validate: %v\n%s", err, dump(doc))
				}
				if got := doc.Metadata.Extra[ExtraProfile]; got != c.profile {
					t.Fatalf("read with the profile %q, want %q", got, c.profile)
				}
				return doc
			}
			on, none := read(nil), read(&gofastcore.Options{Images: gofastcore.ImagesNone})
			var image *gofastcore.Block
			for _, b := range blocks(on) {
				if b.Kind == gofastcore.KindImage && b.Text == c.alt {
					if image != nil {
						t.Fatalf("two image blocks\n%s", dump(on))
					}
					image = &b
				}
			}
			if image == nil || len(altNotes(blocks(on))) != 0 {
				t.Fatalf("with images: no image block with the text %q, or a note of it\n%s", c.alt, dump(on))
			}
			var notes []gofastcore.Block
			for _, b := range blocks(none) {
				if b.Kind == gofastcore.KindImage {
					t.Errorf("an image block with ImagesNone: %+v", b)
				}
				if b.Text == c.alt {
					notes = append(notes, b)
				}
			}
			if len(notes) != 1 {
				t.Fatalf("%d blocks with the text %q, want 1\n%s", len(notes), c.alt, dump(none))
			}
			n := notes[0]
			if n.Kind != gofastcore.KindNote || n.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteAttribute || n.Attrs[AttrAttribute] != c.name ||
				n.Origin != gofastcore.OriginNative || n.Loc != image.Loc || n.Attrs[AttrAnchorParent] != image.Attrs[AttrAnchorParent] {
				t.Errorf("note %+v\nfor the image %+v", n, *image)
			}
			if got := strings.Count(none.Text(), c.alt); got != 1 {
				t.Errorf("the text is %d times in Text()", got)
			}
		})
	}
}

// TestImagesNoneWhereTheTextIsABlock: DocBook's alt and textobject and
// TEI's figDesc are paragraphs of their own with images on (their
// profiles give the image block no text), so ImagesNone leaves them as
// they are and adds no note.
func TestImagesNoneWhereTheTextIsABlock(t *testing.T) {
	cases := []struct {
		profile, src string
		texts        []string
	}{
		{"docbook", `<article xmlns="http://docbook.org/ns/docbook" version="5.0"><title>T</title><para>Text.</para>` +
			`<mediaobject><alt>A short description</alt><imageobject><imagedata fileref="a.png"/></imageobject><textobject><para>A long description</para></textobject></mediaobject></article>`,
			[]string{"A short description", "A long description"}},
		{"tei", `<TEI xmlns="http://www.tei-c.org/ns/1.0"><teiHeader><fileDesc><titleStmt><title>T</title></titleStmt></fileDesc></teiHeader><text><body><p>Text.</p>` +
			`<figure><graphic url="a.png"/><figDesc>A drawing of a ship</figDesc></figure></body></text></TEI>`,
			[]string{"A drawing of a ship"}},
	}
	for _, c := range cases {
		t.Run(c.profile, func(t *testing.T) {
			read := func(opts *gofastcore.Options) []gofastcore.Block {
				doc, err := ExtractBytes(context.Background(), []byte(c.src), opts)
				if err != nil {
					t.Fatal(err)
				}
				if err := doc.Validate(); err != nil {
					t.Fatalf("Validate: %v\n%s", err, dump(doc))
				}
				if got := doc.Metadata.Extra[ExtraProfile]; got != c.profile {
					t.Fatalf("read with the profile %q, want %q", got, c.profile)
				}
				return blocks(doc)
			}
			on, none := read(nil), read(&gofastcore.Options{Images: gofastcore.ImagesNone})
			images := 0
			var rest []gofastcore.Block
			for _, b := range on {
				if b.Kind == gofastcore.KindImage {
					images++
					if b.Text != "" {
						t.Errorf("image block with text: %+v", b)
					}
					continue
				}
				rest = append(rest, b)
			}
			if images != 1 {
				t.Fatalf("%d image blocks with images on", images)
			}
			if got, want := brief(none), brief(rest); got != want {
				t.Errorf("with ImagesNone:\n%s\nwith images, the image block aside:\n%s", got, want)
			}
			for _, text := range c.texts {
				if !strings.Contains(brief(none), "paragraph:"+text+"\n") {
					t.Errorf("no paragraph %q with ImagesNone:\n%s", text, brief(none))
				}
			}
			if len(altNotes(none)) != 0 {
				t.Errorf("a note of alternative text:\n%s", brief(none))
			}
		})
	}
}
