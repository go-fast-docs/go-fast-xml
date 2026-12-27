// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// A date read inside a table of names and values (NITF's date.issue in
// the head's table) also fills Metadata.Created when it can be read.
// When it cannot, nothing is lost and nothing is flagged: the value is
// in the table's row as written, which is where the reader finds it;
// it is not moved to Metadata.Extra.
func TestPairDateKeptInItsRow(t *testing.T) {
	read := func(norm string) (*gofastcore.Document, string) {
		doc := rfBuiltin(t, `<nitf><head><title>T</title><docdata><date.issue norm="`+norm+`"/></docdata></head><body><body.content><p>Text.</p></body.content></body></nitf>`, "nitf")
		for _, b := range blocks(doc) {
			if b.Table == nil {
				continue
			}
			for _, r := range b.Table.Rows {
				if len(r) == 2 && strings.HasSuffix(r[0], "date.issue/@norm") {
					return doc, r[1]
				}
			}
		}
		return doc, ""
	}
	doc, row := read("20250114T100000+0100")
	if row != "20250114T100000+0100" || doc.Metadata.Created.IsZero() {
		t.Errorf("a date that can be read: row %q, Created %v", row, doc.Metadata.Created)
	}
	doc, row = read("next Tuesday, in the morning")
	if row != "next Tuesday, in the morning" {
		t.Errorf("a date that cannot be read: row %q, want it as written", row)
	}
	if !doc.Metadata.Created.IsZero() || doc.Metadata.Extra["created"] != "" {
		t.Errorf("Created %v, Extra[created] %q", doc.Metadata.Created, doc.Metadata.Extra["created"])
	}
	if w := warned(doc, gofastcore.WarnInputRepaired); w != "" {
		t.Errorf("input.repaired %q, want none: the value is in its row", w)
	}
}
