// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package generic

import (
	"strings"
	"unsafe"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// Cleaned keeps what cleaning did to the strings made of the file's
// text, so that the document can say it of the text it gives, once, and
// of no other: a block the text budget has no room for, a row that is
// dropped, a value no rule's block took are read and cleaned before it
// is known that they are not given.
//
// A string cleaning changed nothing in, as most are, is not kept. Of one
// it did (Note), the counts are found again by the string itself, by
// where its bytes are and not by what they say, when the reading is over
// and the strings of the document are gone through (Take). The strings
// kept stay in memory until then; past a bound (room) the counts of
// another are added to Rest at once, as of text given.
type Cleaned struct {
	of   map[*byte]clean.Counts
	room int64
	// Rest is what is counted of no string the document has: text
	// cleaning left nothing of, and what came past the bound.
	Rest clean.Counts
}

// Bounds of Cleaned's room: as much as the text budget has, within these.
const (
	minCleanedRoom = 1 << 20
	maxCleanedRoom = 64 << 20
	// cleanedCost is what a string takes of the room besides its bytes:
	// its place in the map.
	cleanedCost = 64
)

// Note records that cleaning counted n in making s, and returns the
// string to use in its place: s, or a copy of it that shares its bytes
// with no other string.
func (c *Cleaned) Note(s string, n clean.Counts) string {
	if n == (clean.Counts{}) {
		return s
	}
	cost := int64(len(s)) + cleanedCost
	if s == "" || cost > c.room {
		c.Rest.Add(n)
		return s
	}
	if c.of == nil {
		c.of = map[*byte]clean.Counts{}
	}
	s = strings.Clone(s)
	c.of[unsafe.StringData(s)] = n
	c.room -= cost
	return s
}

// Take returns what Note recorded of s, and forgets it: text given in
// two places is counted once.
func (c *Cleaned) Take(s string) clean.Counts {
	if len(c.of) == 0 || s == "" {
		return clean.Counts{}
	}
	p := unsafe.StringData(s)
	n, ok := c.of[p]
	if ok {
		delete(c.of, p)
		c.room += int64(len(s)) + cleanedCost
	}
	return n
}

// Has reports whether Note recorded something of s that Take has not
// returned.
func (c *Cleaned) Has(s string) bool {
	if len(c.of) == 0 || s == "" {
		return false
	}
	_, ok := c.of[unsafe.StringData(s)]
	return ok
}

// Empty reports whether there is nothing to Take.
func (c *Cleaned) Empty() bool { return len(c.of) == 0 }

// Part takes what is recorded of every string of p: its name, and of its
// blocks the texts, labels, attributes, anchors, addresses and cells.
func (c *Cleaned) Part(p *gofastcore.Part) clean.Counts {
	n := c.Take(p.Name)
	if len(c.of) == 0 {
		return n
	}
	for i := range p.Blocks {
		b := &p.Blocks[i]
		n.Add(c.Take(b.Text))
		n.Add(c.Take(b.Marker))
		n.Add(c.Take(b.Language))
		n.Add(c.Take(b.Loc.Anchor))
		for _, v := range b.Attrs {
			n.Add(c.Take(v))
		}
		for _, s := range b.Spans {
			n.Add(c.Take(s.Href))
		}
		if m := b.Image; m != nil {
			n.Add(c.Take(m.ID))
			n.Add(c.Take(m.Href))
		}
		if t := b.Table; t != nil {
			for _, row := range t.Rows {
				for _, cell := range row {
					n.Add(c.Take(cell))
				}
			}
			for _, d := range t.Cells {
				n.Add(c.Take(d.Href))
			}
			for _, l := range t.RowLocs {
				n.Add(c.Take(l.Anchor))
			}
		}
	}
	return n
}

// Metadata takes what is recorded of every string of m.
func (c *Cleaned) Metadata(m *gofastcore.Metadata) clean.Counts {
	n := c.Take(m.Title)
	n.Add(c.Take(m.Subject))
	n.Add(c.Take(m.Language))
	n.Add(c.Take(m.Application))
	for _, v := range m.Authors {
		n.Add(c.Take(v))
	}
	for _, v := range m.Keywords {
		n.Add(c.Take(v))
	}
	for _, v := range m.Extra {
		n.Add(c.Take(v))
	}
	return n
}
