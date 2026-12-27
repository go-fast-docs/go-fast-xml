// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// TestKeptRoom: documents are built in arrays kept from those before
// them. None is changed by one read after it, or at the same time, with
// fewer blocks, more, or more than an array that is kept has room for.
func TestKeptRoom(t *testing.T) {
	src := func(name string, n int) string {
		var b strings.Builder
		b.WriteString("<r>")
		for i := range n {
			fmt.Fprintf(&b, `<e k="%s%d"><p>%s %d</p></e>`, name, i, name, i)
		}
		return b.String() + "</r>"
	}
	check := func(doc *gofastcore.Document, name string, n int) error {
		blocks := doc.Parts[0].Blocks
		if len(blocks) != 2*n {
			return fmt.Errorf("%s: %d blocks, want %d", name, len(blocks), 2*n)
		}
		for i := range n {
			if a, p := blocks[2*i].Text, blocks[2*i+1].Text; a != fmt.Sprint(name, i) || p != fmt.Sprintf("%s %d", name, i) {
				return fmt.Errorf("%s: blocks of element %d are %q and %q", name, i, a, p)
			}
		}
		return nil
	}
	sizes := []int{3, 900, 1, 40_000, 20, 5000}
	var docs []*gofastcore.Document
	for i, n := range sizes {
		docs = append(docs, extract(t, src(fmt.Sprint("d", i, "x"), n), &Extractor{}))
	}
	first, err := json.Marshal(docs[0])
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			for i, n := range sizes[:3] {
				name := fmt.Sprint("w", w, "i", i, "x")
				if err := check(extract(t, src(name, n), &Extractor{}), name, n); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	for i, n := range sizes {
		if err := check(docs[i], fmt.Sprint("d", i, "x"), n); err != nil {
			t.Error(err)
		}
	}
	if again, err := json.Marshal(docs[0]); err != nil || string(again) != string(first) {
		t.Errorf("the first document has changed: %v", err)
	}
}

// TestRoomOfTheLastDocument: a document read after others, in the room
// they left (the table of names, the elements, the profile's stack), reads
// as one read alone, whatever those were, and at the same time as others.
func TestRoomOfTheLastDocument(t *testing.T) {
	names := &strings.Builder{}
	names.WriteString("<r>")
	for i := range 2 * 256 {
		fmt.Fprintf(names, `<n%d a%d="v">t</n%d>`, i, i, i)
	}
	names.WriteString("</r>")
	many := "<e"
	for i := range 40 {
		many += fmt.Sprintf(` k%d="value %d"`, i, i)
	}
	docs := []string{
		names.String(),
		"<r>" + many + ">text</e></r>",
		strings.Repeat("<d x='1'>", 200) + "deep" + strings.Repeat("</d>", 200),
		"<r><open a='1'><inside b='2'>the end is missing",
		`<rss version="2.0"><channel><title>T</title><item><title>One</title><description>&lt;p&gt;Text&lt;/p&gt;</description></item></channel></rss>`,
		"<a><b>short</b></a>",
	}
	read := func(s string) string {
		doc, err := Extract(context.Background(), strings.NewReader(s), int64(len(s)), nil)
		if err != nil {
			t.Error(err)
			return ""
		}
		b, err := json.Marshal(doc)
		if err != nil {
			t.Error(err)
		}
		return string(b)
	}
	want := make([]string, len(docs))
	for i, d := range docs {
		want[i] = read(d)
	}
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Go(func() {
			for n := range 60 {
				i := (n*(g+1) + g) % len(docs)
				if got := read(docs[i]); got != want[i] {
					t.Errorf("document %d reads as\n%.300s\nwant\n%.300s", i, got, want[i])
				}
			}
		})
	}
	wg.Wait()
}
