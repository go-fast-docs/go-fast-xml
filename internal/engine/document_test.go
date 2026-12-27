// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// What a document rule's element hands over is held to its bound, the
// same for an embedded HTML or XHTML document and for an attachment's
// base64, and is cut at a character.
func TestDocCapBound(t *testing.T) {
	for _, base64 := range []bool{false, true} {
		d := &docCap{bound: 100, base64: base64}
		piece := []byte(strings.Repeat("\u00e9a", 11)) // 33 bytes
		for range 5 {
			d.put(piece)
		}
		if !d.cut || len(d.buf) > 100 || len(d.buf) < 97 || !utf8.Valid(d.buf) {
			t.Errorf("base64 %v: cut %v, %d bytes, valid %v", base64, d.cut, len(d.buf), utf8.Valid(d.buf))
		}
		n := len(d.buf)
		d.put(piece)
		if len(d.buf) != n {
			t.Errorf("base64 %v: grew after the cut", base64)
		}
	}
}
