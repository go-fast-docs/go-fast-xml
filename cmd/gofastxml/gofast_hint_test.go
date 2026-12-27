// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestPointToGofast: an embedded file the command does not read is listed
// with child.unsupported, and its message names the command gofast.
func TestPointToGofast(t *testing.T) {
	o := &gofastcore.Options{Child: gofastcore.PointToGofast(dispatcher)}
	body := "%PDF-1.7\n1 0 obj<<>>endobj\n"
	doc := o.ExtractChild(context.Background(), "a.pdf", "application/pdf", strings.NewReader(body), int64(len(body)))
	if len(doc.Warnings) != 1 || doc.Warnings[0].Code != gofastcore.WarnChildUnsupported ||
		!strings.HasSuffix(doc.Warnings[0].Message, "; "+gofastcore.ReadByGofast) {
		t.Errorf("%+v", doc.Warnings)
	}
}
