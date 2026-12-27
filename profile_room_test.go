// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"context"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-xml/internal/generic"
)

// TestProfileBlockRoom: a document, read with a profile or generically, is
// given room for the blocks it has and no more: the first room, sized from
// the input, is in an array that is kept for the next document.
func TestProfileBlockRoom(t *testing.T) {
	pad := strings.Repeat("\n", 8000)
	for _, c := range []struct {
		name, src, profile string
	}{
		{"profile", `<?xml version="1.0"?>` + pad + `<rss version="2.0"><channel><title>T</title><item><title>A</title><description>B</description></item></channel></rss>`, "feed"},
		{"generic", `<?xml version="1.0"?>` + pad + `<notes><note>A</note><note>B</note></notes>`, ""},
	} {
		doc, err := new(Extractor).Extract(context.Background(), strings.NewReader(c.src), int64(len(c.src)), &gofastcore.Options{Name: "x.xml"})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := doc.Metadata.Extra[ExtraProfile]; got != c.profile {
			t.Fatalf("%s: profile %q, want %q", c.name, got, c.profile)
		}
		blocks := doc.Parts[0].Blocks
		if len(blocks) == 0 || cap(blocks) != len(blocks) {
			t.Errorf("%s: %d blocks in room for %d", c.name, len(blocks), cap(blocks))
		}
	}
	if generic.ProfileBlocksHint(1<<30) != generic.MaxBlocksHint {
		t.Error("the profile room is not bounded")
	}
}
