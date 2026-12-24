package gofastxml

import (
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
