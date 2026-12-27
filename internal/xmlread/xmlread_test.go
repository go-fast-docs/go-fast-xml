// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xmlread

import (
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// held counts the attribute bytes the open elements below the top hold.
type held struct{ most, starts int }

func (h *held) StartElement(r *Reader, e *Element) {
	h.starts++
	if v, _ := e.Attr("", "a"); len(v) != 100000 {
		h.most = -1 << 30 // the handler sees the whole value
	}
	n := 0
	for _, o := range r.Stack()[:len(r.Stack())-1] {
		for _, a := range o.Attrs {
			n += len(a.Name) + len(a.Value)
		}
	}
	h.most = max(h.most, n)
}
func (h *held) EndElement(*Reader, *Element, int64, int64)  {}
func (h *held) Text(*Reader, []byte, int64, int64)          {}
func (h *held) Comment(*Reader, []byte, bool, int64, int64) {}
func (h *held) Stop() bool                                  { return false }

// Review finding 3: open elements do not keep their attributes.
func TestOpenElementsHoldLittle(t *testing.T) {
	tag := `<e a="` + strings.Repeat("v", 100000) + `">`
	src := strings.Repeat(tag, 50) + strings.Repeat("</e>", 50)
	h := &held{}
	if err := NewBytes(context.Background(), []byte(src), Options{}).Run(h); err != nil {
		t.Fatal(err)
	}
	if h.starts != 50 || h.most != 0 {
		t.Errorf("%d starts, open elements held %d bytes", h.starts, h.most)
	}
}

// names records the longest element name the open elements hold.
type names struct{ held }

func (h *names) StartElement(r *Reader, e *Element) {
	h.starts++
	for _, o := range r.Stack() {
		h.most = max(h.most, len(o.Name), len(o.Local))
	}
}

// The scanner gives a Start token the whole name of its element (core
// v0.1.19); an open element keeps no more of it than an attribute keeps.
func TestOpenElementsHoldShortNames(t *testing.T) {
	name := "p:" + strings.Repeat("n", 100000)
	src := strings.Repeat("<"+name+` xmlns:p="u">`, 50) + strings.Repeat("</"+name+">", 50)
	h := &names{}
	if err := NewBytes(context.Background(), []byte(src), Options{}).Run(h); err != nil {
		t.Fatal(err)
	}
	if h.starts != 50 || h.most != xmlscan.MaxNameKept {
		t.Errorf("%d starts, longest name held %d bytes", h.starts, h.most)
	}
}
