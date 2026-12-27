// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package generic

import (
	"bytes"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/loss"
)

// Builder makes the text of one block from pieces with core's builder
// (blocktext), which applies the text conventions as it goes: XML white
// space collapsed to one space (or kept as written under
// xml:space="preserve"), white space trimmed at the ends, control
// characters other than tab and line feed removed, code points from U+0080
// to U+009F read as the windows-1252 characters they stand for (both
// counted, see Counts), ligatures written as their letters. What is appended is valid UTF-8:
// the scanner hands out text, attribute values and names with U+FFFD for
// each byte that is no character, and counts them.
//
// Len (the builder's) counts the white space held back; len(Text()) is
// the text written. Positions are held in Text(), as the builder says.
type Builder struct {
	blocktext.Builder
	started bool         // anything was appended since Reset
	lead    bool         // white space came before the first character
	before  clean.Counts // what was counted before the text being built
}

// Mode is the builder's white space mode for a piece of XML text.
func Mode(preserve bool) blocktext.Mode {
	if preserve {
		return blocktext.Keep
	}
	return blocktext.Collapse
}

// Reset empties the builder, keeping its buffers. What was counted of
// the text thrown away is not given by Counts.
func (b *Builder) Reset() {
	b.Builder.Reset()
	b.before = loss.Built(&b.Builder)
	b.started, b.lead = false, false
}

// Lead and Trail report that the text appended began or ended with white
// space, which trimming removed: white space held back, or a no-break
// space, which the builder writes as text.
func (b *Builder) Lead() bool { return b.lead }
func (b *Builder) Trail() bool {
	t := b.Text()
	if b.Len() > len(t) {
		return true
	}
	if n := len(t); n > 0 && t[n-1] >= utf8.RuneSelf {
		r, _ := utf8.DecodeLastRune(t)
		return unicode.IsSpace(r)
	}
	return false
}

// Space appends a boundary of white space, as one collapsed space.
func (b *Builder) Space() {
	b.white()
	b.Builder.Space()
}

// LineBreak appends a line break written in the markup: white space held
// before it is dropped and a "\n" is added, so that two breaks give two.
func (b *Builder) LineBreak() {
	b.white()
	b.Builder.LineBreak()
}

// Break appends a hard line break: the white space held before it becomes
// one "\n".
func (b *Builder) Break() {
	b.white()
	b.Builder.Break()
}

func (b *Builder) white() {
	if !b.started {
		b.started, b.lead = true, true
	}
}

// Counts returns what cleaning counted in the text appended since Reset
// or the last Counts.
func (b *Builder) Counts() clean.Counts {
	n := loss.Since(&b.Builder, b.before)
	b.before = loss.Built(&b.Builder)
	return n
}

// Count adds n to what Counts returns: for text appended that was cleaned
// before.
func (b *Builder) Count(n clean.Counts) {
	b.before.Removed -= n.Removed
	b.before.Mapped -= n.Mapped
	b.before.Replaced -= n.Replaced
}

// Append appends t. Under preserve, XML white space is kept as written.
func (b *Builder) Append(t []byte, preserve bool) {
	if !b.started {
		b.begin(t)
	}
	b.Flags = clean.Ligatures
	b.Builder.Append(t, Mode(preserve))
}

// AppendWithin appends t, or as much of it as makes the text (Len, the
// white space held back included) no more than room bytes longer, and
// reports whether it left any of t out. The bound is on the text as
// written, which cleaning can make longer than what was read: a code
// point from U+0080 to U+009F, two bytes, is a character of three. No
// more than room bytes of t are read, so that text cleaning leaves as it
// is is cut where its bytes are.
func (b *Builder) AppendWithin(t []byte, preserve bool, room int) (cut bool) {
	room = max(room, 0)
	if len(t) > room {
		t, cut = t[:len(charset.CutUTF8(t, room))], true
	}
	if len(t) == 0 {
		return cut
	}
	if len(t)+len(t)/2 <= room || bytes.IndexByte(t, 0xC2) < 0 {
		// Every code point from U+0080 to U+009F starts with that byte.
		b.Append(t, preserve)
		return cut
	}
	end := b.Len() + room
	for len(t) > 0 {
		// As much as fits whatever it holds, then a character at a time.
		left := end - b.Len()
		n := len(charset.CutUTF8(t, left*2/3))
		if n == 0 {
			r, size := utf8.DecodeRune(t)
			if need := size; r >= 0x80 && r < 0xA0 && left < 3 || need > left {
				return true
			}
			n = size
		}
		if n < len(t) && t[n-1] == '\r' && t[n] == '\n' {
			n++ // one line end
		}
		b.Append(t[:n], preserve)
		t = t[n:]
	}
	return cut
}

// begin notes whether t, the first text appended, starts with white space;
// control characters, which are removed, are passed over. A code point
// from U+0080 to U+009F is text, U+0085 among them.
func (b *Builder) begin(t []byte) {
	for i := 0; i < len(t); {
		r, n := utf8.DecodeRune(t[i:])
		i += n
		if r < 0x20 && !clean.IsSpace(r) || r == 0x7F {
			continue
		}
		b.started, b.lead = true, clean.IsSpace(r)
		return
	}
}

// String returns the text written, trimmed: the text Finish would give,
// without ending the block.
func (b *Builder) String() string {
	return string(bytes.TrimFunc(b.Text(), unicode.IsSpace))
}

// Clean returns s with the text conventions applied, white space
// collapsed and trimmed, in no more than limit bytes; what it counted, of
// the text returned; and whether the limit cut it. No more than limit
// bytes of s are read. When nothing changes, s itself is returned.
func Clean(s string, limit int, b *Builder) (string, clean.Counts, bool) {
	b.Reset()
	// The builder only reads its argument: s is read in place, not copied.
	cut := b.AppendWithin(unsafe.Slice(unsafe.StringData(s), len(s)), false, limit)
	if t := b.Text(); string(t) == s && !edgeSpace(t) {
		return s, clean.Counts{}, cut
	}
	return b.String(), b.Counts(), cut
}

// edgeSpace reports whether t starts or ends with white space that is not
// XML's (a no-break space), which the builder writes and trimming takes.
func edgeSpace(t []byte) bool {
	if len(t) == 0 || t[0] < utf8.RuneSelf && t[len(t)-1] < utf8.RuneSelf {
		return false
	}
	first, _ := utf8.DecodeRune(t)
	last, _ := utf8.DecodeLastRune(t)
	return unicode.IsSpace(first) || unicode.IsSpace(last)
}

// CleanValue returns s, a value that is not prose (an identifier, an
// address), cleaned as clean.Label cleans: control characters removed,
// code points from U+0080 to U+009F read as the windows-1252 characters
// they stand for, each line end and tab (a character reference to one, in
// XML) a space, nothing else changed, in no more than limit bytes. It
// returns what it counted, of the text returned, and whether the limit
// cut it.
func CleanValue(s string, limit int) (v string, n clean.Counts, cut bool) {
	if len(s) > limit {
		s, cut = charset.CutUTF8(s, limit), true
	}
	if printable(s) {
		return s, n, cut
	}
	v, n, over := loss.CleanBounded([]byte(s), clean.Verbatim, limit)
	if strings.ContainsAny(v, "\n\t") {
		v = strings.NewReplacer("\n", " ", "\t", " ").Replace(v)
	}
	return v, n, cut || over > 0
}

func printable(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c >= 0x7F {
			return false
		}
	}
	return true
}

// CleanName returns the name of an element or an attribute, or a path of
// them, cleaned as CleanValue cleans. What it does is not counted: a name
// is not text of the document, and one that holds such characters is said
// in input.repaired.
func CleanName(s string) string {
	s, _, _ = CleanValue(s, math.MaxInt)
	return s
}
