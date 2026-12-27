// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// TestOwnedAttachment: a base64 attachment is decoded into a buffer of
// its own and handed to the child extractor as bytes it may keep
// (gofastcore.OwnedBytes), so that go-fast-pdf reads an invoice's PDF
// without a second copy.
func TestOwnedAttachment(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "profiles", "cii", "attachment.xml"))
	if err != nil {
		t.Fatal(err)
	}
	var owned, handed int
	opts := &gofastcore.Options{Child: func(_ context.Context, _, _ string, r io.ReaderAt, size int64, _ *gofastcore.Options) (*gofastcore.Document, error) {
		handed++
		if _, ok := gofastcore.BytesOf(r, size); ok {
			owned++
		}
		return nil, gofastcore.ErrUnsupported
	}}
	if _, err := ExtractBytes(context.Background(), data, opts); err != nil {
		t.Fatal(err)
	}
	if handed == 0 || owned != handed {
		t.Errorf("%d attachments handed over, %d of them as owned bytes", handed, owned)
	}
}
