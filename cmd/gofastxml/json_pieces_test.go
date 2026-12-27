// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// pieces keeps what is written to it, and the size of the largest write.
type pieces struct {
	bytes.Buffer
	largest int
}

func (p *pieces) Write(b []byte) (int, error) {
	p.largest = max(p.largest, len(b))
	return p.Buffer.Write(b)
}

// The command writes a document's JSON as it goes (go-fast-core's
// Document.WriteJSON), never made whole beside the document: for a large
// document the JSON made whole took more memory than the document. The
// bytes are those AppendJSON gives, and a newline.
func TestJSONWrittenInPieces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.xml")
	if err := os.WriteFile(path, []byte("<doc>"+strings.Repeat("<p>A paragraph of the file.</p>\n", 20000)+"</doc>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-quiet", "-format", "json"}} {
		var out pieces
		var errs bytes.Buffer
		if status := run(context.Background(), append(args, path), &out, &errs); status != 0 {
			t.Fatalf("%v: status %d: %s", args, status, errs.String())
		}
		if out.Len() < 1<<20 || out.largest > 1<<17 {
			t.Errorf("%v: %d bytes of JSON, the largest write %d", args, out.Len(), out.largest)
		}
		d := new(gofastcore.Document)
		if err := json.Unmarshal(out.Bytes(), d); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if want, err := d.AppendJSON(nil, &gofastcore.JSONOptions{Indent: "  "}); err != nil || !bytes.Equal(out.Bytes(), append(want, '\n')) {
			t.Errorf("%v: not the bytes of AppendJSON and a newline (%v)", args, err)
		}
	}
}
