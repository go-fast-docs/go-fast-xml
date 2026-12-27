// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
)

// TestAmplification checks that an XML file that stands for far more
// than its bytes costs memory by the limit it is read under: internal
// entities that refer to each other, or are referred to many times,
// expand to gigabytes, as text, as markup, and as the base64 of
// attachments or the content of embedded documents the profiles hand on.
// Entity expansion is bounded by Limits.MaxDecodedBytes (and by
// EntityExpansionBase plus EntityExpansionRatio times the input), so
// each case reads its input under that limit. Most inputs are a few
// megabytes, so that the limit, not the bound by the input's size, is
// what stops them.
func TestAmplification(t *testing.T) {
	if testing.Short() {
		t.Skip("inputs of a few megabytes, read eight times")
	}

	// The billion laughs, as TestBillionLaughs reads it, which checks its
	// text: ten entities, each ten references to the one before, in an
	// attribute and in the content: 3 GB each. The input is small: the
	// bound by its size (EntityExpansionBase) stops it before the limit.
	laughs := lolDoc(9, 10)

	// One entity of 64 KiB referenced a million times: 64 GiB.
	quadratic := entityRefs(strings.Repeat("x", 64<<10), "<r>", "&e;", 1_000_000, "</r>")

	// Entities whose replacement is markup, read as markup: an entity of
	// 2 MiB of paragraphs, then four entities of ten references to the
	// one before: 20 GiB of paragraphs.
	para := "<p>lorem ipsum dolor sit amet</p>"
	paragraphs := markupLaughs(strings.Repeat(para, 2<<20/len(para)), 4, "<doc>", "</doc>")

	// The same with elements nested 600 deep, past MaxDepth (512), each
	// with a paragraph, repeated to 2 MiB.
	deep := strings.Repeat("<a><p>lorem ipsum</p>", 600) + strings.Repeat("</a>", 600)
	nesting := markupLaughs(strings.Repeat(deep, 2<<20/len(deep)), 4, "<doc>", "</doc>")

	// Attachments whose base64 is an entity reference: an entity of 2
	// MiB of base64 (1.5 MiB decoded), the one attachment of each of
	// 1,000 files in an XLIFF document, of 1,000 document references in
	// a UBL invoice and of 1,000 in a CII invoice: 2 GiB of base64. Those
	// the limit lets expand are decoded and handed on while the decode
	// budget lasts; the rest keep the reference as written, which is not
	// base64.
	b64 := strings.Repeat("JVBERi0xLjQK", 2<<20/12)
	attachments := []struct{ name, head, item, tail string }{
		{"XLIFF internal-file",
			`<xliff version="1.2" xmlns="urn:oasis:names:tc:xliff:document:1.2">`,
			`<file original="a.pdf" source-language="en" datatype="pdf"><header><skl><internal-file form="base64" mime-type="application/pdf">&e;</internal-file></skl></header><body/></file>`,
			`</xliff>`},
		{"UBL EmbeddedDocumentBinaryObject",
			`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"><cbc:ID>A-1</cbc:ID>`,
			`<cac:AdditionalDocumentReference><cbc:ID>doc-1</cbc:ID><cac:Attachment><cbc:EmbeddedDocumentBinaryObject mimeCode="application/pdf" filename="a.pdf">&e;</cbc:EmbeddedDocumentBinaryObject></cac:Attachment></cac:AdditionalDocumentReference>`,
			`</Invoice>`},
		{"CII AttachmentBinaryObject",
			`<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100"><rsm:ExchangedDocument><ram:ID>A-1</ram:ID></rsm:ExchangedDocument><rsm:SupplyChainTradeTransaction><ram:ApplicableHeaderTradeAgreement>`,
			`<ram:AdditionalReferencedDocument><ram:IssuerAssignedID>doc-1</ram:IssuerAssignedID><ram:AttachmentBinaryObject mimeCode="application/pdf" filename="a.pdf">&e;</ram:AttachmentBinaryObject></ram:AdditionalReferencedDocument>`,
			`</ram:ApplicableHeaderTradeAgreement></rsm:SupplyChainTradeTransaction></rsm:CrossIndustryInvoice>`},
	}

	// Embedded HTML documents: an RSS feed of 2,000 items whose
	// descriptions, each an embedded document, are one entity of 2 MiB of
	// escaped HTML: 4 GiB handed on.
	html := strings.Repeat("&lt;p&gt;lorem &lt;b&gt;ipsum&lt;/b&gt;&lt;/p&gt;", 2<<20/45)
	feed := entityRefs(html, `<rss version="2.0"><channel><title>Feed</title>`, "<item><description>&e;</description></item>", 2_000, `</channel></rss>`)

	cases := []limittest.Case{
		{Name: "billion laughs", Stands: 2 * 3e9, Run: func(limit int64) error {
			doc, err := readDecoded(laughs, limit, nil)
			if err != nil {
				return err
			}
			return wantEntityLimit(doc)
		}},
		{Name: "an entity of 64 KiB referenced a million times", Stands: 1_000_000 << 16, Run: func(limit int64) error {
			doc, err := readDecoded(quadratic, limit, nil)
			if err != nil {
				return err
			}
			return wantEntityLimit(doc)
		}},
		{Name: "entities of markup: 20 GiB of paragraphs", Stands: 1e4 * (2 << 20), Run: func(limit int64) error {
			doc, err := readDecoded(paragraphs, limit, nil)
			if err != nil {
				return err
			}
			return wantEntityLimit(doc)
		}},
		{Name: "entities of markup: 20 GiB of elements nested past MaxDepth", Stands: 1e4 * (2 << 20), Run: func(limit int64) error {
			doc, err := readDecoded(nesting, limit, nil)
			if err != nil {
				return err
			}
			if !hasLimit(doc, "elements nested too deep") {
				return errors.New("no limit.exceeded for the depth")
			}
			return wantEntityLimit(doc)
		}},
	}
	for _, a := range attachments {
		src := entityRefs(b64, a.head, a.item, 1_000, a.tail)
		cases = append(cases, limittest.Case{Name: "2 GiB of base64 from one entity: " + a.name, Stands: 1_000 * int64(len(b64)), Run: func(limit int64) error {
			var got int64
			doc, err := readDecoded(src, limit, sizes(&got))
			if err != nil {
				return err
			}
			if got == 0 || got > limit {
				return fmt.Errorf("%d bytes handed on under a limit of %d", got, limit)
			}
			return wantEntityLimit(doc)
		}})
	}
	cases = append(cases, limittest.Case{Name: "4 GiB of RSS descriptions from one entity, 2,000 embedded documents", Stands: 2_000 * int64(len(html)), Run: func(limit int64) error {
		var got int64
		doc, err := readDecoded(feed, limit, sizes(&got))
		if err != nil {
			return err
		}
		if got > limit {
			return fmt.Errorf("%d bytes handed on under a limit of %d", got, limit)
		}
		return wantEntityLimit(doc)
	}})

	for _, c := range cases {
		limittest.Check(t, c)
	}
}

// readDecoded reads src under a decode budget of limit, with child as
// the child extractor, and checks the document.
func readDecoded(src []byte, limit int64, child gofastcore.ChildFunc) (*gofastcore.Document, error) {
	doc, err := Extract(context.Background(), bytes.NewReader(src), int64(len(src)),
		&gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: limit}, Child: child})
	if err != nil {
		return nil, err
	}
	return doc, doc.Validate()
}

// wantEntityLimit returns an error unless the document says that entity
// references past the bound were kept as written.
func wantEntityLimit(doc *gofastcore.Document) error {
	if !hasLimit(doc, "entity references kept as written") {
		return fmt.Errorf("no limit.exceeded for entity expansion: %v", doc.AllWarnings())
	}
	return nil
}

// sizes is a child extractor that adds up the bytes it is handed and
// gives an empty document.
func sizes(got *int64) gofastcore.ChildFunc {
	return func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		*got += size
		d := gofastcore.New("x")
		p := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
		p.Finish()
		d.Parts = append(d.Parts, p)
		return d, nil
	}
}

// entityRefs is a document that declares the entity e as value and
// between head and tail has item, which refers to it, n times.
func entityRefs(value, head, item string, n int, tail string) []byte {
	var b bytes.Buffer
	root := head[1:strings.IndexAny(head, " >")]
	fmt.Fprintf(&b, "<!DOCTYPE %s [<!ENTITY e \"%s\">]>\n%s", root, value, head)
	for range n {
		b.WriteString(item)
	}
	b.WriteString(tail)
	return b.Bytes()
}

// markupLaughs is the billion laughs with markup: the entity m0 is
// value, each of m1 to m<levels> is ten references to the one before,
// and the document between head and tail refers to the last.
func markupLaughs(value string, levels int, head, tail string) []byte {
	var b strings.Builder
	root := head[1:strings.IndexAny(head, " >")]
	fmt.Fprintf(&b, "<!DOCTYPE %s [\n<!ENTITY m0 \"%s\">\n", root, value)
	for i := 1; i <= levels; i++ {
		fmt.Fprintf(&b, "<!ENTITY m%d \"%s\">\n", i, strings.Repeat(fmt.Sprintf("&m%d;", i-1), 10))
	}
	fmt.Fprintf(&b, "]>\n%s&m%d;%s", head, levels, tail)
	return []byte(b.String())
}
