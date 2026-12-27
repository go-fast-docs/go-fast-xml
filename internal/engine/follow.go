// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"slices"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-xml/internal/profile"
)

// What stands inside a block but is not its text follows it as blocks
// of its own (go-fast-core's extractor rules 8 and 9):
//   - a note met inside a paragraph, a heading or a list item (out of
//     line, a note rule's element, or a footnote with "split") follows
//     that block, which it does not cut;
//   - in a table cell, a note, a footnote, an image, and the comments
//     and attribute notes of the cell follow the table;
//   - an image in a note follows the note, whose text stays one block;
//     a table in a note is part of its text, as lines (tableInNote).
//
// Such a block is made where its element ends, before the block it
// stands in, which is made at its end. So that references to blocks
// (blockRef) stay true while reading, nothing is moved then: each block
// made inside such an element records the block it follows, and order
// puts them in place when the reading is over.

// followRec is a block that follows another.
type followRec struct {
	part  *gofastcore.Part
	i     int
	to    int  // the block it follows, in the same part
	found bool // that block was made
}

// hold starts f's scope: the blocks made until f ends follow the next
// block of id (a sink's or a table's).
func (e *Engine) hold(f *frame, id uint64) {
	if id == 0 {
		return
	}
	f.scoped = true
	e.scopes = append(e.scopes, id)
}

// release ends f's scope.
func (e *Engine) release(f *frame) {
	if f.scoped {
		e.scopes = e.scopes[:len(e.scopes)-1]
		f.scoped = false
	}
}

// follow records that the block at r is to follow the next block of id.
func (e *Engine) follow(r blockRef, id uint64) {
	if !r.ok() {
		return
	}
	if e.waitFor == nil {
		e.waitFor = map[uint64][]int{}
	}
	e.waitFor[id] = append(e.waitFor[id], len(e.follows))
	e.follows = append(e.follows, followRec{part: r.part, i: r.i})
}

// placed gives the blocks waiting for id the block at r. Most blocks
// have none waiting: that case costs a test.
func (e *Engine) placed(id uint64, r blockRef) {
	if len(e.waitFor) > 0 && id != 0 {
		e.place(id, r)
	}
}

func (e *Engine) place(id uint64, r blockRef) {
	w, ok := e.waitFor[id]
	if !ok || !r.ok() {
		return
	}
	for _, k := range w {
		if x := &e.follows[k]; x.part == r.part && x.i < r.i {
			x.to, x.found = r.i, true
		}
	}
	delete(e.waitFor, id)
}

// order moves each block that follows another to just after it, those
// following the same block in the order they were made. A block whose
// block was never made (it had no text) stays where it is.
func (e *Engine) order() {
	if len(e.follows) == 0 {
		return
	}
	byPart := map[*gofastcore.Part][]followRec{}
	var seen []*gofastcore.Part
	for _, x := range e.follows {
		if !x.found || x.i >= x.to || x.to >= len(x.part.Blocks) {
			continue
		}
		if _, ok := byPart[x.part]; !ok {
			seen = append(seen, x.part)
		}
		byPart[x.part] = append(byPart[x.part], x)
	}
	var buf []gofastcore.Block
	for _, p := range seen {
		fs := byPart[p]
		slices.SortFunc(fs, func(a, b followRec) int { return a.i - b.i })
		kids := make(map[int][]int, len(fs))
		target := make(map[int]int, len(fs)) // a follower: the block it follows
		for _, x := range fs {
			kids[x.to] = append(kids[x.to], x.i)
			target[x.i] = x.to
		}
		root := func(i int) int {
			for {
				t, ok := target[i]
				if !ok {
					return i
				}
				i = t
			}
		}
		// Only the stretches from a follower to the block it comes after
		// change; overlapping ones are one stretch.
		type stretch struct{ a, b int }
		var ss []stretch
		for _, x := range fs {
			r := root(x.i)
			if n := len(ss); n > 0 && x.i <= ss[n-1].b {
				ss[n-1].b = max(ss[n-1].b, r)
			} else {
				ss = append(ss, stretch{x.i, r})
			}
		}
		var put func(i int)
		put = func(i int) {
			buf = append(buf, p.Blocks[i])
			for _, k := range kids[i] {
				put(k)
			}
		}
		for _, st := range ss {
			buf = buf[:0]
			for i := st.a; i <= st.b; i++ {
				if _, f := target[i]; !f {
					put(i)
				}
			}
			copy(p.Blocks[st.a:], buf)
		}
	}
	e.follows, e.waitFor = nil, nil
}

// noteRule reports whether r makes a note: a note rule, or a block of
// kind footnote or note.
func noteRule(r *profile.Rule) bool {
	return r != nil && (r.As == profile.AsNote || r.Kind == gofastcore.KindFootnote || r.Kind == gofastcore.KindNote)
}

// noteSink reports whether s is a note's text.
func (e *Engine) noteSink(s *sink) bool {
	f := e.sinkFrame(s)
	return f != nil && noteRule(f.rule)
}

// cellTable returns the id of the table of the cell s, 0 if none.
func (e *Engine) cellTable(s *sink) uint64 {
	if f := e.sinkFrame(s); f != nil && f.owner != nil {
		return f.owner.id
	}
	return 0
}

// afterTable writes the notes a cell held (its comments and attribute
// notes): they follow the table.
func (e *Engine) afterTable(s *sink, f *frame) {
	if len(s.after) == 0 {
		return
	}
	n := len(e.scopes)
	if f.owner != nil {
		e.scopes = append(e.scopes, f.owner.id)
	}
	for _, b := range s.after {
		e.add(b, f, false)
	}
	e.scopes = e.scopes[:n]
	s.after = nil
}

// rekey gives the blocks waiting for from to the next block of to.
func (e *Engine) rekey(from, to uint64) {
	if w := e.waitFor[from]; len(w) > 0 && from != to {
		e.waitFor[to] = append(e.waitFor[to], w...)
		delete(e.waitFor, from)
	}
}

// tableInNote writes a table read inside a note into the note's text, as
// lines (blocktext's Lines.AddTable: rows on lines, cells by tabs), and
// gives the note what was to follow the table.
func (e *Engine) tableInNote(f *frame, t *table, end int64) {
	s := f.resume
	e.flushOwed(s)
	b, ok := t.block(f.start, end)
	// The table's text is the note's: the note's block pays for it.
	t.refund(0)
	if ok && b.Table != nil {
		var l blocktext.Lines
		l.AddTable(b.Table, 0)
		if text, _, _ := l.Finish(); text != "" {
			if !s.b.Empty() {
				e.lineBreak(s, true)
			}
			s.b.Append([]byte(text), true)
			for _, row := range b.Table.Rows {
				for _, c := range row {
					e.absorb(&s.b, c)
				}
			}
			// What follows in the note starts a line of its own.
			e.lineBreak(s, true)
			s.fresh = true
		}
	}
	e.rekey(t.id, s.id)
}
