// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"

	"github.com/go-fast-docs/go-fast-xml/internal/generic"
	"github.com/go-fast-docs/go-fast-xml/internal/profile"
)

// list adds a row to the table of the values read by "listed" rules: a
// value taken for metadata, or as an attribute or the anchor of a block,
// is written where the text is read too, under the file's own name for
// it: the path of local names from inside the nearest element that a
// "listed" section or transparent rule reads (link, owner/email), or the
// element's own name. attr, when not empty, names the attribute of the
// element on top of the stack the value is of. The row's place is the
// element's, from start to end.
func (e *Engine) list(attr, v string, start, end int64) {
	if v == "" || e.out.Stopped {
		return
	}
	from := len(e.frames) - 1
	for i := from - 1; i >= 0; i-- {
		if r := e.frames[i].rule; r != nil && r.Listed && (r.As == profile.AsSection || r.As == profile.AsTransparent) {
			from = i + 1
			break
		}
	}
	var b strings.Builder
	for i := from; i < len(e.frames); i++ {
		s := generic.CutString(e.frames[i].name.Local, generic.MaxNameBytes)
		if b.Len()+len(s)+1 > generic.MaxPathBytes {
			e.out.PathsCut++
			break
		}
		if b.Len() > 0 {
			b.WriteByte('/')
		}
		b.WriteString(s)
	}
	if attr != "" {
		b.WriteString("/@" + attr)
	}
	if e.listed == nil {
		e.listed = newTable(e, "rows")
	}
	t := e.listed
	t.startRow(false)
	t.columnCell(0, generic.CleanName(b.String()), "")
	t.columnCell(1, v, "")
	t.endRow()
	t.rowDone(start, max(end, start), "")
}

// listCaptured lists the value v read from the element f, on top of the
// stack, for the rule of the element at frame index owner. The value that
// is a block's text is not listed: it stands in the block.
func (e *Engine) listCaptured(f *frame, owner int, v string, end int64) {
	r := e.frames[owner].rule
	if r == nil || !r.Listed || r.As == profile.AsBlock && f.capture.use == useValue {
		return
	}
	e.list("", v, f.start, end)
}

// flushListed writes the table of the values listed so far, in the frame
// f: before a section with a "listed" rule starts, when it ends, and at
// the end of the document.
func (e *Engine) flushListed(f *frame) {
	t := e.listed
	if t == nil {
		return
	}
	e.listed = nil
	if b, ok := e.restBlock(t); ok {
		e.addTable(t, b, f, false)
	}
}
