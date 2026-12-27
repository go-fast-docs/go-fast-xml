// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestPartImageOnly: a part of pictures alone has part.image_only: the
// profile's image rules made at least one image block in it and nothing
// made a block of another kind. An image's alternative text is the
// image's, not text of the part, so the warning is there whether the
// images have alternative text or not, and whatever Options.Images is:
// with ImagesNone too, where the text stands as notes, and where images
// with none leave the part no block (it was part.no_text). A part with
// any other block, and a document with no image, have none; a document
// with no block at all is part.no_text as before.
func TestPartImageOnly(t *testing.T) {
	prof := head("pictures", `{"root": "doc"}`) + `"rules": [
		{"match": "p", "as": "block", "kind": "paragraph"},
		{"match": "cap", "as": "block", "kind": "caption"},
		{"match": "img", "as": "image", "id": {"attr": "src"}, "alt": {"attr": "alt"}},
		{"match": "fig", "as": "image", "id": {"child": "file"}, "alt": {"child": "desc"}},
		{"match": "page", "as": "part", "kind": "chapter"},
		{"match": "/doc", "as": "transparent"}]}`
	const only, none, neither = gofastcore.WarnPartImageOnly, gofastcore.WarnPartNoText, ""
	for _, c := range []struct {
		name, src string
		want      []string // of each part
	}{
		{"with alternative text", `<doc><img src="a.png" alt="A harbour"/><fig><file>b.png</file><desc>A bridge</desc></fig></doc>`, []string{only}},
		{"without alternative text", `<doc><img src="a.png"/><fig><file>b.png</file></fig></doc>`, []string{only}},
		{"with and without", `<doc><img src="a.png"/><img src="b.png" alt="A harbour"/></doc>`, []string{only}},
		{"white space for alternative text", `<doc><img src="a.png" alt="  "/></doc>`, []string{only}},
		{"a caption", `<doc><fig><file>b.png</file><cap>Figure 1</cap></fig></doc>`, []string{neither}},
		{"a paragraph", `<doc><img src="a.png" alt="A harbour"/><p>Text.</p></doc>`, []string{neither}},
		{"a comment", `<doc><img src="a.png"/><!-- said --></doc>`, []string{neither}},
		{"an attribute no rule reads on an element with none", `<doc><img src="a.png"/><u n="note"/></doc>`, []string{neither}},
		{"text alone", `<doc><p>Text.</p></doc>`, []string{neither}},
		{"nothing", `<doc/>`, []string{none}},
		{"parts", `<doc><page><img src="a.png" alt="A harbour"/></page><page><p>Text.</p><img src="b.png"/></page><page><img src="c.png"/></page></doc>`,
			[]string{only, neither, only}},
	} {
		for _, images := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData, gofastcore.ImagesNone} {
			doc := extractWith(t, prof, c.src, &gofastcore.Options{Images: images})
			if len(doc.Parts) != len(c.want) {
				t.Errorf("%s, images %v: %d parts, want %d", c.name, images, len(doc.Parts), len(c.want))
				continue
			}
			for i := range doc.Parts {
				p := &doc.Parts[i]
				got := ""
				for _, code := range []string{only, none} {
					if p.Has(code) {
						got += code + " "
					}
				}
				if got = strings.TrimSpace(got); got != c.want[i] {
					t.Errorf("%s, images %v, part %d: %q, want %q\n%s", c.name, images, i+1, got, c.want[i], brief(p.Blocks))
				}
				for _, w := range p.Warnings {
					if w.Code == only && (w.Severity != gofastcore.SeverityWarning || w.Message != "") {
						t.Errorf("%s: %+v", c.name, w)
					}
				}
			}
		}
	}
}

// TestPartImageOnlyBuiltIn: the same with a built-in profile, a feed
// whose channel has an image and nothing else.
func TestPartImageOnlyBuiltIn(t *testing.T) {
	src := `<rss version="2.0"><channel><image><url>https://example.com/logo.png</url><title>The logo</title></image></channel></rss>`
	for _, images := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData, gofastcore.ImagesNone} {
		doc, err := ExtractBytes(t.Context(), []byte(src), &gofastcore.Options{Images: images})
		if err != nil {
			t.Fatal(err)
		}
		if doc.Metadata.Extra[ExtraProfile] != "feed" || len(doc.Parts) != 1 || !doc.Parts[0].Has(gofastcore.WarnPartImageOnly) || doc.Parts[0].Has(gofastcore.WarnPartNoText) {
			t.Errorf("images %v: %s", images, dump(doc))
		}
	}
}
