// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// The default limit on text (Limits.MaxTextBytes) grows with the size of
// the file: 256 MiB and 8 times its bytes (go-fast-core's
// Limits.TextLimit). What a document has left of it is what the context
// of a file embedded in it carries; with a limit that is set, the same
// says what the document itself took.
func TestTextLimitGrowsWithTheFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "profiles", "cii", "attachment.xml"))
	if err != nil {
		t.Fatal(err)
	}
	left := func(limits gofastcore.Limits) int64 {
		t.Helper()
		left := int64(-1)
		opts := &gofastcore.Options{Limits: limits, Child: func(ctx context.Context, _, _ string, _ io.ReaderAt, _ int64, _ *gofastcore.Options) (*gofastcore.Document, error) {
			if left < 0 {
				left = gofastcore.TextBudgetFrom(ctx).Left()
			}
			return nil, gofastcore.ErrUnsupported
		}}
		if _, err := Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts); err != nil {
			t.Fatal(err)
		}
		if left < 0 {
			t.Fatal("no embedded file was handed on")
		}
		return left
	}
	const set = 1 << 40
	took := set - left(gofastcore.Limits{MaxTextBytes: set})
	if got, want := left(gofastcore.Limits{}), 256<<20+8*int64(len(data))-took; got != want {
		t.Errorf("a file of %d bytes that took %d: %d bytes of text left, want %d", len(data), took, got, want)
	}
}
