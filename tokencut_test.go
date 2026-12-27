// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
)

// generated is an input of head, then n copies of the byte fill, then
// tail, read through ReaderAt without being held: a test of an input of
// tens of megabytes holds a few bytes of it.
type generated struct {
	head, tail string
	fill       byte
	n          int64
}

func (g *generated) size() int64 { return int64(len(g.head)) + g.n + int64(len(g.tail)) }

func (g *generated) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, io.ErrUnexpectedEOF
	}
	k := 0
	for k < len(p) && off < g.size() {
		switch h := int64(len(g.head)); {
		case off < h:
			c := copy(p[k:], g.head[off:])
			k += c
			off += int64(c)
		case off < h+g.n:
			c := int(min(int64(len(p)-k), h+g.n-off))
			for i := range c {
				p[k+i] = g.fill
			}
			k += c
			off += int64(c)
		default:
			c := copy(p[k:], g.tail[off-h-g.n:])
			k += c
			off += int64(c)
		}
	}
	if k < len(p) {
		return k, io.EOF
	}
	return k, nil
}

// An SVG image whose href holds a data: address of 20 MiB, past
// MaxTagBytes: its tag is cut at the bound (go-fast-core v0.6.3), the text
// after it is read, and the cut is limit.exceeded. With v0.6.2 reading
// stopped at the tag, and the text after it was lost. The input is read
// from a ReaderAt that makes it as it is read; the most heap the reading
// holds is held to limittest's ceiling for MaxTagBytes.
func TestSVGLongDataHref(t *testing.T) {
	if testing.Short() {
		t.Skip("20 MiB input")
	}
	in := &generated{
		head: `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><text>text before</text>` +
			`<image width="10" height="10" xlink:href="data:image/png;base64,`,
		fill: 'A',
		n:    20 << 20,
		tail: `"/><text>text after</text></svg>`,
	}
	var (
		doc *gofastcore.Document
		err error
	)
	use := limittest.Measure(func() {
		doc, err = Extract(context.Background(), in, in.size(), nil)
	})
	t.Logf("%s", use)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	var texts []string
	href := ""
	for _, bl := range doc.Parts[0].Blocks {
		if bl.Attrs[AttrAttribute] == "xlink:href" {
			href = bl.Text
			continue
		}
		texts = append(texts, bl.Text)
	}
	if got := strings.Join(texts, "|"); !strings.Contains(got, "text before") || !strings.HasSuffix(got, "text after") {
		t.Errorf("texts %q", got)
	}
	if !strings.HasPrefix(href, "data:image/png;base64,AAAA") || len(href) > MaxValueBytes {
		t.Errorf("href of %d bytes", len(href))
	}
	if !hasLimit(doc, "1 tag longer than the token limit cut") {
		t.Errorf("warnings %+v", doc.Parts[0].Warnings)
	}
	if ceiling := limittest.Ceiling(MaxTagBytes); use.Peak > ceiling {
		t.Errorf("peak heap %d bytes, more than %d", use.Peak, ceiling)
	}
}
